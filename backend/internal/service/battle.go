package service

import (
	"context"
	"strconv"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
)

// Type aliases so api handlers depend solely on internal/service.
type (
	DamageCalcInput           = battle.DamageCalcInput
	DamageCalcResult          = battle.DamageCalcResult
	DamageCalcBatchItemResult = battle.DamageCalcBatchItemResult
)

const MaxBattleBatchSize = battle.MaxBatchSize

var ErrBattleInternal = battle.ErrInternal

// WarmupBattleEngine pre-compiles and initializes one warm goja runtime in the bounded VM pool.
func (s *Service) WarmupBattleEngine(ctx context.Context) error {
	return battle.Warmup(ctx)
}

// CalculateDamage orchestrates the pure Go Smogon damage engine using
// the service's store-backed battle.NameLookup implementation.
func (s *Service) CalculateDamage(ctx context.Context, input DamageCalcInput) (*DamageCalcResult, error) {
	return battle.CalculateDamage(ctx, input, s)
}

// CalculateDamageBatch evaluates multiple damage calculations within a single bounded VM slot.
func (s *Service) CalculateDamageBatch(ctx context.Context, inputs []DamageCalcInput) ([]DamageCalcBatchItemResult, error) {
	return battle.CalculateDamageBatch(ctx, inputs, s)
}

// ── battle.NameLookup implementation ──

func (s *Service) PokemonNameEn(ctx context.Context, opts battle.PokemonLookupOpts) (string, error) {
	cacheKey := "poke:" + opts.FormID + "|" + opts.PokemonID + "|" + opts.Name
	if cached, ok := s.nameCache.Get(cacheKey); ok {
		return cached, nil
	}

	if opts.FormID != "" {
		if fid, err := strconv.Atoi(opts.FormID); err == nil && fid > 0 {
			name, err := s.store.FindFormNameEnByID(ctx, fid)
			if err != nil {
				return "", err
			}
			if name != "" {
				s.nameCache.Set(cacheKey, name)
				return name, nil
			}
		}
	}

	if opts.PokemonID != "" {
		if pid, err := strconv.Atoi(opts.PokemonID); err == nil && pid > 0 {
			name, err := s.store.FindDefaultFormNameEnByPokemonID(ctx, pid)
			if err != nil {
				return "", err
			}
			if name != "" {
				s.nameCache.Set(cacheKey, name)
				return name, nil
			}
			name, err = s.store.FindPokemonNameEnByID(ctx, pid)
			if err != nil {
				return "", err
			}
			if name != "" {
				s.nameCache.Set(cacheKey, name)
				return name, nil
			}
		}
	}

	if opts.Name != "" {
		name, err := s.store.FindFormNameEnByNameZh(ctx, opts.Name)
		if err != nil {
			return "", err
		}
		if name != "" {
			s.nameCache.Set(cacheKey, name)
			return name, nil
		}
		name, err = s.store.FindPokemonNameEnByNameZh(ctx, opts.Name)
		if err != nil {
			return "", err
		}
		if name != "" {
			s.nameCache.Set(cacheKey, name)
			return name, nil
		}
	}

	s.nameCache.Set(cacheKey, "")
	return "", nil
}

func (s *Service) EntityNameEn(ctx context.Context, kind string, id string, nameZh string) (string, error) {
	if id == "" && nameZh == "" {
		return "", nil
	}
	cacheKey := kind + ":" + id + "|" + nameZh
	if cached, ok := s.nameCache.Get(cacheKey); ok {
		return cached, nil
	}

	nid, _ := strconv.Atoi(id)
	var (
		name string
		err  error
	)
	switch kind {
	case "move":
		name, err = s.store.FindMoveNameEn(ctx, nid, nameZh)
	case "ability":
		name, err = s.store.FindAbilityNameEn(ctx, nid, nameZh)
	case "item":
		name, err = s.store.FindItemNameEn(ctx, nid, nameZh)
	default:
		return "", nil
	}
	if err == nil {
		s.nameCache.Set(cacheKey, name)
	}
	return name, err
}

func (s *Service) GetDamageModifier(ctx context.Context, kind string, id string, nameZh string, generation int) (*battle.DamageModifierInfo, error) {
	if id == "" && nameZh == "" {
		return nil, nil
	}
	cacheKey := kind + ":" + id + "|" + nameZh + "|" + strconv.Itoa(generation)
	if cached, ok := s.modifierCache.Get(cacheKey); ok {
		return cached, nil
	}

	var entityID int
	if id != "" {
		if nid, err := strconv.Atoi(id); err == nil && nid > 0 {
			entityID = nid
		}
	}
	if entityID == 0 && nameZh != "" {
		var (
			nid int
			err error
		)
		switch kind {
		case "ability":
			nid, err = s.store.FindAbilityIDByNameZh(ctx, nameZh)
		case "item":
			nid, err = s.store.FindItemIDByNameZh(ctx, nameZh)
		default:
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		entityID = nid
	}
	if entityID == 0 {
		s.modifierCache.Set(cacheKey, nil)
		return nil, nil
	}

	row, err := s.store.FindBattleEffectModifier(ctx, kind, entityID, generation)
	if err != nil {
		return nil, err
	}
	if row == nil || row.ModifierValue == nil {
		s.modifierCache.Set(cacheKey, nil)
		return nil, nil
	}
	info := &battle.DamageModifierInfo{
		Value:        *row.ModifierValue,
		EffectType:   row.EffectType,
		AffectedStat: row.AffectedStat,
	}
	s.modifierCache.Set(cacheKey, info)
	return info, nil
}
