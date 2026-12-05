package dmscreen

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// The Director's side of a checked level-up: Allow writes the stored picks
// through the same path an unchecked night uses, Change sends them back with a
// note, and the Waiting block and party card say what is waiting and what was
// taken.

func (f *fakeStoryRepo) Waiting(_ context.Context, campaignID string) ([]LevelUpRecord, error) {
	if f.waitingErr != nil {
		return nil, f.waitingErr
	}
	if f.rec == nil || f.rec.CampaignID != campaignID || f.rec.Status != LevelUpWaiting {
		return nil, nil
	}
	return []LevelUpRecord{*f.rec}, nil
}

func (f *fakeStoryRepo) DoneOnLatestNight(_ context.Context, campaignID string) ([]LevelUpRecord, error) {
	if f.rec == nil || f.rec.CampaignID != campaignID || f.rec.Status != LevelUpDone {
		return nil, nil
	}
	return []LevelUpRecord{*f.rec}, nil
}

func (f *fakeStoryRepo) Reopen(_ context.Context, campaignID, id, note string) (bool, error) {
	if f.settleLost || f.rec == nil || f.rec.ID != id || f.rec.CampaignID != campaignID || f.rec.Status != LevelUpWaiting {
		return false, nil
	}
	f.rec.Status = LevelUpOpen
	f.rec.ReviewNote = note
	f.reopened = append(f.reopened, note)
	return true, nil
}

func waitingPicks() *LevelUpPicks {
	return &LevelUpPicks{
		Asks:   map[string][]string{"a1": {"Lore"}, "a2": {"Eye of the Gale"}, "a3": {"Ear", "Hand"}},
		Extras: []string{"Everyone's charm"},
	}
}

// reviewRig is a checked night whose player has sent their picks, with the
// Director's own hold apart from the player's.
type reviewRig struct {
	*storyRig
	dhold *fakeHold
}

func newReviewRig() *reviewRig {
	r := &reviewRig{storyRig: newStoryRig(true, classRow()), dhold: &fakeHold{}}
	r.repo.rec.Status = LevelUpWaiting
	r.repo.rec.Picks = waitingPicks()
	r.rewire()
	return r
}

func (r *reviewRig) rewire() {
	r.svc = NewService(Sources{
		Party:    fakeParty{heroes: []Hero{{ID: "h1", Name: "Wren Ashby", Fields: map[string]any{"level": "3"}}}},
		LevelUps: r.repo, LevelUpSettings: &fakeLevelUpSettings{},
		LevelUpSheet: r.sheet, LevelTable: r.table, LevelUpHold: r.hold, LevelUpDirectorHold: r.dhold,
	})
}

var (
	coDM   = Viewer{UserID: "codm", Role: 3}
	scribe = Viewer{UserID: "scr", Role: 2}
)

func TestAllowLevelUp(t *testing.T) {
	r := newReviewRig()
	if err := r.svc.AllowLevelUp(context.Background(), "c1", director, "lu1"); err != nil {
		t.Fatal(err)
	}
	if len(r.sheet.patches) != 1 {
		t.Fatalf("patches = %v", r.sheet.patches)
	}
	p := r.sheet.patches[0]
	if p["level"] != 4 || p["might"] != float64(3) {
		t.Errorf("patch = %v, want level 4 and might 3", p)
	}
	if !strings.Contains(p["skills_json"].(string), "Lore") || !strings.Contains(p["perks_json"].(string), "Hand") {
		t.Errorf("the stored picks were not written: %v", p)
	}
	for k, v := range p {
		if strings.Contains(strings.ToLower(k+toText(v)), "charm") {
			t.Errorf("an extra reached the sheet through %s", k)
		}
	}
	// The claim is checked against the hero's player; the change is the Director's.
	if !reflect.DeepEqual(r.sheet.owners, []string{"p1"}) || !reflect.DeepEqual(r.sheet.by, []string{"dm"}) {
		t.Errorf("claim checked against %v, recorded as %v", r.sheet.owners, r.sheet.by)
	}
	if r.repo.rec.Status != LevelUpDone || !reflect.DeepEqual(r.repo.settled, []string{"waiting>done"}) {
		t.Errorf("status %s, settled %v", r.repo.rec.Status, r.repo.settled)
	}
	if r.table.user != "p1" {
		t.Errorf("the table was read as %q, want the player who made the picks", r.table.user)
	}
	if r.dhold.holds != 1 || r.dhold.released != 1 || r.hold.holds != 0 {
		t.Errorf("director hold taken %d released %d, player hold taken %d", r.dhold.holds, r.dhold.released, r.hold.holds)
	}
	// A co-DM may too.
	r = newReviewRig()
	if err := r.svc.AllowLevelUp(context.Background(), "c1", coDM, "lu1"); err != nil {
		t.Fatal(err)
	}
}

