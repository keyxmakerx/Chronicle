package dmscreen

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// The player's side of a level-up: the story the table row tells, who may
// read it, what a pick must be, and what Finish writes.

type fakeStoryRepo struct {
	fakeLevelUps
	rec     *LevelUpRecord
	settled []string // "from>to"
	picks   *LevelUpPicks
	later   int
	// reopened lists the notes Reopen was given; waitingErr fails Waiting.
	reopened   []string
	waitingErr error
	// settleOK false makes the compare-and-set lose, as a double submit does.
	settleLost bool
}

func (f *fakeStoryRepo) Get(_ context.Context, campaignID, id string) (*LevelUpRecord, error) {
	if f.rec == nil || f.rec.ID != id || f.rec.CampaignID != campaignID {
		return nil, nil
	}
	c := *f.rec
	return &c, nil
}

func (f *fakeStoryRepo) LiveForHero(_ context.Context, campaignID, entityID string) (*LevelUpRecord, error) {
	if f.rec == nil || f.rec.CampaignID != campaignID || f.rec.EntityID != entityID ||
		(f.rec.Status != LevelUpOpen && f.rec.Status != LevelUpWaiting) {
		return nil, nil
	}
	c := *f.rec
	return &c, nil
}

func (f *fakeStoryRepo) Settle(_ context.Context, _, id, from, to string, p *LevelUpPicks) (bool, error) {
	if f.settleLost || f.rec == nil || f.rec.ID != id || f.rec.Status != from {
		return false, nil
	}
	f.rec.Status = to
	f.settled = append(f.settled, from+">"+to)
	f.picks = p
	f.rec.Picks = p
	return true, nil
}

func (f *fakeStoryRepo) MarkLater(context.Context, string, string) error {
	f.later++
	return nil
}

type fakeSheet struct {
	hero    *LevelUpHero
	patches []map[string]any
	owners  []string // who the claim was checked against
	by      []string // who the change was recorded as
	err     error
}

func (f *fakeSheet) Hero(_ context.Context, _, id string) (*LevelUpHero, error) {
	if f.hero == nil || f.hero.ID != id {
		return nil, nil
	}
	return f.hero, nil
}

func (f *fakeSheet) Apply(_ context.Context, _, _, ownerID, actorID string, patch map[string]any) error {
	if f.err != nil {
		return f.err
	}
	f.patches = append(f.patches, patch)
	f.owners = append(f.owners, ownerID)
	f.by = append(f.by, actorID)
	return nil
}

type fakeTable struct {
	row   *LevelRow
	err   error
	asked []int
	user  string
}

func (f *fakeTable) Row(_ context.Context, _ string, _ LevelUpHero, userID string, level int) (*LevelRow, error) {
	f.asked = append(f.asked, level)
	f.user = userID
	return f.row, f.err
}

type fakeHold struct {
	// held makes the hold refuse; heldSide is who has it, "" when unknown.
	held     bool
	heldSide string
	holds    int
	released int
	// renewed makes a successful Hold read as a renewal, not a new grant.
	renewed bool
	// onHold runs inside Hold, so a test can change the world the way a
	// concurrent edit would between the Director's read and the hold.
	onHold func()
}

func (f *fakeHold) Hold(context.Context, string, string, string) (string, HoldResult, error) {
	f.holds++
	if f.onHold != nil {
		f.onHold()
	}
	switch {
	case f.held:
		return f.heldSide, HoldDenied, nil
	case f.renewed:
		return "", HoldRenewed, nil
	}
	return "", HoldGranted, nil
}

func (f *fakeHold) Release(context.Context, string, string, string) error {
	f.released++
	return nil
}

