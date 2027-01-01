package datasync

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"golang.org/x/text/unicode/norm"
)

// ── Upstream Ability Source Contract ──

type AbilitySource interface {
	FetchAbilityList(ctx context.Context) ([]wiki52poke.AbilitySeed, error)
	FetchAbilityDetail(ctx context.Context, seed wiki52poke.AbilitySeed) (*wiki52poke.AbilityPayload, error)
}

// ── Persistence Contract ──

type AbilitySyncRepo interface {
	WithTx(ctx context.Context, fn func(tx AbilitySyncRepo) error) error
	ListAllAbilitiesForResolve(ctx context.Context) ([]store.AbilityModel, error)
	UpsertAbility(ctx context.Context, row *store.AbilityModel) (int, error)
	UpsertAbilityGenerationRecords(ctx context.Context, abilityID int, rows []store.GenerationRecordUpsert) error
}

type storeAbilitySyncRepo struct{ *store.Store }

func (r *storeAbilitySyncRepo) WithTx(ctx context.Context, fn func(tx AbilitySyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeAbilitySyncRepo{Store: tx})
	})
}

// AbilitySyncService synchronizes abilities and ability_generation_records independently.
type AbilitySyncService struct {
	repo   AbilitySyncRepo
	source AbilitySource
	logf   func(format string, args ...any)
}

func NewAbilitySync(st *store.Store, source AbilitySource) *AbilitySyncService {
	return NewAbilitySyncWithRepo(&storeAbilitySyncRepo{Store: st}, source)
}

func NewAbilitySyncWithRepo(repo AbilitySyncRepo, source AbilitySource) *AbilitySyncService {
	return &AbilitySyncService{
		repo:   repo,
		source: source,
		logf:   log.Printf,
	}
}

// Sync runs one atomic ability synchronization cycle.
func (s *AbilitySyncService) Sync(ctx context.Context, req EntitySyncRequest) (*EntitySyncSummary, error) {
	if s.repo == nil || s.source == nil {
		return nil, fmt.Errorf("ability sync repository and source are required")
	}
	mode, err := resolveEntitySyncMode(req)
	if err != nil {
		return nil, err
	}
	summary := &EntitySyncSummary{
		DryRun: req.DryRun,
		Mode:   mode,
	}

	existing, err := s.repo.ListAllAbilitiesForResolve(ctx)
	if err != nil {
		return summary, fmt.Errorf("list existing abilities: %w", err)
	}
	existingByID := make(map[int]bool, len(existing))
	existingMinIDByName := make(map[string]int, len(existing))
	for _, row := range existing {
		existingByID[row.ID] = true
		normName := strings.TrimSpace(norm.NFKC.String(row.NameZh))
		if cur, ok := existingMinIDByName[normName]; !ok || row.ID < cur {
			existingMinIDByName[normName] = row.ID
		}
	}

	seeds, err := s.source.FetchAbilityList(ctx)
	if err != nil {
		return summary, fmt.Errorf("fetch ability list: %w", err)
	}
	summary.Fetched = len(seeds)

	targetNamesOrdered, targetNameSet := normalizeTargetNames(req.Names)
	selected := make([]wiki52poke.AbilitySeed, 0, len(seeds))
	matchedNames := make(map[string]bool, len(targetNameSet))

	for _, seed := range seeds {
		normName := strings.TrimSpace(norm.NFKC.String(seed.NameZh))
		switch mode {
		case "all":
			selected = append(selected, seed)
		case "missing":
			hasNum := seed.Number != nil && existingByID[*seed.Number]
			minID, hasName := existingMinIDByName[normName]
			// Also select when an upstream official number (< UnnumberedAbilityIDBase) arrives
			// for a row previously stored under an unnumbered temporary ID (>= UnnumberedAbilityIDBase).
			needsPromotion := seed.Number != nil &&
				*seed.Number > 0 &&
				*seed.Number < store.UnnumberedAbilityIDBase &&
				!hasNum &&
				hasName &&
				minID >= store.UnnumberedAbilityIDBase
			if (!hasNum && !hasName) || needsPromotion {
				selected = append(selected, seed)
			}
		case "targeted":
			matchName := len(targetNameSet) > 0 && targetNameSet[normName]
			matchGen := req.RefreshGen > 0 && seed.IntroducedGeneration != nil && *seed.IntroducedGeneration == req.RefreshGen
			if matchName || matchGen {
				selected = append(selected, seed)
				if matchName {
					matchedNames[normName] = true
				}
			}
		}
	}

	// Synthesize direct detail seeds for explicitly named abilities not yet on the list page
	// (e.g. a brand-new Champions ability page created before the index table is updated).
	if mode == "targeted" {
		for _, name := range targetNamesOrdered {
			if !matchedNames[strings.TrimSpace(norm.NFKC.String(name))] {
				selected = append(selected, wiki52poke.AbilitySeed{NameZh: name})
			}
		}
	}

	if req.Limit > 0 && len(selected) > req.Limit {
		selected = selected[:req.Limit]
	}
	summary.Matched = len(selected)
	summary.Skipped = max(0, summary.Fetched-summary.Matched)

	for _, seed := range selected {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		detail, err := s.source.FetchAbilityDetail(ctx, seed)
		if err != nil {
			recordSyncError(s.logf, "ABILITY-SYNC", &summary.Errors, fmt.Sprintf("%s: %v", seed.NameZh, err))
			continue
		}
		if detail == nil || strings.TrimSpace(detail.NameZh) == "" {
			continue
		}
		if req.DryRun {
			summary.Upserted++
			continue
		}
		srcURL, srcTitle, srcFetchedAt := sourceMetaFromRawPage(detail.Source)
		model := store.AbilityModel{
			NameZh:               detail.NameZh,
			NameJa:               nullableStringPtr(detail.NameJa),
			NameEn:               nullableStringPtr(detail.NameEn),
			Description:          nullableStringPtr(detail.Description),
			EffectDetail:         nullableStringPtr(detail.EffectDetail),
			IntroducedGeneration: detail.IntroducedGeneration,
			SourceURL:            srcURL,
			SourceTitle:          srcTitle,
			SourceFetchedAt:      srcFetchedAt,
		}
		if detail.Number != nil && *detail.Number > 0 {
			model.ID = *detail.Number
		}
		genRows := toStoreGenerationRecords(detail.Generations)
		if err := s.repo.WithTx(ctx, func(tx AbilitySyncRepo) error {
			abilityID, err := tx.UpsertAbility(ctx, &model)
			if err != nil {
				return err
			}
			return tx.UpsertAbilityGenerationRecords(ctx, abilityID, genRows)
		}); err != nil {
			recordSyncError(s.logf, "ABILITY-SYNC", &summary.Errors, fmt.Sprintf("%s: %v", detail.NameZh, err))
			continue
		}
		summary.Upserted++
	}

	s.logf("[ABILITY-SYNC] mode=%s fetched=%d matched=%d upserted=%d errors=%d dryRun=%v",
		mode, summary.Fetched, summary.Matched, summary.Upserted, len(summary.Errors), req.DryRun)
	return summary, nil
}
