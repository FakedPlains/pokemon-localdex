package service

import (
	"fmt"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"golang.org/x/text/unicode/norm"
)

// SyncPageMeta carries provenance metadata for one fetched upstream wiki page.
type SyncPageMeta struct {
	URL       string
	Title     string
	FetchedAt string
}

// GenerationRecordInput carries one generation/version change description parsed from upstream.
type GenerationRecordInput struct {
	Generation       int
	GameVersionCode  string
	Description      string
	Notes            string
	VersionExclusive bool
}

// CatalogEntitySyncRequest is the shared request contract for independent dictionary sync jobs
// (abilities, items, moves, field effects).
type CatalogEntitySyncRequest struct {
	Mode       string   `json:"mode,omitempty"`       // "missing" (default), "all", "targeted"
	Names      []string `json:"names,omitempty"`      // exact Simplified Chinese names to sync
	RefreshGen int      `json:"refreshGen,omitempty"` // sync entries introduced in this generation (e.g. 10 or 99)
	Limit      int      `json:"limit,omitempty"`      // optional cap (0 = unlimited)
	DryRun     bool     `json:"dryRun,omitempty"`
}

// CatalogEntitySyncSummary reports telemetry for one dictionary sync run.
type CatalogEntitySyncSummary struct {
	DryRun   bool     `json:"dryRun,omitempty"`
	Mode     string   `json:"mode"`
	Fetched  int      `json:"fetched"`
	Matched  int      `json:"matched"`
	Upserted int      `json:"upserted"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors,omitempty"`
}

func resolveCatalogSyncMode(req CatalogEntitySyncRequest) (string, error) {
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

func toStoreGenerationRecords(in []GenerationRecordInput) []store.GenerationRecordUpsert {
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
		out = append(out, store.GenerationRecordUpsert{
			Generation:       r.Generation,
			GameVersionCode:  strings.TrimSpace(r.GameVersionCode),
			Description:      strings.TrimSpace(r.Description),
			Notes:            nullableStringPtr(r.Notes),
			VersionExclusive: verEx,
		})
	}
	return out
}

func normalizeSyncKey(s string) string {
	s = strings.TrimSpace(norm.NFKC.String(s))
	s = strings.Join(strings.Fields(s), "")
	return strings.ToLower(s)
}
