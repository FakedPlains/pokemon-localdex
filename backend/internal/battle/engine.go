package battle

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/dop251/goja"
)

//go:embed smogon_bundle.js
var smogonBundleJS string

const (
	defaultVMPoolSize = 1
	maxVMPoolSize     = 8
)

var (
	compiledProgram *goja.Program
	compileOnce     sync.Once
	compileErr      error
)

type vmInstance struct {
	rt   *goja.Runtime
	calc goja.Callable
}

// boundedVMPool maintains a fixed number of warm goja.Runtime slots instead of sync.Pool.
// Why: sync.Pool has no concurrency cap (16 concurrent requests spin up 16 heavy JS runtimes
// simultaneously) and gets evicted on every GC cycle under memory pressure, causing a
// CPU/OOM death spiral on 1C1G hosts. Slots hold nil until lazily initialized or after
// discarding a poisoned runtime.
type boundedVMPool struct {
	slots chan *vmInstance
}

func newBoundedVMPool(size int) *boundedVMPool {
	size = clampPoolSize(size)
	slots := make(chan *vmInstance, size)
	for i := 0; i < size; i++ {
		slots <- nil
	}
	return &boundedVMPool{slots: slots}
}

func clampPoolSize(size int) int {
	if size < 1 {
		return defaultVMPoolSize
	}
	if size > maxVMPoolSize {
		return maxVMPoolSize
	}
	return size
}

func resolveEnvPoolSize() int {
	raw := strings.TrimSpace(os.Getenv("BATTLE_VM_POOL_SIZE"))
	if raw == "" {
		return defaultVMPoolSize
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return defaultVMPoolSize
	}
	return clampPoolSize(n)
}

var (
	vmPoolMu   sync.RWMutex
	activePool *boundedVMPool
)

func getVMPool() *boundedVMPool {
	vmPoolMu.RLock()
	p := activePool
	vmPoolMu.RUnlock()
	if p != nil {
		return p
	}
	vmPoolMu.Lock()
	defer vmPoolMu.Unlock()
	if activePool == nil {
		activePool = newBoundedVMPool(resolveEnvPoolSize())
	}
	return activePool
}

// ConfigurePool replaces the active bounded goja VM pool with the requested slot count (clamped to 1..8).
// Call during process startup (or in tests) before traffic arrives.
func ConfigurePool(size int) int {
	clamped := clampPoolSize(size)
	vmPoolMu.Lock()
	activePool = newBoundedVMPool(clamped)
	vmPoolMu.Unlock()
	return clamped
}

// PoolSize returns the configured slot capacity of the active goja VM pool.
func PoolSize() int {
	return cap(getVMPool().slots)
}

