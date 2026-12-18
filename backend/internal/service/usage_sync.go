package service

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// ── Upstream Usage Source Contract (Dependency Inversion) ──
//
// Defined in internal/service so cmd/api never pulls in crawler/HTTP/Colly dependencies.
// Concrete implementations live under internal/crawler/source/*.

type UsagePokemonEntry struct {
	Slug   string
	Rank   int
	NameJa string // pokechamdb pokemonJa
}

type UsageNamedEntry struct {
	Name       string // pokechamdb name; moves/items/abilities/natures are Japanese
	Rank       int
	Percentage float64
}

type UsagePartnerEntry struct {
	Slug   string
	NameJa string // pokechamdb partner name
	Rank   int
}

type UsageEvSpreadEntry struct {
	Rank       int
	Percentage float64
	HP         int
	Atk        int
	Def        int
	SpAtk      int
	SpDef      int
	Speed      int
}

type UsageListSnapshot struct {
	Entries   []UsagePokemonEntry
	FetchedAt string
	UpdatedAt string // upstream snapshot timestamp (e.g. pokechamdb updatedAt with timezone)
}

type UsagePokemonDetail struct {
	Slug      string
	Moves     []UsageNamedEntry
	Items     []UsageNamedEntry
	Abilities []UsageNamedEntry
	Natures   []UsageNamedEntry
	Partners  []UsagePartnerEntry
	EvSpreads []UsageEvSpreadEntry
}

// UsageSource abstracts fetching and parsing ranked usage data from an upstream provider.
type UsageSource interface {
	FetchUsageList(ctx context.Context, season, format string) (*UsageListSnapshot, error)
	FetchPokemonDetail(ctx context.Context, slug, season, format string, jaToSlug map[string]string) (*UsagePokemonDetail, error)
}

// ── Usage Sync Persistence Contract ──

type UsageSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx UsageSyncRepo) error) error

	FindChampionsSeasonByCode(ctx context.Context, seasonCode string) (*store.ChampionsSeasonModel, error)
	FindLatestActiveChampionsSeason(ctx context.Context, now time.Time) (*store.ChampionsSeasonModel, error)

	ListAllPokemonForResolve(ctx context.Context) ([]store.PokemonModel, error)
	ListAllPokemonFormsForResolve(ctx context.Context) ([]store.PokemonFormModel, error)
	ListAllMovesForResolve(ctx context.Context) ([]store.MoveModel, error)
	ListAllItemsForResolve(ctx context.Context) ([]store.ItemModel, error)
	ListAllAbilitiesForResolve(ctx context.Context) ([]store.AbilityModel, error)

	UpsertChampionsUsagePokemon(ctx context.Context, row *store.ChampionsUsagePokemonModel) (int, error)
	UpsertChampionsUsageRankDaily(ctx context.Context, rows []store.ChampionsUsageRankDailyModel) (int, error)
	UpsertAndPruneUsageMoves(ctx context.Context, parentID int, rows []store.ChampionsUsageMoveModel) (int, error)
	UpsertAndPruneUsageItems(ctx context.Context, parentID int, rows []store.ChampionsUsageItemModel) (int, error)
	UpsertAndPruneUsageAbilities(ctx context.Context, parentID int, rows []store.ChampionsUsageAbilityModel) (int, error)
	UpsertAndPruneUsageNatures(ctx context.Context, parentID int, rows []store.ChampionsUsageNatureModel) (int, error)
	UpsertAndPruneUsagePartners(ctx context.Context, parentID int, rows []store.ChampionsUsagePartnerModel) (int, error)
	UpsertAndPruneUsageEvSpreads(ctx context.Context, parentID int, rows []store.ChampionsUsageEvSpreadModel) (int, error)
}

// storeUsageRepo adapts *store.Store to UsageSyncRepo so callers pass *store.Store directly.
type storeUsageRepo struct {
	*store.Store
}

func (r *storeUsageRepo) WithTx(ctx context.Context, fn func(tx UsageSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeUsageRepo{Store: tx})
	})
}

// ── Sync Request & Result DTOs ──

