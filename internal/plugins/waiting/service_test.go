package waiting

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type fakeRepo struct {
	states  map[string]map[string]State
	rings   map[string]bool
	started *time.Time
	counted string
}

func newRepo() *fakeRepo {
	return &fakeRepo{states: map[string]map[string]State{}, rings: map[string]bool{}}
}

func (r *fakeRepo) edit(user, key string, fn func(*State)) {
	if r.states[user] == nil {
		r.states[user] = map[string]State{}
	}
	st := r.states[user][key]
	fn(&st)
	r.states[user][key] = st
}
func (r *fakeRepo) States(context.Context, string) (map[string]map[string]State, error) {
	return r.states, nil
}
func (r *fakeRepo) Seen(_ context.Context, _, user, key string, at time.Time, was bool) error {
	r.edit(user, key, func(s *State) { s.FirstSeen, s.WasThere = &at, was })
	return nil
}
func (r *fakeRepo) Gone(_ context.Context, _, user, key string) error {
	delete(r.states[user], key)
	return nil
}
func (r *fakeRepo) Told(_ context.Context, _, user, key string, at time.Time) error {
	r.edit(user, key, func(s *State) { s.ToldAt = &at })
	return nil
}
func (r *fakeRepo) ToldIn(_ context.Context, user string) ([]string, error) {
	for _, s := range r.states[user] {
		if s.ToldAt != nil {
			return []string{"c1"}, nil
		}
	}
	return nil, nil
}
func (r *fakeRepo) Hide(_ context.Context, _, user, key, mark string, at time.Time) error {
	r.edit(user, key, func(s *State) { s.HiddenMark, s.HiddenAt = mark, &at })
	return nil
}
func (r *fakeRepo) Rang(_ context.Context, _, user, key string, _ time.Time) (bool, error) {
	k := user + "|" + key
	was := r.rings[k]
	r.rings[k] = true
	return !was, nil
}
func (r *fakeRepo) Started(_ context.Context, _ string, now time.Time) (time.Time, string, error) {
	if r.started == nil {
		r.started = &now
	}
	return *r.started, r.counted, nil
}
func (r *fakeRepo) Counted(_ context.Context, _, needs string) error {
	r.counted = needs
	return nil
}

// world is a campaign: dm owns it, co is a co-Director, devin plays Quill and
// priya plays Sorrel.
type world struct {
	needs     string
	heroes    []Hero
	creatures []Creature
	emptied   []Emptied
	requests  []Request
	night     *Night
	rings     []Ring
}

func (w *world) Unready(context.Context, string, Viewer) ([]Hero, error) { return w.heroes, nil }

func (w *world) Needs(context.Context, string) string { return w.needs }

// Mine deliberately answers with everyone's heroes: the service must still
// keep only the asker's.
func (w *world) Mine(context.Context, string, string) ([]Hero, error) { return w.heroes, nil }
func (w *world) Emptied(context.Context, string, time.Time) ([]Emptied, error) {
	return w.emptied, nil
}
func (w *world) Requests(context.Context, string, string) ([]Request, error) { return w.requests, nil }
func (w *world) Next(context.Context, string, time.Time) (*Night, error)     { return w.night, nil }
func (w *world) Campaigns(context.Context) ([]string, error)                 { return []string{"c"}, nil }
func (w *world) SyncedSince(context.Context, time.Time) ([]string, error)    { return nil, nil }
func (w *world) People(context.Context, string) ([]Person, error) {
	return []Person{{UserID: "dm", Name: "Mara", Director: true, Owner: true}, {UserID: "co", Name: "Ilse", Director: true},
		{UserID: "devin", Name: "Devin"}, {UserID: "priya", Name: "Priya"}}, nil
}
func (w *world) Ring(_ context.Context, r Ring) error { w.rings = append(w.rings, r); return nil }

type fights struct{ w *world }

func (f fights) Unready(context.Context, string, Viewer) ([]Creature, error) {
	return f.w.creatures, nil
}

