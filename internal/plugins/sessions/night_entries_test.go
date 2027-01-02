package sessions

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

func TestNightStart(t *testing.T) {
	tests := []struct {
		name           string
		date, hhmm, tz string
		want           string // RFC 3339, UTC
	}{
		{"evening in New York", "2026-10-10", "19:00", "America/New_York", "2026-10-10T23:00:00Z"},
		{"no time starts the day", "2026-10-10", "", "Europe/London", "2026-10-09T23:00:00Z"},
		{"no zone is UTC", "2026-10-10", "20:30", "", "2026-10-10T20:30:00Z"},
		{"an unknown zone falls back to UTC", "2026-10-10", "20:00", "Mars/Olympus", "2026-10-10T20:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := nightStart(tt.date, tt.hhmm, tt.tz)
			if !ok || got.UTC().Format(time.RFC3339) != tt.want {
				t.Errorf("nightStart = %s (%v), want %s", got.UTC().Format(time.RFC3339), ok, tt.want)
			}
		})
	}
	if _, ok := nightStart("10/10/2026", "", ""); ok {
		t.Error("a bad date should not be ok")
	}
}

func TestNightEntryTitle(t *testing.T) {
	if got := nightEntryTitle("Game night 14", "2026-10-10"); got != "Game night 14, Sat 10 Oct" {
		t.Errorf("title = %q", got)
	}
	if got := nightEntryTitle("  ", "2026-10-10"); got != "Game night, Sat 10 Oct" {
		t.Errorf("unnamed title = %q", got)
	}
	long := ""
	for i := 0; i < 300; i++ {
		long += "é"
	}
	if got := nightEntryTitle(long, "2026-10-10"); len([]rune(got)) != maxEntryNameChars+len(", Sat 10 Oct") {
		t.Errorf("long title has %d characters", len([]rune(got)))
	}
}

type fakeSessionLister struct{ list, played []Session }

func (f *fakeSessionLister) ListByDateRange(context.Context, string, string, string) ([]Session, error) {
	return f.list, nil
}
func (f *fakeSessionLister) ListPlayedByDateRange(context.Context, string, string, string) ([]Session, error) {
	return f.played, nil
}

type fakeEntryRepo struct {
	rows   []NightEntryRow
	nights []NightEntryNight
	bell   []Session
	claims map[string]bool
	states []EntryNightState
}

