package service

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/fakedplains/pokemon-localdex/internal/store"
	"golang.org/x/text/unicode/norm"
)

// ── Upstream Form-Item Source Contract ──

type FormItemBindingInput struct {
	PokemonNameZh string
	FormNameZh    string
	ItemNameZh    string
	FormType      string
	Source        string
}

type FormItemSource interface {
	FetchFormItemBindings(ctx context.Context) ([]FormItemBindingInput, error)
}

// ── Persistence Contract ──

type FormItemSyncRepo interface {
	WithTx(ctx context.Context, fn func(tx FormItemSyncRepo) error) error
	ListAllPokemonForResolve(ctx context.Context) ([]store.PokemonModel, error)
	ListAllPokemonFormsWithMeta(ctx context.Context) ([]store.PokemonFormModel, error)
	ListAllItemsForResolve(ctx context.Context) ([]store.ItemModel, error)
	UpdatePokemonFormRequiredItem(ctx context.Context, formID, itemID int) error
}

type storeFormItemSyncRepo struct{ *store.Store }

func (r *storeFormItemSyncRepo) WithTx(ctx context.Context, fn func(tx FormItemSyncRepo) error) error {
	return r.Store.WithTx(ctx, func(tx *store.Store) error {
		return fn(&storeFormItemSyncRepo{Store: tx})
	})
}

type FormItemSyncRequest struct {
	IncludeDerived *bool `json:"includeDerived,omitempty"` // default true
	DryRun         bool  `json:"dryRun,omitempty"`
}

type FormItemSyncSummary struct {
	DryRun       bool     `json:"dryRun,omitempty"`
	Bindings     int      `json:"bindings"`
	Derived      int      `json:"derived"`
	Matched      int      `json:"matched"`
	Updated      int      `json:"updated"`
	Unchanged    int      `json:"unchanged"`
	MissingItems []string `json:"missingItems,omitempty"`
	MissingForms []string `json:"missingForms,omitempty"`
}

var megaNoRequiredItemSet = map[string]bool{
	"烈空坐|超级烈空坐": true,
}

// FormItemSyncService binds required held items (Mega Stones, Primal Orbs, Plates, etc.)
// onto pokemon_forms.required_item_id independently.
type FormItemSyncService struct {
	repo   FormItemSyncRepo
	source FormItemSource
	logf   func(format string, args ...any)
}

func NewFormItemSync(st *store.Store, source FormItemSource) *FormItemSyncService {
	return NewFormItemSyncWithRepo(&storeFormItemSyncRepo{Store: st}, source)
}

func NewFormItemSyncWithRepo(repo FormItemSyncRepo, source FormItemSource) *FormItemSyncService {
	return &FormItemSyncService{
		repo:   repo,
		source: source,
		logf:   log.Printf,
	}
}