func toText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func TestAllowLevelUp_Refusals(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(r *reviewRig)
		who    Viewer
		camp   string
		want   int
		msg    string
	}{
		{"a player is refused", nil, pat, "c1", http.StatusForbidden, ""},
		{"a scribe is refused", nil, scribe, "c1", http.StatusForbidden, ""},
		{"another campaign's id is not found", nil, director, "c2", http.StatusNotFound, ""},
		{"an open row is not waiting", func(r *reviewRig) { r.repo.rec.Status = LevelUpOpen }, director, "c1", http.StatusNotFound, ""},
		{"a done row is not waiting", func(r *reviewRig) { r.repo.rec.Status = LevelUpDone }, director, "c1", http.StatusNotFound, ""},
		{"held in Foundry", func(r *reviewRig) { r.dhold.held, r.dhold.heldSide = true, "foundry" }, director, "c1", http.StatusConflict,
			"This hero is being levelled in Foundry right now."},
		{"held elsewhere", func(r *reviewRig) { r.dhold.held = true }, director, "c1", http.StatusConflict,
			"This hero is being levelled by someone else right now."},
		{"a lost race", func(r *reviewRig) { r.repo.settleLost = true }, director, "c1", http.StatusConflict, ""},
		{"picks that no longer fit the table", func(r *reviewRig) { r.repo.rec.Picks.Asks["a1"] = []string{"Nothing"} }, director, "c1", http.StatusConflict, ""},
		{"a row with no picks", func(r *reviewRig) { r.repo.rec.Picks = nil }, director, "c1", http.StatusConflict, ""},
		{"an unreadable list", func(r *reviewRig) { r.sheet.hero.Fields["skills_json"] = `{"not":"a list"}` }, director, "c1", http.StatusConflict, ""},
		{"a hero with no player", func(r *reviewRig) { r.sheet.hero.OwnerUserID = "" }, director, "c1", http.StatusConflict, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newReviewRig()
			if tt.mutate != nil {
				tt.mutate(r)
			}
			before := r.repo.rec.Status
			err := r.svc.AllowLevelUp(context.Background(), tt.camp, tt.who, "lu1")
			if got := status(err); got != tt.want {
				t.Fatalf("status = %d (%v), want %d", got, err, tt.want)
			}
			if tt.msg != "" && !strings.Contains(err.Error(), tt.msg) {
				t.Errorf("message = %q, want %q", err, tt.msg)
			}
			if len(r.sheet.patches) != 0 {
				t.Errorf("a refused Allow wrote %v", r.sheet.patches)
			}
			if r.repo.rec.Status != before {
				t.Errorf("a refused Allow moved the row to %s", r.repo.rec.Status)
			}
			if !r.dhold.held && r.dhold.holds != r.dhold.released {
				t.Errorf("hold taken %d, released %d: a refusal must give it back", r.dhold.holds, r.dhold.released)
			}
		})
	}
}

