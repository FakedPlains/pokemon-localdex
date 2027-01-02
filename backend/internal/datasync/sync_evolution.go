package datasync

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"golang.org/x/text/unicode/norm"
)

// ── Upstream Evolution Source Contract ──

type EvolutionSource interface {
	FetchEvolutionSteps(ctx context.Context, dexNumber int, nameZh, sourceURL string) ([]wiki52poke.EvolutionStep, error)
}

// ── Persistence Contract ──

type EvolutionSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx EvolutionSyncRepo) error) error
	ListAllPokemonForResolve(ctx context.Context) ([]store.PokemonModel, error)
	ListAllPokemonFormsWithMeta(ctx context.Context) ([]store.PokemonFormModel, error)
	ListEvolutionChainsOverlapping(ctx context.Context, chainID int, pokemonIDs []int) ([]int, []store.EvolutionChainModel, error)
	ReplaceEvolutionChainsByIDs(ctx context.Context, deleteChainIDs []int, newRows []store.EvolutionChainModel) (int, error)
}

type storeEvolutionSyncRepo struct{ *store.Store }

func (r *storeEvolutionSyncRepo) WithTx(ctx context.Context, fn func(tx EvolutionSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeEvolutionSyncRepo{Store: tx})
	})
}

type EvolutionSyncRequest struct {
	DexNumbers []int    `json:"dexNumbers,omitempty"`
	Names      []string `json:"names,omitempty"`
	StartDex   int      `json:"startDex,omitempty"`
	EndDex     int      `json:"endDex,omitempty"`
	Limit      int      `json:"limit,omitempty"`
	DryRun     bool     `json:"dryRun,omitempty"`
}

type EvolutionSyncSummary struct {
	DryRun        bool     `json:"dryRun,omitempty"`
	Matched       int      `json:"matched"`
	ChainsUpdated int      `json:"chainsUpdated"`
	StepsInserted int      `json:"stepsInserted"`
	SkippedEmpty  int      `json:"skippedEmpty,omitempty"`
	Errors        []string `json:"errors,omitempty"`
}

// EvolutionSyncService synchronizes canonical species evolution families into evolution_chains.
// Form-change transitions (Mega, Gigantamax, Primal, Fusion, Ultra-Burst) are NOT persisted here;
// they are derived dynamically at read time from pokemon_forms + items.
type EvolutionSyncService struct {
	repo   EvolutionSyncRepo
	source EvolutionSource
	logf   func(format string, args ...any)
}

func NewEvolutionSync(st *store.Store, source EvolutionSource) *EvolutionSyncService {
	return NewEvolutionSyncWithRepo(&storeEvolutionSyncRepo{Store: st}, source)
}

func NewEvolutionSyncWithRepo(repo EvolutionSyncRepo, source EvolutionSource) *EvolutionSyncService {
	return &EvolutionSyncService{
		repo:   repo,
		source: source,
		logf:   log.Printf,
	}
}

