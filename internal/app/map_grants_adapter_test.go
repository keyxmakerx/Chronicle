package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
)

type grantsEntities struct {
	entities.EntityService
	owned map[string][]entities.Entity // user -> characters
}

func (g grantsEntities) ListByOwner(_ context.Context, _, user string) ([]entities.Entity, error) {
	return g.owned[user], nil
}

type grantsRelations struct {
	relations.RelationService
	byEntity map[string][]relations.Relation
}

func (g grantsRelations) ListByEntity(_ context.Context, _, id string) ([]relations.Relation, error) {
	return g.byEntity[id], nil
}

type grantsMembers []campaigns.CampaignMember

func (g grantsMembers) ListMembers(context.Context, string) ([]campaigns.CampaignMember, error) {
	return g, nil
}

// codm holds a co-DM grant.
func (g grantsMembers) IsUserDmGranted(_ context.Context, _, user string) (bool, error) {
	return user == "codm", nil
}

// grantsGives is armory's give record: line id -> map id.
type grantsGives map[int]string

func (g grantsGives) MapGivesFor(_ context.Context, _ string, ids []int) (map[int]string, error) {
	out := map[int]string{}
	for _, id := range ids {
		if m, ok := g[id]; ok {
			out[id] = m
		}
	}
	return out, nil
}

var everyone = grantsMembers{
	{UserID: "mira", Role: campaigns.RolePlayer}, {UserID: "bram", Role: campaigns.RolePlayer},
	{UserID: "sam", Role: campaigns.RoleScribe}, {UserID: "gm", Role: campaigns.RoleOwner},
	{UserID: "codm", Role: campaigns.RolePlayer},
}

func line(id int, by string) relations.Relation {
	return relations.Relation{ID: id, RelationType: hasItemType, TargetEntityID: "hm", TargetEntityName: "Map: m", CreatedBy: by}
}

func mira(lines ...relations.Relation) *mapGrantsAdapter {
	return &mapGrantsAdapter{
		entities:  grantsEntities{owned: map[string][]entities.Entity{"mira": {{ID: "hero"}}, "bram": {{ID: "bram-hero"}}}},
		relations: grantsRelations{byEntity: map[string][]relations.Relation{"hero": lines}},
		members:   everyone,
	}
}

// A Player sees a map while a character they own holds a line a give
// recorded. Only the record names the map: not the handout page, not the
// line's name or metadata.
func TestMapGrantsAdapter(t *testing.T) {
	dmOnly := line(2, "gm")
	dmOnly.DmOnly = true
	a := mira(line(1, "gm"), dmOnly, line(3, "gm"),
		relations.Relation{ID: 4, RelationType: "Knows", CreatedBy: "gm"})
	a.gives = grantsGives{1: "m1", 2: "m2", 4: "m4"} // line 3 was never a give

	got, err := a.GivenMapIDs(context.Background(), "c1", "mira")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got["m1"] {
		t.Fatalf("mira was given %v, want only m1", got)
	}
	if got, _ := a.GivenMapIDs(context.Background(), "c1", "bram"); len(got) != 0 {
		t.Fatalf("bram was given %v, want none", got)
	}
	if got, _ := a.GivenMapIDs(context.Background(), "c1", ""); len(got) != 0 {
		t.Fatalf("no user was given %v, want none", got)
	}
	holders, err := a.CurrentHolders(context.Background(), "c1", "m1")
	if err != nil || len(holders) != 1 || holders[0] != "mira" {
		t.Fatalf("holders of m1 = %v %v, want [mira]", holders, err)
	}
	a.gives = nil
	if got, _ := a.GivenMapIDs(context.Background(), "c1", "mira"); len(got) != 0 {
		t.Fatalf("with no give record wired, mira was given %v", got)
	}
}

// A recorded line counts only while its maker is the Director now. A give
// line whose maker left or was demoted stops counting.
func TestMapGrantsAdapter_OnlyTheDirectorGives(t *testing.T) {
	cases := []struct {
		name, creator string
		want          bool
	}{
		{"the Owner's give", "gm", true},
		{"a co-DM's give", "codm", true},
		{"a Scribe's line", "sam", false},
		{"the player's own line", "mira", false},
		{"a creator who left the campaign", "gone", false},
		{"no recorded creator", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := mira(line(1, tc.creator))
			a.gives = grantsGives{1: "m1"}
			got, err := a.GivenMapIDs(context.Background(), "c1", "mira")
			if err != nil {
				t.Fatal(err)
			}
			if got["m1"] != tc.want {
				t.Fatalf("map shown = %v, want %v", got["m1"], tc.want)
			}
		})
	}
}

// Every way to make a line look like a handout without a give gives nothing:
// a page pointed at the map with the marker (by a Scribe, before or after a
// lock), a plain item renamed "Map: …", a Director-made line whose metadata
// was rewritten to name a map. None of these writes the give record.
func TestMapGrantsAdapter_NothingButAGiveCounts(t *testing.T) {
	rewritten := line(1, "gm")
	rewritten.Metadata = []byte(`{"quantity":1,"chronicle_map_handout":"m1","map_id":"m1"}`)
	renamed := line(2, "gm")
	renamed.TargetEntityName = "Map: Secret Vault"
	a := mira(rewritten, renamed)
	a.gives = grantsGives{}
	got, err := a.GivenMapIDs(context.Background(), "c1", "mira")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("lines with no give showed %v", got)
	}
}

// A line held at zero (mid-move, before it is dropped) holds nothing.
func TestMapGrantsAdapter_ZeroQuantityHoldsNothing(t *testing.T) {
	for meta, want := range map[string]bool{`{"quantity":0}`: false, `{"quantity":1}`: true, `{}`: true, ``: true, `not json`: false} {
		l := line(1, "gm")
		l.Metadata = []byte(meta)
		a := mira(l)
		a.gives = grantsGives{1: "m1"}
		got, err := a.GivenMapIDs(context.Background(), "c1", "mira")
		if err != nil {
			t.Fatal(err)
		}
		if got["m1"] != want {
			t.Errorf("metadata %q: map shown = %v, want %v", meta, got["m1"], want)
		}
	}
}
