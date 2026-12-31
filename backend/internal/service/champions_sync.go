package service

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

const (
	// DefaultChampionsSyncLeadDays is the default number of days before the latest
	// season/regulation end_at when scheduled syncing wakes up and checks upstream.
	DefaultChampionsSyncLeadDays = 3

	// shrinkGuardMinExisting prevents false positives on small fixture/early tables.
	shrinkGuardMinExisting = 20
)

// ── Upstream Champions Source Contract (Dependency Inversion) ──

type ChampionsPageMeta struct {
	URL       string
	Title     string
	FetchedAt *time.Time
}

type ChampionsSeasonInput struct {
	SeasonCode     string
	RegulationCode string
	StartAt        *time.Time
	EndAt          *time.Time
}

type ChampionsPokemonInput struct {
	DexNumber        *int
	MSPCode          string
	FormCode         string
	InferredFormType string
	NameZh           string
	SortOrder        int
}

type ChampionsRegulationInput struct {
	RegulationCode string
	Name           string
	StartAt        *time.Time
	EndAt          *time.Time
	SpecialFeature string
	HeldItemRule   string
	BattleTime     string
	Pokemon        []ChampionsPokemonInput
}

type ChampionsItemInput struct {
	NameZh       string
	IsBattleItem bool
	SortOrder    int
}

type ChampionsSeasonsSnapshot struct {
	Seasons []ChampionsSeasonInput
	Meta    ChampionsPageMeta
}

type ChampionsRegulationsSnapshot struct {
	Regulations []ChampionsRegulationInput
	Meta        ChampionsPageMeta
}

type ChampionsItemsSnapshot struct {
	Items []ChampionsItemInput
	Meta  ChampionsPageMeta
}

// ChampionsSource abstracts fetching and parsing Champions metadata from 52Poké Wiki.
type ChampionsSource interface {
	FetchSeasons(ctx context.Context) (*ChampionsSeasonsSnapshot, error)
	FetchRegulations(ctx context.Context) (*ChampionsRegulationsSnapshot, error)
	FetchItems(ctx context.Context) (*ChampionsItemsSnapshot, error)
}

// ── Persistence Contract ──

type ChampionsSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx ChampionsSyncRepo) error) error

	FindLatestChampionsSeasonEndAt(ctx context.Context) (*time.Time, error)
	FindLatestChampionsRegulationEndAt(ctx context.Context) (*time.Time, error)

	ListChampionsSeasons(ctx context.Context) ([]store.ChampionsSeasonModel, error)
	ListAllChampionsRegulations(ctx context.Context) ([]store.ChampionsRegulationModel, error)
	CountChampionsRegulationPokemonByRegIDs(ctx context.Context, regIDs []int) (map[int]int, error)
	ListChampionsRegulationPokemonByRegIDs(ctx context.Context, regIDs []int) ([]store.ChampionsRegulationPokemonModel, error)
	ListChampionsRegulationItemsByRegIDs(ctx context.Context, regIDs []int) ([]store.ChampionsRegulationItemModel, error)

	ListAllPokemonForResolve(ctx context.Context) ([]store.PokemonModel, error)
	ListAllPokemonFormsForResolve(ctx context.Context) ([]store.PokemonFormModel, error)
	ListAllItemsForResolve(ctx context.Context) ([]store.ItemModel, error)
	ListAllAbilitiesForResolve(ctx context.Context) ([]store.AbilityModel, error)
	ListFormAbilitiesByFormIDs(ctx context.Context, formIDs []int, currentOnly bool) ([]store.PokemonFormAbilityModel, error)

	UpsertChampionsRegulation(ctx context.Context, row *store.ChampionsRegulationModel) (int, error)
	UpsertChampionsSeasons(ctx context.Context, rows []store.ChampionsSeasonModel) (int, error)
	UpsertAndPruneChampionsRegulationPokemon(ctx context.Context, regID int, rows []store.ChampionsRegulationPokemonModel) (int, error)
	UpsertAndPruneChampionsRegulationItems(ctx context.Context, regID int, rows []store.ChampionsRegulationItemModel) (int, error)
}

type storeChampionsRepo struct {
	*store.Store
}

func (r *storeChampionsRepo) WithTx(ctx context.Context, fn func(tx ChampionsSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeChampionsRepo{Store: tx})
	})
}

// ── Request & Summary DTOs ──

