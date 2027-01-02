package datasync

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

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

func hasScope(scopes []string, target string) bool {
	return slices.Contains(scopes, target)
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
	regsSnap *wiki52poke.ChampionsRegulationsSnapshot,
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