// Sync runs one atomic evolution family synchronization cycle.
func (s *EvolutionSyncService) Sync(ctx context.Context, req EvolutionSyncRequest) (*EvolutionSyncSummary, error) {
	if s.repo == nil || s.source == nil {
		return nil, fmt.Errorf("evolution sync repository and source are required")
	}
	summary := &EvolutionSyncSummary{DryRun: req.DryRun}

	pokes, err := s.repo.ListAllPokemonForResolve(ctx)
	if err != nil {
		return summary, fmt.Errorf("list pokemon: %w", err)
	}

	targets := filterPokemonModels(pokes, req.DexNumbers, req.Names, req.StartDex, req.EndDex, req.Limit)
	summary.Matched = len(targets)
	// Guard against empty targeted filters: return immediately with zero fetches or DB writes.
	if len(targets) == 0 {
		s.logf("[EVOLUTION-SYNC] matched=0 chains=0 steps=0 skippedEmpty=0 errors=0 dryRun=%v", req.DryRun)
		return summary, nil
	}

	forms, err := s.repo.ListAllPokemonFormsWithMeta(ctx)
	if err != nil {
		return summary, fmt.Errorf("list pokemon_forms: %w", err)
	}

	pokeIDByName := make(map[string]int, len(pokes))
	for _, p := range pokes {
		pokeIDByName[strings.TrimSpace(norm.NFKC.String(p.NameZh))] = p.ID
	}
	formsByPID := make(map[int][]store.PokemonFormModel, len(pokes))
	defaultFormIDs := make(map[int]bool, len(pokes))
	for _, f := range forms {
		formsByPID[f.PokemonID] = append(formsByPID[f.PokemonID], f)
		if f.IsDefault == 1 {
			defaultFormIDs[f.ID] = true
		}
	}

	var collected []store.EvolutionChainModel
	for _, p := range targets {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		steps, err := s.source.FetchEvolutionSteps(ctx, p.ID, p.NameZh, derefStr(p.SourceURL))
		if err != nil {
			recordSyncError(s.logf, "EVOLUTION-SYNC", &summary.Errors, fmt.Sprintf("#%d %s: %v", p.ID, p.NameZh, err))
			continue
		}

		rows := make([]store.EvolutionChainModel, 0, len(steps))
		for _, step := range steps {
			fromID, okFrom := pokeIDByName[strings.TrimSpace(norm.NFKC.String(step.FromName))]
			toID, okTo := pokeIDByName[strings.TrimSpace(norm.NFKC.String(step.ToName))]
			// Only persist valid cross-species directed edges; form-change self-loops are derived on read.
			if !okFrom || !okTo || fromID <= 0 || toID <= 0 || fromID == toID {
				continue
			}
			fid := fromID
			fromFormID := canonicalizeEvolutionFormID(resolveEvolutionFormID(formsByPID, &fid, step.FromForm), defaultFormIDs)
			toFormID := canonicalizeEvolutionFormID(resolveEvolutionFormID(formsByPID, &toID, step.ToForm), defaultFormIDs)
			stage := step.Stage
			if stage < 0 {
				stage = 0
			}
			rows = append(rows, store.EvolutionChainModel{
				FromPokemonID:      &fid,
				ToPokemonID:        toID,
				FromFormID:         fromFormID,
				ToFormID:           toFormID,
				Stage:              stage,
				EvolutionMethod:    nullableStringPtr(step.Method),
				EvolutionCondition: nullableStringPtr(step.Condition),
				EvolutionItem:      nullableStringPtr(step.Item),
				EvolutionLevel:     step.Level,
				Notes:              nullableStringPtr(step.Notes),
			})
		}

		// Protect existing DB chains from being wiped when upstream parsing yields 0 rows.
		if len(rows) == 0 {
			summary.SkippedEmpty++
			continue
		}
		collected = append(collected, rows...)
	}

	families := groupEvolutionFamilies(collected)
	for _, fam := range families {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		if req.DryRun {
			summary.ChainsUpdated++
			summary.StepsInserted += len(fam.rows)
			continue
		}

		inserted := 0
		if err := s.repo.WithTx(ctx, func(tx EvolutionSyncRepo) error {
			// Load existing overlapping family rows inside the same transaction and perform a
			// non-destructive edge merge so targeted/incremental syncs (e.g. regional branch
			// Clodsire #980 or a Gen 10 new evolution) and partial fetch failures never wipe
			// untouched sibling branches (e.g. Wooper -> Quagsire).
			affectedChainIDs, existingRows, err := tx.ListEvolutionChainsOverlapping(ctx, fam.chainID, fam.memberPIDs)
			if err != nil {
				return err
			}
			mergedFamilies := mergeEvolutionFamilyRows(existingRows, fam.rows, defaultFormIDs)
			deleteIDs := append([]int(nil), affectedChainIDs...)
			var toWrite []store.EvolutionChainModel
			for _, mf := range mergedFamilies {
				deleteIDs = append(deleteIDs, mf.chainID)
				toWrite = append(toWrite, mf.rows...)
			}
			if len(toWrite) == 0 {
				return nil
			}
			n, err := tx.ReplaceEvolutionChainsByIDs(ctx, deleteIDs, toWrite)
			if err != nil {
				return err
			}
			inserted = n
			return nil
		}); err != nil {
			recordSyncError(s.logf, "EVOLUTION-SYNC", &summary.Errors, fmt.Sprintf("chain #%d: %v", fam.chainID, err))
			continue
		}
		summary.ChainsUpdated++
		summary.StepsInserted += inserted
	}

	s.logf("[EVOLUTION-SYNC] matched=%d chains=%d steps=%d skippedEmpty=%d errors=%d dryRun=%v",
		summary.Matched, summary.ChainsUpdated, summary.StepsInserted, summary.SkippedEmpty, len(summary.Errors), req.DryRun)
	return summary, nil
}

