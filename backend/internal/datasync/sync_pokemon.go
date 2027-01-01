package datasync

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
	"golang.org/x/text/unicode/norm"
)

// ── Upstream Pokemon Source Contract ──

type PokemonSource interface {
	FetchPokemonList(ctx context.Context) ([]wiki52poke.PokemonSeed, error)
	// FetchPokemonDetail fetches and normalizes one species detail page.
	// existingNameEnByKey lets the source adapter preserve existing form name_en when
	// applying form_name_rules.json.
	FetchPokemonDetail(ctx context.Context, seed wiki52poke.PokemonSeed, existingNameEnByKey map[string]string) (*wiki52poke.PokemonPayload, error)
}

// ── Persistence Contract ──

type PokemonSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx PokemonSyncRepo) error) error
	ListAllPokemonForResolve(ctx context.Context) ([]store.PokemonModel, error)
	ListFormsByPokemonID(ctx context.Context, pokemonID int, defaultFirst bool) ([]store.PokemonFormModel, error)
	BatchFindAbilityIDsByNameZh(ctx context.Context, names []string) (map[string]int, error)
	UpsertPokemon(ctx context.Context, row *store.PokemonModel) (int, error)
	UpsertPokemonForm(ctx context.Context, row *store.PokemonFormModel) (int, error)
	UpsertPokemonFormStats(ctx context.Context, rows []store.PokemonFormStatModel) error
	ReplacePokemonFormMainlineTypes(ctx context.Context, formID int, rows []store.PokemonFormTypeModel) error
	ReplacePokemonFormMainlineAbilities(ctx context.Context, formID int, rows []store.PokemonFormAbilityModel) error
	UpsertPokemonFormImages(ctx context.Context, rows []store.PokemonFormImageModel) error
}

type storePokemonSyncRepo struct{ *store.Store }

func (r *storePokemonSyncRepo) WithTx(ctx context.Context, fn func(tx PokemonSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storePokemonSyncRepo{Store: tx})
	})
}

// PokemonSyncRequest selects which species to synchronize.
type PokemonSyncRequest struct {
	Mode       string   `json:"mode,omitempty"`       // "missing" (default when no targets), "all", "targeted"
	DexNumbers []int    `json:"dexNumbers,omitempty"` // explicit National Dex numbers
	Names      []string `json:"names,omitempty"`      // explicit Simplified Chinese species names
	StartDex   int      `json:"startDex,omitempty"`   // optional inclusive lower bound (e.g. 1026)
	EndDex     int      `json:"endDex,omitempty"`     // optional inclusive upper bound
	Limit      int      `json:"limit,omitempty"`
	DryRun     bool     `json:"dryRun,omitempty"`
}

// PokemonSyncSummary reports telemetry for one pokemon sync run.
// UnknownAbilities lists ability names referenced by parsed forms that are not yet in `abilities`,
// allowing an orchestrator to run ability-sync and backfill cleanly.
type PokemonSyncSummary struct {
	DryRun           bool     `json:"dryRun,omitempty"`
	Mode             string   `json:"mode"`
	Fetched          int      `json:"fetched"`
	Matched          int      `json:"matched"`
	Upserted         int      `json:"upserted"`
	FormsUpserted    int      `json:"formsUpserted"`
	Skipped          int      `json:"skipped"`
	UnknownAbilities []string `json:"unknownAbilities,omitempty"`
	Errors           []string `json:"errors,omitempty"`
}

// PokemonSyncService synchronizes pokemon, pokemon_forms, and form subtables independently.
type PokemonSyncService struct {
	repo   PokemonSyncRepo
	source PokemonSource
	logf   func(format string, args ...any)
}

func NewPokemonSync(st *store.Store, source PokemonSource) *PokemonSyncService {
	return NewPokemonSyncWithRepo(&storePokemonSyncRepo{Store: st}, source)
}

func NewPokemonSyncWithRepo(repo PokemonSyncRepo, source PokemonSource) *PokemonSyncService {
	return &PokemonSyncService{
		repo:   repo,
		source: source,
		logf:   log.Printf,
	}
}

