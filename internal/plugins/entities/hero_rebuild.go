package entities

import (
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// "Open in the builder": the hero creator opened on a player's own hero.
//
// The creator starts from the hero's picks. On save it asks HeroBuildAPI what
// its picks change, then sends that through the fields door like any other
// player write, so the door alone decides what may be written: which keys an
// owner may change, the Director's times, ask-first entries and the bell.
// Nothing here writes.

// heroRebuild is the viewer's own hero the creator may open, with its page
// type. Anyone else's hero, or a page that isn't a character, is not there;
// a hero whose picks are shut now is refused with the way to ask.
func (h *Handler) heroRebuild(c *echo.Context, cc *campaigns.CampaignContext, id string) (*Entity, *EntityType, error) {
	ctx := c.Request().Context()
	user := auth.GetUserID(c)
	if h.charLists == nil || user == "" || len(id) > 36 {
		return nil, nil, apperror.NewNotFound("character not found")
	}
	e, err := h.service.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if e.CampaignID != cc.Campaign.ID || e.OwnerUserID == nil || *e.OwnerUserID != user {
		return nil, nil, apperror.NewNotFound("character not found")
	}
	ids, err := h.charLists.CharacterTypeIDs(ctx, cc.Campaign.ID)
	if err != nil {
		return nil, nil, err
	}
	if !slices.Contains(ids, e.EntityTypeID) {
		return nil, nil, apperror.NewNotFound("character not found")
	}
	if h.heroChanges != nil {
		lock, err := h.heroChanges.Lock(ctx, e)
		if err != nil {
			return nil, nil, err
		}
		if lock.Ruled && !lock.Open {
			return nil, nil, apperror.NewForbidden("Your hero's picks are set for now. You can ask your Director for more time on your hero's page.")
		}
	}
	et, err := h.service.GetEntityTypeByID(ctx, e.EntityTypeID)
	if err != nil {
		return nil, nil, err
	}
	return e, et, nil
}

// heroRebuildPreload is what the creator starts from: the hero's picks and
// its "About your hero" boxes, GM-only fields left out.
type heroRebuildPreload struct {
	Name  string              `json:"name"`
	Picks map[string]HeroPick `json:"picks"`
	About map[string]string   `json:"about,omitempty"`
	// Held is what its lists hold by grant kind, and Scores its
	// characteristics, so the creator shows them as picked.
	Held   map[string][]string `json:"held,omitempty"`
	Scores map[string]int      `json:"scores,omitempty"`
	// Seen marks the hero as it is now (heroSeen).
	Seen string `json:"seen,omitempty"`
	// Kept is what a step of several holds that its list doesn't offer, which a
	// save leaves on the hero, and Fixed the grant kinds (abilities) whose list
	// only the Director's team may change on a hero already made.
	Kept  map[string][]string `json:"kept,omitempty"`
	Fixed []string            `json:"fixed,omitempty"`
	// Image is the hero's own picture, which the class picture gives way to.
	Image string `json:"image,omitempty"`
}

// rebuildHeroPage renders the creator on the viewer's own hero
// (GET /campaigns/:id/characters/new?hero=<id>).
func (h *Handler) rebuildHeroPage(c *echo.Context, cc *campaigns.CampaignContext, id string) error {
	e, et, err := h.heroRebuild(c, cc, id)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	plan, err := h.heroPlan(c, cc)
	if err != nil {
		return err
	}
	types, err := h.service.GetEntityTypes(ctx, cc.Campaign.ID)
	if err != nil {
		return err
	}
	hidden := heroHiddenKeys(e, types, cc.CanAuthorDmOnly())
	picks, _ := practiceCopyFields(plan, e.FieldsData, hidden)
	pre := heroRebuildPreload{Name: e.Name, Picks: picks, About: map[string]string{},
		Held: heroHeld(plan, e.FieldsData, hidden), Scores: heroScoresNow(plan, e.FieldsData, hidden), Seen: heroSeen(plan, et, e, hidden)}
	for i := range plan.Steps {
		st := &plan.Steps[i]
		if v, _ := e.FieldsData[st.FieldKey].(string); st.Multi && !hidden[st.FieldKey] {
			if names := notOfferedNames(st, v); len(names) > 0 {
				if pre.Kept == nil {
					pre.Kept = map[string][]string{}
				}
				pre.Kept[st.FieldKey] = names
			}
		}
	}
	pre.Fixed = fixedKinds(plan, e, rebuildFields(e, et))
	if e.ImagePath != nil && *e.ImagePath != "" {
		pre.Image = layouts.MediaURL(ctx, *e.ImagePath)
	}
	for _, f := range heroAbout(et) {
		if v, ok := e.FieldsData[f.Key].(string); ok && v != "" && !hidden[f.Key] {
			pre.About[f.Key] = v
		}
	}
	raw, err := json.Marshal(pre)
	if err != nil {
		return apperror.NewInternal(err)
	}
	base := "/campaigns/" + cc.Campaign.ID + "/entities/" + e.ID
	return middleware.Render(c, http.StatusOK, HeroCreatorPage(cc, HeroCreatorView{
		TypeName:   et.Name,
		ForSelf:    true,
		CSRFToken:  middleware.GetCSRFToken(c),
		TermsURL:   h.termsURLIf(ctx, cc.Campaign.ID, "/campaigns/"+cc.Campaign.ID+"/characters/new/terms"),
		Look:       heroLookFrom(c.QueryParam("look")),
		Preload:    string(raw),
		BuildURL:   base + "/hero-build",
		FillURL:    base + "/hero-fill",
		FieldsURL:  base + "/fields",
		HeroURL:    base,
		PreviewURL: "/campaigns/" + cc.Campaign.ID + "/characters/new/preview?hero=" + e.ID,
	}))
}

// HeroBuildAPI answers what the creator's picks would change on the viewer's
// own hero, as a fields patch for the fields door, and names the fields the
// door would refuse so the creator can say which it left as they were.
//
// Route: POST /campaigns/:id/entities/:eid/hero-build
func (h *Handler) HeroBuildAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req HeroRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	e, et, err := h.heroRebuild(c, cc, c.Param("eid"))
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	plan, err := h.heroPlan(c, cc)
	if err != nil {
		return err
	}
	types, err := h.service.GetEntityTypes(ctx, cc.Campaign.ID)
	if err != nil {
		return err
	}
	hidden := heroHiddenKeys(e, types, cc.CanAuthorDmOnly())
	// Someone else changed these parts since the creator opened: say so and
	// change nothing, unless the player has already said to go on.
	if req.Seen != "" && !req.Anyway && req.Seen != heroSeen(plan, et, e, hidden) {
		return c.JSON(http.StatusOK, map[string]any{"changed": true})
	}
	fields, asks, err := buildHeroFields(plan, req.Picks)
	if err != nil {
		return err
	}
	if err := addHeroNumbers(plan, req, fields); err != nil {
		return err
	}
	dropStartingSums(plan, e.FieldsData, fields)
	about, err := heroAboutValues(heroAbout(et), req.About)
	if err != nil {
		return err
	}
	for k, v := range about {
		fields[k] = v
	}
	if err := addHeroGrants(plan, req.Picks, req.GrantPicks, fields); err != nil {
		return err
	}
	typeFields := rebuildFields(e, et)
	patch, left := rebuildPatch(plan, req, e, fields, asks, typeFields, hidden)
	left = withoutUntouchedSums(plan, e.FieldsData, hidden, fields, left)
	fill, unclear := missingAfter(plan, e.FieldsData, patch, asks, typeFields, hidden, h.pastStart(c, cc))
	left = slices.DeleteFunc(left, func(k string) bool { _, ok := fill[k]; return ok })
	sort.Strings(left)
	labels := map[string]string{}
	for _, f := range typeFields {
		if slices.Contains(left, f.Key) && f.Label != "" {
			labels[f.Key] = f.Label
		}
	}
	for _, st := range plan.Steps {
		if k := st.FieldKey + heroOptionsSuffix; slices.Contains(left, k) {
			labels[k] = st.Label + " choices"
		}
	}
	for f, kind := range heroGrantFields(plan) {
		if slices.Contains(left, f) {
			labels[f] = kind + "s"
			if stem, ok := strings.CutSuffix(kind, "y"); ok {
				labels[f] = stem + "ies"
			}
		}
	}
	lv, _ := propNumber(e.FieldsData["level"])
	return c.JSON(http.StatusOK, map[string]any{"patch": patch, "left": left, "labels": labels, "fill": len(fill) > 0,
		"empty": stillEmpty(plan, e.FieldsData, patch, fill, typeFields, hidden), "pastStart": lv > 1, "levelUnclear": unclear})
}

