package wiki52poke

import "github.com/fakedplains/pokemon-localdex/internal/source/snapshot"

// Field effect kinds matching schema.postgres.sql (`field_effects.kind`).
const (
	KindWeather = 1
	KindTerrain = 2
	KindStatus  = 3
	KindSide    = 4
	KindField   = 5
)

// FieldEffectSeed defines a known wiki field effect page to crawl.
type FieldEffectSeed struct {
	Kind                 int
	Key                  string
	NameZh               string
	NameEn               string
	NameJa               string
	WikiTitle            string
	IntroducedGeneration int
	MaxTurns             *int
	MaxLayers            *int
}

// FieldEffectPayload is the normalized field effect record ready for sync persistence.
type FieldEffectPayload struct {
	Kind                 int
	Key                  string
	NameZh               string
	NameEn               string
	NameJa               string
	Description          string
	IntroducedGeneration *int
	MaxTurns             *int
	MaxLayers            *int
	Generations          []GenerationRecord
	Source               *snapshot.RawPage
}

// AllFieldEffectSeeds lists all standard weather, terrain, status, side, and field effects.
var AllFieldEffectSeeds = []FieldEffectSeed{
	// Weather (kind=1)
	{KindWeather, "sun", "大晴天", "Harsh Sunlight", "にほんばれ", "大晴天（状态）", 2, intPtr(5), nil},
	{KindWeather, "rain", "下雨", "Rain", "あめ", "下雨（状态）", 2, intPtr(5), nil},
	{KindWeather, "sandstorm", "沙暴", "Sandstorm", "すなあらし", "沙暴（状态）", 2, intPtr(5), nil},
	{KindWeather, "hail", "冰雹", "Hail", "あられ", "冰雹（状态）", 3, intPtr(5), nil},
	{KindWeather, "snow", "下雪", "Snow", "ゆき", "下雪（状态）", 9, intPtr(5), nil},
	{KindWeather, "harsh-sun", "大日照", "Extremely Harsh Sunlight", "おおひでり", "大日照（状态）", 6, nil, nil},
	{KindWeather, "heavy-rain", "大雨", "Heavy Rain", "おおあめ", "大雨（状态）", 6, nil, nil},
	{KindWeather, "strong-winds", "乱流", "Strong Winds", "らんきりゅう", "乱流（状态）", 6, nil, nil},
	// Terrain (kind=2)
	{KindTerrain, "electric", "电气场地", "Electric Terrain", "エレキフィールド", "电气场地（状态）", 6, intPtr(5), nil},
	{KindTerrain, "grassy", "青草场地", "Grassy Terrain", "グラスフィールド", "青草场地（状态）", 6, intPtr(5), nil},
	{KindTerrain, "misty", "薄雾场地", "Misty Terrain", "ミストフィールド", "薄雾场地（状态）", 6, intPtr(5), nil},
	{KindTerrain, "psychic", "精神场地", "Psychic Terrain", "サイコフィールド", "精神场地（状态）", 7, intPtr(5), nil},
	// Status (kind=3)
	{KindStatus, "burn", "灼伤", "Burn", "やけど", "灼伤（状态）", 1, nil, nil},
	{KindStatus, "paralysis", "麻痹", "Paralysis", "まひ", "麻痹（状态）", 1, nil, nil},
	{KindStatus, "poison", "中毒", "Poison", "どく", "中毒（状态）", 1, nil, nil},
	{KindStatus, "bad-poison", "剧毒", "Bad Poison", "もうどく", "剧毒（状态）", 1, nil, nil},
	{KindStatus, "sleep", "睡眠", "Sleep", "ねむり", "睡眠（状态）", 1, nil, nil},
	{KindStatus, "freeze", "冰冻", "Freeze", "こおり", "冰冻（状态）", 1, nil, nil},
	{KindStatus, "frostbite", "冻伤", "Frostbite", "こおり", "冻伤（状态）", 8, nil, nil},
	{KindStatus, "confusion", "混乱", "Confusion", "こんらん", "混乱（状态）", 1, nil, nil},
	{KindStatus, "infatuation", "着迷", "Infatuation", "メロメロ", "着迷（状态）", 2, nil, nil},
	// Side conditions (kind=4)
	{KindSide, "reflect", "反射壁", "Reflect", "リフレクター", "反射壁（状态）", 1, intPtr(5), nil},
	{KindSide, "light-screen", "光墙", "Light Screen", "ひかりのかべ", "光墙（状态）", 1, intPtr(5), nil},
	{KindSide, "aurora-veil", "极光幕", "Aurora Veil", "オーロラベール", "极光幕（状态）", 7, intPtr(5), nil},
	{KindSide, "spikes", "撒菱", "Spikes", "まきびし", "撒菱（状态）", 2, nil, intPtr(3)},
	{KindSide, "toxic-spikes", "毒菱", "Toxic Spikes", "どくびし", "毒菱（状态）", 4, nil, intPtr(2)},
	{KindSide, "stealth-rock", "隐形岩", "Stealth Rock", "ステルスロック", "隐形岩（状态）", 4, nil, nil},
	{KindSide, "sticky-web", "黏黏网", "Sticky Web", "ねばねばネット", "黏黏网（状态）", 6, nil, nil},
	{KindSide, "tailwind", "顺风", "Tailwind", "おいかぜ", "顺风（状态）", 4, intPtr(4), nil},
	// Field conditions (kind=5)
	{KindField, "trick-room", "戏法空间", "Trick Room", "トリックルーム", "戏法空间（状态）", 4, intPtr(5), nil},
	{KindField, "gravity", "重力", "Gravity", "じゅうりょく", "重力（状态）", 4, intPtr(5), nil},
	{KindField, "magic-room", "魔法空间", "Magic Room", "マジックルーム", "魔法空间（状态）", 5, intPtr(5), nil},
	{KindField, "wonder-room", "奇妙空间", "Wonder Room", "ワンダールーム", "奇妙空间（状态）", 5, intPtr(5), nil},
}

// BuildFieldEffectPageURL builds the 52Poké Wiki URL for a field effect seed.
func BuildFieldEffectPageURL(seed FieldEffectSeed) string {
	return BuildWikiURL(seed.WikiTitle)
}

// NormalizeFieldEffectDetailPage parses a 52Poké field effect page into FieldEffectPayload.
func NormalizeFieldEffectDetailPage(page *snapshot.RawPage, seed FieldEffectSeed) FieldEffectPayload {
	introGen := seed.IntroducedGeneration
	payload := FieldEffectPayload{
		Kind:                 seed.Kind,
		Key:                  seed.Key,
		NameZh:               seed.NameZh,
		NameEn:               seed.NameEn,
		NameJa:               seed.NameJa,
		IntroducedGeneration: &introGen,
		MaxTurns:             seed.MaxTurns,
		MaxLayers:            seed.MaxLayers,
		Source:               page,
	}
	if page == nil || page.HTML == "" {
		return payload
	}

	if payload.NameJa == "" || payload.NameEn == "" {
		ja, en := ExtractIntroNames(page.HTML, seed.NameZh)
		if payload.NameJa == "" {
			payload.NameJa = ja
		}
		if payload.NameEn == "" {
			payload.NameEn = en
		}
	}

	if eff := SectionTextByHeading(page.HTML, "效果", 2); eff != "" {
		payload.Description = truncateRunes(CleanWikiSummary(eff), 1000)
	}

	for _, heading := range []string{"效果变更", "效果變更", "变更", "變更"} {
		changes := ExtractGenerationChanges(page.HTML, heading, 2)
		if len(changes) > 0 {
			payload.Generations = changes
			break
		}
	}

	return payload
}
