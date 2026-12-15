package service

import (
	"context"
	"fmt"
	"log"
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
	NameZh string
	NameEn string
	NameJa string
}

type UsageNamedEntry struct {
	NameZh     string
	Rank       int
	Percentage float64
}

type UsagePartnerEntry struct {
	Slug   string
	NameZh string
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
}

type UsagePokemonDetail struct {
	Slug      string
	NameZh    string
	Moves     []UsageNamedEntry
	Items     []UsageNamedEntry
	Abilities []UsageNamedEntry
	Natures   []UsageNamedEntry
	Partners  []UsagePartnerEntry
	EvSpreads []UsageEvSpreadEntry
}

// UsageSource abstracts fetching and parsing ranked usage data from an upstream provider.
type UsageSource interface {
	FetchUsageList(ctx context.Context, season, format, eventID string) (*UsageListSnapshot, error)
	FetchPokemonDetail(ctx context.Context, slug, season, format, eventID string, jaToSlug map[string]string) (*UsagePokemonDetail, error)
}

// ── Usage Sync Persistence Contract ──

type UsageSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx UsageSyncRepo) error) error

	FindChampionsSeasonByCode(ctx context.Context, seasonCode string) (*store.ChampionsSeasonModel, error)
	FindLatestActiveChampionsSeason(ctx context.Context, today string) (*store.ChampionsSeasonModel, error)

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

	ListAllChampionsUsagePokemon(ctx context.Context) ([]store.ChampionsUsagePokemonModel, error)
	UpdateChampionsUsagePokemonLinks(ctx context.Context, id, pokemonID int, formID *int) error
	ListAllChampionsUsagePartners(ctx context.Context) ([]store.ChampionsUsagePartnerModel, error)
	UpdateChampionsUsagePartnerLinks(ctx context.Context, id, pokemonID int, formID *int) error
	ListAllChampionsUsageMoves(ctx context.Context) ([]store.ChampionsUsageMoveModel, error)
	ExistsUsageMoveByName(ctx context.Context, parentID int, nameZh string, excludeID int) (bool, error)
	UpdateUsageMoveLink(ctx context.Context, id, moveID int, nameZh string) error
	DeleteUsageMoveByID(ctx context.Context, id int) error
	ListAllChampionsUsageItems(ctx context.Context) ([]store.ChampionsUsageItemModel, error)
	ExistsUsageItemByName(ctx context.Context, parentID int, nameZh string, excludeID int) (bool, error)
	UpdateUsageItemLink(ctx context.Context, id, itemID int, nameZh string) error
	DeleteUsageItemByID(ctx context.Context, id int) error
	ListAllChampionsUsageAbilities(ctx context.Context) ([]store.ChampionsUsageAbilityModel, error)
	ExistsUsageAbilityByName(ctx context.Context, parentID int, nameZh string, excludeID int) (bool, error)
	UpdateUsageAbilityLink(ctx context.Context, id, abilityID int, nameZh string) error
	DeleteUsageAbilityByID(ctx context.Context, id int) error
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
	Season       string
	Formats      string // "single", "double", "all", "single,double", or "tournament"
	EventID      string
	Limit        int
	Pokemon      []string
	DryRun       bool
	SnapshotDate string // optional "YYYY-MM-DD" (Asia/Shanghai); empty defaults to T-1 of fetchedAt
}

type UsageFormatStat struct {
	Format       string `json:"format"`
	PokemonCount int    `json:"pokemonCount"`
	DetailOK     int    `json:"detailOk"`
	DetailErrors int    `json:"detailErrors"`
}

type UsageRunSummary struct {
	SeasonID     int               `json:"seasonId"`
	SeasonCode   string            `json:"seasonCode"`
	SnapshotDate string            `json:"snapshotDate,omitempty"`
	Formats      []string          `json:"formats"`
	Results      []UsageFormatStat `json:"results"`
}

type UsageRelinkStats struct {
	Pokemon      int `json:"pokemon"`
	Partners     int `json:"partners"`
	Moves        int `json:"moves"`
	Items        int `json:"items"`
	Abilities    int `json:"abilities"`
	DeletedDupes int `json:"deletedDupes"`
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
		case "single", "double", "tournament":
			if !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		default:
			return nil, fmt.Errorf("invalid battle format %q (expected single, double, all, or tournament)", f)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("invalid battle format %q (expected single, double, all, or tournament)", raw)
	}
	return out, nil
}