// rebuildPatch is what saving the built hero writes, and the keys the fields
// door would refuse its player, which are left as they were. fields is settled
// to the hero on the way.
func rebuildPatch(plan *HeroPlan, req HeroRequest, e *Entity, fields map[string]any, asks []HeroAsk, typeFields []FieldDefinition, hidden map[string]bool) (patch map[string]any, left []string) {
	had := takeOffHero(plan, e.FieldsData, req.Dropped)
	whole := settleRebuild(plan, req, e.FieldsData, fields, asks, typeFields, hidden)
	patch = heroBuildPatch(had, fields, hidden, whole)
	// A list that only lost names has nothing built to change it.
	for f := range heroGrantFields(plan) {
		if _, ok := patch[f]; !ok && !hidden[f] && !sameFieldValue(e.FieldsData[f], had[f]) {
			patch[f] = had[f]
		}
	}
	for _, st := range plan.Steps {
		for _, k := range []string{st.FieldKey, st.FieldKey + heroOptionsSuffix} {
			if _, ok := patch[k]; !ok && !hidden[k] && !sameFieldValue(e.FieldsData[k], had[k]) {
				patch[k] = had[k]
			}
		}
	}

	left = []string{}
	for k := range ownerFieldVerdicts(e, patch, typeFields, builderPicksFrom(plan), false) {
		delete(patch, k)
		left = append(left, k)
	}
	// A current amount follows its maximum only when the maximum is written.
	for _, f := range typeFields {
		if f.Play == nil || f.Play.MaxField == "" || isBlankField(e.FieldsData[f.Key]) {
			continue
		}
		if _, ok := patch[f.Play.MaxField]; !ok {
			delete(patch, f.Key)
			left = slices.DeleteFunc(left, func(k string) bool { return k == f.Key })
		}
	}
	return patch, left
}

