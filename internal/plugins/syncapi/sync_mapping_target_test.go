package syncapi

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// targetsIn says which "<type>:<id>" targets exist in the campaign.
type targetsIn map[string]bool

func (t targetsIn) TargetInCampaign(_ context.Context, _, typ, id string) (bool, error) {
	return t[typ+":"+id], nil
}

// A mapping may only point at this campaign's own page or map; nothing is
// written for another campaign's.
func TestCreateMapping_RefusesTargetsFromAnotherCampaign(t *testing.T) {
	for _, tt := range []struct {
		name    string
		typ, id string
		wantErr bool
	}{
		{"own page", "entity", "e-own", false},
		{"own map", "map", "m-own", false},
		{"another campaign's page", "entity", "e-other", true},
		{"another campaign's map", "map", "m-other", true},
		{"page id padded with spaces", "entity", " e-other ", true},
		{"types with no page name are not checked", "marker", "mk-any", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			created := false
			repo := &recordingCreateRepo{onCreate: func() { created = true }}
			svc := NewSyncMappingService(repo).(*syncMappingService)
			svc.SetTargetChecker(targetsIn{"entity:e-own": true, "map:m-own": true})
			_, err := svc.CreateMapping(context.Background(), "camp-1", CreateSyncMappingInput{
				ChronicleType: tt.typ, ChronicleID: tt.id, ExternalSystem: "foundry", ExternalID: "x1",
			})
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			var ae *apperror.AppError
			if !errors.As(err, &ae) || ae.Code != http.StatusNotFound {
				t.Fatalf("err = %v, want 404", err)
			}
			if created {
				t.Error("a refused mapping was written")
			}
		})
	}
}

type recordingCreateRepo struct {
	SyncMappingRepository
	onCreate func()
}

func (r *recordingCreateRepo) FindByChronicle(context.Context, string, string, string, string) (*SyncMapping, error) {
	return nil, nil
}
func (r *recordingCreateRepo) Create(context.Context, *SyncMapping) error { r.onCreate(); return nil }

// The owner dashboard's name joins stay inside the mapping's campaign.
func TestListMappingsWithNames_JoinsScopedToCampaign(t *testing.T) {
	src, err := readFile("sync_repository.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"sm.chronicle_id = e.id AND e.campaign_id = sm.campaign_id", "sm.chronicle_id = m.id AND m.campaign_id = sm.campaign_id"} {
		if n := strings.Count(src, want); n != 2 {
			t.Errorf("%q appears %d times, want 2 (count and list queries)", want, n)
		}
	}
}

func readFile(name string) (string, error) {
	b, err := os.ReadFile(name)
	return string(b), err
}
