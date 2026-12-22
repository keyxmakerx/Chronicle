package records

import (
	"context"
	"strings"
	"testing"
)

type fakeRoads struct {
	roads   []RoadRef
	created []RoadInput
	updated map[string]RoadInput
	deleted []string
}

func (f *fakeRoads) ListRoads(context.Context, string, Actor) ([]RoadRef, error) { return f.roads, nil }
func (f *fakeRoads) CreateRoad(_ context.Context, _ string, _ Actor, in RoadInput) error {
	f.created = append(f.created, in)
	return nil
}
func (f *fakeRoads) UpdateRoad(_ context.Context, _, id string, _ Actor, in RoadInput) error {
	if f.updated == nil {
		f.updated = map[string]RoadInput{}
	}
	f.updated[id] = in
	return nil
}
func (f *fakeRoads) DeleteRoad(_ context.Context, _, id string, _ Actor) error {
	f.deleted = append(f.deleted, id)
	return nil
}

func roadFixture() (*fakeRoads, *fakeMaps, MapRoadKind) {
	m := &fakeMaps{
		maps: []MapRef{{ID: "m-other", CampaignID: "other", Name: "Elsewhere"}, {ID: "m1", CampaignID: camp, Name: "Grimvale"}},
		pins: []PinRef{{ID: "p1", Name: "Oakhold", X: 10, Y: 20}, {ID: "p2", Name: "Millbrook", X: 40, Y: 30}, {ID: "p3", Name: "Harbor", X: 80, Y: 15}},
	}
	r := &fakeRoads{roads: []RoadRef{{ID: "r1", Kind: "road", Name: "King's Road", Stops: []SketchPoint{{X: 10, Y: 20}, {X: 80, Y: 15}}}}}
	return r, m, MapRoadKind{Svc: r, Maps: m}
}

func TestMapRoadKind_Create(t *testing.T) {
	r, _, k := roadFixture()
	ctx := context.Background()
	body := "Oakhold\n- Millbrook\n# a note\n62.5,40\nHarbor\n"
	row := rec("road", ActionCreate, "Coast Road", map[string]any{"map": "Grimvale", "kind_of_road": "Sea lane"}, body)
	p := k.Plan(ctx, camp, owner, row)
	if p.Error != "" {
		t.Fatal(p.Error)
	}
	if p.Summary != "a sea lane on the Grimvale map through Oakhold → Millbrook → 62.5,40 → Harbor, players see it" {
		t.Errorf("summary = %q", p.Summary)
	}
	if err := k.Apply(ctx, camp, owner, row); err != nil {
		t.Fatal(err)
	}
	got := r.created[0]
	if *got.Kind != "sea_lane" || *got.Name != "Coast Road" || len(got.Stops) != 4 || got.Stops[2] != (SketchPoint{X: 62.5, Y: 40}) || got.Stops[1] != (SketchPoint{X: 40, Y: 30}) {
		t.Errorf("created %+v", got)
	}
	// No kind means a road.
	if err := k.Apply(ctx, camp, owner, rec("road", ActionCreate, "Plain", map[string]any{"map": "Grimvale"}, "Oakhold\nHarbor")); err != nil || *r.created[1].Kind != "road" {
		t.Errorf("default kind: err=%v kind=%v", err, r.created[1].Kind)
	}
}