type ChampionsSyncRequest struct {
	Scopes       string // regulations, items, or both (empty = regulations,items). Seasons are rejected.
	LeadDays     int    // days before latest regulation end_at to open sync window (default 3)
	IgnoreWindow bool   // bypass dynamic end_at window check (true for manual triggers / CLI)
	Force        bool   // write even when in-memory diff reports unchanged
	AllowShrink  bool   // allow >50% shrink in pokemon/item pools
	DryRun       bool
}

type ChampionsWindowDecision struct {
	LeadDays              int    `json:"leadDays"`
	IgnoreWindow          bool   `json:"ignoreWindow"`
	LatestRegulationEndAt string `json:"latestRegulationEndAt,omitempty"`
	RegulationWindowStart string `json:"regulationWindowStart,omitempty"`
	RegulationsDue        bool   `json:"regulationsDue"`
}

type ChampionsCountDiff struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

type ChampionsRegulationsSyncStat struct {
	Fetched     int                           `json:"fetched"`
	Added       []string                      `json:"added,omitempty"`
	Updated     []string                      `json:"updated,omitempty"`
	PokemonDiff map[string]ChampionsCountDiff `json:"pokemonDiff,omitempty"`
}

type ChampionsItemsSyncStat struct {
	Fetched   int      `json:"fetched"`
	Linked    int      `json:"linked"`
	Unmatched []string `json:"unmatched,omitempty"`
}

type ChampionsSyncSummary struct {
	Changed              bool                          `json:"changed"`
	SkippedOutsideWindow bool                          `json:"skippedOutsideWindow,omitempty"`
	SkippedUnchanged     bool                          `json:"skippedUnchanged,omitempty"`
	DryRun               bool                          `json:"dryRun,omitempty"`
	RequestedScopes      []string                      `json:"requestedScopes"`
	ExecutedScopes       []string                      `json:"executedScopes,omitempty"`
	Window               ChampionsWindowDecision       `json:"window"`
	Regulations          *ChampionsRegulationsSyncStat `json:"regulations,omitempty"`
	Items                *ChampionsItemsSyncStat       `json:"items,omitempty"`
	UnmatchedPokemon     []string                      `json:"unmatchedPokemon,omitempty"`
}

