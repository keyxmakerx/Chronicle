package dmscreen

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// Level-up extras can be offered to a named group of players. Membership is
// read when the story is drawn or a pick is checked, never copied into the
// night, so editing a group after a night starts changes who is offered what.

// fakeGroups is the campaigns plugin's player groups: per campaign, per group.
type fakeGroups struct {
	groups map[string]map[string]LevelUpGroup // campaign -> group id -> group
	err    error
}

func (f *fakeGroups) List(_ context.Context, campaignID string) ([]LevelUpGroup, error) {
	var out []LevelUpGroup
	for _, g := range f.groups[campaignID] {
		out = append(out, g)
	}
	return out, f.err
}

func (f *fakeGroups) Members(_ context.Context, campaignID, groupID string) ([]string, bool, error) {
	if f.err != nil {
		return nil, false, f.err
	}
	g, ok := f.groups[campaignID][groupID]
	return g.UserIDs, ok, nil
}

func saltCrew(members ...string) *fakeGroups {
	return &fakeGroups{groups: map[string]map[string]LevelUpGroup{
		"c1": {"g1": {ID: "g1", Name: "The Salt Crew", UserIDs: members}},
		"c2": {"g9": {ID: "g9", Name: "Theirs", UserIDs: []string{"p1"}}},
	}}
}

// asGroups keeps a nil *fakeGroups a nil interface, as the app leaves it when
// the plugin is degraded.
func asGroups(g *fakeGroups) LevelUpGroups {
	if g == nil {
		return nil
	}
	return g
}

func groupExtra(name, groupID string) LevelUpExtra {
	return LevelUpExtra{Name: name, Audience: ExtraAudience{Kind: audienceGroup, GroupID: groupID}}
}

func TestValidateExtras_Groups(t *testing.T) {
	members := map[string]bool{"p1": true}
	groups := map[string]bool{"g1": true}
	tests := []struct {
		name    string
		aud     ExtraAudience
		wantErr string
	}{
		{"a group of this campaign", ExtraAudience{Kind: audienceGroup, GroupID: "g1"}, ""},
		{"no group named", ExtraAudience{Kind: audienceGroup}, "group"},
		{"a group that does not exist here", ExtraAudience{Kind: audienceGroup, GroupID: "g9"}, "group"},
		{"user ids are not kept on a group", ExtraAudience{Kind: audienceGroup, GroupID: "g1", UserIDs: []string{"p1"}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateExtras([]LevelUpExtra{{Name: "Charm", Audience: tt.aud}}, members, groups)
			if tt.wantErr != "" {
				if status(err) != http.StatusBadRequest || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want a 400 mentioning %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if a := got[0].Audience; a.Kind != audienceGroup || a.GroupID != "g1" || len(a.UserIDs) != 0 {
				t.Errorf("audience = %+v", a)
			}
		})
	}
}

func TestStartLevelUp_Groups(t *testing.T) {
	start := func(groups *fakeGroups, id string) (*fakeLevelUps, error) {
		repo := &fakeLevelUps{}
		svc := NewService(Sources{
			Party:    fakeParty{heroes: []Hero{{ID: "h1", Name: "Mira", Fields: map[string]any{"level": "3"}}}},
			LevelUps: repo, LevelUpSettings: &fakeLevelUpSettings{}, PlayerGroups: asGroups(groups),
		})
		_, err := svc.StartLevelUp(context.Background(), "c1", director, StartLevelUpInput{
			Heroes: lh(4, "h1"), Extras: []LevelUpExtra{groupExtra("Charm", id)},
		})
		return repo, err
	}
	repo, err := start(saltCrew("p1"), "g1")
	if err != nil {
		t.Fatal(err)
	}
	if a := repo.nights[0].Extras[0].Audience; a.Kind != audienceGroup || a.GroupID != "g1" {
		t.Errorf("stored audience = %+v", a)
	}
	if _, err := start(saltCrew("p1"), "g9"); status(err) != http.StatusBadRequest {
		t.Errorf("another campaign's group = %d, want 400", status(err))
	}
	if _, err := start(saltCrew("p1"), "gone"); status(err) != http.StatusBadRequest {
		t.Errorf("unknown group = %d, want 400", status(err))
	}
	if _, err := start(nil, "g1"); status(err) != http.StatusBadRequest {
		t.Errorf("groups not wired = %d, want 400", status(err))
	}
	if _, err := start(&fakeGroups{err: errors.New("db down")}, "g1"); status(err) != http.StatusInternalServerError {
		t.Errorf("groups unreadable = %d, want 500", status(err))
	}
}

func groupRig(groups *fakeGroups) *storyRig {
	r := newStoryRig(true, classRow())
	r.repo.rec.Extras = []LevelUpExtra{
		{Name: "Everyone's charm", Audience: ExtraAudience{Kind: audienceEveryone}},
		groupExtra("Crew boon", "g1"),
	}
	r.svc = NewService(Sources{
		LevelUps: r.repo, LevelUpSettings: &fakeLevelUpSettings{},
		LevelUpSheet: r.sheet, LevelTable: r.table, LevelUpHold: r.hold, PlayerGroups: asGroups(groups),
	})
	return r
}

func storyExtras(t *testing.T, r *storyRig, v Viewer) []string {
	t.Helper()
	s, err := r.svc.LevelUpStory(context.Background(), "c1", v, "lu1")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range s.Cards {
		if c.Kind == CardExtras {
			for _, e := range c.Extras {
				names = append(names, e.Name)
			}
		}
	}
	return names
}

func TestStoryExtras_FilteredByGroupMembershipAtReadTime(t *testing.T) {
	groups := saltCrew("p1")
	r := groupRig(groups)

	if got := storyExtras(t, r, pat); !reflect.DeepEqual(got, []string{"Everyone's charm", "Crew boon"}) {
		t.Errorf("a member sees %v", got)
	}
	// A player outside the group never sees it, in the story or any response.
	r.sheet.hero.OwnerUserID = "p2"
	if got := storyExtras(t, r, sam); !reflect.DeepEqual(got, []string{"Everyone's charm"}) {
		t.Errorf("a non-member sees %v", got)
	}

	// The group is edited after the night started: p2 joins, p1 leaves.
	groups.groups["c1"]["g1"] = LevelUpGroup{ID: "g1", Name: "The Salt Crew", UserIDs: []string{"p2"}}
	if got := storyExtras(t, r, sam); !reflect.DeepEqual(got, []string{"Everyone's charm", "Crew boon"}) {
		t.Errorf("a new member sees %v", got)
	}
	r.sheet.hero.OwnerUserID = "p1"
	if got := storyExtras(t, r, pat); !reflect.DeepEqual(got, []string{"Everyone's charm"}) {
		t.Errorf("a removed member sees %v", got)
	}
}

func TestStoryExtras_DeletedGroupIsOfferedToNobody(t *testing.T) {
	groups := saltCrew("p1")
	r := groupRig(groups)
	delete(groups.groups["c1"], "g1")
	if got := storyExtras(t, r, pat); !reflect.DeepEqual(got, []string{"Everyone's charm"}) {
		t.Errorf("after the group was deleted: %v", got)
	}
}

// Fail closed: with the groups unreadable or not wired, a group extra is not
// shown, while everyone's still is.
func TestStoryExtras_GroupsUnavailableOffersNoGroupExtra(t *testing.T) {
	for name, groups := range map[string]*fakeGroups{"unreadable": {err: errors.New("db down")}, "not wired": nil} {
		t.Run(name, func(t *testing.T) {
			r := groupRig(groups)
			if got := storyExtras(t, r, pat); !reflect.DeepEqual(got, []string{"Everyone's charm"}) {
				t.Errorf("extras = %v", got)
			}
		})
	}
}

func TestPickLevelUp_GroupExtraNeedsCurrentMembership(t *testing.T) {
	picks := LevelUpPicksInput{
		Asks:   map[string][]string{"a1": {"Lore"}, "a2": {"Eye of the Gale"}, "a3": {"Ear", "Hand"}},
		Extras: []string{"Crew boon"},
	}
	t.Run("a member may take it", func(t *testing.T) {
		r := groupRig(saltCrew("p1"))
		if _, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", picks); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a non-member may not", func(t *testing.T) {
		r := groupRig(saltCrew("p2"))
		_, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", picks)
		if status(err) != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", status(err))
		}
	})
	t.Run("nobody may once the group is deleted", func(t *testing.T) {
		g := saltCrew("p1")
		r := groupRig(g)
		delete(g.groups["c1"], "g1")
		_, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", picks)
		if status(err) != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", status(err))
		}
	})
}

