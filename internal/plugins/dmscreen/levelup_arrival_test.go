package dmscreen

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// The arrival of a level-up on its player's screen: the publisher hears of
// each offered hero's claimed player and nobody else, and the catch-up list
// shows a viewer only their own open level-ups.

type sentReady struct {
	campaignID, userID string
	p                  LevelUpReady
}

type fakePublisher struct{ sent []sentReady }

func (f *fakePublisher) Ready(campaignID, userID string, p LevelUpReady) {
	f.sent = append(f.sent, sentReady{campaignID, userID, p})
}

// claimedParty is a party whose heroes are claimed by different players, one
// not claimed at all.
func claimedParty() fakeParty {
	return fakeParty{heroes: []Hero{
		{ID: "h1", Name: "Mira", PlayerUserID: "p1", Fields: map[string]any{"level": "3"}},
		{ID: "h2", Name: "Tarn", PlayerUserID: "p2", Fields: map[string]any{"level": "3"}},
		{ID: "h3", Name: "Wren", Fields: map[string]any{"level": "3"}},
	}}
}

func arrivalService(repo *fakeLevelUps, pub LevelUpPublisher) Service {
	return NewService(Sources{Party: claimedParty(), LevelUps: repo, LevelUpSettings: &fakeLevelUpSettings{}, LevelUpPublisher: pub})
}

func TestStartLevelUp_TellsEachClaimedPlayerAlone(t *testing.T) {
	pub := &fakePublisher{}
	repo := &fakeLevelUps{}
	n, err := arrivalService(repo, pub).StartLevelUp(context.Background(), "c1", director, StartLevelUpInput{Heroes: lh(4, "h1", "h2", "h3")})
	if err != nil || n != 3 {
		t.Fatalf("start = %d, %v", n, err)
	}
	if len(pub.sent) != 2 {
		t.Fatalf("sent %d, want one per claimed hero and none for the unclaimed one: %+v", len(pub.sent), pub.sent)
	}
	items := repo.nights[0].Items
	for i, want := range []struct{ user, hero string }{{"p1", "h1"}, {"p2", "h2"}} {
		s := pub.sent[i]
		if s.campaignID != "c1" || s.userID != want.user {
			t.Errorf("sent[%d] to %s in %s, want %s in c1", i, s.userID, s.campaignID, want.user)
		}
		wantP := LevelUpReady{LevelUpID: items[i].ID, HeroID: want.hero, To: 4, URL: "/campaigns/c1/level-ups/" + items[i].ID}
		if s.p != wantP {
			t.Errorf("payload[%d] = %+v, want %+v", i, s.p, wantP)
		}
	}
}

// The payload is four fields and nothing else: no extras, no hero name, no
// Director text, however the night was set up.
func TestLevelUpReady_PayloadHasNoExtras(t *testing.T) {
	raw, err := json.Marshal(LevelUpReady{LevelUpID: "lu1", HeroID: "h1", To: 4, URL: "/campaigns/c1/level-ups/lu1"})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if want := []string{"heroId", "levelUpId", "to", "url"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("payload keys = %v, want %v", keys, want)
	}
	if rt := reflect.TypeOf(LevelUpReady{}); rt.NumField() != 4 {
		t.Errorf("LevelUpReady has %d fields; a new one needs a reason and a test", rt.NumField())
	}
}

func TestStartLevelUp_ExtrasNeverReachThePublisher(t *testing.T) {
	pub := &fakePublisher{}
	set := &fakeLevelUpSettings{members: []LevelUpMember{{UserID: "p1", Name: "Pat"}}}
	svc := NewService(Sources{Party: claimedParty(), LevelUps: &fakeLevelUps{}, LevelUpSettings: set, LevelUpPublisher: pub})
	in := StartLevelUpInput{Heroes: lh(4, "h1"), Extras: []LevelUpExtra{{Name: "Secret boon", Description: "GM only words", Audience: ExtraAudience{Kind: audienceEveryone}}}}
	if _, err := svc.StartLevelUp(context.Background(), "c1", director, in); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(pub.sent)
	for _, bad := range []string{"Secret boon", "GM only words", "Mira"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("the published payload carries %q: %s", bad, raw)
		}
	}
}

func TestStartLevelUp_NilPublisherStoresOnly(t *testing.T) {
	repo := &fakeLevelUps{}
	if _, err := arrivalService(repo, nil).StartLevelUp(context.Background(), "c1", director, StartLevelUpInput{Heroes: lh(4, "h1")}); err != nil {
		t.Fatal(err)
	}
	if len(repo.nights) != 1 {
		t.Error("the night was not stored")
	}
}

func TestStartLevelUp_RefusedStartPublishesNothing(t *testing.T) {
	pub := &fakePublisher{}
	svc := arrivalService(&fakeLevelUps{}, pub)
	if _, err := svc.StartLevelUp(context.Background(), "c1", Viewer{UserID: "p", Role: 1}, StartLevelUpInput{Heroes: lh(4, "h1")}); err == nil {
		t.Fatal("a player started a night")
	}
	if _, err := svc.StartLevelUp(context.Background(), "c1", director, StartLevelUpInput{Heroes: lh(1, "h1")}); err == nil {
		t.Fatal("a bad target started a night")
	}
	failing := arrivalService(&fakeLevelUps{err: context.Canceled}, pub)
	if _, err := failing.StartLevelUp(context.Background(), "c1", director, StartLevelUpInput{Heroes: lh(4, "h1")}); err == nil {
		t.Fatal("a failed store started a night")
	}
	if len(pub.sent) != 0 {
		t.Errorf("published %+v for a start that did not happen", pub.sent)
	}
}

