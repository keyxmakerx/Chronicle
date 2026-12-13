package crafting

import (
	"context"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// PageDropsView is the Drops panel on one creature's or NPC's page: its own
// list (nil when it has none), the other drop lists it can copy or also drop
// from, and what the editor picks from. UsedIn names, per item, the recipes
// that ask for it, so the Director sees where a drop goes in crafting.
type PageDropsView struct {
	Page   Named                  `json:"page"`
	Drop   *DropView              `json:"drop"`
	Others []DropView             `json:"others"`
	Items  []MaterialItem         `json:"items"`
	UsedIn map[string][]string    `json:"usedIn"`
	Stats  []systems.CraftingStat `json:"stats"`
	Tiers  []string               `json:"tiers"`
	Dice   string                 `json:"dice"`
	// Test is what a study's editor picks from.
	Test StudyTest `json:"test"`
	// Truncated says the item list was cut short.
	Truncated bool `json:"truncated,omitempty"`
}

// maxUsedIn caps the recipe names listed under one drop line.
const maxUsedIn = 3

// PageDrops reads the Drops panel for one page. Drop lists are the
// Director's alone, as on the Spoils tab.
func (s *service) PageDrops(ctx context.Context, campaignID, pageID string, v Viewer) (*PageDropsView, error) {
	if err := directorOnly(v); err != nil {
		return nil, err
	}
	if err := s.spoilsReady(); err != nil {
		return nil, err
	}
	page, err := s.projects.Pages.Page(ctx, campaignID, strings.TrimSpace(pageID))
	if err != nil {
		return nil, errInternal(err)
	}
	if page == nil {
		return nil, errNotFound("page not found")
	}
	rules, _ := s.systemRules(ctx, campaignID)
	out := &PageDropsView{Page: Named{ID: page.ID, Name: page.Name}, Others: []DropView{}, UsedIn: map[string][]string{},
		Stats: rules.Characteristics, Tiers: TierLabels(rules.Tiers), Dice: rules.Dice}
	if out.Stats == nil {
		out.Stats = []systems.CraftingStat{}
	}
	cat, err := s.Catalog(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	out.Items, out.Truncated = cat.Items, cat.Truncated
	out.Test = studyTest(rules, cat.Skills)
	drops, err := s.projects.Spoils.ListDrops(ctx, campaignID, maxDropLists)
	if err != nil {
		return nil, errInternal(err)
	}
	for _, d := range drops {
		if d.PageID == page.ID {
			out.Drop = s.dropView(ctx, campaignID, d, page)
			continue
		}
		p, err := s.projects.Pages.Page(ctx, campaignID, d.PageID)
		if err != nil {
			return nil, errInternal(err)
		}
		if p != nil {
			out.Others = append(out.Others, *s.dropView(ctx, campaignID, d, p))
		}
	}
	sort.SliceStable(out.Others, func(i, j int) bool { return strings.ToLower(out.Others[i].Page) < strings.ToLower(out.Others[j].Page) })
	if out.UsedIn, err = s.recipesUsing(ctx, campaignID, out); err != nil {
		return nil, err
	}
	return out, nil
}

// recipesUsing names the recipes that ask for each item this page drops, its
// "also" page's included, by the item or by one of its kinds.
func (s *service) recipesUsing(ctx context.Context, campaignID string, pv *PageDropsView) (map[string][]string, error) {
	out := map[string][]string{}
	if pv.Drop == nil {
		return out, nil
	}
	want := map[string]bool{}
	for _, l := range pv.Drop.Lines {
		want[l.ItemID] = true
	}
	for _, o := range pv.Others {
		if o.PageID == pv.Drop.Also {
			for _, l := range o.Lines {
				want[l.ItemID] = true
			}
		}
	}
	tags := map[string][]string{}
	for _, it := range pv.Items {
		tags[it.ID] = it.Tags
	}
	recipes, err := s.repo.ListRecipes(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	for id := range want {
		for _, r := range recipes {
			if len(out[id]) >= maxUsedIn {
				break
			}
			if _, ok := useOf(r, id, tags[id]); ok {
				out[id] = append(out[id], r.Name)
			}
		}
	}
	return out, nil
}
