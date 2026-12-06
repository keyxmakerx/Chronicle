package records

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// A framed portrait hidden from players on its own is never handed to a
// player's AI, even when the token beside it is shown; a Director's AI still
// gets it.
func TestPictureOf_PortraitHiddenOnItsOwn(t *testing.T) {
	knight := page("aldric", "Ser Aldric", "Character", false)
	knight.EntityTypeID = 4
	knight.FieldsData = map[string]any{
		entities.TokenFieldKey:       "tok-1",
		entities.FramedImageFieldKey: "secret-portrait",
	}
	l := world()
	l.Pages = &fakePages{
		all: []entities.Entity{knight},
		types: []entities.EntityType{{ID: 4, Fields: []entities.FieldDefinition{
			{Key: entities.TokenFieldKey},
			{Key: entities.FramedImageFieldKey, GMOnly: true},
		}}},
	}
	tests := []struct {
		name, which string
		a           Actor
		wantID      string
		wantErr     bool
	}{
		{"player asks for the portrait", "portrait", player, "", true},
		{"player's default pick skips it", "", player, "tok-1", false},
		{"player gets the token", "token", player, "tok-1", false},
		{"Director gets the portrait", "portrait", owner, "secret-portrait", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref, err := l.PictureOf(context.Background(), camp, tt.a, "Ser Aldric", tt.which)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v", err, tt.wantErr)
			}
			if ref.MediaID != tt.wantID {
				t.Errorf("media id = %q, want %q", ref.MediaID, tt.wantID)
			}
		})
	}
}
