package crafting

// service_project_steps.go is what a Homebrew rule can do to a project after
// a roll (internal/app registers each as a Then). They act as the Director
// whose roll's firing set the rule off, work on the project the firing
// carried, and answer with the one line the Workshop's drawer shows. None of
// them tells the Workshop anything back, so a rule can't set itself off.

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// stepProject loads the project a rule's step acts on, for a Director.
func (s *service) stepProject(ctx context.Context, campaignID, id string, v Viewer) (Project, *EntityInfo, *Recipe, error) {
	if err := directorOnly(v); err != nil {
		return Project{}, nil, nil, err
	}
	if err := s.projectsReady(); err != nil {
		return Project{}, nil, nil, err
	}
	p, e, err := s.loadProject(ctx, campaignID, id, v)
	if err != nil {
		return Project{}, nil, nil, err
	}
	var recipe *Recipe
	if p.RecipeID != "" {
		if r, ok, err := s.repo.GetRecipe(ctx, campaignID, p.RecipeID); err != nil {
			return Project{}, nil, nil, errInternal(err)
		} else if ok {
			recipe = &r
		}
	}
	return p, e, recipe, nil
}

// AddProjectPoints moves a project's points by amount, which may be negative:
// never below 0 and never past the goal. Reaching the goal makes the project
// and puts its item in the hero's pack as a roll that finishes does. The
// roll-time extras (a fine mark, a quirk, a becomes rule) are decided by a
// roll's own rules, so a project finished this way carries only what it
// already remembered.
func (s *service) AddProjectPoints(ctx context.Context, campaignID, projectID string, v Viewer, amount int) (string, error) {
	p, e, recipe, err := s.stepProject(ctx, campaignID, projectID, v)
	if err != nil {
		return "", err
	}
	return s.movePoints(ctx, campaignID, p, e, recipe, amount, "", v)
}

// DrawAnother draws one more card from the deck the recipe rolls on and adds
// its number. The draw is not a roll, so it is not stored as one and tells
// no rule of a card drawn.
func (s *service) DrawAnother(ctx context.Context, campaignID, projectID string, v Viewer) (string, error) {
	p, e, recipe, err := s.stepProject(ctx, campaignID, projectID, v)
	if err != nil {
		return "", err
	}
	if recipe == nil || recipe.RollDeck == "" {
		return "", errConflictMsg(p.RecipeName + " isn't rolled with a deck, so there is no card to draw")
	}
	res := &RollResult{}
	if err := s.drawCard(ctx, campaignID, recipe.RollDeck, v, res); err != nil {
		return "", err
	}
	drew := "Drew " + res.Card.Name + " (" + fmt.Sprint(res.Card.Number) + ")"
	// The card is used up only when it moved the points; a draw that
	// changed nothing goes back to the pile.
	line, stored, err := s.movePointsTry(ctx, campaignID, p, e, recipe, res.Card.Number, drew, v, moveTries)
	s.settle(ctx, campaignID, v, res, stored)
	return line, err
}

// moveTries is how many times a step re-reads a project that changed under
// it before giving up: a rule runs right after a roll, so a second writer is
// usually that roll's own follow-up, gone after one re-read.
const moveTries = 3

// movePoints stores the new points and delivers the item when they reach the
// goal. lead, when set, opens the line ("Drew Ace (7)").
func (s *service) movePoints(ctx context.Context, campaignID string, p Project, e *EntityInfo, recipe *Recipe, delta int, lead string, v Viewer) (string, error) {
	line, _, err := s.movePointsTry(ctx, campaignID, p, e, recipe, delta, lead, v, moveTries)
	return line, err
}

