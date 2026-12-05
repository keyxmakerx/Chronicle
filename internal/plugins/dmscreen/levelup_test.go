package dmscreen

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

func TestHeroLevelNum(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{"3", 3},
		{" 4 ", 4},
		{"Level 5", 5},
		{"", 0},
		{"unknown", 0},
		{"0", 0},
		{"-2", 0},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := heroLevelNum(tt.in); got != tt.want {
				t.Errorf("heroLevelNum(%q) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}

func TestDefaultTargetAndPicks(t *testing.T) {
	tests := []struct {
		name       string
		levels     []string
		wantTarget int
		wantTicks  []bool
		wantReady  int
	}{
		{"all level 3", []string{"3", "3", "3"}, 4, []bool{true, true, true}, 3},
		{"one ahead", []string{"3", "4", "3"}, 4, []bool{true, false, true}, 2},
		{"unknown level is ticked but not counted ready", []string{"3", ""}, 4, []bool{true, true}, 1},
		{"no levels known starts from level 1", []string{"", ""}, 2, []bool{true, true}, 0},
		{"single hero", []string{"7"}, 8, []bool{true}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var heroes []HeroView
			for i, l := range tt.levels {
				heroes = append(heroes, HeroView{ID: string(rune('a' + i)), Name: "H", Level: l})
			}
			if got := defaultTarget(heroes); got != tt.wantTarget {
				t.Errorf("defaultTarget = %d, want %d", got, tt.wantTarget)
			}
			picks := defaultPicks(heroes, tt.wantTarget)
			for i, p := range picks {
				if p.Ticked != tt.wantTicks[i] {
					t.Errorf("pick %d ticked = %v, want %v", i, p.Ticked, tt.wantTicks[i])
				}
			}
			if got := readyCount(heroes, tt.wantTarget); got != tt.wantReady {
				t.Errorf("readyCount = %d, want %d", got, tt.wantReady)
			}
		})
	}
}

func TestBuildLevelUpView(t *testing.T) {
	if got := buildLevelUpView(nil, true, false); got != nil {
		t.Error("no heroes must give no level-up view")
	}
	heroes := []HeroView{{ID: "a", Name: "Mira", Level: "3", PlayerUserID: "p1"}, {ID: "b", Name: "Tarn", Level: "4"}, {ID: "c", Name: "Wren", Level: "3", PlayerUserID: "p1"}}
	v := buildLevelUpView(heroes, true, false)
	if v.Target != 4 || v.Ready != 2 || v.Total != 3 {
		t.Fatalf("view = %+v", v)
	}
	if got := v.Line(); got != "2 of 3 heroes are ready for level 4." {
		t.Errorf("line = %q", got)
	}
	if !v.CheckPicks || v.SelfServe {
		t.Errorf("defaults: check picks on, self-serve off; got %+v", v)
	}
	// Two heroes of one player are one named audience, not two.
	if len(v.Players) != 1 || v.Players[0].UserID != "p1" {
		t.Errorf("players = %+v", v.Players)
	}
}

func TestValidateExtras(t *testing.T) {
	members := map[string]bool{"p1": true, "p2": true}
	long := strings.Repeat("x", 81)
	tests := []struct {
		name    string
		in      []LevelUpExtra
		wantErr string
		wantLen int
	}{
		{"none", nil, "", 0},
		{"everyone", []LevelUpExtra{{Name: "Charm", Description: "d", Audience: ExtraAudience{Kind: "everyone"}}}, "", 1},
		{"blank audience means everyone", []LevelUpExtra{{Name: "Charm"}}, "", 1},
		{"named players", []LevelUpExtra{{Name: "Charm", Audience: ExtraAudience{Kind: "players", UserIDs: []string{"p1", "p2", "p1"}}}}, "", 1},
		{"name required", []LevelUpExtra{{Name: "  "}}, "needs a name", 0},
		{"name too long", []LevelUpExtra{{Name: long}}, "80", 0},
		{"description too long", []LevelUpExtra{{Name: "a", Description: strings.Repeat("x", 2001)}}, "2000", 0},
		{"not a member", []LevelUpExtra{{Name: "a", Audience: ExtraAudience{Kind: "players", UserIDs: []string{"stranger"}}}}, "member", 0},
		{"players with nobody", []LevelUpExtra{{Name: "a", Audience: ExtraAudience{Kind: "players"}}}, "who", 0},
		{"an unknown audience kind is refused", []LevelUpExtra{{Name: "a", Audience: ExtraAudience{Kind: "team"}}}, "audience", 0},
		{"too many", make13(), "12", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateExtras(tt.in, members, nil)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to mention %q", err, tt.wantErr)
				}
				var ae *apperror.AppError
				if !errors.As(err, &ae) || ae.Code != http.StatusBadRequest {
					t.Errorf("want a 400, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tt.wantLen {
				t.Fatalf("len = %d, want %d", len(got), tt.wantLen)
			}
			if tt.name == "named players" && len(got[0].Audience.UserIDs) != 2 {
				t.Errorf("duplicate user id kept: %v", got[0].Audience.UserIDs)
			}
		})
	}
}

func make13() []LevelUpExtra {
	out := make([]LevelUpExtra, 13)
	for i := range out {
		out[i] = LevelUpExtra{Name: "x"}
	}
	return out
}

type fakeLevelUps struct {
	nights    []*LevelUpNight
	active    map[string]string // entity id -> open level-up id
	withdrawn []string
	err       error
	// rows, when set, is each campaign's live rows: Live reads it and
	// Withdraw only finds a row inside the campaign it is asked about.
	rows    map[string][]LevelUpItem
	liveErr error
}

func (f *fakeLevelUps) Start(_ context.Context, n *LevelUpNight) error {
	if f.err != nil {
		return f.err
	}
	if f.active == nil {
		f.active = map[string]string{}
	}
	for _, it := range n.Items {
		if old, ok := f.active[it.EntityID]; ok {
			f.withdrawn = append(f.withdrawn, old)
		}
		f.active[it.EntityID] = it.ID
	}
	f.nights = append(f.nights, n)
	return nil
}

func (f *fakeLevelUps) Withdraw(_ context.Context, campaignID, id string) (bool, error) {
	if f.rows != nil {
		for i, it := range f.rows[campaignID] {
			if it.ID == id {
				f.rows[campaignID] = append(f.rows[campaignID][:i:i], f.rows[campaignID][i+1:]...)
				f.withdrawn = append(f.withdrawn, id)
				return true, nil
			}
		}
		return false, nil
	}
	f.withdrawn = append(f.withdrawn, id)
	return id != "gone", nil
}

func (f *fakeLevelUps) Live(_ context.Context, campaignID string) ([]LevelUpItem, error) {
	return f.rows[campaignID], f.liveErr
}

func (f *fakeLevelUps) Get(context.Context, string, string) (*LevelUpRecord, error) { return nil, nil }
func (f *fakeLevelUps) LiveForHero(context.Context, string, string) (*LevelUpRecord, error) {
	return nil, nil
}
func (f *fakeLevelUps) Settle(context.Context, string, string, string, string, *LevelUpPicks) (bool, error) {
	return false, nil
}
func (f *fakeLevelUps) MarkLater(context.Context, string, string) error { return nil }
func (f *fakeLevelUps) Waiting(context.Context, string) ([]LevelUpRecord, error) {
	return nil, nil
}
func (f *fakeLevelUps) DoneOnLatestNight(context.Context, string) ([]LevelUpRecord, error) {
	return nil, nil
}
func (f *fakeLevelUps) Reopen(context.Context, string, string, string) (bool, error) {
	return false, nil
}

type fakeLevelUpSettings struct {
	self    bool
	setTo   *bool
	members []LevelUpMember
}

func (f *fakeLevelUpSettings) SelfServe(context.Context, string) (bool, error) { return f.self, nil }
func (f *fakeLevelUpSettings) SetSelfServe(_ context.Context, _ string, on bool) error {
	f.setTo = &on
	return nil
}
func (f *fakeLevelUpSettings) Members(context.Context, string) ([]LevelUpMember, error) {
	return f.members, nil
}

func levelUpService(repo *fakeLevelUps, set LevelUpSettings) Service {
	return NewService(Sources{
		Party: fakeParty{heroes: []Hero{
			{ID: "h1", Name: "Mira", Fields: map[string]any{"level": "3"}},
			{ID: "h2", Name: "Tarn", Fields: map[string]any{"level": "4"}},
			{ID: "h3", Name: "Wren"},
		}},
		LevelUps:        repo,
		LevelUpSettings: set,
	})
}

var director = Viewer{UserID: "dm", Role: 3, Layouts: true}

func TestStartLevelUp(t *testing.T) {
	members := []LevelUpMember{{UserID: "p1", Name: "Pat"}}
	tests := []struct {
		name    string
		viewer  Viewer
		in      StartLevelUpInput
		wantErr int
	}{
		{"director starts", director, StartLevelUpInput{Heroes: lh(4, "h1", "h3")}, 0},
		{"player refused", Viewer{UserID: "p", Role: 1}, StartLevelUpInput{Heroes: lh(4, "h1")}, http.StatusForbidden},
		{"scribe refused", Viewer{UserID: "s", Role: 2}, StartLevelUpInput{Heroes: lh(4, "h1")}, http.StatusForbidden},
		{"no heroes", director, StartLevelUpInput{}, http.StatusBadRequest},
		{"hero from another campaign", director, StartLevelUpInput{Heroes: lh(4, "elsewhere")}, http.StatusBadRequest},
		{"hero already at the level", director, StartLevelUpInput{Heroes: lh(4, "h2")}, http.StatusBadRequest},
		{"target too low", director, StartLevelUpInput{Heroes: lh(1, "h3")}, http.StatusBadRequest},
		{"bad extra", director, StartLevelUpInput{Heroes: lh(4, "h1"), Extras: []LevelUpExtra{{Name: ""}}}, http.StatusBadRequest},
		{"extra for a non-member", director, StartLevelUpInput{Heroes: lh(4, "h1"), Extras: []LevelUpExtra{{Name: "a", Audience: ExtraAudience{Kind: "players", UserIDs: []string{"zz"}}}}}, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, set := &fakeLevelUps{}, &fakeLevelUpSettings{members: members}
			_, err := levelUpService(repo, set).StartLevelUp(context.Background(), "c1", tt.viewer, tt.in)
			if tt.wantErr == 0 {
				if err != nil {
					t.Fatal(err)
				}
				if len(repo.nights) != 1 || len(repo.nights[0].Items) != len(tt.in.Heroes) {
					t.Fatalf("night not stored: %+v", repo.nights)
				}
				n := repo.nights[0]
				if !n.CheckPicks {
					t.Error("check picks must default on when absent")
				}
				if n.Items[0].From != 3 || n.Items[0].To != 4 || n.Items[0].Status != LevelUpOpen {
					t.Errorf("item = %+v", n.Items[0])
				}
				if n.Items[1].From != 0 {
					t.Errorf("a hero with no level stores from 0, got %d", n.Items[1].From)
				}
				if set.setTo != nil {
					t.Error("an absent selfServe must leave the setting alone")
				}
				return
			}
			var ae *apperror.AppError
			if !errors.As(err, &ae) || ae.Code != tt.wantErr {
				t.Fatalf("err = %v, want %d", err, tt.wantErr)
			}
			if len(repo.nights) != 0 {
				t.Error("a refused start must write nothing")
			}
		})
	}
}

