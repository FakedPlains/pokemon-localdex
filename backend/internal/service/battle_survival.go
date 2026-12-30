package service

import (
	"fmt"
	"math"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/battle"
)

var (
	moldBreakerAbilities = map[string]bool{
		"Mold Breaker": true, "Teravolt": true, "Turboblaze": true,
	}
	moldBreakerMoves = map[string]bool{
		"Sunsteel Strike": true, "Moongeist Beam": true, "Photon Geyser": true,
		"Searing Sunraze Smash": true, "Menacing Moonraze Maelstrom": true, "Light That Burns the Sky": true,
		"G-Max Drum Solo": true, "G-Max Fireball": true, "G-Max Hydrosnipe": true,
	}
)

type singleCalcSurvivalOutcome struct {
	Triggered    bool
	Source       string // "sturdy" | "focus_sash"
	Factor       DamageFactor
	KoN          int
	KoChance     *float64
	KoGuaranteed bool
	KoText       string
	KoTextZh     string
}

type survivalDPState struct {
	hp            int
	sashAvailable bool
}

// evaluateSingleCalcSurvival applies full-HP survival rules for Sturdy (结实) and
// Focus Sash (气势披带) on single-calc results, since upstream smogon-calc's kochance()
// does not model either effect. Preserves overflow damage rolls while adjusting KO
// verdict and EOT finish-off accuracy (e.g., 1 HP left -> KO'd by sandstorm/burn).
func evaluateSingleCalcSurvival(resp *battle.EngineResponse, rc resolvedCalcContext) singleCalcSurvivalOutcome {
	if resp == nil || resp.DefenderHP <= 0 || resp.Max <= 0 || len(resp.DamageRolls) == 0 {
		return singleCalcSurvivalOutcome{}
	}
	if rc.TimesUsed > 1 {
		return singleCalcSurvivalOutcome{}
	}
	moveHits := resp.MoveHits
	if moveHits <= 0 {
		moveHits = 1
	}
	// Multi-hit moves break Focus Sash / Sturdy on hit 1 and finish on later hits.
	if moveHits > 1 {
		return singleCalcSurvivalOutcome{}
	}
	// Survival requires full HP on impact (no partial curHP and no entry hazard damage).
	if !resp.DefenderAtFullHP || resp.HazardDamage > 0 {
		return singleCalcSurvivalOutcome{}
	}
	if resp.Max < resp.DefenderHP {
		return singleCalcSurvivalOutcome{}
	}

	moveNameEn := firstNonEmpty(rc.MoveNameEn, resp.RawDesc.MoveName)
	ignoresDefAbility := moldBreakerAbilities[rc.AtkAbilityEn] ||
		moldBreakerMoves[moveNameEn] ||
		rc.AtkAbilityEn == "Neutralizing Gas"
	klutzActive := rc.DefAbilityEn == "Klutz" && rc.AtkAbilityEn != "Neutralizing Gas"

	// Sturdy activates before Focus Sash when both are present, preserving the Sash.
	var source string
	var factor DamageFactor
	switch {
	case rc.DefAbilityEn == "Sturdy" && !ignoresDefAbility:
		source = "sturdy"
		factor = DamageFactor{
			Name:     firstNonEmpty(rc.DefAbilityZh, "结实"),
			Effect:   "reduce",
			Value:    "满血留1HP",
			Category: "ability",
		}
	case rc.DefItemEn == "Focus Sash" && !rc.IsMagicRoom && !klutzActive:
		source = "focus_sash"
		factor = DamageFactor{
			Name:     firstNonEmpty(rc.DefItemZh, "气势披带"),
			Effect:   "reduce",
			Value:    "满血留1HP",
			Category: "item",
		}
	default:
		return singleCalcSurvivalOutcome{}
	}

	hasMultiscale := (rc.DefAbilityEn == "Multiscale" && !ignoresDefAbility) || rc.DefAbilityEn == "Shadow Shield"
	koN, koProb, guaranteed := computeSurvivalKO(resp, source, hasMultiscale)

	var chancePtr *float64
	if koN > 0 {
		p := koProb
		if guaranteed {
			p = 1.0
		}
		chancePtr = &p
	}

	koText, koTextZh := formatSurvivalKOText(source, koN, koProb, guaranteed, resp.EotTexts)
	return singleCalcSurvivalOutcome{
		Triggered:    true,
		Source:       source,
		Factor:       factor,
		KoN:          koN,
		KoChance:     chancePtr,
		KoGuaranteed: guaranteed,
		KoText:       koText,
		KoTextZh:     koTextZh,
	}
}

