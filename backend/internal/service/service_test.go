package service

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"github.com/fakedplains/pokemon-localdex/internal/utils"
)

func openTestService(t *testing.T) *Service {
	t.Helper()
	pgURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if pgURL == "" {
		pgURL = strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	if pgURL == "" {
		t.Skip("set TEST_DATABASE_URL or DATABASE_URL to run PostgreSQL service integration tests")
	}
	st, err := store.Open(pgURL)
	if err != nil {
		t.Fatalf("open postgres test store: %v", err)
	}
	if st.Driver() != "postgres" {
		t.Fatalf("expected postgres driver, got %s", st.Driver())
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st)
}

func TestServiceAgainstPostgres(t *testing.T) {
	s := openTestService(t)
	ctx := context.Background()

	if !s.HasData(ctx) {
		t.Fatal("expected PostgreSQL test database to have data")
	}

	// Pokemon list (default card view: DB-paginated fast path, omits stats/abilities)
	lim := 20
	cards, err := s.ListPokemon(ctx, PokemonListFilters{Limit: &lim, Offset: 0})
	if err != nil {
		t.Fatalf("ListPokemon(card): %v", err)
	}
	if len(cards.Items) != 20 || !cards.HasMore || cards.Items[0].BaseStats != nil || len(cards.Items[0].Abilities) != 0 {
		t.Fatalf("unexpected cards page: len=%d hasMore=%v first=%+v", len(cards.Items), cards.HasMore, cards.Items[0])
	}

	// Table view sorted by speed
	tbl, err := s.ListPokemon(ctx, PokemonListFilters{View: "table", Sort: "speed", Order: "desc", Limit: &lim, Offset: 0})
	if err != nil {
		t.Fatalf("ListPokemon(table, speed): %v", err)
	}
	if len(tbl.Items) != 20 || tbl.Items[0].BaseStats == nil {
		t.Fatalf("unexpected table items: len=%d", len(tbl.Items))
	}
	if spPos, err := s.GetPokemonCardPosition(ctx, tbl.Items[3].ID, PokemonListFilters{Sort: "speed", Order: "desc"}, nil); err != nil || spPos == nil || *spPos != 3 {
		t.Fatalf("GetPokemonCardPosition(speed desc) want 3, got err=%v pos=%v", err, spPos)
	}

	// Pokemon detail + evolution + learnset
	pika, err := s.GetPokemon(ctx, "皮卡丘", nil)
	if err != nil || pika == nil {
		t.Fatalf("GetPokemon(皮卡丘): err=%v entry=%v", err, pika)
	}
	if pika.DexNumber != 25 || len(pika.Forms) == 0 || len(pika.EvolutionChain) == 0 {
		t.Fatalf("unexpected pikachu detail: dex=%d forms=%d evo=%d", pika.DexNumber, len(pika.Forms), len(pika.EvolutionChain))
	}

	meta, err := s.GetLearnsetMeta(ctx, pika.ID)
	if err != nil || len(meta.Generations) == 0 || len(meta.Forms) == 0 {
		t.Fatalf("GetLearnsetMeta: err=%v meta=%+v", err, meta)
	}

	ls, err := s.GetPokemonLearnset(ctx, pika.ID, 9, LearnsetQueryOptions{}, PaginationParams{Limit: &lim, Offset: 0}, "", "")
	if err != nil || len(ls.Moves) == 0 {
		t.Fatalf("GetPokemonLearnset: err=%v moves=%d", err, len(ls.Moves))
	}

	// Champions seasons & usage
	seasons, err := s.ListChampionsSeasons(ctx)
	if err != nil {
		t.Fatalf("ListChampionsSeasons: %v", err)
	}
	if len(seasons) > 0 {
		sid := seasons[0].ID
		usageCards, err := s.ListPokemon(ctx, PokemonListFilters{
			ChampionsSeasonID: &sid,
			BattleFormat:      "double",
			Sort:              "usage",
			Limit:             &lim,
		})
		if err != nil {
			t.Fatalf("ListPokemon(usage): %v", err)
		}
		if len(usageCards.Items) > 0 && usageCards.Items[0].FormID != nil {
			u, err := s.GetPokemonUsage(ctx, usageCards.Items[0].ID, sid, "double", usageCards.Items[0].FormID)
			if err != nil {
				t.Fatalf("GetPokemonUsage: %v", err)
			}
			if u == nil {
				t.Fatalf("expected usage data for top pokemon %d", usageCards.Items[0].ID)
			}
		}
	}

	// Moves, Abilities, Items, Position queries
	moves, err := s.ListMoves(ctx, MoveListFilters{Query: "十万", Type: "电", Limit: &lim})
	if err != nil || len(moves.Items) == 0 {
		t.Fatalf("ListMoves: err=%v len=%d", err, len(moves.Items))
	}
	gen9 := 9
	gen1 := 1
	gen3 := 3
	genMoves, err := s.ListMoves(ctx, MoveListFilters{Generation: &gen9, Limit: &lim})
	if err != nil || len(genMoves.Items) == 0 {
		t.Fatalf("ListMoves(gen=9): err=%v len=%d", err, len(genMoves.Items))
	}
	for _, mv := range genMoves.Items {
		if mv.IntroducedGeneration == nil || *mv.IntroducedGeneration != gen9 {
			t.Fatalf("ListMoves(gen=9) returned move %s with introduced_generation=%v", mv.NameZh, mv.IntroducedGeneration)
		}
	}
	allGen1Moves, err := s.ListMoves(ctx, MoveListFilters{Generation: &gen1})
	if err != nil || len(allGen1Moves.Items) != 165 {
		t.Fatalf("ListMoves(gen=1) expected 165 introduced moves, got len=%d err=%v", len(allGen1Moves.Items), err)
	}
	moveDetail, err := s.GetMove(ctx, "十万伏特")
	if err != nil || moveDetail == nil || moveDetail.NameEn != "Thunderbolt" {
		t.Fatalf("GetMove(十万伏特): err=%v move=%+v", err, moveDetail)
	}
	moveID := 0
	for _, c := range moveDetail.ID {
		moveID = moveID*10 + int(c-'0')
	}
	if movePos, err := s.GetMovePosition(ctx, moveID, MoveListFilters{Type: "电"}); err != nil || movePos == nil {
		t.Fatalf("GetMovePosition: err=%v pos=%v", err, movePos)
	}
	if movePosGen1, err := s.GetMovePosition(ctx, moveID, MoveListFilters{Generation: &gen1}); err != nil || movePosGen1 == nil || allGen1Moves.Items[*movePosGen1].ID != moveDetail.ID {
		t.Fatalf("GetMovePosition(gen=1): err=%v pos=%v", err, movePosGen1)
	}
	if movePosGen9, err := s.GetMovePosition(ctx, moveID, MoveListFilters{Generation: &gen9}); err != nil || movePosGen9 != nil {
		t.Fatalf("GetMovePosition(gen=9) expected nil for Gen 1 move, got err=%v pos=%v", err, movePosGen9)
	}
	allMoves, err := s.ListMoves(ctx, MoveListFilters{})
	if err != nil || len(allMoves.Items) == 0 {
		t.Fatalf("ListMoves(all): err=%v len=%d", err, len(allMoves.Items))
	}
	lastMoveID := 0
	for _, c := range allMoves.Items[len(allMoves.Items)-1].ID {
		lastMoveID = lastMoveID*10 + int(c-'0')
	}
	if lastPos, err := s.GetMovePosition(ctx, lastMoveID, MoveListFilters{}); err != nil || lastPos == nil || *lastPos != len(allMoves.Items)-1 {
		t.Fatalf("GetMovePosition(last unnumbered move) want %d, got err=%v pos=%v", len(allMoves.Items)-1, err, lastPos)
	}
	if movePoke, err := s.GetPokemonByMove(ctx, moveID, PaginationParams{Limit: &lim}); err != nil || len(movePoke.Items) == 0 {
		t.Fatalf("GetPokemonByMove: err=%v len=%d", err, len(movePoke.Items))
	}

	abDetail, err := s.GetAbility(ctx, "静电")
	if err != nil || abDetail == nil {
		t.Fatalf("GetAbility(静电): err=%v ab=%+v", err, abDetail)
	}
	abID := 0
	for _, c := range abDetail.ID {
		abID = abID*10 + int(c-'0')
	}
	genAbs, err := s.ListAbilities(ctx, AbilityListFilters{Generation: &gen9, Limit: &lim})
	if err != nil || len(genAbs.Items) == 0 {
		t.Fatalf("ListAbilities(gen=9): err=%v len=%d", err, len(genAbs.Items))
	}
	for _, ab := range genAbs.Items {
		if ab.IntroducedGeneration == nil || *ab.IntroducedGeneration != gen9 {
			t.Fatalf("ListAbilities(gen=9) returned ability %s with introduced_generation=%v", ab.NameZh, ab.IntroducedGeneration)
		}
	}
	allGen3Abs, err := s.ListAbilities(ctx, AbilityListFilters{Generation: &gen3})
	if err != nil || len(allGen3Abs.Items) != 76 {
		t.Fatalf("ListAbilities(gen=3) expected 76 introduced abilities, got len=%d err=%v", len(allGen3Abs.Items), err)
	}
	if abPos, err := s.GetAbilityPosition(ctx, abID, AbilityListFilters{}); err != nil || abPos == nil {
		t.Fatalf("GetAbilityPosition: err=%v pos=%v", err, abPos)
	} else {
		allAbs, err := s.ListAbilities(ctx, AbilityListFilters{})
		if err != nil {
			t.Fatalf("ListAbilities(all): %v", err)
		}
		if *abPos >= len(allAbs.Items) || allAbs.Items[*abPos].ID != abDetail.ID {
			t.Fatalf("GetAbilityPosition mismatch: pos=%d want=%s", *abPos, abDetail.ID)
		}
	}
	if abPosGen3, err := s.GetAbilityPosition(ctx, abID, AbilityListFilters{Generation: &gen3}); err != nil || abPosGen3 == nil || allGen3Abs.Items[*abPosGen3].ID != abDetail.ID {
		t.Fatalf("GetAbilityPosition(gen=3): err=%v pos=%v", err, abPosGen3)
	}
	if abPosGen9, err := s.GetAbilityPosition(ctx, abID, AbilityListFilters{Generation: &gen9}); err != nil || abPosGen9 != nil {
		t.Fatalf("GetAbilityPosition(gen=9) expected nil for Gen 3 ability, got err=%v pos=%v", err, abPosGen9)
	}
	if abPoke, err := s.GetPokemonByAbility(ctx, abID, PaginationParams{Limit: &lim}); err != nil || len(abPoke.Items) == 0 {
		t.Fatalf("GetPokemonByAbility: err=%v len=%d", err, len(abPoke.Items))
	}

	// Pokemon filtering & position queries (type filter + generation + usage table + card position)
	elecCards, err := s.ListPokemon(ctx, PokemonListFilters{Types: []string{"电"}, Limit: &lim})
	if err != nil || len(elecCards.Items) == 0 {
		t.Fatalf("ListPokemon(type=电): err=%v len=%d", err, len(elecCards.Items))
	}
	if cardPos, err := s.GetPokemonCardPosition(ctx, pika.ID, PokemonListFilters{Types: []string{"电"}}, nil); err != nil || cardPos == nil {
		t.Fatalf("GetPokemonCardPosition(type=电): err=%v pos=%v", err, cardPos)
	}
	if dexPos, err := s.GetPokemonCardPosition(ctx, pika.ID, PokemonListFilters{}, nil); err != nil || dexPos == nil || *dexPos != pika.DexNumber-1 {
		t.Fatalf("GetPokemonCardPosition(dex) want %d, got err=%v pos=%v", pika.DexNumber-1, err, dexPos)
	}
	if genPos, err := s.GetPokemonCardPosition(ctx, pika.ID, PokemonListFilters{Generation: &gen9}, nil); err != nil || genPos != nil {
		t.Fatalf("GetPokemonCardPosition(gen=9) expected nil for Gen 1 pokemon, got err=%v pos=%v", err, genPos)
	}
	if len(seasons) > 0 {
		sid := seasons[0].ID
		usageTbl, err := s.ListPokemon(ctx, PokemonListFilters{
			ChampionsSeasonID: &sid,
			BattleFormat:      "double",
			Sort:              "usage",
			View:              "table",
			Limit:             &lim,
		})
		if err != nil {
			t.Fatalf("ListPokemon(usage, table): %v", err)
		}
		if len(usageTbl.Items) > 0 {
			uPos, err := s.GetPokemonCardPosition(ctx, usageTbl.Items[0].ID, PokemonListFilters{
				ChampionsSeasonID: &sid,
				BattleFormat:      "double",
				Sort:              "usage",
			}, usageTbl.Items[0].FormID)
			if err != nil || uPos == nil || *uPos != 0 {
				t.Fatalf("GetPokemonCardPosition(usage top1): err=%v pos=%v", err, uPos)
			}
		}
	}

	itemDetail, err := s.GetItem(ctx, "气势披带")
	if err != nil || itemDetail == nil {
		t.Fatalf("GetItem(气势披带): err=%v item=%+v", err, itemDetail)
	}
	itemID := 0
	for _, c := range itemDetail.ID {
		itemID = itemID*10 + int(c-'0')
	}
	allItems, err := s.ListItems(ctx, ItemListFilters{})
	if err != nil || len(allItems.Items) == 0 {
		t.Fatalf("ListItems(all): err=%v len=%d", err, len(allItems.Items))
	}
	if itemPos, err := s.GetItemPosition(ctx, itemID, ItemListFilters{}); err != nil || itemPos == nil || allItems.Items[*itemPos].ID != itemDetail.ID {
		t.Fatalf("GetItemPosition: err=%v pos=%v", err, itemPos)
	}
	if missingItemPos, err := s.GetItemPosition(ctx, 999999, ItemListFilters{}); err != nil || missingItemPos != nil {
		t.Fatalf("GetItemPosition(missing) expected nil, got err=%v pos=%v", err, missingItemPos)
	}

	// Field effects
	feList, err := s.ListFieldEffects(ctx, nil, "")
	if err != nil {
		t.Fatalf("ListFieldEffects: %v", err)
	}
	if len(feList) > 0 {
		feDetail, err := s.GetFieldEffect(ctx, feList[0].ID)
		if err != nil || feDetail == nil {
			t.Fatalf("GetFieldEffect: err=%v detail=%+v", err, feDetail)
		}
		feFiltered, err := s.ListFieldEffects(ctx, nil, feList[0].NameZh)
		if err != nil || len(feFiltered) == 0 {
			t.Fatalf("ListFieldEffects(q): err=%v len=%d", err, len(feFiltered))
		}
	}

	// Dex descending order check
	descRes, err := s.ListPokemon(ctx, PokemonListFilters{Sort: "dex", Order: "desc", Limit: &lim, Offset: 0})
	if err != nil || len(descRes.Items) < 2 || descRes.Items[0].DexNumber <= descRes.Items[1].DexNumber {
		t.Fatalf("ListPokemon(dex desc): err=%v items=%+v", err, descRes.Items)
	}

	// End-to-end battle calculation backed by PostgreSQL via ID-only service.CalculateDamage
	dmg, err := s.CalculateDamage(ctx, DamageCalcInput{
		Generation: &gen9,
		Attacker:   &PokemonCalcInput{PokemonID: FlexID(strconv.Itoa(pika.ID)), Level: 50, NatureID: 11},
		Defender:   &PokemonCalcInput{PokemonID: "6", Level: 50, NatureID: 13},
		Move:       &MoveCalcInput{ID: FlexID(strconv.Itoa(moveID))},
	})
	if err != nil || dmg.Min <= 0 {
		t.Fatalf("CalculateDamage with service: err=%v dmg=%+v", err, dmg)
	}
	t.Logf("PostgreSQL-backed damage calc: %s", dmg.DescriptionZh)

	// End-to-end Champions quick meta damage calculation (minimal ID-only request)
	if len(seasons) > 0 {
		sid := seasons[0].ID
		quickRes, qErr := s.CalculateQuickDamage(ctx, QuickDamageRequest{
			Mode:      "atk",
			SeasonID:  sid,
			Format:    "double",
			PokemonID: FlexID(strconv.Itoa(pika.ID)),
		})
		if qErr != nil && !strings.Contains(qErr.Error(), "当前未配置招式") && !strings.Contains(qErr.Error(), "没有可对战") {
			t.Fatalf("CalculateQuickDamage unexpected error: %v", qErr)
		}
		if quickRes != nil && len(quickRes.Rows) == 0 {
			t.Fatalf("expected non-empty rows when quickRes succeeded")
		}
	}

	// Verify ShinyImage is populated on detail (from shinyOfficial/shinySprite)
	if pika.ShinyImage == nil || pika.ShinyImage.URL == "" {
		t.Fatalf("expected Pikachu ShinyImage to be populated")
	}
	listRes, err := s.ListPokemon(ctx, PokemonListFilters{View: "table", Limit: &lim, Offset: 0})
	if err != nil || len(listRes.Items) == 0 || listRes.Items[0].Image == nil || listRes.Items[0].Image.URL == "" || listRes.Items[0].BaseStats == nil || len(listRes.Items[0].Abilities) == 0 {
		t.Fatalf("expected ListPokemon(table) first item to include image, stats & abilities: err=%v item=%+v", err, listRes.Items)
	}

	// Verify utils.NatureDefs fix for 慢吞吞 (+SpA/-Def) and 马虎 (+SpA/-SpD)
	mild := utils.NatureDefs[17]
	if mild.NameZh != "慢吞吞" || mild.UpStatID != 4 || mild.DownStatID != 3 {
		t.Fatalf("unexpected 慢吞吞 nature def: %+v", mild)
	}
	rash := utils.NatureDefs[19]
	if rash.NameZh != "马虎" || rash.UpStatID != 4 || rash.DownStatID != 5 {
		t.Fatalf("unexpected 马虎 nature def: %+v", rash)
	}

	// Verify GetPokemonLearnset pagination (offset > 0) still falls back to default form when alternate form has no own moves
	charizard, err := s.GetPokemon(ctx, "喷火龙", nil)
	if err != nil || charizard == nil {
		t.Fatalf("GetPokemon(喷火龙): err=%v", err)
	}
	var megaFormID int
	for _, f := range charizard.Forms {
		if f.FormCategory == "mega" {
			megaFormID = f.ID
			break
		}
	}
	if megaFormID == 0 {
		t.Fatalf("expected Charizard to have a mega form")
	}
	pageLim := 10
	lsPage2, err := s.GetPokemonLearnset(ctx, charizard.ID, 9, LearnsetQueryOptions{FormID: &megaFormID}, PaginationParams{Limit: &pageLim, Offset: 10}, "", "")
	if err != nil {
		t.Fatalf("GetPokemonLearnset mega offset=10: %v", err)
	}
	if len(lsPage2.Moves) == 0 {
		t.Fatalf("expected mega form learnset offset=10 to fall back to default form and return moves")
	}

	// Verify previously-missing alternate form stats and special form name_en fixes in database
	kyogre, err := s.GetPokemon(ctx, "盖欧卡", nil)
	if err != nil || kyogre == nil {
		t.Fatalf("GetPokemon(盖欧卡): err=%v", err)
	}
	var primalKyogre *PokemonFormEntry
	for i := range kyogre.Forms {
		if kyogre.Forms[i].FormType == "primal" {
			primalKyogre = &kyogre.Forms[i]
			break
		}
	}
	if primalKyogre == nil || primalKyogre.BaseStats == nil || primalKyogre.BaseStats.SpA != 180 {
		t.Fatalf("expected Primal Kyogre SpA=180, got %+v", primalKyogre)
	}

	indeedee, err := s.GetPokemon(ctx, "爱管侍", nil)
	if err != nil || indeedee == nil {
		t.Fatalf("GetPokemon(爱管侍): err=%v", err)
	}
	var indeedeeF *PokemonFormEntry
	for i := range indeedee.Forms {
		if indeedee.Forms[i].FormType == "female" {
			indeedeeF = &indeedee.Forms[i]
			break
		}
	}
	if indeedeeF == nil || indeedeeF.NameEn != "Indeedee-F" {
		t.Fatalf("expected Indeedee female form NameEn=Indeedee-F, got %+v", indeedeeF)
	}

	// Verify ResolveNames for Showdown EN/ZH import & export
	resolved, err := s.ResolveNames(ctx, ResolveNamesRequest{
		Pokemon:   []ResolvePokemonQuery{{Query: "Indeedee-F"}, {Query: "皮卡丘"}},
		Items:     []ResolveEntityQuery{{Query: "Focus Sash"}, {Query: "吃剩的东西"}},
		Abilities: []ResolveEntityQuery{{Query: "Intimidate"}},
		Moves:     []ResolveEntityQuery{{Query: "Thunderbolt"}, {Query: "击掌奇袭"}},
	})
	if err != nil {
		t.Fatalf("ResolveNames: %v", err)
	}
	if len(resolved.Pokemon) != 2 || resolved.Pokemon[0] == nil || resolved.Pokemon[0].FormNameEn != "Indeedee-F" {
		t.Fatalf("expected Indeedee-F resolved, got %+v", resolved.Pokemon)
	}
	if resolved.Pokemon[1] == nil || resolved.Pokemon[1].NameZh != "皮卡丘" {
		t.Fatalf("expected Pikachu resolved, got %+v", resolved.Pokemon[1])
	}
	if len(resolved.Items) != 2 || resolved.Items[0] == nil || resolved.Items[1] == nil {
		t.Fatalf("expected items resolved, got %+v", resolved.Items)
	}
	if len(resolved.Abilities) != 1 || resolved.Abilities[0] == nil {
		t.Fatalf("expected ability resolved, got %+v", resolved.Abilities)
	}
	if len(resolved.Moves) != 2 || resolved.Moves[0] == nil || resolved.Moves[1] == nil {
		t.Fatalf("expected moves resolved, got %+v", resolved.Moves)
	}

	// Verify ID-only fast path in ResolveNames returns complete metadata including EN names & form info
	resPokeID := resolved.Pokemon[0].PokemonID
	resFormID := resolved.Pokemon[0].FormID
	resPikaID := resolved.Pokemon[1].PokemonID
	resItemID := resolved.Items[0].ID
	resAbilityID := resolved.Abilities[0].ID
	resMoveID := resolved.Moves[0].ID
	resolvedByID, err := s.ResolveNames(ctx, ResolveNamesRequest{
		Pokemon:   []ResolvePokemonQuery{{PokemonID: &resPokeID, FormID: &resFormID}, {PokemonID: &resPikaID}},
		Items:     []ResolveEntityQuery{{ID: &resItemID}},
		Abilities: []ResolveEntityQuery{{ID: &resAbilityID}},
		Moves:     []ResolveEntityQuery{{ID: &resMoveID}},
	})
	if err != nil {
		t.Fatalf("ResolveNames(id-only): %v", err)
	}
	if len(resolvedByID.Pokemon) != 2 || resolvedByID.Pokemon[0] == nil || resolvedByID.Pokemon[0].FormID != resFormID || resolvedByID.Pokemon[0].FormNameEn != "Indeedee-F" {
		t.Fatalf("expected id-only Indeedee-F form resolved, got %+v", resolvedByID.Pokemon)
	}
	if resolvedByID.Pokemon[1] == nil || resolvedByID.Pokemon[1].PokemonID != resPikaID || resolvedByID.Pokemon[1].NameZh != "皮卡丘" {
		t.Fatalf("expected id-only Pikachu default form resolved, got %+v", resolvedByID.Pokemon[1])
	}
	if resolvedByID.Items[0] == nil || resolvedByID.Items[0].ID != resItemID || resolvedByID.Items[0].NameEn == "" {
		t.Fatalf("expected id-only item with nameEn resolved, got %+v", resolvedByID.Items)
	}
	if resolvedByID.Abilities[0] == nil || resolvedByID.Abilities[0].ID != resAbilityID || resolvedByID.Abilities[0].NameEn == "" {
		t.Fatalf("expected id-only ability with nameEn resolved, got %+v", resolvedByID.Abilities)
	}
	if resolvedByID.Moves[0] == nil || resolvedByID.Moves[0].ID != resMoveID || resolvedByID.Moves[0].NameEn == "" {
		t.Fatalf("expected id-only move with nameEn resolved, got %+v", resolvedByID.Moves)
	}

	// Verify canonical primary keys on pokemon, abilities, and moves
	m622, err := s.GetMove(ctx, "622")
	if err != nil || m622 == nil || m622.NameZh != "究极无敌大冲撞" || m622.Category != "物理" || m622.Number == nil || *m622.Number != 622 {
		t.Fatalf("expected physical Z-move 622, got %+v (err=%v)", m622, err)
	}
	m623, err := s.GetMove(ctx, "623")
	if err != nil || m623 == nil || m623.NameZh != "究极无敌大冲撞" || m623.Category != "特殊" || m623.Number == nil || *m623.Number != 623 {
		t.Fatalf("expected special Z-move 623, got %+v (err=%v)", m623, err)
	}
	mGmax, err := s.GetMove(ctx, "10001")
	if err != nil || mGmax == nil || mGmax.Number != nil {
		t.Fatalf("expected unnumbered G-Max move 10001 with Number==nil, got %+v (err=%v)", mGmax, err)
	}
	gmaxPos, err := s.GetMovePosition(ctx, 10001, MoveListFilters{})
	if err != nil || gmaxPos == nil || *gmaxPos != 920 {
		t.Fatalf("expected G-Max move 10001 at position 920 (after 1..920), got %v (err=%v)", gmaxPos, err)
	}
	ab315, err := s.GetAbility(ctx, "315")
	if err != nil || ab315 == nil || ab315.NameZh != "超级日光" || ab315.Number == nil || *ab315.Number != 315 {
		t.Fatalf("expected ability 315 超级日光, got %+v (err=%v)", ab315, err)
	}

	// Verify GetChampionsSeasonRules
	allSeasons, err := s.ListChampionsSeasons(ctx)
	if err == nil && len(allSeasons) > 0 {
		rules, err := s.GetChampionsSeasonRules(ctx, allSeasons[0].ID)
		if err != nil || rules == nil {
			t.Fatalf("GetChampionsSeasonRules(%d): err=%v rules=%+v", allSeasons[0].ID, err, rules)
		}
		t.Logf("Champions season %s rules: %d pokemon, %d forms, %d items", rules.SeasonCode, len(rules.PokemonIDs), len(rules.FormIDs), len(rules.ItemIDs))
	}
}

func TestGetPokemonByAbilityForms(t *testing.T) {
	s := openTestService(t)
	ctx := context.Background()

	mustAbilityID := func(name string) int {
		ab, err := s.GetAbility(ctx, name)
		if err != nil || ab == nil {
			t.Fatalf("GetAbility(%s): err=%v", name, err)
		}
		id, err := strconv.Atoi(ab.ID)
		if err != nil {
			t.Fatalf("parse ability id %q: %v", ab.ID, err)
		}
		return id
	}

	// 1. 仅异形态拥有特性：亲子爱 -> 超级袋兽（非默认 Mega 形态）
	pbList, err := s.GetPokemonByAbility(ctx, mustAbilityID("亲子爱"), PaginationParams{})
	if err != nil {
		t.Fatalf("GetPokemonByAbility(亲子爱): %v", err)
	}
	if len(pbList.Items) != 1 {
		t.Fatalf("expected 1 form for 亲子爱, got %d: %+v", len(pbList.Items), pbList.Items)
	}
	if pbList.Items[0].NameZh != "袋兽" || pbList.Items[0].FormID == nil || pbList.Items[0].FormType == "" || pbList.Items[0].FormName == "" || pbList.Items[0].Image == "" {
		t.Fatalf("expected Mega Kangaskhan with form metadata & image, got %+v", pbList.Items[0])
	}

	// 2. 仅地区形态拥有特性：冲浪之尾 -> 阿罗拉雷丘（电/超能力）
	ssList, err := s.GetPokemonByAbility(ctx, mustAbilityID("冲浪之尾"), PaginationParams{})
	if err != nil {
		t.Fatalf("GetPokemonByAbility(冲浪之尾): %v", err)
	}
	if len(ssList.Items) != 1 || ssList.Items[0].NameZh != "雷丘" || ssList.Items[0].PrimaryType != "电" || ssList.Items[0].SecondaryType != "超能力" || ssList.Items[0].FormName == "" {
		t.Fatalf("expected Alolan Raichu (电/超能力), got %+v", ssList.Items)
	}

	// 3. 方案 A：排除 gigantamax，保留多形态非默认（如威吓下土地云仅灵兽形态、肯泰罗保留默认+帕底亚3形态），折叠同属性外观 alternate（怒鹦哥仅1次）
	intList, err := s.GetPokemonByAbility(ctx, mustAbilityID("威吓"), PaginationParams{})
	if err != nil {
		t.Fatalf("GetPokemonByAbility(威吓): %v", err)
	}
	var landorusCount, taurosCount, squawkCount int
	var landorusFormName string
	for _, item := range intList.Items {
		if item.FormType == "gigantamax" {
			t.Fatalf("gigantamax form should be excluded: %+v", item)
		}
		switch item.NameZh {
		case "土地云":
			landorusCount++
			landorusFormName = item.FormName
		case "肯泰罗":
			taurosCount++
		case "怒鹦哥":
			squawkCount++
		}
	}
	if landorusCount != 1 || landorusFormName == "" {
		t.Fatalf("expected only Therian Landorus for 威吓, got count=%d formName=%q", landorusCount, landorusFormName)
	}
	if taurosCount < 4 {
		t.Fatalf("expected default + Paldean Tauros forms for 威吓, got %d", taurosCount)
	}
	if squawkCount != 1 {
		t.Fatalf("expected cosmetic alternate Squawkabilly folded to 1 entry, got %d", squawkCount)
	}

	// 4. 属性不同的 alternate 形态应全部保留：飘浮 -> 洛托姆 6 个形态
	levList, err := s.GetPokemonByAbility(ctx, mustAbilityID("飘浮"), PaginationParams{})
	if err != nil {
		t.Fatalf("GetPokemonByAbility(飘浮): %v", err)
	}
	rotomCount := 0
	for _, item := range levList.Items {
		if item.NameZh == "洛托姆" {
			rotomCount++
		}
	}
	if rotomCount != 6 {
		t.Fatalf("expected 6 Rotom forms for 飘浮, got %d", rotomCount)
	}
}

func TestAssemblePokemonFormEntryGenerationAndVersionVariants(t *testing.T) {
	abID7 := 130
	abIDChamp := 315
	entry := assemblePokemonFormEntry(
		store.PokemonFormModel{
			ID:           10,
			PokemonID:    94,
			FormType:     "default",
			FormCategory: "default",
			NameZh:       "耿鬼",
			IsDefault:    1,
		},
		[]formStatEntry{
			{generation: 0, gameVersionCode: "", stats: StatBlock{HP: 60, Atk: 65, Def: 60, SpA: 130, SpD: 75, Spe: 110}},
			{generation: 99, gameVersionCode: "CHAMP", stats: StatBlock{HP: 70, Atk: 65, Def: 60, SpA: 130, SpD: 75, Spe: 110}},
		},
		[]*formTypeEntry{
			{generation: 0, gameVersionCode: "", types: []string{"幽灵", "毒"}},
		},
		[]*formAbilityEntry{
			{generation: 0, gameVersionCode: "", abilities: []FormAbilityItem{{NameZh: "飘浮", IsHidden: false}}},
			{generation: 7, gameVersionCode: "", abilities: []FormAbilityItem{{NameZh: "咒术之躯", IsHidden: false, AbilityID: &abID7}}},
			{generation: 99, gameVersionCode: "CHAMP", abilities: []FormAbilityItem{{NameZh: "超级日光", IsHidden: false, AbilityID: &abIDChamp}}},
		},
		nil,
		nil,
	)

	// Default current display must choose latest mainline (Gen 0 stats, Gen 7 ability), NOT Gen 99 CHAMP override.
	if entry.BaseStats == nil || entry.BaseStats.HP != 60 {
		t.Fatalf("expected mainline base HP 60, got %+v", entry.BaseStats)
	}
	if len(entry.Abilities) != 1 || entry.Abilities[0].NameZh != "咒术之躯" {
		t.Fatalf("expected latest mainline ability 咒术之躯, got %+v", entry.Abilities)
	}
	if len(entry.StatVariants) != 2 || entry.StatVariants[1].Generation != 99 || entry.StatVariants[1].GameVersionCode != "CHAMP" {
		t.Fatalf("unexpected StatVariants: %+v", entry.StatVariants)
	}
	if len(entry.AbilityVariants) != 3 || entry.AbilityVariants[2].Generation != 99 || entry.AbilityVariants[2].GameVersionCode != "CHAMP" {
		t.Fatalf("unexpected AbilityVariants: %+v", entry.AbilityVariants)
	}
}
