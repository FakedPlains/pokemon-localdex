package service

import (
	"context"
)

// ── Field Effect DTOs ──

type FieldEffectSummary struct {
	ID                   int    `json:"id"`
	Kind                 int    `json:"kind"`
	Key                  string `json:"key"`
	NameZh               string `json:"nameZh"`
	NameEn               string `json:"nameEn,omitempty"`
	NameJa               string `json:"nameJa,omitempty"`
	Description          string `json:"description,omitempty"`
	IntroducedGeneration *int   `json:"introducedGeneration,omitempty"`
	MaxTurns             *int   `json:"maxTurns,omitempty"`
	MaxLayers            *int   `json:"maxLayers,omitempty"`
}

type FieldEffectModifier struct {
	ID                   int      `json:"id"`
	FieldEffectID        int      `json:"fieldEffectId"`
	EffectType           int      `json:"effectType"`
	Trigger              int      `json:"trigger"`
	Target               int      `json:"target"`
	ModifierType         int      `json:"modifierType"`
	ModifierValue        *float64 `json:"modifierValue"`
	AffectedStat         *int     `json:"affectedStat"`
	AffectedType         *int     `json:"affectedType"`
	AffectedMoveFlag     *int     `json:"affectedMoveFlag"`
	AffectedMoveCategory *int     `json:"affectedMoveCategory"`
	ConditionKey         *string  `json:"conditionKey"`
	Params               *string  `json:"params"`
	GenerationStart      int      `json:"generationStart"`
	GenerationEnd        *int     `json:"generationEnd"`
	Priority             int      `json:"priority"`
	Note                 *string  `json:"note"`
}

type FieldEffectSource struct {
	ID              int      `json:"id"`
	FieldEffectID   int      `json:"fieldEffectId"`
	SourceType      int      `json:"sourceType"`
	SourceID        int      `json:"sourceId"`
	SourceName      *string  `json:"sourceName"`
	TriggerMethod   int      `json:"triggerMethod"`
	Layers          *int     `json:"layers"`
	TurnsOverride   *int     `json:"turnsOverride"`
	ConditionKey    *string  `json:"conditionKey"`
	Probability     *float64 `json:"probability"`
	GenerationStart int      `json:"generationStart"`
	GenerationEnd   *int     `json:"generationEnd"`
	Note            *string  `json:"note"`
}

type FieldEffectDetail struct {
	FieldEffectSummary
	Modifiers   []FieldEffectModifier `json:"modifiers"`
	Sources     []FieldEffectSource   `json:"sources"`
	Generations []GenerationRecord    `json:"generations"`
	Source      *SourceMeta           `json:"source,omitempty"`
}

var fieldEffectKindLabels = map[int]string{
	1: "天气",
	2: "场地",
	3: "空间",
	4: "障碍",
	5: "壁障",
	6: "阵营状态",
}

// ── Service Methods ──

func (s *Service) ListFieldEffects(ctx context.Context, kind *int, query string) ([]FieldEffectSummary, error) {
	rows, err := s.store.ListFieldEffects(ctx, kind, query)
	if err != nil {
		return nil, err
	}
	items := make([]FieldEffectSummary, 0, len(rows))
	for _, r := range rows {
		items = append(items, FieldEffectSummary{
			ID:                   r.ID,
			Kind:                 r.Kind,
			Key:                  r.Key,
			NameZh:               r.NameZh,
			NameEn:               derefStr(r.NameEn),
			NameJa:               derefStr(r.NameJa),
			Description:          derefStr(r.Description),
			IntroducedGeneration: r.IntroducedGeneration,
			MaxTurns:             r.MaxTurns,
			MaxLayers:            r.MaxLayers,
		})
	}
	return items, nil
}