// Held by Foundry means the Director's hold was refused, so there is nothing
// of ours to release.
func TestAllowLevelUp_HeldDoesNotReleaseSomeoneElsesHold(t *testing.T) {
	r := newReviewRig()
	r.dhold.held, r.dhold.heldSide = true, "foundry"
	_ = r.svc.AllowLevelUp(context.Background(), "c1", director, "lu1")
	if r.dhold.released != 0 {
		t.Errorf("released %d times a hold that was never ours", r.dhold.released)
	}
}

func TestAllowLevelUp_FailedWriteRestoresThePicks(t *testing.T) {
	r := newReviewRig()
	r.sheet.err = errors.New("db down")
	err := r.svc.AllowLevelUp(context.Background(), "c1", director, "lu1")
	if err == nil {
		t.Fatal("a failed write must be an error")
	}
	if r.repo.rec.Status != LevelUpWaiting || !reflect.DeepEqual(r.repo.rec.Picks, waitingPicks()) {
		t.Errorf("after the failure: %s, picks %+v", r.repo.rec.Status, r.repo.rec.Picks)
	}
	if !reflect.DeepEqual(r.repo.settled, []string{"waiting>done", "done>waiting"}) {
		t.Errorf("settled %v", r.repo.settled)
	}
	if r.dhold.released != 1 {
		t.Errorf("released %d, want the hold given back", r.dhold.released)
	}
}

func TestAllowLevelUp_AlreadyAtLevelWithdraws(t *testing.T) {
	r := newReviewRig()
	r.sheet.hero.Fields["level"] = float64(4)
	err := r.svc.AllowLevelUp(context.Background(), "c1", director, "lu1")
	if status(err) != http.StatusConflict || !strings.Contains(err.Error(), "already") {
		t.Fatalf("err = %v, want a plain 409 saying the hero is already there", err)
	}
	if r.repo.rec.Status != LevelUpWithdrawn || len(r.sheet.patches) != 0 {
		t.Errorf("status %s, patches %v", r.repo.rec.Status, r.sheet.patches)
	}
}

func TestChangeLevelUp(t *testing.T) {
	r := newReviewRig()
	if err := r.svc.ChangeLevelUp(context.Background(), "c1", director, "lu1", "  Pick a different skill, please.  "); err != nil {
		t.Fatal(err)
	}
	if r.repo.rec.Status != LevelUpOpen || r.repo.rec.ReviewNote != "Pick a different skill, please." {
		t.Errorf("status %s note %q", r.repo.rec.Status, r.repo.rec.ReviewNote)
	}
	if !reflect.DeepEqual(r.repo.rec.Picks, waitingPicks()) {
		t.Errorf("the picks were not kept: %+v", r.repo.rec.Picks)
	}
	if len(r.sheet.patches) != 0 {
		t.Errorf("Change wrote to the sheet: %v", r.sheet.patches)
	}

	// The player's story starts from the picks and shows the note; the away
	// card says a change was asked for.
	st, err := r.svc.LevelUpStory(context.Background(), "c1", pat, "lu1")
	if err != nil {
		t.Fatal(err)
	}
	if st.Note != "Pick a different skill, please." {
		t.Errorf("story note = %q", st.Note)
	}
	chosen := map[string]bool{}
	for _, c := range st.Cards {
		var opts []StoryOption
		if c.Ask != nil {
			opts = c.Ask.Options
		}
		opts = append(opts, c.Extras...)
		for _, o := range opts {
			if o.Chosen {
				chosen[o.Name] = true
			}
		}
	}
	want := map[string]bool{"Lore": true, "Eye of the Gale": true, "Ear": true, "Hand": true, "Everyone's charm": true}
	if !reflect.DeepEqual(chosen, want) {
		t.Errorf("pre-selected %v, want %v", chosen, want)
	}
	card, err := r.svc.LevelUpCard(context.Background(), "c1", pat, "h1")
	if err != nil || card == nil || !card.Changed || card.Note != "Pick a different skill, please." || card.Waiting {
		t.Errorf("card = %+v, %v", card, err)
	}
}

