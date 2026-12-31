package wiki52poke

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/service"
)

func TestCatalogClientFetchAndParseNarrowSources(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/abilities":
			_, _ = w.Write([]byte(`<html><head><title>特性列表</title></head><body>
				<h2>Pokémon Champions</h2>
				<table>
					<tr><th>编号</th><th>中文名</th><th>日文名</th><th>英文名</th><th>说明</th></tr>
					<tr><td>—</td><td><a href="` + r.Host + `">冠军之力</a></td><td>チャンピオン</td><td>Champion Power</td><td>Champions专属</td></tr>
				</table>
			</body></html>`))
		case "/ability-detail":
			_, _ = w.Write([]byte(`<html><head><title>冠军之力（特性）</title></head><body>
				<p>冠军之力（日文︰チャンピオン，英文︰Champion Power）是宝可梦的特性。</p>
				<h2>特性效果</h2><h3>对战中</h3><p>提升招式威力。</p>
			</body></html>`))
		case "/items":
			_, _ = w.Write([]byte(`<html><head><title>道具列表</title></head><body>
				<h2>携带物品</h2>
				<table>
					<tr><th>图</th><th>中文名</th><th>日文名</th><th>英文名</th><th>说明</th></tr>
					<tr><td></td><td><a>气势披带</a></td><td>きあいのタスキ</td><td>Focus Sash</td><td>满HP保底1HP</td></tr>
				</table>
			</body></html>`))
		case "/moves":
			_, _ = w.Write([]byte(`<html><head><title>招式列表</title></head><body>
				<h2>第十世代</h2>
				<table>
					<tr><th>编号</th><th>中文名</th><th>日文名</th><th>英文名</th><th>属性</th><th>分类</th><th>威力</th><th>命中</th><th>PP</th><th>说明</th></tr>
					<tr><td>950</td><td><a>十代新招</a></td><td>テンムーブ</td><td>Gen10 Move</td><td>电</td><td>特殊</td><td>90</td><td>100</td><td>15</td><td>新招式</td></tr>
				</table>
			</body></html>`))
		case "/pokemon":
			_, _ = w.Write([]byte(`<html><head><title>宝可梦列表</title></head><body>
				<table><tr><td>#1026</td><td><a>新宝可梦</a></td><td>シンポケ</td><td>Newmon</td></tr></table>
			</body></html>`))
		case "/pokemon-detail":
			_, _ = w.Write([]byte(`<html><head><title>新宝可梦</title></head><body>
				<div class="mw-parser-output">
					<table class="roundy">
						<tr><th class="_toggler_show-form1 bgl-电">新宝可梦</th></tr>
						<tr><th>属性</th><td><a title="电（属性）">电</a></td></tr>
					</table>
					<div class="_toggle form1">
						<table class="fulltable"><tr><td><a title="特性">特性</a>
							<table class="bgwhite"><tr><td><a title="静电（特性）">静电</a></td></tr></table>
						</td></tr></table>
					</div>
				</div>
			</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewCatalogClient(t.TempDir(), true, time.Millisecond)
	client.HTTPClient = srv.Client()
	client.AbilityListURL = srv.URL + "/abilities"
	client.ItemListURL = srv.URL + "/items"
	client.MoveListURL = srv.URL + "/moves"
	client.PokemonListURL = srv.URL + "/pokemon"

	ctx := context.Background()

	abList, err := client.FetchAbilityList(ctx)
	if err != nil || len(abList) != 1 || abList[0].Number != nil || abList[0].NameZh != "冠军之力" {
		t.Fatalf("FetchAbilityList unexpected: %+v err=%v", abList, err)
	}
	abDetail, err := client.FetchAbilityDetail(ctx, service.AbilitySeedInput{
		NameZh:    "冠军之力",
		DetailURL: srv.URL + "/ability-detail",
	})
	if err != nil || abDetail == nil || abDetail.NameEn != "Champion Power" {
		t.Fatalf("FetchAbilityDetail unexpected: %+v err=%v", abDetail, err)
	}

	mvList, err := client.FetchMoveList(ctx)
	if err != nil || len(mvList) != 1 || mvList[0].IntroducedGeneration == nil || *mvList[0].IntroducedGeneration != 10 {
		t.Fatalf("FetchMoveList unexpected: %+v err=%v", mvList, err)
	}

	pList, err := client.FetchPokemonList(ctx)
	if err != nil || len(pList) != 1 || pList[0].DexNumber != 1026 {
		t.Fatalf("FetchPokemonList unexpected: %+v err=%v", pList, err)
	}
	pDetail, err := client.FetchPokemonDetail(ctx, service.PokemonSeedInput{
		DexNumber: 1026, NameZh: "新宝可梦", NameEn: "Newmon",
		DetailURL:   srv.URL + "/pokemon-detail",
		Generations: []int{10},
	}, nil)
	if err != nil || pDetail == nil || len(pDetail.Forms) != 1 || pDetail.Forms[0].PrimaryType != "电" {
		t.Fatalf("FetchPokemonDetail unexpected: %+v err=%v", pDetail, err)
	}

	if seeds := client.ListFieldEffectSeeds(); len(seeds) == 0 {
		t.Fatal("expected non-empty ListFieldEffectSeeds")
	}
}
