package encounters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

func ip(n int) *int { return &n }

// goodFight is a small legal report the cases below change one thing in.
func goodFight() FightInput {
	return FightInput{
		Name: "Ramparts", Status: FightRunning, StartedAt: time.Date(2026, 3, 1, 19, 0, 0, 0, time.UTC), Round: 2,
		Combatants: []FightCombatant{
			{Key: "tyne", Name: "Tyne", Side: SideHeroes},
			{Key: "lich", Name: "The Lich", Side: SideEnemies},
		},
		Events: []FightEvent{{Round: 1, Turn: "tyne", Kind: EventAbility, Who: "tyne", Target: "lich", Label: "Spear Charge", Tier: ip(2), Total: ip(15)}},
	}
}

func TestValidateFight(t *testing.T) {
	long := strings.Repeat("a", 200)
	tests := []struct {
		name    string
		change  func(*FightInput)
		wantErr bool
		check   func(*testing.T, FightInput)
	}{
		{name: "a legal report passes", change: func(*FightInput) {}},
		{name: "no name", change: func(in *FightInput) { in.Name = "  " }, wantErr: true},
		{name: "name too long", change: func(in *FightInput) { in.Name = long }, wantErr: true},
		{name: "bad status", change: func(in *FightInput) { in.Status = "paused" }, wantErr: true},
		{name: "no start", change: func(in *FightInput) { in.StartedAt = time.Time{} }, wantErr: true},
		{name: "negative round", change: func(in *FightInput) { in.Round = -1 }, wantErr: true},
		{name: "bad combatant key", change: func(in *FightInput) { in.Combatants[0].Key = "ty ne" }, wantErr: true},
		{name: "duplicate combatant key", change: func(in *FightInput) { in.Combatants[1].Key = "tyne" }, wantErr: true},
		{name: "bad side", change: func(in *FightInput) { in.Combatants[0].Side = "monsters" }, wantErr: true},
		{name: "bad event kind", change: func(in *FightInput) { in.Events[0].Kind = "explode" }, wantErr: true},
		{name: "tier out of range", change: func(in *FightInput) { in.Events[0].Tier = ip(4) }, wantErr: true},
		{name: "number out of range", change: func(in *FightInput) { in.Events[0].Total = ip(1 << 40) }, wantErr: true},
		{name: "label too long", change: func(in *FightInput) { in.Events[0].Label = long }, wantErr: true},
		{name: "too many combatants", change: func(in *FightInput) {
			in.Combatants = make([]FightCombatant, MaxFightCombatants+1)
		}, wantErr: true},
		{name: "too many events", change: func(in *FightInput) { in.Events = make([]FightEvent, MaxFightEvents+1) }, wantErr: true},
		{name: "markup is stripped from text", change: func(in *FightInput) {
			in.Events[0].Label = "Spear <b>Charge</b><script>x</script>\n"
			in.Name = "Ram <parts"
		}, check: func(t *testing.T, in FightInput) {
			if in.Events[0].Label != "Spear Chargex" || in.Name != "Ram parts" {
				t.Errorf("label %q name %q", in.Events[0].Label, in.Name)
			}
		}},
		{name: "an event naming an unknown combatant is dropped", change: func(in *FightInput) {
			in.Events = append(in.Events, in.Events[0], in.Events[0], in.Events[0])
			in.Events[1].Who, in.Events[2].Target, in.Events[3].Turn = "ghost", "wraith", "spectre"
		}, check: func(t *testing.T, in FightInput) {
			if len(in.Events) != 1 {
				t.Errorf("kept %d events, want only the one naming known combatants: %+v", len(in.Events), in.Events)
			}
		}},
		{name: "a malformed event key is refused", change: func(in *FightInput) { in.Events[0].Who = "a b" }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := goodFight()
			tt.change(&in)
			out, err := validateFight(in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && statusOf(err) != 400 {
				t.Errorf("status %d, want 400", statusOf(err))
			}
			if tt.check != nil && err == nil {
				tt.check(t, out)
			}
		})
	}
}

