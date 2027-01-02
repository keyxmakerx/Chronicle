package entities

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// The hands-on creator draws the real sheet under the hero while it is being
// made. HeroPreviewAPI works out the fields that hero would be made with, by
// the same steps as CreateHero and HeroBuildAPI, and writes nothing.

// fillBuildPictures gives the hands-on look the game system's class pictures,
// for the entries this plan offers only.
func (h *Handler) fillBuildPictures(c *echo.Context, campaignID string, plan *HeroPlan) {
	if plan == nil || plan.Build == nil || h.heroPictures == nil {
		return
	}
	set := h.heroPictures.HeroPictures(c.Request().Context(), campaignID)
	if set == nil {
		return
	}
	p := &HeroBuildPictures{Field: set.Field(), None: set.For(""), Of: map[string]*HeroPicture{}}
	for _, st := range plan.Steps {
		if st.FieldKey != p.Field {
			continue
		}
		for _, ch := range st.Choices {
			if pic := set.For(ch.Name); pic != nil {
				p.Of[ch.Name] = pic
			}
		}
	}
	build := *plan.Build
	build.Picture = p
	plan.Build = &build
}

// HeroPreviewAPI answers the fields of the hero as it stands. Unlike making
// the hero, a required step may still be empty. An ask-first pick is shown by
// name, since the player is looking at what they asked for.
//
// Route: POST /campaigns/:id/characters/new/preview (?practice=1, ?hero=<id>)
func (h *Handler) HeroPreviewAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req HeroRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	ctx, userID := c.Request().Context(), auth.GetUserID(c)
	had := map[string]any{}
	var plan *HeroPlan
	var et *EntityType
	var rebuilt *Entity
	var hidden map[string]bool
	var err error
	hero, practice := c.QueryParam("hero"), c.QueryParam("practice") != ""
	switch {
	case practice:
		if _, err = h.practiceMaker(c, cc); err != nil {
			return err
		}
		plan, err = h.practice.Plan(ctx, cc.Campaign.ID, userID)
	case hero != "":
		var e *Entity
		if e, et, err = h.heroRebuild(c, cc, hero); err != nil {
			return err
		}
		rebuilt = e
		types, terr := h.service.GetEntityTypes(ctx, cc.Campaign.ID)
		if terr != nil {
			return terr
		}
		hidden = heroHiddenKeys(e, types, cc.CanAuthorDmOnly())
		for k, v := range e.FieldsData {
			if !hidden[k] {
				had[k] = v
			}
		}
		plan, err = h.heroPlan(c, cc)
	default:
		if err = h.requireHeroPlanAccess(c, cc); err != nil {
			return err
		}
		if target, access, terr := h.heroTarget(c, cc); terr == nil && access.Allowed {
			et = target
		}
		plan, err = h.heroPlan(c, cc)
	}
	if err != nil {
		return err
	}
	fields, asks, err := heroFieldsFrom(plan, req.Picks, false)
	if err != nil {
		return err
	}
	if err := addHeroNumbers(plan, req, fields); err != nil {
		return err
	}
	if et != nil {
		about, err := heroAboutValues(heroAbout(et), req.About)
		if err != nil {
			return err
		}
		for k, v := range about {
			fields[k] = v
		}
	}
	if err := addHeroGrants(plan, req.Picks, req.GrantPicks, fields); err != nil {
		return err
	}
	if hero == "" {
		if !practice {
			if err := addHeroStart(ctx, h.heroStart, cc.Campaign.ID, userID, fields, 1, req.LevelPicks); err != nil {
				return err
			}
		}
		if _, ok := fields["level"]; !ok {
			fields["level"] = 1
		}
	} else {
		dropStartingSums(plan, had, fields)
		// The sheet shows what a save would leave, refused changes included.
		patch, _ := rebuildPatch(plan, req, rebuilt, fields, asks, rebuildFields(rebuilt, et), hidden)
		for k, v := range patch {
			had[k] = v
		}
		fill, _ := missingAfter(plan, rebuilt.FieldsData, patch, asks, rebuildFields(rebuilt, et), hidden, h.pastStart(c, cc))
		for k, v := range fill {
			had[k] = v
		}
		fields = had
		asks = nil
	}
	for _, a := range asks {
		fields[a.FieldKey] = a.EntryName
	}
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return c.JSON(http.StatusOK, map[string]any{"fields": fields})
}