// A Change sends the story back to its player, who is told the same way.
func TestChangeLevelUp_TellsTheHerosPlayer(t *testing.T) {
	r := newReviewRig()
	pub := &fakePublisher{}
	r.wirePublisher(pub)
	if err := r.svc.ChangeLevelUp(context.Background(), "c1", director, "lu1", "Pick a different skill, please."); err != nil {
		t.Fatal(err)
	}
	want := []sentReady{{"c1", "p1", LevelUpReady{LevelUpID: "lu1", HeroID: "h1", To: 4, URL: "/campaigns/c1/level-ups/lu1"}}}
	if !reflect.DeepEqual(pub.sent, want) {
		t.Errorf("sent %+v, want %+v", pub.sent, want)
	}

	// A refused change (no note) tells nobody.
	r = newReviewRig()
	pub = &fakePublisher{}
	r.wirePublisher(pub)
	if err := r.svc.ChangeLevelUp(context.Background(), "c1", director, "lu1", "  "); err == nil {
		t.Fatal("an empty note was accepted")
	}
	if len(pub.sent) != 0 {
		t.Errorf("published %+v for a refused change", pub.sent)
	}
	// And nil is fine.
	r = newReviewRig()
	if err := r.svc.ChangeLevelUp(context.Background(), "c1", director, "lu1", "Again."); err != nil {
		t.Fatal(err)
	}
}

func (r *reviewRig) wirePublisher(p LevelUpPublisher) {
	r.svc = NewService(Sources{
		Party:    fakeParty{heroes: []Hero{{ID: "h1", Name: "Wren Ashby", Fields: map[string]any{"level": "3"}}}},
		LevelUps: r.repo, LevelUpSettings: &fakeLevelUpSettings{},
		LevelUpSheet: r.sheet, LevelTable: r.table, LevelUpHold: r.hold, LevelUpDirectorHold: r.dhold,
		LevelUpPublisher: p,
	})
}

// mineRig is the story rig with its one level-up listed as live.
func mineRig() *storyRig {
	r := newStoryRig(true, classRow())
	r.repo.rows = map[string][]LevelUpItem{"c1": {r.repo.rec.LevelUpItem}}
	return r
}

func TestMyLevelUps(t *testing.T) {
	tests := []struct {
		name   string
		viewer Viewer
		camp   string
		edit   func(*storyRig)
		want   []LevelUpMineRow
	}{
		{"the hero's own player", pat, "c1", nil, []LevelUpMineRow{{ID: "lu1", To: 4}}},
		{"another player", sam, "c1", nil, nil},
		{"the campaign's owner", Viewer{UserID: "own", Role: 4}, "c1", nil, nil},
		{"no user", Viewer{}, "c1", nil, nil},
		{"another campaign", pat, "c2", nil, nil},
		{"waiting on the Director is not an arrival", pat, "c1", func(r *storyRig) {
			r.repo.rec.Status = LevelUpWaiting
			r.repo.rows["c1"][0].Status = LevelUpWaiting
		}, nil},
		{"put away with Later", pat, "c1", func(r *storyRig) { now := time.Now(); r.repo.rec.LaterAt = &now }, nil},
		{"hero already at that level", pat, "c1", func(r *storyRig) { r.sheet.hero.Fields["level"] = float64(4) }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := mineRig()
			if tt.edit != nil {
				tt.edit(r)
			}
			got, err := r.svc.MyLevelUps(context.Background(), tt.camp, tt.viewer)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil {
				t.Error("an empty list must be [], not null")
			}
			if len(got) != len(tt.want) || (len(got) > 0 && !reflect.DeepEqual(got, tt.want)) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
	if got, err := (NewService(Sources{})).MyLevelUps(context.Background(), "c1", pat); err != nil || len(got) != 0 {
		t.Errorf("with nothing wired: %+v, %v", got, err)
	}
}

func TestLevelUpMineRoute(t *testing.T) {
	tests := []struct {
		name, user string
		want       int
		body       string
	}{
		{"the hero's player", "p1", http.StatusOK, `{"data":[{"id":"lu1","to":4}]}`},
		{"another player", "p2", http.StatusOK, `{"data":[]}`},
		{"the owner", "own", http.StatusOK, `{"data":[]}`},
		{"a non-member", "stranger", http.StatusForbidden, ""},
		{"signed out", "", http.StatusSeeOther, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := callBody(storyRoutes(mineRig()), http.MethodGet, "/campaigns/c1/level-ups/mine", tt.user, "")
			if code != tt.want {
				t.Fatalf("status %d, want %d (%s)", code, tt.want, body)
			}
			if tt.body != "" && strings.TrimSpace(body) != tt.body {
				t.Errorf("body %q, want %q", body, tt.body)
			}
		})
	}
}
