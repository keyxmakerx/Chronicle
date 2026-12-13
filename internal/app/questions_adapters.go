package app

// questions_adapters.go bridges the Open question block to the entities,
// calendar, character and system services. The plugin owns the narrow
// interfaces; the adapters live here so it imports none of those plugins.

import (
	"context"
	"log/slog"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/questions"
)

// questionsPageAdapter implements questions.PageDirectory with the same rules
// the encounters block uses for its page.
type questionsPageAdapter struct{ pages *encountersPageAdapter }

func (a *questionsPageAdapter) Access(ctx context.Context, campaignID, entityID string, v questions.Viewer) (questions.PageAccess, error) {
	got, err := a.pages.Access(ctx, campaignID, entityID, encounters.Viewer{UserID: v.UserID, VisibilityRole: v.VisibilityRole})
	return questions.PageAccess{Exists: got.Exists, CanView: got.CanView, CanEdit: got.CanEdit}, err
}

// questionsCalendar implements questions.Calendar over the primary calendar,
// read the way a recorded test result reads it.
type questionsCalendar struct{ cal pageTestsCalendar }

func (a questionsCalendar) Today(ctx context.Context, campaignID string) (string, bool, error) {
	_, label, ok, err := a.cal.Today(ctx, campaignID)
	return label, ok, err
}

// questionsHeroes implements questions.Heroes over the Armory's character
// directory, the way crafting reads a player's heroes: a player gets only
// the characters they claimed, the Director every character they may see.
type questionsHeroes struct{ dir *craftingDirectoryAdapter }

func (a questionsHeroes) Heroes(ctx context.Context, campaignID string, v questions.Viewer) ([]questions.Hero, error) {
	list, _, err := a.dir.ListCharacters(ctx, campaignID, v.VisibilityRole, v.UserID)
	if err != nil {
		return nil, err
	}
	var owned map[string]bool
	if !v.IsDM() {
		if owned, err = a.dir.OwnedCharacterIDs(ctx, campaignID, v.UserID); err != nil {
			return nil, err
		}
	}
	out := make([]questions.Hero, 0, len(list))
	for _, c := range list {
		if v.IsDM() || owned[c.ID] {
			out = append(out, questions.Hero{ID: c.ID, Name: c.Name})
		}
	}
	return out, nil
}

// registerQuestionsBlock registers the Open question block: what the heroes
// don't understand yet and the layers of truth under it. It is one block per
// page holding several questions. What a viewer is told is decided by the
// questions service; the block draws nothing for a viewer who has nothing to
// see and may not add a question, so a player's page has no empty box.
func registerQuestionsBlock(blockRegistry *entities.BlockRegistry, svc questions.Service) {
	blockRegistry.Register(entities.BlockMeta{
		Type: questions.BlockType, Label: "Open question", Icon: "fa-circle-question", Picture: entities.PictureSteps,
		Description: "Something the heroes don't understand yet, found out layer by layer",
		Contexts:    []string{"template"},
		TileSizes:   []string{"2x2", "4x2", "1x2"},
		Singleton:   true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.CC.Campaign == nil || rc.Entity == nil {
			return templ.NopComponent
		}
		list, err := svc.ListForPage(context.Background(), rc.CC.Campaign.ID, rc.Entity.ID, questions.ViewerOf(rc.CC, rc.UserID))
		if err != nil {
			slog.Error("questions: cannot read the page's questions",
				slog.String("entity_id", rc.Entity.ID), slog.Any("error", err))
			return templ.NopComponent
		}
		if len(list.Questions) == 0 && len(list.Player) == 0 && !list.CanEdit {
			return templ.NopComponent
		}
		return questions.BlockMount(rc.CC.Campaign.ID, rc.Entity.ID, rc.CSRFToken)
	})
}
