package history

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

type accessMembers []Member

func (m accessMembers) OtherMembers(context.Context, string) ([]Member, error) { return m, nil }

// accessRepo records the grant writes; every other call panics.
type accessRepo struct {
	Repository
	grants  []Grant
	set     []string
	removed []string
	until   *time.Time
}

func (r *accessRepo) Grants(context.Context, string) ([]Grant, error) { return r.grants, nil }
func (r *accessRepo) SetGrant(_ context.Context, _, userID, _ string, until *time.Time) error {
	r.set = append(r.set, userID)
	r.until = until
	return nil
}
func (r *accessRepo) RemoveGrant(_ context.Context, _, userID string) error {
	r.removed = append(r.removed, userID)
	return nil
}

func TestAIAccessKind(t *testing.T) {
	members := accessMembers{{UserID: "u-pat", Name: "Pat"}, {UserID: "u-lee", Name: "Lee"}, {UserID: "u-a1", Name: "Sam"}, {UserID: "u-a2", Name: "sam"}}
	rec := func(action, name string, f map[string]any) aiplug.Record {
		if f == nil {
			f = map[string]any{}
		}
		f["kind"] = "history-access"
		return aiplug.Record{Kind: "history-access", Action: action, Name: name, Fields: f}
	}
	scribe := aiplug.Actor{UserID: "u-sc", Role: 2}
	cases := []struct {
		name    string
		a       aiplug.Actor
		rec     aiplug.Record
		grants  []Grant
		summary string
		err     string
		set     string
		removed string
		forever bool
	}{
		{name: "gives a month", rec: rec("update", "pat", map[string]any{"access": "yes", "for": "month"}), summary: `lets "Pat" open the History page for a month`, set: "u-pat"},
		{name: "gives for good", rec: rec("create", "Pat", map[string]any{"access": "yes", "for": "good"}), set: "u-pat", forever: true, summary: "until the Director takes it back"},
		{name: "changes how long", rec: rec("update", "Pat", map[string]any{"access": "yes", "for": "week"}), grants: []Grant{{UserID: "u-pat"}}, summary: "changes how long", set: "u-pat"},
		{name: "takes it back", rec: rec("update", "Lee", map[string]any{"access": "no"}), grants: []Grant{{UserID: "u-lee"}}, summary: `takes the History page back from "Lee"`, removed: "u-lee"},
		{name: "taking back from someone without it changes nothing", rec: rec("update", "Lee", map[string]any{"access": "no"}), summary: "nothing changes"},
		{name: "a scribe is refused", a: scribe, rec: rec("update", "Pat", map[string]any{"access": "yes", "for": "week"}), err: "only the Director team"},
		{name: "a player's key is refused", a: aiGranted, rec: rec("update", "Pat", map[string]any{"access": "yes", "for": "week"}), err: "only the Director team"},
		{name: "the what-players-see key is refused", a: aiSafe, rec: rec("update", "Pat", map[string]any{"access": "no"}), err: "only the Director team"},
		{name: "unknown member", rec: rec("update", "Nobody", map[string]any{"access": "no"}), err: "no member called"},
		{name: "two members share a name", rec: rec("update", "Sam", map[string]any{"access": "no"}), err: "more than one member"},
		{name: "bad access", rec: rec("update", "Pat", map[string]any{"access": "maybe"}), err: "access is yes or no"},
		{name: "yes needs for", rec: rec("update", "Pat", map[string]any{"access": "yes"}), err: "`for` is week, month or good"},
		{name: "bad for", rec: rec("update", "Pat", map[string]any{"access": "yes", "for": "year"}), err: "`for` is week, month or good"},
		{name: "for with no", rec: rec("update", "Pat", map[string]any{"access": "no", "for": "week"}), err: "goes with `access: yes`"},
		{name: "delete is refused", rec: rec("delete", "Pat", map[string]any{"access": "no"}), err: "action: create"},
		{name: "another key", rec: rec("update", "Pat", map[string]any{"access": "no", "go_back": true}), err: "remove `go_back`"},
		{name: "no name", rec: rec("update", " ", map[string]any{"access": "no"}), err: "needs the member's name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &accessRepo{grants: tc.grants}
			ai := NewAI(NewService(nil, repo, NewPause(), nil), nil)
			ai.SetMembers(members)
			a := tc.a
			if a == (aiplug.Actor{}) {
				a = aiOwner
			}
			k := ai.AccessKind()
			p := k.Plan(context.Background(), "c", a, tc.rec)
			err := k.Apply(context.Background(), "c", a, tc.rec)
			if tc.err != "" {
				if !strings.Contains(p.Error, tc.err) || err == nil {
					t.Fatalf("plan %+v, apply %v; want refusal %q", p, err, tc.err)
				}
				if len(repo.set)+len(repo.removed) != 0 {
					t.Fatal("a refused row wrote")
				}
				return
			}
			if p.Error != "" || err != nil || !strings.Contains(p.Summary, tc.summary) {
				t.Fatalf("plan %+v, apply %v; want summary %q", p, err, tc.summary)
			}
			if got := strings.Join(repo.set, ","); got != tc.set {
				t.Errorf("granted %q, want %q", got, tc.set)
			}
			if got := strings.Join(repo.removed, ","); got != tc.removed {
				t.Errorf("removed %q, want %q", got, tc.removed)
			}
			if tc.set != "" && (repo.until == nil) != tc.forever {
				t.Errorf("until = %v, forever = %v", repo.until, tc.forever)
			}
		})
	}
}

func TestAIAccessKind_NoMemberList(t *testing.T) {
	ai := NewAI(NewService(nil, &accessRepo{}, NewPause(), nil), nil)
	r := aiplug.Record{Kind: "history-access", Action: "update", Name: "Pat", Fields: map[string]any{"access": "no"}}
	if p := ai.AccessKind().Plan(context.Background(), "c", aiOwner, r); !strings.Contains(p.Error, "could not be read") {
		t.Fatalf("plan %+v", p)
	}
}