func TestChangeLevelUp_Refusals(t *testing.T) {
	long := strings.Repeat("é", maxReviewNote+1)
	tests := []struct {
		name   string
		who    Viewer
		camp   string
		note   string
		mutate func(r *reviewRig)
		want   int
	}{
		{"a player is refused", pat, "c1", "no", nil, http.StatusForbidden},
		{"a scribe is refused", scribe, "c1", "no", nil, http.StatusForbidden},
		{"another campaign's id is not found", director, "c2", "no", nil, http.StatusNotFound},
		{"an open row is not waiting", director, "c1", "no", func(r *reviewRig) { r.repo.rec.Status = LevelUpOpen }, http.StatusNotFound},
		{"a note is needed", director, "c1", "   ", nil, http.StatusUnprocessableEntity},
		{"a note over the cap", director, "c1", long, nil, http.StatusUnprocessableEntity},
		{"a lost race", director, "c1", "no", func(r *reviewRig) { r.repo.settleLost = true }, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newReviewRig()
			if tt.mutate != nil {
				tt.mutate(r)
			}
			err := r.svc.ChangeLevelUp(context.Background(), tt.camp, tt.who, "lu1", tt.note)
			if got := status(err); got != tt.want {
				t.Fatalf("status = %d (%v), want %d", got, err, tt.want)
			}
			if len(r.repo.reopened) != 0 {
				t.Errorf("a refused Change reopened the row: %v", r.repo.reopened)
			}
		})
	}
}

func TestChangeLevelUp_NoteAtTheCapIsKept(t *testing.T) {
	r := newReviewRig()
	note := strings.Repeat("é", maxReviewNote)
	if err := r.svc.ChangeLevelUp(context.Background(), "c1", director, "lu1", note); err != nil {
		t.Fatalf("a note of exactly %d characters: %v", maxReviewNote, err)
	}
	if r.repo.rec.ReviewNote != note {
		t.Error("the note was cut")
	}
}

