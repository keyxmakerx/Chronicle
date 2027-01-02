package connector

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

const (
	picWolf  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	picToken = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	picGhost = "cccccccc-cccc-cccc-cccc-cccccccccccc"
)

// picturePages has a creature with a picture and a still token, a hidden
// page with a picture, and a creature whose token only the DM team sees.
type picturePages struct{}

func (picturePages) List(_ context.Context, _ string, _ int, role int, _ string, o entities.ListOptions) ([]entities.Entity, int, error) {
	if o.Page > 1 {
		return nil, 0, nil
	}
	wolfPic, ghostPic := "2026/03/"+picWolf+".png", picGhost
	out := []entities.Entity{
		{ID: "wolf", CampaignID: "camp-1", Name: "Dire Wolf", EntityTypeID: 1, TypeName: "Creature", ImagePath: &wolfPic,
			FieldsData: map[string]any{entities.TokenFieldKey: picToken}},
		{ID: "spy", CampaignID: "camp-1", Name: "The Spy", EntityTypeID: 2, TypeName: "Secret",
			FieldsData: map[string]any{entities.TokenFieldKey: picToken}},
	}
	if role >= 3 {
		out = append(out, entities.Entity{ID: "ghost", CampaignID: "camp-1", Name: "The Ghost", TypeName: "Character", IsPrivate: true, ImagePath: &ghostPic})
	}
	return out, len(out), nil
}

func (picturePages) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return []entities.EntityType{
		{ID: 1, Name: "Creature", Fields: []entities.FieldDefinition{{Key: entities.TokenFieldKey, Type: "image"}}},
		{ID: 2, Name: "Secret", Fields: []entities.FieldDefinition{{Key: entities.TokenFieldKey, Type: "image", GMOnly: true}}},
	}, nil
}

// fakePictures returns the media id as the picture's bytes, so a test can
// tell which file was read, and records every id it was asked for.
type fakePictures struct{ asked []string }

func (f *fakePictures) SmallPicture(_ context.Context, campaignID, id string) (string, []byte, error) {
	f.asked = append(f.asked, id)
	if campaignID != "camp-1" {
		return "", nil, errors.New("wrong campaign")
	}
	return "image/png", []byte(id), nil
}

// view_picture shows a page's picture as an image, finds the page with the
// AI's own sight, and never reads a file for a page or token it may not see.
func TestViewPicture(t *testing.T) {
	player := &Connection{ID: 2, CampaignID: "camp-1", UserID: "player-1", ForPlayer: true, Privacy: aiexport.PrivacyModeSafe}
	tests := []struct {
		name     string
		sess     Session
		args     map[string]any
		wantID   string
		wantText string
	}{
		{"the picture by default, an old path read down to its id", session(aiexport.PrivacyModePermitted), map[string]any{"name": "Dire Wolf"}, picWolf, "The picture of Dire Wolf"},
		{"the token when asked", session(aiexport.PrivacyModePermitted), map[string]any{"name": "dire wolf", "which": "token"}, picToken, "The token of Dire Wolf"},
		{"no cover", session(aiexport.PrivacyModePermitted), map[string]any{"name": "Dire Wolf", "which": "cover"}, "", "has no cover"},
		{"an unknown which", session(aiexport.PrivacyModePermitted), map[string]any{"name": "Dire Wolf", "which": "sound"}, "", "which takes"},
		{"the owner sees a hidden page's", session(aiexport.PrivacyModePermitted), map[string]any{"name": "The Ghost"}, picGhost, "The Ghost"},
		{"a player's AI never reaches a hidden page", Session{Conn: player, Actor: actorFor(player)}, map[string]any{"name": "The Ghost"}, "", "Not shown"},
		{"a Safe key reads as a player", session(aiexport.PrivacyModeSafe), map[string]any{"name": "The Ghost"}, "", "Not shown"},
		{"a player's AI never sees a GM-only token", Session{Conn: player, Actor: actorFor(player)}, map[string]any{"name": "The Spy", "which": "token"}, "", "has no token"},
		{"the owner sees a GM-only token", session(aiexport.PrivacyModePermitted), map[string]any{"name": "The Spy", "which": "token"}, picToken, "The token of The Spy"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pics := &fakePictures{}
			s := &Server{Lookups: &records.Lookups{Pages: picturePages{}}, Pictures: pics}
			out := s.Handle(context.Background(), tt.sess, callBody(toolPicture, tt.args))
			var res struct {
				Content []struct {
					Type, Text, Data, MimeType string
				} `json:"content"`
				IsError bool `json:"isError"`
			}
			if err := json.Unmarshal(decode(t, out).Result, &res); err != nil {
				t.Fatalf("%v: %s", err, out.Body)
			}
			var all strings.Builder
			for _, c := range res.Content {
				all.WriteString(c.Text)
			}
			if !strings.Contains(all.String(), tt.wantText) {
				t.Errorf("answer %q lacks %q", all.String(), tt.wantText)
			}
			if tt.wantID == "" {
				if !res.IsError || len(pics.asked) != 0 {
					t.Errorf("isError=%v, files read %v; want a refusal that reads nothing", res.IsError, pics.asked)
				}
				return
			}
			if res.IsError || len(res.Content) != 2 || res.Content[0].Type != "image" || res.Content[0].MimeType != "image/png" {
				t.Fatalf("want an image then words, got %+v", res)
			}
			if got, _ := base64.StdEncoding.DecodeString(res.Content[0].Data); string(got) != tt.wantID {
				t.Errorf("showed %q, want %q", got, tt.wantID)
			}
			if out.Called == nil || !out.Called.OK {
				t.Errorf("log line = %+v", out.Called)
			}
		})
	}

	noReader := (&Server{Lookups: &records.Lookups{Pages: picturePages{}}}).Handle(context.Background(), session(aiexport.PrivacyModePermitted), callBody(toolPicture, map[string]any{"name": "Dire Wolf"}))
	if !strings.Contains(string(noReader.Body), "can't be shown on this Chronicle site") {
		t.Errorf("a site without the reader should say so: %s", noReader.Body)
	}
}

func (picturePages) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return nil
}
