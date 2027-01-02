package sessions

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type stubNightPictures map[string]string

func (s stubNightPictures) Picture(_ context.Context, id, slot string) (string, error) {
	return s[id+slot], nil
}
func (s stubNightPictures) SetPicture(_ context.Context, id string, night NightTarget, mediaID string) error {
	s[id+recapSlot(&Session{ScheduledDate: &night.own}, night.date)] = mediaID
	return nil
}

func (s stubNightPictures) RestorePicture(_ context.Context, id, slot, mediaID string) error {
	s[id+slot] = mediaID
	return nil
}

// stubAudience knows one open picture; asking about "pic-broken" fails.
type stubAudience struct{}

func (stubAudience) PlayersCanOpen(_ context.Context, _, id string) (bool, error) {
	if id == "pic-broken" {
		return true, errors.New("down")
	}
	return id == "open", nil
}

// A picture goes on a night only when every player could open it, and "" takes
// it off again.
func TestSetNightPicture(t *testing.T) {
	for _, tt := range []struct {
		name, body, want string
		wantErr          bool
	}{
		{"set", `{"image_path":"open"}`, "open", false},
		{"cleared", `{"image_path":""}`, "", false},
		{"players can't open it", `{"image_path":"pic-hidden"}`, "before", true},
		{"check fails", `{"image_path":"pic-broken"}`, "before", true},
		{"no field", `{}`, "before", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			saved := false
			h := recapHandler("<p>a</p>", &saved)
			store := stubNightPictures{"s1": "before"}
			h.SetNightPictures(store, stubAudience{})
			c, _ := recapCtx(campaigns.RoleScribe, false, http.MethodPut, tt.body)
			if err := h.SetNightPictureAPI(c); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v", err, tt.wantErr)
			}
			if store["s1"] != tt.want {
				t.Errorf("picture = %q, want %q", store["s1"], tt.want)
			}
		})
	}
}

// The logbook opens a night with its picture, leaves out one the table can't
// open, and draws a night without one as it always did.
func TestLogbook_Picture(t *testing.T) {
	for _, tt := range []struct {
		picture string
		want    bool
	}{{"open", true}, {"pic-hidden", false}, {"pic-broken", false}, {"", false}} {
		for _, role := range []campaigns.Role{campaigns.RolePlayer, campaigns.RoleOwner} {
			h := NewHandler(NewSessionService(&mockSessionRepo{findByIDFn: func(_ context.Context, id string) (*Session, error) {
				return &Session{ID: id, CampaignID: "camp-1", Status: StatusPlanned}, nil
			}}, nil, &stubEntityVisibility{}))
			h.SetMentionHider(recapSeesOnly{})
			h.SetLogbook(stubLogbook{{ID: "s1", Name: "Low tide", Date: "2000-11-21", RecapHTML: "<p>a</p>", PictureID: tt.picture}}, &stubLogbookPages{})
			h.SetNightPictures(stubNightPictures{}, stubAudience{})
			c, rec := recapCtx(role, false, http.MethodGet, "")
			if err := h.Logbook(c); err != nil {
				t.Fatal(err)
			}
			body := rec.Body.String()
			if got := strings.Contains(body, `class="lb-open"`); got != tt.want {
				t.Errorf("picture %q as role %d: drawn %v, want %v", tt.picture, role, got, tt.want)
			}
			if tt.picture != "" && !tt.want && strings.Contains(body, tt.picture) {
				t.Errorf("a picture left out is still named: %q", tt.picture)
			}
			if strings.Count(body, `id="lb-h-s1"`) != 1 {
				t.Error("a night has one name")
			}
		}
	}
}

// The night's own page, which a Scribe reads, doesn't draw a picture players
// may not see, nor name it.
func TestNightPictureBox_Hidden(t *testing.T) {
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}}
	for _, hidden := range []bool{true, false} {
		var b strings.Builder
		if err := nightPictureBox(cc, "s1", nightPictureView{ID: "pic-1", Hidden: hidden}, "").Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(b.String(), "pic-1"); got == hidden {
			t.Errorf("hidden %v: the page names the picture = %v", hidden, got)
		}
		if !strings.Contains(b.String(), "Take it off") {
			t.Errorf("hidden %v: the picture can't be taken off", hidden)
		}
	}
}
