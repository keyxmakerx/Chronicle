// bestiary_import_visibility_test.go pins that
// bestiaryEntityCreatorAdapter.CreateFromStatblock sets IsPrivate from the
// campaign's DefaultVisibility setting: the bestiary plugin's EntityCreator
// interface has no is_private parameter or per-import visibility control, so
// the campaign default is the only input there is. Omitting it would import
// every creature visible to players even in a "DM Only" campaign.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// stubImportEntitySvc captures the CreateEntityInput the adapter builds.
type stubImportEntitySvc struct {
	entities.EntityService
	created []entities.CreateEntityInput
}

func (s *stubImportEntitySvc) GetEntityTypesByPresetCategory(_ context.Context, campaignID, _ string) ([]entities.EntityType, error) {
	return []entities.EntityType{{ID: 5, CampaignID: campaignID, Slug: "creature", Enabled: true}}, nil
}

func (s *stubImportEntitySvc) Create(_ context.Context, campaignID, _ string, input entities.CreateEntityInput) (*entities.Entity, error) {
	s.created = append(s.created, input)
	return &entities.Entity{ID: "ent-new", CampaignID: campaignID, Name: input.Name}, nil
}

// stubImportCampaignSvc serves a campaign whose settings JSON carries the
// default_visibility under test, or an error to exercise the fail-closed path.
type stubImportCampaignSvc struct {
	campaigns.CampaignService
	defaultVis string
	err        error
	nilCamp    bool
	role       campaigns.Role // the importer's role; zero means owner
	granted    bool           // the importer holds the DM grant
}

func (s *stubImportCampaignSvc) GetMember(_ context.Context, campaignID, userID string) (*campaigns.CampaignMember, error) {
	if s.err != nil {
		return nil, s.err
	}
	role := s.role
	if role == 0 {
		role = campaigns.RoleOwner
	}
	return &campaigns.CampaignMember{CampaignID: campaignID, UserID: userID, Role: role}, nil
}

func (s *stubImportCampaignSvc) IsUserDmGranted(context.Context, string, string) (bool, error) {
	return s.granted, s.err
}

func (s *stubImportCampaignSvc) GetByID(_ context.Context, id string) (*campaigns.Campaign, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.nilCamp {
		return nil, nil
	}
	settings := "{}"
	if s.defaultVis != "" {
		settings = `{"default_visibility":"` + s.defaultVis + `"}`
	}
	return &campaigns.Campaign{ID: id, Name: "Test", Settings: settings}, nil
}

func TestBestiaryImport_HonoursCampaignDefaultVisibility(t *testing.T) {
	cases := []struct {
		name       string
		defaultVis string
		want       bool
		why        string
	}{
		{
			name:       "dm_only default imports the creature hidden",
			defaultVis: "dm_only",
			want:       true,
			why:        "an imported boss statblock must not be visible to the party the moment it lands",
		},
		{
			name:       "private default imports the creature hidden",
			defaultVis: "private",
			want:       true,
			why:        "\"private\" is the other value the campaign settings page writes",
		},
		{
			name:       "no default leaves the import public",
			defaultVis: "",
			want:       false,
			why:        "a campaign that never set the default keeps today's behaviour",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			esvc := &stubImportEntitySvc{}
			a := &bestiaryEntityCreatorAdapter{
				svc:         esvc,
				campaignSvc: &stubImportCampaignSvc{defaultVis: tc.defaultVis},
			}

			id, err := a.CreateFromStatblock(context.Background(), "camp-1", "user-1", "Goblin Boss", "",
				json.RawMessage(`{"hp":21}`))
			if err != nil {
				t.Fatalf("CreateFromStatblock: %v", err)
			}
			if id != "ent-new" {
				t.Fatalf("returned id = %q, want ent-new", id)
			}
			if len(esvc.created) != 1 {
				t.Fatalf("expected 1 Create call, got %d", len(esvc.created))
			}
			if got := esvc.created[0].IsPrivate; got != tc.want {
				t.Errorf("IsPrivate = %v, want %v — %s", got, tc.want, tc.why)
			}
		})
	}
}

// An unreadable campaign must not fall open. The import still succeeds — a
// transient settings read failure is no reason to break creature import —
// but it succeeds HIDDEN, because an unknown default cannot justify
// publishing. Over-hiding is a toggle away; a leak is not recoverable.
func TestBestiaryImport_UnreadableCampaignFailsClosed(t *testing.T) {
	cases := []struct {
		name string
		svc  *stubImportCampaignSvc
	}{
		{"settings read errors", &stubImportCampaignSvc{err: errors.New("db down")}},
		{"campaign not found", &stubImportCampaignSvc{nilCamp: true}},
		{"no campaign service wired", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			esvc := &stubImportEntitySvc{}
			a := &bestiaryEntityCreatorAdapter{svc: esvc}
			if tc.svc != nil {
				a.campaignSvc = tc.svc
			}

			if _, err := a.CreateFromStatblock(context.Background(), "camp-1", "user-1", "Goblin Boss", "",
				json.RawMessage(`{"hp":21}`)); err != nil {
				t.Fatalf("CreateFromStatblock: %v", err)
			}
			if len(esvc.created) != 1 {
				t.Fatalf("expected 1 Create call, got %d", len(esvc.created))
			}
			if !esvc.created[0].IsPrivate {
				t.Error("IsPrivate = false when the campaign default could not be read; an unknown default must fail closed, not publish")
			}
		})
	}
}

// A Scribe's import is open to players, whatever the category or campaign
// default says (ADR-070); a Co-DM's follows the defaults like the owner's.
func TestBestiaryImport_ScribeImportIsOpen(t *testing.T) {
	cases := []struct {
		name        string
		role        campaigns.Role
		granted     bool
		wantPrivate bool
		wantChosen  bool
	}{
		{"scribe", campaigns.RoleScribe, false, false, true},
		{"co-DM", campaigns.RoleScribe, true, true, false},
		{"owner", campaigns.RoleOwner, false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			esvc := &stubImportEntitySvc{}
			a := &bestiaryEntityCreatorAdapter{svc: esvc, campaignSvc: &stubImportCampaignSvc{defaultVis: "dm_only", role: tc.role, granted: tc.granted}}
			if _, err := a.CreateFromStatblock(context.Background(), "camp-1", "user-1", "Goblin Boss", "", json.RawMessage(`{"hp":21}`)); err != nil {
				t.Fatalf("CreateFromStatblock: %v", err)
			}
			got := esvc.created[0]
			if got.IsPrivate != tc.wantPrivate || got.PrivacyChosen != tc.wantChosen {
				t.Errorf("IsPrivate=%v PrivacyChosen=%v, want %v %v", got.IsPrivate, got.PrivacyChosen, tc.wantPrivate, tc.wantChosen)
			}
		})
	}
}