// movePointsTry is movePoints with tries left, saying whether it stored new
// points: a lost save race re-reads the
// project and moves its points again from what it holds now.
func (s *service) movePointsTry(ctx context.Context, campaignID string, p Project, e *EntityInfo, recipe *Recipe, delta int, lead string, v Viewer, tries int) (line string, stored bool, err error) {
	to := max(0, min(p.Goal, p.Points+delta))
	said := func(tail string) string {
		if lead != "" {
			return lead + ": " + tail
		}
		return tail
	}
	if to == p.Points {
		return said(fmt.Sprintf("%s stays at %d of %d.", p.RecipeName, p.Points, p.Goal)), false, nil
	}
	next := p
	next.Points = to
	finished := to >= p.Goal
	if finished {
		now := s.now()
		next.Status, next.RollsReady, next.FinishedAt = ProjectMade, 0, &now
	}
	ok, err := s.projects.Store.UpdateProject(ctx, next, p.Version)
	if err != nil {
		return "", false, errInternal(err)
	}
	if !ok {
		if tries <= 1 {
			return "", false, errConflict()
		}
		fresh, found, err := s.projects.Store.GetProject(ctx, campaignID, p.ID)
		if err != nil {
			return "", false, errInternal(err)
		}
		if !found || fresh.Status != ProjectActive {
			return said(p.RecipeName + " is no longer in progress, so its points stay."), false, nil
		}
		return s.movePointsTry(ctx, campaignID, fresh, e, recipe, delta, lead, v, tries-1)
	}
	next.Version = p.Version + 1
	line = said(fmt.Sprintf("%s goes from %d to %d of %d.", p.RecipeName, p.Points, to, p.Goal))
	if !finished {
		noteRuleMove(ctx, next, to-p.Points, nil)
		return line, true, nil
	}
	var x Extras
	if recipe != nil {
		x = recipe.Extras
	}
	names, err := s.itemNames(ctx, campaignID, v)
	if err != nil {
		names = map[string]string{}
	}
	res := &RollResult{}
	s.deliver(ctx, e, nil, &next, 0, x, s.today(ctx, campaignID), names, v, res)
	noteRuleMove(ctx, next, to-p.Points, res)
	if res.Made != "" {
		return line + " It is finished: " + res.Made + " went to " + e.Name + "’s pack.", true, nil
	}
	return line + " It is finished. " + strings.Join(res.Notes, " "), true, nil
}

// TakeMaterial takes qty of a named item from the project's hero's pack,
// through the Armory, which refuses when the pack holds too few.
func (s *service) TakeMaterial(ctx context.Context, campaignID, projectID string, v Viewer, item string, qty int) (string, error) {
	if err := directorOnly(v); err != nil {
		return "", err
	}
	if err := s.projectsReady(); err != nil {
		return "", err
	}
	if qty < 1 || qty > maxQty {
		return "", errInvalid(fmt.Sprintf("take a whole number from 1 to %d", maxQty))
	}
	// A made project still has a hero whose pack a rule may take from, so
	// this reads the project without requiring it to be in progress.
	p, ok, err := s.projects.Store.GetProject(ctx, campaignID, strings.TrimSpace(projectID))
	if err != nil {
		return "", errInternal(err)
	}
	if !ok {
		return "", errNotFound("project not found")
	}
	e, err := s.hero(ctx, campaignID, p.CharacterID, v)
	if err != nil {
		return "", err
	}
	id := s.itemByName(ctx, campaignID, item)
	if id == "" {
		return "", apperror.NewValidation(fmt.Sprintf("the Armory has no item called %s", item))
	}
	if _, err := s.projects.Armory.Use(ctx, campaignID, v, e.ID, []PackItem{{ItemID: id, Name: item, Qty: qty}}, "taken by a rule on "+p.RecipeName); err != nil {
		return "", err
	}
	return fmt.Sprintf("Took %d × %s from %s’s pack.", qty, item, e.Name), nil
}

// SetOffMishap rolls the recipe's own mishap table and says what struck. It
// changes no number: the Director reads the row and decides what it costs, so
// the Workshop holds it for them.
func (s *service) SetOffMishap(ctx context.Context, campaignID, projectID string, v Viewer) (string, error) {
	p, _, recipe, err := s.stepProject(ctx, campaignID, projectID, v)
	if err != nil {
		return "", err
	}
	if recipe == nil || recipe.Extras.Mishaps == nil {
		return "", errConflictMsg(p.RecipeName + " has no mishap table, so nothing can strike")
	}
	table := recipe.Extras.Mishaps.Table
	_, text, ok := s.rollTable(ctx, campaignID, table)
	if !ok {
		return "", errConflictMsg("the mishap table " + table + " is missing or empty")
	}
	return "A mishap strikes " + p.RecipeName + ": " + text, nil
}
