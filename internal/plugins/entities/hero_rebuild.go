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
	// An ask-first pick goes in by name: the door turns it into a request.
	for _, a := range asks {
		fields[a.FieldKey] = a.EntryName
	}
	had := takeOffHero(plan, e.FieldsData, req.Dropped)
	patch := heroBuildPatch(had, fields, hidden)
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

	typeFields := append([]FieldDefinition{}, et.Fields...)
	if e.FieldOverrides != nil {
		typeFields = append(typeFields, e.FieldOverrides.Added...)
	}
	left := []string{}
	for k := range ownerFieldVerdicts(e, patch, typeFields, builderPicksFrom(plan), false) {
		delete(patch, k)
		left = append(left, k)
	}
	sort.Strings(left)
	return c.JSON(http.StatusOK, map[string]any{"patch": patch, "left": left})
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
// the hero's picks but not from every name picked on the sheet since.
func heroBuildPatch(had, built map[string]any, hidden map[string]bool) map[string]any {
	patch := map[string]any{}
	for k, v := range built {
		if hidden[k] {
			continue
		}
		old, ok := had[k]
		if ok {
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