// ParseUsageSnapshotDate parses an optional YYYY-MM-DD snapshot date in Asia/Shanghai.
// Returns (zero, false, nil) when raw is empty.
func ParseUsageSnapshotDate(raw string) (time.Time, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false, nil
	}
	t, err := time.ParseInLocation("2006-01-02", trimmed, utils.ShanghaiLocation)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("invalid snapshotDate %q (expected YYYY-MM-DD)", trimmed)
	}
	return utils.ShanghaiDate(t), true, nil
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
		today := utils.FormatShanghaiDate(s.nowFn())
		row, err := s.repo.FindLatestActiveChampionsSeason(ctx, today)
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

// Sync fetches ranked usage lists and per-Pokemon detail snapshots for the requested season/formats,
// persists them idempotently through the store layer, and runs a final ID relink pass.
func (s *UsageSyncService) Sync(ctx context.Context, req UsageSyncRequest) (*UsageRunSummary, error) {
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

	snapshotDateOverride, hasSnapshotDateOverride, err := ParseUsageSnapshotDate(req.SnapshotDate)
	if err != nil {
		return nil, err
	}

	seasonID, seasonCode, err := s.resolveSeason(ctx, req.Season)
	if err != nil {
		return nil, err
	}

	var resolver *usageResolver
	if !req.DryRun {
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

	summary := &UsageRunSummary{
		SeasonID:   seasonID,
		SeasonCode: seasonCode,
		Formats:    formats,
		Results:    make([]UsageFormatStat, 0, len(formats)),
	}
	if hasSnapshotDateOverride {
		summary.SnapshotDate = utils.FormatShanghaiDate(snapshotDateOverride)
	}

	for _, fmtName := range formats {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		s.logf("[USAGE-SYNC] Season: %s (id=%d), format=%s", seasonCode, seasonID, fmtName)

		listSnap, err := s.source.FetchUsageList(ctx, seasonCode, fmtName, req.EventID)
		if err != nil {
			return summary, fmt.Errorf("fetch usage list (season=%s format=%s): %w", seasonCode, fmtName, err)
		}
		entries := listSnap.Entries
		if len(entries) == 0 {
			s.logf("[USAGE-SYNC] [warn] No Pokemon found in usage ranking snapshot (season=%s format=%s).", seasonCode, fmtName)
			summary.Results = append(summary.Results, UsageFormatStat{Format: fmtName})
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
				if filterSet[e.Slug] || filterSet[e.NameZh] {
					filtered = append(filtered, e)
				}
			}
			entries = filtered
		}
		if req.Limit > 0 && len(entries) > req.Limit {
			entries = entries[:req.Limit]
		}

		var slugToID map[string]int
		if req.DryRun {
			for _, e := range entries {
				s.logf("  [dry-run] #%d %s (slug=%s)", e.Rank, e.NameZh, e.Slug)
			}
		} else {
			fetchedAt := s.nowFn().In(utils.ShanghaiLocation)
			if strings.TrimSpace(listSnap.FetchedAt) != "" {
				if parsed, parseErr := utils.ParseTimestampShanghai(listSnap.FetchedAt); parseErr == nil {
					fetchedAt = parsed
				}
			}
			snapshotDate := utils.ShanghaiPrevDate(fetchedAt)
			if hasSnapshotDateOverride {
				snapshotDate = snapshotDateOverride
			}
			if summary.SnapshotDate == "" {
				summary.SnapshotDate = utils.FormatShanghaiDate(snapshotDate)
			}
			slugToID, err = s.upsertPokemonRankings(ctx, resolver, seasonID, fmtName, req.EventID, entries, fetchedAt, snapshotDate)
			if err != nil {
				return summary, err
			}
			s.logf("[USAGE-SYNC] Wrote %d usage_pokemon + daily rank records (snapshot_date=%s).",
				len(slugToID), utils.FormatShanghaiDate(snapshotDate))
		}

		detailOK, detailErr := 0, 0
		for idx, entry := range entries {
			if err := ctx.Err(); err != nil {
				return summary, err
			}
			detail, err := s.source.FetchPokemonDetail(ctx, entry.Slug, seasonCode, fmtName, req.EventID, jaToSlug)
			if err != nil {
				if ctx.Err() != nil {
					return summary, ctx.Err()
				}
				s.logf("  [%d/%d] ERROR %s: %v", idx+1, len(entries), entry.Slug, err)
				detailErr++
				continue
			}
			if detail.NameZh == "" {
				detail.NameZh = entry.NameZh
			}
			if req.DryRun {
				s.logf("  [%d/%d] dry-run %s: moves=%d items=%d abilities=%d natures=%d partners=%d evs=%d",
					idx+1, len(entries), entry.Slug,
					len(detail.Moves), len(detail.Items), len(detail.Abilities),
					len(detail.Natures), len(detail.Partners), len(detail.EvSpreads))
			} else {
				uid := slugToID[entry.Slug]
				if uid == 0 {
					continue
				}
				stats, err := s.upsertPokemonDetail(ctx, resolver, uid, *detail)
				if err != nil {
					return summary, err
				}
				s.logf("  [%d/%d] %s: %v", idx+1, len(entries), entry.Slug, stats)
			}
			detailOK++
		}

		s.logf("[USAGE-SYNC] Finished season=%s format=%s pokemon=%d details=%d errors=%d dryRun=%v",
			seasonCode, fmtName, len(entries), detailOK, detailErr, req.DryRun)
		summary.Results = append(summary.Results, UsageFormatStat{
			Format:       fmtName,
			PokemonCount: len(entries),
			DetailOK:     detailOK,
			DetailErrors: detailErr,
		})
	}

	if !req.DryRun {
		relinkStats, err := s.relinkWithResolver(ctx, resolver)
		if err != nil {
			return summary, err
		}
		s.logf("[USAGE-SYNC] Relinked usage IDs: %+v", relinkStats)
	}
	return summary, nil
}

