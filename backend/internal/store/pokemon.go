package store

import (
	"context"
	"errors"
	"strconv"

	"gorm.io/gorm"
)

// ── GORM Table Models: Pokemon & Forms ──

type PokemonModel struct {
	ID                   int      `gorm:"column:id;primaryKey"`
	NameZh               string   `gorm:"column:name_zh"`
	NameJa               *string  `gorm:"column:name_ja"`
	NameEn               *string  `gorm:"column:name_en"`
	Category             *string  `gorm:"column:category"`
	HeightM              *float64 `gorm:"column:height_m"`
	WeightKg             *float64 `gorm:"column:weight_kg"`
	IntroducedGeneration *int     `gorm:"column:introduced_generation"`
	SourceURL            *string  `gorm:"column:source_url"`
	SourceTitle          *string  `gorm:"column:source_title"`
	SourceFetchedAt      *string  `gorm:"column:source_fetched_at"`
}

func (PokemonModel) TableName() string { return "pokemon" }

type PokemonFormModel struct {
	ID                   int      `gorm:"column:id;primaryKey"`
	PokemonID            int      `gorm:"column:pokemon_id"`
	FormType             string   `gorm:"column:form_type"`
	FormCategory         string   `gorm:"column:form_category"`
	NameZh               string   `gorm:"column:name_zh"`
	DisplayNameZh        *string  `gorm:"column:display_name_zh"`
	NameEn               *string  `gorm:"column:name_en"`
	IsDefault            int      `gorm:"column:is_default"`
	SortOrder            int      `gorm:"column:sort_order"`
	RequiredItemID       *int     `gorm:"column:required_item_id"`
	Category             *string  `gorm:"column:category"`
	HeightM              *float64 `gorm:"column:height_m"`
	WeightKg             *float64 `gorm:"column:weight_kg"`
	IntroducedGeneration *int     `gorm:"column:introduced_generation"`
}

func (PokemonFormModel) TableName() string { return "pokemon_forms" }

type PokemonFormStatModel struct {
	ID              int    `gorm:"column:id;primaryKey"`
	FormID          int    `gorm:"column:form_id"`
	Generation      int    `gorm:"column:generation"`
	GameVersionCode string `gorm:"column:game_version_code"`
	HP              int    `gorm:"column:hp"`
	Atk             int    `gorm:"column:atk"`
	Def             int    `gorm:"column:def"`
	SpA             int    `gorm:"column:spa"`
	SpD             int    `gorm:"column:spd"`
	Spe             int    `gorm:"column:spe"`
}

func (PokemonFormStatModel) TableName() string { return "pokemon_form_stats" }

type PokemonFormTypeModel struct {
	ID              int    `gorm:"column:id;primaryKey"`
	FormID          int    `gorm:"column:form_id"`
	TypeName        string `gorm:"column:type_name"`
	Slot            int    `gorm:"column:slot"`
	Generation      int    `gorm:"column:generation"`
	GameVersionCode string `gorm:"column:game_version_code"`
}

func (PokemonFormTypeModel) TableName() string { return "pokemon_form_types" }

type PokemonFormAbilityModel struct {
	ID              int    `gorm:"column:id;primaryKey"`
	FormID          int    `gorm:"column:form_id"`
	AbilityID       *int   `gorm:"column:ability_id"`
	AbilityNameZh   string `gorm:"column:ability_name_zh"`
	Slot            int    `gorm:"column:slot"`
	IsHidden        int    `gorm:"column:is_hidden"`
	Generation      int    `gorm:"column:generation"`
	GameVersionCode string `gorm:"column:game_version_code"`
}

func (PokemonFormAbilityModel) TableName() string { return "pokemon_form_abilities" }

type PokemonFormImageModel struct {
	ID        int     `gorm:"column:id;primaryKey"`
	FormID    int     `gorm:"column:form_id"`
	ImageKind string  `gorm:"column:image_kind"`
	URL       string  `gorm:"column:url"`
	Alt       *string `gorm:"column:alt"`
}

func (PokemonFormImageModel) TableName() string { return "pokemon_form_images" }

type PokemonQueryFilter struct {
	Query      string
	Generation *int
	OrderDesc  bool
	Limit      *int
	Offset     int
}

func applyPokemonFilter(tx *gorm.DB, f PokemonQueryFilter) *gorm.DB {
	if f.Query != "" {
		v := likeContains(f.Query)
		tx = tx.Where(`(name_zh LIKE ? ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR CAST(id AS TEXT) LIKE ? ESCAPE '\')`, v, v, v, v)
	}
	if f.Generation != nil && *f.Generation > 0 {
		tx = tx.Where("introduced_generation = ?", *f.Generation)
	}
	return tx
}

