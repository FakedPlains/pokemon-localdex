package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/fakedplains/pokemon-localdex/internal/crawler"
	"github.com/spf13/cobra"
)

type commonOpts struct {
	databaseURL string
	rawDir      string
	refreshRaw  bool
	dryRun      bool
}

type pokemonFilterOpts struct {
	startDex    int
	endDex      int
	limit       int
	pokemon     []string
	generations string
}

type appContext struct {
	opts commonOpts
	db   *sql.DB
}

func (a *appContext) openDB() error {
	if a.db != nil {
		return nil
	}
	target := strings.TrimSpace(a.opts.databaseURL)
	if target == "" {
		return fmt.Errorf("PostgreSQL DATABASE_URL (or --database-url) is required")
	}
	db, err := crawler.OpenDB(target)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	if err := crawler.VerifySchemaTables(db); err != nil {
		_ = db.Close()
		return err
	}
	a.db = db
	return nil
}

func (a *appContext) close() {
	if a.db != nil {
		_ = a.db.Close()
		a.db = nil
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	app := &appContext{
		opts: commonOpts{
			databaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
			rawDir:      envOr("RAW_DIR", "data/raw"),
		},
	}

	rootCmd := &cobra.Command{
		Use:           "localdex-crawler",
		Short:         "LocalDex Go Crawler — Crawl 52Poké Wiki & pokechamdb.com into PostgreSQL (Cobra + Colly)",
		SilenceUsage:  true,
		SilenceErrors: false,
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			// Skip DB open for help/completion commands
			if cmd.Name() == "help" || cmd.Name() == "completion" {
				return nil
			}
			return app.openDB()
		},
		PersistentPostRun: func(cmd *cobra.Command, args []string) {
			app.close()
		},
	}

	pf := rootCmd.PersistentFlags()
	pf.StringVar(&app.opts.databaseURL, "database-url", app.opts.databaseURL, "PostgreSQL connection URL (env DATABASE_URL)")
	pf.StringVar(&app.opts.rawDir, "raw-dir", app.opts.rawDir, "Raw HTML cache directory")
	pf.BoolVar(&app.opts.refreshRaw, "refresh-raw", false, "Fetch pages even if cache exists")
	pf.BoolVar(&app.opts.dryRun, "dry-run", false, "Parse and print without writing database")

	rootCmd.AddCommand(
		newCatalogCmd(app),
		newPokemonCmd(app),
		newPokemonAbilitiesCmd(app),
		newEvolutionCmd(app),
		newFormChangesCmd(app),
		newFormItemsCmd(app),
		newLearnsetsCmd(app),
		newChampionsCmd(app),
		newFieldEffectsCmd(app),
		newUsageCmd(app),
		newUsageRelinkCmd(app),
		newDaemonCmd(app),
		newAllCmd(app),
	)

	return rootCmd
}

func addPokemonFilterFlags(cmd *cobra.Command, pf *pokemonFilterOpts) {
	f := cmd.Flags()
	f.IntVar(&pf.startDex, "start-dex", 0, "Start dex number (inclusive)")
	f.IntVar(&pf.endDex, "end-dex", 0, "End dex number (inclusive)")
	f.IntVar(&pf.limit, "limit", 0, "Max Pokemon count")
	f.StringSliceVar(&pf.pokemon, "pokemon", nil, "Pokemon Chinese name or pokemon-NNNN (repeatable/comma-separated)")
	f.StringVar(&pf.generations, "generations", "", "Comma-separated generation numbers for learnsets")
}

// --- Cobra Subcommands ---

func newCatalogCmd(app *appContext) *cobra.Command {
	var (
		doMoves      = true
		doAbilities  = true
		doItems      = true
		moveLimit    int
		abilityLimit int
		itemLimit    int
		startNum     int
		endNum       int
		names        []string
	)
	cmd := &cobra.Command{
		Use:   "catalog",
		Short: "Crawl moves, abilities, and items catalog pages",
		RunE: func(cmd *cobra.Command, args []string) error {
			fetcher := crawler.NewPageFetcher(app.opts.rawDir, app.opts.refreshRaw)
			return execCatalog(app.db, fetcher, app.opts, doMoves, doAbilities, doItems, moveLimit, abilityLimit, itemLimit, startNum, endNum, names)
		},
	}
	f := cmd.Flags()
	f.BoolVar(&doMoves, "moves", true, "Crawl moves")
	f.BoolVar(&doAbilities, "abilities", true, "Crawl abilities")
	f.BoolVar(&doItems, "items", true, "Crawl items")
	f.IntVar(&moveLimit, "move-limit", 0, "Max moves")
	f.IntVar(&abilityLimit, "ability-limit", 0, "Max abilities")
	f.IntVar(&itemLimit, "item-limit", 0, "Max items")
	f.IntVar(&startNum, "start-number", 0, "Start catalog number (inclusive)")
	f.IntVar(&endNum, "end-number", 0, "End catalog number (inclusive)")
	f.StringSliceVar(&names, "name", nil, "Catalog Chinese name filter (repeatable/comma-separated)")
	return cmd
}