func TestDecodeFightInput(t *testing.T) {
	if _, err := DecodeFightInput([]byte(`{"name":`)); statusOf(err) != 400 {
		t.Errorf("broken JSON: %v", err)
	}
	if _, err := DecodeFightInput(nil); statusOf(err) != 400 {
		t.Errorf("empty: %v", err)
	}
	if _, err := DecodeFightInput([]byte(`{"name":"x","events":[{"amount":9.5}]}`)); statusOf(err) != 400 {
		t.Errorf("a fractional amount: %v", err)
	}
	for name, body := range map[string]string{
		"a combatant without hidden": `{"name":"x","combatants":[{"key":"a","name":"A","side":"heroes"}]}`,
		"a null hidden":              `{"name":"x","combatants":[{"key":"a","name":"A","side":"heroes","hidden":null}]}`,
		"one of two without hidden":  `{"name":"x","combatants":[{"key":"a","hidden":true},{"key":"b"}]}`,
	} {
		if _, err := DecodeFightInput([]byte(body)); statusOf(err) != 400 || !strings.Contains(err.Error(), "whether it is hidden") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if in, err := DecodeFightInput([]byte(`{"name":"x","combatants":[{"key":"a","hidden":false},{"key":"b","hidden":true}]}`)); err != nil || in.Combatants[0].Hidden || !in.Combatants[1].Hidden {
		t.Errorf("an explicit hidden: %+v %v", in, err)
	}
	in, err := DecodeFightInput([]byte(`{"name":"x","startedAt":"2026-03-01T19:00:00Z","futureField":1,"events":[{"kind":"damage","amount":9,"left":null}]}`))
	if err != nil || in.Events[0].Amount == nil || *in.Events[0].Amount != 9 || in.Events[0].Left != nil {
		t.Errorf("decode: %+v %v", in, err)
	}
}

func TestValidFightKey(t *testing.T) {
	for k, want := range map[string]bool{"abc123": true, "A": true, strings.Repeat("a", 40): true, strings.Repeat("a", 41): false, "": false, "a-b": false, "a/b": false, "a b": false} {
		if ValidFightKey(k) != want {
			t.Errorf("ValidFightKey(%q) = %v", k, !want)
		}
	}
}

// memFightRepo keeps rows in memory with the SQL rules that matter here.
type memFightRepo struct {
	rows []FightRow
	fail error
}

func (m *memFightRepo) Upsert(_ context.Context, _ string, row FightRow, keep int) (string, string, error) {
	if m.fail != nil {
		return "", "", m.fail
	}
	for i, r := range m.rows {
		if r.Origin == row.Origin && r.OriginKey == row.OriginKey {
			if r.Status == FightEnded && row.Status == FightRunning {
				return r.ID, FightEnded, nil
			}
			row.ID = r.ID
			m.rows[i] = row
			return r.ID, row.Status, nil
		}
	}
	row.ID = "rec-" + row.OriginKey
	m.rows = append([]FightRow{row}, m.rows...)
	if len(m.rows) > keep {
		m.rows = m.rows[:keep]
	}
	return row.ID, row.Status, nil
}

func (m *memFightRepo) StatusOf(_ context.Context, _, origin, key string) (string, error) {
	for _, r := range m.rows {
		if r.Origin == origin && r.OriginKey == key {
			return r.Status, m.fail
		}
	}
	return "", m.fail
}

func (m *memFightRepo) Alongside(_ context.Context, _, origin, encounterID string, from, to time.Time, limit int) ([]FightKey, error) {
	var out []FightKey
	for _, r := range m.rows {
		if r.Origin == origin || r.Status != FightEnded || r.EndedAt == nil || !r.StartedAt.Before(to) || !r.EndedAt.After(from) ||
			(encounterID != "" && r.EncounterID != "" && r.EncounterID != encounterID) || len(out) == limit {
			continue
		}
		out = append(out, FightKey{Origin: r.Origin, Key: r.OriginKey})
	}
	return out, m.fail
}

func (m *memFightRepo) Find(_ context.Context, _ string, f FightFilter, limit int) ([]FightRow, error) {
	var out []FightRow
	for _, r := range m.rows {
		if f.Name != "" && !strings.Contains(strings.ToLower(r.Name), strings.ToLower(f.Name)) {
			continue
		}
		if !f.From.IsZero() && (r.StartedAt.Before(f.From) || !r.StartedAt.Before(f.To)) {
			continue
		}
		if !f.Day.IsZero() && r.StartedAt.Format("2006-01-02") != f.Day.Format("2006-01-02") {
			continue
		}
		out = append(out, r)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func (m *memFightRepo) SetOutcome(_ context.Context, _, id, outcome string) (bool, error) {
	for i, r := range m.rows {
		if r.ID != id {
			continue
		}
		var d fightDoc
		if err := json.Unmarshal(r.Data, &d); err != nil {
			return false, err
		}
		d.Outcome = outcome
		var err error
		m.rows[i].Data, err = json.Marshal(d)
		return true, err
	}
	return false, nil
}

func newFightSvc() (*fightRecordService, *memFightRepo) {
	repo := &memFightRepo{}
	s := NewFightRecordService(repo).(*fightRecordService)
	s.now = func() time.Time { return time.Date(2026, 3, 1, 22, 0, 0, 0, time.UTC) }
	return s, repo
}

func TestFightRecordPut(t *testing.T) {
	ctx := context.Background()
	body := func(status string) []byte {
		return []byte(`{"name":"Ramparts","status":"` + status + `","startedAt":"2026-03-01T19:00:00Z","round":3,"combatants":[{"key":"a","name":"A","side":"heroes","hidden":false}],"events":[]}`)
	}
	s, repo := newFightSvc()

	put, err := s.Put(ctx, "c1", "fight1", body("running"))
	if err != nil || put.Status != FightRunning || put.ID == "" {
		t.Fatalf("first put: %+v %v", put, err)
	}
	again, err := s.Put(ctx, "c1", "fight1", body("running"))
	if err != nil || again.ID != put.ID || len(repo.rows) != 1 {
		t.Fatalf("a replay must update the same record: %+v rows=%d %v", again, len(repo.rows), err)
	}
	end, err := s.Put(ctx, "c1", "fight1", body("ended"))
	if err != nil || end.Status != FightEnded || repo.rows[0].EndedAt == nil || !repo.rows[0].EndedAt.Equal(s.now()) {
		t.Fatalf("ending: %+v %v row=%+v", end, err, repo.rows[0])
	}
	late, err := s.Put(ctx, "c1", "fight1", body("running"))
	if err != nil || late.Status != FightEnded || repo.rows[0].Status != FightEnded {
		t.Fatalf("a late running report must not reopen the fight: %+v %v", late, err)
	}
	if _, err := s.Put(ctx, "c1", "bad key", body("running")); statusOf(err) != 400 {
		t.Errorf("bad key: %v", err)
	}
	if _, err := s.Put(ctx, "c1", "fight2", []byte(`{"name":"x"}`)); statusOf(err) != 400 {
		t.Errorf("an incomplete report: %v", err)
	}
	repo.fail = errors.New("db down")
	if _, err := s.Put(ctx, "c1", "fight3", body("running")); statusOf(err) != 500 {
		t.Errorf("a storage failure must be an app error, got %v", err)
	}
}

func lineWith(kind, name string, hp []*int, max *int, conds ...string) RunLine {
	return RunLine{ID: name, Kind: kind, Name: name, HP: hp, Max: max, Conds: conds}
}

func TestFightFromRun(t *testing.T) {
	started := time.Date(2026, 3, 1, 19, 0, 0, 0, time.UTC)
	ended := started.Add(2 * time.Hour)
	run := &Run{
		EncounterID: "enc1", Name: "Ramparts", Round: 4, StartedAt: &started,
		Lines: []RunLine{
			lineWith(LineHero, "Tyne", []*int{ip(0)}, ip(30), "dazed"),
			lineWith(LineHero, "Bryn", []*int{nil}, ip(30)),
			lineWith(LineCreature, "Goblin", []*int{ip(0), ip(0)}, ip(10)),
			lineWith(LineCreature, "Hobgoblin", []*int{ip(0), ip(5)}, ip(10), "bleeding"),
			{ID: "r5", Kind: LineCreature, Name: "Reinforcement", HP: []*int{nil}, Waiting: true},
		},
	}
	in := fightFromRun(run, ended)
	if in.Status != FightEnded || in.Round != 4 || !in.StartedAt.Equal(started) || !in.EndedAt.Equal(ended) || in.Name != "Ramparts" {
		t.Fatalf("header: %+v", in)
	}
	type want struct {
		name, side string
		hidden     bool
		down       bool
	}
	wants := []want{
		{"Tyne", SideHeroes, false, true}, {"Bryn", SideHeroes, false, false},
		{"Goblin ×2", SideEnemies, false, true}, {"Hobgoblin ×2", SideEnemies, false, false},
		{"Reinforcement", SideEnemies, true, false},
	}
	if len(in.Combatants) != len(wants) {
		t.Fatalf("combatants: %+v", in.Combatants)
	}
	for i, w := range wants {
		c := in.Combatants[i]
		if c.Name != w.name || c.Side != w.side || c.Hidden != w.hidden || c.Down != w.down {
			t.Errorf("combatant %d = %+v, want %+v", i, c, w)
		}
	}
	if len(in.Events) != 2 || in.Events[0].Kind != EventCondition || in.Events[0].Label != "dazed" || in.Events[0].Round != 4 ||
		in.Events[0].Who != in.Combatants[0].Key || in.Events[1].Label != "bleeding" {
		t.Errorf("events: %+v", in.Events)
	}
	if _, err := validateFight(in); err != nil {
		t.Errorf("a record made from a run must pass its own validation: %v", err)
	}
	// A fight begun before the start was kept is dated by its end.
	run.StartedAt = nil
	if got := fightFromRun(run, ended); !got.StartedAt.Equal(ended) {
		t.Errorf("started %v, want the end time", got.StartedAt)
	}
}

func TestFightFromRunFitsItsText(t *testing.T) {
	long := strings.Repeat("é", MaxNameChars) // the longest a line's name may be
	tests := []struct {
		name     string
		line     RunLine
		wantName string
		wantEv   int
	}{
		{"a longest name with copies", lineWith(LineCreature, long, []*int{nil, nil, nil}, nil), long + " ×3", 0},
		{"a name past the limit is cut on a rune", lineWith(LineCreature, strings.Repeat("é", 200), []*int{nil, nil}, nil), strings.Repeat("é", MaxFightCombName-3) + " ×2", 0},
		{"a name that is only markup", lineWith(LineHero, "<b></b>", []*int{nil}, nil), "Unnamed", 0},
		{"markup is stripped, copies kept", lineWith(LineCreature, "<i>Ogre</i>", []*int{nil, nil}, nil), "Ogre ×2", 0},
		{"a condition too long is skipped", lineWith(LineHero, "Tyne", []*int{nil}, nil, strings.Repeat("x", MaxFightLabel+1), "dazed", "<br>"), "Tyne", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run := &Run{Name: "Ramparts", Lines: []RunLine{tt.line}}
			in := fightFromRun(run, time.Date(2026, 3, 1, 21, 0, 0, 0, time.UTC))
			if in.Combatants[0].Name != tt.wantName || len(in.Events) != tt.wantEv {
				t.Errorf("name %q events %d, want %q %d", in.Combatants[0].Name, len(in.Events), tt.wantName, tt.wantEv)
			}
			if _, err := validateFight(in); err != nil {
				t.Errorf("the record must pass validation: %v", err)
			}
		})
	}
	if got := fightFromRun(&Run{Name: "<>"}, time.Now()).Name; got != "Unnamed fight" {
		t.Errorf("an empty run name: %q", got)
	}
}

// failingFights is a fight log that always fails.
type failingFights struct{ FightRecordService }

func (failingFights) SaveRun(context.Context, string, *Run, time.Time) error {
	return errors.New("db down")
}

func TestRunEndKeepsAFightRecord(t *testing.T) {
	ctx := context.Background()
	start := func(t *testing.T) (RunService, string) {
		runs, _, _, id := newRunTest(t)
		return runs, id
	}

	t.Run("an ended fight is saved", func(t *testing.T) {
		runs, id := start(t)
		svc, repo := newFightSvc()
		runs.(*runService).SetFightRecords(svc)
		view, err := runs.Start(ctx, "c1", dm, RunStart{EncounterID: id})
		if err != nil || view.Run.StartedAt == nil {
			t.Fatalf("start: %+v %v", view, err)
		}
		// The client's copy of the start time is never trusted on a save.
		forged := *view.Run
		stamp := time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC)
		forged.StartedAt = &stamp
		saved, err := runs.Save(ctx, "c1", dm, RunSave{Version: view.Version, Run: &forged})
		if err != nil || !saved.Run.StartedAt.Equal(*view.Run.StartedAt) {
			t.Fatalf("save: %+v %v", saved, err)
		}
		rep, err := runs.End(ctx, "c1", dm)
		if err != nil || rep.Name != "Ramparts fight" {
			t.Fatalf("end: %+v %v", rep, err)
		}
		if len(repo.rows) != 1 {
			t.Fatalf("records kept: %d", len(repo.rows))
		}
		r := repo.rows[0]
		if r.Origin != FightOriginChronicle || r.Status != FightEnded || r.Name != "Ramparts fight" || r.EncounterID != id ||
			!strings.HasPrefix(r.OriginKey, id+"-") || !r.StartedAt.Equal(*view.Run.StartedAt) {
			t.Errorf("record: %+v", r)
		}
	})
	t.Run("a failed save never fails the end", func(t *testing.T) {
		runs, id := start(t)
		runs.(*runService).SetFightRecords(failingFights{})
		if _, err := runs.Start(ctx, "c1", dm, RunStart{EncounterID: id}); err != nil {
			t.Fatal(err)
		}
		rep, err := runs.End(ctx, "c1", dm)
		if err != nil || rep.Name != "Ramparts fight" || rep.Lines == nil {
			t.Fatalf("end: %+v %v", rep, err)
		}
	})
	t.Run("ending no fight keeps nothing", func(t *testing.T) {
		runs, _ := start(t)
		svc, repo := newFightSvc()
		runs.(*runService).SetFightRecords(svc)
		if _, err := runs.End(ctx, "c1", dm); err != nil || len(repo.rows) != 0 {
			t.Fatalf("rows %d err %v", len(repo.rows), err)
		}
	})
}

func TestRunEndKeepsNothingForAScene(t *testing.T) {
	rig := newSceneRig(t)
	ctx := context.Background()
	svc, repo := newFightSvc()
	rig.runs.(*runService).SetFightRecords(svc)
	if _, err := rig.runs.Start(ctx, "c1", dm, RunStart{EncounterID: rig.id}); err != nil {
		t.Fatalf("start scene: %v", err)
	}
	if _, err := rig.runs.End(ctx, "c1", dm); err != nil {
		t.Fatalf("end: %v", err)
	}
	if len(repo.rows) != 0 {
		t.Errorf("a scene kept %d fight records", len(repo.rows))
	}
}

// A hidden creature, a Malice event and a monster's Stamina are what a player
// must never read; the Director reads all of it.
func privacyRecord() FightRecord {
	return FightRecord{
		ID: "r1", Name: "The Lich's Crypt", Origin: FightOriginFoundry, Status: FightEnded, Rounds: 2,
		StartedAt: time.Date(2026, 3, 1, 19, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 3, 1, 21, 0, 0, 0, time.UTC),
		Combatants: []FightCombatant{
			{Key: "tyne", Name: "Tyne", Side: SideHeroes},
			{Key: "lich", Name: "The Lich", Side: SideEnemies, Down: true},
			{Key: "shade", Name: "Hidden Shade", Side: SideEnemies, Hidden: true, Down: true},
			{Key: "bell", Name: "Alarm Bell", Side: SideOthers},
		},
		Events: []FightEvent{
			{Round: 1, Turn: "tyne", Kind: EventAbility, Who: "tyne", Target: "lich", Label: "Spear Charge", Tier: ip(2), Total: ip(15)},
			{Round: 1, Turn: "tyne", Kind: EventDamage, Who: "tyne", Target: "lich", Amount: ip(9), Left: ip(51)},
			{Round: 1, Turn: "tyne", Kind: EventCondition, Who: "tyne", Target: "lich", Label: "dazed"},
			{Round: 1, Turn: "lich", Kind: EventMalice, Label: "Malice rises", Amount: ip(7)},
			{Round: 1, Turn: "shade", Kind: EventAbility, Who: "shade", Target: "tyne", Label: "Shadow Grasp", Tier: ip(3)},
			{Round: 2, Turn: "lich", Kind: EventAbility, Who: "lich", Target: "shade", Label: "Raise"},
			{Round: 2, Turn: "lich", Kind: EventDamage, Who: "lich", Target: "tyne", Amount: ip(4), Left: ip(21)},
			{Round: 2, Turn: "tyne", Kind: EventDamage, Who: "tyne", Target: "bell", Amount: ip(1), Left: ip(0)},
			{Round: 2, Turn: "tyne", Kind: EventDown, Who: "shade"},
			{Round: 2, Kind: EventNote, Label: "The DM says the lich is the king"},
		},
	}
}

func TestForTableName(t *testing.T) {
	tests := []struct {
		scene, want string
	}{{"", "A fight"}, {"The Crypt Door", "The Crypt Door"}}
	for _, tt := range tests {
		rec := privacyRecord()
		rec.Scene = tt.scene
		rec.Outcome = "The heroes won"
		got := forTable(rec)
		if got.Name != tt.want || got.Outcome != "The heroes won" || rec.Name != "The Lich's Crypt" {
			t.Errorf("scene %q: name %q outcome %q (original %q)", tt.scene, got.Name, got.Outcome, rec.Name)
		}
		for _, ev := range got.Events {
			if ev.Kind == EventNote {
				t.Errorf("a note reached the table: %+v", ev)
			}
		}
	}
}

func TestForTable(t *testing.T) {
	rec := privacyRecord()
	before := len(rec.Events)
	got := forTable(rec)
	if len(rec.Events) != before || len(rec.Combatants) != 4 {
		t.Fatal("forTable changed the record it was given")
	}
	for _, c := range got.Combatants {
		if c.Hidden || c.Key == "shade" {
			t.Errorf("a hidden combatant is still listed: %+v", c)
		}
	}
	for _, ev := range got.Events {
		if ev.Kind == EventMalice {
			t.Errorf("Malice reached the table: %+v", ev)
		}
		for _, k := range []string{ev.Who, ev.Target, ev.Turn} {
			if k == "shade" {
				t.Errorf("an event about the hidden creature reached the table: %+v", ev)
			}
		}
		if ev.Kind == EventDamage && ev.Target != "tyne" && ev.Left != nil {
			t.Errorf("a monster's Stamina reached the table: %+v", ev)
		}
	}
	var heroLeft bool
	for _, ev := range got.Events {
		if ev.Kind == EventDamage && ev.Target == "tyne" && ev.Left != nil && *ev.Left == 21 {
			heroLeft = true
		}
	}
	if !heroLeft {
		t.Error("a hero's own Stamina left was dropped")
	}
	// 10 events: malice, the shade's ability, the Lich raising the shade, the
	// shade going down and the note are dropped.
	if len(got.Events) != 5 {
		t.Errorf("%d events kept: %+v", len(got.Events), got.Events)
	}
}

// answerAs reads the lookup the way a connected AI app does.
func answerAs(t *testing.T, l *AIFights, a aiplug.Actor, fields map[string]any) string {
	t.Helper()
	_, text, err := l.Answer(context.Background(), "c1", a, aiplug.Record{Fields: fields})
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	return text
}

var (
	directorActor = aiplug.Actor{UserID: "dm", Role: int(permissions.RoleOwner)}
	playerActor   = aiplug.Actor{UserID: "p1", Role: int(permissions.RolePlayer), ReadsOwnNotes: true}
	safeOwner     = aiplug.Actor{UserID: "dm", Role: int(permissions.RolePlayer)}
)

// fightsWith is the lookup over a log holding the privacy record.
func fightsWith(t *testing.T) *AIFights {
	t.Helper()
	svc, _ := newFightSvc()
	repo := svc.repo.(*memFightRepo)
	rec := privacyRecord()
	in := FightInput{Name: rec.Name, Status: rec.Status, StartedAt: rec.StartedAt, Round: rec.Rounds, Combatants: rec.Combatants, Events: rec.Events}
	end := rec.UpdatedAt
	in.EndedAt = &end
	if _, err := svc.store(context.Background(), "c1", FightOriginFoundry, "k1", in); err != nil {
		t.Fatal(err)
	}
	_ = repo
	return NewAIFights(svc)
}

func TestAIFightsPrivacy(t *testing.T) {
	l := fightsWith(t)
	ask := map[string]any{"name": "crypt"}

	director := answerAs(t, l, directorActor, ask)
	for _, want := range []string{
		"Hidden Shade (down, hidden from players)", "Malice", "51 left", "Shadow Grasp", "Raise", "Alarm Bell",
		"Round 1 · Tyne's turn: Tyne used Spear Charge on The Lich (tier 2, 15); The Lich took 9, 51 left; The Lich is dazed",
	} {
		if !strings.Contains(director, want) {
			t.Errorf("the Director's answer lacks %q:\n%s", want, director)
		}
	}

	for name, a := range map[string]aiplug.Actor{"a player's key": playerActor, "the owner's players-view key": safeOwner} {
		got := answerAs(t, l, a, map[string]any{"name": "fight"})
		for _, leak := range []string{"Shade", "Shadow Grasp", "Malice", "51 left", "Raise"} {
			if strings.Contains(got, leak) {
				t.Errorf("%s reads %q:\n%s", name, leak, got)
			}
		}
		for _, want := range []string{"The Lich", "Spear Charge", "21 left", "Alarm Bell"} {
			if want == "21 left" {
				// Only one "left" may remain: the hero's.
				if strings.Count(got, "left") != 1 || !strings.Contains(got, want) {
					t.Errorf("%s: want exactly the hero's Stamina left:\n%s", name, got)
				}
				continue
			}
			if !strings.Contains(got, want) {
				t.Errorf("%s lacks %q:\n%s", name, want, got)
			}
		}
	}
}

func TestAIFightsListAndLookup(t *testing.T) {
	l := fightsWith(t)
	list := answerAs(t, l, playerActor, nil)
	for _, want := range []string{"A fight", "1 Mar 2026", "Foundry", "ended", "2 rounds", "down: The Lich"} {
		if !strings.Contains(list, want) {
			t.Errorf("list lacks %q:\n%s", want, list)
		}
	}
	if strings.Contains(list, "Shade") {
		t.Errorf("the list names a hidden creature to a player:\n%s", list)
	}
	if dmList := answerAs(t, l, directorActor, nil); !strings.Contains(dmList, "Hidden Shade") {
		t.Errorf("the Director's list lacks the hidden creature:\n%s", dmList)
	}
	if got := answerAs(t, l, playerActor, map[string]any{"date": "2026-03-01"}); !strings.Contains(got, "## Fight · A fight") {
		t.Errorf("by date:\n%s", got)
	}
	for name, fields := range map[string]map[string]any{
		"no such name": {"name": "dragon"}, "no such day": {"date": "2026-03-02"}, "bad day": {"date": "1st of March"},
	} {
		if _, _, err := l.Answer(context.Background(), "c1", playerActor, aiplug.Record{Fields: fields}); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	empty := NewAIFights(NewFightRecordService(&memFightRepo{}))
	if got := answerAs(t, empty, playerActor, nil); !strings.Contains(got, "No fights kept yet") {
		t.Errorf("empty log:\n%s", got)
	}
}

func TestAIFightsRunningFight(t *testing.T) {
	svc, _ := newFightSvc()
	in := goodFight()
	if _, err := svc.store(context.Background(), "c1", FightOriginChronicle, "k", in); err != nil {
		t.Fatal(err)
	}
	got := answerAs(t, NewAIFights(svc), playerActor, map[string]any{"name": "fight"})
	if !strings.Contains(got, "In progress, as of") || !strings.Contains(got, "the Fight tab") {
		t.Errorf("a running fight must say so:\n%s", got)
	}
}

func TestAIFightsToolIsNotOwnerOnly(t *testing.T) {
	info := (&AIFights{}).LookupInfo()
	if info.Tool.Name != "fights" || info.Tool.Title != "Fights" || info.Tool.Did != "Looked at past fights" || info.Tool.Owner {
		t.Errorf("tool: %+v", info.Tool)
	}
}

// The fight's name is the Director's: a player's key is shown the scene or "A
// fight", and cannot find a fight by the Director's name.
func TestAIFightsHidesTheDirectorsFightName(t *testing.T) {
	l := fightsWith(t)
	ctx := context.Background()
	for who, a := range map[string]aiplug.Actor{"a player": playerActor, "the owner's players-view key": safeOwner} {
		for _, fields := range []map[string]any{nil, {"date": "2026-03-01"}, {"name": "fight"}} {
			got := answerAs(t, l, a, fields)
			if strings.Contains(got, "Lich's Crypt") {
				t.Errorf("%s %v reads the Director's fight name:\n%s", who, fields, got)
			}
			if !strings.Contains(got, "A fight") || !strings.Contains(got, "1 Mar 2026") {
				t.Errorf("%s %v: want \"A fight\" and the day:\n%s", who, fields, got)
			}
		}
		for _, probe := range []string{"crypt", "Lich's Crypt", "lich"} {
			_, text, err := l.Answer(ctx, "c1", a, aiplug.Record{Fields: map[string]any{"name": probe}})
			if err == nil {
				t.Errorf("%s: name %q found a fight by the Director's name:\n%s", who, probe, text)
			}
		}
	}
	if got := answerAs(t, l, directorActor, map[string]any{"name": "crypt"}); !strings.Contains(got, "## Fight · The Lich's Crypt") {
		t.Errorf("the Director still finds it by its name:\n%s", got)
	}
}

func TestAIFightsPlayerFindsBySceneName(t *testing.T) {
	svc, _ := newFightSvc()
	in := goodFight()
	in.Name, in.Scene = "The Lich's Crypt", "Bridge of Sighs"
	if _, err := svc.store(context.Background(), "c1", FightOriginFoundry, "k", in); err != nil {
		t.Fatal(err)
	}
	l := NewAIFights(svc)
	got := answerAs(t, l, playerActor, map[string]any{"name": "bridge"})
	if !strings.Contains(got, "## Fight · Bridge of Sighs") || strings.Contains(got, "Crypt") {
		t.Errorf("by scene name:\n%s", got)
	}
}

func TestIsDeadlock(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"a deadlock", &mysql.MySQLError{Number: 1213}, true},
		{"a wrapped deadlock", fmt.Errorf("insert fight record: %w", &mysql.MySQLError{Number: 1213}), true},
		{"a duplicate key", &mysql.MySQLError{Number: 1062}, false},
		{"another error", errors.New("db down"), false},
	}
	for _, tt := range tests {
		if got := isDeadlock(tt.err); got != tt.want {
			t.Errorf("%s: %v", tt.name, got)
		}
	}
}

