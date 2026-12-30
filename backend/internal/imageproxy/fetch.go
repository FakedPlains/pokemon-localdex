package imageproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

func isTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func classifyUpstreamReadError(prefix string, err error) error {
	if isTimeoutError(err) {
		return newProxyError(ErrTimeout, fmt.Sprintf("%s: %v", prefix, err), err)
	}
	return newProxyError(ErrUpstream, fmt.Sprintf("%s: %v", prefix, err), err)
}

type inflightFetch struct {
	done chan struct{}
	res  *Result
	err  error

	// Protected by Proxy.mu so cancellation while queued on upstreamSem only
	// aborts when every active waiter has disconnected.
	waiters      int
	startedFetch bool
	cancelQueue  context.CancelFunc
}

func (p *Proxy) fetch(ctx context.Context, key, etag, normalized string) (*Result, error) {
	p.mu.Lock()
	if existing, ok := p.inflight[key]; ok {
		existing.waiters++
		p.mu.Unlock()
		return p.waitForFlight(ctx, key, existing)
	}
	queueCtx, cancelQueue := context.WithTimeout(context.Background(), p.semWaitTimeout)
	flight := &inflightFetch{
		done:        make(chan struct{}),
		waiters:     1,
		cancelQueue: cancelQueue,
	}
	p.inflight[key] = flight
	p.mu.Unlock()

	// Run the shared flight in its own goroutine detached from any single caller's ctx
	// so the first caller cancelling while queued on upstreamSem never fails other waiters.
	go p.runFlight(flight, queueCtx, key, etag, normalized)

	return p.waitForFlight(ctx, key, flight)
}

func (p *Proxy) waitForFlight(ctx context.Context, key string, flight *inflightFetch) (*Result, error) {
	select {
	case <-flight.done:
		return flight.res, flight.err
	case <-ctx.Done():
		var cancelFn context.CancelFunc
		p.mu.Lock()
		flight.waiters--
		if flight.waiters <= 0 && !flight.startedFetch {
			// Every waiter abandoned before upstream fetch started: remove from inflight
			// atomically under lock so no new caller attaches to a doomed queue wait.
			if p.inflight[key] == flight {
				delete(p.inflight, key)
			}
			cancelFn = flight.cancelQueue
		}
		p.mu.Unlock()
		if cancelFn != nil {
			cancelFn()
		}
		return nil, newProxyError(ErrTimeout, ctx.Err().Error(), ctx.Err())
	}
}

func (p *Proxy) runFlight(flight *inflightFetch, queueCtx context.Context, key, etag, normalized string) {
	defer func() {
		p.mu.Lock()
		if p.inflight[key] == flight {
			delete(p.inflight, key)
		}
		cancelFn := flight.cancelQueue
		p.mu.Unlock()
		if cancelFn != nil {
			cancelFn()
		}
		close(flight.done)
	}()

	// Re-check disk and negative caches after acquiring flight ownership.
	if meta, ok := p.peekDiskCache(key, etag); ok {
		p.maybeTouchDiskCache(meta)
		flight.res = meta.toResult()
		return
	}
	if msg, ok := p.negCache.get(key); ok {
		flight.err = newProxyError(ErrNotFound, msg, nil)
		return
	}

	// Bound concurrent upstream fetches so cold-cache grid loads cannot spike Go heap.
	select {
	case p.upstreamSem <- struct{}{}:
		defer func() { <-p.upstreamSem }()
	case <-queueCtx.Done():
		flight.err = newProxyError(ErrTimeout, queueCtx.Err().Error(), queueCtx.Err())
		return
	}

	p.mu.Lock()
	flight.startedFetch = true
	p.mu.Unlock()

	// Once semaphore is acquired, run with a detached timeout so completed fetches
	// populate disk cache even if one caller disconnects mid-download.
	fetchCtx, cancel := context.WithTimeout(context.Background(), p.upstreamTimeout)
	defer cancel()

	flight.res, flight.err = p.downloadUpstream(fetchCtx, key, etag, normalized)
}

func (p *Proxy) downloadUpstream(ctx context.Context, key, etag, normalized string) (*Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized, nil)
	if err != nil {
		return nil, newProxyError(ErrInvalidURL, err.Error(), err)
	}
	applyUpstreamHeaders(req)

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, classifyUpstreamReadError("upstream fetch failed", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		errMsg := "upstream image not found"
		p.negCache.set(key, errMsg, p.negCacheTTL)
		return nil, newProxyError(ErrNotFound, errMsg, nil)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, newProxyError(ErrUpstream, fmt.Sprintf("upstream returned status %d", resp.StatusCode), nil)
	}

	// Fast-reject oversized responses before reading any body bytes.
	if resp.ContentLength > MaxImageBytes {
		return nil, newProxyError(ErrUpstream, errExceedsLimit.Error(), errExceedsLimit)
	}

	// Sniff leading 512 bytes first so HTML/SVG/non-image responses are rejected immediately
	// without downloading up to 10 MiB into memory or disk.
	var headerBuf [512]byte
	headN, headErr := io.ReadFull(resp.Body, headerBuf[:])
	if headErr != nil && !errors.Is(headErr, io.EOF) && !errors.Is(headErr, io.ErrUnexpectedEOF) {
		return nil, classifyUpstreamReadError("read upstream image failed", headErr)
	}
	if headN == 0 {
		return nil, newProxyError(ErrUpstream, "upstream returned empty body", nil)
	}

	ct, ok := detectSafeContentType(headerBuf[:headN])
	if !ok {
		upstreamCT := strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0])
		return nil, newProxyError(
			ErrUpstream,
			fmt.Sprintf("upstream returned unsupported or non-image content (header=%q)", upstreamCT),
			nil,
		)
	}

	hasMore := headErr == nil
	if p.cacheDir != "" {
		meta, streamErr := p.streamToDisk(key, etag, ct, headerBuf[:headN], resp.Body, hasMore)
		if streamErr != nil {
			if isTimeoutError(streamErr) {
				return nil, newProxyError(ErrTimeout, streamErr.Error(), streamErr)
			}
			return nil, newProxyError(ErrUpstream, streamErr.Error(), streamErr)
		}
		p.negCache.delete(key)
		return meta.toResult(), nil
	}

	return p.readIntoMemory(key, etag, ct, headerBuf[:headN], resp.Body, hasMore)
}

func (p *Proxy) readIntoMemory(key, etag, ct string, head []byte, body io.Reader, hasMore bool) (*Result, error) {
	data := make([]byte, len(head))
	copy(data, head)
	if hasMore {
		remainLimit := int64(MaxImageBytes) - int64(len(head)) + 1
		rest, err := io.ReadAll(io.LimitReader(body, remainLimit))
		if err != nil {
			return nil, classifyUpstreamReadError("read upstream image failed", err)
		}
		data = append(data, rest...)
		if len(data) > MaxImageBytes {
			return nil, newProxyError(ErrUpstream, errExceedsLimit.Error(), errExceedsLimit)
		}
	}
	p.negCache.delete(key)
	return &Result{
		ContentType: ct,
		ETag:        etag,
		Size:        int64(len(data)),
		data:        data,
	}, nil
}