func newPokemonCmd(app *appContext) *cobra.Command {
	var pf pokemonFilterOpts
	cmd := &cobra.Command{
		Use:   "pokemon",
		Short: "Crawl Pokemon list, details, forms, images, and form-items",
		RunE: func(cmd *cobra.Command, args []string) error {
			fetcher := crawler.NewPageFetcher(app.opts.rawDir, app.opts.refreshRaw)
			return execPokemon(app.db, fetcher, app.opts, pf)
		},
	}
	addPokemonFilterFlags(cmd, &pf)
	return cmd
}

func newPokemonAbilitiesCmd(app *appContext) *cobra.Command {
	var pf pokemonFilterOpts
	cmd := &cobra.Command{
		Use:   "pokemon-abilities",
		Short: "Refresh Pokemon default and alternate form abilities",
		RunE: func(cmd *cobra.Command, args []string) error {
			fetcher := crawler.NewPageFetcher(app.opts.rawDir, app.opts.refreshRaw)
			rows, err := selectFilteredPokemon(app.db, pf)
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				fmt.Println("No Pokemon rows matched the crawler filters.")
				return nil
			}
			updated := 0
			for _, row := range rows {
				page, err := fetcher.LoadOrFetch(crawler.PokemonCacheKey(row.DexNumber), row.PokemonSourceURL())
				if err != nil {
					fmt.Printf("[skip] #%04d %s: %v\n", row.DexNumber, row.NameZh, err)
					continue
				}
				parsed := crawler.ParsePokemonFormAbilities(page.HTML, row.NameZh)
				if app.opts.dryRun {
					fmt.Printf("[dry-run] #%04d %s: abilities=%v hidden=%s forms=%d\n",
						row.DexNumber, row.NameZh, parsed.Default.Abilities, parsed.Default.HiddenAbility, len(parsed.Forms))
					for _, fa := range parsed.Forms {
						fmt.Printf("  form %s (%s): abilities=%v hidden=%s\n",
							fa.NameZh, fa.FormType, fa.Abilities, fa.HiddenAbility)
					}
					continue
				}
				unknown, formsUpdated, err := crawler.UpsertPokemonFormAbilities(app.db, row, page, parsed)
				if err != nil {
					return err
				}
				updated++
				fmt.Printf("[updated] #%04d %s: abilities=%v hidden=%s formsUpdated=%d unknown=%v\n",
					row.DexNumber, row.NameZh, parsed.Default.Abilities, parsed.Default.HiddenAbility, formsUpdated, unknown)
			}
			fmt.Printf("Pokemon abilities finished. matched=%d updated=%d dryRun=%v\n", len(rows), updated, app.opts.dryRun)
			return nil
		},
	}
	addPokemonFilterFlags(cmd, &pf)
	return cmd
}

func newEvolutionCmd(app *appContext) *cobra.Command {
	var pf pokemonFilterOpts
	cmd := &cobra.Command{
		Use:   "evolution",
		Short: "Crawl evolution chains and generate form change chains",
		RunE: func(cmd *cobra.Command, args []string) error {
			fetcher := crawler.NewPageFetcher(app.opts.rawDir, app.opts.refreshRaw)
			return execEvolution(app.db, fetcher, app.opts, pf)
		},
	}
	addPokemonFilterFlags(cmd, &pf)
	return cmd
}

func newFormChangesCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "form-changes",
		Short: "Generate mega/gmax/primal/fusion form change chains",
		RunE: func(cmd *cobra.Command, args []string) error {
			stats, err := crawler.GenerateFormChangeChains(app.db, app.opts.dryRun)
			if err != nil {
				return err
			}
			fmt.Printf("Form change chains generated: %v\n", stats)
			return nil
		},
	}
}

func newFormItemsCmd(app *appContext) *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "form-items",
		Short: "Extract and write pokemon_forms.required_item_id bindings",
		RunE: func(cmd *cobra.Command, args []string) error {
			fetcher := crawler.NewPageFetcher(app.opts.rawDir, app.opts.refreshRaw)
			return execFormItems(app.db, fetcher, app.opts, output)
		},
	}
	cmd.Flags().StringVar(&output, "output", "summary", "Output format: summary, json, sql")
	return cmd
}

func newLearnsetsCmd(app *appContext) *cobra.Command {
	var pf pokemonFilterOpts
	cmd := &cobra.Command{
		Use:   "learnsets",
		Short: "Crawl Pokemon generation learnsets",
		RunE: func(cmd *cobra.Command, args []string) error {
			fetcher := crawler.NewPageFetcher(app.opts.rawDir, app.opts.refreshRaw)
			return execLearnsets(app.db, fetcher, app.opts, pf)
		},
	}
	addPokemonFilterFlags(cmd, &pf)
	return cmd
}

func newChampionsCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "champions",
		Short: "Crawl Pokemon Champions seasons, regulations, Pokemon, and items",
		RunE: func(cmd *cobra.Command, args []string) error {
			fetcher := crawler.NewPageFetcher(app.opts.rawDir, app.opts.refreshRaw)
			return execChampions(app.db, fetcher, app.opts)
		},
	}
}

