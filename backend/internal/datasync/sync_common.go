package datasync

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/pokechamdb"
	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"golang.org/x/text/unicode/norm"
)

// Compile-time contract checks ensuring concrete source clients satisfy narrow datasync interfaces.
var (
	_ AbilitySource         = (*wiki52poke.Client)(nil)
	_ ItemSource            = (*wiki52poke.Client)(nil)
	_ MoveSource            = (*wiki52poke.Client)(nil)
	_ FieldEffectSyncSource = (*wiki52poke.Client)(nil)
	_ PokemonSource         = (*wiki52poke.Client)(nil)
	_ FormItemSource        = (*wiki52poke.Client)(nil)
	_ EvolutionSource       = (*wiki52poke.Client)(nil)
	_ LearnsetSource        = (*wiki52poke.Client)(nil)
	_ ChampionsSource       = (*wiki52poke.ChampionsClient)(nil)
	_ ChampionsSeasonSource = (*wiki52poke.ChampionsClient)(nil)
	_ UsageSource           = (*pokechamdb.Client)(nil)
)

// EntitySyncRequest is the shared request contract for independent base-entity sync jobs
// (abilities, items, moves, field effects).
type EntitySyncRequest struct {
	Mode       string   `json:"mode,omitempty"`       // "missing" (default), "all", "targeted"
	Names      []string `json:"names,omitempty"`      // exact Simplified Chinese names to sync
	RefreshGen int      `json:"refreshGen,omitempty"` // sync entries introduced in this generation (e.g. 10 or 99)
	Limit      int      `json:"limit,omitempty"`      // optional cap (0 = unlimited)
	DryRun     bool     `json:"dryRun,omitempty"`
}

// EntitySyncSummary reports telemetry for one base-entity sync run.
type EntitySyncSummary struct {
	DryRun   bool     `json:"dryRun,omitempty"`
	Mode     string   `json:"mode"`
	Fetched  int      `json:"fetched"`
	Matched  int      `json:"matched"`
	Upserted int      `json:"upserted"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors,omitempty"`
}

func resolveEntitySyncMode(req EntitySyncRequest) (string, error) {
	mode := strings.TrimSpace(strings.ToLower(req.Mode))
	if mode == "" {
		if len(req.Names) > 0 || req.RefreshGen > 0 {
			return "targeted", nil
		}
		return "missing", nil
	}
	switch mode {
	case "missing", "all", "targeted":
		return mode, nil
	default:
		return "", fmt.Errorf("invalid sync mode %q (allowed: missing, all, targeted)", req.Mode)
	}
}

// normalizeTargetNames returns deduplicated raw-trimmed names (preserving fullwidth glyphs
// like Ｘ/Ｙ/Ｚ for direct wiki URL fallback) alongside an NFKC-normalized lookup set.
func normalizeTargetNames(names []string) ([]string, map[string]bool) {
	ordered := make([]string, 0, len(names))
	set := make(map[string]bool, len(names))
	for _, raw := range names {
		trimmed := strings.TrimSpace(raw)
		key := strings.TrimSpace(norm.NFKC.String(trimmed))
		if key == "" || set[key] {
			continue
		}
		set[key] = true
		ordered = append(ordered, trimmed)
	}
	return ordered, set
}

func toStoreGenerationRecords(in []wiki52poke.GenerationRecord) []store.GenerationRecordUpsert {
	if len(in) == 0 {
		return nil
	}
	out := make([]store.GenerationRecordUpsert, 0, len(in))
	for _, r := range in {
		if r.Generation <= 0 || strings.TrimSpace(r.Description) == "" {
			continue
		}
		verEx := 0
		if r.VersionExclusive {
			verEx = 1
		}
		var structuredJSON *string
		if r.Structured != nil && len(r.Structured.Blocks) > 0 {
			if raw, err := json.Marshal(r.Structured); err == nil {
				s := string(raw)
				structuredJSON = &s
			}
		}
		out = append(out, store.GenerationRecordUpsert{
			Generation:       r.Generation,
			GameVersionCode:  utils.NormalizeGameVersionCode(r.GameVersionCode),
			Description:      strings.TrimSpace(r.Description),
			Notes:            nullableStringPtr(r.Notes),
			VersionExclusive: verEx,
			StructuredData:   structuredJSON,
		})
	}
	return out
}

func sourceMetaFromRawPage(page *snapshot.RawPage) (url, title, fetchedAt *string) {
	if page == nil {
		return nil, nil, nil
	}
	return nullableStringPtr(page.URL), nullableStringPtr(page.Title), nullableStringPtr(page.FetchedAt)
}

func normalizeSyncKey(s string) string {
	s = strings.TrimSpace(norm.NFKC.String(s))
	s = strings.Join(strings.Fields(s), "")
	return strings.ToLower(s)
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func nullableStringPtr(s string) *string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// recordSyncError appends a per-entry failure to summary.Errors and emits it immediately
// so partial sync errors stay visible in container logs even when the job continues and
// finishes with a nil top-level error.
func recordSyncError(logf func(string, ...any), tag string, errs *[]string, msg string) {
	*errs = append(*errs, msg)
	if logf != nil {
		logf("[%s] [error] %s", tag, msg)
	}
}
