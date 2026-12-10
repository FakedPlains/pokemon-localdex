package service

import (
	"context"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
)

// Type aliases so api handlers depend solely on internal/service.
type (
	DamageCalcInput  = battle.DamageCalcInput
	DamageCalcResult = battle.DamageCalcResult
)

// CalculateDamage orchestrates the pure Go Smogon damage engine using
// the service's store-backed battle.NameLookup implementation.
func (s *Service) CalculateDamage(ctx context.Context, input DamageCalcInput) (*DamageCalcResult, error) {
	return battle.CalculateDamage(ctx, input, s)
}

// ── battle.NameLookup implementation ──

func (s *Service) PokemonNameEn(ctx context.Context, opts battle.PokemonLookupOpts) (string, error) {
	if opts.FormID != "" {
		if fid, err := strconv.Atoi(opts.FormID); err == nil && fid > 0 {
			if name, err := s.store.FindFormNameEnByID(ctx, fid); err == nil && name != "" {
				return name, nil
			}
		}
	}

	if opts.PokemonID != "" {
		if pid, err := strconv.Atoi(opts.PokemonID); err == nil && pid > 0 {
			if name, err := s.store.FindDefaultFormNameEnByPokemonID(ctx, pid); err == nil && name != "" {
				return name, nil
			}
			if name, err := s.store.FindPokemonNameEnByID(ctx, pid); err == nil && name != "" {
				return name, nil
			}
		}
	}

	if opts.Name != "" {
		if name, err := s.store.FindFormNameEnByNameZh(ctx, opts.Name); err == nil && name != "" {
			return name, nil
		}
		if name, err := s.store.FindPokemonNameEnByNameZh(ctx, opts.Name); err == nil && name != "" {
			return name, nil
		}
	}

	return "", nil
}

func (s *Service) EntityNameEn(ctx context.Context, kind string, id string, nameZh string) (string, error) {
	nid, _ := strconv.Atoi(id)
	switch kind {
	case "move":
		return s.store.FindMoveNameEn(ctx, nid, nameZh)
	case "ability":
		return s.store.FindAbilityNameEn(ctx, nid, nameZh)
	case "item":
		return s.store.FindItemNameEn(ctx, nid, nameZh)
	default:
		return "", nil
	}
}

func (s *Service) GetDamageModifier(ctx context.Context, kind string, id string, nameZh string, generation int) (*battle.DamageModifierInfo, error) {
	var entityID int
	if id != "" {
		if nid, err := strconv.Atoi(id); err == nil && nid > 0 {
			entityID = nid
		}
	}
	if entityID == 0 && nameZh != "" {
		switch kind {
		case "ability":
			if nid, err := s.store.FindAbilityIDByNameZh(ctx, nameZh); err == nil {
				entityID = nid
			}
		case "item":
			if nid, err := s.store.FindItemIDByNameZh(ctx, nameZh); err == nil {
				entityID = nid
			}
		default:
			return nil, nil
		}
	}
	if entityID == 0 {
		return nil, nil
	}

	row, err := s.store.FindBattleEffectModifier(ctx, kind, entityID, generation)
	if err != nil || row == nil || row.ModifierValue == nil {
		return nil, err
	}
	return &battle.DamageModifierInfo{
		Value:        *row.ModifierValue,
		EffectType:   row.EffectType,
		AffectedStat: row.AffectedStat,
	}, nil
}