func classRow() *LevelRow {
	return &LevelRow{Level: 4,
		Gives: []LevelGive{
			{ID: "g1", Kind: "increase", Stat: "might", Amount: 1},
			{ID: "g2", Kind: "feature", Name: "Second Wind", Description: "Heal."},
			{ID: "g3", Kind: "ability", Name: "Thunderhead", Ability: map[string]any{"name": "Thunderhead", "distance": "Ranged 10"}},
		},
		Asks: []LevelAsk{
			{ID: "a1", Kind: "skill", Count: 1, From: []string{"Alchemy", "Lore"}},
			{ID: "a2", Kind: "ability", Count: 1, Options: []LevelOption{
				{Name: "Thunderhead", Ability: map[string]any{"name": "Thunderhead"}},
				{Name: "Eye of the Gale", Ability: map[string]any{"name": "Eye of the Gale"}},
			}},
			{ID: "a3", Kind: "perk", Count: 2, From: []string{"Ear", "Eye", "Hand"}},
		},
	}
}

func storyRecord(check bool) *LevelUpRecord {
	return &LevelUpRecord{
		LevelUpItem: LevelUpItem{ID: "lu1", EntityID: "h1", From: 3, To: 4, Status: LevelUpOpen},
		CampaignID:  "c1", CheckPicks: check,
		Extras: []LevelUpExtra{
			{Name: "Everyone's charm", Audience: ExtraAudience{Kind: audienceEveryone}},
			{Name: "Pat's boon", Audience: ExtraAudience{Kind: audiencePlayers, UserIDs: []string{"p1"}}},
			{Name: "Sam's boon", Audience: ExtraAudience{Kind: audiencePlayers, UserIDs: []string{"p2"}}},
		},
	}
}

type storyRig struct {
	repo  *fakeStoryRepo
	sheet *fakeSheet
	table *fakeTable
	hold  *fakeHold
	svc   Service
}

func newStoryRig(check bool, row *LevelRow) *storyRig {
	r := &storyRig{
		repo: &fakeStoryRepo{rec: storyRecord(check)},
		sheet: &fakeSheet{hero: &LevelUpHero{ID: "h1", Name: "Wren", OwnerUserID: "p1", Fields: map[string]any{
			"level": float64(3), "might": float64(2), "skills_json": `["Climb"]`,
		}}},
		table: &fakeTable{row: row},
		hold:  &fakeHold{},
	}
	r.svc = NewService(Sources{
		LevelUps: r.repo, LevelUpSettings: &fakeLevelUpSettings{},
		LevelUpSheet: r.sheet, LevelTable: r.table, LevelUpHold: r.hold,
	})
	return r
}

var (
	pat = Viewer{UserID: "p1", Role: 1}
	sam = Viewer{UserID: "p2", Role: 1}
)

func status(err error) int {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err != nil {
		return http.StatusInternalServerError
	}
	return 0
}

func kinds(cs []StoryCard) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Kind)
	}
	return out
}

func TestLevelUpStoryCards(t *testing.T) {
	r := newStoryRig(true, classRow())
	s, err := r.svc.LevelUpStory(context.Background(), "c1", pat, "lu1")
	if err != nil {
		t.Fatal(err)
	}
	// The table is read for the level the row goes to, as this player.
	if !reflect.DeepEqual(r.table.asked, []int{4}) || r.table.user != "p1" {
		t.Errorf("table asked %v as %q", r.table.asked, r.table.user)
	}
	want := []string{"recap", "numbers", "ask", "ask", "ask", "gives", "extras", "finish"}
	if got := kinds(s.Cards); !reflect.DeepEqual(got, want) {
		t.Fatalf("cards = %v, want %v", got, want)
	}
	if s.HeroName != "Wren" || s.From != 3 || s.To != 4 {
		t.Errorf("recap data = %+v", s)
	}
	// The only number Chronicle derives is a table's own increase.
	n := s.Cards[1].Numbers
	if len(n) != 1 || n[0].Label != "Might" || n[0].Amount != 1 || n[0].Before != "2" || n[0].After != "3" {
		t.Errorf("numbers = %+v", n)
	}
	a := s.Cards[2].Ask
	if a.ID != "a1" || a.Count != 1 || a.Of != 1 || a.Total != 3 || len(a.Options) != 2 {
		t.Errorf("first ask = %+v", a)
	}
	// Extras: this player's own and everyone's, never another player's.
	var names []string
	for _, e := range s.Cards[6].Extras {
		names = append(names, e.Name)
	}
	if !reflect.DeepEqual(names, []string{"Everyone's charm", "Pat's boon"}) {
		t.Errorf("extras = %v", names)
	}
	if len(s.Cards[5].Gives) != 2 {
		t.Errorf("gives = %+v", s.Cards[5].Gives)
	}
}

