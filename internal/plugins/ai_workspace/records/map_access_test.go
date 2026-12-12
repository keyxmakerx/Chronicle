package records

import (
	"context"
	"strings"
	"testing"
)

type fakeMapAccess struct {
	owners map[string]bool
	maps   []MapRef
	who    map[string]string
	set    []string
}

func (f *fakeMapAccess) IsOwner(_ context.Context, _, userID string) (bool, error) {
	return f.owners[userID], nil
}
func (f *fakeMapAccess) ListMaps(context.Context, string) ([]MapRef, error) { return f.maps, nil }
func (f *fakeMapAccess) DrawWho(_ context.Context, _, id string) (string, error) {
	return f.who[id], nil
}
func (f *fakeMapAccess) SetDrawWho(_ context.Context, _, id, who string) error {
	f.set = append(f.set, id+"="+who)
	return nil
}

func TestMapAccessKind(t *testing.T) {
	scribe := Actor{UserID: "sc", Role: 2}
	// A co-DM reads as an owner's role but does not own the campaign.
	coDM := Actor{UserID: "co", Role: 3}
	cases := []struct {
		name    string
		actor   Actor
		action  string
		mapName string
		fields  map[string]any
		wantErr string
		summary string
		set     string
	}{
		{name: "owner limits drawing", actor: owner, action: ActionUpdate, mapName: "imix", fields: map[string]any{"drawers": "owners"}, summary: "only owners draw", set: "m1=owners"},
		{name: "owner lets scribes draw", actor: owner, action: ActionUpdate, mapName: "Coast", fields: map[string]any{"drawers": "Scribes"}, summary: "owners and scribes draw", set: "m2=scribes"},
		{name: "already as written", actor: owner, action: ActionUpdate, mapName: "Imix", fields: map[string]any{"drawers": "scribes"}, summary: "changes nothing"},
		{name: "co-DM refused", actor: coDM, action: ActionUpdate, mapName: "Imix", fields: map[string]any{"drawers": "owners"}, wantErr: "only the campaign's owner"},
		{name: "scribe refused", actor: scribe, action: ActionUpdate, mapName: "Imix", fields: map[string]any{"drawers": "owners"}, wantErr: "only the campaign's owner"},
		{name: "owner's players-view key refused", actor: Actor{UserID: "owner", Role: 1}, action: ActionUpdate, mapName: "Imix", fields: map[string]any{"drawers": "owners"}, wantErr: "only the campaign's owner"},
		{name: "player refused", actor: player, action: ActionUpdate, mapName: "Imix", fields: map[string]any{"drawers": "owners"}, wantErr: "only the campaign's owner"},
		{name: "bad value", actor: owner, action: ActionUpdate, mapName: "Imix", fields: map[string]any{"drawers": "everyone"}, wantErr: "drawers is owners"},
		{name: "no key", actor: owner, action: ActionUpdate, mapName: "Imix", wantErr: "need a key to change"},
		{name: "create refused", actor: owner, action: ActionCreate, mapName: "Imix", fields: map[string]any{"drawers": "owners"}, wantErr: "action: update"},
		{name: "unknown map", actor: owner, action: ActionUpdate, mapName: "Nowhere", fields: map[string]any{"drawers": "owners"}, wantErr: "no map called"},
		{name: "two maps share a name", actor: owner, action: ActionUpdate, mapName: "Twin", fields: map[string]any{"drawers": "owners"}, wantErr: "more than one map"},
		{name: "no name", actor: owner, action: ActionUpdate, mapName: "", fields: map[string]any{"drawers": "owners"}, wantErr: "need the map's `name`"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeMapAccess{
				owners: map[string]bool{"owner": true},
				maps: []MapRef{{ID: "m1", CampaignID: camp, Name: "Imix"}, {ID: "m2", CampaignID: camp, Name: "Coast"},
					{ID: "m3", CampaignID: camp, Name: "Twin"}, {ID: "m4", CampaignID: camp, Name: "Twin"}, {ID: "x", CampaignID: "other", Name: "Nowhere"}},
				who: map[string]string{"m1": "scribes", "m2": "owners"},
			}
			k := MapAccessKind{Svc: f}
			r := rec("map-settings", c.action, c.mapName, c.fields, "")
			p := k.Plan(context.Background(), camp, c.actor, r)
			err := k.Apply(context.Background(), camp, c.actor, r)
			if c.wantErr != "" {
				if !strings.Contains(p.Error, c.wantErr) || err == nil || len(f.set) != 0 {
					t.Fatalf("plan %+v, apply %v, wrote %v; want refusal %q", p, err, f.set, c.wantErr)
				}
				return
			}
			if p.Error != "" || err != nil || !strings.Contains(p.Summary, c.summary) {
				t.Fatalf("plan %+v, apply %v; want %q", p, err, c.summary)
			}
			if got := strings.Join(f.set, ","); got != c.set {
				t.Errorf("wrote %q, want %q", got, c.set)
			}
		})
	}
}
