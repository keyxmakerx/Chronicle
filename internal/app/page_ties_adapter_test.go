package app

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
)

// tieFakes stands in for every reader the ties come from.
type tieFakes struct {
	off      map[string]bool // addons turned off
	hidden   map[string]bool // pages players can't open
	rels     []relations.Relation
	seen     []sessions.Sighting
	next     *sessions.NextNight
	linked   []sessions.SessionEntity
	declined bool
	read     []string
}

func (f *tieFakes) IsEnabledForCampaign(_ context.Context, _, slug string) (bool, error) {
	return !f.off[slug], nil
}

func (f *tieFakes) FilterViewableEntityIDs(_ context.Context, _ string, ids []string, _ int, _ string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = !f.hidden[id]
	}
	return out, nil
}

func (f *tieFakes) FirstPaint(context.Context, *campaigns.CampaignContext, string, string, bool) ([]relations.Relation, any, error) {
	return f.rels, nil, nil
}

func (f *tieFakes) WhereIs(context.Context, string, string, int, string) (*maps.WhereLadder, error) {
	f.read = append(f.read, "maps")
	return &maps.WhereLadder{
		Steps: []maps.WhereStep{{Map: maps.Map{ID: "town", Name: "Town"}}, {Map: maps.Map{ID: "world", Name: "World"}}},
		Also:  []maps.WhereAlso{{Map: maps.Map{ID: "secret", Name: "Tunnels"}, DMOnly: true}},
	}, nil
}

func (f *tieFakes) SightingsFor(context.Context, string, string, permissions.Viewer) (*sessions.Sightings, error) {
	f.read = append(f.read, "nights")
	return &sessions.Sightings{Seen: f.seen}, nil
}

func (f *tieFakes) NextGameNight(context.Context, string, time.Time) (*sessions.NextNight, error) {
	return f.next, nil
}

func (f *tieFakes) ListSessionEntities(context.Context, string) ([]sessions.SessionEntity, error) {
	return f.linked, nil
}

func (f *tieFakes) DeclinedOn(context.Context, string, string, string) (bool, error) {
	return f.declined, nil
}

func (f *tieFakes) adapter() *pageTiesAdapter {
	return &pageTiesAdapter{addons: f, pages: f, rels: f, maps: f, sightings: f, nights: f, answers: f}
}

func tieCtx(role campaigns.Role) *campaigns.CampaignContext {
	return &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c"}, MemberRole: role, IsMember: role > campaigns.RoleNone}
}

func TestPageTiesMarksWhatPlayersCannotSee(t *testing.T) {
	f := &tieFakes{hidden: map[string]bool{"b": true}, rels: []relations.Relation{
		{RelationType: "ruled by", TargetEntityID: "a", TargetEntityName: "A"},
		{RelationType: "watched by", TargetEntityID: "b", TargetEntityName: "B"},
		{RelationType: "hunted by", TargetEntityID: "a", TargetEntityName: "A", DmOnly: true},
	}}
	got, err := f.adapter().TiedPages(context.Background(), tieCtx(campaigns.RoleOwner), "e", "u")
	if err != nil || len(got) != 3 {
		t.Fatalf("got %v, %v", got, err)
	}
	for i, want := range []bool{false, true, true} {
		if got[i].DmOnly != want {
			t.Errorf("%s %s: DmOnly = %v, want %v", got[i].Label, got[i].Name, got[i].DmOnly, want)
		}
	}
	m, err := f.adapter().TiedMaps(context.Background(), tieCtx(campaigns.RoleOwner), "e", "u")
	if err != nil || len(m) != 2 || m[0].Name != "Town" || m[1].Name != "Tunnels" || !m[1].DmOnly {
		t.Errorf("maps = %v, %v; want the page's own two, the second the DM's", m, err)
	}
}

func TestPageTiesNights(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	seen := []sessions.Sighting{{SessionID: "later", Date: "2027-01-02"}, {SessionID: "last", SessionName: "Last", Date: "2026-12-05"}, {SessionID: "old", Date: "2026-11-01"}, {SessionID: "series"}}
	next := &sessions.NextNight{SessionID: "later", Name: "Later", Date: "2027-01-02"}
	mine := []sessions.SessionEntity{{EntityID: "e"}}
	for _, tc := range []struct {
		name               string
		role               campaigns.Role
		f                  tieFakes
		wantLast, wantNext string
		wantAway           bool
	}{
		{"a player who came", campaigns.RolePlayer, tieFakes{seen: seen, next: next, linked: mine}, "last", "later", false},
		{"a player who didn't", campaigns.RolePlayer, tieFakes{seen: seen, declined: true}, "last", "", true},
		{"the owner is not the party", campaigns.RoleOwner, tieFakes{seen: seen}, "last", "", true},
		{"the next night is about something else", campaigns.RolePlayer, tieFakes{next: next, linked: []sessions.SessionEntity{{EntityID: "x"}}}, "", "", false},
		{"a visitor is told nothing", campaigns.RoleNone, tieFakes{seen: seen, next: next, linked: mine}, "", "", false},
		{"game nights are off", campaigns.RolePlayer, tieFakes{off: map[string]bool{sessions.SessionsAddonSlug: true}, seen: seen, next: next, linked: mine}, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			last, coming, err := tc.f.adapter().TiedNights(context.Background(), tieCtx(tc.role), "e", "u", now)
			if err != nil {
				t.Fatal(err)
			}
			gotLast, gotNext, away := "", "", false
			if last != nil {
				gotLast, away = last.ID, last.Away
			}
			if coming != nil {
				gotNext = coming.ID
			}
			if gotLast != tc.wantLast || gotNext != tc.wantNext || away != tc.wantAway {
				t.Errorf("last %q next %q away %v; want %q %q %v", gotLast, gotNext, away, tc.wantLast, tc.wantNext, tc.wantAway)
			}
		})
	}
}

func TestPageTiesSkipsAnAppThatIsOff(t *testing.T) {
	f := &tieFakes{off: map[string]bool{"maps": true}}
	if m, err := f.adapter().TiedMaps(context.Background(), tieCtx(campaigns.RoleOwner), "e", "u"); err != nil || m != nil || len(f.read) > 0 {
		t.Errorf("maps = %v, %v, read %v; want nothing read", m, err, f.read)
	}
}