// ── Family Deduplication & Canonical chain_id Grouping ──

type evoEdgeKey struct {
	fromPID int
	fromFID int
	toPID   int
	toFID   int
}

type evolutionFamily struct {
	chainID    int
	memberPIDs []int
	rows       []store.EvolutionChainModel
}

// groupEvolutionFamilies deduplicates collected directed edges globally and partitions them into
// undirected connected components. Each component receives canonical chain_id = min(pokemon_id).
func groupEvolutionFamilies(raw []store.EvolutionChainModel) []evolutionFamily {
	if len(raw) == 0 {
		return nil
	}

	// Step 1: global edge deduplication preferring rows with richer metadata.
	bestByKey := make(map[evoEdgeKey]store.EvolutionChainModel, len(raw))
	for _, r := range raw {
		if r.FromPokemonID == nil || *r.FromPokemonID <= 0 || r.ToPokemonID <= 0 || *r.FromPokemonID == r.ToPokemonID {
			continue
		}
		k := evoEdgeKey{
			fromPID: *r.FromPokemonID,
			fromFID: intPtrVal(r.FromFormID),
			toPID:   r.ToPokemonID,
			toFID:   intPtrVal(r.ToFormID),
		}
		if prev, exists := bestByKey[k]; !exists || evolutionEdgeScore(r) > evolutionEdgeScore(prev) {
			bestByKey[k] = r
		}
	}
	if len(bestByKey) == 0 {
		return nil
	}
	return buildEvolutionFamiliesFromUnique(bestByKey)
}

// mergeEvolutionFamilyRows overlays freshly parsed edges onto existing DB rows of overlapping
// families and recomputes canonical connected-component chain_ids = min(pokemon_id).
// Existing sibling branches not present in freshRows are preserved verbatim, while matched
// directed edges are refreshed with the latest upstream metadata.
func mergeEvolutionFamilyRows(
	existingRows []store.EvolutionChainModel,
	freshRows []store.EvolutionChainModel,
	defaultFormIDs map[int]bool,
) []evolutionFamily {
	merged := make(map[evoEdgeKey]store.EvolutionChainModel, len(existingRows)+len(freshRows))
	for _, r := range existingRows {
		if r.FromPokemonID == nil || *r.FromPokemonID <= 0 || r.ToPokemonID <= 0 || *r.FromPokemonID == r.ToPokemonID {
			continue
		}
		if isLegacyFormChangeMethod(derefStr(r.EvolutionMethod)) {
			continue
		}
		r.FromFormID = canonicalizeEvolutionFormID(r.FromFormID, defaultFormIDs)
		r.ToFormID = canonicalizeEvolutionFormID(r.ToFormID, defaultFormIDs)
		k := evoEdgeKey{
			fromPID: *r.FromPokemonID,
			fromFID: intPtrVal(r.FromFormID),
			toPID:   r.ToPokemonID,
			toFID:   intPtrVal(r.ToFormID),
		}
		if prev, exists := merged[k]; !exists || evolutionEdgeScore(r) > evolutionEdgeScore(prev) {
			merged[k] = r
		}
	}
	for _, r := range freshRows {
		if r.FromPokemonID == nil || *r.FromPokemonID <= 0 || r.ToPokemonID <= 0 || *r.FromPokemonID == r.ToPokemonID {
			continue
		}
		r.FromFormID = canonicalizeEvolutionFormID(r.FromFormID, defaultFormIDs)
		r.ToFormID = canonicalizeEvolutionFormID(r.ToFormID, defaultFormIDs)
		k := evoEdgeKey{
			fromPID: *r.FromPokemonID,
			fromFID: intPtrVal(r.FromFormID),
			toPID:   r.ToPokemonID,
			toFID:   intPtrVal(r.ToFormID),
		}
		merged[k] = r
	}
	if len(merged) == 0 {
		return nil
	}
	return buildEvolutionFamiliesFromUnique(merged)
}