func (p *boundedVMPool) acquire(ctx context.Context) (*vmInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var inst *vmInstance
	select {
	case inst = <-p.slots:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if inst != nil {
		return inst, nil
	}
	created, err := newVM()
	if err != nil {
		// Always return the slot even if initialization fails so capacity never leaks.
		p.slots <- nil
		return nil, err
	}
	return created, nil
}

func (p *boundedVMPool) release(inst *vmInstance, poisoned bool) {
	if poisoned || inst == nil {
		// Discard poisoned/interrupted VM and return an empty slot for lazy recreation.
		p.slots <- nil
		return
	}
	inst.rt.ClearInterrupt()
	p.slots <- inst
}

// Warmup compiles smogon_bundle.js and initializes one warm goja.Runtime in the active pool
// so the first user request avoids cold-start latency and memory spikes.
func Warmup(ctx context.Context) error {
	pool := getVMPool()
	inst, err := pool.acquire(ctx)
	if err != nil {
		return err
	}
	pool.release(inst, false)
	return nil
}

func getCompiledProgram() (*goja.Program, error) {
	compileOnce.Do(func() {
		compiledProgram, compileErr = goja.Compile("smogon_bundle.js", smogonBundleJS, false)
	})
	return compiledProgram, compileErr
}

func newVM() (*vmInstance, error) {
	prog, err := getCompiledProgram()
	if err != nil {
		return nil, fmt.Errorf("%w: compile smogon bundle: %v", ErrInternal, err)
	}
	rt := goja.New()
	if _, err := rt.RunProgram(prog); err != nil {
		return nil, fmt.Errorf("%w: init smogon bundle: %v", ErrInternal, err)
	}
	fnVal := rt.Get("__localdexCalc")
	fn, ok := goja.AssertFunction(fnVal)
	if !ok {
		return nil, fmt.Errorf("%w: __localdexCalc is not a function", ErrInternal)
	}
	return &vmInstance{rt: rt, calc: fn}, nil
}

// execCalcInVM runs __localdexCalc inside a single VM with ctx cancellation wired to rt.Interrupt
// and panic recovery.
// Why: runCalc is stateless and read-only, so a normal JS *goja.Exception (e.g. unsupported
// species in Gen 0 / Champions) does not corrupt globalThis and must keep the warm VM alive;
// destroying the VM on input errors would turn bad requests into a ~2s rebuild CPU DoS on 1C1G.
// Only cancellation/interruption, Go panics, or unexpected non-JS runtime errors mark the VM
// as poisoned so it is discarded and lazily recreated.
func execCalcInVM(ctx context.Context, inst *vmInstance, payloadBytes []byte) (jsResp *EngineResponse, poisoned bool, err error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, false, ctxErr
	}

	if ctx.Done() != nil {
		stopInterrupt := context.AfterFunc(ctx, func() {
			inst.rt.Interrupt("calculation cancelled")
		})
		defer func() {
			// If stopInterrupt returns false, the interrupt callback already ran or is in flight;
			// discard this VM so a late Interrupt call can never bleed into the next borrower.
			if !stopInterrupt() {
				poisoned = true
			}
		}()
	}

	defer func() {
		if r := recover(); r != nil {
			poisoned = true
			err = fmt.Errorf("%w: damage engine panic: %v", ErrInternal, r)
		}
	}()

	val, callErr := inst.calc(goja.Undefined(), inst.rt.ToValue(string(payloadBytes)))
	if callErr != nil {
		var interrupted *goja.InterruptedError
		if errors.As(callErr, &interrupted) {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, true, ctxErr
			}
			return nil, true, fmt.Errorf("伤害计算已中断")
		}
		var jsErr *goja.Exception
		if errors.As(callErr, &jsErr) && ctx.Err() == nil {
			return nil, false, fmt.Errorf("%s", jsErr.Value().String())
		}
		return nil, true, callErr
	}

	var parsed EngineResponse
	if uErr := json.Unmarshal([]byte(val.String()), &parsed); uErr != nil {
		return nil, false, fmt.Errorf("%w: unmarshal calc response: %v", ErrInternal, uErr)
	}
	return &parsed, false, nil
}

// Eval invokes __localdexCalc once using a warm VM from the bounded pool.
func Eval(ctx context.Context, req EngineRequest) (*EngineResponse, error) {
	payloadBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("%w: marshal calc request: %v", ErrInternal, err)
	}

	pool := getVMPool()
	inst, err := pool.acquire(ctx)
	if err != nil {
		return nil, err
	}
	jsResp, poisoned, err := execCalcInVM(ctx, inst, payloadBytes)
	pool.release(inst, poisoned)
	if err != nil {
		return nil, err
	}
	return jsResp, nil
}

// EvalBatch evaluates up to MaxBatchSize pre-assembled EngineRequests sequentially
// while holding a single warm VM slot, isolating per-item JS errors so one invalid item
// never aborts the batch and discarding/recreating the VM if an item poisons it.
func EvalBatch(ctx context.Context, reqs []EngineRequest) ([]EngineBatchItem, error) {
	if len(reqs) == 0 {
		return make([]EngineBatchItem, 0), nil
	}
	if len(reqs) > MaxBatchSize {
		return nil, fmt.Errorf("单次批量计算最多支持 %d 条", MaxBatchSize)
	}

	results := make([]EngineBatchItem, len(reqs))
	pool := getVMPool()
	inst, err := pool.acquire(ctx)
	if err != nil {
		return nil, err
	}
	poisoned := false
	defer func() {
		if inst != nil {
			pool.release(inst, poisoned)
		}
	}()

	for i := range reqs {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		payloadBytes, mErr := json.Marshal(reqs[i])
		if mErr != nil {
			results[i] = EngineBatchItem{Err: fmt.Errorf("%w: marshal calc request: %v", ErrInternal, mErr)}
			continue
		}

		if inst == nil {
			inst, err = pool.acquire(ctx)
			if err != nil {
				return nil, err
			}
			poisoned = false
		}

		jsResp, itemPoisoned, calcErr := execCalcInVM(ctx, inst, payloadBytes)
		if itemPoisoned {
			pool.release(inst, true)
			inst = nil
			poisoned = false
		}
		if calcErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			results[i] = EngineBatchItem{Err: calcErr}
			continue
		}
		results[i] = EngineBatchItem{Response: jsResp}
	}

	return results, nil
}