func computeSurvivalKO(resp *battle.EngineResponse, source string, hasMultiscale bool) (koN int, koProb float64, guaranteed bool) {
	rolls1 := resp.DamageRolls
	rolls2 := rolls1
	if hasMultiscale {
		// Multiscale / Shadow Shield only halves turn 1 at full HP; turn 2+ takes full damage.
		rolls2 = make([]int, len(rolls1))
		for i, r := range rolls1 {
			rolls2[i] = r * 2
		}
	}

	defenderHP := resp.DefenderHP
	states := map[survivalDPState]float64{
		{hp: defenderHP, sashAvailable: source == "focus_sash"}: 1.0,
	}
	cumKO := 0.0

	for turn := 1; turn <= 9; turn++ {
		rolls := rolls2
		if turn == 1 {
			rolls = rolls1
		}
		invN := 1.0 / float64(len(rolls))

		toxicDmg := 0
		if resp.ToxicCounter > 0 {
			toxicDmg = ((resp.ToxicCounter + turn - 1) * defenderHP) / 16
		}
		eotNet := resp.EotDamage - toxicDmg

		next := make(map[survivalDPState]float64, len(states)*4)
		turnKO := 0.0

		for st, prob := range states {
			for _, r := range rolls {
				rem := st.hp - r
				nextSash := st.sashAvailable

				if rem <= 0 {
					if source == "sturdy" && st.hp == defenderHP {
						rem = 1
					} else if source == "focus_sash" && st.sashAvailable && st.hp == defenderHP {
						rem = 1
						nextSash = false
					} else {
						// Direct-hit KO: EOT recovery never revives a fainted Pokemon.
						turnKO += prob * invN
						continue
					}
				}

				if eotNet != 0 {
					rem += eotNet
					if rem <= 0 {
						turnKO += prob * invN
						continue
					}
					if rem > defenderHP {
						rem = defenderHP
					}
				}

				next[survivalDPState{hp: rem, sashAvailable: nextSash}] += prob * invN
			}
		}

		cumKO += turnKO
		if cumKO > 1e-12 {
			if cumKO >= 1.0-1e-9 {
				return turn, 1.0, true
			}
			return turn, cumKO, false
		}
		states = next
		if len(states) == 0 {
			break
		}
	}
	return 0, 0, false
}

func formatSurvivalPercent(prob float64) string {
	p := math.Round(prob*1000) / 10
	if p < 0.1 {
		p = 0.1
	} else if p > 99.9 {
		p = 99.9
	}
	return formatFloatCompact(p)
}

func formatSurvivalKOText(source string, koN int, koProb float64, guaranteed bool, eotTexts []string) (en string, zh string) {
	sourceEn, sourceZh := "Focus Sash", "气势披带"
	if source == "sturdy" {
		sourceEn, sourceZh = "Sturdy", "结实"
	}

	eotEnParts := make([]string, 0, len(eotTexts))
	eotZhParts := make([]string, 0, len(eotTexts))
	seen := make(map[string]bool, len(eotTexts))
	for _, raw := range eotTexts {
		item := strings.TrimSpace(raw)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		eotEnParts = append(eotEnParts, item)
		eotZhParts = append(eotZhParts, translateKoTerm(item))
	}
	eotEn := strings.Join(eotEnParts, ", ")
	eotZh := strings.Join(eotZhParts, "、")

	if koN == 1 {
		// Survived the hit at 1 HP, then KO'd by turn-1 end-of-turn damage.
		if guaranteed {
			if eotZh != "" {
				return fmt.Sprintf("guaranteed OHKO (after %s + %s)", sourceEn, eotEn),
					fmt.Sprintf("确定一击必杀（%s留 1 HP 后被%s击杀）", sourceZh, eotZh)
			}
			return fmt.Sprintf("guaranteed OHKO (after %s)", sourceEn),
				fmt.Sprintf("确定一击必杀（%s留 1 HP 后回合末击杀）", sourceZh)
		}
		pct := formatSurvivalPercent(koProb)
		if eotZh != "" {
			return fmt.Sprintf("%s%% chance to OHKO (after %s + %s)", pct, sourceEn, eotEn),
				fmt.Sprintf("%s%%概率一击必杀（%s留 1 HP 后被%s击杀）", pct, sourceZh, eotZh)
		}
		return fmt.Sprintf("%s%% chance to OHKO (after %s)", pct, sourceEn),
			fmt.Sprintf("%s%%概率一击必杀（%s留 1 HP 后回合末击杀）", pct, sourceZh)
	}

	if koN >= 2 {
		var baseEn, baseZh string
		if guaranteed {
			baseEn = fmt.Sprintf("guaranteed %dHKO", koN)
			baseZh = fmt.Sprintf("确定%s次击杀", nToZh(koN))
		} else {
			pct := formatSurvivalPercent(koProb)
			baseEn = fmt.Sprintf("%s%% chance to %dHKO", pct, koN)
			baseZh = fmt.Sprintf("%s%%概率%s次击杀", pct, nToZh(koN))
		}
		if eotZh != "" {
			return fmt.Sprintf("%s (after %s and %s)", baseEn, sourceEn, eotEn),
				fmt.Sprintf("%s（%s保留 1 HP，计入%s后）", baseZh, sourceZh, eotZh)
		}
		return fmt.Sprintf("%s (after %s)", baseEn, sourceEn),
			fmt.Sprintf("%s（%s保留 1 HP）", baseZh, sourceZh)
	}

	return fmt.Sprintf("not a KO (after %s)", sourceEn),
		fmt.Sprintf("无法击杀（%s保留 1 HP）", sourceZh)
}