func full() *world {
	return &world{needs: "v1",
		heroes: []Hero{
			{ID: "quill", Name: "Quill", PlayerID: "devin", PlayerName: "Devin", Missing: []Need{{"stamina_max", "Stamina"}, {"skills_json", "skills"}}},
			{ID: "sorrel", Name: "Sorrel", PlayerID: "priya", PlayerName: "Priya", Missing: []Need{{"class", "class"}}},
		},
		creatures: []Creature{{ID: "ogre", Name: "River ogre", Encounter: "Ambush at the toll", Missing: []Need{{"stamina", "Stamina"}}}},
		requests:  []Request{{Key: "ai", Title: "Your AI asks for 1 change", URL: "/campaigns/c/ai", Count: 1}},
	}
}

func build(w *world, r *fakeRepo) Service {
	return NewService(r, Sources{Heroes: w, Creatures: fights{w}, Emptied: w, Requests: w, Nights: w, People: w, Ringer: w})
}

// noon is a Tuesday; the game is that Saturday unless a test moves the clock.
var noon = time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)

const gameDay = "2027-01-09"

func keys(ls []Line) string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Key)
	}
	return strings.Join(out, " ")
}

func TestDirectorListWhoSeesWhat(t *testing.T) {
	ctx := context.Background()
	friday := noon.AddDate(0, 0, 3)
	old := noon.AddDate(0, 0, -4)
	for _, tc := range []struct {
		name  string
		v     Viewer
		now   time.Time
		night bool
		setup func(*world, *fakeRepo)
		want  string
	}{
		{"players go first while the game is days off", Viewer{"dm", true, true}, noon, true, nil, "creature:ogre request:ai"},
		{"the day before, what is still open arrives", Viewer{"dm", true, true}, friday, true, nil, "hero:quill hero:sorrel creature:ogre request:ai"},
		{"a co-Director never gets the owner's requests", Viewer{"co", true, false}, friday, true, nil, "hero:quill hero:sorrel creature:ogre"},
		{"no game planned: three quiet days first", Viewer{"dm", true, true}, noon, false,
			func(_ *world, r *fakeRepo) { _ = r.Seen(ctx, "c", "devin", "hero:quill", old, false) }, "hero:quill creature:ogre request:ai"},
		{"a hero nobody plays goes straight to the Director", Viewer{"dm", true, true}, noon, true,
			func(w *world, _ *fakeRepo) { w.heroes[0].PlayerID, w.heroes[0].PlayerName = "", "" }, "hero:quill creature:ogre request:ai"},
		{"an emptied sheet arrives at once", Viewer{"dm", true, true}, noon, true,
			func(w *world, _ *fakeRepo) {
				w.emptied = []Emptied{{EntityID: "sorrel", Name: "Sorrel", RowID: 7, Lost: []Need{{"level", "level"}}, At: noon}}
			}, "emptied:7 creature:ogre request:ai"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, r := full(), newRepo()
			if tc.night {
				w.night = &Night{Key: "n", Date: gameDay}
			}
			if tc.setup != nil {
				tc.setup(w, r)
			}
			got, err := build(w, r).Director(ctx, "c", tc.v, tc.now)
			if err != nil || keys(got) != tc.want {
				t.Fatalf("got %q, %v; want %q", keys(got), err, tc.want)
			}
		})
	}
}

func TestPlayerGetsOnlyTheirOwnHero(t *testing.T) {
	ctx, w := context.Background(), full()
	w.night = &Night{Key: "n", Date: gameDay}
	s := build(w, newRepo())
	if _, err := s.Director(ctx, "c", Viewer{UserID: "devin"}, noon); err == nil {
		t.Fatal("a player was given the Director's list")
	}
	got, err := s.Mine(ctx, "c", "devin", noon)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %v, %v", got, err)
	}
	b, _ := json.Marshal(got)
	for _, other := range []string{"Sorrel", "Priya", "priya", "ogre", "toll", "AI", "sorrel"} {
		if strings.Contains(string(b), other) {
			t.Errorf("the player's list names %q: %s", other, b)
		}
	}
	if got[0].Title != "Quill isn’t ready and plays on Saturday" || got[0].Why != "Stamina and skills are missing." {
		t.Errorf("words: %q / %q", got[0].Title, got[0].Why)
	}
	if none, _ := s.Mine(ctx, "c", "stranger", noon); len(none) != 0 {
		t.Errorf("someone with no hero got %v", none)
	}
	if none, _ := s.Mine(ctx, "c", "", noon); len(none) != 0 {
		t.Errorf("nobody signed in got %v", none)
	}
}