// ValidateChampionsSyncScopes parses and strictly validates a comma-separated scope list.
func ValidateChampionsSyncScopes(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(strings.ToLower(raw))
	all := []string{"seasons", "regulations", "items"}
	if trimmed == "" || trimmed == "all" {
		return all, nil
	}
	seen := make(map[string]bool, 3)
	out := make([]string, 0, 3)
	for _, part := range strings.Split(trimmed, ",") {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		switch tok {
		case "all":
			for _, x := range all {
				if !seen[x] {
					seen[x] = true
					out = append(out, x)
				}
			}
		case "seasons", "regulations", "items":
			if !seen[tok] {
				seen[tok] = true
				out = append(out, tok)
			}
		default:
			return nil, fmt.Errorf("invalid champions sync scope %q (expected seasons, regulations, items, or all)", tok)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("invalid champions sync scope %q (expected seasons, regulations, items, or all)", raw)
	}
	return out, nil
}

// ── ChampionsSyncService ──

type ChampionsSyncService struct {
	repo   ChampionsSyncRepo
	source ChampionsSource
	nowFn  func() time.Time
	logf   func(format string, args ...any)
}

func NewChampionsSync(st *store.Store, src ChampionsSource) *ChampionsSyncService {
	var repo ChampionsSyncRepo
	if st != nil {
		repo = &storeChampionsRepo{Store: st}
	}
	return NewChampionsSyncWithRepo(repo, src)
}

func NewChampionsSyncWithRepo(repo ChampionsSyncRepo, src ChampionsSource) *ChampionsSyncService {
	return &ChampionsSyncService{
		repo:   repo,
		source: src,
		nowFn:  utils.NowShanghai,
		logf:   log.Printf,
	}
}

func hasScope(scopes []string, target string) bool {
	return slices.Contains(scopes, target)
}

type preparedChampionsReg struct {
	model   store.ChampionsRegulationModel
	pokemon []store.ChampionsRegulationPokemonModel
	isNew   bool
	changed bool
}

type championsExistingPools struct {
	pokeByRegID        map[int][]store.ChampionsRegulationPokemonModel
	itemByRegID        map[int][]store.ChampionsRegulationItemModel
	itemRegIDs         []int
	itemTargetRegCodes map[string]bool
	resolver           *championsSyncResolver
}

func (s *ChampionsSyncService) fetchChampionsSnapshots(
	ctx context.Context,
	wantRegulations bool,
	wantItems bool,
	summary *ChampionsSyncSummary,
) (*ChampionsRegulationsSnapshot, *ChampionsItemsSnapshot, error) {
	var (
		regsSnap  *ChampionsRegulationsSnapshot
		itemsSnap *ChampionsItemsSnapshot
		err       error
	)
	if wantRegulations {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		regsSnap, err = s.source.FetchRegulations(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("fetch champions regulations: %w", err)
		}
		if len(regsSnap.Regulations) == 0 {
			return nil, nil, fmt.Errorf("champions regulations safety guard: parsed 0 regulations from upstream")
		}
		summary.ExecutedScopes = append(summary.ExecutedScopes, "regulations")
	}

	if wantItems {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		itemsSnap, err = s.source.FetchItems(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("fetch champions items: %w", err)
		}
		if len(itemsSnap.Items) == 0 {
			return nil, nil, fmt.Errorf("champions items safety guard: parsed 0 items from upstream")
		}
		summary.ExecutedScopes = append(summary.ExecutedScopes, "items")
	}

	return regsSnap, itemsSnap, nil
}

func (s *ChampionsSyncService) loadScopedExistingData(
	ctx context.Context,
	existingRegs []store.ChampionsRegulationModel,
	existingRegIDByCode map[string]int,
	regsSnap *ChampionsRegulationsSnapshot,
	itemsSnap *ChampionsItemsSnapshot,
	now time.Time,
) (*championsExistingPools, error) {
	pools := &championsExistingPools{
		pokeByRegID: make(map[int][]store.ChampionsRegulationPokemonModel),
		itemByRegID: make(map[int][]store.ChampionsRegulationItemModel),
	}

	if regsSnap != nil {
		pokeTargetRegIDs := make([]int, 0, len(regsSnap.Regulations))
		for _, reg := range regsSnap.Regulations {
			if id, ok := existingRegIDByCode[reg.RegulationCode]; ok {
				pokeTargetRegIDs = append(pokeTargetRegIDs, id)
			}
		}
		if len(pokeTargetRegIDs) > 0 {
			rows, err := s.repo.ListChampionsRegulationPokemonByRegIDs(ctx, pokeTargetRegIDs)
			if err != nil {
				return nil, fmt.Errorf("list existing champions_regulation_pokemon: %w", err)
			}
			for _, row := range rows {
				pools.pokeByRegID[row.RegulationID] = append(pools.pokeByRegID[row.RegulationID], row)
			}
		}
	}

	if itemsSnap != nil {
		if regsSnap != nil {
			// Global Champions items page reflects the current pool; apply it only to newly added
			// or active regulations so archived regulations keep their historical item pools intact.
			pools.itemTargetRegCodes = selectItemTargetRegulationCodes(regsSnap, existingRegIDByCode, now)
			for _, reg := range regsSnap.Regulations {
				if !pools.itemTargetRegCodes[reg.RegulationCode] {
					continue
				}
				if id, ok := existingRegIDByCode[reg.RegulationCode]; ok {
					pools.itemRegIDs = append(pools.itemRegIDs, id)
				}
			}
		} else {
			pools.itemRegIDs = activeRegulationIDs(existingRegs, now)
		}
		if len(pools.itemRegIDs) > 0 {
			rows, err := s.repo.ListChampionsRegulationItemsByRegIDs(ctx, pools.itemRegIDs)
			if err != nil {
				return nil, fmt.Errorf("list existing champions_regulation_items: %w", err)
			}
			for _, row := range rows {
				pools.itemByRegID[row.RegulationID] = append(pools.itemByRegID[row.RegulationID], row)
			}
		}
	}

	if regsSnap != nil || itemsSnap != nil {
		resolver, err := loadChampionsSyncResolver(ctx, s.repo)
		if err != nil {
			return nil, fmt.Errorf("load champions sync resolver: %w", err)
		}
		pools.resolver = resolver
	}

	return pools, nil
}

func prepareRegulationChanges(
	regsSnap *ChampionsRegulationsSnapshot,
	existingRegByCode map[string]store.ChampionsRegulationModel,
	existingPokeByRegID map[int][]store.ChampionsRegulationPokemonModel,
	resolver *championsSyncResolver,
	allowShrink bool,
) ([]preparedChampionsReg, *ChampionsRegulationsSyncStat, []string, bool, error) {
	regStat := &ChampionsRegulationsSyncStat{
		Fetched:     len(regsSnap.Regulations),
		PokemonDiff: make(map[string]ChampionsCountDiff),
	}
	regURL := nullableStringPtr(regsSnap.Meta.URL)
	regTitle := nullableStringPtr(regsSnap.Meta.Title)
	regFetched := utils.NormalizeTimePtrShanghai(regsSnap.Meta.FetchedAt)

	var (
		preparedRegs   []preparedChampionsReg
		unmatchedPokes []string
		unmatchedSeen  = make(map[string]bool)
		anyChanged     bool
	)

	for _, reg := range regsSnap.Regulations {
		existing, exists := existingRegByCode[reg.RegulationCode]
		beforeCount := 0
		if exists {
			beforeCount = len(existingPokeByRegID[existing.ID])
		}
		if !allowShrink && beforeCount >= shrinkGuardMinExisting && len(reg.Pokemon)*2 < beforeCount {
			return nil, nil, nil, false, fmt.Errorf(
				"champions regulation %s shrink guard triggered: pokemon count dropped from %d to %d (pass allowShrink=true to override)",
				reg.RegulationCode, beforeCount, len(reg.Pokemon),
			)
		}

		pokeModels := make([]store.ChampionsRegulationPokemonModel, 0, len(reg.Pokemon))
		seenFormID := make(map[int]bool, len(reg.Pokemon))
		for _, p := range reg.Pokemon {
			pid := resolver.LookupPokemonID(p.DexNumber, p.NameZh)
			fid := resolver.LookupFormID(pid, p.NameZh, p.FormCode, p.InferredFormType)
			if pid == nil || fid == nil {
				label := p.NameZh
				if pid != nil && fid == nil && p.FormCode != "" {
					label = fmt.Sprintf("%s (form=%s)", p.NameZh, p.FormCode)
				}
				if !unmatchedSeen[label] {
					unmatchedSeen[label] = true
					unmatchedPokes = append(unmatchedPokes, label)
				}
				continue
			}
			if seenFormID[*fid] {
				continue
			}
			seenFormID[*fid] = true
			pokeModels = append(pokeModels, store.ChampionsRegulationPokemonModel{
				PokemonID: *pid,
				FormID:    *fid,
				SortOrder: p.SortOrder,
			})
		}
		if !allowShrink && beforeCount >= shrinkGuardMinExisting && len(pokeModels)*2 < beforeCount {
			return nil, nil, nil, false, fmt.Errorf(
				"champions regulation %s resolved pokemon shrink guard triggered: linked pokemon dropped from %d to %d (pass allowShrink=true to override)",
				reg.RegulationCode, beforeCount, len(pokeModels),
			)
		}

		name := reg.Name
		model := store.ChampionsRegulationModel{
			RegulationCode:  reg.RegulationCode,
			Name:            &name,
			StartAt:         utils.NormalizeTimePtrShanghai(reg.StartAt),
			EndAt:           utils.NormalizeTimePtrShanghai(reg.EndAt),
			SpecialFeature:  nullableStringPtr(reg.SpecialFeature),
			HeldItemRule:    nullableStringPtr(reg.HeldItemRule),
			BattleTime:      nullableStringPtr(reg.BattleTime),
			SourceURL:       regURL,
			SourceTitle:     regTitle,
			SourceFetchedAt: regFetched,
		}

		// Persist intentionally skips UpsertAndPrune when resolved pokemon is empty to protect
		// existing pools from partial/failed scrapes, so empty pools do not count as a DB change.
		pokemonWillChange := len(pokeModels) > 0 && !sameRegulationPokemon(existingPokeByRegID[existing.ID], pokeModels)
		regChanged := !exists || !sameRegulationMeta(existing, model) || pokemonWillChange

		if !exists {
			regStat.Added = append(regStat.Added, reg.RegulationCode)
		} else if regChanged {
			regStat.Updated = append(regStat.Updated, reg.RegulationCode)
		}
		if !exists || (len(pokeModels) > 0 && beforeCount != len(pokeModels)) {
			regStat.PokemonDiff[reg.RegulationCode] = ChampionsCountDiff{
				Before: beforeCount,
				After:  len(pokeModels),
			}
		}
		if regChanged {
			anyChanged = true
		}
		preparedRegs = append(preparedRegs, preparedChampionsReg{
			model:   model,
			pokemon: pokeModels,
			isNew:   !exists,
			changed: regChanged,
		})
	}

	if len(regStat.PokemonDiff) == 0 {
		regStat.PokemonDiff = nil
	}
	return preparedRegs, regStat, unmatchedPokes, anyChanged, nil
}

func prepareItemChanges(
	itemsSnap *ChampionsItemsSnapshot,
	preparedRegs []preparedChampionsReg,
	itemTargetRegCodes map[string]bool,
	itemExistingTargetRegIDs []int,
	existingItemsByRegID map[int][]store.ChampionsRegulationItemModel,
	resolver *championsSyncResolver,
	allowShrink bool,
) ([]store.ChampionsRegulationItemModel, *ChampionsItemsSyncStat, bool, error) {
	itemStat := &ChampionsItemsSyncStat{
		Fetched: len(itemsSnap.Items),
	}
	var linkedItems []store.ChampionsRegulationItemModel
	seenItemID := make(map[int]bool, len(itemsSnap.Items))
	unmatchedItemSeen := make(map[string]bool)

	for _, it := range itemsSnap.Items {
		if !it.IsBattleItem {
			continue
		}
		iid := resolver.LookupItemID(it.NameZh)
		if iid == nil {
			if !unmatchedItemSeen[it.NameZh] {
				unmatchedItemSeen[it.NameZh] = true
				itemStat.Unmatched = append(itemStat.Unmatched, it.NameZh)
			}
			continue
		}
		if seenItemID[*iid] {
			continue
		}
		seenItemID[*iid] = true
		linkedItems = append(linkedItems, store.ChampionsRegulationItemModel{
			ItemID:    *iid,
			SortOrder: it.SortOrder,
		})
	}
	itemStat.Linked = len(linkedItems)
	sort.Strings(itemStat.Unmatched)

	anyChanged := false
	if len(linkedItems) > 0 {
		for _, pr := range preparedRegs {
			if pr.isNew && itemTargetRegCodes[pr.model.RegulationCode] {
				anyChanged = true
			}
		}
	}

	for _, regID := range itemExistingTargetRegIDs {
		beforeItems := existingItemsByRegID[regID]
		if !allowShrink && len(beforeItems) >= shrinkGuardMinExisting && len(linkedItems)*2 < len(beforeItems) {
			return nil, nil, false, fmt.Errorf(
				"champions items shrink guard triggered for regulation_id=%d: linked items dropped from %d to %d (pass allowShrink=true to override)",
				regID, len(beforeItems), len(linkedItems),
			)
		}
		// Match persistChampionsSyncTx non-empty guard: empty linkedItems will not overwrite DB.
		if len(linkedItems) > 0 && !sameRegulationItems(beforeItems, linkedItems) {
			anyChanged = true
		}
	}

	return linkedItems, itemStat, anyChanged, nil
}

func (s *ChampionsSyncService) persistChampionsSyncTx(
	ctx context.Context,
	existingRegIDByCode map[string]int,
	preparedRegs []preparedChampionsReg,
	linkedItems []store.ChampionsRegulationItemModel,
	itemTargetRegCodes map[string]bool,
	itemExistingTargetRegIDs []int,
) error {
	return s.repo.WithTx(ctx, func(tx ChampionsSyncRepo) error {
		regIDByCode := make(map[string]int, len(existingRegIDByCode)+len(preparedRegs))
		for code, id := range existingRegIDByCode {
			regIDByCode[code] = id
		}

		for i := range preparedRegs {
			pr := &preparedRegs[i]
			regID, err := tx.UpsertChampionsRegulation(ctx, &pr.model)
			if err != nil {
				return fmt.Errorf("upsert regulation %s: %w", pr.model.RegulationCode, err)
			}
			regIDByCode[pr.model.RegulationCode] = regID
			if len(pr.pokemon) > 0 {
				if _, err := tx.UpsertAndPruneChampionsRegulationPokemon(ctx, regID, pr.pokemon); err != nil {
					return fmt.Errorf("upsert regulation %s pokemon: %w", pr.model.RegulationCode, err)
				}
			}
		}

		if len(linkedItems) > 0 {
			var itemTargetRegIDs []int
			if len(preparedRegs) > 0 {
				for _, pr := range preparedRegs {
					if !itemTargetRegCodes[pr.model.RegulationCode] {
						continue
					}
					if id := regIDByCode[pr.model.RegulationCode]; id > 0 {
						itemTargetRegIDs = append(itemTargetRegIDs, id)
					}
				}
			} else {
				itemTargetRegIDs = itemExistingTargetRegIDs
			}
			for _, regID := range itemTargetRegIDs {
				if _, err := tx.UpsertAndPruneChampionsRegulationItems(ctx, regID, linkedItems); err != nil {
					return fmt.Errorf("upsert regulation_id=%d items: %w", regID, err)
				}
			}
		}

		return nil
	})
}

// Sync runs one Champions regulation and battle-item synchronization cycle.
// Season rows are owned by ChampionsSeasonSyncService.
func (s *ChampionsSyncService) Sync(ctx context.Context, req ChampionsSyncRequest) (*ChampionsSyncSummary, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("champions sync repository is not configured")
	}
	if s.source == nil {
		return nil, fmt.Errorf("champions source is not configured")
	}

	scopes, err := validateRegulationScopes(req.Scopes)
	if err != nil {
		return nil, err
	}
	leadDays := req.LeadDays
	if leadDays <= 0 {
		leadDays = DefaultChampionsSyncLeadDays
	}

	now := s.nowFn().In(utils.ShanghaiLocation)
	latestRegEnd, err := s.repo.FindLatestChampionsRegulationEndAt(ctx)
	if err != nil {
		return nil, fmt.Errorf("query latest champions regulation end_at: %w", err)
	}
	regWindowStart, regsDue := evaluateSyncWindow(now, latestRegEnd, leadDays, req.IgnoreWindow)

	window := ChampionsWindowDecision{
		LeadDays:              leadDays,
		IgnoreWindow:          req.IgnoreWindow,
		LatestRegulationEndAt: utils.FormatShanghaiRFC3339Ptr(latestRegEnd),
		RegulationWindowStart: utils.FormatShanghaiRFC3339Ptr(regWindowStart),
		RegulationsDue:        regsDue,
	}

	summary := &ChampionsSyncSummary{
		DryRun:          req.DryRun,
		RequestedScopes: scopes,
		Window:          window,
	}

	if !window.RegulationsDue {
		summary.SkippedOutsideWindow = true
		s.logf("[CHAMPIONS-REGULATION-SYNC] Outside sync window (now=%s, regWindow=%s); skipping remote fetch.",
			now.Format(time.RFC3339), window.RegulationWindowStart)
		return summary, nil
	}

	existingRegs, err := s.repo.ListAllChampionsRegulations(ctx)
	if err != nil {
		return nil, fmt.Errorf("list existing champions_regulations: %w", err)
	}
	existingRegByCode := make(map[string]store.ChampionsRegulationModel, len(existingRegs))
	existingRegIDByCode := make(map[string]int, len(existingRegs))
	for _, row := range existingRegs {
		existingRegByCode[row.RegulationCode] = row
		existingRegIDByCode[row.RegulationCode] = row.ID
	}

	regsSnap, itemsSnap, err := s.fetchChampionsSnapshots(ctx, hasScope(scopes, "regulations"), hasScope(scopes, "items"), summary)
	if err != nil {
		return summary, err
	}

	pools, err := s.loadScopedExistingData(ctx, existingRegs, existingRegIDByCode, regsSnap, itemsSnap, now)
	if err != nil {
		return summary, err
	}

	var (
		preparedRegs   []preparedChampionsReg
		linkedItems    []store.ChampionsRegulationItemModel
		unmatchedPokes []string
		anyChanged     bool
	)

	if regsSnap != nil {
		var regStat *ChampionsRegulationsSyncStat
		var regsChanged bool
		preparedRegs, regStat, unmatchedPokes, regsChanged, err = prepareRegulationChanges(
			regsSnap, existingRegByCode, pools.pokeByRegID, pools.resolver, req.AllowShrink,
		)
		if err != nil {
			return summary, err
		}
		summary.Regulations = regStat
		anyChanged = anyChanged || regsChanged
	}

	if itemsSnap != nil {
		var itemStat *ChampionsItemsSyncStat
		var itemsChanged bool
		linkedItems, itemStat, itemsChanged, err = prepareItemChanges(
			itemsSnap, preparedRegs, pools.itemTargetRegCodes, pools.itemRegIDs, pools.itemByRegID, pools.resolver, req.AllowShrink,
		)
		if err != nil {
			return summary, err
		}
		summary.Items = itemStat
		anyChanged = anyChanged || itemsChanged
	}

	sort.Strings(unmatchedPokes)
	summary.UnmatchedPokemon = unmatchedPokes
	if len(unmatchedPokes) > 0 {
		s.logf("[CHAMPIONS-REGULATION-SYNC] Unmatched regulation pokemon skipped (%d): %v", len(unmatchedPokes), unmatchedPokes)
	}
	if summary.Items != nil && len(summary.Items.Unmatched) > 0 {
		s.logf("[CHAMPIONS-REGULATION-SYNC] Unmatched regulation items skipped (%d): %v", len(summary.Items.Unmatched), summary.Items.Unmatched)
	}
	summary.Changed = anyChanged

	if !anyChanged && !req.Force {
		summary.SkippedUnchanged = true
		s.logf("[CHAMPIONS-REGULATION-SYNC] Upstream data matches database (scopes=%v); skipping DB write.", summary.ExecutedScopes)
		return summary, nil
	}

	if req.DryRun {
		s.logf("[CHAMPIONS-REGULATION-SYNC] [dry-run] scopes=%v changed=%v", summary.ExecutedScopes, anyChanged)
		return summary, nil
	}

	if err := s.persistChampionsSyncTx(ctx, existingRegIDByCode, preparedRegs, linkedItems, pools.itemTargetRegCodes, pools.itemRegIDs); err != nil {
		return summary, err
	}

	s.logf("[CHAMPIONS-REGULATION-SYNC] Synced scopes=%v changed=%v", summary.ExecutedScopes, anyChanged)
	return summary, nil
}