func formatRecoveryInfo(rec *battle.EngineRecovery) *DamageRecoveryInfo {
	if rec == nil || (rec.Min == 0 && rec.Max == 0) {
		return nil
	}
	var textZh string
	if rec.Min < 0 && rec.Max < 0 {
		// Pain Split can reduce the attacker's HP when attacker HP > defender HP.
		absMin := -rec.Max
		absMax := -rec.Min
		absMinPct := -rec.MaxPercent
		absMaxPct := -rec.MinPercent
		if absMin == absMax {
			textZh = fmt.Sprintf("损失 %d HP (%s%%)", absMin, formatFloatCompact(absMinPct))
		} else {
			textZh = fmt.Sprintf("损失 %d–%d HP (%s%%–%s%%)", absMin, absMax, formatFloatCompact(absMinPct), formatFloatCompact(absMaxPct))
		}
	} else if rec.Min == rec.Max {
		textZh = fmt.Sprintf("回复 %d HP (%s%%)", rec.Min, formatFloatCompact(rec.MinPercent))
	} else {
		textZh = fmt.Sprintf("回复 %d–%d HP (%s%%–%s%%)", rec.Min, rec.Max, formatFloatCompact(rec.MinPercent), formatFloatCompact(rec.MaxPercent))
	}
	return &DamageRecoveryInfo{
		Min:        rec.Min,
		Max:        rec.Max,
		MinPercent: rec.MinPercent,
		MaxPercent: rec.MaxPercent,
		Text:       rec.Text,
		TextZh:     textZh,
	}
}

func formatRecoilInfo(rec *battle.EngineRecoil) *DamageRecoilInfo {
	if rec == nil || strings.TrimSpace(rec.Text) == "" {
		return nil
	}
	kind := rec.Kind
	if kind == "" {
		kind = "recoil"
	}
	label := "反伤"
	switch kind {
	case "crash":
		label = "踢空反伤"
	case "struggle":
		label = "挣扎反伤"
	}

	var textZh string
	if kind == "crash" && rec.Min == 0 && rec.Max == 0 && rec.MinPercent == 0 && rec.MaxPercent == 0 {
		textZh = "对幽灵属性无踢空反伤"
	} else if rec.Min == rec.Max {
		textZh = fmt.Sprintf("%s %d HP (%s%%)", label, rec.Min, formatFloatCompact(rec.MinPercent))
	} else {
		textZh = fmt.Sprintf("%s %d–%d HP (%s%%–%s%%)", label, rec.Min, rec.Max, formatFloatCompact(rec.MinPercent), formatFloatCompact(rec.MaxPercent))
	}
	return &DamageRecoilInfo{
		Kind:       kind,
		Min:        rec.Min,
		Max:        rec.Max,
		MinPercent: rec.MinPercent,
		MaxPercent: rec.MaxPercent,
		Text:       rec.Text,
		TextZh:     textZh,
	}
}

// upsertSurvivalFactor updates an existing Sturdy/Focus Sash breakdown chip or appends it.
func upsertSurvivalFactor(factors []DamageFactor, survivalFactor DamageFactor) []DamageFactor {
	for i := range factors {
		if factors[i].Category == survivalFactor.Category && factors[i].Name == survivalFactor.Name {
			factors[i].Effect = survivalFactor.Effect
			factors[i].Value = survivalFactor.Value
			return factors
		}
	}
	return append(factors, survivalFactor)
}