func TestNotNowHoldsUntilItChangesOrTheDayBefore(t *testing.T) {
	ctx, w, r := context.Background(), full(), newRepo()
	w.night = &Night{Key: "n", Date: gameDay}
	s, dm := build(w, r), Viewer{"dm", true, true}
	if err := s.Hide(ctx, "c", dm, "creature:ogre", noon); err != nil {
		t.Fatal(err)
	}
	has := func(now time.Time) bool {
		l, _ := s.Director(ctx, "c", dm, now)
		return strings.Contains(keys(l), "ogre")
	}
	if has(noon.Add(time.Hour)) {
		t.Error("still listed after Not now")
	}
	if l, _ := s.Director(ctx, "c", Viewer{"co", true, false}, noon); !strings.Contains(keys(l), "ogre") {
		t.Error("one person's Not now hid it from another")
	}
	friday := noon.AddDate(0, 0, 3)
	if !has(friday) {
		t.Error("didn't come back the day before the game")
	}
	_ = s.Hide(ctx, "c", dm, "creature:ogre", friday)
	if has(friday.Add(time.Hour)) {
		t.Error("Not now on the day before didn't hold")
	}
	w.creatures[0].Missing = append(w.creatures[0].Missing, Need{"speed", "speed"})
	if !has(friday.Add(time.Hour)) {
		t.Error("didn't come back when it changed")
	}
	if err := s.Hide(ctx, "c", Viewer{UserID: "devin"}, "hero:sorrel", noon); err == nil {
		t.Error("a player put away someone else's line")
	}
}

func rung(w *world) string {
	var out []string
	for _, r := range w.rings {
		out = append(out, r.UserID+":"+r.Type)
	}
	w.rings = nil
	return strings.Join(out, " ")
}

func TestTickRings(t *testing.T) {
	ctx, w, r := context.Background(), full(), newRepo()
	s := build(w, r)
	tick := func(at time.Time, want, why string) {
		t.Helper()
		if err := s.Tick(ctx, "c", at); err != nil {
			t.Fatal(err)
		}
		if got := rung(w); got != want {
			t.Errorf("%s: rang %q, want %q", why, got, want)
		}
	}
	w.night = &Night{Key: "n", Date: gameDay}
	w.emptied = []Emptied{{EntityID: "sorrel", Name: "Sorrel", RowID: 7, Lost: []Need{{"level", "level"}}, At: noon.Add(-time.Hour)}}
	tick(noon, "", "first look")
	tick(noon.Add(3*time.Hour), "", "what was already wrong")

	w.heroes = append(w.heroes, Hero{ID: "bram", Name: "Bram", PlayerID: "devin", PlayerName: "Devin", Missing: []Need{{"class", "class"}}})
	tick(noon.Add(4*time.Hour), "", "a hero being made")
	tick(noon.Add(5*time.Hour+time.Minute), "devin:"+RingHeroUnready, "an hour later its player")
	tick(noon.Add(6*time.Hour), "", "once only")

	hit := noon.Add(7 * time.Hour)
	w.emptied = append(w.emptied, Emptied{EntityID: "quill", Name: "Quill", RowID: 9, Lost: []Need{{"level", "level"}}, At: hit})
	tick(hit.Add(time.Minute), "", "a sync still writing")
	tick(hit.Add(5*time.Minute), "dm:"+RingSheetEmptied+" co:"+RingSheetEmptied, "a sheet emptied")
	tick(hit.Add(10*time.Minute), "", "emptied, once only")

	friday := noon.AddDate(0, 0, 3)
	tick(friday.Add(-4*time.Hour), "", "before nine in the morning")
	tick(friday, "dm:"+RingGameTomorrow+" co:"+RingGameTomorrow, "the day before")
	tick(friday.Add(time.Hour), "", "the day before, once only")
}