func TestWaitingSummary(t *testing.T) {
	tests := []struct {
		name string
		v    LevelUpWaitingView
		want string
	}{
		{"two picks", LevelUpWaitingView{HeroName: "Wren Ashby", To: 4, Chose: []string{"Thunderhead", "+1 Reason"}},
			"Wren Ashby chose Thunderhead and +1 Reason for level 4"},
		{"one pick", LevelUpWaitingView{HeroName: "Wren Ashby", To: 4, Chose: []string{"Lore"}}, "Wren Ashby chose Lore for level 4"},
		{"three picks", LevelUpWaitingView{HeroName: "Wren", To: 5, Chose: []string{"A", "B", "C"}}, "Wren chose A, B and C for level 5"},
		{"an extra", LevelUpWaitingView{HeroName: "Wren", To: 4, Chose: []string{"Lore"}, Extras: []string{"Stormglass Charm"}},
			"Wren chose Lore for level 4, and took the extra Stormglass Charm"},
		{"two extras", LevelUpWaitingView{HeroName: "Wren", To: 4, Chose: []string{"Lore"}, Extras: []string{"A", "B"}},
			"Wren chose Lore for level 4, and took the extras A and B"},
		{"no picks", LevelUpWaitingView{HeroName: "Wren", To: 4}, "Wren is ready for level 4"},
		{"only an extra", LevelUpWaitingView{HeroName: "Wren", To: 4, Extras: []string{"Charm"}}, "Wren is ready for level 4, and took the extra Charm"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.v.Summary(); got != tt.want {
				t.Errorf("Summary() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuild_WaitingLevelUpsAndWhatWasTaken(t *testing.T) {
	r := newReviewRig()
	v, err := r.svc.Build(context.Background(), "c1", director)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.LevelUpPicks) != 1 {
		t.Fatalf("waiting rows = %+v", v.LevelUpPicks)
	}
	w := v.LevelUpPicks[0]
	if w.ID != "lu1" || w.HeroName != "Wren Ashby" || w.To != 4 || !reflect.DeepEqual(w.Extras, []string{"Everyone's charm"}) {
		t.Errorf("row = %+v", w)
	}
	// Ask ids sort, so the line reads the same on every redraw.
	if !reflect.DeepEqual(w.Chose, []string{"Lore", "Eye of the Gale", "Ear", "Hand"}) {
		t.Errorf("chose = %v", w.Chose)
	}
	if v.Waiting() != 1 {
		t.Errorf("the rail badge counts %d, want the level-up", v.Waiting())
	}

	// After Allow, the extras stay with the Director on the hero's row.
	r.repo.rec.Status = LevelUpDone
	v, _ = r.svc.Build(context.Background(), "c1", director)
	if len(v.LevelUpPicks) != 0 {
		t.Errorf("a done row still waits: %+v", v.LevelUpPicks)
	}
	if len(v.Party) != 1 || !reflect.DeepEqual(v.Party[0].Took, []string{"Everyone's charm"}) {
		t.Errorf("took = %+v", v.Party)
	}

	// A failed read leaves the rest of the screen alone.
	r = newReviewRig()
	r.repo.waitingErr = errors.New("db down")
	v, err = r.svc.Build(context.Background(), "c1", director)
	if err != nil || len(v.LevelUpPicks) != 0 {
		t.Errorf("a failed read: %v, %+v", err, v.LevelUpPicks)
	}
}

func renderStoryAfterChange(t *testing.T, note string) string {
	t.Helper()
	r := newReviewRig()
	if err := r.svc.ChangeLevelUp(context.Background(), "c1", director, "lu1", note); err != nil {
		t.Fatal(err)
	}
	st, err := r.svc.LevelUpStory(context.Background(), "c1", pat, "lu1")
	if err != nil {
		t.Fatal(err)
	}
	var buf strings.Builder
	if err := levelUpStoryBody("c1", st, "/campaigns/c1/entities/h1").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestStoryShowsTheDirectorsNoteAndKeepsTheirPicks(t *testing.T) {
	out := renderStoryAfterChange(t, `Try <b>another</b> skill`)
	if !strings.Contains(out, "Your Director asked for a change") || !strings.Contains(out, "Try &lt;b&gt;another&lt;/b&gt; skill") {
		t.Error("the story does not show the note, escaped")
	}
	if strings.Contains(out, "<b>another</b>") {
		t.Error("the note reached the page unescaped")
	}
	if !strings.Contains(out, `aria-checked="true"`) {
		t.Error("the earlier picks are not pre-selected")
	}
	// A story with no note says nothing about one.
	r := newStoryRig(true, classRow())
	st, _ := r.svc.LevelUpStory(context.Background(), "c1", pat, "lu1")
	var buf strings.Builder
	_ = levelUpStoryBody("c1", st, "/x").Render(context.Background(), &buf)
	if strings.Contains(buf.String(), "asked for a change") || strings.Contains(buf.String(), `aria-checked="true"`) {
		t.Error("a first-time story shows a note or picks")
	}
}

func TestAwayCardAsksForAChange(t *testing.T) {
	var buf strings.Builder
	c := &LevelUpCardView{ID: "lu1", To: 4, Changed: true, Note: `<i>Pick again</i>`}
	if err := LevelUpAwayCard("c1", c).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"Your Director asked for a change", "&lt;i&gt;Pick again&lt;/i&gt;", `href="/campaigns/c1/level-ups/lu1"`} {
		if !strings.Contains(out, want) {
			t.Errorf("away card is missing %q", want)
		}
	}
	if strings.Contains(out, "<i>Pick again") || strings.Contains(out, "is ready") {
		t.Error("the card is unescaped or still says the story is fresh")
	}
}

// The hero is read again once the Director holds it, so a sheet edit that
// landed before the hold is what the patch is built on and checked against.
func TestAllowLevelUp_ReadsTheHeroAfterTheHold(t *testing.T) {
	tests := []struct {
		name    string
		change  func(r *reviewRig)
		want    int
		patched bool
		might   any
	}{
		{"a stat edited before the hold is built on", func(r *reviewRig) {
			h := *r.sheet.hero
			h.Fields = map[string]any{"level": float64(3), "might": float64(5), "skills_json": `["Climb"]`}
			r.sheet.hero = &h
		}, 0, true, float64(6)},
		{"a level reached before the hold supersedes", func(r *reviewRig) {
			h := *r.sheet.hero
			h.Fields = map[string]any{"level": float64(4), "might": float64(2)}
			r.sheet.hero = &h
		}, http.StatusConflict, false, nil},
		{"a list broken before the hold is refused", func(r *reviewRig) {
			h := *r.sheet.hero
			h.Fields = map[string]any{"level": float64(3), "might": float64(2), "skills_json": `{"a":1}`}
			r.sheet.hero = &h
		}, http.StatusConflict, false, nil},
		{"a player gone before the hold is refused", func(r *reviewRig) {
			h := *r.sheet.hero
			h.OwnerUserID = ""
			r.sheet.hero = &h
		}, http.StatusConflict, false, nil},
		{"a hero gone before the hold is not found", func(r *reviewRig) { r.sheet.hero = nil }, http.StatusNotFound, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newReviewRig()
			r.dhold.onHold = func() { tt.change(r) }
			err := r.svc.AllowLevelUp(context.Background(), "c1", director, "lu1")
			if got := status(err); got != tt.want {
				t.Fatalf("status = %d (%v), want %d", got, err, tt.want)
			}
			if tt.patched {
				if len(r.sheet.patches) != 1 || r.sheet.patches[0]["might"] != tt.might {
					t.Fatalf("patches = %v, want might %v", r.sheet.patches, tt.might)
				}
			} else if len(r.sheet.patches) != 0 {
				t.Errorf("wrote %v", r.sheet.patches)
			}
			if r.dhold.holds != 1 || r.dhold.released != 1 {
				t.Errorf("hold taken %d released %d: every path gives it back", r.dhold.holds, r.dhold.released)
			}
		})
	}
}

// The table can be edited between the player's finish and the Director's
// Allow; picks that no longer fit it are never written.
func TestAllowLevelUp_TableEditedSinceFinish(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(r *reviewRig)
	}{
		{"a new ask was added", func(r *reviewRig) {
			r.table.row.Asks = append(r.table.row.Asks, LevelAsk{ID: "a9", Kind: "language", Count: 1, From: []string{"Variac"}})
		}},
		{"an entry is no longer accepted", func(r *reviewRig) { r.table.row = nil }},
		{"the row was removed", func(r *reviewRig) { r.table.row = nil; r.table.err = nil }},
		{"a chosen option was taken off", func(r *reviewRig) { r.table.row.Asks[0].From = []string{"Alchemy"} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newReviewRig()
			tt.mutate(r)
			err := r.svc.AllowLevelUp(context.Background(), "c1", director, "lu1")
			if status(err) != http.StatusConflict {
				t.Fatalf("err = %v, want 409", err)
			}
			if len(r.sheet.patches) != 0 || len(r.repo.settled) != 0 || r.repo.rec.Status != LevelUpWaiting {
				t.Errorf("patches %v settled %v status %s", r.sheet.patches, r.repo.settled, r.repo.rec.Status)
			}
		})
	}
}

// Only a hold this call took is given back: a renewal belongs to whoever took
// it first.
func TestAllowLevelUp_RenewedHoldIsNotReleased(t *testing.T) {
	r := newReviewRig()
	r.dhold.renewed = true
	if err := r.svc.AllowLevelUp(context.Background(), "c1", director, "lu1"); err != nil {
		t.Fatal(err)
	}
	if r.dhold.holds != 1 || r.dhold.released != 0 {
		t.Errorf("hold taken %d released %d, want a renewed hold left standing", r.dhold.holds, r.dhold.released)
	}
}