func TestMapRoadKind_Refusals(t *testing.T) {
	_, _, k := roadFixture()
	ctx := context.Background()
	cases := []struct {
		name string
		a    Actor
		row  Record
		want string
	}{
		{"another campaign's map", owner, rec("road", ActionCreate, "R", map[string]any{"map": "Elsewhere"}, "1,1\n2,2"), "no map called"},
		{"unknown pin", owner, rec("road", ActionCreate, "R", map[string]any{"map": "Grimvale"}, "Oakhold\nNowhere"), "no pin called"},
		{"one stop", owner, rec("road", ActionCreate, "R", map[string]any{"map": "Grimvale"}, "Oakhold"), "at least 2 different stops"},
		{"one pin twice", owner, rec("road", ActionCreate, "R", map[string]any{"map": "Grimvale"}, "Oakhold\nOakhold"), "at least 2 different stops"},
		{"no stops", owner, rec("road", ActionCreate, "R", map[string]any{"map": "Grimvale"}, ""), "needs its stops"},
		{"off the map", owner, rec("road", ActionCreate, "R", map[string]any{"map": "Grimvale"}, "Oakhold\n140,3"), "no pin called"},
		{"bad kind", owner, rec("road", ActionCreate, "R", map[string]any{"map": "Grimvale", "kind_of_road": "canal"}, "Oakhold\nHarbor"), "road, trail, river route or sea lane"},
		{"player hides", player, rec("road", ActionCreate, "R", map[string]any{"map": "Grimvale", "visibility": "dm_only"}, "Oakhold\nHarbor"), "only the owner or a co-DM"},
		{"update a missing road", owner, rec("road", ActionUpdate, "Nope", map[string]any{"map": "Grimvale"}, ""), "no road called"},
		{"name too long", owner, rec("road", ActionCreate, strings.Repeat("a", 81), map[string]any{"map": "Grimvale"}, "Oakhold\nHarbor"), "at most 80"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := k.Plan(ctx, camp, tc.a, tc.row)
			if !strings.Contains(p.Error, tc.want) {
				t.Errorf("error = %q, want it to mention %q", p.Error, tc.want)
			}
		})
	}
}

func TestMapRoadKind_UpdateAndDelete(t *testing.T) {
	r, _, k := roadFixture()
	ctx := context.Background()
	row := rec("road", ActionUpdate, "king's road", map[string]any{"map": "Grimvale", "kind_of_road": "trail", "rename_to": "Old Road", "visibility": "dm_only"}, "Oakhold\nMillbrook\nHarbor")
	p := k.Plan(ctx, camp, owner, row)
	if p.Summary != "on the Grimvale map, makes it a trail, renames it \"Old Road\", runs it through Oakhold → Millbrook → Harbor, hides it from players" {
		t.Errorf("summary = %q (err %q)", p.Summary, p.Error)
	}
	if err := k.Apply(ctx, camp, owner, row); err != nil {
		t.Fatal(err)
	}
	u := r.updated["r1"]
	if *u.Kind != "trail" || *u.Name != "Old Road" || *u.Visibility != "dm_only" || len(u.Stops) != 3 {
		t.Errorf("updated %+v", u)
	}
	// No body keeps the stops.
	if err := k.Apply(ctx, camp, owner, rec("road", ActionUpdate, "King's Road", map[string]any{"map": "Grimvale", "kind_of_road": "road"}, "")); err != nil || r.updated["r1"].Stops != nil {
		t.Errorf("a kind-only update touched the stops: %+v err=%v", r.updated["r1"], err)
	}
	if p := k.Plan(ctx, camp, owner, rec("road", ActionUpdate, "King's Road", map[string]any{"map": "Grimvale", "kind_of_road": "road"}, "")); p.Summary != "changes nothing on \"King's Road\"" {
		t.Errorf("summary = %q", p.Summary)
	}
	if err := k.Apply(ctx, camp, owner, rec("road", ActionDelete, "King's Road", map[string]any{"map": "Grimvale"}, "")); err != nil || len(r.deleted) != 1 || r.deleted[0] != "r1" {
		t.Errorf("delete: err=%v deleted=%v", err, r.deleted)
	}
}

func TestRoadsText(t *testing.T) {
	r, m, _ := roadFixture()
	r.roads = append(r.roads, RoadRef{ID: "r2", Kind: "river_route", Name: "Mill Run", Stops: []SketchPoint{{X: 40, Y: 30}, {X: 55.5, Y: 60}}, DMOnly: true},
		RoadRef{ID: "r3", Kind: "trail", Stops: []SketchPoint{{X: 10, Y: 20}, {X: 40, Y: 30}}})
	got := roadsText("Grimvale", r.roads, m.pins, true)
	for _, want := range []string{
		"## Roads on Grimvale (3)",
		"name: King's Road\nkind_of_road: road\n---\nOakhold\nHarbor\n",
		"name: Mill Run\nkind_of_road: river route\nvisibility: dm_only\n---\nMillbrook\n55.5,60\n",
		"- An unnamed trail through Oakhold → Millbrook",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(roadsText("Grimvale", r.roads, m.pins, false), "dm_only") {
		t.Error("a player's answer says which roads are hidden")
	}
	if roadsText("Grimvale", nil, nil, true) != "" {
		t.Error("a map with no roads gets a heading")
	}
}