func TestLevelUpStoryNeverLeaksOthersExtras(t *testing.T) {
	r := newStoryRig(true, classRow())
	r.sheet.hero.OwnerUserID = "p2"
	s, err := r.svc.LevelUpStory(context.Background(), "c1", sam, "lu1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(s)
	if strings.Contains(string(b), "Pat's boon") {
		t.Errorf("another player's extra is in the story: %s", b)
	}
	if !strings.Contains(string(b), "Sam's boon") {
		t.Errorf("own extra missing: %s", b)
	}
}

func TestLevelUpStoryDegrades(t *testing.T) {
	tests := []struct {
		name  string
		build func(r *storyRig)
		want  []string
	}{
		{"no table wired", func(r *storyRig) {
			r.svc = NewService(Sources{LevelUps: r.repo, LevelUpSheet: r.sheet, LevelUpHold: r.hold})
		}, []string{"recap", "extras", "finish"}},
		{"no row for the level", func(r *storyRig) { r.table.row = nil }, []string{"recap", "extras", "finish"}},
		{"table lookup failed", func(r *storyRig) { r.table.err = errors.New("boom") }, []string{"recap", "extras", "finish"}},
		{"no row and nothing offered to this player", func(r *storyRig) { r.table.row = nil; r.repo.rec.Extras = nil }, []string{"recap", "finish"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newStoryRig(true, classRow())
			tt.build(r)
			s, err := r.svc.LevelUpStory(context.Background(), "c1", pat, "lu1")
			if err != nil {
				t.Fatal(err)
			}
			if got := kinds(s.Cards); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("cards = %v, want %v", got, tt.want)
			}
			if s.To != 4 {
				t.Errorf("the level number must still show: %+v", s)
			}
		})
	}
}

func TestLevelUpStoryAccess(t *testing.T) {
	tests := []struct {
		name   string
		viewer Viewer
		build  func(r *storyRig)
		want   int
	}{
		{"owner", pat, func(*storyRig) {}, 0},
		{"another player", sam, func(*storyRig) {}, http.StatusNotFound},
		{"a Director who is not the owner", Viewer{UserID: "dm", Role: 3}, func(*storyRig) {}, http.StatusNotFound},
		{"signed out", Viewer{}, func(*storyRig) {}, http.StatusNotFound},
		{"unclaimed hero", pat, func(r *storyRig) { r.sheet.hero.OwnerUserID = "" }, http.StatusNotFound},
		{"withdrawn", pat, func(r *storyRig) { r.repo.rec.Status = LevelUpWithdrawn }, http.StatusNotFound},
		{"done", pat, func(r *storyRig) { r.repo.rec.Status = LevelUpDone }, http.StatusNotFound},
		{"waiting", pat, func(r *storyRig) { r.repo.rec.Status = LevelUpWaiting }, http.StatusNotFound},
		{"other campaign", pat, func(r *storyRig) { r.repo.rec.CampaignID = "c2" }, http.StatusNotFound},
		{"hero gone", pat, func(r *storyRig) { r.sheet.hero = nil }, http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newStoryRig(true, classRow())
			tt.build(r)
			ctx := context.Background()
			if _, err := r.svc.LevelUpStory(ctx, "c1", tt.viewer, "lu1"); status(err) != tt.want {
				t.Errorf("story: %d, want %d", status(err), tt.want)
			}
			if _, err := r.svc.OpenLevelUp(ctx, "c1", tt.viewer, "lu1"); status(err) != tt.want {
				t.Errorf("open: %d, want %d", status(err), tt.want)
			}
			if _, err := r.svc.PickLevelUp(ctx, "c1", tt.viewer, "lu1", LevelUpPicksInput{}); tt.want != 0 && status(err) != tt.want {
				t.Errorf("pick: %d, want %d", status(err), tt.want)
			}
			if err := r.svc.LaterLevelUp(ctx, "c1", tt.viewer, "lu1"); status(err) != tt.want {
				t.Errorf("later: %d, want %d", status(err), tt.want)
			}
			if tt.want != 0 && (len(r.sheet.patches) != 0 || r.hold.holds != 0) {
				t.Error("a refused request still wrote or took the hold")
			}
		})
	}
}

