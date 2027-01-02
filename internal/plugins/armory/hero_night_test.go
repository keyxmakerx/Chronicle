package armory

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// fakeNightLog stands in for the game nights' log.
type fakeNightLog struct {
	night   *HeroNight
	added   []NightDraft
	lines   []NightLine
	removed []string
	names   []string
}

func (f *fakeNightLog) WriteNight(context.Context, string, Actor) (*HeroNight, error) {
	return f.night, nil
}

func (f *fakeNightLog) AddLine(_ context.Context, _ string, _ Actor, d NightDraft) error {
	if f.night == nil {
		return apperror.NewBadRequest("no night")
	}
	f.added = append(f.added, d)
	return nil
}

func (f *fakeNightLog) Lines(_ context.Context, _ string, _ Actor, _ string, names []string, _ int) ([]NightLine, error) {
	f.names = names
	return f.lines, nil
}

func (f *fakeNightLog) RemoveLine(_ context.Context, _ string, _ Actor, _, lineID string) error {
	f.removed = append(f.removed, lineID)
	return nil
}

func nightFx(log *fakeNightLog) (*shareFx, *fakeLog) {
	store := &fakeLog{}
	f := logFx(store)
	f.svc.(*stashService).SetHeroNights(log)
	return f, store
}

// A line is stored once, and only where the readers the writer picked are.
func TestHeroLog_WhereALineGoes(t *testing.T) {
	on := &HeroNight{Name: "Night 2", Date: "2026-01-08", On: true}
	for _, c := range []struct {
		what         string
		night        *HeroNight
		who          Actor
		in           LogNoteInput
		onNight, in_ int
		wantErr      bool
	}{
		{"party", on, robin, LogNoteInput{Body: "x", Audience: "party"}, 1, 0, false},
		{"for the director", on, robin, LogNoteInput{Body: "x", Audience: "gm"}, 1, 0, false},
		{"only me", on, robin, LogNoteInput{Body: "x", Audience: "me"}, 1, 0, false},
		{"no picker stays here", on, robin, LogNoteInput{Body: "x"}, 0, 1, false},
		{"no night stays here", nil, robin, LogNoteInput{Body: "x"}, 0, 1, false},
		{"night gone since the box was drawn", nil, robin, LogNoteInput{Body: "x", Audience: "me"}, 0, 0, true},
		{"unknown audience", on, robin, LogNoteInput{Body: "x", Audience: "all"}, 0, 0, true},
		{"both kinds of privacy", on, gm, LogNoteInput{Body: "x", Audience: "party", DirectorOnly: true}, 0, 0, true},
		{"another player", on, Actor{"u1", rPlayer}, LogNoteInput{Body: "x", Audience: "party"}, 0, 0, true},
	} {
		t.Run(c.what, func(t *testing.T) {
			log := &fakeNightLog{night: c.night}
			f, store := nightFx(log)
			err := f.svc.AddLogNote(context.Background(), "camp", c.who, "c2", c.in)
			if (err != nil) != c.wantErr || len(log.added) != c.onNight || len(store.notes) != c.in_ {
				t.Fatalf("err=%v night=%d log=%d", err, len(log.added), len(store.notes))
			}
			if c.onNight == 1 && log.added[0] != (NightDraft{CharacterID: "c2", Body: "x", Audience: c.in.Audience}) {
				t.Errorf("draft = %+v", log.added[0])
			}
		})
	}
}

