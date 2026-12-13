package records

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// fakePeople serves members and a campaign's settings, and records writes.
type fakePeople struct {
	members    []campaigns.CampaignMember
	grants     []string
	visibility string
	setUser    string
	setAccess  string
	setVis     *string
}

func (f *fakePeople) GetMember(_ context.Context, _, u string) (*campaigns.CampaignMember, error) {
	for i := range f.members {
		if f.members[i].UserID == u {
			return &f.members[i], nil
		}
	}
	return nil, nil
}
func (f *fakePeople) ListMembers(context.Context, string) ([]campaigns.CampaignMember, error) {
	return f.members, nil
}
func (f *fakePeople) GetByID(context.Context, string) (*campaigns.Campaign, error) {
	b, _ := json.Marshal(campaigns.CampaignSettings{DmGrantIDs: f.grants, DefaultVisibility: f.visibility})
	return &campaigns.Campaign{ID: "c1", Settings: string(b)}, nil
}
func (f *fakePeople) SetMemberAccess(_ context.Context, _, u, access string) error {
	f.setUser, f.setAccess = u, access
	return nil
}
func (f *fakePeople) UpdateDefaultVisibility(_ context.Context, _, v string) error {
	f.setVis = &v
	return nil
}

func newPeople() *fakePeople {
	return &fakePeople{members: []campaigns.CampaignMember{
		{UserID: "own", Role: campaigns.RoleOwner, DisplayName: "Dana"},
		{UserID: "cod", Role: campaigns.RoleScribe, DisplayName: "Cody"},
		{UserID: "scr", Role: campaigns.RoleScribe, DisplayName: "Sam"},
		{UserID: "pat", Role: campaigns.RolePlayer, DisplayName: "Pat"},
		{UserID: "al1", Role: campaigns.RolePlayer, DisplayName: "Alex"},
		{UserID: "al2", Role: campaigns.RolePlayer, DisplayName: "alex"},
	}, grants: []string{"cod"}}
}

var (
	ownerActor = Actor{UserID: "own", Role: 3}
	codmActor  = Actor{UserID: "cod", Role: 3}
	scribeAct  = Actor{UserID: "scr", Role: 2}
	// The owner's "what players see" key: owner id, player role.
	playersViewActor = Actor{UserID: "own", Role: 1}
)

func TestMemberRoleKind(t *testing.T) {
	tests := []struct {
		name      string
		actor     Actor
		action    string
		fields    map[string]any
		wantErr   string
		wantPlan  string
		wantUser  string
		wantRight string
	}{
		{name: "owner makes a player a scribe", actor: ownerActor, fields: map[string]any{"name": "Pat", "role": "scribe"},
			wantPlan: "Pat becomes a Scribe", wantUser: "pat", wantRight: "scribe"},
		{name: "co-dm spelled with a space", actor: ownerActor, fields: map[string]any{"name": "pat", "role": "Co DM"},
			wantPlan: "Pat becomes a Co-DM", wantUser: "pat", wantRight: "codm"},
		{name: "scribe to player", actor: ownerActor, fields: map[string]any{"name": "Sam", "role": "player"},
			wantPlan: "Sam becomes a Player", wantUser: "scr", wantRight: "player"},
		{name: "already that role", actor: ownerActor, fields: map[string]any{"name": "Cody", "role": "co-dm"}, wantErr: "already a Co-DM"},
		{name: "never the owner", actor: ownerActor, fields: map[string]any{"name": "Dana", "role": "player"}, wantErr: "owns the campaign"},
		{name: "ambiguous name", actor: ownerActor, fields: map[string]any{"name": "Alex", "role": "scribe"}, wantErr: "more than one member"},
		{name: "unknown member", actor: ownerActor, fields: map[string]any{"name": "Zed", "role": "scribe"}, wantErr: "no member"},
		{name: "bad role", actor: ownerActor, fields: map[string]any{"name": "Pat", "role": "boss"}, wantErr: "`role:`"},
		{name: "no name", actor: ownerActor, fields: map[string]any{"role": "scribe"}, wantErr: "name the member"},
		{name: "create refused", actor: ownerActor, action: ActionCreate, fields: map[string]any{"name": "Pat", "role": "scribe"}, wantErr: "action: update"},
		{name: "co-dm refused", actor: codmActor, fields: map[string]any{"name": "Pat", "role": "scribe"}, wantErr: "only the campaign's owner"},
		{name: "scribe refused", actor: scribeAct, fields: map[string]any{"name": "Pat", "role": "scribe"}, wantErr: "only the campaign's owner"},
		{name: "players-view key refused", actor: playersViewActor, fields: map[string]any{"name": "Pat", "role": "scribe"}, wantErr: "only the campaign's owner"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newPeople()
			var audited []string
			k := MemberRoleKind{Svc: f, Audit: func(_ context.Context, campaignID, userID, action string, d map[string]any) {
				audited = append(audited, fmt.Sprintf("%s %s %s %v %v", campaignID, userID, action, d["target_user_id"], d["new_role"]))
			}}
			action := tc.action
			if action == "" {
				action = ActionUpdate
			}
			r := Record{Kind: k.Name(), Action: action, Fields: tc.fields}
			p := k.Plan(context.Background(), "c1", tc.actor, r)
			err := k.Apply(context.Background(), "c1", tc.actor, r)
			if tc.wantErr != "" {
				if !strings.Contains(p.Error, tc.wantErr) {
					t.Fatalf("Plan error = %q, want %q", p.Error, tc.wantErr)
				}
				if err == nil || f.setUser != "" || len(audited) != 0 {
					t.Errorf("Apply must refuse and write nothing: err=%v user=%q audit=%v", err, f.setUser, audited)
				}
				return
			}
			if p.Error != "" || p.Summary != tc.wantPlan {
				t.Fatalf("Plan = %+v, want summary %q", p, tc.wantPlan)
			}
			if err != nil || f.setUser != tc.wantUser || f.setAccess != tc.wantRight {
				t.Errorf("Apply wrote %q/%q (err %v), want %q/%q", f.setUser, f.setAccess, err, tc.wantUser, tc.wantRight)
			}
			// The People page's audit entry, written as the owner who applied it.
			want := fmt.Sprintf("c1 %s member.role_changed %s %s", tc.actor.UserID, tc.wantUser, tc.wantRight)
			if len(audited) != 1 || audited[0] != want {
				t.Errorf("audit = %v, want [%s]", audited, want)
			}
		})
	}
}

