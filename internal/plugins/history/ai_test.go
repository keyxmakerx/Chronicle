package history

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

// aiRepo is the two reads the AI part makes; anything else panics.
type aiRepo struct {
	Repository
	points []SavePoint
	grants map[string]bool
}

func (r *aiRepo) SavePoints(context.Context, string) ([]SavePoint, error) { return r.points, nil }
func (r *aiRepo) HasGrant(_ context.Context, _, userID string, _ time.Time) (bool, error) {
	return r.grants[userID], nil
}

var (
	aiOwner   = aiplug.Actor{UserID: "u-owner", Role: 3}
	aiGranted = aiplug.Actor{UserID: "u-pat", Role: 1, ReadsOwnNotes: true}
	aiPlayer  = aiplug.Actor{UserID: "u-lee", Role: 1, ReadsOwnNotes: true}
	// aiSafe is the owner's what-players-see key: the owner's id, a player's sight.
	aiSafe = aiplug.Actor{UserID: "u-owner", Role: 1}
)

func newAITest(points ...SavePoint) (*AI, *aiRepo, *Service) {
	repo := &aiRepo{points: points, grants: map[string]bool{"u-pat": true, "u-owner": true, "u-gone": true}}
	svc := NewService(nil, repo, NewPause(), nil)
	ai := NewAI(svc, nil)
	ai.SetMember(func(_ context.Context, _, userID string) (bool, error) { return userID != "u-gone", nil })
	return ai, repo, svc
}

func aiRecord(action, name string, fields map[string]any) aiplug.Record {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["kind"] = "save-point"
	return aiplug.Record{Kind: "save-point", Action: action, Name: name, Fields: fields}
}

func TestAISavePointsLookupSight(t *testing.T) {
	at := time.Date(2026, 12, 5, 19, 30, 0, 0, time.UTC)
	ai, _, _ := newAITest(
		SavePoint{Name: "Before the siege", Kind: KindYours, CreatedByName: "Key", Pages: 12, Maps: 1, CreatedAt: at},
		SavePoint{Name: "Game night", Kind: KindGameNight, Pages: 1, CreatedAt: at},
	)
	l := ai.Lookup()
	for _, tc := range []struct {
		name string
		a    aiplug.Actor
		ok   bool
	}{
		{"the Director", aiOwner, true},
		{"a member given the history", aiGranted, true},
		{"a member not given it", aiPlayer, false},
		{"the owner's what-players-see key", aiSafe, false},
		{"a member who has left keeps no grant's reach", aiplug.Actor{UserID: "u-gone", Role: 1, ReadsOwnNotes: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, text, err := l.Answer(context.Background(), "c", tc.a, aiplug.Record{})
			if tc.ok != (err == nil) {
				t.Fatalf("err = %v, want ok %v", err, tc.ok)
			}
			if !tc.ok {
				return
			}
			for _, want := range []string{`"Before the siege" (made by Key, 5 Dec 2026 19:30): 12 pages, 1 map`, `"Game night" (automatic, before a game night`, "1 of the 100"} {
				if !strings.Contains(text, want) {
					t.Errorf("answer lacks %q:\n%s", want, text)
				}
			}
		})
	}
}

func TestAISavePointPlan(t *testing.T) {
	full := make([]SavePoint, maxYours)
	for i := range full {
		full[i] = SavePoint{Kind: KindYours}
	}
	cases := []struct {
		name    string
		a       aiplug.Actor
		rec     aiplug.Record
		points  []SavePoint
		setup   func(*Service)
		summary string
		warn    string
		err     string
	}{
		{name: "a named save point", rec: aiRecord("create", "Before the siege", nil),
			summary: `keeps a copy of the whole campaign as it is now, as the save point "Before the siege"`},
		{name: "a long name is cut and says so", rec: aiRecord("create", strings.Repeat("a", maxNameLen+5), nil), warn: "cut to 120"},
		{name: "a player's key", a: aiGranted, rec: aiRecord("create", "Mine", nil), err: "only the Director team"},
		{name: "the what-players-see key", a: aiSafe, rec: aiRecord("create", "Mine", nil), err: "only the Director team"},
		{name: "no name", rec: aiRecord("create", " ", nil), err: "needs a name"},
		{name: "update is refused", rec: aiRecord("update", "Old", nil), err: "can only be made"},
		{name: "delete is refused", rec: aiRecord("delete", "Old", nil), err: "can only be made"},
		{name: "another key is refused", rec: aiRecord("create", "X", map[string]any{"go_back": true}), err: "remove `go_back`"},
		{name: "the cap", rec: aiRecord("create", "X", nil), points: full, err: "keeps 100 save points already"},
		{name: "while going back", rec: aiRecord("create", "X", nil), setup: func(s *Service) { s.pause.Begin("c") }, err: "going back right now"},
		{name: "within the cooldown", rec: aiRecord("create", "X", nil),
			setup: func(s *Service) { s.lastMade = map[string]time.Time{"c": s.now()} }, err: "a moment ago"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ai, _, svc := newAITest(tc.points...)
			if tc.setup != nil {
				tc.setup(svc)
			}
			a := tc.a
			if a == (aiplug.Actor{}) {
				a = aiOwner
			}
			p := ai.Kind().Plan(context.Background(), "c", a, tc.rec)
			if tc.err != "" {
				if !strings.Contains(p.Error, tc.err) {
					t.Errorf("plan = %+v, want error %q", p, tc.err)
				}
				// A refused row is refused when applied too, before anything is copied.
				if err := ai.Kind().Apply(context.Background(), "c", a, tc.rec); err == nil {
					t.Error("a refused row was applied")
				}
				return
			}
			if p.Error != "" || (tc.summary != "" && p.Summary != tc.summary) {
				t.Errorf("plan = %+v, want %q", p, tc.summary)
			}
			if tc.warn != "" && (len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], tc.warn)) {
				t.Errorf("warnings = %v, want %q", p.Warnings, tc.warn)
			}
		})
	}
}

func TestAISavePointDocAndBrief(t *testing.T) {
	ai, _, _ := newAITest()
	k := ai.Kind()
	doc := k.Doc()
	if strings.Count(doc, "```") != 2 {
		t.Error("the format should hold one example")
	}
	for _, want := range []string{"never goes back", "`action: create`", "History page"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the format does not say %q", want)
		}
	}
	if b, ok := k.(aiplug.Briefed); !ok || b.Brief() == "" {
		t.Error("no brief")
	}
	if info := ai.Lookup().LookupInfo(); info.Tool.Name != "save_points" || info.Tool.Owner {
		t.Errorf("tool = %+v; a granted member's key may read it, so it is not owner-only", info.Tool)
	}
}