// Night lines show with their writer and readers; only the viewer's own line
// about this hero can be removed here, and old lines keep their own store.
func TestHeroLog_NightLines(t *testing.T) {
	ctx := context.Background()
	log := &fakeNightLog{night: &HeroNight{Name: "The Bell", Date: "2026-01-08", On: true}}
	log.lines = []NightLine{
		{ID: "a-b", AuthorID: "u2", NightID: "s1", Night: "The Bell", Date: "2026-01-08", HTML: "Down the well", Audience: "gm", Own: true, At: at("2026-01-09")},
		{ID: "c-d", AuthorID: "u1", NightID: "s1", Night: "The Bell", Date: "2026-01-08", HTML: "The bell was warm", Audience: "party", At: at("2026-01-08")},
	}
	f, store := nightFx(log)
	store.notes = []LogNote{{ID: 1, CharacterID: "c2", AuthorID: "u2", Body: "An old line", CreatedAt: at("2026-01-02")}}

	v, err := f.svc.CharacterPanel(ctx, "camp", robin, "c2")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Log) != 2 || v.Log[0].Name != "The Bell" || len(v.Log[0].Entries) != 2 || v.Log[1].Name != "Night 1" {
		t.Fatalf("log = %+v", v.Log)
	}
	first, second := v.Log[0].Entries[0], v.Log[0].Entries[1]
	if !first.CanDelete || first.Writer != "Robin" || first.Audience != "gm" || second.CanDelete || second.Writer != "Tess" {
		t.Errorf("entries = %+v / %+v", first, second)
	}
	var sb strings.Builder
	if err := CharacterPanel(v, "tok").Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tonight…", "It goes in the logbook too, under tonight.", `name="audience"`, "The party", "You and GM", "Only you",
		"Down the well", "you and GM", "/log/a-b/delete", "An old line"} {
		if !strings.Contains(sb.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(sb.String(), "/log/c-d/delete") || strings.Contains(sb.String(), `name="director_only"`) {
		t.Error("offered more than the viewer may do")
	}

	if err := f.svc.DeleteLogNote(ctx, "camp", robin, "c2", "a-b"); err != nil || !slices.Equal(log.removed, []string{"a-b"}) || len(store.notes) != 1 {
		t.Errorf("remove = %v, night %v, old %d", err, log.removed, len(store.notes))
	}
	if err := f.svc.DeleteLogNote(ctx, "camp", Actor{"u1", rPlayer}, "c2", "a-b"); err == nil {
		t.Error("someone who cannot act for the hero removed a line")
	}
}

func TestLogBoxWords(t *testing.T) {
	past := &HeroNight{Name: "The Bell", Date: "2026-01-08"}
	for _, c := range []struct {
		night             *HeroNight
		placeholder, help string
	}{
		{nil, "Write a line about Orrin…", "It stays in this log."},
		{past, "Write a line about Orrin…", "It goes in the logbook too, under The Bell, Thu 8 Jan. Lines there that name Orrin show here."},
		{&HeroNight{On: true}, "Write a line about Orrin tonight…", "It goes in the logbook too, under tonight. Lines there that name Orrin show here."},
	} {
		w := HeroWrite{First: "Orrin", Named: "Orrin", Night: c.night}
		if logPlaceholder(w) != c.placeholder || logHelp(w) != c.help {
			t.Errorf("%q / %q", logPlaceholder(w), logHelp(w))
		}
	}
}

// The first name counts only while no other character has it.
func TestHeroNames(t *testing.T) {
	for _, c := range []struct {
		name, other string
		want        []string
	}{
		{"Orrin Vale", "Bram Oxley", []string{"Orrin Vale", "Orrin"}},
		{"Orrin Vale", "orrin the Elder", []string{"Orrin Vale"}},
		{"Orrin", "Bram Oxley", []string{"Orrin"}},
		{"The Bell", "Bram Oxley", []string{"The Bell"}},
	} {
		log := &fakeNightLog{}
		f, _ := nightFx(log)
		f.dir.ents["c2"] = &EntityRef{ID: "c2", Name: c.name, IsCharacter: true}
		f.dir.ents["c3"] = &EntityRef{ID: "c3", Name: c.other, IsCharacter: true}
		s := f.svc.(*stashService)
		ref := f.dir.ents["c2"]
		_, got, err := s.heroNames(context.Background(), "camp", robin, ref)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s beside %s: %v %v, want %v", c.name, c.other, got, err, c.want)
		}
	}
}

func TestGroupLogDatesNightsOfOneSeries(t *testing.T) {
	at := func(d string) time.Time { v, _ := time.Parse(time.DateOnly, d); return v.Add(20 * time.Hour) }
	nights := []Night{{"s1", "Weekly game", "2026-12-14"}, {"s1", "Weekly game", "2026-12-21"}, {"s2", "The Bell", "2026-12-26"}}
	got := groupLog([]LogEntry{{At: at("2026-12-27")}, {At: at("2026-12-22")}, {At: at("2026-12-15")}, {At: at("2026-12-01")}}, nights, "2026-12-30")
	want := []string{"The Bell", "Weekly game, 21 Dec", "Weekly game, 14 Dec", ""}
	for i, g := range got {
		if len(got) != len(want) || g.Name != want[i] {
			t.Fatalf("group %d = %q, want %v", i, g.Name, want)
		}
	}
}