func TestMemberRoleKindExport(t *testing.T) {
	k := MemberRoleKind{Svc: newPeople()}
	out, err := k.Export(context.Background(), "c1", ownerActor)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"name: \"Cody\"\nrole: co-dm", "name: \"Sam\"\nrole: scribe", "name: \"Pat\"\nrole: player"} {
		if !strings.Contains(out, w) {
			t.Errorf("export lacks %q: %q", w, out)
		}
	}
	if strings.Contains(out, "Dana") {
		t.Error("the owner's own role is not listed")
	}
	for _, a := range []Actor{codmActor, scribeAct, playersViewActor} {
		if out, _ := k.Export(context.Background(), "c1", a); out != "" {
			t.Errorf("export for %+v must be empty, got %q", a, out)
		}
	}
}

func TestCampaignDefaultKind(t *testing.T) {
	tests := []struct {
		name     string
		actor    Actor
		stored   string
		newPages string
		wantErr  string
		wantPlan string
		wantVis  string
	}{
		{name: "hide new pages", actor: ownerActor, stored: "", newPages: "hidden", wantPlan: "start hidden", wantVis: "dm_only"},
		{name: "show new pages", actor: ownerActor, stored: "dm_only", newPages: "visible", wantPlan: "start visible", wantVis: ""},
		{name: "stored private reads as hidden", actor: ownerActor, stored: "private", newPages: "hidden", wantErr: "already start hidden"},
		{name: "already visible", actor: ownerActor, stored: "", newPages: "visible", wantErr: "already start visible"},
		{name: "bad word", actor: ownerActor, newPages: "secret", wantErr: "`new_pages:`"},
		{name: "co-dm refused", actor: codmActor, newPages: "hidden", wantErr: "only the campaign's owner"},
		{name: "scribe refused", actor: scribeAct, newPages: "hidden", wantErr: "only the campaign's owner"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newPeople()
			f.visibility = tc.stored
			k := CampaignDefaultKind{Svc: f}
			r := Record{Kind: k.Name(), Action: ActionUpdate, Fields: map[string]any{"new_pages": tc.newPages}}
			p := k.Plan(context.Background(), "c1", tc.actor, r)
			err := k.Apply(context.Background(), "c1", tc.actor, r)
			if tc.wantErr != "" {
				if !strings.Contains(p.Error, tc.wantErr) || err == nil || f.setVis != nil {
					t.Fatalf("Plan %q, Apply err %v, wrote %v; want refusal %q", p.Error, err, f.setVis, tc.wantErr)
				}
				return
			}
			if p.Error != "" || !strings.Contains(p.Summary, tc.wantPlan) {
				t.Fatalf("Plan = %+v, want %q", p, tc.wantPlan)
			}
			if err != nil || f.setVis == nil || *f.setVis != tc.wantVis {
				t.Errorf("Apply err %v wrote %v, want %q", err, f.setVis, tc.wantVis)
			}
		})
	}
	f := newPeople()
	f.visibility = "dm_only"
	out, _ := CampaignDefaultKind{Svc: f}.Export(context.Background(), "c1", ownerActor)
	if !strings.Contains(out, "new_pages: hidden") {
		t.Errorf("export = %q", out)
	}
	if out, _ := (CampaignDefaultKind{Svc: f}).Export(context.Background(), "c1", codmActor); out != "" {
		t.Errorf("a co-DM's export must be empty, got %q", out)
	}
}