// validateRegulationScopes accepts regulations and items. Empty or all means both.
// Seasons are rejected because they belong to ChampionsSeasonSyncService.
func validateRegulationScopes(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(strings.ToLower(raw))
	if trimmed == "" || trimmed == "all" {
		return []string{"regulations", "items"}, nil
	}
	scopes, err := ValidateChampionsSyncScopes(trimmed)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		if scope == "seasons" {
			return nil, fmt.Errorf("seasons scope belongs to champions season sync")
		}
		out = append(out, scope)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("champions regulation sync requires regulations and/or items")
	}
	return out, nil
}

// isActiveRegulation reports whether a regulation has not yet ended at now (Asia/Shanghai).
func isActiveRegulation(endAt *time.Time, now time.Time) bool {
	if endAt == nil || endAt.IsZero() {
		return true
	}
	return !endAt.In(utils.ShanghaiLocation).Before(now.In(utils.ShanghaiLocation))
}

func timePtrAfter(a, b *time.Time) bool {
	aZero := a == nil || a.IsZero()
	bZero := b == nil || b.IsZero()
	if aZero || bZero {
		return !aZero && bZero
	}
	return a.After(*b)
}

func regulationPeriodAfter(aEnd, aStart, bEnd, bStart *time.Time) bool {
	if timePtrAfter(aEnd, bEnd) {
		return true
	}
	if timePtrAfter(bEnd, aEnd) {
		return false
	}
	return timePtrAfter(aStart, bStart)
}