// Sync runs one atomic pokemon + forms synchronization cycle.
func (s *PokemonSyncService) Sync(ctx context.Context, req PokemonSyncRequest) (*PokemonSyncSummary, error) {
	if s.repo == nil || s.source == nil {
		return nil, fmt.Errorf("pokemon sync repository and source are required")
	}
	mode, err := resolvePokemonSyncMode(req)
	if err != nil {
		return nil, err
	}
	summary := &PokemonSyncSummary{
		DryRun: req.DryRun,
		Mode:   mode,
	}

	existingPokes, err := s.repo.ListAllPokemonForResolve(ctx)
	if err != nil {
		return summary, fmt.Errorf("list existing pokemon: %w", err)
	}
	existingByDex := make(map[int]store.PokemonModel, len(existingPokes))
	for _, p := range existingPokes {
		existingByDex[p.ID] = p
	}

	seeds, err := s.source.FetchPokemonList(ctx)
	if err != nil {
		return summary, fmt.Errorf("fetch pokemon list: %w", err)
	}
	summary.Fetched = len(seeds)

	selected := selectPokemonSeeds(seeds, existingByDex, req, mode)
	if req.Limit > 0 && len(selected) > req.Limit {
		selected = selected[:req.Limit]
	}
	summary.Matched = len(selected)
	summary.Skipped = max(0, summary.Fetched-summary.Matched)

	unknownAbSet := make(map[string]bool)
	for _, seed := range selected {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		existingForms, err := s.repo.ListFormsByPokemonID(ctx, seed.DexNumber, true)
		if err != nil {
			recordSyncError(s.logf, "POKEMON-SYNC", &summary.Errors, fmt.Sprintf("#%d %s: list forms: %v", seed.DexNumber, seed.NameZh, err))
			continue
		}
		existingNameEn := buildExistingFormNameEnMap(existingForms)
		detail, err := s.source.FetchPokemonDetail(ctx, seed, existingNameEn)
		if err != nil {
			recordSyncError(s.logf, "POKEMON-SYNC", &summary.Errors, fmt.Sprintf("#%d %s: %v", seed.DexNumber, seed.NameZh, err))
			continue
		}
		if detail == nil || detail.DexNumber <= 0 {
			continue
		}

		// Batch-resolve every ability name referenced by this species in a single store call.
		abNames := collectPokemonAbilityNames(detail)
		abIDByName, err := s.repo.BatchFindAbilityIDsByNameZh(ctx, abNames)
		if err != nil {
			recordSyncError(s.logf, "POKEMON-SYNC", &summary.Errors, fmt.Sprintf("#%d %s: lookup abilities: %v", detail.DexNumber, detail.NameZh, err))
			continue
		}
		for _, abName := range abNames {
			if abIDByName[abName] <= 0 {
				unknownAbSet[abName] = true
			}
		}

		if req.DryRun {
			summary.Upserted++
			summary.FormsUpserted += len(detail.Forms)
			continue
		}

		formsCount, err := s.persistPokemonDetailTx(ctx, detail, existingForms, abIDByName)
		if err != nil {
			recordSyncError(s.logf, "POKEMON-SYNC", &summary.Errors, fmt.Sprintf("#%d %s: %v", detail.DexNumber, detail.NameZh, err))
			continue
		}
		summary.Upserted++
		summary.FormsUpserted += formsCount
	}

	if len(unknownAbSet) > 0 {
		summary.UnknownAbilities = make([]string, 0, len(unknownAbSet))
		for name := range unknownAbSet {
			summary.UnknownAbilities = append(summary.UnknownAbilities, name)
		}
		sort.Strings(summary.UnknownAbilities)
	}

	s.logf("[POKEMON-SYNC] mode=%s fetched=%d matched=%d upserted=%d forms=%d unknownAbilities=%d errors=%d dryRun=%v",
		mode, summary.Fetched, summary.Matched, summary.Upserted, summary.FormsUpserted, len(summary.UnknownAbilities), len(summary.Errors), req.DryRun)
	return summary, nil
}

