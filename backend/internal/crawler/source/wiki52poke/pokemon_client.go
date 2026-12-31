package wiki52poke

import (
	"context"
	"errors"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/crawler"
	"github.com/fakedplains/pokemon-localdex/internal/service"
)

func (c *CatalogClient) FetchPokemonList(ctx context.Context) ([]service.PokemonSeedInput, error) {
	u := orDefault(c.PokemonListURL, crawler.PokemonListURL)
	page, err := c.LoadOrFetch(ctx, "pokemon-list", u)
	if err != nil {
		return nil, err
	}
	parsed := crawler.ParsePokemonListPage(page.HTML)
	out := make([]service.PokemonSeedInput, 0, len(parsed))
	for _, s := range parsed {
		out = append(out, service.PokemonSeedInput{
			DexNumber:   s.DexNumber,
			NameZh:      s.NameZh,
			NameJa:      s.NameJa,
			NameEn:      s.NameEn,
			DetailURL:   s.DetailURL,
			Generations: s.Generations,
		})
	}
	return out, nil
}

func (c *CatalogClient) FetchPokemonDetail(
	ctx context.Context,
	seed service.PokemonSeedInput,
	existingNameEnByKey map[string]string,
) (*service.PokemonDetailInput, error) {
	detailURL := strings.TrimSpace(seed.DetailURL)
	if detailURL == "" {
		detailURL = crawler.BuildWikiURL(seed.NameZh)
	}
	page, err := c.LoadOrFetch(ctx, crawler.PokemonCacheKey(seed.DexNumber), detailURL)
	if err != nil {
		return nil, err
	}
	payload := crawler.NormalizePokemonDetailPage(page, crawler.PokemonSeed{
		DexNumber:   seed.DexNumber,
		NameZh:      seed.NameZh,
		NameJa:      seed.NameJa,
		NameEn:      seed.NameEn,
		DetailURL:   detailURL,
		Generations: seed.Generations,
	})

	var introGen *int
	if len(payload.Generations) > 0 {
		minG := payload.Generations[0]
		for _, g := range payload.Generations[1:] {
			if g < minG {
				minG = g
			}
		}
		if minG > 0 {
			introGen = &minG
		}
	}

	rawForms := payload.Forms
	if len(rawForms) == 0 {
		rawForms = []crawler.FormPayload{{
			NameZh:        payload.NameZh,
			NameEn:        payload.NameEn,
			FormType:      "default",
			FormCategory:  "default",
			IsDefault:     true,
			SortOrder:     0,
			PrimaryType:   payload.PrimaryType,
			SecondaryType: payload.SecondaryType,
			Abilities:     payload.Abilities,
			HiddenAbility: payload.HiddenAbility,
			BaseStats:     payload.BaseStats,
			Images:        payload.Images,
		}}
	}

	forms := make([]service.PokemonFormInput, 0, len(rawForms))
	for _, f := range rawForms {
		displayZh := f.NameZh
		existingEn := f.NameEn
		if existingEn == "" && existingNameEnByKey != nil {
			existingEn = existingNameEnByKey[displayZh]
			if existingEn == "" {
				existingEn = existingNameEnByKey[f.FormType]
			}
		}
		label := displayZh
		if label == "" {
			label = f.FormType
		}
		formNameEn := crawler.ResolveFormNameEn(payload.NameEn, label, f.IsDefault, existingEn, f.FormType, f.FormCategory)
		formType := crawler.DeriveFormType(payload.NameEn, formNameEn, label, f.IsDefault)
		hint := f.FormCategory
		if hint == "" {
			hint = f.FormType
		}
		formCategory := crawler.DeriveFormCategory(formType, hint)
		canonicalZh := crawler.CanonicalFormNameZh(payload.NameZh, displayZh, formType, formCategory, f.IsDefault)

		var statVariants []service.PokemonStatVariantInput
		if len(f.StatVariants) > 0 {
			for _, v := range f.StatVariants {
				statVariants = append(statVariants, service.PokemonStatVariantInput{
					Generation:      v.Generation,
					GameVersionCode: v.GameVersionCode,
					HP:              v.HP,
					Atk:             v.Atk,
					Def:             v.Def,
					SpA:             v.SpA,
					SpD:             v.SpD,
					Spe:             v.Spe,
				})
			}
		} else if f.BaseStats != nil {
			s := f.BaseStats
			statVariants = append(statVariants, service.PokemonStatVariantInput{
				Generation: 0,
				HP:         s.HP,
				Atk:        s.Atk,
				Def:        s.Def,
				SpA:        s.SpA,
				SpD:        s.SpD,
				Spe:        s.Spe,
			})
		}

		var imgs []service.PokemonImageInput
		for kind, img := range f.Images {
			if img.URL == "" {
				continue
			}
			imgs = append(imgs, service.PokemonImageInput{
				Kind: kind,
				URL:  img.URL,
				Alt:  img.Alt,
			})
		}

		forms = append(forms, service.PokemonFormInput{
			FormType:      formType,
			FormCategory:  formCategory,
			NameZh:        canonicalZh,
			DisplayNameZh: displayZh,
			NameEn:        formNameEn,
			IsDefault:     f.IsDefault,
			SortOrder:     f.SortOrder,
			PrimaryType:   crawler.NormalizeTypeName(f.PrimaryType),
			SecondaryType: crawler.NormalizeTypeName(f.SecondaryType),
			Abilities:     f.Abilities,
			HiddenAbility: f.HiddenAbility,
			StatVariants:  statVariants,
			Images:        imgs,
		})
	}

	changes := make([]service.PokemonAbilityChangeInput, 0, len(payload.AbilityChanges))
	for _, ch := range payload.AbilityChanges {
		changes = append(changes, service.PokemonAbilityChangeInput{
			BeforeGeneration: ch.BeforeGeneration,
			Ability:          ch.Ability,
		})
	}

	return &service.PokemonDetailInput{
		DexNumber:            payload.DexNumber,
		NameZh:               payload.NameZh,
		NameJa:               payload.NameJa,
		NameEn:               payload.NameEn,
		Category:             payload.Category,
		HeightM:              payload.HeightM,
		WeightKg:             payload.WeightKg,
		IntroducedGeneration: introGen,
		AbilityChanges:       changes,
		Forms:                forms,
		Meta:                 toSyncPageMeta(page),
	}, nil
}