func (f *fakeEntryRepo) InsertNightEntry(_ context.Context, r NightEntryRow) error {
	for _, x := range f.rows {
		if x.SessionID == r.SessionID && x.Date == r.Date && x.UserID == r.UserID {
			return nil
		}
	}
	f.rows = append(f.rows, r)
	return nil
}
func (f *fakeEntryRepo) ListNightEntries(_ context.Context, sessionID, date string) ([]NightEntryRow, error) {
	var out []NightEntryRow
	for _, r := range f.rows {
		if r.SessionID == sessionID && r.Date == date {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeEntryRepo) MoveNightEntries(_ context.Context, fromID, fromDate, toID, toDate string) ([]NightEntryRow, error) {
	var moved []NightEntryRow
	for i, r := range f.rows {
		if r.SessionID != fromID || r.Date != fromDate {
			continue
		}
		taken := false
		for _, x := range f.rows {
			taken = taken || (x.SessionID == toID && x.Date == toDate && x.UserID == r.UserID)
		}
		if taken {
			continue
		}
		f.rows[i].SessionID, f.rows[i].Date = toID, toDate
		moved = append(moved, f.rows[i])
	}
	return moved, nil
}
func (f *fakeEntryRepo) MoveNightEntriesFrom(_ context.Context, fromID, toID, fromDate string) error {
	for i, r := range f.rows {
		if r.SessionID == fromID && r.Date >= fromDate {
			f.rows[i].SessionID = toID
		}
	}
	return nil
}
func (f *fakeEntryRepo) ListEntryNights(context.Context) ([]EntryNightState, error) {
	return f.states, nil
}
func (f *fakeEntryRepo) DeleteNightEntry(_ context.Context, sessionID, date, userID string) error {
	kept := f.rows[:0]
	for _, r := range f.rows {
		if r.SessionID != sessionID || r.Date != date || r.UserID != userID {
			kept = append(kept, r)
		}
	}
	f.rows = kept
	return nil
}
func (f *fakeEntryRepo) ListNightEntriesByNote(context.Context, string, []string) ([]NightEntryNight, error) {
	return f.nights, nil
}
func (f *fakeEntryRepo) ListBellNights(context.Context, string, string) ([]Session, error) {
	return f.bell, nil
}
func (f *fakeEntryRepo) ClaimNightBell(_ context.Context, sessionID, date, userID, kind string) (bool, error) {
	if f.claims == nil {
		f.claims = map[string]bool{}
	}
	k := sessionID + "|" + date + "|" + userID + "|" + kind
	if f.claims[k] {
		return false, nil
	}
	f.claims[k] = true
	return true, nil
}

// fakeJournal holds notes by id; readable lists who may read each.
type fakeJournal struct {
	notes    map[string]NightNote
	readable map[string][]string
	created  []string
	// blank marks the notes nobody wrote in.
	blank map[string]bool
}

func (f *fakeJournal) RetitleEntry(_ context.Context, _, noteID, _, oldTitle, newTitle string) error {
	if n, ok := f.notes[noteID]; ok && n.Title == oldTitle {
		n.Title = newTitle
		f.notes[noteID] = n
	}
	return nil
}

func (f *fakeJournal) DeleteBlankEntry(_ context.Context, _, noteID, _, title string) (bool, error) {
	n, ok := f.notes[noteID]
	if !ok {
		return true, nil
	}
	if !f.blank[noteID] || n.Title != title {
		return false, nil
	}
	delete(f.notes, noteID)
	return true, nil
}

func (f *fakeJournal) CreateEntry(_ context.Context, _ string, v permissions.Viewer, id, title string) error {
	if f.notes == nil {
		f.notes = map[string]NightNote{}
	}
	if _, ok := f.notes[id]; !ok {
		f.notes[id] = NightNote{ID: id, Title: title, AuthorID: v.UserID(), Audience: "private"}
		f.created = append(f.created, title)
	}
	return nil
}
func (f *fakeJournal) ReadableEntries(_ context.Context, _ string, v permissions.Viewer, ids []string) ([]NightNote, error) {
	var out []NightNote
	for _, id := range ids {
		n, ok := f.notes[id]
		if !ok {
			continue
		}
		can := n.AuthorID == v.UserID()
		for _, u := range f.readable[id] {
			can = can || u == v.UserID()
		}
		if can {
			out = append(out, n)
		}
	}
	return out, nil
}

type fakePageNamer struct{ names map[string]string }

func (f *fakePageNamer) PageNames(_ context.Context, _ string, _ permissions.Viewer, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n, ok := f.names[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

func TestNightEntries_ForNight(t *testing.T) {
	date, hhmm, tz, weekly := "2026-10-10", "19:00", "UTC", RecurrenceWeekly
	sess := &Session{
		ID: "s1", CampaignID: "c1", Name: "Game night", Status: StatusPlanned, ScheduledDate: &date, ScheduledTime: &hhmm, ScheduledTZ: &tz,
		IsRecurring: true, RecurrenceType: &weekly,
		Entities: []SessionEntity{
			{EntityID: "harrow", Role: EntityRoleEncountered},
			{EntityID: "miller", Role: EntityRoleMentioned},
		},
	}
	dmEntry, pEntry, p2Entry := nightEntryID("c1", "s1", date, "dm1"), nightEntryID("c1", "s1", date, "p1"), nightEntryID("c1", "s1", date, "p2")
	journal := &fakeJournal{
		notes: map[string]NightNote{
			dmEntry: {ID: dmEntry, Title: "Mine", AuthorID: "dm1", Audience: "private", PageIDs: []string{"maudry", "harrow", "secret"}, Lines: map[string]string{"maudry": "Met @Maudry at the mill."}},
			pEntry:  {ID: pEntry, Title: "Rowan's", AuthorID: "p1", Audience: "party", PageIDs: []string{"maudry", "ansel"}, Lines: map[string]string{"maudry": "Met @Maudry at the mill."}},
			// Shared with nobody: never read for the check-in.
			p2Entry: {ID: p2Entry, Title: "Private", AuthorID: "p2", Audience: "private", PageIDs: []string{"factor"}},
			// A note someone else owns under a recorded id is not an entry.
			"stolen": {ID: "stolen", Title: "Not theirs", AuthorID: "p1", Audience: "party"},
		},
		readable: map[string][]string{pEntry: {"dm1"}, "stolen": {"dm1", "p2"}},
	}
	repo := &fakeEntryRepo{rows: []NightEntryRow{
		{SessionID: "s1", Date: date, UserID: "dm1", NoteID: dmEntry},
		{SessionID: "s1", Date: date, UserID: "p1", NoteID: pEntry},
		{SessionID: "s1", Date: date, UserID: "p2", NoteID: p2Entry},
		{SessionID: "s1", Date: date, UserID: "p3", NoteID: "stolen"},
	}}
	namer := &fakePageNamer{names: map[string]string{"maudry": "Maudry", "harrow": "Harrow", "ansel": "Brother Ansel", "miller": "The Miller", "grey": "The Grey Factor", "factor": "The Factor"}}
	sightings := &fakeSightingRepo{rows: []SightingRow{
		{SessionID: "s1", OccurrenceDate: "2026-10-10", EntityID: "ansel", State: SightingNotSeen},
		{SessionID: "s1", OccurrenceDate: "2026-10-10", EntityID: "grey", State: SightingSeen},
		{SessionID: "s1", OccurrenceDate: "2026-10-03", EntityID: "maudry", State: SightingSeen},
	}}
	svc := NewNightEntryService(&fakeSessionLister{}, repo, journal, namer, sightings)
	after := time.Date(2026, 10, 10, 23, 0, 0, 0, time.UTC)

	t.Run("the dm gets the items they can read and the check-in of what is shared with the party", func(t *testing.T) {
		got, err := svc.ForNight(context.Background(), sess, date, dmViewer, after)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, e := range got.Items {
			titles = append(titles, e.Title+"|"+e.Audience)
		}
		if !equalStrings(titles, []string{"Mine|me", "Rowan's|party"}) {
			t.Errorf("items = %v", titles)
		}
		// The DM's own private entry names Maudry, Harrow and a page the
		// namer won't name, but it is not shared with the party, so none is
		// read from it. Rowan's is shared; the 3 Oct answer is another night;
		// the other private entry's Factor is never read.
		want := []string{"maudry||" + pEntry + "|0", "ansel|not_seen|" + pEntry + "|0", "miller|||0", "grey|seen||0"}
		var g []string
		for _, p := range got.CheckIn {
			g = append(g, p.EntityID+"|"+p.Answer+"|"+p.NoteID+"|"+strconv.Itoa(p.MoreNotes))
		}
		if !equalStrings(g, want) {
			t.Errorf("check-in = %v, want %v", g, want)
		}
		if got.CheckIn[0].Line != "Met @Maudry at the mill." || got.CheckIn[0].Name != "Maudry" {
			t.Errorf("first row = %+v", got.CheckIn[0])
		}
	})

	t.Run("a player sees their own entry and no check-in", func(t *testing.T) {
		got, err := svc.ForNight(context.Background(), sess, date, playerViewer, after)
		if err != nil {
			t.Fatal(err)
		}
		if got.CheckIn != nil || len(got.Items) != 1 || got.Items[0].ID != pEntry || !got.Items[0].Mine {
			t.Errorf("night = %+v", got)
		}
	})

	t.Run("a member without an entry gets none made, and may start one", func(t *testing.T) {
		p4 := permissions.RequestViewer(permissions.RolePlayer, "p4")
		journal.created = nil
		got, err := svc.ForNight(context.Background(), sess, date, p4, after)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Items) != 0 || len(journal.created) != 0 || got.HasEntry || !got.CanStart {
			t.Errorf("night = %+v, made %v", got, journal.created)
		}
	})

	t.Run("a member with an entry has it and may not start another", func(t *testing.T) {
		got, err := svc.ForNight(context.Background(), sess, date, playerViewer, after)
		if err != nil {
			t.Fatal(err)
		}
		if !got.HasEntry || got.CanStart {
			t.Errorf("night = %+v", got)
		}
	})

	t.Run("no check-in before the night starts", func(t *testing.T) {
		got, err := svc.ForNight(context.Background(), sess, date, dmViewer, time.Date(2026, 10, 10, 18, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		if got.CheckIn != nil {
			t.Errorf("check-in = %v before the start", got.CheckIn)
		}
	})

	for name, d := range map[string]string{"not a date": "10/10/2026", "not one of its nights": "2026-10-11"} {
		t.Run(name, func(t *testing.T) {
			_, err := svc.ForNight(context.Background(), sess, d, dmViewer, after)
			assertAppError(t, err, http.StatusBadRequest)
		})
	}
}

func TestNightEntries_Tags(t *testing.T) {
	repo := &fakeEntryRepo{nights: []NightEntryNight{
		{NightEntryRow: NightEntryRow{SessionID: "s1", Date: "2026-10-10", NoteID: "n1"}, Name: "Game night", Time: "19:00", TZ: "UTC"},
		{NightEntryRow: NightEntryRow{SessionID: "s1", Date: "2026-10-17", NoteID: "n2"}, Name: "Game night", Time: "19:00", TZ: "UTC"},
	}}
	svc := NewNightEntryService(&fakeSessionLister{}, repo, &fakeJournal{}, &fakePageNamer{}, &fakeSightingRepo{})
	got, err := svc.Tags(context.Background(), "c1", []string{"n1", "n2", "n3"}, time.Date(2026, 10, 10, 19, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got["n1"].Started || got["n2"].Started || got["n1"].Name != "Game night" {
		t.Errorf("tags = %+v", got)
	}
}

func TestNightEntries_ForNightMakesNone(t *testing.T) {
	date := "2026-10-10"
	tests := []struct {
		name      string
		status    string
		canStart  bool
		wantEntry int
	}{
		{"a planned night", StatusPlanned, true, 0},
		{"a played night", StatusCompleted, true, 0},
		{"a cancelled night cannot be started", StatusCancelled, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sess := &Session{ID: "s1", CampaignID: "c1", Name: "Game night", Status: tt.status, ScheduledDate: &date}
			journal := &fakeJournal{}
			repo := &fakeEntryRepo{}
			svc := NewNightEntryService(&fakeSessionLister{}, repo, journal, &fakePageNamer{}, &fakeSightingRepo{})
			got, err := svc.ForNight(context.Background(), sess, date, playerViewer, time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC))
			if err != nil {
				t.Fatal(err)
			}
			if len(journal.created) != 0 || len(repo.rows) != 0 {
				t.Errorf("made %v / %v on a page load", journal.created, repo.rows)
			}
			if got.CanStart != tt.canStart {
				t.Errorf("CanStart = %v, want %v", got.CanStart, tt.canStart)
			}
		})
	}
}

func TestNightEntries_StartEntry(t *testing.T) {
	date, other := "2026-10-10", "2026-10-11"
	weekly := RecurrenceWeekly
	one := Session{ID: "s1", CampaignID: "c1", Name: "Game night", Status: StatusPlanned, ScheduledDate: &date}
	series := Session{ID: "s2", CampaignID: "c1", Name: "Weekly", Status: StatusPlanned, ScheduledDate: &date, IsRecurring: true, RecurrenceType: &weekly, Skipped: map[string]bool{"2026-10-17": true}}
	cancelled := one
	cancelled.Status = StatusCancelled
	played := one
	played.Status = StatusCompleted
	admin := permissions.RequestViewer(permissions.RoleNone, "admin")

	tests := []struct {
		name    string
		sess    Session
		date    string
		viewer  permissions.Viewer
		status  int
		created []string
	}{
		{"a planned night", one, date, playerViewer, 0, []string{"Game night, Sat 10 Oct"}},
		{"a played night", played, date, playerViewer, 0, []string{"Game night, Sat 10 Oct"}},
		{"a night of a series", series, "2026-10-24", playerViewer, 0, []string{"Weekly, Sat 24 Oct"}},
		{"a cancelled night", cancelled, date, playerViewer, http.StatusBadRequest, nil},
		{"a date that is not one of its nights", one, other, playerViewer, http.StatusBadRequest, nil},
		{"a night moved out of the series", series, "2026-10-17", playerViewer, http.StatusBadRequest, nil},
		{"not a date", one, "10/10/2026", playerViewer, http.StatusBadRequest, nil},
		{"someone looking in without joining", one, date, admin, http.StatusForbidden, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			journal, repo := &fakeJournal{}, &fakeEntryRepo{}
			svc := NewNightEntryService(&fakeSessionLister{}, repo, journal, &fakePageNamer{}, &fakeSightingRepo{})
			sess := tt.sess
			id, err := svc.StartEntry(context.Background(), &sess, tt.date, tt.viewer)
			if tt.status != 0 {
				assertAppError(t, err, tt.status)
				if len(journal.created) != 0 || len(repo.rows) != 0 {
					t.Errorf("made %v / %v on a refusal", journal.created, repo.rows)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !equalStrings(journal.created, tt.created) || len(repo.rows) != 1 || repo.rows[0].NoteID != id {
				t.Errorf("created %v, rows %+v, id %s", journal.created, repo.rows, id)
			}
			// Starting again finds the same entry and makes nothing more.
			again, err := svc.StartEntry(context.Background(), &sess, tt.date, tt.viewer)
			if err != nil || again != id || len(journal.created) != 1 || len(repo.rows) != 1 {
				t.Errorf("second start = %s, %v; created %v, rows %d", again, err, journal.created, len(repo.rows))
			}
		})
	}

	t.Run("an entry that followed a moved night is the one found", func(t *testing.T) {
		journal := &fakeJournal{notes: map[string]NightNote{"old-id": {ID: "old-id", Title: "Game night, Fri 9 Oct", AuthorID: "p1"}}}
		repo := &fakeEntryRepo{rows: []NightEntryRow{{SessionID: "s1", Date: date, UserID: "p1", NoteID: "old-id"}}}
		svc := NewNightEntryService(&fakeSessionLister{}, repo, journal, &fakePageNamer{}, &fakeSightingRepo{})
		sess := one
		id, err := svc.StartEntry(context.Background(), &sess, date, playerViewer)
		if err != nil || id != "old-id" || len(journal.created) != 0 {
			t.Errorf("id = %s, %v, created %v", id, err, journal.created)
		}
	})

	t.Run("an entry its writer deleted is made again under the same id", func(t *testing.T) {
		journal, repo := &fakeJournal{}, &fakeEntryRepo{}
		svc := NewNightEntryService(&fakeSessionLister{}, repo, journal, &fakePageNamer{}, &fakeSightingRepo{})
		sess := one
		id, err := svc.StartEntry(context.Background(), &sess, date, playerViewer)
		if err != nil {
			t.Fatal(err)
		}
		delete(journal.notes, id)
		again, err := svc.StartEntry(context.Background(), &sess, date, playerViewer)
		if err != nil || again != id || len(journal.notes) != 1 {
			t.Errorf("again = %s, %v, notes %d", again, err, len(journal.notes))
		}
	})
}

func TestNightEntries_Tonight(t *testing.T) {
	date, hhmm, tz := "2026-10-10", "19:00", "UTC"
	night := Session{ID: "s1", CampaignID: "c1", Name: "Shattered Heroes", Status: StatusPlanned, ScheduledDate: &date, ScheduledTime: &hhmm, ScheduledTZ: &tz}
	tests := []struct {
		name  string
		now   time.Time
		sess  []Session
		rows  []NightEntryRow
		want  bool
		after string
	}{
		{"earlier today", time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC), []Session{night}, nil, true, ""},
		{"under way", time.Date(2026, 10, 10, 20, 0, 0, 0, time.UTC), []Session{night}, nil, true, ""},
		{"ten hours after it began", time.Date(2026, 10, 11, 5, 0, 0, 0, time.UTC), []Session{night}, nil, true, ""},
		{"thirteen hours after it began", time.Date(2026, 10, 11, 8, 0, 0, 0, time.UTC), []Session{night}, nil, false, ""},
		{"tomorrow's night is not tonight", time.Date(2026, 10, 9, 20, 0, 0, 0, time.UTC), []Session{night}, nil, false, ""},
		{"with an entry already", time.Date(2026, 10, 10, 20, 0, 0, 0, time.UTC), []Session{night}, []NightEntryRow{{SessionID: "s1", Date: date, UserID: "p1", NoteID: "n1"}}, false, ""},
		{"no night", time.Date(2026, 10, 10, 20, 0, 0, 0, time.UTC), nil, nil, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			journal := &fakeJournal{notes: map[string]NightNote{"n1": {ID: "n1", AuthorID: "p1"}}}
			repo := &fakeEntryRepo{rows: tt.rows}
			svc := NewNightEntryService(&fakeSessionLister{list: tt.sess}, repo, journal, &fakePageNamer{}, &fakeSightingRepo{})
			got, err := svc.Tonight(context.Background(), "c1", playerViewer, tt.now)
			if err != nil {
				t.Fatal(err)
			}
			if (got != nil) != tt.want {
				t.Fatalf("tonight = %+v, want offered %v", got, tt.want)
			}
			if got != nil && (got.Name != "Shattered Heroes" || got.Time != "19:00" || got.Date != date || got.SessionID != "s1") {
				t.Errorf("tonight = %+v", got)
			}
		})
	}

	t.Run("a night marked played still counts", func(t *testing.T) {
		played := night
		played.Status = StatusCompleted
		svc := NewNightEntryService(&fakeSessionLister{played: []Session{played}}, &fakeEntryRepo{}, &fakeJournal{}, &fakePageNamer{}, &fakeSightingRepo{})
		got, err := svc.Tonight(context.Background(), "c1", playerViewer, time.Date(2026, 10, 10, 22, 0, 0, 0, time.UTC))
		if err != nil || got == nil {
			t.Errorf("tonight = %+v, %v", got, err)
		}
	})

	t.Run("an entry that was deleted is offered again", func(t *testing.T) {
		repo := &fakeEntryRepo{rows: []NightEntryRow{{SessionID: "s1", Date: date, UserID: "p1", NoteID: "gone"}}}
		svc := NewNightEntryService(&fakeSessionLister{list: []Session{night}}, repo, &fakeJournal{}, &fakePageNamer{}, &fakeSightingRepo{})
		got, err := svc.Tonight(context.Background(), "c1", playerViewer, time.Date(2026, 10, 10, 20, 0, 0, 0, time.UTC))
		if err != nil || got == nil {
			t.Errorf("tonight = %+v, %v", got, err)
		}
	})

	t.Run("someone looking in without joining is offered none", func(t *testing.T) {
		svc := NewNightEntryService(&fakeSessionLister{list: []Session{night}}, &fakeEntryRepo{}, &fakeJournal{}, &fakePageNamer{}, &fakeSightingRepo{})
		got, err := svc.Tonight(context.Background(), "c1", permissions.RequestViewer(permissions.RoleNone, "admin"), time.Date(2026, 10, 10, 20, 0, 0, 0, time.UTC))
		if err != nil || got != nil {
			t.Errorf("tonight = %+v, %v", got, err)
		}
	})
}

func TestNightEntries_FollowNight(t *testing.T) {
	from := NightRef{SessionID: "s1", Date: "2026-10-10", Name: "Game night"}
	oldTitle := nightEntryTitle("Game night", "2026-10-10")
	tests := []struct {
		name      string
		to        NightRef
		title     string
		wantTitle string
		wantRow   NightEntryRow
	}{
		{"a one-off night's day changes", NightRef{SessionID: "s1", Date: "2026-10-17", Name: "Game night"}, oldTitle, "Game night, Sat 17 Oct", NightEntryRow{SessionID: "s1", Date: "2026-10-17", UserID: "p1", NoteID: "n1"}},
		{"a night of a series moves to its own session", NightRef{SessionID: "s9", Date: "2026-10-12", Name: "Game night"}, oldTitle, "Game night, Mon 12 Oct", NightEntryRow{SessionID: "s9", Date: "2026-10-12", UserID: "p1", NoteID: "n1"}},
		{"a title its writer chose is kept", NightRef{SessionID: "s1", Date: "2026-10-17", Name: "Game night"}, "My notes on the mill", "My notes on the mill", NightEntryRow{SessionID: "s1", Date: "2026-10-17", UserID: "p1", NoteID: "n1"}},
		{"a renamed night renames the entry", NightRef{SessionID: "s1", Date: "2026-10-17", Name: "The Mill"}, oldTitle, "The Mill, Sat 17 Oct", NightEntryRow{SessionID: "s1", Date: "2026-10-17", UserID: "p1", NoteID: "n1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			journal := &fakeJournal{notes: map[string]NightNote{"n1": {ID: "n1", Title: tt.title, AuthorID: "p1"}}}
			repo := &fakeEntryRepo{rows: []NightEntryRow{{SessionID: "s1", Date: "2026-10-10", UserID: "p1", NoteID: "n1"}}}
			svc := NewNightEntryService(&fakeSessionLister{}, repo, journal, &fakePageNamer{}, &fakeSightingRepo{})
			// Twice: a repeat must change nothing more.
			for i := 0; i < 2; i++ {
				if err := svc.FollowNight(context.Background(), "c1", from, tt.to); err != nil {
					t.Fatal(err)
				}
			}
			if len(repo.rows) != 1 || repo.rows[0] != tt.wantRow {
				t.Errorf("rows = %+v, want %+v", repo.rows, tt.wantRow)
			}
			if got := journal.notes["n1"].Title; got != tt.wantTitle {
				t.Errorf("title = %q, want %q", got, tt.wantTitle)
			}
		})
	}

	t.Run("an entry already on the new night stays put", func(t *testing.T) {
		journal := &fakeJournal{notes: map[string]NightNote{"n1": {ID: "n1", Title: oldTitle}, "n2": {ID: "n2", Title: "x"}}}
		repo := &fakeEntryRepo{rows: []NightEntryRow{
			{SessionID: "s1", Date: "2026-10-10", UserID: "p1", NoteID: "n1"},
			{SessionID: "s1", Date: "2026-10-17", UserID: "p1", NoteID: "n2"},
		}}
		svc := NewNightEntryService(&fakeSessionLister{}, repo, journal, &fakePageNamer{}, &fakeSightingRepo{})
		if err := svc.FollowNight(context.Background(), "c1", from, NightRef{SessionID: "s1", Date: "2026-10-17", Name: "Game night"}); err != nil {
			t.Fatal(err)
		}
		if journal.notes["n1"].Title != oldTitle || journal.notes["n2"].Title != "x" {
			t.Errorf("titles changed: %+v", journal.notes)
		}
	})
}

func TestNightEntries_HandOnSeries(t *testing.T) {
	repo := &fakeEntryRepo{rows: []NightEntryRow{
		{SessionID: "old", Date: "2026-10-03", UserID: "p1", NoteID: "past"},
		{SessionID: "old", Date: "2026-10-17", UserID: "p1", NoteID: "next"},
	}}
	svc := NewNightEntryService(&fakeSessionLister{}, repo, &fakeJournal{}, &fakePageNamer{}, &fakeSightingRepo{})
	if err := svc.HandOnSeries(context.Background(), "old", "new", "2026-10-10"); err != nil {
		t.Fatal(err)
	}
	if repo.rows[0].SessionID != "old" || repo.rows[1].SessionID != "new" {
		t.Errorf("rows = %+v: the played night stays, the one ahead goes on", repo.rows)
	}
}

func TestNightEntries_TidyBlankEntries(t *testing.T) {
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	weekly := RecurrenceWeekly
	state := func(sessionID, date, userID, noteID string, mod func(*EntryNightState)) EntryNightState {
		d := "2026-10-03"
		e := EntryNightState{
			NightEntryRow: NightEntryRow{SessionID: sessionID, Date: date, UserID: userID, NoteID: noteID},
			Session:       Session{ID: sessionID, CampaignID: "c1", Name: "Game night", Status: StatusPlanned, ScheduledDate: &d, IsRecurring: true, RecurrenceType: &weekly},
		}
		if mod != nil {
			mod(&e)
		}
		return e
	}
	title := func(date string) string { return nightEntryTitle("Game night", date) }
	oneOff := func(date string) func(*EntryNightState) {
		return func(e *EntryNightState) {
			e.Session.IsRecurring, e.Session.RecurrenceType, e.Session.ScheduledDate = false, nil, &date
		}
	}
	tests := []struct {
		name  string
		state EntryNightState
		note  NightNote
		blank bool
		gone  bool
	}{
		{"blank, for a night still ahead", state("s", "2026-10-24", "p1", "n", nil), NightNote{ID: "n", Title: title("2026-10-24")}, true, true},
		{"blank, for a night of a cancelled session", state("s", "2026-10-10", "p1", "n", func(e *EntryNightState) { e.Session.Status = StatusCancelled }), NightNote{ID: "n", Title: title("2026-10-10")}, true, true},
		{"blank, for a deleted session", state("s", "2026-10-10", "p1", "n", func(e *EntryNightState) { e.Deleted = true }), NightNote{ID: "n", Title: title("2026-10-10")}, true, true},
		{"blank, for a night long over", state("s", "2026-10-03", "p1", "n", nil), NightNote{ID: "n", Title: title("2026-10-03")}, true, true},
		{"blank, left behind by a one-off night that moved", state("s", "2026-10-09", "p1", "n", oneOff("2026-10-31")), NightNote{ID: "n", Title: title("2026-10-09")}, true, true},
		{"blank, left behind by a night moved out of its series", state("s", "2026-10-17", "p1", "n", func(e *EntryNightState) { e.Session.Skipped = map[string]bool{"2026-10-17": true} }), NightNote{ID: "n", Title: title("2026-10-17")}, true, true},
		{"blank, but for tonight", state("s", "2026-10-10", "p1", "n", nil), NightNote{ID: "n", Title: title("2026-10-10")}, true, false},
		{"blank, but for last night", state("s", "2026-10-09", "p1", "n", oneOff("2026-10-09")), NightNote{ID: "n", Title: title("2026-10-09")}, true, false},
		{"with writing, for a cancelled night", state("s", "2026-10-10", "p1", "n", func(e *EntryNightState) { e.Session.Status = StatusCancelled }), NightNote{ID: "n", Title: title("2026-10-10")}, false, false},
		{"with writing, for a night still ahead", state("s", "2026-10-24", "p1", "n", nil), NightNote{ID: "n", Title: title("2026-10-24")}, false, false},
		{"blank but retitled by its writer", state("s", "2026-10-24", "p1", "n", nil), NightNote{ID: "n", Title: "Plans"}, true, false},
		{"already deleted by its writer", state("s", "2026-10-24", "p1", "n", nil), NightNote{}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			journal := &fakeJournal{notes: map[string]NightNote{}, blank: map[string]bool{}}
			if tt.note.ID != "" {
				journal.notes["n"] = tt.note
				journal.blank["n"] = tt.blank
			}
			repo := &fakeEntryRepo{states: []EntryNightState{tt.state}, rows: []NightEntryRow{tt.state.NightEntryRow}}
			svc := NewNightEntryService(&fakeSessionLister{}, repo, journal, &fakePageNamer{}, &fakeSightingRepo{})
			// Twice: the second pass finds the first one's work done.
			for i := 0; i < 2; i++ {
				if _, err := svc.TidyBlankEntries(context.Background(), now); err != nil {
					t.Fatal(err)
				}
			}
			_, noteLeft := journal.notes["n"]
			rowLeft := len(repo.rows) == 1
			if tt.gone && (noteLeft || rowLeft) {
				t.Errorf("note kept = %v, row kept = %v; want both gone", noteLeft, rowLeft)
			}
			if !tt.gone && (tt.note.ID != "" && !noteLeft || !rowLeft) {
				t.Errorf("note kept = %v, row kept = %v; want both kept", noteLeft, rowLeft)
			}
		})
	}
}

func (f *fakeEntryRepo) ListEntriesOfSessions(_ context.Context, ids []string) ([]NightEntryRow, error) {
	var out []NightEntryRow
	for _, r := range f.rows {
		if slices.Contains(ids, r.SessionID) {
			out = append(out, r)
		}
	}
	return out, nil
}