func TestDayBeforeSaysHowMuchIsLeft(t *testing.T) {
	ctx, w, r := context.Background(), full(), newRepo()
	w.night = &Night{Key: "n", Date: gameDay}
	w.requests[0].Count = 3
	if err := build(w, r).Tick(ctx, "c", noon.AddDate(0, 0, 3)); err != nil {
		t.Fatal(err)
	}
	if len(w.rings) != 2 || w.rings[0].Title != "Game tomorrow: 6 things to fix first" || w.rings[0].Detail != "Quill has no Stamina, and 3 more" {
		t.Errorf("got %+v", w.rings)
	}
}

// A package update that starts to name needs, or names more, must not turn
// every old gap into news for the players.
func TestOldGapsAreNeverNewsToPlayers(t *testing.T) {
	ctx, w, r := context.Background(), full(), newRepo()
	w.needs = ""
	s := build(w, r)
	at := noon
	tick := func(why string) {
		t.Helper()
		if at = at.Add(2 * time.Hour); s.Tick(ctx, "c", at) != nil || len(w.rings) != 0 {
			t.Fatalf("%s: rang %+v", why, w.rings)
		}
	}
	tick("no package")
	tick("still none")
	w.needs = "stamina"
	tick("the package names needs")
	tick("and the gap is hours old")
	w.needs = ""
	tick("the package isn't loaded for a moment")
	w.needs = "stamina"
	tick("and is back")
	w.needs = "stamina,class"
	w.heroes = append(w.heroes, Hero{ID: "bram", Name: "Bram", PlayerID: "devin", Missing: []Need{{"class", "class"}}})
	tick("a longer list finds another old gap")
	tick("hours later")
}

func TestRemindTellsOnlyThatPlayerOnceADay(t *testing.T) {
	ctx, w, r := context.Background(), full(), newRepo()
	w.night = &Night{Key: "n", Date: gameDay}
	s, dm, friday := build(w, r), Viewer{"dm", true, true}, noon.AddDate(0, 0, 3)
	if err := s.Remind(ctx, "c", dm, "hero:quill", friday); err != nil {
		t.Fatal(err)
	}
	if len(w.rings) != 1 || w.rings[0].UserID != "devin" || strings.Contains(w.rings[0].Title+w.rings[0].Detail, "Sorrel") {
		t.Fatalf("rang %+v", w.rings)
	}
	if s.Remind(ctx, "c", dm, "hero:quill", friday) == nil {
		t.Error("asked twice in a day")
	}
	if s.Remind(ctx, "c", Viewer{UserID: "priya"}, "hero:quill", friday) == nil {
		t.Error("a player reminded another")
	}
	l, _ := s.Director(ctx, "c", dm, friday.Add(time.Hour))
	if l[0].Why != "Plays tomorrow. Skills are missing too. Devin was told today." {
		t.Errorf("why: %q", l[0].Why)
	}
}

func TestAnEmptiedSheetIsOneJob(t *testing.T) {
	w := full()
	w.night = &Night{Key: "n", Date: "2027-01-06"}
	w.emptied = []Emptied{{EntityID: "quill", Name: "Quill", RowID: 4, Lost: []Need{{"stamina_max", "Stamina"}}, At: noon}}
	svc, dm := build(w, newRepo()), Viewer{UserID: "dm", Director: true, Owner: true}
	got, _ := svc.Director(context.Background(), "c", dm, noon)
	if k := keys(got); !strings.Contains(k, "emptied:4") || strings.Contains(k, "hero:quill") {
		t.Errorf("lines %s, want the emptied sheet once", k)
	}
	if err := svc.Hide(context.Background(), "c", dm, "emptied:4", noon); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.Director(context.Background(), "c", dm, noon)
	if k := keys(got); !strings.Contains(k, "hero:quill") {
		t.Errorf("lines %s, want the unfinished hero once the loss is put off", k)
	}
}
