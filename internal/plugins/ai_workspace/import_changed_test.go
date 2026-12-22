package ai_workspace

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/connector"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// savedPages is a campaign whose one page was last saved at the given time.
type savedPages struct {
	hiddenPages
	saved time.Time
}

func (s *savedPages) GetBySlug(context.Context, string, string) (*entities.Entity, error) {
	return &entities.Entity{ID: "e1", CampaignID: "camp-1", Name: "Lyra Vance", Slug: "lyra-vance", EntityTypeID: 1, UpdatedAt: s.saved}, nil
}

func (s *savedPages) GetEntityTypeBySlug(context.Context, string, string) (*entities.EntityType, error) {
	return nil, nil
}

// A change to a page saved after the AI's request arrived says so.
func TestReviewWarnsWhenPageChangedSinceRequest(t *testing.T) {
	for _, tc := range []struct {
		name  string
		since time.Duration
		want  bool
	}{
		{"saved after", time.Hour, true},
		{"saved before", -time.Hour, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, repo, _, _ := requestRig(t)
			conn := &connector.Connection{ID: 1, CampaignID: "camp-1", CanAsk: true}
			svc := connector.NewService(repo, anyOwner{})
			q, err := svc.Ask(context.Background(), conn, "Lyra", "---\nname: Lyra Vance\naction: update\n---\n\nNew words.\n")
			if err != nil {
				t.Fatal(err)
			}
			stored, _ := repo.Request(context.Background(), "camp-1", repo.owner(), q.ID)
			h.SetImportLookup(&savedPages{saved: stored.CreatedAt.Add(tc.since)})
			rec := post(t, h.ParseImport, "/x", url.Values{"ai_request": {"3"}})
			got := strings.Contains(rec.Body.String(), "This page has changed since your AI sent this.")
			if got != tc.want {
				t.Errorf("warned = %v, want %v: %d %s", got, tc.want, rec.Code, rec.Body)
			}
		})
	}
}