// selectItemTargetRegulationCodes picks regulation codes from regsSnap that should receive the
// global current Champions items snapshot: newly introduced regulations and active regulations.
// When every fetched regulation already exists and has ended (off-season), it falls back to the
// single latest regulation so archived history is never overwritten by newer item pools.
func selectItemTargetRegulationCodes(
	regsSnap *ChampionsRegulationsSnapshot,
	existingRegIDByCode map[string]int,
	now time.Time,
) map[string]bool {
	targets := make(map[string]bool)
	if regsSnap == nil || len(regsSnap.Regulations) == 0 {
		return targets
	}
	for _, reg := range regsSnap.Regulations {
		_, exists := existingRegIDByCode[reg.RegulationCode]
		if !exists || isActiveRegulation(reg.EndAt, now) {
			targets[reg.RegulationCode] = true
		}
	}
	if len(targets) > 0 {
		return targets
	}
	latestIdx := 0
	for i := 1; i < len(regsSnap.Regulations); i++ {
		if regulationPeriodAfter(
			regsSnap.Regulations[i].EndAt, regsSnap.Regulations[i].StartAt,
			regsSnap.Regulations[latestIdx].EndAt, regsSnap.Regulations[latestIdx].StartAt,
		) {
			latestIdx = i
		}
	}
	targets[regsSnap.Regulations[latestIdx].RegulationCode] = true
	return targets
}

