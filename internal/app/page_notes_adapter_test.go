package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/widgets/entity_notes"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

type ownPlayerNotes struct {
	entity_notes.Service
	asked *entity_notes.ViewerContext
}

func (s ownPlayerNotes) ListOwn(_ context.Context, v entity_notes.ViewerContext) ([]entity_notes.Note, error) {
	*s.asked = v
	return []entity_notes.Note{{ID: "n1", EntityID: "inn", AuthorUserID: v.UserID, Audience: entity_notes.AudienceDMScribe, BodyHTML: "<p>Old <b>coin</b></p>"}}, nil
}

// The Journal gets the viewer's Player Notes only while they are switched on,
// and a label that never says a note is more private than it is.
func TestPageNotesAdapter(t *testing.T) {
	v := permissions.RequestViewer(permissions.RolePlayer, "ana")
	for _, on := range []bool{true, false} {
		var asked entity_notes.ViewerContext
		a := &pageNotesAdapter{players: ownPlayerNotes{asked: &asked}, addons: fakeAddonSwitch{on: map[string]bool{entity_notes.AddonSlug: on}}}
		rows, err := a.Own(context.Background(), "c1", v)
		if err != nil {
			t.Fatal(err)
		}
		if !on {
			if len(rows) != 0 || asked.UserID != "" {
				t.Errorf("switched off, yet read: %+v", rows)
			}
			continue
		}
		if asked.UserID != "ana" || asked.CampaignID != "c1" || asked.IsOwner || asked.IsDMGranted {
			t.Errorf("read as %+v", asked)
		}
		if len(rows) != 1 || rows[0].Text != "Old coin" || rows[0].Visibility != notes.VisibilityGMScribe || rows[0].Kind != notes.PageNotePlayer {
			t.Errorf("rows %+v", rows)
		}
	}
	for aud, want := range map[entity_notes.Audience]notes.Visibility{
		entity_notes.AudiencePrivate: notes.VisibilityPrivate, entity_notes.AudienceDMOnly: notes.VisibilityGM,
		entity_notes.AudienceDMScribe: notes.VisibilityGMScribe, entity_notes.AudienceEveryone: notes.VisibilityParty,
		entity_notes.AudienceCustom: notes.VisibilityCustom,
	} {
		if got := pageNoteVisibility(aud); got != want {
			t.Errorf("%s reads as %s, want %s", aud, got, want)
		}
	}
}
