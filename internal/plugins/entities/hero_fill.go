package entities

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/audit"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// HeroFillAPI gives the viewer's own level 1 hero the maximums it is missing,
// worked out from the class and other picks stored on it. It takes nothing
// from the page: a player may not choose these numbers, and one that holds
// any number but 0 is never touched.
//
// Route: POST /campaigns/:id/entities/:eid/hero-fill
func (h *Handler) HeroFillAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	e, et, err := h.heroRebuild(c, cc, c.Param("eid"))
	if err != nil {
		return err
	}
	if err := h.requirePlayerCanView(c, cc, e); err != nil {
		return err
	}
	plan, err := h.heroPlan(c, cc)
	if err != nil {
		return err
	}
	types, err := h.service.GetEntityTypes(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}
	past := h.pastStart(c, cc)(e.FieldsData)
	patch, _ := missingMaximums(plan, e.FieldsData, rebuildFields(e, et), heroHiddenKeys(e, types, cc.CanAuthorDmOnly()), past)
	// Foundry has the hero's level while it is levelling it up there.
	if h.levelHold != nil && len(patch) > 0 {
		held, err := h.levelHold.GuardKeys(c.Request().Context(), e, LeaseChronicle, patch)
		if err != nil {
			return err
		}
		if len(held) > 0 {
			return apperror.NewConflict("This hero is being levelled up in Foundry, so its numbers can't be filled in until that is finished or cancelled.")
		}
	}
	if len(patch) > 0 {
		if err := h.service.MergeFields(webWriteContext(c), e.ID, patch); err != nil {
			return err
		}
		h.logAudit(c, cc.Campaign.ID, audit.ActionEntityUpdated, e.ID, e.Name)
	}
	return c.JSON(http.StatusOK, map[string]any{"filled": len(patch) > 0})
}

// pastStart answers whether a hero with no level shows signs of a higher one
// than 1: experience points, or a feature or ability from above level 1.
func (h *Handler) pastStart(c *echo.Context, cc *campaigns.CampaignContext) func(had map[string]any) bool {
	return func(had map[string]any) bool {
		return noLevel(had) && h.heroStart != nil && h.heroStart.PastStart(c.Request().Context(), cc.Campaign.ID, auth.GetUserID(c), had)
	}
}

// noLevel reports whether a sheet's level is nothing or 0.
func noLevel(had map[string]any) bool {
	lv, ok := propNumber(had["level"])
	return isBlankField(had["level"]) || ok && lv == 0
}

// missingMaximums are the starting maximums a level 1 hero should have and
// holds as nothing or 0, with the current amount each one caps when that is
// empty too, and the halves of them (winded). A hero with no level, as one
// made in Foundry without a class comes over, gets level 1 along with them,
// unless something on it speaks of a higher level (past, or a maximum above
// level 1's): a wrong low maximum costs more than an empty one. Nothing is
// filled then, and unclear is true, for the Director to set the level. A current amount under a
// maximum that is there is left alone: 0 is a hero who is down.
func missingMaximums(plan *HeroPlan, had map[string]any, typeFields []FieldDefinition, hidden map[string]bool, past bool) (out map[string]any, unclear bool) {
	out = map[string]any{}
	lv, _ := propNumber(had["level"])
	blank := noLevel(had)
	if plan == nil || plan.Numbers == nil || !blank && lv != 1 {
		return out, false
	}
	if blank && past {
		return out, true
	}
	picks, _ := practiceCopyFields(plan, had, hidden)
	resolved, err := resolveHeroPicks(plan, picks, false)
	if err != nil {
		return out, false
	}
	// What the hero holds is already agreed, so its class counts even where a
	// new hero would have to ask for it.
	for k, r := range resolved {
		resolved[k] = agreedPick(r)
	}
	nums, err := heroNumberFields(plan.Numbers, resolved, nil, nil)
	if err != nil {
		return out, false
	}
	known, caps := map[string]bool{}, map[string][]string{}
	for _, f := range typeFields {
		known[f.Key] = true
		if f.Play != nil && f.Play.MaxField != "" {
			caps[f.Play.MaxField] = append(caps[f.Play.MaxField], f.Key)
		}
	}
	empty := func(k string) bool {
		n, ok := propNumber(had[k])
		return known[k] && !hidden[k] && (isBlankField(had[k]) || ok && n == 0)
	}
	for _, s := range plan.Numbers.Sums {
		if !mainPartKnown(s, resolved) {
			continue
		}
		for _, f := range s.Fields {
			n, ok := nums[f].(int)
			if !ok || n <= 0 || !s.Half && caps[f] == nil {
				continue
			}
			if now, ok := propNumber(had[f]); ok && blank && now > n {
				return map[string]any{}, true
			}
			if !empty(f) {
				continue
			}
			out[f] = n
			for _, cur := range caps[f] {
				if empty(cur) {
					out[cur] = n
				}
			}
		}
	}
	if start, ok := nums["level"].(int); ok && start == 1 && empty("level") && len(out) > 0 {
		out["level"] = start
	}
	return out, false
}