func newFieldEffectsCmd(app *appContext) *cobra.Command {
	var (
		kindFilter string
		names      []string
	)
	cmd := &cobra.Command{
		Use:   "field-effects",
		Short: "Crawl field effects (weather, terrain, status, side, field)",
		RunE: func(cmd *cobra.Command, args []string) error {
			fetcher := crawler.NewPageFetcher(app.opts.rawDir, app.opts.refreshRaw)
			return execFieldEffects(app.db, fetcher, app.opts, kindFilter, names)
		},
	}
	cmd.Flags().StringVar(&kindFilter, "kind", "", "Filter kind: weather, terrain, status, side, field")
	cmd.Flags().StringSliceVar(&names, "name", nil, "Filter by Chinese name")
	return cmd
}

func newUsageCmd(app *appContext) *cobra.Command {
	var (
		season       string
		battleFormat string
		eventID      string
		limit        int
		intervalSec  float64
		pokemon      []string
	)
	cmd := &cobra.Command{
		Use:   "usage",
		Short: "Crawl Pokemon usage stats from pokechamdb.com (supports --season latest and --format all / single,double)",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, err := execUsage(app.db, app.opts, season, battleFormat, eventID, limit, intervalSec, pokemon)
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&season, "season", "latest", "Season code (e.g. M-9) or 'latest' to auto-detect from champions_seasons")
	f.StringVar(&battleFormat, "format", "all", "Battle format: single, double, all (single,double), or tournament")
	f.StringVar(&eventID, "event-id", "", "Event ID (tournament format)")
	f.IntVar(&limit, "limit", 0, "Limit Pokemon count")
	f.Float64Var(&intervalSec, "interval", 4.0, "Request interval in seconds")
	f.StringSliceVar(&pokemon, "pokemon", nil, "Filter Pokemon slugs")
	return cmd
}

func newUsageRelinkCmd(app *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "usage-relink",
		Short: "Relink usage records to pokemon/move/item/ability IDs",
		RunE: func(cmd *cobra.Command, args []string) error {
			if app.opts.dryRun {
				fmt.Println("[dry-run] Would relink usage pokemon/move/item/ability IDs.")
				return nil
			}
			stats, err := crawler.RelinkUsageRecords(app.db)
			if err != nil {
				return err
			}
			fmt.Printf("Relinked usage IDs: %v\n", stats)
			return nil
		},
	}
}

func newAllCmd(app *appContext) *cobra.Command {
	var (
		pf           pokemonFilterOpts
		doMoves      = true
		doAbilities  = true
		doItems      = true
		doChampions  = true
		moveLimit    int
		abilityLimit int
		itemLimit    int
	)
	cmd := &cobra.Command{
		Use:   "all",
		Short: "Run catalog, pokemon, evolution, learnsets, champions, and field-effects",
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := app.opts
			fetcher := crawler.NewPageFetcher(opts.rawDir, opts.refreshRaw)
			if err := execCatalog(app.db, fetcher, opts, doMoves, doAbilities, doItems, moveLimit, abilityLimit, itemLimit, 0, 0, nil); err != nil {
				return err
			}
			if err := execPokemon(app.db, fetcher, opts, pf); err != nil {
				return err
			}
			if err := execEvolution(app.db, fetcher, opts, pf); err != nil {
				return err
			}
			if err := execLearnsets(app.db, fetcher, opts, pf); err != nil {
				return err
			}
			if doChampions {
				if err := execChampions(app.db, fetcher, opts); err != nil {
					return err
				}
			}
			return execFieldEffects(app.db, fetcher, opts, "", nil)
		},
	}
	addPokemonFilterFlags(cmd, &pf)
	f := cmd.Flags()
	f.BoolVar(&doMoves, "moves", true, "Crawl moves")
	f.BoolVar(&doAbilities, "abilities", true, "Crawl abilities")
	f.BoolVar(&doItems, "items", true, "Crawl items")
	f.BoolVar(&doChampions, "champions", true, "Crawl champions")
	f.IntVar(&moveLimit, "move-limit", 0, "Max moves")
	f.IntVar(&abilityLimit, "ability-limit", 0, "Max abilities")
	f.IntVar(&itemLimit, "item-limit", 0, "Max items")
	return cmd
}

// --- Pipeline executors ---

