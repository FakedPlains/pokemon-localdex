package datasync

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

// ChampionsSeasonSource fetches Champions season pages only.
type ChampionsSeasonSource interface {
	FetchSeasons(ctx context.Context) (*wiki52poke.ChampionsSeasonsSnapshot, error)
}

// ChampionsSeasonSyncRequest is one champions-season-sync run.
type ChampionsSeasonSyncRequest struct {
	LeadDays     int
	IgnoreWindow bool
	Force        bool
	DryRun       bool
}

// ChampionsSeasonWindow is the season-only schedule window recorded on the job result.
type ChampionsSeasonWindow struct {
	LeadDays          int    `json:"leadDays"`
	IgnoreWindow      bool   `json:"ignoreWindow"`
	LatestSeasonEndAt string `json:"latestSeasonEndAt,omitempty"`
	SeasonWindowStart string `json:"seasonWindowStart,omitempty"`
	SeasonsDue        bool   `json:"seasonsDue"`
}

// ChampionsUnresolvedSeason is an upstream season left out of the database.
// Reason is a comma-separated list of missing fields: regulation_id, start_at,
// end_at, source_url, or source_fetched_at.
type ChampionsUnresolvedSeason struct {
	SeasonCode     string `json:"seasonCode"`
	RegulationCode string `json:"regulationCode"`
	Reason         string `json:"reason"`
}

// ChampionsSeasonSyncSummary is lastRun.result for champions-season-sync.
// UnresolvedSeasons lists seasons left out of the database for a later manual check and rerun.
type ChampionsSeasonSyncSummary struct {
	Changed              bool                        `json:"changed"`
	SkippedOutsideWindow bool                        `json:"skippedOutsideWindow,omitempty"`
	SkippedUnchanged     bool                        `json:"skippedUnchanged,omitempty"`
	DryRun               bool                        `json:"dryRun,omitempty"`
	Window               ChampionsSeasonWindow       `json:"window"`
	Fetched              int                         `json:"fetched,omitempty"`
	Added                []string                    `json:"added,omitempty"`
	Updated              []string                    `json:"updated,omitempty"`
	UnresolvedSeasons    []ChampionsUnresolvedSeason `json:"unresolvedSeasons,omitempty"`
}

// ChampionsSeasonSyncService syncs Champions seasons and links them to regulations
// already stored in the database. It never fetches regulation or item pages.
type ChampionsSeasonSyncService struct {
	repo   ChampionsSyncRepo
	source ChampionsSeasonSource
	nowFn  func() time.Time
	logf   func(format string, args ...any)
}

func NewChampionsSeasonSync(st *store.Store, src ChampionsSeasonSource) *ChampionsSeasonSyncService {
	var repo ChampionsSyncRepo
	if st != nil {
		repo = &storeChampionsRepo{Store: st}
	}
	return NewChampionsSeasonSyncWithRepo(repo, src)
}

func NewChampionsSeasonSyncWithRepo(repo ChampionsSyncRepo, src ChampionsSeasonSource) *ChampionsSeasonSyncService {
	return &ChampionsSeasonSyncService{
		repo:   repo,
		source: src,
		nowFn:  utils.NowShanghai,
		logf:   log.Printf,
	}
}