func (s *UsageSyncService) upsertPokemonRankings(
	ctx context.Context,
	resolver *usageResolver,
	seasonID int,
	format, eventID string,
	entries []UsagePokemonEntry,
	fetchedAt time.Time,
	snapshotDate time.Time,
) (map[string]int, error) {
	fetchedAt = fetchedAt.In(utils.ShanghaiLocation)
	if snapshotDate.IsZero() {
		// Data fetched during today's run represents yesterday's (T-1) ranked usage snapshot.
		snapshotDate = utils.ShanghaiPrevDate(fetchedAt)
	} else {
		snapshotDate = utils.ShanghaiDate(snapshotDate)
	}
	slugToID := make(map[string]int, len(entries))
	err := s.repo.WithTx(ctx, func(tx UsageSyncRepo) error {
		dailyRows := make([]store.ChampionsUsageRankDailyModel, 0, len(entries))
		for _, entry := range entries {
			pid, fid := resolver.LookupBySlug(entry.Slug)
			if pid == nil && entry.NameZh != "" {
				pid = resolver.lookupPokemonByName(entry.NameZh)
				if pid != nil {
					fid = resolver.defaultFormID(*pid)
				}
			}
			row := &store.ChampionsUsagePokemonModel{
				SeasonID:    seasonID,
				Format:      format,
				EventID:     eventID,
				PokemonID:   pid,
				FormID:      fid,
				PokemonSlug: entry.Slug,
				Rank:        entry.Rank,
				FetchedAt:   fetchedAt,
			}
			id, err := tx.UpsertChampionsUsagePokemon(ctx, row)
			if err != nil {
				return err
			}
			slugToID[entry.Slug] = id
			dailyRows = append(dailyRows, store.ChampionsUsageRankDailyModel{
				UsagePokemonID: id,
				SnapshotDate:   snapshotDate,
				Rank:           entry.Rank,
				FetchedAt:      fetchedAt,
			})
		}
		if _, err := tx.UpsertChampionsUsageRankDaily(ctx, dailyRows); err != nil {
			return err
		}
		return nil
	})
	return slugToID, err
}