// ── Single-Table Queries: pokemon ──

func (s *Store) FindPokemonIdentity(ctx context.Context, idOrName string) (*PokemonModel, error) {
	db := s.gdb.WithContext(ctx)
	if numID, err := strconv.Atoi(idOrName); err == nil && numID > 0 {
		var p PokemonModel
		err := db.Select("id", "name_zh").Where("id = ?", numID).First(&p).Error
		if err == nil {
			return &p, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	var p PokemonModel
	err := db.Select("id", "name_zh").Where("name_zh = ?", idOrName).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) FindPokemonByIDOrName(ctx context.Context, idOrName string) (*PokemonModel, error) {
	db := s.gdb.WithContext(ctx)

	if numID, err := strconv.Atoi(idOrName); err == nil && numID > 0 {
		var p PokemonModel
		err := db.Where("id = ?", numID).First(&p).Error
		if err == nil {
			return &p, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}

	var p PokemonModel
	err := db.Where("name_zh = ?", idOrName).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *Store) ListPokemonByFilter(ctx context.Context, filter PokemonQueryFilter) ([]PokemonModel, error) {
	orderClause := "id ASC"
	if filter.OrderDesc {
		orderClause = "id DESC"
	}
	tx := applyPokemonFilter(
		s.gdb.WithContext(ctx).Model(&PokemonModel{}).
			Select("id", "name_zh", "name_ja", "name_en", "introduced_generation"),
		filter,
	).Order(orderClause)
	if filter.Limit != nil && *filter.Limit > 0 {
		tx = tx.Limit(*filter.Limit + 1)
		if filter.Offset > 0 {
			tx = tx.Offset(filter.Offset)
		}
	}
	var rows []PokemonModel
	if err := tx.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Store) PositionPokemonByID(ctx context.Context, id int, filter PokemonQueryFilter) (*int, error) {
	return s.positionByID(ctx, &PokemonModel{}, id, func(tx *gorm.DB) *gorm.DB {
		return applyPokemonFilter(tx, filter)
	})
}

func (s *Store) SearchPokemon(ctx context.Context, query string, limit int) ([]PokemonModel, error) {
	v := likeContains(query)
	var rows []PokemonModel
	err := s.gdb.WithContext(ctx).
		Select("id", "name_zh", "name_en").
		Where(`name_zh LIKE ? ESCAPE '\' OR LOWER(name_en) LIKE LOWER(?) ESCAPE '\' OR name_ja LIKE ? ESCAPE '\' OR CAST(id AS TEXT) LIKE ? ESCAPE '\'`, v, v, v, v).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (s *Store) ListAllPokemonForResolve(ctx context.Context) ([]PokemonModel, error) {
	var rows []PokemonModel
	err := s.gdb.WithContext(ctx).Select("id", "name_zh", "name_ja", "name_en").Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) ListAllPokemonFormsForResolve(ctx context.Context) ([]PokemonFormModel, error) {
	var rows []PokemonFormModel
	err := s.gdb.WithContext(ctx).
		Select("id", "pokemon_id", "form_type", "name_zh", "display_name_zh", "name_en", "is_default").
		Order("id ASC").
		Find(&rows).Error
	return rows, err
}

func (s *Store) FindPokemonByIDs(ctx context.Context, pokemonIDs []int) ([]PokemonModel, error) {
	ids := uniqueInts(pokemonIDs)
	out := make([]PokemonModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []PokemonModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "name_zh", "name_ja", "name_en", "introduced_generation").
			Where("id IN ?", chunk).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) FindPokemonNameEnByID(ctx context.Context, id int) (string, error) {
	var p PokemonModel
	err := s.gdb.WithContext(ctx).Select("name_en").Where("id = ?", id).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if p.NameEn == nil {
		return "", nil
	}
	return *p.NameEn, nil
}

func (s *Store) FindPokemonNameEnByNameZh(ctx context.Context, nameZh string) (string, error) {
	var p PokemonModel
	err := s.gdb.WithContext(ctx).Select("name_en").Where("name_zh = ?", nameZh).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if p.NameEn == nil {
		return "", nil
	}
	return *p.NameEn, nil
}

// ── Single-Table Queries: pokemon_forms ──

func (s *Store) ListFormsByPokemonID(ctx context.Context, pokemonID int, defaultFirst bool) ([]PokemonFormModel, error) {
	order := "sort_order ASC, id ASC"
	if defaultFirst {
		order = "is_default DESC, sort_order ASC, id ASC"
	}
	var rows []PokemonFormModel
	err := s.gdb.WithContext(ctx).
		Where("pokemon_id = ?", pokemonID).
		Order(order).
		Find(&rows).Error
	return rows, err
}

func (s *Store) ListFormsByPokemonIDs(ctx context.Context, pokemonIDs []int) ([]PokemonFormModel, error) {
	ids := uniqueInts(pokemonIDs)
	out := make([]PokemonFormModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []PokemonFormModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "pokemon_id", "form_type", "form_category", "name_zh", "display_name_zh", "name_en", "is_default", "sort_order", "required_item_id").
			Where("pokemon_id IN ?", chunk).
			Order("pokemon_id ASC, sort_order ASC, id ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) FindFormsByIDs(ctx context.Context, formIDs []int) ([]PokemonFormModel, error) {
	ids := uniqueInts(formIDs)
	out := make([]PokemonFormModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []PokemonFormModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "pokemon_id", "form_type", "form_category", "name_zh", "display_name_zh", "name_en", "is_default", "sort_order", "required_item_id").
			Where("id IN ?", chunk).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) FindDefaultFormsByPokemonIDs(ctx context.Context, pokemonIDs []int) ([]PokemonFormModel, error) {
	ids := uniqueInts(pokemonIDs)
	out := make([]PokemonFormModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []PokemonFormModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "pokemon_id", "form_type", "name_zh", "display_name_zh", "name_en", "is_default", "required_item_id").
			Where("pokemon_id IN ? AND is_default = 1", chunk).
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) FindDefaultTypeFormsByPokemonIDs(ctx context.Context, pokemonIDs []int) ([]PokemonFormModel, error) {
	ids := uniqueInts(pokemonIDs)
	out := make([]PokemonFormModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []PokemonFormModel
		if err := s.gdb.WithContext(ctx).
			Select("id", "pokemon_id").
			Where("pokemon_id IN ? AND form_type = ?", chunk, "default").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}

func (s *Store) FindFormNameEnByID(ctx context.Context, formID int) (string, error) {
	var f PokemonFormModel
	err := s.gdb.WithContext(ctx).Select("name_en").Where("id = ?", formID).First(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if f.NameEn == nil {
		return "", nil
	}
	return *f.NameEn, nil
}

func (s *Store) FindDefaultFormNameEnByPokemonID(ctx context.Context, pokemonID int) (string, error) {
	var f PokemonFormModel
	err := s.gdb.WithContext(ctx).Select("name_en").Where("pokemon_id = ? AND is_default = 1", pokemonID).First(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if f.NameEn == nil {
		return "", nil
	}
	return *f.NameEn, nil
}

func (s *Store) FindFormNameEnByNameZh(ctx context.Context, nameZh string) (string, error) {
	var f PokemonFormModel
	err := s.gdb.WithContext(ctx).Select("name_en").Where("name_zh = ? OR display_name_zh = ?", nameZh, nameZh).First(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if f.NameEn == nil {
		return "", nil
	}
	return *f.NameEn, nil
}

// ── Single-Table Queries: pokemon_form_stats / types / abilities / images ──

const (
	championsGeneration = 99
	championsVersion    = "CHAMP"
)

// formSnapshotTier ranks a (generation, game_version_code) snapshot under either:
//   - mainline-first (preferChampions=false): latest mainline (ver=="" && gen<99) > fallback highest gen;
//   - champions-first (preferChampions=true): Champions override (gen==99) > latest mainline > fallback.
func formSnapshotTier(gen int, ver string, preferChampions bool) int {
	if preferChampions && gen == championsGeneration {
		return 2
	}
	if ver == "" && gen < championsGeneration {
		return 1
	}
	return 0
}

func championsVersionRank(ver string) int {
	switch ver {
	case championsVersion:
		return 2
	case "":
		return 1
	default:
		return 0
	}
}

func isBetterFormSnapshot(g int, v string, curG int, curV string, preferChampions bool) bool {
	tier := formSnapshotTier(g, v, preferChampions)
	curTier := formSnapshotTier(curG, curV, preferChampions)
	if tier != curTier {
		return tier > curTier
	}
	if g != curG {
		return g > curG
	}
	// Within gen=99 Champions overrides, prefer explicit CHAMP > "" > lexicographic order.
	if preferChampions && g == championsGeneration {
		vRank := championsVersionRank(v)
		curRank := championsVersionRank(curV)
		if vRank != curRank {
			return vRank > curRank
		}
	}
	return v < curV
}

func filterFormRows[T any](
	rows []T,
	formIDOf func(T) int,
	genOf func(T) int,
	verOf func(T) string,
	preferChampions bool,
) []T {
	type bestKey struct {
		gen int
		ver string
	}
	best := make(map[int]bestKey)
	for _, r := range rows {
		fid := formIDOf(r)
		g := genOf(r)
		v := verOf(r)
		cur, exists := best[fid]
		if !exists || isBetterFormSnapshot(g, v, cur.gen, cur.ver, preferChampions) {
			best[fid] = bestKey{gen: g, ver: v}
		}
	}
	out := make([]T, 0, len(best))
	for _, r := range rows {
		b := best[formIDOf(r)]
		if genOf(r) == b.gen && verOf(r) == b.ver {
			out = append(out, r)
		}
	}
	return out
}

// filterLatestFormRows retains, for each form_id, all rows belonging to its latest
// mainline snapshot (game_version_code == "" && generation < 99, max generation).
// Falls back to the form's highest generation snapshot overall if no mainline row exists.
func filterLatestFormRows[T any](
	rows []T,
	formIDOf func(T) int,
	genOf func(T) int,
	verOf func(T) string,
) []T {
	return filterFormRows(rows, formIDOf, genOf, verOf, false)
}

// filterChampionsFormRows retains, for each form_id, all rows belonging to its Champions
// (generation == 99) override when present, otherwise falling back to its latest mainline
// snapshot and finally to its highest generation snapshot overall.
func filterChampionsFormRows[T any](
	rows []T,
	formIDOf func(T) int,
	genOf func(T) int,
	verOf func(T) string,
) []T {
	return filterFormRows(rows, formIDOf, genOf, verOf, true)
}

func (s *Store) ListFormStatsByFormIDs(ctx context.Context, formIDs []int, currentOnly bool) ([]PokemonFormStatModel, error) {
	ids := uniqueInts(formIDs)
	out := make([]PokemonFormStatModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []PokemonFormStatModel
		if err := s.gdb.WithContext(ctx).
			Where("form_id IN ?", chunk).
			Order("form_id ASC, generation ASC, game_version_code ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	if currentOnly {
		return filterLatestFormRows(
			out,
			func(r PokemonFormStatModel) int { return r.FormID },
			func(r PokemonFormStatModel) int { return r.Generation },
			func(r PokemonFormStatModel) string { return r.GameVersionCode },
		), nil
	}
	return out, nil
}

// ListChampionsFormStatsByFormIDs returns each form's Champions (gen=99) stat override
// when present, otherwise falling back to its latest mainline stat snapshot.
func (s *Store) ListChampionsFormStatsByFormIDs(ctx context.Context, formIDs []int) ([]PokemonFormStatModel, error) {
	rows, err := s.ListFormStatsByFormIDs(ctx, formIDs, false)
	if err != nil {
		return nil, err
	}
	return filterChampionsFormRows(
		rows,
		func(r PokemonFormStatModel) int { return r.FormID },
		func(r PokemonFormStatModel) int { return r.Generation },
		func(r PokemonFormStatModel) string { return r.GameVersionCode },
	), nil
}

func (s *Store) ListFormTypesByFormIDs(ctx context.Context, formIDs []int, currentOnly bool) ([]PokemonFormTypeModel, error) {
	ids := uniqueInts(formIDs)
	out := make([]PokemonFormTypeModel, 0, len(ids)*2)
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []PokemonFormTypeModel
		if err := s.gdb.WithContext(ctx).
			Where("form_id IN ?", chunk).
			Order("form_id ASC, generation ASC, game_version_code ASC, slot ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	if currentOnly {
		return filterLatestFormRows(
			out,
			func(r PokemonFormTypeModel) int { return r.FormID },
			func(r PokemonFormTypeModel) int { return r.Generation },
			func(r PokemonFormTypeModel) string { return r.GameVersionCode },
		), nil
	}
	return out, nil
}

func (s *Store) FindFormIDsByTypes(ctx context.Context, types []string) ([]int, error) {
	if len(types) == 0 {
		return nil, nil
	}
	// Do not restrict initial candidates to mainline rows: forms that only have Champions
	// (gen=99) or version-scoped rows must reach filterLatestFormRows so fallback semantics match.
	var candidateIDs []int
	if err := s.gdb.WithContext(ctx).
		Model(&PokemonFormTypeModel{}).
		Distinct("form_id").
		Where("type_name IN ?", types).
		Pluck("form_id", &candidateIDs).Error; err != nil {
		return nil, err
	}
	if len(candidateIDs) == 0 {
		return nil, nil
	}

	// Verify each candidate still has one of the requested types in its effective snapshot
	// (latest mainline, or highest gen fallback when no mainline row exists; excludes superseded
	// historical types like Clefable Gen 1-5 Normal -> Gen 6+ Fairy and mainline-shadowed gen=99 rows).
	currentRows, err := s.ListFormTypesByFormIDs(ctx, candidateIDs, true)
	if err != nil {
		return nil, err
	}
	typeSet := make(map[string]bool, len(types))
	for _, t := range types {
		typeSet[t] = true
	}
	seen := make(map[int]bool, len(candidateIDs))
	ids := make([]int, 0, len(candidateIDs))
	for _, r := range currentRows {
		if typeSet[r.TypeName] && !seen[r.FormID] {
			seen[r.FormID] = true
			ids = append(ids, r.FormID)
		}
	}
	return ids, nil
}

func (s *Store) ListFormAbilitiesByFormIDs(ctx context.Context, formIDs []int, currentOnly bool) ([]PokemonFormAbilityModel, error) {
	ids := uniqueInts(formIDs)
	out := make([]PokemonFormAbilityModel, 0, len(ids)*2)
	for _, chunk := range chunkInts(ids, inChunkSize) {
		var rows []PokemonFormAbilityModel
		if err := s.gdb.WithContext(ctx).
			Where("form_id IN ?", chunk).
			Order("form_id ASC, generation ASC, game_version_code ASC, slot ASC").
			Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	if currentOnly {
		return filterLatestFormRows(
			out,
			func(r PokemonFormAbilityModel) int { return r.FormID },
			func(r PokemonFormAbilityModel) int { return r.Generation },
			func(r PokemonFormAbilityModel) string { return r.GameVersionCode },
		), nil
	}
	return out, nil
}

// ListChampionsFormAbilitiesByFormIDs returns each form's Champions (gen=99) ability override
// when present, otherwise falling back to its latest mainline ability snapshot.
func (s *Store) ListChampionsFormAbilitiesByFormIDs(ctx context.Context, formIDs []int) ([]PokemonFormAbilityModel, error) {
	rows, err := s.ListFormAbilitiesByFormIDs(ctx, formIDs, false)
	if err != nil {
		return nil, err
	}
	return filterChampionsFormRows(
		rows,
		func(r PokemonFormAbilityModel) int { return r.FormID },
		func(r PokemonFormAbilityModel) int { return r.Generation },
		func(r PokemonFormAbilityModel) string { return r.GameVersionCode },
	), nil
}

func (s *Store) ListFormAbilitiesByAbilityID(ctx context.Context, abilityID int) ([]PokemonFormAbilityModel, error) {
	// Include gen=99 / version-scoped candidates so forms lacking mainline ability rows
	// (e.g. Legends: Z-A Megas gaining abilities in Champions) match filterLatestFormRows fallback.
	var candidateIDs []int
	if err := s.gdb.WithContext(ctx).
		Model(&PokemonFormAbilityModel{}).
		Distinct("form_id").
		Where("ability_id = ?", abilityID).
		Pluck("form_id", &candidateIDs).Error; err != nil {
		return nil, err
	}
	if len(candidateIDs) == 0 {
		return nil, nil
	}

	// Retain only forms where abilityID belongs to the effective snapshot selected by
	// filterLatestFormRows (excludes superseded historical abilities like Gengar Levitate).
	currentRows, err := s.ListFormAbilitiesByFormIDs(ctx, candidateIDs, true)
	if err != nil {
		return nil, err
	}
	rows := make([]PokemonFormAbilityModel, 0, len(candidateIDs))
	for _, r := range currentRows {
		if r.AbilityID != nil && *r.AbilityID == abilityID {
			rows = append(rows, r)
		}
	}
	return rows, nil
}

func (s *Store) ListFormImagesByFormIDs(ctx context.Context, formIDs []int, imageKind string) ([]PokemonFormImageModel, error) {
	ids := uniqueInts(formIDs)
	out := make([]PokemonFormImageModel, 0, len(ids))
	for _, chunk := range chunkInts(ids, inChunkSize) {
		tx := s.gdb.WithContext(ctx).
			Select("form_id", "image_kind", "url", "alt").
			Where("form_id IN ?", chunk)
		if imageKind != "" {
			tx = tx.Where("image_kind = ?", imageKind)
		}
		var rows []PokemonFormImageModel
		if err := tx.Find(&rows).Error; err != nil {
			return nil, err
		}
		out = append(out, rows...)
	}
	return out, nil
}