type heardFights []EndedFight

func (h *heardFights) FightOver(_ string, f EndedFight) { *h = append(*h, f) }

// Foundry reports a fight over and over; only the report that ends it says so,
// and a world catching up on an old fight says nothing.
func TestFightRecordSaysOnceThatAFightIsOver(t *testing.T) {
	ctx := context.Background()
	s, _ := newFightSvc()
	var heard heardFights
	s.SetOverListener(&heard)
	body := func(status, ended string) []byte {
		if ended != "" {
			ended = `"endedAt":"` + ended + `",`
		}
		return []byte(`{"name":"Den","status":"` + status + `","startedAt":"2026-02-20T19:00:00Z",` + ended + `"round":3,"combatants":[
			{"key":"a","name":"Wolf","side":"enemies","hidden":false,"pageId":"wolf","down":true},{"key":"b","name":"Elk","side":"enemies","hidden":false,"pageId":"elk"},
			{"key":"c","name":"Stray","side":"enemies","hidden":false,"down":true}],"events":[]}`)
	}
	for _, step := range []struct {
		key, status, ended string
		want               int
	}{
		{"f1", "running", "", 0}, {"f1", "ended", "", 1}, {"f1", "ended", "", 1}, {"f1", "running", "", 1},
		{"old", "ended", "2026-02-20T22:00:00Z", 1}, {"f2", "ended", "2026-03-01T21:00:00Z", 2},
	} {
		if _, err := s.Put(ctx, "c1", step.key, body(step.status, step.ended)); err != nil {
			t.Fatal(err)
		}
		if len(heard) != step.want {
			t.Fatalf("after %+v heard %d, want %d", step, len(heard), step.want)
		}
	}
	if f := heard[0]; f.Name != "Den" || len(f.Creatures) != 2 || f.Creatures[0].Down != 1 || f.Creatures[1].Down != 0 {
		t.Errorf("heard %+v", f)
	}
}