func execCatalog(
	db *sql.DB, fetcher *crawler.PageFetcher, opts commonOpts,
	doMoves, doAbilities, doItems bool,
	moveLimit, abilityLimit, itemLimit, startNum, endNum int,
	names []string,
) error {
	nameSet := toStringSet(names)
	totals := map[string]int{"moves": 0, "abilities": 0, "items": 0}

	if doMoves {
		listPage, err := fetcher.LoadOrFetch("move-list", crawler.MoveListURL)
		if err != nil {
			return err
		}
		seeds := crawler.ParseMoveListPage(listPage.HTML)
		var filtered []crawler.MoveSeed
		for _, s := range seeds {
			if len(nameSet) > 0 && !nameSet[s.NameZh] {
				continue
			}
			if !inNumberRange(s.Number, startNum, endNum) {
				continue
			}
			filtered = append(filtered, s)
		}
		if moveLimit > 0 && len(filtered) > moveLimit {
			filtered = filtered[:moveLimit]
		}
		for _, seed := range filtered {
			detail, err := fetcher.LoadOrFetch("move-"+crawler.Slugify(seed.NameZh), seed.DetailURL)
			if err != nil {
				fmt.Printf("[skip] move %s: %v\n", seed.NameZh, err)
				continue
			}
			payload := crawler.NormalizeMoveDetailPage(detail, seed)
			numStr := "#---"
			if payload.Number != nil {
				numStr = fmt.Sprintf("#%03d", *payload.Number)
			}
			genStr := "-"
			if payload.IntroducedGeneration != nil {
				genStr = strconv.Itoa(*payload.IntroducedGeneration)
			}
			if opts.dryRun {
				fmt.Printf("[dry-run] move %s %s: gen=%s changes=%d\n", numStr, seed.NameZh, genStr, len(payload.Generations))
			} else {
				if _, err := crawler.UpsertMoveDetail(db, payload); err != nil {
					return err
				}
				fmt.Printf("[updated] move %s %s: gen=%s changes=%d\n", numStr, seed.NameZh, genStr, len(payload.Generations))
			}
			totals["moves"]++
		}
	}

	if doAbilities {
		listPage, err := fetcher.LoadOrFetch("ability-list", crawler.AbilityListURL)
		if err != nil {
			return err
		}
		seeds := crawler.ParseAbilityListPage(listPage.HTML)
		var filtered []crawler.AbilitySeed
		for _, s := range seeds {
			if len(nameSet) > 0 && !nameSet[s.NameZh] {
				continue
			}
			if !inNumberRange(s.Number, startNum, endNum) {
				continue
			}
			filtered = append(filtered, s)
		}
		if abilityLimit > 0 && len(filtered) > abilityLimit {
			filtered = filtered[:abilityLimit]
		}
		for _, seed := range filtered {
			detail, err := fetcher.LoadOrFetch("ability-"+crawler.Slugify(seed.NameZh), seed.DetailURL)
			if err != nil {
				fmt.Printf("[skip] ability %s: %v\n", seed.NameZh, err)
				continue
			}
			payload := crawler.NormalizeAbilityDetailPage(detail, seed)
			if opts.dryRun {
				fmt.Printf("[dry-run] ability %s: generations=%d\n", seed.NameZh, len(payload.Generations))
			} else {
				if _, err := crawler.UpsertAbilityDetail(db, payload); err != nil {
					return err
				}
				fmt.Printf("[updated] ability %s: generations=%d\n", seed.NameZh, len(payload.Generations))
			}
			totals["abilities"]++
		}
	}

	if doItems {
		listPage, err := fetcher.LoadOrFetch("item-list", crawler.ItemListURL)
		if err != nil {
			return err
		}
		seeds := crawler.ParseItemListPage(listPage.HTML)
		var filtered []crawler.ItemSeed
		for _, s := range seeds {
			if len(nameSet) > 0 && !nameSet[s.NameZh] {
				continue
			}
			filtered = append(filtered, s)
		}
		if itemLimit > 0 && len(filtered) > itemLimit {
			filtered = filtered[:itemLimit]
		}
		skipped := 0
		for _, seed := range filtered {
			detail, err := fetcher.LoadOrFetch("item-"+crawler.Slugify(seed.NameZh), seed.DetailURL)
			if err != nil {
				fmt.Printf("[skip] item %s: %v\n", seed.NameZh, err)
				skipped++
				continue
			}
			payload := crawler.NormalizeItemDetailPage(detail, seed)
			if opts.dryRun {
				fmt.Printf("[dry-run] item %s: category=%s changes=%d\n", seed.NameZh, payload.Category, len(payload.Generations))
			} else {
				if _, err := crawler.UpsertItemDetail(db, payload); err != nil {
					return err
				}
				fmt.Printf("[updated] item %s: category=%s changes=%d\n", seed.NameZh, payload.Category, len(payload.Generations))
			}
			totals["items"]++
		}
		if skipped > 0 {
			fmt.Printf("[warn] Skipped %d items due to fetch errors.\n", skipped)
		}
	}

	fmt.Printf("Catalog finished. moves=%d abilities=%d items=%d dryRun=%v\n",
		totals["moves"], totals["abilities"], totals["items"], opts.dryRun)
	return nil
}