func goodPicks() LevelUpPicksInput {
	return LevelUpPicksInput{
		Asks:   map[string][]string{"a1": {"Lore"}, "a2": {"Eye of the Gale"}, "a3": {"Ear", "Hand"}},
		Extras: []string{"Pat's boon"},
	}
}

func TestPickLevelUpValidation(t *testing.T) {
	tests := []struct {
		name string
		edit func(p *LevelUpPicksInput)
	}{
		{"too few", func(p *LevelUpPicksInput) { p.Asks["a3"] = []string{"Ear"} }},
		{"too many", func(p *LevelUpPicksInput) { p.Asks["a1"] = []string{"Lore", "Alchemy"} }},
		{"not an option", func(p *LevelUpPicksInput) { p.Asks["a1"] = []string{"Swim"} }},
		{"repeated", func(p *LevelUpPicksInput) { p.Asks["a3"] = []string{"Ear", "Ear"} }},
		{"missing answer", func(p *LevelUpPicksInput) { delete(p.Asks, "a2") }},
		{"unknown ask id", func(p *LevelUpPicksInput) { p.Asks["zz"] = []string{"x"} }},
		{"extra not offered to this player", func(p *LevelUpPicksInput) { p.Extras = []string{"Sam's boon"} }},
		{"extra that does not exist", func(p *LevelUpPicksInput) { p.Extras = []string{"Nope"} }},
		{"extra twice", func(p *LevelUpPicksInput) { p.Extras = []string{"Pat's boon", "Pat's boon"} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newStoryRig(false, classRow())
			p := goodPicks()
			tt.edit(&p)
			_, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", p)
			if status(err) != http.StatusBadRequest {
				t.Fatalf("status = %d (%v), want 400", status(err), err)
			}
			if len(r.sheet.patches) != 0 || len(r.repo.settled) != 0 {
				t.Error("a refused pick wrote something")
			}
		})
	}
}

func TestPickLevelUpWritesOnePatch(t *testing.T) {
	r := newStoryRig(false, classRow())
	res, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks())
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != LevelUpDone {
		t.Errorf("status = %q", res.Status)
	}
	if len(r.sheet.patches) != 1 || r.sheet.by[0] != "p1" {
		t.Fatalf("patches = %v by %v", r.sheet.patches, r.sheet.by)
	}
	p := r.sheet.patches[0]
	if p["level"] != 4 {
		t.Errorf("level = %v", p["level"])
	}
	if p["might"] != float64(3) {
		t.Errorf("might = %v, want the sheet's 2 plus the table's 1", p["might"])
	}
	// Lists merge with what the sheet already holds, as the JSON text the
	// sheet keeps them in.
	if p["skills_json"] != `["Climb","Lore"]` {
		t.Errorf("skills_json = %v", p["skills_json"])
	}
	if p["perks_json"] != `[{"name":"Ear"},{"name":"Hand"}]` {
		t.Errorf("perks_json = %v", p["perks_json"])
	}
	if p["features_json"] != `[{"description":"Heal.","name":"Second Wind"}]` {
		t.Errorf("features_json = %v", p["features_json"])
	}
	var abilities []map[string]any
	if err := json.Unmarshal([]byte(p["abilities_json"].(string)), &abilities); err != nil || len(abilities) != 2 {
		t.Fatalf("abilities_json = %v (%v)", p["abilities_json"], err)
	}
	if abilities[0]["name"] != "Thunderhead" || abilities[1]["name"] != "Eye of the Gale" {
		t.Errorf("abilities = %v", abilities)
	}
	if _, has := p["languages_json"]; has {
		t.Error("a list nothing was added to must not be rewritten")
	}
	if !reflect.DeepEqual(r.repo.settled, []string{"open>done"}) {
		t.Errorf("settled = %v", r.repo.settled)
	}
	if !reflect.DeepEqual(r.repo.picks.Extras, []string{"Pat's boon"}) || r.repo.picks.Asks["a1"][0] != "Lore" {
		t.Errorf("stored picks = %+v", r.repo.picks)
	}
	if r.hold.released != 1 {
		t.Errorf("hold released %d times", r.hold.released)
	}
}

