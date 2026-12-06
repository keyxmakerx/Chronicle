package entities

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// AICompanion is the `companion` block (aiplug, ADR-071): it asks to tie a
// page to a hero as their companion, or to untie it. Every rule is the
// service's own (CheckCompanionTie at review, TieCompanion when the owner
// says yes), so the AI can tie nothing the page's own panel could not.
type AICompanion struct {
	pages EntityService
	svc   CompanionService
}

// NewAICompanion builds the block over the pages and the companion service.
func NewAICompanion(pages EntityService, svc CompanionService) *AICompanion {
	return &AICompanion{pages: pages, svc: svc}
}

var (
	_ aiplug.Kind    = (*AICompanion)(nil)
	_ aiplug.Briefed = (*AICompanion)(nil)
)

func (*AICompanion) Name() string  { return "companion" }
func (*AICompanion) Label() string { return "Companion" }
func (*AICompanion) Brief() string {
	return "companions: tie a page (an animal, a hireling, a familiar) to a hero so the hero's player plays it too, or untie it"
}

func (*AICompanion) Doc() string {
	return "Ties the page named by `name` to a hero as their companion, so the hero's player owns and plays it as well, or unties it. Keys: `hero`, the hero's page name; `none` unties the page, which then has no owner. Writing a new hero moves the companion to them. The rules are the page's own: claiming player characters must be switched on, the companion must be a page every player may read (not Director-only, private or shown to chosen people), the hero must be a character page that is not itself a companion, and a page that is a playable hero or has companions of its own cannot be one. Director team only; `action: delete` is refused, so write `hero: none` to untie. `read_page` shows \"Companion of\" on a companion and \"Companions\" on a hero.\n\n```\n---\nkind: companion\nname: Grey Wolf\nhero: Tyne\n---\n```"
}

// companionWork is a block planned: the review line, and the tie to write.
type companionWork struct {
	plan        aiplug.Plan
	companionID string
	heroID      *string
}

func refuseCompanion(msg string) companionWork { return companionWork{plan: aiplug.Plan{Error: msg}} }

// pageNamed finds a page by name as the Actor sees it; a page they cannot
// see reads as no page.
func (k *AICompanion) pageNamed(ctx context.Context, campaignID string, a aiplug.Actor, name string) (*Entity, error) {
	e, err := k.pages.GetByNameSlug(ctx, campaignID, Slugify(name))
	if err != nil && apperror.SafeCode(err) != 404 {
		return nil, err
	}
	if e == nil || e.CampaignID != campaignID {
		return nil, nil
	}
	perm, err := k.pages.CheckEntityAccess(ctx, e.ID, a.Role, a.UserID)
	if err != nil || perm == nil || !perm.CanView {
		return nil, nil
	}
	return e, nil
}

func (k *AICompanion) work(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) companionWork {
	if !a.CanAuthorDmOnly() {
		return refuseCompanion("only the Director team ties a companion to a hero")
	}
	if k.svc == nil || !k.svc.CompanionsAvailable() {
		return refuseCompanion("companions are not available in this Chronicle")
	}
	if r.Action == aiplug.ActionDelete {
		return refuseCompanion("a companion is untied with `hero: none`, not `action: delete`")
	}
	for key := range r.Fields {
		switch key {
		case "kind", "action", "name", "reason", "hero":
		default:
			return refuseCompanion("a companion block takes `name` and `hero`; remove `" + key + "`")
		}
	}
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return refuseCompanion("a companion block needs `name`, the companion's page")
	}
	if !r.Has("hero") {
		return refuseCompanion("a companion block needs `hero`: the hero's page name, or none to untie")
	}
	companion, err := k.pageNamed(ctx, campaignID, a, name)
	if err != nil {
		return refuseCompanion(aiplug.PlanError(err))
	}
	if companion == nil {
		return refuseCompanion("no page called " + aiplug.Quote(name))
	}
	was, tied, err := k.svc.CompanionHero(ctx, companion.ID)
	if err != nil {
		return refuseCompanion(aiplug.PlanError(err))
	}
	heroName := strings.TrimSpace(r.Str("hero"))
	if heroName == "" || strings.EqualFold(heroName, "none") {
		if !tied {
			return refuseCompanion(aiplug.Quote(companion.Name) + " is not anyone's companion")
		}
		if err := k.svc.CheckCompanionTie(ctx, campaignID, companion.ID, nil); err != nil {
			return refuseCompanion(aiplug.PlanError(err))
		}
		s := "unties " + aiplug.Quote(companion.Name) + " from its hero"
		if h, err := k.pages.GetByID(ctx, was); err == nil && h != nil {
			s = "unties " + aiplug.Quote(companion.Name) + " from " + h.Name
		}
		return companionWork{
			plan:        aiplug.Plan{Summary: s, Warnings: []string{"The page loses its owner: the hero's player can no longer play it."}},
			companionID: companion.ID,
		}
	}
	hero, err := k.pageNamed(ctx, campaignID, a, heroName)
	if err != nil {
		return refuseCompanion(aiplug.PlanError(err))
	}
	if hero == nil {
		return refuseCompanion("no page called " + aiplug.Quote(heroName) + " for the hero")
	}
	if tied && was == hero.ID {
		return refuseCompanion(fmt.Sprintf("%s is already %s's companion", aiplug.Quote(companion.Name), hero.Name))
	}
	if err := k.svc.CheckCompanionTie(ctx, campaignID, companion.ID, &hero.ID); err != nil {
		return refuseCompanion(aiplug.PlanError(err))
	}
	verb := "ties "
	if tied {
		verb = "moves "
	}
	warn := "The hero's player becomes the page's owner and can open and play it."
	if hero.OwnerUserID == nil {
		warn = "The hero has no player yet; whoever claims the hero gets this page too."
	}
	return companionWork{
		plan:        aiplug.Plan{Summary: verb + aiplug.Quote(companion.Name) + " to " + hero.Name + " as their companion", Warnings: []string{warn}},
		companionID: companion.ID,
		heroID:      &hero.ID,
	}
}

func (k *AICompanion) Plan(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) aiplug.Plan {
	return k.work(ctx, campaignID, a, r).plan
}

// Apply re-plans, because the campaign may have changed since review, then
// writes through TieCompanion, which runs the same rules again.
func (k *AICompanion) Apply(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) error {
	w := k.work(ctx, campaignID, a, r)
	if w.plan.Error != "" {
		return apperror.NewBadRequest(w.plan.Error)
	}
	_, err := k.svc.TieCompanion(WithActor(ctx, a.UserID), campaignID, w.companionID, w.heroID, a.UserID)
	return err
}

// Export is empty: ties are read on each page with read_page.
func (*AICompanion) Export(context.Context, string, aiplug.Actor) (string, error) { return "", nil }