func execPokemon(db *sql.DB, fetcher *crawler.PageFetcher, opts commonOpts, pf pokemonFilterOpts) error {
	seeds, err := selectedPokemonSeeds(fetcher, pf)
	if err != nil {
		return err
	}
	updated := 0
	for _, seed := range seeds {
		page, err := fetcher.LoadOrFetch(crawler.PokemonCacheKey(seed.DexNumber), seed.DetailURL)
		if err != nil {
			fmt.Printf("[skip] pokemon #%04d %s: %v\n", seed.DexNumber, seed.NameZh, err)
			continue
		}
		payload := crawler.NormalizePokemonDetailPage(page, seed)
		if opts.dryRun {
			fmt.Printf("[dry-run] pokemon #%04d %s: types=%s/%s abilities=%v forms=%d\n",
				seed.DexNumber, seed.NameZh, payload.PrimaryType, payload.SecondaryType, payload.Abilities, len(payload.Forms))
			continue
		}
		if _, err := crawler.UpsertPokemonDetail(db, payload); err != nil {
			return err
		}
		updated++
		fmt.Printf("[updated] pokemon #%04d %s\n", seed.DexNumber, seed.NameZh)
	}
	fmt.Printf("Pokemon finished. matched=%d updated=%d dryRun=%v\n", len(seeds), updated, opts.dryRun)
	if !opts.dryRun {
		return execFormItems(db, fetcher, opts, "summary")
	}
	return nil
}

func execEvolution(db *sql.DB, fetcher *crawler.PageFetcher, opts commonOpts, pf pokemonFilterOpts) error {
	rows, err := selectFilteredPokemon(db, pf)
	if err != nil {
		return err
	}
	updated, totalSteps, skipped := 0, 0, 0
	for idx, row := range rows {
		page, err := fetcher.LoadOrFetch(crawler.PokemonCacheKey(row.DexNumber), row.PokemonSourceURL())
		if err != nil {
			skipped++
			continue
		}
		steps := crawler.ParseEvolutionChain(page.HTML, row.NameZh)
		if len(steps) == 0 {
			skipped++
			continue
		}
		if opts.dryRun {
			fmt.Printf("[%d/%d] dry-run #%04d %s: %d steps\n", idx+1, len(rows), row.DexNumber, row.NameZh, len(steps))
			for _, st := range steps {
				fmt.Printf("  %s -> %s (%s)\n", st.FromName, st.ToName, st.Method)
			}
			continue
		}
		cnt, err := crawler.UpsertEvolutionChains(db, row.ID, steps)
		if err != nil {
			return err
		}
		totalSteps += cnt
		updated++
		fmt.Printf("[%d/%d] #%04d %s: %d steps\n", idx+1, len(rows), row.DexNumber, row.NameZh, cnt)
	}
	fmt.Printf("Evolution finished. matched=%d updated=%d steps=%d skipped=%d dryRun=%v\n",
		len(rows), updated, totalSteps, skipped, opts.dryRun)

	formStats, err := crawler.GenerateFormChangeChains(db, opts.dryRun)
	if err != nil {
		return err
	}
	fmt.Printf("Form changes: %v\n", formStats)
	return nil
}

func execFormItems(db *sql.DB, fetcher *crawler.PageFetcher, opts commonOpts, output string) error {
	bindings := crawler.ExtractAllFormItemBindings(fetcher, opts.rawDir)
	allBindings, _, err := crawler.CollectFormItemBindings(db, bindings, true)
	if err != nil {
		return err
	}
	switch output {
	case "json":
		fmt.Println(crawler.BindingsToJSON(allBindings))
	case "sql":
		fmt.Println(crawler.BindingsToSQL(allBindings))
	}
	res, err := crawler.ApplyFormItemBindings(db, bindings, opts.dryRun, true)
	if err != nil {
		return err
	}
	fmt.Printf("Form items finished. bindings=%d derived=%d matched=%d updated=%d unchanged=%d missingItems=%d missingForms=%d dryRun=%v\n",
		res.Bindings, res.Derived, res.Matched, res.Updated, res.Unchanged, len(res.MissingItems), len(res.MissingForms), res.DryRun)
	return nil
}