type UsageSyncRequest struct {
	Season  string // single or comma-separated season codes (e.g. "latest", "M-9", "M-8,M-9")
	Formats string // "single", "double", "all", or "single,double"
	Limit   int
	Pokemon []string
	DryRun  bool
}

// UsageUnmatchedSummary collects deduplicated, sorted external names/slugs that could
// not be resolved to master table IDs and were skipped during sync.
type UsageUnmatchedSummary struct {
	Pokemon   []string `json:"pokemon,omitempty"`
	Partners  []string `json:"partners,omitempty"`
	Moves     []string `json:"moves,omitempty"`
	Items     []string `json:"items,omitempty"`
	Abilities []string `json:"abilities,omitempty"`
	Natures   []string `json:"natures,omitempty"`
}

func (u *UsageUnmatchedSummary) Total() int {
	if u == nil {
		return 0
	}
	return len(u.Pokemon) + len(u.Partners) + len(u.Moves) + len(u.Items) + len(u.Abilities) + len(u.Natures)
}

type usageUnmatchedCollector struct {
	pokemon   map[string]struct{}
	partners  map[string]struct{}
	moves     map[string]struct{}
	items     map[string]struct{}
	abilities map[string]struct{}
	natures   map[string]struct{}
}

func newUsageUnmatchedCollector() *usageUnmatchedCollector {
	return &usageUnmatchedCollector{
		pokemon:   make(map[string]struct{}),
		partners:  make(map[string]struct{}),
		moves:     make(map[string]struct{}),
		items:     make(map[string]struct{}),
		abilities: make(map[string]struct{}),
		natures:   make(map[string]struct{}),
	}
}

