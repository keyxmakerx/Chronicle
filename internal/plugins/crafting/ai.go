package crafting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// AIRecipe is a recipe as the AI connection writes it, by ids: the
// connection resolves the AI's names first. Method is a template key that
// lays the steps over the materials, as the editor's template picker does;
// "" keeps a stored recipe's steps (each still pointing at the same
// material) and gives a new one none. Rules, when set, is the whole list of
// "When… then…" rules, merged by MergeAIRules so a new or changed rule
// waits as a draft; nil keeps the stored ones. Looks and colours are the
// Director's, so an AI save keeps them.
type AIRecipe struct {
	// ID is the recipe to change; "" makes a new one.
	ID           string
	Name         string
	Method       string
	Materials    []Material
	Result       Result
	Goal         int
	Stat         string
	Prerequisite string
	Source       string
	Cost         Cost
	Who          string
	Known        []string
	Rules        json.RawMessage
	// RollDeck, when set, is the deck id the project roll draws from instead
	// of rolling dice, "" for dice; nil keeps what is stored. The id must be
	// one of the campaign's decks (checked as the editor's save checks it).
	RollDeck *string
	// SetEnchant says the AI wrote the recipe's enchanting: Enchant then
	// replaces it, nil turning it off. Unset keeps what is stored.
	SetEnchant bool
	Enchant    *Enchant
}

// aiEnchant checks the enchanting an AI wrote against the recipe's
// materials. Unlike the editor's CleanExtras, which quietly fixes a value,
// it refuses one, so the review says what is wrong.
func aiEnchant(e *Enchant, materials int) (*Enchant, error) {
	if e == nil {
		return nil, nil
	}
	name, ok := plainEnchantName(e.Name)
	if !ok {
		return nil, errInvalid(fmt.Sprintf("enchant: the enchantment needs a name of up to %d characters", maxEnchantName))
	}
	if e.Line < 0 || e.Line >= materials {
		return nil, errInvalid(fmt.Sprintf("enchant: line %d is not one of the recipe's %d materials (they count from 1)", e.Line+1, materials))
	}
	slots := e.Slots
	if slots == 0 {
		slots = 3
	}
	if slots < 1 || slots > maxSlots {
		return nil, errInvalid(fmt.Sprintf("enchant: an item holds 1 to %d enchantments", maxSlots))
	}
	return &Enchant{Line: e.Line, Name: name, Slots: slots}, nil
}

// plainEnchantName is the name trimmed, refused when empty or too long.
func plainEnchantName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && len([]rune(s)) <= maxEnchantName
}

// SaveAIRecipe checks a recipe an AI wrote and, unless check is set, saves
// it. A new recipe arrives as a draft, so players never see it until a
// Director reads it in the editor and approves it; changing a recipe keeps
// it approved or not. check runs every check a save runs, the name included,
// so the AI review's plan and the save refuse the same things.
func (s *service) SaveAIRecipe(ctx context.Context, campaignID string, v Viewer, in AIRecipe, check bool) (*Recipe, error) {
	if err := directorOnly(v); err != nil {
		return nil, err
	}
	var stored *Recipe
	if in.ID != "" {
		r, err := s.load(ctx, campaignID, in.ID)
		if err != nil {
			return nil, err
		}
		stored = r
	}
	ri := RecipeInput{Name: in.Name, Materials: in.Materials, Result: in.Result, Goal: in.Goal, Stat: in.Stat,
		Prerequisite: in.Prerequisite, Source: in.Source, Cost: in.Cost, Who: in.Who, Known: in.Known}
	if stored != nil {
		ri.Template, ri.Bench, ri.Colors, ri.Version = stored.Template, stored.Bench, stored.Colors, stored.Version
		ri.RollDeck = stored.RollDeck
		ri.Steps = KeepStepMaterials(stored.Materials, stored.Steps, ri.Materials)
	}
	if in.RollDeck != nil {
		ri.RollDeck = *in.RollDeck
	}
	if in.Method != "" {
		tags, err := s.repo.ListTags(ctx, campaignID)
		if err != nil {
			return nil, errInternal(err)
		}
		var ok bool
		if ri, ok = LayTemplate(ri, in.Method, tags); !ok {
			return nil, errInvalid(fmt.Sprintf("there is no method %q", in.Method))
		}
	}
	f, err := s.facts(ctx, campaignID, ri, stored)
	if err != nil {
		return nil, err
	}
	r, err := cleanRecipe(ri, f)
	if err != nil {
		return nil, err
	}
	var enchant *Enchant
	if in.SetEnchant {
		if enchant, err = aiEnchant(in.Enchant, len(r.Materials)); err != nil {
			return nil, err
		}
	}
	var rules *RulesChange
	if in.Rules != nil {
		var was []Rule
		if stored != nil {
			was = stored.Rules
		}
		rc, err := MergeAIRules(was, in.Rules)
		if err != nil {
			return nil, err
		}
		rules = &rc
	}
	if check {
		return nil, s.nameFree(ctx, campaignID, in.ID, r.Name)
	}
	if stored == nil {
		r.ID, r.Draft = s.newID(), true
		r.Rules, r.Looks = []Rule{}, map[string]*Look{}
		if rules != nil {
			r.Rules = rules.Rules
		}
		if err := s.repo.CreateRecipe(ctx, campaignID, v.UserID, r); err != nil {
			if errors.Is(err, errDuplicate) {
				return nil, errNameTaken("recipe")
			}
			return nil, errInternal(err)
		}
		made, err := s.load(ctx, campaignID, r.ID)
		if err != nil || enchant == nil {
			return made, err
		}
		// A new recipe is stored without extras, so its enchanting is the
		// extras' own write, as the editor's Extras tab saves it.
		x := made.Extras
		x.Enchant = enchant
		if ok, err := s.repo.UpdateRules(ctx, campaignID, made.ID, made.Rules, made.Looks, x, made.Version); err != nil {
			return nil, errInternal(err)
		} else if !ok {
			return nil, errConflict()
		}
		return s.load(ctx, campaignID, made.ID)
	}
	r.ID = stored.ID
	r.Extras = FollowMaterials(stored.Extras, stored.Materials, r.Materials)
	if in.SetEnchant {
		r.Extras.Enchant = enchant
	}
	ok, err := s.repo.UpdateRecipe(ctx, campaignID, v.UserID, r, stored.Version)
	if err != nil {
		if errors.Is(err, errDuplicate) {
			return nil, errNameTaken("recipe")
		}
		return nil, errInternal(err)
	}
	if !ok {
		return nil, errConflict()
	}
	// The rules have their own write, as in the editor; it expects the
	// version the recipe's write just made, so an edit in between is a
	// conflict rather than lost.
	if rules != nil {
		ok, err := s.repo.UpdateRules(ctx, campaignID, stored.ID, rules.Rules, stored.Looks, r.Extras, stored.Version+1)
		if err != nil {
			return nil, errInternal(err)
		}
		if !ok {
			return nil, errConflict()
		}
	}
	return s.load(ctx, campaignID, stored.ID)
}