func resolvePokemonSyncMode(req PokemonSyncRequest) (string, error) {
	mode := strings.TrimSpace(strings.ToLower(req.Mode))
	if mode == "" {
		if len(req.DexNumbers) > 0 || len(req.Names) > 0 || req.StartDex > 0 || req.EndDex > 0 {
			return "targeted", nil
		}
		return "missing", nil
	}
	switch mode {
	case "missing", "all", "targeted":
		return mode, nil
	default:
		return "", fmt.Errorf("invalid pokemon sync mode %q (allowed: missing, all, targeted)", req.Mode)
	}
}

func selectPokemonSeeds(
	seeds []wiki52poke.PokemonSeed,
	existingByDex map[int]store.PokemonModel,
	req PokemonSyncRequest,
	mode string,
) []wiki52poke.PokemonSeed {
	dexSet := make(map[int]bool, len(req.DexNumbers))
	for _, d := range req.DexNumbers {
		if d > 0 {
			dexSet[d] = true
		}
	}
	_, nameSet := normalizeTargetNames(req.Names)
	hasExplicitFilter := len(dexSet) > 0 || len(nameSet) > 0 || req.StartDex > 0 || req.EndDex > 0

	selected := make([]wiki52poke.PokemonSeed, 0, len(seeds))
	for _, seed := range seeds {
		if seed.DexNumber <= 0 {
			continue
		}
		normName := strings.TrimSpace(norm.NFKC.String(seed.NameZh))
		switch mode {
		case "all":
			selected = append(selected, seed)
		case "missing":
			if _, exists := existingByDex[seed.DexNumber]; !exists {
				selected = append(selected, seed)
			}
		case "targeted":
			if !hasExplicitFilter {
				continue
			}
			inRange := (req.StartDex > 0 || req.EndDex > 0) &&
				(req.StartDex <= 0 || seed.DexNumber >= req.StartDex) &&
				(req.EndDex <= 0 || seed.DexNumber <= req.EndDex)
			if dexSet[seed.DexNumber] || nameSet[normName] || inRange {
				selected = append(selected, seed)
			}
		}
	}
	return selected
}

func buildExistingFormNameEnMap(existing []store.PokemonFormModel) map[string]string {
	out := make(map[string]string, len(existing)*2)
	for _, f := range existing {
		nameEn := derefStr(f.NameEn)
		if nameEn == "" {
			continue
		}
		if f.FormType != "" {
			out[f.FormType] = nameEn
		}
		if disp := derefStr(f.DisplayNameZh); disp != "" {
			out[disp] = nameEn
		}
		if f.NameZh != "" {
			if _, ok := out[f.NameZh]; !ok {
				out[f.NameZh] = nameEn
			}
		}
	}
	return out
}

func collectPokemonAbilityNames(detail *wiki52poke.PokemonPayload) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(name string) {
		n := strings.TrimSpace(name)
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, f := range detail.Forms {
		for _, ab := range f.Abilities {
			add(ab)
		}
		add(f.HiddenAbility)
	}
	for _, ch := range detail.AbilityChanges {
		add(ch.Ability)
	}
	return out
}