func execLearnsets(db *sql.DB, fetcher *crawler.PageFetcher, opts commonOpts, pf pokemonFilterOpts) error {
	seeds, err := selectedPokemonSeeds(fetcher, pf)
	if err != nil {
		return err
	}
	genFilter := parseGenFilter(pf.generations)
	updated, entries, skipped, errCount := 0, 0, 0, 0
	for idx, seed := range seeds {
		var pokemonID int64
		rowErr := db.QueryRow("SELECT id FROM pokemon WHERE id = ? OR name_zh = ? LIMIT 1", seed.DexNumber, seed.NameZh).Scan(&pokemonID)
		if rowErr != nil && !opts.dryRun {
			detail, fetchErr := fetcher.LoadOrFetch(crawler.PokemonCacheKey(seed.DexNumber), seed.DetailURL)
			if fetchErr != nil {
				skipped++
				continue
			}
			pokemonID, err = crawler.UpsertPokemonDetail(db, crawler.NormalizePokemonDetailPage(detail, seed))
			if err != nil {
				return err
			}
		}

		gens := genFilter
		if len(gens) == 0 {
			set := map[int]bool{99: true}
			for _, g := range seed.Generations {
				set[g] = true
			}
			if len(seed.Generations) == 0 {
				set[9] = true
			}
			for g := range set {
				gens = append(gens, g)
			}
			sort.Ints(gens)
		}

		for _, gen := range gens {
			u := crawler.BuildLearnsetPageURL(seed.NameZh, gen)
			if u == "" {
				continue
			}
			page, fetchErr := fetcher.LoadOrFetch(crawler.LearnsetCacheKey(seed.DexNumber, gen), u)
			if errors.Is(fetchErr, crawler.ErrPageNotFound) {
				skipped++
				continue
			}
			if fetchErr != nil {
				fmt.Printf("[%d/%d] ERROR #%04d %s gen%d: %v\n", idx+1, len(seeds), seed.DexNumber, seed.NameZh, gen, fetchErr)
				errCount++
				continue
			}
			formLearnsets := crawler.ParseLearnsetPage(page, gen)
			totalMoves := 0
			for _, m := range formLearnsets {
				totalMoves += len(m)
			}
			if totalMoves == 0 {
				skipped++
				continue
			}
			if opts.dryRun {
				fmt.Printf("[%d/%d] dry-run #%04d %s gen%d: %d moves\n", idx+1, len(seeds), seed.DexNumber, seed.NameZh, gen, totalMoves)
				continue
			}
			ins, err := crawler.UpsertPokemonMoves(db, pokemonID, gen, formLearnsets)
			if err != nil {
				return err
			}
			entries += ins
			updated++
			fmt.Printf("[%d/%d] #%04d %s gen%d: %d moves\n", idx+1, len(seeds), seed.DexNumber, seed.NameZh, gen, ins)
		}
	}
	fmt.Printf("Learnsets finished. updated=%d entries=%d skipped=%d errors=%d dryRun=%v\n",
		updated, entries, skipped, errCount, opts.dryRun)
	if !opts.dryRun {
		backfillIncompleteMoves(db, fetcher)
	}
	return nil
}

// backfillIncompleteMoves fills in type/category/description for stub moves inserted by EnsureMove.
func backfillIncompleteMoves(db *sql.DB, fetcher *crawler.PageFetcher) {
	rows, err := db.Query(`
		SELECT name_zh FROM moves
		WHERE (type_name IS NULL OR category IS NULL)
		  AND name_zh NOT LIKE '极巨%'
		  AND name_zh NOT LIKE '超极巨%'
		ORDER BY id
	`)
	if err != nil {
		return
	}
	var names []string
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil && name != "" {
			names = append(names, name)
		}
	}
	rows.Close()
	if len(names) == 0 {
		return
	}
	fmt.Printf("Backfilling %d incomplete moves from detail pages...\n", len(names))
	filled := 0
	for _, nameZh := range names {
		u := crawler.BuildMovePageURL(nameZh)
		page, fetchErr := fetcher.LoadOrFetch("move-"+crawler.Slugify(nameZh), u)
		if fetchErr != nil {
			fmt.Printf("[backfill skip] move %s: %v\n", nameZh, fetchErr)
			continue
		}
		payload := crawler.NormalizeMoveDetailPage(page, crawler.MoveSeed{
			NameZh:    nameZh,
			DetailURL: u,
		})
		if _, err := crawler.UpsertMoveDetail(db, payload); err != nil {
			fmt.Printf("[backfill err] move %s: %v\n", nameZh, err)
			continue
		}
		filled++
	}
	fmt.Printf("Backfilled %d/%d incomplete moves.\n", filled, len(names))
}

func execChampions(db *sql.DB, fetcher *crawler.PageFetcher, opts commonOpts) error {
	seasonsPage, err := fetcher.LoadOrFetch("champions-seasons", crawler.ChampionsSeasonsURL)
	if err != nil {
		return err
	}
	regsPage, err := fetcher.LoadOrFetch("champions-regulations", crawler.ChampionsRegulationsURL)
	if err != nil {
		return err
	}
	itemsPage, err := fetcher.LoadOrFetch("champions-items", crawler.ChampionsItemsURL)
	if err != nil {
		return err
	}
	payload := crawler.NormalizeChampionsPages(seasonsPage, regsPage, itemsPage)
	if opts.dryRun {
		for _, s := range payload.Seasons {
			fmt.Printf("[dry-run] champions season %s: regulation=%s period=%s\n", s.SeasonCode, s.RegulationCode, s.PeriodText)
		}
		for _, r := range payload.Regulations {
			fmt.Printf("[dry-run] champions regulation %s: pokemon=%d period=%s\n", r.RegulationCode, len(r.Pokemon), r.PeriodText)
		}
		return nil
	}
	summary, err := crawler.UpsertChampionsData(db, payload)
	if err != nil {
		return err
	}
	fmt.Printf("[updated] champions: %v\n", summary)
	return nil
}