func (c *CatalogClient) FetchFormItemBindings(ctx context.Context) ([]service.FormItemBindingInput, error) {
	pages := []struct {
		key string
		url string
		fn  func(string, string) []crawler.FormItemBinding
	}{
		{"mega_evolution", orDefault(c.MegaEvolutionPageURL, crawler.MegaEvolutionPageURL), crawler.ExtractMegaBindings},
		{"primal_reversion", orDefault(c.PrimalReversionPageURL, crawler.PrimalReversionPageURL), crawler.ExtractPrimalBindings},
		{"silvally", orDefault(c.SilvallyPageURL, crawler.SilvallyPageURL), crawler.ExtractSilvallyBindings},
		{"arceus", orDefault(c.ArceusPageURL, crawler.ArceusPageURL), crawler.ExtractArceusBindings},
		{"genesect", orDefault(c.GenesectPageURL, crawler.GenesectPageURL), crawler.ExtractGenesectBindings},
	}

	var out []service.FormItemBindingInput
	for _, p := range pages {
		page, err := c.LoadOrFetch(ctx, p.key, p.url)
		if err != nil {
			if errors.Is(err, crawler.ErrPageNotFound) {
				continue
			}
			return nil, err
		}
		for _, b := range p.fn(page.HTML, page.URL) {
			out = append(out, service.FormItemBindingInput{
				PokemonNameZh: b.PokemonNameZh,
				FormNameZh:    b.FormNameZh,
				ItemNameZh:    b.ItemNameZh,
				FormType:      b.FormType,
				Source:        b.Source,
			})
		}
	}
	return out, nil
}

func (c *CatalogClient) FetchEvolutionSteps(ctx context.Context, dexNumber int, nameZh, sourceURL string) ([]service.EvolutionStepInput, error) {
	targetURL := strings.TrimSpace(sourceURL)
	if targetURL == "" {
		targetURL = crawler.BuildWikiURL(nameZh)
	}
	page, err := c.LoadOrFetch(ctx, crawler.PokemonCacheKey(dexNumber), targetURL)
	if err != nil {
		if errors.Is(err, crawler.ErrPageNotFound) {
			return nil, nil
		}
		return nil, err
	}
	steps := crawler.ParseEvolutionChain(page.HTML, nameZh)
	out := make([]service.EvolutionStepInput, 0, len(steps))
	for _, s := range steps {
		out = append(out, service.EvolutionStepInput{
			FromName:  s.FromName,
			FromForm:  s.FromForm,
			ToName:    s.ToName,
			ToForm:    s.ToForm,
			Stage:     s.Stage,
			Condition: s.Condition,
			Method:    s.Method,
			Level:     s.Level,
			Item:      s.Item,
			Notes:     s.Notes,
		})
	}
	return out, nil
}

func (c *CatalogClient) FetchLearnset(ctx context.Context, dexNumber int, nameZh string, generation int) (map[string][]service.LearnsetEntryInput, error) {
	targetURL := crawler.BuildLearnsetPageURL(nameZh, generation)
	cacheKey := crawler.LearnsetCacheKey(dexNumber, generation)
	page, err := c.LoadOrFetch(ctx, cacheKey, targetURL)
	if err != nil {
		if errors.Is(err, crawler.ErrPageNotFound) {
			return nil, nil
		}
		return nil, err
	}
	parsed := crawler.ParseLearnsetPage(page, generation)
	if len(parsed) == 0 {
		return nil, nil
	}
	out := make(map[string][]service.LearnsetEntryInput, len(parsed))
	for label, entries := range parsed {
		list := make([]service.LearnsetEntryInput, 0, len(entries))
		for _, e := range entries {
			list = append(list, service.LearnsetEntryInput{
				MoveNameZh:      e.MoveNameZh,
				LearnMethod:     e.LearnMethod,
				Level:           e.Level,
				TMNumber:        e.TMNumber,
				GameVersionCode: e.GameVersionCode,
				Notes:           e.Notes,
			})
		}
		out[label] = list
	}
	return out, nil
}