func TestPickLevelUpMergeKeepsOwnedNames(t *testing.T) {
	r := newStoryRig(false, classRow())
	r.sheet.hero.Fields["skills_json"] = `[{"name":"Lore"},"Climb"]`
	if _, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks()); err != nil {
		t.Fatal(err)
	}
	// Lore is already known (as an object), so nothing is added and the
	// sheet's own text is not rewritten.
	if got, has := r.sheet.patches[0]["skills_json"]; has {
		t.Errorf("skills_json = %v, want it left alone", got)
	}
}

func TestPickLevelUpWaitsWhenChecked(t *testing.T) {
	r := newStoryRig(true, classRow())
	res, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks())
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != LevelUpWaiting || len(r.sheet.patches) != 0 {
		t.Errorf("status %q, patches %v: a checked pick must not write", res.Status, r.sheet.patches)
	}
	if !reflect.DeepEqual(r.repo.settled, []string{"open>waiting"}) || r.repo.picks == nil {
		t.Errorf("settled %v, picks %v", r.repo.settled, r.repo.picks)
	}
}

func TestPickLevelUpWithoutTableWritesLevelOnly(t *testing.T) {
	r := newStoryRig(false, nil)
	res, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", LevelUpPicksInput{Extras: []string{"Everyone's charm"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != LevelUpDone || !reflect.DeepEqual(r.sheet.patches, []map[string]any{{"level": 4}}) {
		t.Errorf("status %q patches %v", res.Status, r.sheet.patches)
	}
}

func TestPickLevelUpProtections(t *testing.T) {
	t.Run("a lost compare-and-set writes nothing", func(t *testing.T) {
		r := newStoryRig(false, classRow())
		r.repo.settleLost = true
		_, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks())
		if status(err) != http.StatusConflict || len(r.sheet.patches) != 0 {
			t.Errorf("status %d patches %v", status(err), r.sheet.patches)
		}
	})
	t.Run("a failed write puts the row back", func(t *testing.T) {
		r := newStoryRig(false, classRow())
		r.sheet.err = errors.New("db down")
		_, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks())
		if err == nil {
			t.Fatal("want an error")
		}
		if !reflect.DeepEqual(r.repo.settled, []string{"open>done", "done>open"}) || r.repo.rec.Status != LevelUpOpen {
			t.Errorf("settled %v, status %q", r.repo.settled, r.repo.rec.Status)
		}
		// The player's choices survive the rollback so they can try again.
		if r.repo.rec.Picks == nil || r.repo.rec.Picks.Asks["a1"][0] != "Lore" {
			t.Errorf("picks after a failed write = %+v", r.repo.rec.Picks)
		}
	})
	t.Run("a hero already at the level is refused", func(t *testing.T) {
		r := newStoryRig(false, classRow())
		r.sheet.hero.Fields["level"] = float64(4)
		_, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks())
		if status(err) != http.StatusConflict || len(r.sheet.patches) != 0 {
			t.Errorf("status %d patches %v", status(err), r.sheet.patches)
		}
	})
	t.Run("held in another window is refused", func(t *testing.T) {
		r := newStoryRig(false, classRow())
		r.hold.held, r.hold.heldSide = true, "foundry"
		_, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks())
		if status(err) != http.StatusConflict || len(r.sheet.patches) != 0 {
			t.Errorf("status %d patches %v", status(err), r.sheet.patches)
		}
	})
	t.Run("a non-numeric stat is left alone", func(t *testing.T) {
		r := newStoryRig(false, classRow())
		r.sheet.hero.Fields["might"] = "lots"
		if _, err := r.svc.PickLevelUp(context.Background(), "c1", pat, "lu1", goodPicks()); err != nil {
			t.Fatal(err)
		}
		if _, has := r.sheet.patches[0]["might"]; has {
			t.Errorf("might was rewritten: %v", r.sheet.patches[0]["might"])
		}
	})
}