type fakeNewPages struct {
	owner string
	types []entities.EntityType
	set   map[int]*bool
	wrote bool
}

func (f *fakeNewPages) IsOwner(_ context.Context, _, u string) (bool, error) {
	return u == f.owner, nil
}
func (f *fakeNewPages) Categories(context.Context, string) ([]entities.EntityType, error) {
	return f.types, nil
}
func (f *fakeNewPages) SetNewPagesHidden(_ context.Context, _ string, id int, h *bool) error {
	f.wrote = true
	f.set = map[int]*bool{id: h}
	return nil
}

func TestCategoryNewPagesKind(t *testing.T) {
	yes, no := true, false
	types := func() []entities.EntityType {
		return []entities.EntityType{
			{ID: 1, Name: "Monster", NamePlural: "Monsters", Slug: "monster"},
			{ID: 2, Name: "Place", NamePlural: "Places", Slug: "place", NewPagesHiddenSetting: &no},
			{ID: 3, Name: "Note", NamePlural: "Notes", Slug: "note", NewPagesHiddenSetting: &yes},
			{ID: 4, Name: "Item", NamePlural: "Things", Slug: "things-a"},
			{ID: 5, Name: "Thing", NamePlural: "Things", Slug: "things-b"},
		}
	}
	tests := []struct {
		name     string
		actor    Actor
		fields   map[string]any
		wantErr  string
		wantPlan string
		wantID   int
		wantVal  *bool
	}{
		{name: "show new places", actor: ownerActor, fields: map[string]any{"category": "places", "new_pages": "visible"}, wantErr: "already start visible"},
		{name: "hide new places", actor: ownerActor, fields: map[string]any{"category": "Places", "new_pages": "hidden"}, wantPlan: "start hidden", wantID: 2, wantVal: &yes},
		{name: "show new monsters", actor: ownerActor, fields: map[string]any{"category": "monster", "new_pages": "visible"}, wantPlan: "start visible", wantID: 1, wantVal: &no},
		{name: "back to default", actor: ownerActor, fields: map[string]any{"category": "Notes", "new_pages": "default"}, wantPlan: "built-in choice", wantID: 3, wantVal: nil},
		{name: "default already", actor: ownerActor, fields: map[string]any{"category": "Monsters", "new_pages": "default"}, wantErr: "already follow"},
		{name: "ambiguous name", actor: ownerActor, fields: map[string]any{"category": "Things", "new_pages": "visible"}, wantErr: "by its slug"},
		{name: "slug settles it", actor: ownerActor, fields: map[string]any{"category": "things-b", "new_pages": "visible"}, wantPlan: "start visible", wantID: 5, wantVal: &no},
		{name: "unknown", actor: ownerActor, fields: map[string]any{"category": "Spells", "new_pages": "hidden"}, wantErr: "no category called"},
		{name: "bad word", actor: ownerActor, fields: map[string]any{"category": "Places", "new_pages": "maybe"}, wantErr: "`new_pages:`"},
		{name: "co-dm refused", actor: codmActor, fields: map[string]any{"category": "Places", "new_pages": "hidden"}, wantErr: "only the campaign's owner"},
		{name: "scribe refused", actor: scribeAct, fields: map[string]any{"category": "Places", "new_pages": "hidden"}, wantErr: "only the campaign's owner"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeNewPages{owner: "own", types: types()}
			k := CategoryNewPagesKind{Svc: f}
			r := Record{Kind: k.Name(), Action: ActionUpdate, Fields: tc.fields}
			p := k.Plan(context.Background(), "c1", tc.actor, r)
			err := k.Apply(context.Background(), "c1", tc.actor, r)
			if tc.wantErr != "" {
				if !strings.Contains(p.Error, tc.wantErr) || err == nil || f.wrote {
					t.Fatalf("Plan %q, Apply err %v, wrote %v; want refusal %q", p.Error, err, f.wrote, tc.wantErr)
				}
				return
			}
			if p.Error != "" || !strings.Contains(p.Summary, tc.wantPlan) {
				t.Fatalf("Plan = %+v, want %q", p, tc.wantPlan)
			}
			got, ok := f.set[tc.wantID]
			if err != nil || !ok || (got == nil) != (tc.wantVal == nil) || (got != nil && *got != *tc.wantVal) {
				t.Errorf("Apply err %v wrote %v, want id %d value %v", err, f.set, tc.wantID, tc.wantVal)
			}
		})
	}
	out, _ := CategoryNewPagesKind{Svc: &fakeNewPages{owner: "own", types: types()}}.Export(context.Background(), "c1", ownerActor)
	if !strings.Contains(out, "category: \"Places\"\nnew_pages: visible") || !strings.Contains(out, "category: \"Monsters\"\nnew_pages: hidden") {
		t.Errorf("export = %q", out)
	}
}
