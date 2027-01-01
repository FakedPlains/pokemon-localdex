package datasync

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/source/pokechamdb"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// UsageSource abstracts fetching and parsing ranked usage data from an upstream provider.
type UsageSource interface {
	FetchUsageList(ctx context.Context, season, format string) (*pokechamdb.UsageListSnapshot, error)
	FetchPokemonDetail(ctx context.Context, slug, season, format string, jaToSlug map[string]string) (*pokechamdb.UsagePokemonDetail, error)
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

// ── UsageSyncService ──

// UsageSyncService orchestrates daily Champions ranked usage synchronization and ID resolution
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
			return 0, "", fmt.Errorf("no season found in champions_seasons (run champions-season-sync first)")
		}
		return row.ID, row.SeasonCode, nil
	}
	row, err := s.repo.FindChampionsSeasonByCode(ctx, trimmed)
	if err != nil {
		return 0, "", err
	}
	if row == nil {
		return 0, "", fmt.Errorf("season %q not found in champions_seasons (run champions-season-sync first)", trimmed)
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
// resolving names to pure master-table IDs and persisting them idempotently through the store layer.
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

	resolver, err := loadUsageResolver(ctx, s.repo)
	if err != nil {
		return nil, fmt.Errorf("load usage name resolver: %w", err)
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
				seasonSum.Results = append(seasonSum.Results, UsageFormatStat{Format: fmtName})
				continue
			}

			jaToSlug := make(map[string]string, len(entries))
			for _, e := range entries {
				if e.NameJa != "" {
					jaToSlug[e.NameJa] = e.Slug
				}
			}

			if len(filterSet) > 0 {
				filtered := make([]pokechamdb.UsagePokemonEntry, 0, len(entries))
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
			var matchedEntries []pokechamdb.UsagePokemonEntry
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

func (s *UsageSyncService) upsertPokemonRankings(
	ctx context.Context,
	resolver *usageResolver,
	seasonID int,
	format string,
	entries []pokechamdb.UsagePokemonEntry,
	fetchedAt time.Time,
	snapshotDate time.Time,
	unmatched *usageUnmatchedCollector,
) (map[string]int, []pokechamdb.UsagePokemonEntry, int, error) {
	fetchedAt = fetchedAt.In(utils.ShanghaiLocation)
	if snapshotDate.IsZero() {
		snapshotDate = utils.ShanghaiPrevDate(fetchedAt)
	} else {
		snapshotDate = utils.ShanghaiDate(snapshotDate)
	}
	slugToID := make(map[string]int, len(entries))
	matchedEntries := make([]pokechamdb.UsagePokemonEntry, 0, len(entries))
	skipped := 0

	type resolvedRanking struct {
		entry     pokechamdb.UsagePokemonEntry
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

func (s *UsageSyncService) upsertPokemonDetail(
	ctx context.Context,
	resolver *usageResolver,
	usagePokemonID int,
	detail pokechamdb.UsagePokemonDetail,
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