// takeOffHero is the hero's fields without the names the player took off,
// looked for only in the lists the plan's grants fill, and with the steps the
// player emptied (dropped under "step", by field) left blank. had is not changed.
func takeOffHero(plan *HeroPlan, had map[string]any, dropped map[string][]string) map[string]any {
	if plan == nil || len(dropped) == 0 {
		return had
	}
	out := make(map[string]any, len(had))
	for k, v := range had {
		out[k] = v
	}
	for _, st := range plan.Steps {
		if v, _ := out[st.FieldKey].(string); v != "" && slices.Contains(dropped["step"], st.FieldKey) {
			out[st.FieldKey] = ""
			// What the creator couldn't show was not taken off.
			if st.Multi {
				out[st.FieldKey] = strings.Join(notOfferedNames(&st, v), ", ")
			}
			if _, bought := out[st.FieldKey+heroOptionsSuffix]; bought {
				out[st.FieldKey+heroOptionsSuffix] = "[]"
			}
		}
	}
	for field, kind := range heroGrantFields(plan) {
		gone := map[string]bool{}
		for _, n := range dropped[kind] {
			gone[strings.ToLower(strings.TrimSpace(n))] = true
		}
		raw, ok := out[field].(string)
		if len(gone) == 0 || !ok {
			continue
		}
		var list []any
		if json.Unmarshal([]byte(raw), &list) != nil {
			continue
		}
		kept := []any{}
		for _, v := range list {
			if !gone[strings.ToLower(strings.TrimSpace(listedName(v)))] {
				kept = append(kept, v)
			}
		}
		if b, err := json.Marshal(kept); err == nil && len(kept) < len(list) {
			out[field] = string(b)
		}
	}
	return out
}

// listedName is an item's name in a field's list: text, or an object's name.
func listedName(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		return grantString(t["name"])
	}
	return ""
}

// heroGrantFields is the list fields the plan's grants fill, with the kind
// each holds.
func heroGrantFields(plan *HeroPlan) map[string]string {
	out := map[string]string{}
	for _, st := range plan.Steps {
		if st.Grants == nil {
			continue
		}
		if st.Grants.Field != "" {
			out[st.Grants.Field] = "skill"
		}
		for kind, f := range st.Grants.Fields {
			if f != "" {
				out[f] = kind
			}
		}
	}
	return out
}

// heroHeld is what the hero's lists hold by grant kind, for the creator to
// show what was picked before.
func heroHeld(plan *HeroPlan, data map[string]any, hidden map[string]bool) map[string][]string {
	out := map[string][]string{}
	for field, kind := range heroGrantFields(plan) {
		raw, ok := data[field].(string)
		if hidden[field] || !ok {
			continue
		}
		var list []any
		if json.Unmarshal([]byte(raw), &list) != nil {
			continue
		}
		for _, v := range list {
			if n := strings.TrimSpace(listedName(v)); n != "" {
				out[kind] = append(out[kind], n)
			}
		}
	}
	return out
}

// heroScoresNow is the hero's characteristics as they stand.
func heroScoresNow(plan *HeroPlan, data map[string]any, hidden map[string]bool) map[string]int {
	out := map[string]int{}
	if plan.Numbers == nil || plan.Numbers.Characteristics == nil {
		return out
	}
	for _, f := range plan.Numbers.Characteristics.Fields {
		if v, ok := propNumber(data[f.Key]); ok && !hidden[f.Key] {
			out[f.Key] = v
		}
	}
	return out
}

// heroSeen marks the parts of a hero the creator changes, so a save can tell
// that someone else changed them meanwhile. Numbers that move in play
// (Stamina) are left out.
func heroSeen(plan *HeroPlan, et *EntityType, e *Entity, hidden map[string]bool) string {
	part := map[string]any{}
	add := func(k string) {
		if v, ok := e.FieldsData[k]; ok && !hidden[k] {
			part[k] = v
		}
	}
	for _, st := range plan.Steps {
		add(st.FieldKey)
		add(st.FieldKey + heroOptionsSuffix)
	}
	for f := range heroGrantFields(plan) {
		add(f)
	}
	for _, f := range heroAbout(et) {
		add(f.Key)
	}
	for k, v := range heroScoresNow(plan, e.FieldsData, hidden) {
		part[k] = v
	}
	raw, err := json.Marshal(part)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:12])
}