func isLegacyFormChangeMethod(method string) bool {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "mega", "gigantamax", "primal", "fusion", "ultra-burst":
		return true
	default:
		return false
	}
}

func buildEvolutionFamiliesFromUnique(bestByKey map[evoEdgeKey]store.EvolutionChainModel) []evolutionFamily {
	// Step 2: Union-Find over species IDs so every connected family collapses to its min pokemon_id.
	parent := make(map[int]int, len(bestByKey)*2)
	var find func(int) int
	find = func(x int) int {
		p, ok := parent[x]
		if !ok {
			parent[x] = x
			return x
		}
		if p != x {
			parent[x] = find(p)
		}
		return parent[x]
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}

	for _, r := range bestByKey {
		union(*r.FromPokemonID, r.ToPokemonID)
	}

	edgesByChain := make(map[int][]store.EvolutionChainModel)
	membersByChain := make(map[int]map[int]bool)
	for _, r := range bestByKey {
		cid := find(*r.FromPokemonID)
		edgesByChain[cid] = append(edgesByChain[cid], r)
		if membersByChain[cid] == nil {
			membersByChain[cid] = make(map[int]bool)
		}
		membersByChain[cid][*r.FromPokemonID] = true
		membersByChain[cid][r.ToPokemonID] = true
	}

	chainIDs := make([]int, 0, len(edgesByChain))
	for cid := range edgesByChain {
		chainIDs = append(chainIDs, cid)
	}
	sort.Ints(chainIDs)

	families := make([]evolutionFamily, 0, len(chainIDs))
	for _, cid := range chainIDs {
		rows := edgesByChain[cid]
		normalizeMissingEvolutionStages(rows)
		sort.Slice(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if a.Stage != b.Stage {
				return a.Stage < b.Stage
			}
			if *a.FromPokemonID != *b.FromPokemonID {
				return *a.FromPokemonID < *b.FromPokemonID
			}
			if af, bf := intPtrVal(a.FromFormID), intPtrVal(b.FromFormID); af != bf {
				return af < bf
			}
			if a.ToPokemonID != b.ToPokemonID {
				return a.ToPokemonID < b.ToPokemonID
			}
			return intPtrVal(a.ToFormID) < intPtrVal(b.ToFormID)
		})
		for i := range rows {
			rows[i].ChainID = cid
			rows[i].SortOrder = i + 1
		}

		members := make([]int, 0, len(membersByChain[cid]))
		for pid := range membersByChain[cid] {
			members = append(members, pid)
		}
		sort.Ints(members)

		families = append(families, evolutionFamily{
			chainID:    cid,
			memberPIDs: members,
			rows:       rows,
		})
	}
	return families
}

// normalizeMissingEvolutionStages backfills Stage <= 0 edges via BFS depth from in-degree-0 roots
// when 52Poké omits explicit stage labels on an evolution cell.
func normalizeMissingEvolutionStages(rows []store.EvolutionChainModel) {
	needsFix := false
	for _, r := range rows {
		if r.Stage <= 0 {
			needsFix = true
			break
		}
	}
	if !needsFix {
		return
	}

	inDeg := make(map[int]int, len(rows)*2)
	adj := make(map[int][]int, len(rows))
	for _, r := range rows {
		fromPID := *r.FromPokemonID
		if _, ok := inDeg[fromPID]; !ok {
			inDeg[fromPID] = 0
		}
		inDeg[r.ToPokemonID]++
		adj[fromPID] = append(adj[fromPID], r.ToPokemonID)
	}

	depth := make(map[int]int, len(inDeg))
	var queue []int
	for pid, deg := range inDeg {
		if deg == 0 {
			depth[pid] = 0
			queue = append(queue, pid)
		}
	}
	sort.Ints(queue)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nxt := range adj[cur] {
			if _, seen := depth[nxt]; !seen {
				depth[nxt] = depth[cur] + 1
				queue = append(queue, nxt)
			}
		}
	}

	for i := range rows {
		if rows[i].Stage <= 0 {
			if d, ok := depth[rows[i].ToPokemonID]; ok && d > 0 {
				rows[i].Stage = d
			} else {
				rows[i].Stage = 1
			}
		}
	}
}

