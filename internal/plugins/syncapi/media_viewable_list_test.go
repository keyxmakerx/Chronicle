package syncapi

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// viewableLister stands in for the media server's per-picture rule.
type viewableLister struct {
	user  string
	files []media.MediaFile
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
