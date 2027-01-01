package wiki52poke

import (
	"context"
	"errors"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/source/snapshot"
)

func (c *Client) FetchPokemonList(ctx context.Context) ([]PokemonSeed, error) {
	u := orDefault(c.PokemonListURL, PokemonListURL)
	page, err := c.LoadOrFetch(ctx, "pokemon-list", u)
	if err != nil {
		return nil, err
	}
	return ParsePokemonListPage(page.HTML), nil
}

func (c *Client) FetchPokemonDetail(
	ctx context.Context,
	seed PokemonSeed,
	existingNameEnByKey map[string]string,
) (*PokemonPayload, error) {
	detailURL := strings.TrimSpace(seed.DetailURL)
	if detailURL == "" {
		detailURL = BuildWikiURL(seed.NameZh)
	}
	seed.DetailURL = detailURL
	page, err := c.LoadOrFetch(ctx, PokemonCacheKey(seed.DexNumber), detailURL)
	if err != nil {
		return nil, err
	}
	payload := NormalizePokemonDetailPage(page, seed)

	if len(payload.Generations) > 0 {
		minG := payload.Generations[0]
		for _, g := range payload.Generations[1:] {
			if g < minG {
				minG = g
			}
		}
		if minG > 0 {
			payload.IntroducedGeneration = &minG
		}
	}

	rawForms := payload.Forms
	if len(rawForms) == 0 {
		rawForms = []FormPayload{{
			NameZh:               payload.NameZh,
			NameEn:               payload.NameEn,
			FormType:             "default",
			FormCategory:         "default",
			IsDefault:            true,
			SortOrder:            0,
			Category:             payload.Category,
			HeightM:              payload.HeightM,
			WeightKg:             payload.WeightKg,
			IntroducedGeneration: payload.IntroducedGeneration,
			PrimaryType:          payload.PrimaryType,
			SecondaryType:        payload.SecondaryType,
			Abilities:            payload.Abilities,
			HiddenAbility:        payload.HiddenAbility,
			BaseStats:            payload.BaseStats,
			Images:               payload.Images,
		}}
	}

	normalizedForms := make([]FormPayload, 0, len(rawForms))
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
		formNameEn := ResolveFormNameEn(payload.NameEn, label, f.IsDefault, existingEn, f.FormType, f.FormCategory)
		formType := DeriveFormType(payload.NameEn, formNameEn, label, f.IsDefault)
		hint := f.FormCategory
		if hint == "" {
			hint = f.FormType
		}
		formCategory := DeriveFormCategory(formType, hint)
		canonicalZh := CanonicalFormNameZh(payload.NameZh, displayZh, formType, formCategory, f.IsDefault)

		statVariants := f.StatVariants
		if len(statVariants) == 0 && f.BaseStats != nil {
			s := f.BaseStats
			statVariants = []StatVariant{{
				Generation: 0,
				HP:         s.HP,
				Atk:        s.Atk,
				Def:        s.Def,
				SpA:        s.SpA,
				SpD:        s.SpD,
				Spe:        s.Spe,
			}}
		}

		introGen := f.IntroducedGeneration
		if introGen == nil {
			if f.IsDefault {
				introGen = payload.IntroducedGeneration
			} else {
				introGen = inferFormIntroducedGeneration(payload.IntroducedGeneration, formCategory, formType, false)
			}
		}

		normalizedForms = append(normalizedForms, FormPayload{
			FormType:              formType,
			FormCategory:          formCategory,
			NameZh:                canonicalZh,
			DisplayNameZh:         displayZh,
			NameEn:                formNameEn,
			IsDefault:             f.IsDefault,
			SortOrder:             f.SortOrder,
			Category:              f.Category,
			HeightM:               f.HeightM,
			WeightKg:              f.WeightKg,
			WeightExplicitUnknown: f.WeightExplicitUnknown,
			IntroducedGeneration:  introGen,
			PrimaryType:           NormalizeTypeName(f.PrimaryType),
			SecondaryType:         NormalizeTypeName(f.SecondaryType),
			Abilities:             f.Abilities,
			HiddenAbility:         f.HiddenAbility,
			BaseStats:             f.BaseStats,
			StatVariants:          statVariants,
			Images:                f.Images,
		})
	}
	payload.Forms = normalizedForms
	return &payload, nil
}

func (c *Client) FetchFormItemBindings(ctx context.Context) ([]FormItemBinding, error) {
	pages := []struct {
		key string
		url string
		fn  func(string, string) []FormItemBinding
	}{
		{"mega_evolution", orDefault(c.MegaEvolutionPageURL, MegaEvolutionPageURL), ExtractMegaBindings},
		{"primal_reversion", orDefault(c.PrimalReversionPageURL, PrimalReversionPageURL), ExtractPrimalBindings},
		{"silvally", orDefault(c.SilvallyPageURL, SilvallyPageURL), ExtractSilvallyBindings},
		{"arceus", orDefault(c.ArceusPageURL, ArceusPageURL), ExtractArceusBindings},
		{"genesect", orDefault(c.GenesectPageURL, GenesectPageURL), ExtractGenesectBindings},
	}

	var out []FormItemBinding
	for _, p := range pages {
		page, err := c.LoadOrFetch(ctx, p.key, p.url)
		if err != nil {
			if errors.Is(err, snapshot.ErrPageNotFound) {
				continue
			}
			return nil, err
		}
		out = append(out, p.fn(page.HTML, page.URL)...)
	}
	return out, nil
}

func (c *Client) FetchEvolutionSteps(ctx context.Context, dexNumber int, nameZh, sourceURL string) ([]EvolutionStep, error) {
	targetURL := strings.TrimSpace(sourceURL)
	if targetURL == "" {
		targetURL = BuildWikiURL(nameZh)
	}
	page, err := c.LoadOrFetch(ctx, PokemonCacheKey(dexNumber), targetURL)
	if err != nil {
		if errors.Is(err, snapshot.ErrPageNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return ParseEvolutionChain(page.HTML, nameZh), nil
}

func (c *Client) FetchLearnset(ctx context.Context, dexNumber int, nameZh string, generation int) (map[string][]LearnsetEntry, error) {
	targetURL := BuildLearnsetPageURL(nameZh, generation)
	cacheKey := LearnsetCacheKey(dexNumber, generation)
	page, err := c.LoadOrFetch(ctx, cacheKey, targetURL)
	if err != nil {
		if errors.Is(err, snapshot.ErrPageNotFound) {
			return nil, nil
		}
		return nil, err
	}
	parsed := ParseLearnsetPage(page, generation)
	if len(parsed) == 0 {
		return nil, nil
	}
	return parsed, nil
}