func evolutionEdgeScore(r store.EvolutionChainModel) int {
	score := 0
	if strings.TrimSpace(derefStr(r.EvolutionCondition)) != "" {
		score += 16
	}
	if r.EvolutionLevel != nil {
		score += 8
	}
	if strings.TrimSpace(derefStr(r.EvolutionItem)) != "" {
		score += 4
	}
	if m := strings.TrimSpace(derefStr(r.EvolutionMethod)); m != "" && m != "other" {
		score += 2
	}
	if r.Stage > 0 {
		score += 1
	}
	return score
}

func intPtrVal(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func canonicalizeEvolutionFormID(formID *int, defaultFormIDs map[int]bool) *int {
	if formID == nil || *formID <= 0 || defaultFormIDs[*formID] {
		return nil
	}
	return formID
}

func filterPokemonModels(
	pokes []store.PokemonModel,
	dexNumbers []int,
	names []string,
	startDex, endDex, limit int,
) []store.PokemonModel {
	dexSet := make(map[int]bool, len(dexNumbers))
	for _, d := range dexNumbers {
		if d > 0 {
			dexSet[d] = true
		}
	}
	_, nameSet := normalizeTargetNames(names)
	// Fail closed when any non-empty filter slice is supplied so all-invalid dexNumbers (<= 0)
	// or blank names never silently degrade into a full-Pokédex scan.
	hasFilter := len(dexNumbers) > 0 || len(names) > 0 || startDex > 0 || endDex > 0

	out := make([]store.PokemonModel, 0, len(pokes))
	for _, p := range pokes {
		if hasFilter {
			normName := strings.TrimSpace(norm.NFKC.String(p.NameZh))
			inRange := (startDex > 0 || endDex > 0) &&
				(startDex <= 0 || p.ID >= startDex) &&
				(endDex <= 0 || p.ID <= endDex)
			if !dexSet[p.ID] && !nameSet[normName] && !inRange {
				continue
			}
		}
		out = append(out, p)
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func resolveEvolutionFormID(formsByPID map[int][]store.PokemonFormModel, pokemonID *int, formName string) *int {
	if pokemonID == nil || strings.TrimSpace(formName) == "" {
		return nil
	}
	list := formsByPID[*pokemonID]
	if len(list) == 0 {
		return nil
	}
	label := strings.TrimSpace(norm.NFKC.String(formName))
	for _, f := range list {
		if f.FormType == label || f.NameZh == label || derefStr(f.DisplayNameZh) == label {
			id := f.ID
			return &id
		}
	}
	prefix := strings.ReplaceAll(label, "的样子", "")
	if prefix != "" && prefix != label {
		for _, f := range list {
			if f.IsDefault == 0 && (strings.Contains(f.NameZh, prefix) || strings.Contains(derefStr(f.DisplayNameZh), prefix)) {
				id := f.ID
				return &id
			}
		}
	}
	for _, f := range list {
		if f.IsDefault == 0 && (strings.Contains(f.NameZh, label) || strings.Contains(derefStr(f.DisplayNameZh), label)) {
			id := f.ID
			return &id
		}
	}
	var nonDef []store.PokemonFormModel
	for _, f := range list {
		if f.IsDefault == 0 {
			nonDef = append(nonDef, f)
		}
	}
	if len(nonDef) == 1 {
		id := nonDef[0].ID
		return &id
	}
	for _, f := range list {
		if f.IsDefault == 1 {
			id := f.ID
			return &id
		}
	}
	id := list[0].ID
	return &id
}