func (s *PokemonSyncService) persistPokemonDetailTx(
	ctx context.Context,
	detail *wiki52poke.PokemonPayload,
	existingForms []store.PokemonFormModel,
	abIDByName map[string]int,
) (int, error) {
	formsWritten := 0
	err := s.repo.WithTx(ctx, func(tx PokemonSyncRepo) error {
		srcURL, srcTitle, srcFetchedAt := sourceMetaFromRawPage(detail.Source)
		pokeModel := store.PokemonModel{
			ID:                   detail.DexNumber,
			NameZh:               detail.NameZh,
			NameJa:               nullableStringPtr(detail.NameJa),
			NameEn:               nullableStringPtr(detail.NameEn),
			Category:             nullableStringPtr(detail.Category),
			HeightM:              detail.HeightM,
			WeightKg:             detail.WeightKg,
			IntroducedGeneration: detail.IntroducedGeneration,
			SourceURL:            srcURL,
			SourceTitle:          srcTitle,
			SourceFetchedAt:      srcFetchedAt,
		}
		pokemonID, err := tx.UpsertPokemon(ctx, &pokeModel)
		if err != nil {
			return err
		}

		matcher := newExistingFormMatcher(existingForms, detail.NameZh)
		usedTypes := make(map[string]bool, len(detail.Forms))

		for _, form := range detail.Forms {
			formType := form.FormType
			if formType == "" {
				if form.IsDefault {
					formType = "default"
				} else {
					formType = "alternate"
				}
			}
			if usedTypes[formType] {
				suffix := 2
				for usedTypes[fmt.Sprintf("%s-%d", formType, suffix)] {
					suffix++
				}
				formType = fmt.Sprintf("%s-%d", formType, suffix)
			}
			usedTypes[formType] = true

			matchedID := matcher.match(formType, form.DisplayNameZh, form.NameZh, form.IsDefault)
			isDefInt := 0
			if form.IsDefault {
				isDefInt = 1
			}
			formModel := store.PokemonFormModel{
				ID:                   matchedID,
				PokemonID:            pokemonID,
				FormType:             formType,
				FormCategory:         form.FormCategory,
				NameZh:               form.NameZh,
				DisplayNameZh:        nullableStringPtr(form.DisplayNameZh),
				NameEn:               nullableStringPtr(form.NameEn),
				IsDefault:            isDefInt,
				SortOrder:            form.SortOrder,
				Category:             nullableStringPtr(form.Category),
				HeightM:              form.HeightM,
				WeightKg:             form.WeightKg,
				IntroducedGeneration: form.IntroducedGeneration,
			}
			formID, err := tx.UpsertPokemonForm(ctx, &formModel)
			if err != nil {
				return err
			}
			formsWritten++

			if len(form.StatVariants) > 0 {
				statRows := make([]store.PokemonFormStatModel, 0, len(form.StatVariants))
				for _, v := range form.StatVariants {
					statRows = append(statRows, store.PokemonFormStatModel{
						FormID:          formID,
						Generation:      v.Generation,
						GameVersionCode: utils.NormalizeGameVersionCode(v.GameVersionCode),
						HP:              v.HP,
						Atk:             v.Atk,
						Def:             v.Def,
						SpA:             v.SpA,
						SpD:             v.SpD,
						Spe:             v.Spe,
					})
				}
				if err := tx.UpsertPokemonFormStats(ctx, statRows); err != nil {
					return err
				}
			}

			typeRows := buildMainlineFormTypeRows(formID, form.PrimaryType, form.SecondaryType, form.IsDefault, detail.TypeChanges)
			if len(typeRows) > 0 {
				if err := tx.ReplacePokemonFormMainlineTypes(ctx, formID, typeRows); err != nil {
					return err
				}
			}

			if len(form.Abilities) > 0 || form.HiddenAbility != "" {
				abRows := buildMainlineFormAbilityRows(formID, form.Abilities, form.HiddenAbility, form.IsDefault, detail.AbilityChanges, abIDByName)
				if err := tx.ReplacePokemonFormMainlineAbilities(ctx, formID, abRows); err != nil {
					return err
				}
			}

			if len(form.Images) > 0 {
				kinds := make([]string, 0, len(form.Images))
				for kind := range form.Images {
					kinds = append(kinds, kind)
				}
				sort.Strings(kinds)
				imgRows := make([]store.PokemonFormImageModel, 0, len(kinds))
				for _, kind := range kinds {
					img := form.Images[kind]
					if img.URL == "" || kind == "" {
						continue
					}
					imgRows = append(imgRows, store.PokemonFormImageModel{
						FormID:    formID,
						ImageKind: kind,
						URL:       img.URL,
						Alt:       nullableStringPtr(img.Alt),
					})
				}
				if len(imgRows) > 0 {
					if err := tx.UpsertPokemonFormImages(ctx, imgRows); err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	return formsWritten, err
}

func buildMainlineFormTypeRows(
	formID int,
	primary, secondary string,
	isDefault bool,
	changes []wiki52poke.TypeChange,
) []store.PokemonFormTypeModel {
	if primary == "" {
		return nil
	}
	if secondary == primary {
		secondary = ""
	}

	var applicable []wiki52poke.TypeChange
	for _, ch := range changes {
		if ch.BeforeGeneration <= 1 || ch.PrimaryType == "" {
			continue
		}
		if !isDefault && !ch.ApplyToAllForms {
			continue
		}
		sec := ch.SecondaryType
		if sec == ch.PrimaryType {
			sec = ""
		}
		// Skip no-op history (e.g. Rotom default form is Electric/Ghost in both Gen 4 and Gen 5+).
		if ch.PrimaryType == primary && sec == secondary {
			continue
		}
		ch.SecondaryType = sec
		applicable = append(applicable, ch)
	}

	var rows []store.PokemonFormTypeModel
	appendSlice := func(gen int, p, s string) {
		rows = append(rows, store.PokemonFormTypeModel{
			FormID:          formID,
			TypeName:        p,
			Slot:            1,
			Generation:      gen,
			GameVersionCode: "",
		})
		if s != "" && s != p {
			rows = append(rows, store.PokemonFormTypeModel{
				FormID:          formID,
				TypeName:        s,
				Slot:            2,
				Generation:      gen,
				GameVersionCode: "",
			})
		}
	}

	if len(applicable) == 0 {
		appendSlice(0, primary, secondary)
		return rows
	}

	sort.SliceStable(applicable, func(i, j int) bool {
		return applicable[i].BeforeGeneration < applicable[j].BeforeGeneration
	})
	appendSlice(0, applicable[0].PrimaryType, applicable[0].SecondaryType)
	for i := 1; i < len(applicable); i++ {
		if applicable[i].PrimaryType == applicable[i-1].PrimaryType &&
			applicable[i].SecondaryType == applicable[i-1].SecondaryType {
			continue
		}
		appendSlice(applicable[i-1].BeforeGeneration, applicable[i].PrimaryType, applicable[i].SecondaryType)
	}
	appendSlice(applicable[len(applicable)-1].BeforeGeneration, primary, secondary)
	return rows
}

func buildMainlineFormAbilityRows(
	formID int,
	abilities []string,
	hiddenAbility string,
	isDefault bool,
	changes []wiki52poke.AbilityChange,
	abIDByName map[string]int,
) []store.PokemonFormAbilityModel {
	var normalChanges, hiddenChanges []wiki52poke.AbilityChange
	genSet := map[int]bool{0: true}
	for _, ch := range changes {
		if ch.BeforeGeneration <= 1 || ch.Ability == "" {
			continue
		}
		if !isDefault && !ch.ApplyToAllForms {
			continue
		}
		genSet[ch.BeforeGeneration] = true
		if ch.IsHidden {
			hiddenChanges = append(hiddenChanges, ch)
		} else {
			normalChanges = append(normalChanges, ch)
		}
	}

	var rows []store.PokemonFormAbilityModel
	appendGroup := func(gen int, normalAbs []string, hidden string) {
		slot := 1
		for _, abName := range normalAbs {
			var abID *int
			if id := abIDByName[abName]; id > 0 {
				v := id
				abID = &v
			}
			rows = append(rows, store.PokemonFormAbilityModel{
				FormID:          formID,
				AbilityID:       abID,
				AbilityNameZh:   abName,
				Slot:            slot,
				IsHidden:        0,
				Generation:      gen,
				GameVersionCode: "",
			})
			slot++
		}
		if hidden != "" {
			var abID *int
			if id := abIDByName[hidden]; id > 0 {
				v := id
				abID = &v
			}
			rows = append(rows, store.PokemonFormAbilityModel{
				FormID:          formID,
				AbilityID:       abID,
				AbilityNameZh:   hidden,
				Slot:            slot,
				IsHidden:        1,
				Generation:      gen,
				GameVersionCode: "",
			})
		}
	}

	if len(normalChanges) == 0 && len(hiddenChanges) == 0 {
		appendGroup(0, abilities, hiddenAbility)
		return rows
	}

	sort.SliceStable(normalChanges, func(i, j int) bool {
		return normalChanges[i].BeforeGeneration < normalChanges[j].BeforeGeneration
	})
	sort.SliceStable(hiddenChanges, func(i, j int) bool {
		return hiddenChanges[i].BeforeGeneration < hiddenChanges[j].BeforeGeneration
	})
	gens := make([]int, 0, len(genSet))
	for g := range genSet {
		gens = append(gens, g)
	}
	sort.Ints(gens)

	prevSig := ""
	for _, g := range gens {
		// Resolve active normal abilities at generation g: earliest normal change whose BeforeGeneration > g.
		activeNormal := abilities
		for _, ch := range normalChanges {
			if g < ch.BeforeGeneration {
				activeNormal = []string{ch.Ability}
				break
			}
		}
		// Resolve active hidden ability at generation g: earliest hidden change whose BeforeGeneration > g.
		activeHidden := hiddenAbility
		for _, ch := range hiddenChanges {
			if g < ch.BeforeGeneration {
				activeHidden = ch.Ability
				break
			}
		}
		sig := strings.Join(activeNormal, ",") + "|" + activeHidden
		if sig == prevSig {
			continue
		}
		prevSig = sig
		appendGroup(g, activeNormal, activeHidden)
	}
	return rows
}

type existingFormMatcher struct {
	speciesName string
	forms       []store.PokemonFormModel
	byType      map[string]store.PokemonFormModel
	byLabel     map[string]store.PokemonFormModel
	defaultForm *store.PokemonFormModel
	used        map[int]bool
}

func newExistingFormMatcher(forms []store.PokemonFormModel, speciesName string) *existingFormMatcher {
	m := &existingFormMatcher{
		speciesName: speciesName,
		forms:       forms,
		byType:      make(map[string]store.PokemonFormModel, len(forms)),
		byLabel:     make(map[string]store.PokemonFormModel, len(forms)*2),
		used:        make(map[int]bool, len(forms)),
	}
	for _, f := range forms {
		if f.FormType != "" {
			m.byType[f.FormType] = f
		}
		if disp := derefStr(f.DisplayNameZh); disp != "" {
			m.byLabel[disp] = f
		}
		if f.NameZh != "" {
			if _, ok := m.byLabel[f.NameZh]; !ok {
				m.byLabel[f.NameZh] = f
			}
		}
		if f.IsDefault == 1 {
			cp := f
			m.defaultForm = &cp
		}
	}
	return m
}

func (m *existingFormMatcher) match(formType, displayZh, canonicalZh string, isDefault bool) int {
	if isDefault && m.defaultForm != nil && !m.used[m.defaultForm.ID] {
		m.used[m.defaultForm.ID] = true
		return m.defaultForm.ID
	}
	if ex, ok := m.byType[formType]; ok && !m.used[ex.ID] {
		m.used[ex.ID] = true
		return ex.ID
	}
	if displayZh != "" {
		if ex, ok := m.byLabel[displayZh]; ok && !m.used[ex.ID] {
			m.used[ex.ID] = true
			return ex.ID
		}
	}
	if canonicalZh != "" {
		if ex, ok := m.byLabel[canonicalZh]; ok && !m.used[ex.ID] {
			m.used[ex.ID] = true
			return ex.ID
		}
	}
	if !isDefault {
		compact := normalizeFormCompact(displayZh, m.speciesName)
		if compact != "" {
			for _, ex := range m.forms {
				if ex.IsDefault == 1 || m.used[ex.ID] {
					continue
				}
				if normalizeFormCompact(derefStr(ex.DisplayNameZh), m.speciesName) == compact ||
					normalizeFormCompact(ex.NameZh, m.speciesName) == compact {
					m.used[ex.ID] = true
					return ex.ID
				}
			}
		}
	}
	return 0
}