// stillEmpty names the maximums a save leaves as nothing or 0, by label: a
// hero past level 1 has more than the starting numbers, so they are the
// Director's to set.
func stillEmpty(plan *HeroPlan, had, patch, fill map[string]any, typeFields []FieldDefinition, hidden map[string]bool) []string {
	out := []string{}
	if plan == nil || plan.Numbers == nil {
		return out
	}
	caps := map[string]bool{}
	for _, f := range typeFields {
		if f.Play != nil && f.Play.MaxField != "" {
			caps[f.Play.MaxField] = true
		}
	}
	started := map[string]bool{}
	for _, s := range plan.Numbers.Sums {
		for _, f := range s.Fields {
			started[f] = true
		}
	}
	for _, f := range typeFields {
		_, writes := patch[f.Key]
		_, fills := fill[f.Key]
		n, ok := propNumber(had[f.Key])
		if caps[f.Key] && started[f.Key] && !hidden[f.Key] && !writes && !fills && (isBlankField(had[f.Key]) || ok && n == 0) {
			out = append(out, fieldName(f))
		}
	}
	return out
}

// mainPartKnown reports whether the entry a sum starts from (the class) gave
// its number: a kit's bonus alone is not a maximum.
func mainPartKnown(s HeroSum, resolved map[string]heroPickResult) bool {
	for _, p := range s.Parts {
		if p.Step == "" || p.Modifier {
			continue
		}
		r, ok := resolved[p.Step]
		if !ok || r.choice == nil {
			return false
		}
		_, ok = bestPropNumber(r.choice, r.choices, p.Property)
		return ok
	}
	return false
}

// agreedPick is the pick without an ask-first mark.
func agreedPick(r heroPickResult) heroPickResult {
	plain := func(c *HeroChoice) *HeroChoice {
		if c == nil || c.State != HeroChoiceStateAskFirst {
			return c
		}
		cp := *c
		cp.State = ""
		return &cp
	}
	r.choice = plain(r.choice)
	all := make([]*HeroChoice, len(r.choices))
	for i, c := range r.choices {
		all[i] = plain(c)
	}
	if r.choices != nil {
		r.choices = all
	}
	return r
}

// missingAfter is missingMaximums for the hero as patch would leave it. A
// pick that waits for the Director isn't the hero's yet.
func missingAfter(plan *HeroPlan, had, patch map[string]any, asks []HeroAsk, typeFields []FieldDefinition, hidden map[string]bool, past func(map[string]any) bool) (map[string]any, bool) {
	after := make(map[string]any, len(had)+len(patch))
	for k, v := range had {
		after[k] = v
	}
	for k, v := range patch {
		after[k] = v
	}
	for _, a := range asks {
		after[a.FieldKey] = had[a.FieldKey]
	}
	return missingMaximums(plan, after, typeFields, hidden, past(after))
}