func execFieldEffects(db *sql.DB, fetcher *crawler.PageFetcher, opts commonOpts, kindFilter string, names []string) error {
	kindMap := map[string]int{
		"weather": crawler.KindWeather, "terrain": crawler.KindTerrain,
		"status": crawler.KindStatus, "side": crawler.KindSide, "field": crawler.KindField,
	}
	nameSet := toStringSet(names)
	var seeds []crawler.FieldEffectSeed
	for _, s := range crawler.AllFieldEffectSeeds {
		if kindFilter != "" && s.Kind != kindMap[kindFilter] {
			continue
		}
		if len(nameSet) > 0 && !nameSet[s.NameZh] {
			continue
		}
		seeds = append(seeds, s)
	}

	updated, errCount := 0, 0
	for idx, seed := range seeds {
		u := crawler.BuildFieldEffectPageURL(seed)
		key := fmt.Sprintf("field-effect-%d-%s", seed.Kind, crawler.Slugify(seed.NameZh))
		page, err := fetcher.LoadOrFetch(key, u)
		if err != nil {
			fmt.Printf("[%d/%d] SKIP %d/%s: %v\n", idx+1, len(seeds), seed.Kind, seed.NameZh, err)
			errCount++
			continue
		}
		payload := crawler.NormalizeFieldEffectDetailPage(page, seed)
		if opts.dryRun {
			fmt.Printf("[%d/%d] dry-run %d/%s: desc=%d chars changes=%d\n",
				idx+1, len(seeds), seed.Kind, seed.NameZh, len([]rune(payload.Description)), len(payload.Generations))
			continue
		}
		if _, err := crawler.UpsertFieldEffectDetail(db, payload); err != nil {
			return err
		}
		updated++
		fmt.Printf("[%d/%d] updated %d/%s\n", idx+1, len(seeds), seed.Kind, seed.NameZh)
	}
	fmt.Printf("Field effects finished. total=%d updated=%d errors=%d dryRun=%v\n",
		len(seeds), updated, errCount, opts.dryRun)
	return nil
}

type usageFormatStat struct {
	Format       string `json:"format"`
	PokemonCount int    `json:"pokemonCount"`
	DetailOK     int    `json:"detailOk"`
	DetailErrors int    `json:"detailErrors"`
}

type usageRunSummary struct {
	SeasonID   int64             `json:"seasonId"`
	SeasonCode string            `json:"seasonCode"`
	Formats    []string          `json:"formats"`
	Results    []usageFormatStat `json:"results"`
}

func parseUsageFormats(raw string) []string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" || raw == "all" {
		return []string{"single", "double"}
	}
	seen := make(map[string]bool)
	var out []string
	for _, part := range strings.Split(raw, ",") {
		f := strings.TrimSpace(part)
		switch f {
		case "all":
			for _, x := range []string{"single", "double"} {
				if !seen[x] {
					seen[x] = true
					out = append(out, x)
				}
			}
		case "single", "double", "tournament":
			if !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		}
	}
	return out
}