func TestStartLevelUp_TwiceWithdrawsTheEarlierOne(t *testing.T) {
	repo, set := &fakeLevelUps{}, &fakeLevelUpSettings{}
	svc := levelUpService(repo, set)
	in := StartLevelUpInput{Heroes: lh(4, "h1")}
	if _, err := svc.StartLevelUp(context.Background(), "c1", director, in); err != nil {
		t.Fatal(err)
	}
	first := repo.nights[0].Items[0].ID
	if _, err := svc.StartLevelUp(context.Background(), "c1", director, in); err != nil {
		t.Fatal(err)
	}
	if len(repo.withdrawn) != 1 || repo.withdrawn[0] != first {
		t.Errorf("withdrawn = %v, want [%s]", repo.withdrawn, first)
	}
}

func TestStartLevelUp_Switches(t *testing.T) {
	tests := []struct {
		name      string
		viewer    Viewer
		in        StartLevelUpInput
		wantCheck bool
		wantSet   *bool
		wantErr   int
	}{
		{"check picks off", director, StartLevelUpInput{Heroes: lh(4, "h1"), CheckPicks: patch.Of(false)}, false, nil, 0},
		{"owner turns self-serve on", director, StartLevelUpInput{Heroes: lh(4, "h1"), SelfServe: patch.Of(true)}, true, boolPtr(true), 0},
		{"co-DM cannot change the campaign setting", Viewer{UserID: "co", Role: 3}, StartLevelUpInput{Heroes: lh(4, "h1"), SelfServe: patch.Of(true)}, true, nil, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, set := &fakeLevelUps{}, &fakeLevelUpSettings{}
			_, err := levelUpService(repo, set).StartLevelUp(context.Background(), "c1", tt.viewer, tt.in)
			if tt.wantErr != 0 {
				var ae *apperror.AppError
				if !errors.As(err, &ae) || ae.Code != tt.wantErr {
					t.Fatalf("err = %v", err)
				}
				if len(repo.nights) != 0 {
					t.Error("refused start wrote a night")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if repo.nights[0].CheckPicks != tt.wantCheck {
				t.Errorf("CheckPicks = %v", repo.nights[0].CheckPicks)
			}
			if (set.setTo == nil) != (tt.wantSet == nil) || (set.setTo != nil && *set.setTo != *tt.wantSet) {
				t.Errorf("setting written = %v, want %v", set.setTo, tt.wantSet)
			}
		})
	}
}

func boolPtr(b bool) *bool { return &b }

// lh names heroes that all go to one target.
func lh(target int, ids ...string) []LevelUpHeroInput {
	out := make([]LevelUpHeroInput, 0, len(ids))
	for _, id := range ids {
		out = append(out, LevelUpHeroInput{ID: id, Target: target})
	}
	return out
}

// A hero at or above the party's lowest-plus-one target must still be
// levellable alone, and each hero carries its own target.
func TestStartLevelUp_PerHeroTargets(t *testing.T) {
	tests := []struct {
		name    string
		heroes  []LevelUpHeroInput
		want    map[string][2]int // id -> from, to
		wantErr int
	}{
		{"the hero ahead of the party alone", lh(5, "h2"), map[string][2]int{"h2": {4, 5}}, 0},
		{"a target left out is the hero's own level plus one", []LevelUpHeroInput{{ID: "h1"}, {ID: "h2"}}, map[string][2]int{"h1": {3, 4}, "h2": {4, 5}}, 0},
		{"a hero with no level defaults to 2", []LevelUpHeroInput{{ID: "h3"}}, map[string][2]int{"h3": {0, 2}}, 0},
		{"different targets in one night", []LevelUpHeroInput{{ID: "h1", Target: 6}, {ID: "h2", Target: 5}}, map[string][2]int{"h1": {3, 6}, "h2": {4, 5}}, 0},
		{"target equal to the current level", lh(4, "h2"), nil, http.StatusBadRequest},
		{"target below the current level", lh(3, "h2"), nil, http.StatusBadRequest},
		{"one bad target refuses the night", []LevelUpHeroInput{{ID: "h1", Target: 4}, {ID: "h2", Target: 4}}, nil, http.StatusBadRequest},
		{"target above the cap", lh(100, "h1"), nil, http.StatusBadRequest},
		{"target of 1 for a hero with no level", lh(1, "h3"), nil, http.StatusBadRequest},
		{"negative target", lh(-3, "h1"), nil, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeLevelUps{}
			_, err := levelUpService(repo, &fakeLevelUpSettings{}).StartLevelUp(context.Background(), "c1", director, StartLevelUpInput{Heroes: tt.heroes})
			if tt.wantErr != 0 {
				var ae *apperror.AppError
				if !errors.As(err, &ae) || ae.Code != tt.wantErr {
					t.Fatalf("err = %v, want %d", err, tt.wantErr)
				}
				if len(repo.nights) != 0 {
					t.Error("a refused start must write nothing")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := map[string][2]int{}
			for _, it := range repo.nights[0].Items {
				got[it.EntityID] = [2]int{it.From, it.To}
			}
			if len(got) != len(tt.want) {
				t.Fatalf("items = %v, want %v", got, tt.want)
			}
			for id, w := range tt.want {
				if got[id] != w {
					t.Errorf("%s = %v, want %v", id, got[id], w)
				}
			}
		})
	}
}

// Each pick in the fold carries the lowest target its hero can take, and
// that is also what the field starts at.
func TestDefaultPicks_CarryTheirOwnTarget(t *testing.T) {
	heroes := []HeroView{{ID: "a", Name: "Mira", Level: "3"}, {ID: "b", Name: "Tarn", Level: "4"}, {ID: "c", Name: "Wren"}}
	got := defaultPicks(heroes, defaultTarget(heroes))
	for i, want := range []int{4, 5, 2} {
		if got[i].MinTarget != want {
			t.Errorf("pick %d MinTarget = %d, want %d", i, got[i].MinTarget, want)
		}
	}
}

// Starting must only create level-up records: the party source is read-only
// and the settings fake records every write, so a sheet or level write would
// show up as a call on one of them.
func TestStartLevelUp_NeverTouchesTheHero(t *testing.T) {
	repo, set := &fakeLevelUps{}, &fakeLevelUpSettings{}
	party := &recordingParty{fakeParty: fakeParty{heroes: []Hero{
		{ID: "h1", Name: "Mira", Fields: map[string]any{"level": "3"}},
	}}}
	svc := NewService(Sources{Party: party, LevelUps: repo, LevelUpSettings: set})
	if _, err := svc.StartLevelUp(context.Background(), "c1", director, StartLevelUpInput{Heroes: lh(4, "h1")}); err != nil {
		t.Fatal(err)
	}
	if len(repo.nights) != 1 || len(repo.withdrawn) != 0 {
		t.Fatalf("expected exactly one night of records, got %+v withdrawn %v", repo.nights, repo.withdrawn)
	}
	if party.calls != 1 || party.heroes[0].Fields["level"] != "3" {
		t.Errorf("the party source was only read: calls %d, hero %+v", party.calls, party.heroes[0])
	}
	if set.setTo != nil {
		t.Error("an absent switch wrote a campaign setting")
	}
}

// recordingParty counts reads of the party, so a test can say the service
// read it and nothing else.
type recordingParty struct {
	fakeParty
	calls int
}

func (r *recordingParty) Heroes(ctx context.Context, id string, v Viewer) ([]Hero, error) {
	r.calls++
	return r.fakeParty.Heroes(ctx, id, v)
}

// When the night is saved but the campaign switch cannot be written, the
// reply must say so rather than call the whole start failed.
func TestStartLevelUp_SwitchFailureSaysTheNightStarted(t *testing.T) {
	repo := &fakeLevelUps{}
	set := &failingSelfServe{}
	_, err := levelUpService(repo, set).StartLevelUp(context.Background(), "c1", director, StartLevelUpInput{Heroes: lh(4, "h1"), SelfServe: patch.Of(true)})
	var ae *apperror.AppError
	if !errors.As(err, &ae) || ae.Code != http.StatusInternalServerError {
		t.Fatalf("err = %v, want a 500", err)
	}
	if len(repo.nights) != 1 {
		t.Fatal("the night should have been saved before the switch")
	}
	for _, want := range []string{"started", "did not change"} {
		if !strings.Contains(ae.Message, want) {
			t.Errorf("message %q should mention %q", ae.Message, want)
		}
	}
	if strings.Contains(ae.Message, "could not be started") {
		t.Errorf("message %q must not say the start failed", ae.Message)
	}
}

type failingSelfServe struct{ fakeLevelUpSettings }

func (f *failingSelfServe) SetSelfServe(context.Context, string, bool) error {
	return errors.New("db down")
}

func TestWithdrawLevelUp(t *testing.T) {
	repo := &fakeLevelUps{}
	svc := levelUpService(repo, &fakeLevelUpSettings{})
	if err := svc.WithdrawLevelUp(context.Background(), "c1", Viewer{Role: 1}, "x"); err == nil {
		t.Error("a player must be refused")
	}
	if err := svc.WithdrawLevelUp(context.Background(), "c1", director, "gone"); err == nil {
		t.Error("an unknown level-up must be a not-found")
	}
	if err := svc.WithdrawLevelUp(context.Background(), "c1", director, "ok"); err != nil {
		t.Error(err)
	}
}

func TestBuild_LevelUpView(t *testing.T) {
	svc := levelUpService(&fakeLevelUps{}, &fakeLevelUpSettings{self: true})
	v, err := svc.Build(context.Background(), "c1", director)
	if err != nil {
		t.Fatal(err)
	}
	if v.LevelUp == nil || v.LevelUp.Target != 4 || !v.LevelUp.SelfServe || !v.LevelUp.CanSetSelfServe {
		t.Fatalf("LevelUp = %+v", v.LevelUp)
	}
	var below int
	for _, h := range v.Party {
		if h.ReadyFor > 0 {
			below++
		}
	}
	if below != 1 {
		t.Errorf("heroes marked ready = %d, want 1 (only Mira is known to be below 4)", below)
	}
	co := Viewer{UserID: "co", Role: 3}
	v, _ = svc.Build(context.Background(), "c1", co)
	if v.LevelUp.CanSetSelfServe {
		t.Error("only the owner may flip the campaign setting")
	}
	// Without the table the screen simply has no level-up control.
	bare := NewService(Sources{Party: fakeParty{heroes: []Hero{{ID: "h1", Name: "Mira"}}}})
	v, _ = bare.Build(context.Background(), "c1", director)
	if v.LevelUp != nil {
		t.Error("no repository, no level-up view")
	}
}

func TestLevelUpLine(t *testing.T) {
	tests := []struct {
		name   string
		levels []string
		want   string
	}{
		{"one hero", []string{"7"}, "1 of 1 hero is ready for level 8."},
		{"all behind", []string{"2", "2"}, "2 of 2 heroes are ready for level 3."},
		{"nobody below", []string{"unknown"}, "No hero has a level set yet."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var hs []HeroView
			for _, l := range tt.levels {
				hs = append(hs, HeroView{ID: l, Name: l, Level: l})
			}
			if got := buildLevelUpView(hs, true, false).Line(); got != tt.want {
				t.Errorf("Line = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLevelUpLine_Offered(t *testing.T) {
	tests := []struct {
		name   string
		heroes []HeroView
		live   []LevelUpItem
		want   string
	}{
		{"none open keeps the ready line", []HeroView{{ID: "a", Name: "A", Level: "3"}, {ID: "b", Name: "B", Level: "3"}}, nil, "2 of 2 heroes are ready for level 4."},
		{"one open", []HeroView{{ID: "a", Name: "A", Level: "3"}}, []LevelUpItem{{ID: "r1", EntityID: "a", To: 4}}, "Level-up night is open for 1 hero."},
		{"several open", []HeroView{{ID: "a", Name: "A", Level: "3"}, {ID: "b", Name: "B", Level: "3"}}, []LevelUpItem{{ID: "r1", EntityID: "a", To: 4}, {ID: "r2", EntityID: "b", To: 4}}, "Level-up night is open for 2 heroes."},
		{"a hero already at the offered level is not ready", []HeroView{{ID: "a", Name: "A", Level: "3"}, {ID: "b", Name: "B", Level: "4"}}, []LevelUpItem{{ID: "r1", EntityID: "a", To: 4}}, "Level-up night is open for 1 hero."},
		{"one open one behind", []HeroView{{ID: "a", Name: "A", Level: "3"}, {ID: "b", Name: "B", Level: "2"}}, []LevelUpItem{{ID: "r1", EntityID: "a", To: 4}}, "Level-up night is open for 1 hero. 1 more is ready for level 4."},
		{"two open two ready", []HeroView{{ID: "a", Name: "A", Level: "3"}, {ID: "b", Name: "B", Level: "3"}, {ID: "c", Name: "C", Level: "3"}, {ID: "d", Name: "D", Level: "3"}}, []LevelUpItem{{ID: "r1", EntityID: "a", To: 4}, {ID: "r2", EntityID: "b", To: 4}}, "Level-up night is open for 2 heroes. 2 more are ready for level 4."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hs := markOffered(tt.heroes, tt.live)
			lu := buildLevelUpView(hs, true, false)
			if got := lu.Line(); got != tt.want {
				t.Errorf("Line = %q, want %q", got, tt.want)
			}
			for _, h := range markReady(hs, lu.Target) {
				if h.OfferedTo > 0 && h.ReadyFor > 0 {
					t.Errorf("%s is both offered and ready", h.Name)
				}
			}
		})
	}
}

func TestBuild_LevelUpView_MarksOfferedHeroes(t *testing.T) {
	repo := &fakeLevelUps{rows: map[string][]LevelUpItem{"c1": {{ID: "r1", EntityID: "h1", To: 4, Status: LevelUpOpen}}}}
	svc := levelUpService(repo, &fakeLevelUpSettings{})
	v, err := svc.Build(context.Background(), "c1", director)
	if err != nil {
		t.Fatal(err)
	}
	if v.Party[0].OfferedTo != 4 || v.Party[0].OfferID != "r1" || v.Party[0].ReadyFor != 0 {
		t.Errorf("Mira = %+v", v.Party[0])
	}
	if v.LevelUp.Offered != 1 || v.LevelUp.Picks[0].OfferedTo != 4 || v.LevelUp.Picks[0].Ticked {
		t.Errorf("view = %+v", v.LevelUp)
	}

	// Another campaign's rows are never read here.
	other := &fakeLevelUps{rows: map[string][]LevelUpItem{"c2": {{ID: "r9", EntityID: "h1", To: 4}}}}
	v, _ = levelUpService(other, &fakeLevelUpSettings{}).Build(context.Background(), "c1", director)
	if v.LevelUp.Offered != 0 {
		t.Error("another campaign's level-up marked a hero")
	}

	// A failed read leaves the control up, as if no night were open.
	broken := &fakeLevelUps{liveErr: errors.New("db down")}
	v, err = levelUpService(broken, &fakeLevelUpSettings{}).Build(context.Background(), "c1", director)
	if err != nil || v.LevelUp == nil || v.LevelUp.Offered != 0 {
		t.Errorf("a failed read must degrade quietly: %v %+v", err, v.LevelUp)
	}
}

// Withdrawing is per row and per campaign: another hero's row survives, and
// another campaign's id is a not-found.
func TestWithdrawLevelUp_PerRowAndCampaignScoped(t *testing.T) {
	repo := &fakeLevelUps{rows: map[string][]LevelUpItem{
		"c1": {{ID: "r1", EntityID: "h1"}, {ID: "r2", EntityID: "h2"}},
		"c2": {{ID: "r3", EntityID: "h9"}},
	}}
	svc := levelUpService(repo, &fakeLevelUpSettings{})
	ctx := context.Background()
	var ae *apperror.AppError
	err := svc.WithdrawLevelUp(ctx, "c1", director, "r3")
	if !errors.As(err, &ae) || ae.Code != 404 {
		t.Fatalf("another campaign's id = %v, want 404", err)
	}
	if err := svc.WithdrawLevelUp(ctx, "c1", director, "r1"); err != nil {
		t.Fatal(err)
	}
	if len(repo.rows["c1"]) != 1 || repo.rows["c1"][0].ID != "r2" || len(repo.rows["c2"]) != 1 {
		t.Errorf("rows after = %+v", repo.rows)
	}
}
