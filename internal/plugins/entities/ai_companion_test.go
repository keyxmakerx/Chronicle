package entities

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// aiCompanionPages finds pages by name; hidden ones read as unseen.
type aiCompanionPages struct {
	EntityService
	byID   map[string]*Entity
	hidden map[string]bool
}

func (p aiCompanionPages) GetByNameSlug(_ context.Context, _, slug string) (*Entity, error) {
	for _, e := range p.byID {
		if Slugify(e.Name) == slug {
			return e, nil
		}
	}
	return nil, apperror.NewNotFound("entity not found")
}

func (p aiCompanionPages) GetByID(_ context.Context, id string) (*Entity, error) {
	return p.byID[id], nil
}

func (p aiCompanionPages) CheckEntityAccess(_ context.Context, id string, _ int, _ string) (*EffectivePermission, error) {
	return &EffectivePermission{CanView: !p.hidden[id]}, nil
}

// aiCompanionSvc keeps ties in a map and refuses what refuse names.
type aiCompanionSvc struct {
	CompanionService
	links  map[string]string
	refuse string
	tied   []string
}

func (s *aiCompanionSvc) CompanionsAvailable() bool { return true }
func (s *aiCompanionSvc) CompanionHero(_ context.Context, id string) (string, bool, error) {
	h, ok := s.links[id]
	return h, ok, nil
}
func (s *aiCompanionSvc) CheckCompanionTie(context.Context, string, string, *string) error {
	if s.refuse != "" {
		return apperror.NewBadRequest(s.refuse)
	}
	return nil
}
func (s *aiCompanionSvc) TieCompanion(_ context.Context, _, companionID string, heroID *string, _ string) (*CompanionTie, error) {
	if heroID == nil {
		delete(s.links, companionID)
		s.tied = append(s.tied, companionID+"→none")
		return nil, nil
	}
	s.links[companionID] = *heroID
	s.tied = append(s.tied, companionID+"→"+*heroID)
	return &CompanionTie{CompanionID: companionID, HeroID: *heroID}, nil
}

func TestAICompanion(t *testing.T) {
	player := "p1"
	pages := aiCompanionPages{byID: map[string]*Entity{
		"tyne":  {ID: "tyne", CampaignID: "c1", Name: "Tyne", OwnerUserID: &player},
		"ash":   {ID: "ash", CampaignID: "c1", Name: "Ash"},
		"wolf":  {ID: "wolf", CampaignID: "c1", Name: "Grey Wolf"},
		"cat":   {ID: "cat", CampaignID: "c1", Name: "Cat"},
		"vault": {ID: "vault", CampaignID: "c1", Name: "Vault"},
	}, hidden: map[string]bool{"vault": true}}
	director := aiplug.Actor{UserID: "dm", Role: 3}
	rec := func(action, name string, fields map[string]any) aiplug.Record {
		if fields == nil {
			fields = map[string]any{}
		}
		fields["kind"] = "companion"
		return aiplug.Record{Kind: "companion", Action: action, Name: name, Fields: fields}
	}
	cases := []struct {
		name    string
		a       aiplug.Actor
		rec     aiplug.Record
		refuse  string
		summary string
		warn    string
		err     string
	}{
		{name: "ties a page to a hero", rec: rec("create", "Grey Wolf", map[string]any{"hero": "Tyne"}),
			summary: `ties "Grey Wolf" to Tyne as their companion`, warn: "becomes the page's owner"},
		{name: "a hero with no player says who gets it", rec: rec("create", "Grey Wolf", map[string]any{"hero": "Ash"}),
			summary: `ties "Grey Wolf" to Ash as their companion`, warn: "whoever claims the hero"},
		{name: "a new hero moves it", rec: rec("update", "Cat", map[string]any{"hero": "Ash"}), summary: `moves "Cat" to Ash as their companion`},
		{name: "already that hero's", rec: rec("update", "Cat", map[string]any{"hero": "Tyne"}), err: `"Cat" is already Tyne's companion`},
		{name: "none unties", rec: rec("update", "Cat", map[string]any{"hero": "none"}), summary: `unties "Cat" from Tyne`, warn: "loses its owner"},
		{name: "untying a page that is no companion", rec: rec("update", "Grey Wolf", map[string]any{"hero": "none"}), err: "is not anyone's companion"},
		{name: "the service's rule is the refusal", rec: rec("create", "Grey Wolf", map[string]any{"hero": "Tyne"}),
			refuse: "show this page to players before tying it to a hero", err: "show this page to players"},
		{name: "a hero the key cannot see reads as none", rec: rec("create", "Grey Wolf", map[string]any{"hero": "Vault"}), err: `no page called "Vault" for the hero`},
		{name: "a companion that is not a page", rec: rec("create", "Nobody", map[string]any{"hero": "Tyne"}), err: `no page called "Nobody"`},
		{name: "hero is needed", rec: rec("create", "Grey Wolf", nil), err: "needs `hero`"},
		{name: "delete is refused", rec: rec("delete", "Cat", nil), err: "`hero: none`"},
		{name: "another key is refused", rec: rec("create", "Grey Wolf", map[string]any{"hero": "Tyne", "owner": "p1"}), err: "remove `owner`"},
		{name: "a player's key", a: aiplug.Actor{UserID: "p1", Role: 1, ReadsOwnNotes: true}, rec: rec("create", "Grey Wolf", map[string]any{"hero": "Tyne"}), err: "only the Director team"},
		{name: "the what-players-see key", a: aiplug.Actor{UserID: "dm", Role: 1}, rec: rec("create", "Grey Wolf", map[string]any{"hero": "Tyne"}), err: "only the Director team"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &aiCompanionSvc{links: map[string]string{"cat": "tyne"}, refuse: tc.refuse}
			k := NewAICompanion(pages, svc)
			a := tc.a
			if a == (aiplug.Actor{}) {
				a = director
			}
			p := k.Plan(context.Background(), "c1", a, tc.rec)
			if tc.err != "" {
				if !strings.Contains(p.Error, tc.err) {
					t.Fatalf("plan = %+v, want error %q", p, tc.err)
				}
				if err := k.Apply(context.Background(), "c1", a, tc.rec); err == nil || len(svc.tied) != 0 {
					t.Errorf("a refused row was applied: %v %v", err, svc.tied)
				}
				return
			}
			if p.Error != "" || p.Summary != tc.summary {
				t.Fatalf("plan = %+v, want %q", p, tc.summary)
			}
			if tc.warn != "" && (len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], tc.warn)) {
				t.Errorf("warnings = %v, want %q", p.Warnings, tc.warn)
			}
			if err := k.Apply(context.Background(), "c1", a, tc.rec); err != nil || len(svc.tied) != 1 {
				t.Errorf("apply = %v, ties = %v", err, svc.tied)
			}
		})
	}
	k := NewAICompanion(pages, &aiCompanionSvc{})
	if strings.Count(k.Doc(), "```") != 2 || k.Brief() == "" {
		t.Error("the format needs one example and a brief")
	}
}