func (s *ChampionsSeasonSyncService) Sync(ctx context.Context, req ChampionsSeasonSyncRequest) (*ChampionsSeasonSyncSummary, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("champions season sync repository is not configured")
	}
	if s.source == nil {
		return nil, fmt.Errorf("champions season source is not configured")
	}

	leadDays := req.LeadDays
	if leadDays <= 0 {
		leadDays = DefaultChampionsSyncLeadDays
	}
	now := s.nowFn().In(utils.ShanghaiLocation)

	latestSeasonEnd, err := s.repo.FindLatestChampionsSeasonEndAt(ctx)
	if err != nil {
		return nil, fmt.Errorf("query latest champions season end_at: %w", err)
	}
	seasonWindowStart, seasonsDue := evaluateSyncWindow(now, latestSeasonEnd, leadDays, req.IgnoreWindow)
	summary := &ChampionsSeasonSyncSummary{
		DryRun: req.DryRun,
		Window: ChampionsSeasonWindow{
			LeadDays:          leadDays,
			IgnoreWindow:      req.IgnoreWindow,
			LatestSeasonEndAt: utils.FormatShanghaiRFC3339Ptr(latestSeasonEnd),
			SeasonWindowStart: utils.FormatShanghaiRFC3339Ptr(seasonWindowStart),
			SeasonsDue:        seasonsDue,
		},
	}
	if !seasonsDue {
		summary.SkippedOutsideWindow = true
		s.logf("[CHAMPIONS-SEASON-SYNC] Outside sync window (now=%s, seasonWindow=%s); skipping remote fetch.",
			now.Format(time.RFC3339), summary.Window.SeasonWindowStart)
		return summary, nil
	}

	existingRegs, err := s.repo.ListAllChampionsRegulations(ctx)
	if err != nil {
		return nil, fmt.Errorf("list existing champions_regulations: %w", err)
	}
	regIDByCode := make(map[string]int, len(existingRegs))
	for _, row := range existingRegs {
		regIDByCode[row.RegulationCode] = row.ID
	}

	existingSeasons, err := s.repo.ListChampionsSeasons(ctx)
	if err != nil {
		return nil, fmt.Errorf("list existing champions_seasons: %w", err)
	}
	existingSeasonByCode := make(map[string]store.ChampionsSeasonModel, len(existingSeasons))
	for _, row := range existingSeasons {
		existingSeasonByCode[row.SeasonCode] = row
	}

	if err := ctx.Err(); err != nil {
		return summary, err
	}
	seasonsSnap, err := s.source.FetchSeasons(ctx)
	if err != nil {
		return summary, fmt.Errorf("fetch champions seasons: %w", err)
	}
	if seasonsSnap == nil || len(seasonsSnap.Seasons) == 0 {
		return summary, fmt.Errorf("champions seasons safety guard: parsed 0 seasons from upstream")
	}

	sourceURL := strings.TrimSpace(seasonsSnap.Meta.URL)
	seaTitle := nullableStringPtr(seasonsSnap.Meta.Title)
	seaFetched := utils.NormalizeTimePtrShanghai(seasonsSnap.Meta.FetchedAt)

	toWrite := make([]store.ChampionsSeasonModel, 0, len(seasonsSnap.Seasons))
	anyChanged := false
	for _, se := range seasonsSnap.Seasons {
		var reasons []string
		if se.StartAt == nil || se.StartAt.IsZero() {
			reasons = append(reasons, "start_at")
		}
		if se.EndAt == nil || se.EndAt.IsZero() {
			reasons = append(reasons, "end_at")
		}
		if sourceURL == "" {
			reasons = append(reasons, "source_url")
		}
		if seaFetched == nil || seaFetched.IsZero() {
			reasons = append(reasons, "source_fetched_at")
		}
		regID, linked := regIDByCode[se.RegulationCode]
		if !linked || regID <= 0 {
			reasons = append(reasons, "regulation_id")
		}
		if len(reasons) > 0 {
			summary.UnresolvedSeasons = append(summary.UnresolvedSeasons, ChampionsUnresolvedSeason{
				SeasonCode:     se.SeasonCode,
				RegulationCode: se.RegulationCode,
				Reason:         strings.Join(reasons, ","),
			})
			continue
		}

		model := store.ChampionsSeasonModel{
			SeasonCode:      se.SeasonCode,
			RegulationID:    regID,
			RegulationCode:  se.RegulationCode,
			StartAt:         se.StartAt.In(utils.ShanghaiLocation),
			EndAt:           se.EndAt.In(utils.ShanghaiLocation),
			SourceURL:       sourceURL,
			SourceTitle:     seaTitle,
			SourceFetchedAt: seaFetched.In(utils.ShanghaiLocation),
		}
		existing, exists := existingSeasonByCode[se.SeasonCode]
		seasonChanged := !exists || !sameSeasonMeta(existing, model)
		if !exists {
			summary.Added = append(summary.Added, se.SeasonCode)
		} else if seasonChanged {
			summary.Updated = append(summary.Updated, se.SeasonCode)
		}
		if seasonChanged {
			anyChanged = true
		}
		if seasonChanged || req.Force {
			toWrite = append(toWrite, model)
		}
	}
	sort.Slice(summary.UnresolvedSeasons, func(i, j int) bool {
		if summary.UnresolvedSeasons[i].SeasonCode == summary.UnresolvedSeasons[j].SeasonCode {
			return summary.UnresolvedSeasons[i].RegulationCode < summary.UnresolvedSeasons[j].RegulationCode
		}
		return summary.UnresolvedSeasons[i].SeasonCode < summary.UnresolvedSeasons[j].SeasonCode
	})
	summary.Fetched = len(seasonsSnap.Seasons)
	summary.Changed = anyChanged
	if len(summary.UnresolvedSeasons) > 0 {
		s.logf("[CHAMPIONS-SEASON-SYNC] Skipped seasons not written (%d): %+v",
			len(summary.UnresolvedSeasons), summary.UnresolvedSeasons)
	}

	if !anyChanged && !req.Force {
		summary.SkippedUnchanged = true
		s.logf("[CHAMPIONS-SEASON-SYNC] Upstream seasons match database; skipping DB write.")
		return summary, nil
	}
	if req.DryRun {
		s.logf("[CHAMPIONS-SEASON-SYNC] [dry-run] changed=%v fetched=%d", anyChanged, summary.Fetched)
		return summary, nil
	}

	err = s.repo.WithTx(ctx, func(tx ChampionsSyncRepo) error {
		if _, err := tx.UpsertChampionsSeasons(ctx, toWrite); err != nil {
			return fmt.Errorf("upsert champions seasons: %w", err)
		}
		return nil
	})
	if err != nil {
		return summary, err
	}
	s.logf("[CHAMPIONS-SEASON-SYNC] Wrote seasons=%d fetched=%d added=%d updated=%d unresolvedSeasons=%d",
		len(toWrite), summary.Fetched, len(summary.Added), len(summary.Updated), len(summary.UnresolvedSeasons))
	return summary, nil
}
