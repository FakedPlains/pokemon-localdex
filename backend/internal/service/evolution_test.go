package service

import (
	"testing"

	"github.com/fakedplains/pokemon-localdex/internal/store"
)

func TestAssembleEvolutionSteps_SynthesizesMissingStage0RootWithImage(t *testing.T) {
	// Linear 3-stage chain stored as edges only (Bulbasaur -> Ivysaur -> Venusaur -> Mega Venusaur).
	steps := []store.EvolutionChainModel{
		{FromPokemonID: intPtr(1), ToPokemonID: 2, Stage: 1, EvolutionLevel: intPtr(16)},
		{FromPokemonID: intPtr(2), ToPokemonID: 3, Stage: 2, EvolutionLevel: intPtr(32)},
		{FromPokemonID: intPtr(3), FromFormID: intPtr(30), ToPokemonID: 3, ToFormID: intPtr(31), Stage: 0, EvolutionMethod: strPtr("mega")},
	}
	pokeMap := map[int]pokemonBasicRow{
		1: {ID: 1, NameZh: "妙蛙种子"},
		2: {ID: 2, NameZh: "妙蛙草"},
		3: {ID: 3, NameZh: "妙蛙花"},
	}
	defForms := map[int]formBasicRow{
		1: {ID: 10, PokemonID: 1, IsDefault: true},
		2: {ID: 20, PokemonID: 2, IsDefault: true},
		3: {ID: 30, PokemonID: 3, IsDefault: true},
	}
	formMap := map[int]formBasicRow{
		30: {ID: 30, PokemonID: 3, NameZh: "妙蛙花", IsDefault: true},
		31: {ID: 31, PokemonID: 3, NameZh: "超级妙蛙花", DisplayNameZh: "超级妙蛙花", IsDefault: false},
	}
	typeMap := map[int][]string{
		10: {"草", "毒"},
		20: {"草", "毒"},
		30: {"草", "毒"},
		31: {"草", "毒"},
	}
	imgMap := map[int]*ImageAsset{
		10: {URL: "https://example.com/bulbasaur.png"},
		20: {URL: "https://example.com/ivysaur.png"},
		30: {URL: "https://example.com/venusaur.png"},
		31: {URL: "https://example.com/mega-venusaur.png"},
	}

	got := assembleEvolutionSteps(steps, pokeMap, defForms, formMap, typeMap, imgMap)

	// Expect 1 synthesized stage=0 root (Bulbasaur) + 3 original edges (Venusaur Mega must NOT synthesize a second root).
	if len(got) != 4 {
		t.Fatalf("expected 4 steps (1 root + 3 edges), got %d: %+v", len(got), got)
	}

	root := got[0]
	if root.FromPokemonID != nil || root.ToPokemonID != 1 || root.Stage != 0 {
		t.Fatalf("unexpected synthesized root: %+v", root)
	}
	if root.ToNameZh != "妙蛙种子" || root.ToImage == nil || root.ToImage.URL != "https://example.com/bulbasaur.png" {
		t.Fatalf("expected root image and name, got %+v", root)
	}
	if len(root.ToTypes) != 2 || root.ToTypes[0] != "草" {
		t.Fatalf("expected root types [草 毒], got %v", root.ToTypes)
	}

	edge1 := got[1]
	if edge1.FromImage == nil || edge1.FromImage.URL != "https://example.com/bulbasaur.png" {
		t.Fatalf("expected edge1.FromImage populated, got %+v", edge1.FromImage)
	}
	if len(edge1.FromTypes) != 2 || edge1.FromTypes[0] != "草" {
		t.Fatalf("expected edge1.FromTypes populated, got %v", edge1.FromTypes)
	}
}

func TestAssembleEvolutionSteps_DoesNotDuplicateExplicitRootAndPreservesRegionalForm(t *testing.T) {
	// Chain with explicit stage=0 root for Kantonian Vulpix AND an Alolan Vulpix -> Alolan Ninetales edge.
	steps := []store.EvolutionChainModel{
		{FromPokemonID: nil, ToPokemonID: 37, Stage: 0},
		{FromPokemonID: intPtr(37), ToPokemonID: 38, Stage: 1},
		{FromPokemonID: intPtr(37), FromFormID: intPtr(372), ToPokemonID: 38, ToFormID: intPtr(382), Stage: 1},
	}
	pokeMap := map[int]pokemonBasicRow{
		37: {ID: 37, NameZh: "六尾"},
		38: {ID: 38, NameZh: "九尾"},
	}
	defForms := map[int]formBasicRow{
		37: {ID: 371, PokemonID: 37, IsDefault: true},
		38: {ID: 381, PokemonID: 38, IsDefault: true},
	}
	formMap := map[int]formBasicRow{
		372: {ID: 372, PokemonID: 37, NameZh: "阿罗拉六尾", DisplayNameZh: "阿罗拉六尾", IsDefault: false},
		382: {ID: 382, PokemonID: 38, NameZh: "阿罗拉九尾", DisplayNameZh: "阿罗拉九尾", IsDefault: false},
	}
	typeMap := map[int][]string{
		371: {"火"},
		381: {"火"},
		372: {"冰"},
		382: {"冰", "妖精"},
	}
	imgMap := map[int]*ImageAsset{
		371: {URL: "https://example.com/vulpix.png"},
		381: {URL: "https://example.com/ninetales.png"},
		372: {URL: "https://example.com/vulpix-alola.png"},
		382: {URL: "https://example.com/ninetales-alola.png"},
	}

	got := assembleEvolutionSteps(steps, pokeMap, defForms, formMap, typeMap, imgMap)

	// Expect 1 synthesized root for Alolan Vulpix + 3 original steps (no duplicate for Kantonian Vulpix).
	if len(got) != 4 {
		t.Fatalf("expected 4 steps, got %d: %+v", len(got), got)
	}
	alolaRoot := got[0]
	if alolaRoot.FromPokemonID != nil || alolaRoot.ToPokemonID != 37 || alolaRoot.ToFormID == nil || *alolaRoot.ToFormID != 372 {
		t.Fatalf("expected synthesized Alolan Vulpix root, got %+v", alolaRoot)
	}
	if alolaRoot.ToFormName != "阿罗拉六尾" || alolaRoot.ToImage == nil || alolaRoot.ToImage.URL != "https://example.com/vulpix-alola.png" {
		t.Fatalf("expected Alolan Vulpix form metadata, got %+v", alolaRoot)
	}
	alolaEdge := got[3]
	if alolaEdge.FromFormName != "阿罗拉六尾" || alolaEdge.FromImage == nil || alolaEdge.FromImage.URL != "https://example.com/vulpix-alola.png" {
		t.Fatalf("expected Alolan edge fromFormName/fromImage, got %+v", alolaEdge)
	}
}