// activeRegulationIDs returns IDs of regulations that have not yet ended at now
// (end_at IS NULL or end_at >= now). If all regulations are already archived (off-season),
// it falls back to the latest regulation only, avoiding re-writing historical regulations.
func activeRegulationIDs(existingRegs []store.ChampionsRegulationModel, now time.Time) []int {
	if len(existingRegs) == 0 {
		return nil
	}
	ids := make([]int, 0, len(existingRegs))
	for _, er := range existingRegs {
		if isActiveRegulation(er.EndAt, now) {
			ids = append(ids, er.ID)
		}
	}
	if len(ids) == 0 {
		latestIdx := 0
		for i := 1; i < len(existingRegs); i++ {
			if regulationPeriodAfter(
				existingRegs[i].EndAt, existingRegs[i].StartAt,
				existingRegs[latestIdx].EndAt, existingRegs[latestIdx].StartAt,
			) {
				latestIdx = i
			}
		}
		return []int{existingRegs[latestIdx].ID}
	}
	return ids
}

// evaluateSyncWindow returns the Asia/Shanghai window start timestamp (00:00:00 of end_at - leadDays)
// and whether syncing is due at now.
func evaluateSyncWindow(now time.Time, latestEndAt *time.Time, leadDays int, ignoreWindow bool) (*time.Time, bool) {
	if latestEndAt == nil || latestEndAt.IsZero() {
		return nil, true
	}
	winStart := utils.ShanghaiDate(latestEndAt.In(utils.ShanghaiLocation)).AddDate(0, 0, -leadDays)
	if ignoreWindow {
		return &winStart, true
	}
	return &winStart, !now.In(utils.ShanghaiLocation).Before(winStart)
}