// withoutUntouchedSums drops from left the worked-out figures the player's
// changes didn't move, and halves of another figure: naming those would read
// as something they had tried to change.
func withoutUntouchedSums(plan *HeroPlan, had map[string]any, hidden map[string]bool, built map[string]any, left []string) []string {
	if plan.Numbers == nil {
		return left
	}
	picks, _ := practiceCopyFields(plan, had, hidden)
	before := map[string]any{}
	if err := addHeroNumbers(plan, HeroRequest{Picks: picks}, before); err != nil {
		before = map[string]any{}
	}
	for _, s := range plan.Numbers.Sums {
		for _, f := range s.Fields {
			if was, ok := before[f]; s.Half || ok && sameFieldValue(was, built[f]) {
				left = slices.DeleteFunc(left, func(k string) bool { return k == f })
			}
		}
	}
	return left
}

// rebuildFields is the fields the hero's page has: its category's and its own.
func rebuildFields(e *Entity, et *EntityType) []FieldDefinition {
	out := append([]FieldDefinition{}, et.Fields...)
	if e.FieldOverrides != nil {
		out = append(out, e.FieldOverrides.Added...)
	}
	return out
}

// fixedKinds are the grant kinds whose list the hero's player can't write.
func fixedKinds(plan *HeroPlan, e *Entity, typeFields []FieldDefinition) []string {
	var out []string
	for f, kind := range heroGrantFields(plan) {
		if len(ownerFieldVerdicts(e, map[string]any{f: "[]"}, typeFields, builderPicksFrom(plan), false)) > 0 {
			out = append(out, kind)
		}
	}
	sort.Strings(out)
	return out
}

// settleRebuild fits what the creator built to a hero that is already being
// played, in place: amounts that move in play stay as they stand, entries the
// creator couldn't show stay on the hero, and a trait taken off goes. Ask-first
// picks go in by name, for the door to turn into requests. It returns the keys
// whose list is the whole of the hero's, not names to add to it.
func settleRebuild(plan *HeroPlan, req HeroRequest, had, built map[string]any, asks []HeroAsk, typeFields []FieldDefinition, hidden map[string]bool) map[string]bool {
	for _, f := range typeFields {
		keepAmount(f, had, built)
	}
	whole := map[string]bool{}
	shown, _ := practiceCopyFields(plan, had, hidden)
	asked := map[string]string{}
	for _, a := range asks {
		asked[a.FieldKey] = a.EntryName
	}
	for i := range plan.Steps {
		st := &plan.Steps[i]
		k := st.FieldKey
		was, _ := had[k].(string)
		if name, ok := asked[k]; ok {
			built[k] = name
			// What the hero already holds is no request, and the names beside
			// it were not taken off.
			if st.Multi && holdsName(heroMultiNames(was), name) {
				built[k] = strings.Join(heroMultiNames(req.Picks[k].Name), ", ")
			} else {
				continue
			}
		}
		now, ok := built[k].(string)
		if !ok {
			continue
		}
		if st.Multi {
			built[k] = withNotOffered(st, was, now)
			continue
		}
		opts := k + heroOptionsSuffix
		var bought []string
		list, _ := had[opts].(string)
		if req.Picks[k].Options == nil || !strings.EqualFold(strings.TrimSpace(was), now) || json.Unmarshal([]byte(list), &bought) != nil {
			continue
		}
		names := append([]string{}, req.Picks[k].Options...)
		for _, n := range bought {
			if !holdsName(shown[k].Options, n) && !holdsName(names, n) {
				names = append(names, n)
			}
		}
		whole[opts] = true
		if len(names) == len(bought) && !slices.ContainsFunc(names, func(n string) bool { return !holdsName(bought, n) }) {
			built[opts] = list
		} else if raw, err := json.Marshal(names); err == nil {
			built[opts] = string(raw)
		}
	}
	return whole
}

