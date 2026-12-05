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
		{"groups are refused", []LevelUpExtra{{Name: "a", Audience: ExtraAudience{Kind: "group"}}}, "audience", 0},
		{"too many", make13(), "12", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateExtras(tt.in, members)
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

func (f *fakeLevelUps) Withdraw(_ context.Context, _, id string) (bool, error) {
	f.withdrawn = append(f.withdrawn, id)
	return id != "gone", nil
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

func levelUpService(repo *fakeLevelUps, set *fakeLevelUpSettings) Service {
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
		{"director starts", director, StartLevelUpInput{Target: 4, HeroIDs: []string{"h1", "h3"}}, 0},
		{"player refused", Viewer{UserID: "p", Role: 1}, StartLevelUpInput{Target: 4, HeroIDs: []string{"h1"}}, http.StatusForbidden},
		{"scribe refused", Viewer{UserID: "s", Role: 2}, StartLevelUpInput{Target: 4, HeroIDs: []string{"h1"}}, http.StatusForbidden},
		{"no heroes", director, StartLevelUpInput{Target: 4}, http.StatusBadRequest},
		{"hero from another campaign", director, StartLevelUpInput{Target: 4, HeroIDs: []string{"elsewhere"}}, http.StatusBadRequest},
		{"hero already at the level", director, StartLevelUpInput{Target: 4, HeroIDs: []string{"h2"}}, http.StatusBadRequest},
		{"target too low", director, StartLevelUpInput{Target: 1, HeroIDs: []string{"h3"}}, http.StatusBadRequest},
		{"bad extra", director, StartLevelUpInput{Target: 4, HeroIDs: []string{"h1"}, Extras: []LevelUpExtra{{Name: ""}}}, http.StatusBadRequest},
		{"extra for a non-member", director, StartLevelUpInput{Target: 4, HeroIDs: []string{"h1"}, Extras: []LevelUpExtra{{Name: "a", Audience: ExtraAudience{Kind: "players", UserIDs: []string{"zz"}}}}}, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, set := &fakeLevelUps{}, &fakeLevelUpSettings{members: members}
			_, err := levelUpService(repo, set).StartLevelUp(context.Background(), "c1", tt.viewer, tt.in)
			if tt.wantErr == 0 {
				if err != nil {
					t.Fatal(err)
				}
				if len(repo.nights) != 1 || len(repo.nights[0].Items) != len(tt.in.HeroIDs) {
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
	in := StartLevelUpInput{Target: 4, HeroIDs: []string{"h1"}}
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
		{"check picks off", director, StartLevelUpInput{Target: 4, HeroIDs: []string{"h1"}, CheckPicks: patch.Of(false)}, false, nil, 0},
		{"owner turns self-serve on", director, StartLevelUpInput{Target: 4, HeroIDs: []string{"h1"}, SelfServe: patch.Of(true)}, true, boolPtr(true), 0},
		{"co-DM cannot change the campaign setting", Viewer{UserID: "co", Role: 3}, StartLevelUpInput{Target: 4, HeroIDs: []string{"h1"}, SelfServe: patch.Of(true)}, true, nil, http.StatusForbidden},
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

func TestStartLevelUp_NeverTouchesTheHero(t *testing.T) {
	// The service holds no way to write a hero's sheet: Sources has no sheet
	// writer, so starting can only create records. This pins that the
	// repository is the only thing that was called.
	repo, set := &fakeLevelUps{}, &fakeLevelUpSettings{}
	if _, err := levelUpService(repo, set).StartLevelUp(context.Background(), "c1", director, StartLevelUpInput{Target: 4, HeroIDs: []string{"h1"}}); err != nil {
		t.Fatal(err)
	}
	if len(repo.nights) != 1 {
		t.Fatal("expected exactly the records")
	}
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