func (s *UsageSyncService) upsertPokemonDetail(
	ctx context.Context,
	resolver *usageResolver,
	usagePokemonID int,
	detail UsagePokemonDetail,
) (map[string]int, error) {
	moves := make([]store.ChampionsUsageMoveModel, 0, len(detail.Moves))
	for _, e := range detail.Moves {
		cid, nameZh := resolver.ResolveCatalogName("moves", e.NameZh)
		moves = append(moves, store.ChampionsUsageMoveModel{
			UsagePokemonID: usagePokemonID,
			MoveID:         cid,
			MoveNameZh:     nameZh,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	items := make([]store.ChampionsUsageItemModel, 0, len(detail.Items))
	for _, e := range detail.Items {
		cid, nameZh := resolver.ResolveCatalogName("items", e.NameZh)
		items = append(items, store.ChampionsUsageItemModel{
			UsagePokemonID: usagePokemonID,
			ItemID:         cid,
			ItemNameZh:     nameZh,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	abilities := make([]store.ChampionsUsageAbilityModel, 0, len(detail.Abilities))
	for _, e := range detail.Abilities {
		cid, nameZh := resolver.ResolveCatalogName("abilities", e.NameZh)
		abilities = append(abilities, store.ChampionsUsageAbilityModel{
			UsagePokemonID: usagePokemonID,
			AbilityID:      cid,
			AbilityNameZh:  nameZh,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	natures := make([]store.ChampionsUsageNatureModel, 0, len(detail.Natures))
	for _, e := range detail.Natures {
		nid := ResolveNatureID(e.NameZh)
		if nid == nil {
			continue
		}
		natures = append(natures, store.ChampionsUsageNatureModel{
			UsagePokemonID: usagePokemonID,
			NatureID:       *nid,
			Rank:           e.Rank,
			Percentage:     e.Percentage,
		})
	}

	partners := make([]store.ChampionsUsagePartnerModel, 0, len(detail.Partners))
	for _, e := range detail.Partners {
		pid, fid := resolver.LookupPartner(e.Slug, e.NameZh)
		partners = append(partners, store.ChampionsUsagePartnerModel{
			UsagePokemonID:   usagePokemonID,
			PartnerPokemonID: pid,
			PartnerFormID:    fid,
			PartnerSlug:      e.Slug,
			Rank:             e.Rank,
		})
	}

	evs := make([]store.ChampionsUsageEvSpreadModel, 0, len(detail.EvSpreads))
	for _, e := range detail.EvSpreads {
		evs = append(evs, store.ChampionsUsageEvSpreadModel{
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

	stats := make(map[string]int, 6)
	err := s.repo.WithTx(ctx, func(tx UsageSyncRepo) error {
		var txErr error
		if stats["moves"], txErr = tx.UpsertAndPruneUsageMoves(ctx, usagePokemonID, moves); txErr != nil {
			return txErr
		}
		if stats["items"], txErr = tx.UpsertAndPruneUsageItems(ctx, usagePokemonID, items); txErr != nil {
			return txErr
		}
		if stats["abilities"], txErr = tx.UpsertAndPruneUsageAbilities(ctx, usagePokemonID, abilities); txErr != nil {
			return txErr
		}
		if stats["natures"], txErr = tx.UpsertAndPruneUsageNatures(ctx, usagePokemonID, natures); txErr != nil {
			return txErr
		}
		if stats["partners"], txErr = tx.UpsertAndPruneUsagePartners(ctx, usagePokemonID, partners); txErr != nil {
			return txErr
		}
		if stats["ev_spreads"], txErr = tx.UpsertAndPruneUsageEvSpreads(ctx, usagePokemonID, evs); txErr != nil {
			return txErr
		}
		return nil
	})
	return stats, err
}

// Relink backfills missing pokemon/form/move/item/ability IDs in usage tables
// and deduplicates Japanese/Chinese synonym rows.
func (s *UsageSyncService) Relink(ctx context.Context) (UsageRelinkStats, error) {
	if s.repo == nil {
		return UsageRelinkStats{}, fmt.Errorf("usage sync repository is not configured")
	}
	resolver, err := loadUsageResolver(ctx, s.repo)
	if err != nil {
		return UsageRelinkStats{}, err
	}
	return s.relinkWithResolver(ctx, resolver)
}

func (s *UsageSyncService) relinkWithResolver(ctx context.Context, resolver *usageResolver) (UsageRelinkStats, error) {
	var stats UsageRelinkStats
	err := s.repo.WithTx(ctx, func(tx UsageSyncRepo) error {
		// 1. champions_usage_pokemon
		upRows, err := tx.ListAllChampionsUsagePokemon(ctx)
		if err != nil {
			return err
		}
		for _, r := range upRows {
			pid, fid := resolver.LookupBySlug(r.PokemonSlug)
			if pid == nil {
				continue
			}
			if !sameIntPtr(r.PokemonID, pid) || !sameIntPtr(r.FormID, fid) {
				if err := tx.UpdateChampionsUsagePokemonLinks(ctx, r.ID, *pid, fid); err != nil {
					return err
				}
				stats.Pokemon++
			}
		}

		// 2. champions_usage_partners
		ptRows, err := tx.ListAllChampionsUsagePartners(ctx)
		if err != nil {
			return err
		}
		for _, r := range ptRows {
			pid, fid := resolver.LookupPartner(r.PartnerSlug, r.PartnerSlug)
			if pid == nil {
				continue
			}
			if !sameIntPtr(r.PartnerPokemonID, pid) || !sameIntPtr(r.PartnerFormID, fid) {
				if err := tx.UpdateChampionsUsagePartnerLinks(ctx, r.ID, *pid, fid); err != nil {
					return err
				}
				stats.Partners++
			}
		}

		// 3. champions_usage_moves
		mvRows, err := tx.ListAllChampionsUsageMoves(ctx)
		if err != nil {
			return err
		}
		for _, r := range mvRows {
			newID, newZh := resolver.ResolveCatalogName("moves", r.MoveNameZh)
			if newID == nil || (sameIntPtr(r.MoveID, newID) && newZh == r.MoveNameZh) {
				continue
			}
			if newZh != r.MoveNameZh {
				dup, err := tx.ExistsUsageMoveByName(ctx, r.UsagePokemonID, newZh, r.ID)
				if err != nil {
					return err
				}
				if dup {
					if err := tx.DeleteUsageMoveByID(ctx, r.ID); err != nil {
						return err
					}
					stats.DeletedDupes++
					continue
				}
			}
			if err := tx.UpdateUsageMoveLink(ctx, r.ID, *newID, newZh); err != nil {
				return err
			}
			stats.Moves++
		}

		// 4. champions_usage_items
		itRows, err := tx.ListAllChampionsUsageItems(ctx)
		if err != nil {
			return err
		}
		for _, r := range itRows {
			newID, newZh := resolver.ResolveCatalogName("items", r.ItemNameZh)
			if newID == nil || (sameIntPtr(r.ItemID, newID) && newZh == r.ItemNameZh) {
				continue
			}
			if newZh != r.ItemNameZh {
				dup, err := tx.ExistsUsageItemByName(ctx, r.UsagePokemonID, newZh, r.ID)
				if err != nil {
					return err
				}
				if dup {
					if err := tx.DeleteUsageItemByID(ctx, r.ID); err != nil {
						return err
					}
					stats.DeletedDupes++
					continue
				}
			}
			if err := tx.UpdateUsageItemLink(ctx, r.ID, *newID, newZh); err != nil {
				return err
			}
			stats.Items++
		}

		// 5. champions_usage_abilities
		abRows, err := tx.ListAllChampionsUsageAbilities(ctx)
		if err != nil {
			return err
		}
		for _, r := range abRows {
			newID, newZh := resolver.ResolveCatalogName("abilities", r.AbilityNameZh)
			if newID == nil || (sameIntPtr(r.AbilityID, newID) && newZh == r.AbilityNameZh) {
				continue
			}
			if newZh != r.AbilityNameZh {
				dup, err := tx.ExistsUsageAbilityByName(ctx, r.UsagePokemonID, newZh, r.ID)
				if err != nil {
					return err
				}
				if dup {
					if err := tx.DeleteUsageAbilityByID(ctx, r.ID); err != nil {
						return err
					}
					stats.DeletedDupes++
					continue
				}
			}
			if err := tx.UpdateUsageAbilityLink(ctx, r.ID, *newID, newZh); err != nil {
				return err
			}
			stats.Abilities++
		}

		return nil
	})
	return stats, err
}