// keepAmount keeps a number that moves in play (Stamina, Recoveries) as the
// hero has it. When its maximum changes, the same amount stays missing.
func keepAmount(f FieldDefinition, had, built map[string]any) {
	if _, ok := built[f.Key]; !ok || f.Play == nil || f.Play.MaxField == "" {
		return
	}
	cur, ok := propNumber(had[f.Key])
	if !ok {
		if !isBlankField(had[f.Key]) {
			delete(built, f.Key)
		}
		return
	}
	top, ok1 := propNumber(had[f.Play.MaxField])
	now, ok2 := propNumber(built[f.Play.MaxField])
	if !ok1 || !ok2 || now == top {
		delete(built, f.Key)
		return
	}
	next := now - (top - cur)
	if f.Play.Min != nil {
		next = max(next, int(*f.Play.Min))
	}
	built[f.Key] = next
}

// holdsName reports whether names has n, case and spaces aside.
func holdsName(names []string, n string) bool {
	return slices.ContainsFunc(names, func(x string) bool { return strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(n)) })
}

// stepChoice is the step's offered entry of that name, or nil.
func stepChoice(st *HeroStep, name string) *HeroChoice {
	for i := range st.Choices {
		if strings.EqualFold(st.Choices[i].Name, name) {
			return &st.Choices[i]
		}
	}
	return nil
}

// notOfferedNames are the joined picks a step no longer offers.
func notOfferedNames(st *HeroStep, joined string) []string {
	var out []string
	for _, n := range heroMultiNames(joined) {
		if stepChoice(st, n) == nil {
			out = append(out, n)
		}
	}
	return out
}

// withNotOffered is the built picks with the hero's own that the step doesn't
// offer put back, each where it stood.
func withNotOffered(st *HeroStep, was, built string) string {
	names := heroMultiNames(built)
	for i, n := range heroMultiNames(was) {
		if stepChoice(st, n) == nil {
			names = slices.Insert(names, min(i, len(names)), n)
		}
	}
	if slices.EqualFunc(names, heroMultiNames(was), strings.EqualFold) {
		return was
	}
	return strings.Join(names, ", ")
}

// dropStartingSums keeps a new hero's totals off one past level 1, whose own
// have grown since.
func dropStartingSums(plan *HeroPlan, had, built map[string]any) {
	if lv, ok := propNumber(had["level"]); !ok || lv < 2 || plan.Numbers == nil {
		return
	}
	for _, s := range plan.Numbers.Sums {
		for _, f := range s.Fields {
			delete(built, f)
		}
	}
}

// heroBuildPatch is the keys of built whose value differs from the hero's,
// hidden keys left out. A pick that is missing is left as it was: only
// takeOffHero empties one. A list the hero already has (its skills,
// languages) only gains what the build adds, since the creator starts from
// the hero's picks but not from every name picked on the sheet since; whole
// names the lists built in full.
func heroBuildPatch(had, built map[string]any, hidden, whole map[string]bool) map[string]any {
	patch := map[string]any{}
	for k, v := range built {
		if hidden[k] {
			continue
		}
		old, ok := had[k]
		if ok && !whole[k] {
			if merged, isList := mergeNameLists(old, v); isList {
				v = merged
			}
		}
		if ok && sameFieldValue(old, v) {
			continue
		}
		patch[k] = v
	}
	return patch
}

// mergeNameLists joins two JSON lists of names kept as text, the hero's
// first, adding only names it lacks (case aside). isList is false unless
// both are such lists.
func mergeNameLists(old, add any) (any, bool) {
	a, okA := old.(string)
	b, okB := add.(string)
	if !okA || !okB {
		return nil, false
	}
	var have, more []string
	if json.Unmarshal([]byte(a), &have) != nil || json.Unmarshal([]byte(b), &more) != nil || have == nil || more == nil {
		return nil, false
	}
	seen := map[string]bool{}
	for _, n := range have {
		seen[strings.ToLower(strings.TrimSpace(n))] = true
	}
	for _, n := range more {
		if k := strings.ToLower(strings.TrimSpace(n)); !seen[k] {
			seen[k] = true
			have = append(have, n)
		}
	}
	raw, err := json.Marshal(have)
	if err != nil {
		return nil, false
	}
	return string(raw), true
}