func (s *Service) GetFieldEffect(ctx context.Context, id int) (*FieldEffectDetail, error) {
	r, err := s.store.FindFieldEffectByID(ctx, id)
	if err != nil || r == nil {
		return nil, err
	}

	// Modifiers
	modRows, err := s.store.ListFieldEffectModifiers(ctx, id)
	if err != nil {
		return nil, err
	}
	modifiers := make([]FieldEffectModifier, 0, len(modRows))
	for _, m := range modRows {
		modifiers = append(modifiers, FieldEffectModifier{
			ID:                   m.ID,
			FieldEffectID:        m.FieldEffectID,
			EffectType:           m.EffectType,
			Trigger:              m.Trigger,
			Target:               m.Target,
			ModifierType:         m.ModifierType,
			ModifierValue:        m.ModifierValue,
			AffectedStat:         m.AffectedStat,
			AffectedType:         m.AffectedType,
			AffectedMoveFlag:     m.AffectedMoveFlag,
			AffectedMoveCategory: m.AffectedMoveCategory,
			ConditionKey:         m.ConditionKey,
			Params:               m.Params,
			GenerationStart:      m.GenerationStart,
			GenerationEnd:        m.GenerationEnd,
			Priority:             m.Priority,
			Note:                 m.Note,
		})
	}

	// Generation records
	recRows, err := s.store.ListFieldEffectGenerationRecords(ctx, id)
	if err != nil {
		return nil, err
	}
	genRecs := mapGenerationRecords(recRows)

	// Sources + batch entity names via typed store queries
	srcRows, err := s.store.ListFieldEffectSources(ctx, id)
	if err != nil {
		return nil, err
	}
	var abIDs, mvIDs, itIDs []int
	for _, sr := range srcRows {
		switch sr.SourceType {
		case 1:
			abIDs = append(abIDs, sr.SourceID)
		case 2:
			mvIDs = append(mvIDs, sr.SourceID)
		case 3:
			itIDs = append(itIDs, sr.SourceID)
		}
	}

	abNames := make(map[int]string)
	if len(abIDs) > 0 {
		abs, err := s.store.FindAbilitiesByIDs(ctx, abIDs)
		if err != nil {
			return nil, err
		}
		for _, a := range abs {
			abNames[a.ID] = a.NameZh
		}
	}
	mvNames := make(map[int]string)
	if len(mvIDs) > 0 {
		mvs, err := s.store.FindMovesByIDs(ctx, mvIDs)
		if err != nil {
			return nil, err
		}
		for _, m := range mvs {
			mvNames[m.ID] = m.NameZh
		}
	}
	itNames := make(map[int]string)
	if len(itIDs) > 0 {
		its, err := s.store.FindItemsByIDs(ctx, itIDs)
		if err != nil {
			return nil, err
		}
		for _, it := range its {
			itNames[it.ID] = it.NameZh
		}
	}

	sources := make([]FieldEffectSource, 0, len(srcRows))
	for _, sr := range srcRows {
		var name string
		switch sr.SourceType {
		case 1:
			name = abNames[sr.SourceID]
		case 2:
			name = mvNames[sr.SourceID]
		case 3:
			name = itNames[sr.SourceID]
		}
		var namePtr *string
		if name != "" {
			n := name
			namePtr = &n
		}
		sources = append(sources, FieldEffectSource{
			ID:              sr.ID,
			FieldEffectID:   sr.FieldEffectID,
			SourceType:      sr.SourceType,
			SourceID:        sr.SourceID,
			SourceName:      namePtr,
			TriggerMethod:   sr.TriggerMethod,
			Layers:          sr.Layers,
			TurnsOverride:   sr.TurnsOverride,
			ConditionKey:    sr.ConditionKey,
			Probability:     sr.Probability,
			GenerationStart: sr.GenerationStart,
			GenerationEnd:   sr.GenerationEnd,
			Note:            sr.Note,
		})
	}

	return &FieldEffectDetail{
		FieldEffectSummary: FieldEffectSummary{
			ID:                   r.ID,
			Kind:                 r.Kind,
			Key:                  r.Key,
			NameZh:               r.NameZh,
			NameEn:               derefStr(r.NameEn),
			NameJa:               derefStr(r.NameJa),
			Description:          derefStr(r.Description),
			IntroducedGeneration: r.IntroducedGeneration,
			MaxTurns:             r.MaxTurns,
			MaxLayers:            r.MaxLayers,
		},
		Modifiers:   modifiers,
		Sources:     sources,
		Generations: genRecs,
		Source:      buildSourceMetaPtr(r.SourceURL, r.SourceTitle, r.SourceFetchedAt),
	}, nil
}