func execUsage(db *sql.DB, opts commonOpts, season, battleFormat, eventID string, limit int, intervalSec float64, pokemon []string) (*usageRunSummary, error) {
	var (
		seasonID   int64
		seasonCode string
		err        error
	)
	trimmedSeason := strings.TrimSpace(season)
	if trimmedSeason == "" || strings.EqualFold(trimmedSeason, "latest") {
		seasonID, seasonCode, err = crawler.ResolveLatestChampionsSeason(db, time.Now())
		if err != nil {
			return nil, err
		}
	} else {
		seasonCode = trimmedSeason
		if err := db.QueryRow("SELECT id FROM champions_seasons WHERE season_code = ?", seasonCode).Scan(&seasonID); err != nil {
			return nil, fmt.Errorf("season %q not found in champions_seasons (run 'champions' subcommand first)", seasonCode)
		}
	}

	formats := parseUsageFormats(battleFormat)
	if len(formats) == 0 {
		return nil, fmt.Errorf("invalid battle format %q (expected single, double, all, or tournament)", battleFormat)
	}

	// Share one PokechamdbFetcher across all formats in this run so each pokemon/<slug>.json
	// snapshot is refreshed at most once even when crawling both single and double.
	pcdb := crawler.NewPokechamdbFetcher(
		filepath.Join(opts.rawDir, "pokechamdb"),
		opts.refreshRaw,
		time.Duration(intervalSec*float64(time.Second)),
	)

	summary := &usageRunSummary{
		SeasonID:   seasonID,
		SeasonCode: seasonCode,
		Formats:    formats,
		Results:    make([]usageFormatStat, 0, len(formats)),
	}

	for _, fmtName := range formats {
		fmt.Printf("Season: %s (id=%d), format=%s\n", seasonCode, seasonID, fmtName)

		listPage, err := pcdb.FetchUsageList(seasonCode, fmtName, eventID)
		if err != nil {
			return summary, fmt.Errorf("fetch usage list (season=%s format=%s): %w", seasonCode, fmtName, err)
		}
		entries := crawler.ParseUsageList(listPage.HTML)
		if len(entries) == 0 {
			fmt.Printf("[warn] No Pokemon found in usage ranking snapshot (season=%s format=%s).\n", seasonCode, fmtName)
			summary.Results = append(summary.Results, usageFormatStat{Format: fmtName})
			continue
		}
		jaToSlug := make(map[string]string, len(entries))
		for _, e := range entries {
			if e.NameJa != "" {
				jaToSlug[e.NameJa] = e.Slug
			}
		}

		if len(pokemon) > 0 {
			filterSet := toStringSet(pokemon)
			var filtered []crawler.UsagePokemonEntry
			for _, e := range entries {
				if filterSet[e.Slug] || filterSet[e.NameZh] {
					filtered = append(filtered, e)
				}
			}
			entries = filtered
		}
		if limit > 0 && len(entries) > limit {
			entries = entries[:limit]
		}

		var slugToID map[string]int64
		if opts.dryRun {
			for _, e := range entries {
				fmt.Printf("  [dry-run] #%d %s (slug=%s)\n", e.Rank, e.NameZh, e.Slug)
			}
		} else {
			slugToID, err = crawler.UpsertUsagePokemon(db, seasonID, fmtName, eventID, entries, listPage.FetchedAt)
			if err != nil {
				return summary, err
			}
			fmt.Printf("Wrote %d usage_pokemon records.\n", len(slugToID))
		}

		detailOK, detailErr := 0, 0
		for idx, entry := range entries {
			detailPage, err := pcdb.FetchPokemonDetail(entry.Slug, seasonCode, fmtName, eventID)
			if err != nil {
				fmt.Printf("  [%d/%d] ERROR %s: %v\n", idx+1, len(entries), entry.Slug, err)
				detailErr++
				continue
			}
			detail := crawler.ParseUsageDetail(detailPage.HTML, entry.Slug, seasonCode, fmtName, jaToSlug)
			if detail.NameZh == "" {
				detail.NameZh = entry.NameZh
			}
			if opts.dryRun {
				fmt.Printf("  [%d/%d] dry-run %s: moves=%d items=%d abilities=%d natures=%d partners=%d evs=%d\n",
					idx+1, len(entries), entry.Slug, len(detail.Moves), len(detail.Items),
					len(detail.Abilities), len(detail.Natures), len(detail.Partners), len(detail.EvSpreads))
			} else {
				uid := slugToID[entry.Slug]
				if uid == 0 {
					continue
				}
				stats, err := crawler.UpsertUsageDetail(db, uid, detail)
				if err != nil {
					return summary, err
				}
				fmt.Printf("  [%d/%d] %s: %v\n", idx+1, len(entries), entry.Slug, stats)
			}
			detailOK++
		}

		fmt.Printf("Usage crawl finished. season=%s format=%s pokemon=%d details=%d errors=%d dryRun=%v\n",
			seasonCode, fmtName, len(entries), detailOK, detailErr, opts.dryRun)
		summary.Results = append(summary.Results, usageFormatStat{
			Format:       fmtName,
			PokemonCount: len(entries),
			DetailOK:     detailOK,
			DetailErrors: detailErr,
		})
	}

	if !opts.dryRun {
		relinkStats, err := crawler.RelinkUsageRecords(db)
		if err != nil {
			return summary, err
		}
		fmt.Printf("Relinked usage IDs: %v\n", relinkStats)
	}
	return summary, nil
}

// --- Helpers ---

func selectedPokemonSeeds(fetcher *crawler.PageFetcher, pf pokemonFilterOpts) ([]crawler.PokemonSeed, error) {
	page, err := fetcher.LoadOrFetch("pokemon-list-simple", crawler.PokemonListURL)
	if err != nil {
		return nil, err
	}
	seeds := crawler.ParsePokemonListPage(page.HTML)
	nameSet := toStringSet(pf.pokemon)
	var out []crawler.PokemonSeed
	for _, s := range seeds {
		if pf.startDex > 0 && s.DexNumber < pf.startDex {
			continue
		}
		if pf.endDex > 0 && s.DexNumber > pf.endDex {
			continue
		}
		if len(nameSet) > 0 && !nameSet[s.NameZh] && !nameSet[crawler.PokemonCacheKey(s.DexNumber)] {
			continue
		}
		out = append(out, s)
	}
	if pf.limit > 0 && len(out) > pf.limit {
		out = out[:pf.limit]
	}
	return out, nil
}

func selectFilteredPokemon(db *sql.DB, pf pokemonFilterOpts) ([]crawler.PokemonRow, error) {
	var startPtr, endPtr, limitPtr *int
	if pf.startDex > 0 {
		v := pf.startDex
		startPtr = &v
	}
	if pf.endDex > 0 {
		v := pf.endDex
		endPtr = &v
	}
	if pf.limit > 0 {
		v := pf.limit
		limitPtr = &v
	}
	return crawler.SelectPokemon(db, startPtr, endPtr, limitPtr, pf.pokemon)
}

func parseGenFilter(raw string) []int {
	var out []int
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if n, err := strconv.Atoi(part); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

func toStringSet(items []string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, s := range items {
		set[s] = true
	}
	return set
}

func inNumberRange(num *int, startNum, endNum int) bool {
	if startNum == 0 && endNum == 0 {
		return true
	}
	if num == nil || *num == 0 {
		return false
	}
	if startNum > 0 && *num < startNum {
		return false
	}
	if endNum > 0 && *num > endNum {
		return false
	}
	return true
}