func TestLevelUpHold(t *testing.T) {
	t.Run("no hold wired always opens", func(t *testing.T) {
		r := newStoryRig(true, classRow())
		r.svc = NewService(Sources{LevelUps: r.repo, LevelUpSheet: r.sheet, LevelTable: r.table})
		o, err := r.svc.OpenLevelUp(context.Background(), "c1", pat, "lu1")
		if err != nil || o.Held {
			t.Errorf("opened = %+v %v", o, err)
		}
	})
	t.Run("taken", func(t *testing.T) {
		r := newStoryRig(true, classRow())
		o, err := r.svc.OpenLevelUp(context.Background(), "c1", pat, "lu1")
		if err != nil || o.Held || r.hold.holds != 1 {
			t.Errorf("opened = %+v %v holds %d", o, err, r.hold.holds)
		}
	})
	t.Run("held elsewhere", func(t *testing.T) {
		r := newStoryRig(true, classRow())
		r.hold.held, r.hold.heldSide = true, "foundry"
		o, err := r.svc.OpenLevelUp(context.Background(), "c1", pat, "lu1")
		if err != nil || !o.Held || o.HeldSide != "foundry" {
			t.Errorf("opened = %+v %v", o, err)
		}
	})
	t.Run("later releases and marks the row", func(t *testing.T) {
		r := newStoryRig(true, classRow())
		if err := r.svc.LaterLevelUp(context.Background(), "c1", pat, "lu1"); err != nil {
			t.Fatal(err)
		}
		if r.hold.released != 1 || r.repo.later != 1 {
			t.Errorf("released %d later %d", r.hold.released, r.repo.later)
		}
	})
}

func TestLevelUpCard(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name   string
		viewer Viewer
		build  func(r *storyRig)
		want   *LevelUpCardView
	}{
		{"open", pat, func(*storyRig) {}, &LevelUpCardView{ID: "lu1", To: 4}},
		{"put away still shows", pat, func(r *storyRig) { r.repo.rec.LaterAt = &now }, &LevelUpCardView{ID: "lu1", To: 4}},
		{"waiting", pat, func(r *storyRig) { r.repo.rec.Status = LevelUpWaiting }, &LevelUpCardView{ID: "lu1", To: 4, Waiting: true}},
		{"someone else", sam, func(*storyRig) {}, nil},
		{"a Director who is not the owner", Viewer{UserID: "dm", Role: 3}, func(*storyRig) {}, nil},
		{"signed out", Viewer{}, func(*storyRig) {}, nil},
		{"done", pat, func(r *storyRig) { r.repo.rec.Status = LevelUpDone }, nil},
		{"withdrawn", pat, func(r *storyRig) { r.repo.rec.Status = LevelUpWithdrawn }, nil},
		{"no row for the hero", pat, func(r *storyRig) { r.repo.rec.EntityID = "other" }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newStoryRig(true, classRow())
			tt.build(r)
			got, err := r.svc.LevelUpCard(context.Background(), "c1", tt.viewer, "h1")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("card = %+v, want %+v", got, tt.want)
			}
		})
	}
}