// A fight run in the Fight tab and in Foundry at once is over twice; the second
// report names the first, whichever program it came from. The same encounter
// fought again later the same evening is another fight.
func TestFightOverNamesTheOtherProgramsReport(t *testing.T) {
	ctx := context.Background()
	s, _ := newFightSvc()
	var heard heardFights
	s.SetOverListener(&heard)
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	at := func(h, m int) time.Time { return day.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute) }
	chronicle := func(enc string, from, to time.Time) []string {
		t.Helper()
		run := &Run{EncounterID: enc, Name: "Den", StartedAt: &from}
		if err := s.SaveRun(ctx, "c1", run, to); err != nil {
			t.Fatal(err)
		}
		return s.OtherReports(ctx, "c1", FightOriginChronicle, fightFromRun(run, to))
	}
	foundry := func(key, enc string, from, to time.Time) []string {
		t.Helper()
		body := `{"name":"Den","encounterId":"` + enc + `","status":"ended","startedAt":"` + from.Format(time.RFC3339) + `","endedAt":"` + to.Format(time.RFC3339) + `","round":3,"combatants":[],"events":[]}`
		if _, err := s.Put(ctx, "c1", key, []byte(body)); err != nil {
			t.Fatal(err)
		}
		return heard[len(heard)-1].Also
	}
	first := "chronicle:" + runFightKey(&Run{EncounterID: "den"}, at(15, 0))
	for _, step := range []struct {
		name string
		got  []string
		want string
	}{
		{"the first report names nobody", chronicle("den", at(14, 0), at(15, 0)), ""},
		{"Foundry's of the same fight, without its encounter", foundry("f1", "", at(14, 5), at(15, 20)), first},
		{"the encounter fought again", chronicle("den", at(16, 0), at(17, 0)), ""},
		{"Foundry reports first", foundry("f2", "elk", at(18, 0), at(19, 0)), ""},
		{"then Chronicle", chronicle("elk", at(17, 55), at(19, 30)), "foundry:f2"},
		{"a different encounter at the same time", chronicle("bear", at(18, 0), at(19, 0)), ""},
	} {
		if got := strings.Join(step.got, " "); got != step.want {
			t.Errorf("%s: names %q, want %q", step.name, got, step.want)
		}
	}
}