// Allow checks the stored picks against who is in the group now: a player
// taken out of the group after choosing its extra is sent back, not given it.
func TestAllowLevelUp_GroupExtraRechecked(t *testing.T) {
	setup := func(groups *fakeGroups) *storyRig {
		r := groupRig(groups)
		r.repo.rec.Status = LevelUpWaiting
		r.repo.rec.Picks = &LevelUpPicks{
			Asks:   map[string][]string{"a1": {"Lore"}, "a2": {"Eye of the Gale"}, "a3": {"Ear", "Hand"}},
			Extras: []string{"Crew boon"},
		}
		return r
	}
	r := setup(saltCrew("p1"))
	if err := r.svc.AllowLevelUp(context.Background(), "c1", director, "lu1"); err != nil {
		t.Fatalf("a member's pick: %v", err)
	}
	r = setup(saltCrew("p2"))
	err := r.svc.AllowLevelUp(context.Background(), "c1", director, "lu1")
	if status(err) != http.StatusConflict || len(r.sheet.patches) != 0 || r.repo.rec.Status != LevelUpWaiting {
		t.Errorf("status %d, patches %v, row %s", status(err), r.sheet.patches, r.repo.rec.Status)
	}
}

// The fold gets the campaign's groups for the Director's picker, and a failed
// read leaves it with none rather than hiding the whole control.
func TestLevelUpView_Groups(t *testing.T) {
	build := func(groups LevelUpGroups, v Viewer) *LevelUpView {
		s := NewService(Sources{
			LevelUps: &fakeLevelUps{}, LevelUpSettings: &fakeLevelUpSettings{}, PlayerGroups: groups,
		}).(*service)
		party := []HeroView{{ID: "h1", Name: "Mira", Level: "3", PlayerUserID: "p1"}}
		return s.levelUpView(context.Background(), "c1", v, party, func(string, error) {})
	}
	lu := build(saltCrew("p1"), director)
	if !lu.GroupsOn || len(lu.Groups) != 1 || lu.Groups[0].Name != "The Salt Crew" {
		t.Errorf("director's view = %+v", lu)
	}
	if lu := build(nil, director); lu.GroupsOn || len(lu.Groups) != 0 {
		t.Errorf("groups not wired = %+v", lu)
	}
	if lu := build(saltCrew("p1"), scribe); lu.GroupsOn || len(lu.Groups) != 0 {
		t.Errorf("a scribe's view carries groups: %+v", lu)
	}
	if lu := build(&fakeGroups{err: errors.New("db down")}, director); lu == nil || len(lu.Groups) != 0 {
		t.Errorf("unreadable groups = %+v", lu)
	}
}