func (c *usageUnmatchedCollector) addPokemon(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.pokemon[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addPartner(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.partners[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addMove(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.moves[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addItem(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.items[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addAbility(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.abilities[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) addNature(label string) {
	if label = strings.TrimSpace(label); label != "" {
		c.natures[label] = struct{}{}
	}
}

func (c *usageUnmatchedCollector) merge(other *usageUnmatchedCollector) {
	if other == nil {
		return
	}
	for k := range other.pokemon {
		c.pokemon[k] = struct{}{}
	}
	for k := range other.partners {
		c.partners[k] = struct{}{}
	}
	for k := range other.moves {
		c.moves[k] = struct{}{}
	}
	for k := range other.items {
		c.items[k] = struct{}{}
	}
	for k := range other.abilities {
		c.abilities[k] = struct{}{}
	}
	for k := range other.natures {
		c.natures[k] = struct{}{}
	}
}

func sortedMapKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (c *usageUnmatchedCollector) snapshot() *UsageUnmatchedSummary {
	if c == nil {
		return nil
	}
	sum := &UsageUnmatchedSummary{
		Pokemon:   sortedMapKeys(c.pokemon),
		Partners:  sortedMapKeys(c.partners),
		Moves:     sortedMapKeys(c.moves),
		Items:     sortedMapKeys(c.items),
		Abilities: sortedMapKeys(c.abilities),
		Natures:   sortedMapKeys(c.natures),
	}
	if sum.Total() == 0 {
		return nil
	}
	return sum
}

func formatUnmatchedPokemonLabel(slug, nameZh string) string {
	slug = strings.TrimSpace(slug)
	nameZh = strings.TrimSpace(nameZh)
	if slug != "" && nameZh != "" && slug != nameZh {
		return fmt.Sprintf("%s (%s)", slug, nameZh)
	}
	if slug != "" {
		return slug
	}
	return nameZh
}

func formatUsageUnmatchedLog(u *UsageUnmatchedSummary) string {
	if u == nil || u.Total() == 0 {
		return ""
	}
	parts := make([]string, 0, 6)
	if len(u.Pokemon) > 0 {
		parts = append(parts, fmt.Sprintf("pokemon(%d)=%v", len(u.Pokemon), u.Pokemon))
	}
	if len(u.Partners) > 0 {
		parts = append(parts, fmt.Sprintf("partners(%d)=%v", len(u.Partners), u.Partners))
	}
	if len(u.Moves) > 0 {
		parts = append(parts, fmt.Sprintf("moves(%d)=%v", len(u.Moves), u.Moves))
	}
	if len(u.Items) > 0 {
		parts = append(parts, fmt.Sprintf("items(%d)=%v", len(u.Items), u.Items))
	}
	if len(u.Abilities) > 0 {
		parts = append(parts, fmt.Sprintf("abilities(%d)=%v", len(u.Abilities), u.Abilities))
	}
	if len(u.Natures) > 0 {
		parts = append(parts, fmt.Sprintf("natures(%d)=%v", len(u.Natures), u.Natures))
	}
	return strings.Join(parts, "; ")
}

type UsageFormatStat struct {
	Format         string                 `json:"format"`
	SnapshotDate   string                 `json:"snapshotDate,omitempty"`
	UpdatedAt      string                 `json:"updatedAt,omitempty"`
	PokemonCount   int                    `json:"pokemonCount"`
	SkippedPokemon int                    `json:"skippedPokemon,omitempty"`
	DetailOK       int                    `json:"detailOk"`
	DetailErrors   int                    `json:"detailErrors"`
	Unmatched      *UsageUnmatchedSummary `json:"unmatched,omitempty"`
}

type UsageSeasonSummary struct {
	SeasonID   int               `json:"seasonId"`
	SeasonCode string            `json:"seasonCode"`
	Results    []UsageFormatStat `json:"results"`
}

// ParseUsageFormats normalizes a comma-separated format string into deduplicated canonical formats.
func ParseUsageFormats(raw string) []string {
	formats, _ := ValidateUsageFormats(raw)
	return formats
}

// ValidateUsageFormats parses and strictly validates a comma-separated format list.
// Unlike ParseUsageFormats, any unknown token returns an error.
func ValidateUsageFormats(raw string) ([]string, error) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" || raw == "all" {
		return []string{"single", "double"}, nil
	}
	seen := make(map[string]bool)
	var out []string
	for _, part := range strings.Split(raw, ",") {
		f := strings.TrimSpace(part)
		if f == "" {
			continue
		}
		switch f {
		case "all":
			for _, x := range []string{"single", "double"} {
				if !seen[x] {
					seen[x] = true
					out = append(out, x)
				}
			}
		case "single", "double":
			if !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		default:
			return nil, fmt.Errorf("invalid battle format %q (expected single, double, or all)", f)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("invalid battle format %q (expected single, double, or all)", raw)
	}
	return out, nil
}

// ParseUsageSeasons splits a comma-separated season string into a deduplicated,
// order-preserving list of season tokens. Empty input defaults to ["latest"].
func ParseUsageSeasons(raw string) []string {
	parts := strings.Split(raw, ",")
	seen := make(map[string]bool, len(parts))
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		tok := strings.TrimSpace(part)
		if tok == "" {
			continue
		}
		key := strings.ToLower(tok)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tok)
	}
	if len(out) == 0 {
		return []string{"latest"}
	}
	return out
}

// ── UsageSyncService ──

// UsageSyncService orchestrates daily Champions ranked usage synchronization and ID relinking
// using the shared store layer and an injected UsageSource adapter.
type UsageSyncService struct {
	repo   UsageSyncRepo
	source UsageSource
	nowFn  func() time.Time
	logf   func(format string, args ...any)
}

func NewUsageSync(st *store.Store, src UsageSource) *UsageSyncService {
	var repo UsageSyncRepo
	if st != nil {
		repo = &storeUsageRepo{Store: st}
	}
	return NewUsageSyncWithRepo(repo, src)
}

func NewUsageSyncWithRepo(repo UsageSyncRepo, src UsageSource) *UsageSyncService {
	return &UsageSyncService{
		repo:   repo,
		source: src,
		nowFn:  utils.NowShanghai,
		logf:   log.Printf,
	}
}

func (s *UsageSyncService) resolveSeason(ctx context.Context, season string) (int, string, error) {
	trimmed := strings.TrimSpace(season)
	if trimmed == "" || strings.EqualFold(trimmed, "latest") {
		now := s.nowFn().In(utils.ShanghaiLocation)
		row, err := s.repo.FindLatestActiveChampionsSeason(ctx, now)
		if err != nil {
			return 0, "", err
		}
		if row == nil || row.SeasonCode == "" {
			return 0, "", fmt.Errorf("no season found in champions_seasons (run 'champions' subcommand first)")
		}
		return row.ID, row.SeasonCode, nil
	}
	row, err := s.repo.FindChampionsSeasonByCode(ctx, trimmed)
	if err != nil {
		return 0, "", err
	}
	if row == nil {
		return 0, "", fmt.Errorf("season %q not found in champions_seasons (run 'champions' subcommand first)", trimmed)
	}
	return row.ID, row.SeasonCode, nil
}

type resolvedSeason struct {
	id   int
	code string
}

func (s *UsageSyncService) resolveSeasons(ctx context.Context, season string) ([]resolvedSeason, error) {
	tokens := ParseUsageSeasons(season)
	out := make([]resolvedSeason, 0, len(tokens))
	seenID := make(map[int]bool, len(tokens))
	for _, tok := range tokens {
		id, code, err := s.resolveSeason(ctx, tok)
		if err != nil {
			return nil, err
		}
		if seenID[id] {
			continue
		}
		seenID[id] = true
		out = append(out, resolvedSeason{id: id, code: code})
	}
	return out, nil
}

// resolveSnapshotDate computes the daily snapshot_date (00:00:00 Asia/Shanghai) and normalized
// upstream updatedAt RFC3339 string:
//  1. Upstream listSnap.UpdatedAt converted to Asia/Shanghai calendar date
//  2. Fallback T-1 of fetchedAt (when updatedAt is missing or unparseable)
func (s *UsageSyncService) resolveSnapshotDate(
	fetchedAt time.Time,
	rawUpdatedAt string,
) (snapshotDate time.Time, normalizedUpdatedAt string) {
	if trimmed := strings.TrimSpace(rawUpdatedAt); trimmed != "" {
		if parsed, err := utils.ParseTimestampShanghai(trimmed); err == nil {
			return utils.ShanghaiDate(parsed), utils.FormatShanghaiRFC3339(parsed)
		} else {
			s.logf("[USAGE-SYNC] [warn] Failed to parse upstream updatedAt %q (%v); falling back to T-1 of fetchedAt.", trimmed, err)
		}
	}
	return utils.ShanghaiPrevDate(fetchedAt), ""
}

// Sync fetches ranked usage lists and per-Pokemon detail snapshots for the requested season(s)/formats,
// persists them idempotently through the store layer, and runs a final ID relink pass.
func (s *UsageSyncService) Sync(ctx context.Context, req UsageSyncRequest) ([]UsageSeasonSummary, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("usage sync repository is not configured")
	}
	if s.source == nil {
		return nil, fmt.Errorf("usage source is not configured")
	}

	formats, err := ValidateUsageFormats(req.Formats)
	if err != nil {
		return nil, err
	}

	targetSeasons, err := s.resolveSeasons(ctx, req.Season)
	if err != nil {
		return nil, err
	}

	var resolver *usageResolver
	if s.repo != nil {
		resolver, err = loadUsageResolver(ctx, s.repo)
		if err != nil {
			return nil, fmt.Errorf("load usage name resolver: %w", err)
		}
	}

	filterSet := make(map[string]bool, len(req.Pokemon))
	for _, p := range req.Pokemon {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			filterSet[trimmed] = true
		}
	}

	seasons := make([]UsageSeasonSummary, 0, len(targetSeasons))
	runUnmatched := newUsageUnmatchedCollector()

	for _, target := range targetSeasons {
		seasonID := target.id
		seasonCode := target.code
		seasonSum := UsageSeasonSummary{
			SeasonID:   seasonID,
			SeasonCode: seasonCode,
			Results:    make([]UsageFormatStat, 0, len(formats)),
		}

		for _, fmtName := range formats {
			if err := ctx.Err(); err != nil {
				return seasons, err
			}
			s.logf("[USAGE-SYNC] Season: %s (id=%d), format=%s", seasonCode, seasonID, fmtName)

			listSnap, err := s.source.FetchUsageList(ctx, seasonCode, fmtName)
			if err != nil {
				return seasons, fmt.Errorf("fetch usage list (season=%s format=%s): %w", seasonCode, fmtName, err)
			}
			entries := listSnap.Entries
			if len(entries) == 0 {
				s.logf("[USAGE-SYNC] [warn] No Pokemon found in usage ranking snapshot (season=%s format=%s).", seasonCode, fmtName)
				seasonSum.Results = append(seasonSum.Results, UsageFormatStat{
					Format: fmtName,
				})
				continue
			}

			jaToSlug := make(map[string]string, len(entries))
			for _, e := range entries {
				if e.NameJa != "" {
					jaToSlug[e.NameJa] = e.Slug
				}
			}

			if len(filterSet) > 0 {
				filtered := make([]UsagePokemonEntry, 0, len(entries))
				for _, e := range entries {
					if filterSet[e.Slug] || filterSet[e.NameJa] {
						filtered = append(filtered, e)
					}
				}
				entries = filtered
			}
			if req.Limit > 0 && len(entries) > req.Limit {
				entries = entries[:req.Limit]
			}

			fetchedAt := s.nowFn().In(utils.ShanghaiLocation)
			if parsed, parseErr := utils.ParseTimestampShanghai(listSnap.FetchedAt); parseErr == nil {
				fetchedAt = parsed
			}
			snapshotDate, normalizedUpdatedAt := s.resolveSnapshotDate(fetchedAt, listSnap.UpdatedAt)
			snapshotDateStr := utils.FormatShanghaiDate(snapshotDate)

			fmtUnmatched := newUsageUnmatchedCollector()
			var slugToID map[string]int
			var matchedEntries []UsagePokemonEntry
			skippedPokemon := 0

			if req.DryRun {
				s.logf("  [dry-run] snapshot_date=%s updatedAt=%s fetched_at=%s entries=%d",
					snapshotDateStr, normalizedUpdatedAt, utils.FormatShanghaiRFC3339(fetchedAt), len(entries))
				seenFormID := make(map[int]bool, len(entries))
				for _, e := range entries {
					if resolver != nil {
						pid, fid := resolveUsagePokemonEntry(resolver, e)
						if pid == nil || fid == nil {
							fmtUnmatched.addPokemon(formatUnmatchedPokemonLabel(e.Slug, e.NameJa))
							skippedPokemon++
							s.logf("  [dry-run] [unmatched] #%d %s (slug=%s) -> skipped", e.Rank, e.NameJa, e.Slug)
							continue
						}
						if seenFormID[*fid] {
							continue
						}
						seenFormID[*fid] = true
					}
					matchedEntries = append(matchedEntries, e)
					s.logf("  [dry-run] #%d %s (slug=%s)", e.Rank, e.NameJa, e.Slug)
				}
			} else {
				slugToID, matchedEntries, skippedPokemon, err = s.upsertPokemonRankings(
					ctx, resolver, seasonID, fmtName, entries, fetchedAt, snapshotDate, fmtUnmatched,
				)
				if err != nil {
					return seasons, err
				}
				s.logf("[USAGE-SYNC] Wrote %d usage_pokemon + daily rank records (season=%s format=%s snapshot_date=%s updatedAt=%s skipped=%d).",
					len(slugToID), seasonCode, fmtName, snapshotDateStr, normalizedUpdatedAt, skippedPokemon)
			}

			detailOK, detailErr := 0, 0
			for idx, entry := range matchedEntries {
				if err := ctx.Err(); err != nil {
					return seasons, err
				}
				detail, err := s.source.FetchPokemonDetail(ctx, entry.Slug, seasonCode, fmtName, jaToSlug)
				if err != nil {
					if ctx.Err() != nil {
						return seasons, ctx.Err()
					}
					s.logf("  [%d/%d] ERROR %s: %v", idx+1, len(matchedEntries), entry.Slug, err)
					detailErr++
					continue
				}
				if req.DryRun {
					if resolver != nil {
						resolved := resolvePokemonDetail(resolver, 0, *detail, fmtUnmatched)
						s.logf("  [%d/%d] dry-run %s: moves=%d/%d items=%d/%d abilities=%d/%d natures=%d/%d partners=%d/%d evs=%d",
							idx+1, len(matchedEntries), entry.Slug,
							len(resolved.moves), len(detail.Moves),
							len(resolved.items), len(detail.Items),
							len(resolved.abilities), len(detail.Abilities),
							len(resolved.natures), len(detail.Natures),
							len(resolved.partners), len(detail.Partners),
							len(resolved.evs))
					} else {
						s.logf("  [%d/%d] dry-run %s: moves=%d items=%d abilities=%d natures=%d partners=%d evs=%d",
							idx+1, len(matchedEntries), entry.Slug,
							len(detail.Moves), len(detail.Items), len(detail.Abilities),
							len(detail.Natures), len(detail.Partners), len(detail.EvSpreads))
					}
				} else {
					uid := slugToID[entry.Slug]
					if uid == 0 {
						continue
					}
					stats, err := s.upsertPokemonDetail(ctx, resolver, uid, *detail, fmtUnmatched)
					if err != nil {
						return seasons, err
					}
					s.logf("  [%d/%d] %s: %v", idx+1, len(matchedEntries), entry.Slug, stats)
				}
				detailOK++
			}

			fmtUnmatchedSnap := fmtUnmatched.snapshot()
			runUnmatched.merge(fmtUnmatched)
			if fmtUnmatchedSnap != nil {
				s.logf("[USAGE-SYNC] Unmatched entries skipped (season=%s format=%s): %s",
					seasonCode, fmtName, formatUsageUnmatchedLog(fmtUnmatchedSnap))
			}

			s.logf("[USAGE-SYNC] Finished season=%s format=%s pokemon=%d skipped=%d details=%d errors=%d dryRun=%v",
				seasonCode, fmtName, len(matchedEntries), skippedPokemon, detailOK, detailErr, req.DryRun)
			seasonSum.Results = append(seasonSum.Results, UsageFormatStat{
				Format:         fmtName,
				SnapshotDate:   snapshotDateStr,
				UpdatedAt:      normalizedUpdatedAt,
				PokemonCount:   len(matchedEntries),
				SkippedPokemon: skippedPokemon,
				DetailOK:       detailOK,
				DetailErrors:   detailErr,
				Unmatched:      fmtUnmatchedSnap,
			})
		}

		seasons = append(seasons, seasonSum)
	}

	if merged := runUnmatched.snapshot(); merged != nil {
		s.logf("[USAGE-SYNC] Run unmatched summary (total=%d): %s",
			merged.Total(), formatUsageUnmatchedLog(merged))
	}
	return seasons, nil
}

func resolveUsagePokemonEntry(resolver *usageResolver, entry UsagePokemonEntry) (*int, *int) {
	pid, fid := resolver.LookupBySlug(entry.Slug)
	if pid != nil && fid == nil {
		fid = resolver.defaultFormID(*pid)
	}
	return pid, fid
}

func (s *UsageSyncService) upsertPokemonRankings(
	ctx context.Context,
	resolver *usageResolver,
	seasonID int,
	format string,
	entries []UsagePokemonEntry,
	fetchedAt time.Time,
	snapshotDate time.Time,
	unmatched *usageUnmatchedCollector,
) (map[string]int, []UsagePokemonEntry, int, error) {
	fetchedAt = fetchedAt.In(utils.ShanghaiLocation)
	if snapshotDate.IsZero() {
		// Data fetched during today's run represents yesterday's (T-1) ranked usage snapshot.
		snapshotDate = utils.ShanghaiPrevDate(fetchedAt)
	} else {
		snapshotDate = utils.ShanghaiDate(snapshotDate)
	}
	slugToID := make(map[string]int, len(entries))
	matchedEntries := make([]UsagePokemonEntry, 0, len(entries))
	skipped := 0

	type resolvedRanking struct {
		entry     UsagePokemonEntry
		pokemonID int
		formID    int
	}
	seenFormID := make(map[int]bool, len(entries))
	resolved := make([]resolvedRanking, 0, len(entries))
	for _, entry := range entries {
		pid, fid := resolveUsagePokemonEntry(resolver, entry)
		if pid == nil || fid == nil {
			if unmatched != nil {
				unmatched.addPokemon(formatUnmatchedPokemonLabel(entry.Slug, entry.NameJa))
			}
			skipped++
			continue
		}
		if seenFormID[*fid] {
			continue
		}
		seenFormID[*fid] = true
		resolved = append(resolved, resolvedRanking{
			entry:     entry,
			pokemonID: *pid,
			formID:    *fid,
		})
		matchedEntries = append(matchedEntries, entry)
	}

	if len(resolved) == 0 {
		return slugToID, matchedEntries, skipped, nil
	}

	err := s.repo.WithTx(ctx, func(tx UsageSyncRepo) error {
		dailyRows := make([]store.ChampionsUsageRankDailyModel, 0, len(resolved))
		for _, item := range resolved {
			row := &store.ChampionsUsagePokemonModel{
				SeasonID:  seasonID,
				Format:    format,
				EventID:   "",
				PokemonID: item.pokemonID,
				FormID:    item.formID,
				Rank:      item.entry.Rank,
				FetchedAt: fetchedAt,
			}
			id, err := tx.UpsertChampionsUsagePokemon(ctx, row)
			if err != nil {
				return err
			}
			slugToID[item.entry.Slug] = id
			dailyRows = append(dailyRows, store.ChampionsUsageRankDailyModel{
				UsagePokemonID: id,
				SnapshotDate:   snapshotDate,
				Rank:           item.entry.Rank,
				FetchedAt:      fetchedAt,
			})
		}
		if _, err := tx.UpsertChampionsUsageRankDaily(ctx, dailyRows); err != nil {
			return err
		}
		return nil
	})
	return slugToID, matchedEntries, skipped, err
}

type resolvedUsageDetail struct {
	moves     []store.ChampionsUsageMoveModel
	items     []store.ChampionsUsageItemModel
	abilities []store.ChampionsUsageAbilityModel
	natures   []store.ChampionsUsageNatureModel
	partners  []store.ChampionsUsagePartnerModel
	evs       []store.ChampionsUsageEvSpreadModel
}

func resolvePokemonDetail(
	resolver *usageResolver,
	usagePokemonID int,
	detail UsagePokemonDetail,
	unmatched *usageUnmatchedCollector,
) resolvedUsageDetail {
	out := resolvedUsageDetail{
		moves:     make([]store.ChampionsUsageMoveModel, 0, len(detail.Moves)),
		items:     make([]store.ChampionsUsageItemModel, 0, len(detail.Items)),
		abilities: make([]store.ChampionsUsageAbilityModel, 0, len(detail.Abilities)),
		natures:   make([]store.ChampionsUsageNatureModel, 0, len(detail.Natures)),
		partners:  make([]store.ChampionsUsagePartnerModel, 0, len(detail.Partners)),
		evs:       make([]store.ChampionsUsageEvSpreadModel, 0, len(detail.EvSpreads)),
	}

	seenMoves := make(map[int]bool, len(detail.Moves))
	for _, e := range detail.Moves {
		cid, _ := resolver.ResolveCatalogName("moves", e.Name)
		if cid == nil {
			if unmatched != nil {
				unmatched.addMove(e.Name)
			}
			continue
		}
		if seenMoves[*cid] {
			continue
		}
		seenMoves[*cid] = true
		out.moves = append(out.moves, store.ChampionsUsageMoveModel{
			UsagePokemonID: usagePokemonID,
			MoveID:         *cid,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	seenItems := make(map[int]bool, len(detail.Items))
	for _, e := range detail.Items {
		cid, _ := resolver.ResolveCatalogName("items", e.Name)
		if cid == nil {
			if unmatched != nil {
				unmatched.addItem(e.Name)
			}
			continue
		}
		if seenItems[*cid] {
			continue
		}
		seenItems[*cid] = true
		out.items = append(out.items, store.ChampionsUsageItemModel{
			UsagePokemonID: usagePokemonID,
			ItemID:         *cid,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	seenAbilities := make(map[int]bool, len(detail.Abilities))
	for _, e := range detail.Abilities {
		cid, _ := resolver.ResolveCatalogName("abilities", e.Name)
		if cid == nil {
			if unmatched != nil {
				unmatched.addAbility(e.Name)
			}
			continue
		}
		if seenAbilities[*cid] {
			continue
		}
		seenAbilities[*cid] = true
		out.abilities = append(out.abilities, store.ChampionsUsageAbilityModel{
			UsagePokemonID: usagePokemonID,
			AbilityID:      *cid,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	seenNatures := make(map[int]bool, len(detail.Natures))
	for _, e := range detail.Natures {
		nid := ResolveNatureID(e.Name)
		if nid == nil {
			if unmatched != nil {
				unmatched.addNature(e.Name)
			}
			continue
		}
		if seenNatures[*nid] {
			continue
		}
		seenNatures[*nid] = true
		out.natures = append(out.natures, store.ChampionsUsageNatureModel{
			UsagePokemonID: usagePokemonID,
			NatureID:       *nid,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	seenPartners := make(map[int]bool, len(detail.Partners))
	for _, e := range detail.Partners {
		pid, fid := resolver.LookupPartner(e.Slug, e.NameJa)
		if pid != nil && fid == nil {
			fid = resolver.defaultFormID(*pid)
		}
		if pid == nil || fid == nil {
			if unmatched != nil {
				unmatched.addPartner(formatUnmatchedPokemonLabel(e.Slug, e.NameJa))
			}
			continue
		}
		if seenPartners[*fid] {
			continue
		}
		seenPartners[*fid] = true
		out.partners = append(out.partners, store.ChampionsUsagePartnerModel{
			UsagePokemonID:   usagePokemonID,
			PartnerPokemonID: *pid,
			PartnerFormID:    *fid,
			Rank:             e.Rank,
		})
	}

	for _, e := range detail.EvSpreads {
		out.evs = append(out.evs, store.ChampionsUsageEvSpreadModel{
			UsagePokemonID: usagePokemonID,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
			HP:             e.HP,
			Atk:            e.Atk,
			Def:            e.Def,
			SpA:            e.SpAtk,
			SpD:            e.SpDef,
			Spe:            e.Speed,
		})
	}

	return out
}

func (s *UsageSyncService) upsertPokemonDetail(
	ctx context.Context,
	resolver *usageResolver,
	usagePokemonID int,
	detail UsagePokemonDetail,
	unmatched *usageUnmatchedCollector,
) (map[string]int, error) {
	resolved := resolvePokemonDetail(resolver, usagePokemonID, detail, unmatched)

	stats := make(map[string]int, 6)
	err := s.repo.WithTx(ctx, func(tx UsageSyncRepo) error {
		var txErr error
		if stats["moves"], txErr = tx.UpsertAndPruneUsageMoves(ctx, usagePokemonID, resolved.moves); txErr != nil {
			return txErr
		}
		if stats["items"], txErr = tx.UpsertAndPruneUsageItems(ctx, usagePokemonID, resolved.items); txErr != nil {
			return txErr
		}
		if stats["abilities"], txErr = tx.UpsertAndPruneUsageAbilities(ctx, usagePokemonID, resolved.abilities); txErr != nil {
			return txErr
		}
		if stats["natures"], txErr = tx.UpsertAndPruneUsageNatures(ctx, usagePokemonID, resolved.natures); txErr != nil {
			return txErr
		}
		if stats["partners"], txErr = tx.UpsertAndPruneUsagePartners(ctx, usagePokemonID, resolved.partners); txErr != nil {
			return txErr
		}
		if stats["ev_spreads"], txErr = tx.UpsertAndPruneUsageEvSpreads(ctx, usagePokemonID, resolved.evs); txErr != nil {
			return txErr
		}
		return nil
	})
	return stats, err
}
