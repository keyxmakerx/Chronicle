package syncapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// viewableLister stands in for the media server's per-picture rule: the
// files it lists are the ones the member may open.
type viewableLister struct {
	user  string
	files []media.MediaFile
}

func (v *viewableLister) MemberCanOpen(_ context.Context, file *media.MediaFile, userID string) (bool, error) {
	v.user = userID
	for _, f := range v.files {
		if f.ID == file.ID {
			return true, nil
		}
	}
	return false, nil
}

func (v *viewableLister) ListViewableMedia(_ context.Context, _, userID string, _ []string, _, _ int) ([]media.MediaFile, int, error) {
	v.user = userID
	return v.files, len(v.files), nil
}

// A session caller below Director is listed only what the media server's
// per-picture rule returns, never the plain campaign list; a stored key (the
// owner's) keeps the plain list.
func TestListMedia_SessionCallerUsesViewableList(t *testing.T) {
	tests := []struct {
		name    string
		keyID   int
		role    campaigns.Role
		want    []string
		viaRule bool
	}{
		{"scribe session", synthKeySessionID, campaigns.RoleScribe, []string{"ok"}, true},
		{"stored key", 42, campaigns.RoleScribe, []string{"ok", "secret"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _, key := cardFixture(tt.role, &fakeCardGuard{})
			key.ID = tt.keyID
			svc := h.mediaSvc.(*listSvc)
			svc.files = []media.MediaFile{{ID: "ok", CampaignID: cardCampaign()}, {ID: "secret", CampaignID: cardCampaign()}}
			l := &viewableLister{files: svc.files[:1]}
			h.SetViewableMediaLister(l)
			c, rec := newRoleContext(key)
			if err := h.ListMedia(c); err != nil {
				t.Fatal(err)
			}
			ids, _ := listedIDs(t, rec.Body.Bytes())
			if len(ids) != len(tt.want) {
				t.Fatalf("listed %v, want %v", ids, tt.want)
			}
			if (l.user == "u") != tt.viaRule {
				t.Errorf("per-picture rule used = %v, want %v", l.user == "u", tt.viaRule)
			}
		})
	}
}

// A session caller below Director looking one file up by id is answered only
// for a file the per-picture rule lets them open: the answer's link works
// without a cookie, so it must not stand in for the media server's check. A
// stored key (the owner's) and an unwired rule are pinned too.
func TestGetMedia_SessionCallerNeedsThePictureRule(t *testing.T) {
	tests := []struct {
		name   string
		keyID  int
		role   campaigns.Role
		wire   bool
		id     string
		wantOK bool
	}{
		{"scribe, picture they may open", synthKeySessionID, campaigns.RoleScribe, true, "ok", true},
		{"scribe, picture only on a hidden page", synthKeySessionID, campaigns.RoleScribe, true, "secret", false},
		{"scribe, rule not wired", synthKeySessionID, campaigns.RoleScribe, false, "ok", false},
		{"stored key", 42, campaigns.RoleScribe, true, "secret", true},
		{"owner session", synthKeySessionID, campaigns.RoleOwner, true, "secret", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, svc, key := cardFixture(tt.role, &fakeCardGuard{})
			key.ID = tt.keyID
			svc.byID = map[string]*media.MediaFile{
				"ok":     {ID: "ok", CampaignID: cardCampaign(), MimeType: "image/png"},
				"secret": {ID: "secret", CampaignID: cardCampaign(), MimeType: "image/png"},
			}
			if tt.wire {
				h.SetViewableMediaLister(&viewableLister{files: []media.MediaFile{{ID: "ok"}}})
			}
			c, rec := newRoleContext(key)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "mediaID", Value: tt.id}})
			err := h.GetMedia(c)
			if gotOK := err == nil && rec.Code == http.StatusOK; gotOK != tt.wantOK {
				t.Errorf("answered (err=%v, code=%d), want ok=%v", err, rec.Code, tt.wantOK)
			}
		})
	}
}
