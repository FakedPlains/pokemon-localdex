package datasync

import (
	"sort"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/wiki52poke"
	"github.com/fakedplains/pokemon-localdex/internal/store"
)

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