// Sync derives Mega/Primal bindings from pokemon_forms, merges wiki bindings, and updates
// pokemon_forms.required_item_id for all matched rows.
func (s *FormItemSyncService) Sync(ctx context.Context, req FormItemSyncRequest) (*FormItemSyncSummary, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("form item sync repository is required")
	}
	includeDerived := req.IncludeDerived == nil || *req.IncludeDerived

	pokes, err := s.repo.ListAllPokemonForResolve(ctx)
	if err != nil {
		return nil, fmt.Errorf("list pokemon: %w", err)
	}
	forms, err := s.repo.ListAllPokemonFormsWithMeta(ctx)
	if err != nil {
		return nil, fmt.Errorf("list pokemon_forms: %w", err)
	}
	items, err := s.repo.ListAllItemsForResolve(ctx)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}

	pokeNameByID := make(map[int]string, len(pokes))
	for _, p := range pokes {
		pokeNameByID[p.ID] = p.NameZh
	}
	itemIDByKey := make(map[string]int, len(items))
	for _, it := range items {
		itemIDByKey[normalizeSyncKey(it.NameZh)] = it.ID
	}

	formByKey := make(map[string]store.PokemonFormModel, len(forms)*2)
	var allBindings []FormItemBindingInput
	derivedCount := 0

	for _, f := range forms {
		pName, ok := pokeNameByID[f.PokemonID]
		if !ok {
			continue
		}
		k1 := normalizeSyncKey(pName) + "|" + normalizeSyncKey(f.NameZh)
		if _, exists := formByKey[k1]; !exists {
			formByKey[k1] = f
		}
		disp := derefStr(f.DisplayNameZh)
		if disp != "" {
			k2 := normalizeSyncKey(pName) + "|" + normalizeSyncKey(disp)
			if _, exists := formByKey[k2]; !exists {
				formByKey[k2] = f
			}
		}

		if includeDerived && f.IsDefault == 0 {
			label := disp
			if label == "" {
				label = f.NameZh
			}
			if itemName := deriveFormRequiredItemName(pName, label, f.FormType, f.FormCategory); itemName != "" {
				allBindings = append(allBindings, FormItemBindingInput{
					PokemonNameZh: pName,
					FormNameZh:    label,
					ItemNameZh:    itemName,
					FormType:      f.FormType,
					Source:        "database:pokemon_forms",
				})
				derivedCount++
			}
		}
	}

	if s.source != nil {
		wikiBindings, err := s.source.FetchFormItemBindings(ctx)
		if err != nil {
			return nil, fmt.Errorf("fetch wiki form-item bindings: %w", err)
		}
		allBindings = append(allBindings, wikiBindings...)
	}

	// Deduplicate bindings by normalized (pokemon, form, item).
	seen := make(map[string]bool, len(allBindings))
	deduped := make([]FormItemBindingInput, 0, len(allBindings))
	for _, b := range allBindings {
		k := normalizeSyncKey(b.PokemonNameZh) + "|" + normalizeSyncKey(b.FormNameZh) + "|" + normalizeSyncKey(b.ItemNameZh)
		if seen[k] {
			continue
		}
		seen[k] = true
		deduped = append(deduped, b)
	}

	summary := &FormItemSyncSummary{
		DryRun:   req.DryRun,
		Bindings: len(deduped),
		Derived:  derivedCount,
	}

	type pendingUpdate struct {
		formID int
		itemID int
	}
	var updates []pendingUpdate

	for _, b := range deduped {
		itemID, ok := itemIDByKey[normalizeSyncKey(b.ItemNameZh)]
		if !ok {
			summary.MissingItems = append(summary.MissingItems, fmt.Sprintf("%s -> %s (%s)", b.PokemonNameZh, b.FormNameZh, b.ItemNameZh))
			continue
		}
		fk := normalizeSyncKey(b.PokemonNameZh) + "|" + normalizeSyncKey(b.FormNameZh)
		form, ok := formByKey[fk]
		if !ok {
			summary.MissingForms = append(summary.MissingForms, fmt.Sprintf("%s -> %s (%s)", b.PokemonNameZh, b.FormNameZh, b.ItemNameZh))
			continue
		}
		summary.Matched++
		if form.RequiredItemID != nil && *form.RequiredItemID == itemID {
			summary.Unchanged++
			continue
		}
		updates = append(updates, pendingUpdate{formID: form.ID, itemID: itemID})
	}

	if !req.DryRun && len(updates) > 0 {
		if err := s.repo.WithTx(ctx, func(tx FormItemSyncRepo) error {
			for _, u := range updates {
				if err := tx.UpdatePokemonFormRequiredItem(ctx, u.formID, u.itemID); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return summary, fmt.Errorf("persist form required_item_id updates: %w", err)
		}
	}
	summary.Updated = len(updates)

	s.logf("[FORM-ITEM-SYNC] bindings=%d matched=%d updated=%d unchanged=%d missingItems=%d missingForms=%d dryRun=%v",
		summary.Bindings, summary.Matched, summary.Updated, summary.Unchanged, len(summary.MissingItems), len(summary.MissingForms), req.DryRun)
	return summary, nil
}

func deriveFormRequiredItemName(pokeName, formName, formType, formCat string) string {
	if megaNoRequiredItemSet[pokeName+"|"+formName] {
		return ""
	}
	normType := strings.ToLower(norm.NFKC.String(formType))
	normCat := strings.ToLower(norm.NFKC.String(formCat))
	normForm := norm.NFKC.String(formName)

	isMega := normCat == "mega" || strings.Contains(normType, "mega") || strings.HasPrefix(normForm, "超级")
	if isMega {
		suffix := ""
		switch {
		case strings.HasSuffix(normType, "-x") || strings.HasSuffix(normForm, "X"):
			suffix = "Ｘ"
		case strings.HasSuffix(normType, "-y") || strings.HasSuffix(normForm, "Y"):
			suffix = "Ｙ"
		case strings.HasSuffix(normType, "-z") || strings.HasSuffix(normForm, "Z"):
			suffix = "Ｚ"
		}
		return pokeName + "进化石" + suffix
	}

	isPrimal := normType == "primal" || strings.HasPrefix(normForm, "原始")
	if isPrimal && pokeName == "盖欧卡" {
		return "靛蓝色宝珠"
	}
	if isPrimal && pokeName == "固拉多" {
		return "朱红色宝珠"
	}
	return ""
}