// nameFree refuses a name another recipe already has, ignoring case as the
// table's unique key does.
func (s *service) nameFree(ctx context.Context, campaignID, id, name string) error {
	all, err := s.repo.ListRecipes(ctx, campaignID)
	if err != nil {
		return errInternal(err)
	}
	for _, r := range all {
		if r.ID != id && strings.EqualFold(r.Name, name) {
			return errNameTaken("recipe")
		}
	}
	return nil
}

// CheckDrops runs SaveDrops' checks without saving.
func (s *service) CheckDrops(ctx context.Context, campaignID, pageID string, v Viewer, in DropInput) error {
	if err := directorOnly(v); err != nil {
		return err
	}
	if err := s.spoilsReady(); err != nil {
		return err
	}
	page, err := s.projects.Pages.Page(ctx, campaignID, strings.TrimSpace(pageID))
	if err != nil {
		return errInternal(err)
	}
	if page == nil {
		return errNotFound("page not found")
	}
	rules, _ := s.systemRules(ctx, campaignID)
	_, err = s.cleanDrops(ctx, campaignID, page.ID, in, rules)
	return err
}

// LayTemplate lays a template's steps over a recipe, as the editor's
// applyTemplate does: each step that wants a material takes the first one
// whose tags fit, or adds an "any" line for it. tags are each item's
// crafting tags. ok is false for a template the library doesn't have.
func LayTemplate(in RecipeInput, key string, tags map[string][]string) (RecipeInput, bool) {
	var t *Template
	for i := range Templates {
		if Templates[i].Key == key {
			t = &Templates[i]
		}
	}
	if t == nil {
		return in, false
	}
	out := in
	out.Materials = append([]Material{}, in.Materials...)
	out.Steps = make([]Step, 0, len(t.Steps))
	for _, ts := range t.Steps {
		s := Step{T: ts.T, To: ts.To, Turns: ts.Turns, Secs: ts.Secs, N: ts.N}
		if len(ts.Want) > 0 {
			idx := -1
			for i, m := range out.Materials {
				if materialFits(m, ts.Want, tags) {
					idx = i
					break
				}
			}
			if idx < 0 {
				out.Materials = append(out.Materials, Material{Tag: ts.Want[0], Qty: 1})
				idx = len(out.Materials) - 1
			}
			s.Material = &idx
		}
		out.Steps = append(out.Steps, s)
	}
	out.Template, out.Bench = t.Key, t.Bench
	return out, true
}

// materialFits reports whether a material carries one of the wanted tags:
// an "any" line its own tag, an item the tags it has.
func materialFits(m Material, want []string, tags map[string][]string) bool {
	have := tags[m.ItemID]
	if m.Tag != "" {
		have = []string{m.Tag}
	}
	for _, h := range have {
		if oneOfStr(want, h) {
			return true
		}
	}
	return false
}

// KeepStepMaterials points each step at the same material in a recipe's new
// list of materials: the same item, or the same "any" tag. A step whose
// material is gone loses it, and the editor asks for one.
func KeepStepMaterials(old []Material, steps []Step, materials []Material) []Step {
	out := make([]Step, len(steps))
	for i, s := range steps {
		out[i] = s
		out[i].Material = nil
		if s.Material == nil || *s.Material < 0 || *s.Material >= len(old) {
			continue
		}
		was := old[*s.Material]
		for j, m := range materials {
			if (was.ItemID != "" && m.ItemID == was.ItemID) || (was.Tag != "" && m.Tag == was.Tag) {
				n := j
				out[i].Material = &n
				break
			}
		}
	}
	return out
}