func nullableStringPtr(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func sameTimePtr(a, b *time.Time) bool {
	aEmpty := a == nil || a.IsZero()
	bEmpty := b == nil || b.IsZero()
	if aEmpty && bEmpty {
		return true
	}
	if aEmpty != bEmpty {
		return false
	}
	return a.Unix() == b.Unix()
}

func sameStrPtr(a, b *string) bool {
	return derefStr(a) == derefStr(b)
}

func sameSeasonMeta(existing, incoming store.ChampionsSeasonModel) bool {
	if existing.RegulationCode != incoming.RegulationCode {
		return false
	}
	return existing.RegulationID == incoming.RegulationID &&
		existing.StartAt.Equal(incoming.StartAt) &&
		existing.EndAt.Equal(incoming.EndAt)
}

func sameRegulationMeta(existing, incoming store.ChampionsRegulationModel) bool {
	return sameStrPtr(existing.Name, incoming.Name) &&
		sameTimePtr(existing.StartAt, incoming.StartAt) &&
		sameTimePtr(existing.EndAt, incoming.EndAt) &&
		sameStrPtr(existing.SpecialFeature, incoming.SpecialFeature) &&
		sameStrPtr(existing.HeldItemRule, incoming.HeldItemRule) &&
		sameStrPtr(existing.BattleTime, incoming.BattleTime)
}

func sameRegulationPokemon(existing, incoming []store.ChampionsRegulationPokemonModel) bool {
	if len(existing) != len(incoming) {
		return false
	}
	byForm := make(map[int]store.ChampionsRegulationPokemonModel, len(existing))
	for _, r := range existing {
		byForm[r.FormID] = r
	}
	for _, r := range incoming {
		prev, ok := byForm[r.FormID]
		if !ok {
			return false
		}
		if prev.PokemonID != r.PokemonID || prev.SortOrder != r.SortOrder {
			return false
		}
	}
	return true
}

func sameRegulationItems(existing, incoming []store.ChampionsRegulationItemModel) bool {
	if len(existing) != len(incoming) {
		return false
	}
	byItem := make(map[int]int, len(existing))
	for _, r := range existing {
		byItem[r.ItemID] = r.SortOrder
	}
	for _, r := range incoming {
		prevSort, ok := byItem[r.ItemID]
		if !ok || prevSort != r.SortOrder {
			return false
		}
	}
	return true
}
