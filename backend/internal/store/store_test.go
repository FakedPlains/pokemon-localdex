package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	pgURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if pgURL == "" {
		pgURL = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if pgURL == "" {
		t.Skip("set TEST_DATABASE_URL or DATABASE_URL to run PostgreSQL store integration tests")
	}
	s, err := Open(pgURL)
	if err != nil {
		t.Fatalf("open postgres test store: %v", err)
	}
	if s.Driver() != "postgres" {
		t.Fatalf("expected postgres driver, got %s", s.Driver())
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestIsPostgresDSN(t *testing.T) {
	if !IsPostgresDSN("postgres://user:pass@localhost:5432/localdex?sslmode=disable") {
		t.Error("expected postgres:// URL to be recognized")
	}
	if !IsPostgresDSN("postgresql://localhost/localdex") {
		t.Error("expected postgresql:// URL to be recognized")
	}
	if !IsPostgresDSN("host=localhost user=localdex dbname=localdex port=5432") {
		t.Error("expected keyword/value DSN to be recognized")
	}
	if IsPostgresDSN("data/sqlite/localdex.sqlite") || IsPostgresDSN(":memory:") {
		t.Error("did not expect non-Postgres path to be recognized as Postgres DSN")
	}
	if _, err := Open("data/sqlite/localdex.sqlite"); err == nil {
		t.Error("expected Open to reject non-Postgres target")
	}
}

func TestEscapeLike(t *testing.T) {
	if got := escapeLike(`100%_test\mon`); got != `100\%\_test\\mon` {
		t.Fatalf("escapeLike = %q, want %q", got, `100\%\_test\\mon`)
	}
	if got := likeContains(`%`); got != `%\%`+"%" {
		t.Fatalf("likeContains(%%) = %q", got)
	}
}

func TestFilterLatestFormRows(t *testing.T) {
	rows := []PokemonFormTypeModel{
		// Form 1: Gen 0 baseline Normal -> Gen 6 Fairy + Gen 99 Champions override Steel
		{FormID: 1, Generation: 0, GameVersionCode: "", Slot: 1, TypeName: "一般"},
		{FormID: 1, Generation: 6, GameVersionCode: "", Slot: 1, TypeName: "妖精"},
		{FormID: 1, Generation: 99, GameVersionCode: "CHAMP", Slot: 1, TypeName: "钢"},
		// Form 2: Dual type at Gen 0 baseline only
		{FormID: 2, Generation: 0, GameVersionCode: "", Slot: 1, TypeName: "火"},
		{FormID: 2, Generation: 0, GameVersionCode: "", Slot: 2, TypeName: "飞行"},
		// Form 3: Only has Champions override (fallback case)
		{FormID: 3, Generation: 99, GameVersionCode: "CHAMP", Slot: 1, TypeName: "龙"},
	}

	got := filterLatestFormRows(
		rows,
		func(r PokemonFormTypeModel) int { return r.FormID },
		func(r PokemonFormTypeModel) int { return r.Generation },
		func(r PokemonFormTypeModel) string { return r.GameVersionCode },
	)

	if len(got) != 4 {
		t.Fatalf("expected 4 rows (1 for form1, 2 for form2, 1 for form3), got %d: %+v", len(got), got)
	}
	if got[0].FormID != 1 || got[0].TypeName != "妖精" || got[0].Generation != 6 {
		t.Errorf("form 1 should select latest mainline Gen 6 Fairy (ignoring Gen 99 CHAMP): got %+v", got[0])
	}
	if got[1].FormID != 2 || got[1].TypeName != "火" || got[2].FormID != 2 || got[2].TypeName != "飞行" {
		t.Errorf("form 2 should preserve both baseline slots: got %+v, %+v", got[1], got[2])
	}
	if got[3].FormID != 3 || got[3].TypeName != "龙" {
		t.Errorf("form 3 should fall back to Champions row when no mainline row exists: got %+v", got[3])
	}
}

func TestFilterChampionsFormRows(t *testing.T) {
	statRows := []PokemonFormStatModel{
		// Form 1: Mainline Gen 0 + Gen 7 + Champions Gen 99 CHAMP override -> must pick Gen 99 CHAMP
		{FormID: 1, Generation: 0, GameVersionCode: "", Spe: 80},
		{FormID: 1, Generation: 7, GameVersionCode: "", Spe: 90},
		{FormID: 1, Generation: 99, GameVersionCode: "CHAMP", Spe: 115},
		// Form 2: Mainline only (Gen 0 + Gen 8) -> falls back to latest mainline Gen 8
		{FormID: 2, Generation: 0, GameVersionCode: "", Spe: 65},
		{FormID: 2, Generation: 8, GameVersionCode: "", Spe: 75},
		// Form 3: Champions-only row (no mainline row) -> picks Gen 99 CHAMP
		{FormID: 3, Generation: 99, GameVersionCode: "CHAMP", Spe: 130},
		// Form 4: Multiple Gen 99 rows -> prefers CHAMP over empty version code over other code
		{FormID: 4, Generation: 99, GameVersionCode: "ALT", Spe: 95},
		{FormID: 4, Generation: 99, GameVersionCode: "", Spe: 100},
		{FormID: 4, Generation: 99, GameVersionCode: "CHAMP", Spe: 105},
		// Form 5: Version-scoped non-Champions row only -> falls back cleanly
		{FormID: 5, Generation: 9, GameVersionCode: "ZA", Spe: 88},
	}

	got := filterChampionsFormRows(
		statRows,
		func(r PokemonFormStatModel) int { return r.FormID },
		func(r PokemonFormStatModel) int { return r.Generation },
		func(r PokemonFormStatModel) string { return r.GameVersionCode },
	)

	byForm := make(map[int]PokemonFormStatModel, len(got))
	for _, r := range got {
		byForm[r.FormID] = r
	}
	if len(got) != 5 {
		t.Fatalf("expected 5 rows (one per form), got %d: %+v", len(got), got)
	}
	if byForm[1].Generation != 99 || byForm[1].GameVersionCode != "CHAMP" || byForm[1].Spe != 115 {
		t.Errorf("form 1 should prefer Champions Gen 99 CHAMP override: got %+v", byForm[1])
	}
	if byForm[2].Generation != 8 || byForm[2].Spe != 75 {
		t.Errorf("form 2 should fall back to latest mainline Gen 8: got %+v", byForm[2])
	}
	if byForm[3].Generation != 99 || byForm[3].Spe != 130 {
		t.Errorf("form 3 should keep Champions-only row: got %+v", byForm[3])
	}
	if byForm[4].GameVersionCode != "CHAMP" || byForm[4].Spe != 105 {
		t.Errorf("form 4 should prefer CHAMP within Gen 99: got %+v", byForm[4])
	}
	if byForm[5].GameVersionCode != "ZA" || byForm[5].Spe != 88 {
		t.Errorf("form 5 should fall back to version-scoped row: got %+v", byForm[5])
	}
}

func TestStoreSingleTableQueries(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	if !s.HasData(ctx) {
		t.Fatal("expected database to have data")
	}

	pika, err := s.FindPokemonByIDOrName(ctx, "皮卡丘")
	if err != nil || pika == nil || pika.ID != 25 {
		t.Fatalf("FindPokemonByIDOrName(皮卡丘): err=%v row=%+v", err, pika)
	}

	forms, err := s.ListFormsByPokemonID(ctx, pika.ID, false)
	if err != nil || len(forms) == 0 {
		t.Fatalf("ListFormsByPokemonID(%d): err=%v len=%d", pika.ID, err, len(forms))
	}

	pos, err := s.PositionPokemonByID(ctx, pika.ID, PokemonQueryFilter{})
	if err != nil || pos == nil || *pos != 24 {
		t.Fatalf("PositionPokemonByID(25) want 24, got pos=%v err=%v", pos, err)
	}

	m622, err := s.FindMoveByIDOrName(ctx, "622")
	if err != nil || m622 == nil || m622.ID != 622 {
		t.Fatalf("FindMoveByIDOrName(622): err=%v row=%+v", err, m622)
	}
	gmaxPos, err := s.PositionMoveByID(ctx, 10001, MoveQueryFilter{})
	if err != nil || gmaxPos == nil || *gmaxPos != 920 {
		t.Fatalf("PositionMoveByID(10001) want 920, got pos=%v err=%v", gmaxPos, err)
	}

	ab315, err := s.FindAbilityByIDOrName(ctx, "315")
	if err != nil || ab315 == nil || ab315.NameZh != "超级日光" {
		t.Fatalf("FindAbilityByIDOrName(315): err=%v row=%+v", err, ab315)
	}

	it, err := s.FindItemByIDOrName(ctx, "气势披带")
	if err != nil || it == nil {
		t.Fatalf("FindItemByIDOrName(气势披带): err=%v row=%+v", err, it)
	}
	if itemPos, err := s.PositionItemByID(ctx, it.ID, ItemQueryFilter{}); err != nil || itemPos == nil {
		t.Fatalf("PositionItemByID(%d): err=%v pos=%v", it.ID, err, itemPos)
	}
}

// TestLogicalForeignKeyIntegrity verifies all logical foreign keys across the 33 schema tables
// have zero orphan / dangling references (replaces physical DB FOREIGN KEY constraints).
func TestLogicalForeignKeyIntegrity(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	type logicalFK struct {
		childTable  string
		childCol    string
		parentTable string
		extraWhere  string
	}

	checks := []logicalFK{
		// Catalog generation records
		{"move_generation_records", "move_id", "moves", ""},
		{"ability_generation_records", "ability_id", "abilities", ""},
		{"item_generation_records", "item_id", "items", ""},

		// Pokemon forms & child tables
		{"pokemon_forms", "pokemon_id", "pokemon", ""},
		{"pokemon_forms", "required_item_id", "items", ""},
		{"pokemon_form_stats", "form_id", "pokemon_forms", ""},
		{"pokemon_form_types", "form_id", "pokemon_forms", ""},
		{"pokemon_form_abilities", "form_id", "pokemon_forms", ""},
		{"pokemon_form_abilities", "ability_id", "abilities", ""},
		{"pokemon_form_images", "form_id", "pokemon_forms", ""},

		// Evolution chains & learnsets
		{"evolution_chains", "from_pokemon_id", "pokemon", ""},
		{"evolution_chains", "to_pokemon_id", "pokemon", ""},
		{"evolution_chains", "from_form_id", "pokemon_forms", ""},
		{"evolution_chains", "to_form_id", "pokemon_forms", ""},
		{"pokemon_moves", "pokemon_id", "pokemon", ""},
		{"pokemon_moves", "form_id", "pokemon_forms", ""},
		{"pokemon_moves", "move_id", "moves", ""},

		// Battle effects
		{"move_flags", "move_id", "moves", ""},
		{"ability_battle_effects", "ability_id", "abilities", ""},
		{"item_battle_effects", "item_id", "items", ""},
		{"move_battle_effects", "move_id", "moves", ""},

		// Field effects & polymorphic sources
		{"field_effect_modifiers", "field_effect_id", "field_effects", ""},
		{"field_effect_generation_records", "field_effect_id", "field_effects", ""},
		{"field_effect_sources", "field_effect_id", "field_effects", ""},
		{"field_effect_sources", "source_id", "abilities", "c.source_type = 1"},
		{"field_effect_sources", "source_id", "moves", "c.source_type = 2"},
		{"field_effect_sources", "source_id", "items", "c.source_type = 3"},

		// Champions regulations & seasons
		{"champions_seasons", "regulation_id", "champions_regulations", ""},
		{"champions_regulation_pokemon", "regulation_id", "champions_regulations", ""},
		{"champions_regulation_pokemon", "pokemon_id", "pokemon", ""},
		{"champions_regulation_pokemon", "form_id", "pokemon_forms", ""},
		{"champions_regulation_items", "regulation_id", "champions_regulations", ""},
		{"champions_regulation_items", "item_id", "items", ""},

		// Champions usage snapshots
		{"champions_usage_pokemon", "season_id", "champions_seasons", ""},
		{"champions_usage_pokemon", "pokemon_id", "pokemon", ""},
		{"champions_usage_pokemon", "form_id", "pokemon_forms", ""},
		{"champions_usage_rank_daily", "usage_pokemon_id", "champions_usage_pokemon", ""},
		{"champions_usage_moves", "usage_pokemon_id", "champions_usage_pokemon", ""},
		{"champions_usage_moves", "move_id", "moves", ""},
		{"champions_usage_items", "usage_pokemon_id", "champions_usage_pokemon", ""},
		{"champions_usage_items", "item_id", "items", ""},
		{"champions_usage_abilities", "usage_pokemon_id", "champions_usage_pokemon", ""},
		{"champions_usage_abilities", "ability_id", "abilities", ""},
		{"champions_usage_natures", "usage_pokemon_id", "champions_usage_pokemon", ""},
		{"champions_usage_partners", "usage_pokemon_id", "champions_usage_pokemon", ""},
		{"champions_usage_partners", "partner_pokemon_id", "pokemon", ""},
		{"champions_usage_partners", "partner_form_id", "pokemon_forms", ""},
		{"champions_usage_ev_spreads", "usage_pokemon_id", "champions_usage_pokemon", ""},
	}

	for _, c := range checks {
		where := fmt.Sprintf("c.%s IS NOT NULL", c.childCol)
		if c.extraWhere != "" {
			where += " AND " + c.extraWhere
		}
		q := fmt.Sprintf(
			"SELECT COUNT(*) FROM %s c WHERE %s AND NOT EXISTS (SELECT 1 FROM %s p WHERE p.id = c.%s)",
			c.childTable, where, c.parentTable, c.childCol,
		)
		var orphans int64
		if err := s.db.QueryRowContext(ctx, q).Scan(&orphans); err != nil {
			t.Fatalf("check logical FK %s.%s -> %s.id: %v", c.childTable, c.childCol, c.parentTable, err)
		}
		if orphans > 0 {
			t.Errorf("logical FK violation: %s.%s -> %s.id has %d orphan rows", c.childTable, c.childCol, c.parentTable, orphans)
		}
	}
}

func TestStoreUpsertAndPruneNonEmptyGuardInRollbackTx(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	var usageRow ChampionsUsagePokemonModel
	if err := s.gdb.WithContext(ctx).First(&usageRow).Error; err != nil {
		t.Skipf("no champions_usage_pokemon fixture row in database: %v", err)
	}
	var moveRows []MoveModel
	if err := s.gdb.WithContext(ctx).Order("id ASC").Limit(2).Find(&moveRows).Error; err != nil || len(moveRows) < 2 {
		t.Skipf("need at least 2 moves in database: err=%v len=%d", err, len(moveRows))
	}

	errRollback := errors.New("intentional test rollback")
	err := s.WithTx(ctx, func(tx *Store) error {
		// 1. Non-empty input upserts and prunes stale moves to exactly [moveRows[0], moveRows[1]].
		n, err := tx.UpsertAndPruneUsageMoves(ctx, usageRow.ID, []ChampionsUsageMoveModel{
			{MoveID: moveRows[0].ID, Rank: 1, Percentage: 55.5},
			{MoveID: moveRows[1].ID, Rank: 2, Percentage: 44.5},
		})
		if err != nil || n != 2 {
			t.Fatalf("initial UpsertAndPruneUsageMoves: n=%d err=%v", n, err)
		}

		// 2. Shrinking to 1 non-empty move prunes moveRows[1].
		n, err = tx.UpsertAndPruneUsageMoves(ctx, usageRow.ID, []ChampionsUsageMoveModel{
			{MoveID: moveRows[0].ID, Rank: 1, Percentage: 99.0},
		})
		if err != nil || n != 1 {
			t.Fatalf("shrink UpsertAndPruneUsageMoves: n=%d err=%v", n, err)
		}
		afterShrink, err := tx.ListChampionsUsageMoves(ctx, usageRow.ID)
		if err != nil || len(afterShrink) != 1 || afterShrink[0].MoveID != moveRows[0].ID {
			t.Fatalf("expected 1 remaining move %d, got err=%v rows=%+v", moveRows[0].ID, err, afterShrink)
		}

		// 3. Empty input is intentionally a no-op so existing rows are preserved.
		n, err = tx.UpsertAndPruneUsageMoves(ctx, usageRow.ID, nil)
		if err != nil || n != 0 {
			t.Fatalf("empty UpsertAndPruneUsageMoves: n=%d err=%v", n, err)
		}
		afterEmpty, err := tx.ListChampionsUsageMoves(ctx, usageRow.ID)
		if err != nil || len(afterEmpty) != 1 || afterEmpty[0].MoveID != moveRows[0].ID {
			t.Fatalf("expected empty input to preserve existing move, got err=%v rows=%+v", err, afterEmpty)
		}

		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("expected intentional rollback sentinel, got %v", err)
	}
}

func TestStoreFindNameEnPropagatesContextError(t *testing.T) {
	s := openTestStore(t)
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := s.FindAbilityNameEn(canceledCtx, 1, ""); err == nil {
		t.Fatal("expected FindAbilityNameEn to propagate canceled context error")
	}
	if _, err := s.FindMoveNameEn(canceledCtx, 1, ""); err == nil {
		t.Fatal("expected FindMoveNameEn to propagate canceled context error")
	}
	if _, err := s.FindItemNameEn(canceledCtx, 1, ""); err == nil {
		t.Fatal("expected FindItemNameEn to propagate canceled context error")
	}
}
