package sessions

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// fakeLineRepo keeps a night's log in memory.
type fakeLineRepo struct {
	lines []NightLineRow
	notes []NightNoteRow
	// onNight lists notes that belong to some night already.
	onNight map[string]bool
}

func (f *fakeLineRepo) InsertLine(_ context.Context, r NightLineRow) error {
	f.lines = append(f.lines, r)
	return nil
}
func (f *fakeLineRepo) GetLine(_ context.Context, id string) (*NightLineRow, error) {
	for i := range f.lines {
		if f.lines[i].ID == id {
			l := f.lines[i]
			return &l, nil
		}
	}
	return nil, nil
}
func (f *fakeLineRepo) UpdateLine(_ context.Context, id string, body, aud *string) error {
	for i := range f.lines {
		if f.lines[i].ID == id {
			if body != nil {
				f.lines[i].BodyHTML = *body
			}
			if aud != nil {
				f.lines[i].Audience = *aud
			}
		}
	}
	return nil
}
func (f *fakeLineRepo) DeleteLine(_ context.Context, id string) error {
	kept := f.lines[:0]
	for _, l := range f.lines {
		if l.ID != id {
			kept = append(kept, l)
		}
	}
	f.lines = kept
	return nil
}
func (f *fakeLineRepo) ListLines(_ context.Context, sid, date string) ([]NightLineRow, error) {
	var out []NightLineRow
	for _, l := range f.lines {
		if l.SessionID == sid && l.Date == date {
			out = append(out, l)
		}
	}
	return out, nil
}
func (f *fakeLineRepo) InsertNightNote(_ context.Context, r NightNoteRow) (bool, error) {
	for _, n := range f.notes {
		if n.SessionID == r.SessionID && n.Date == r.Date && n.NoteID == r.NoteID {
			return false, nil
		}
	}
	f.notes = append(f.notes, r)
	return true, nil
}
func (f *fakeLineRepo) ListNightNotes(_ context.Context, sid, date string) ([]NightNoteRow, error) {
	var out []NightNoteRow
	for _, n := range f.notes {
		if n.SessionID == sid && n.Date == date {
			out = append(out, n)
		}
	}
	return out, nil
}
func (f *fakeLineRepo) DeleteNightNote(_ context.Context, sid, date, noteID, userID string) error {
	kept := f.notes[:0]
	for _, n := range f.notes {
		if n.SessionID != sid || n.Date != date || n.NoteID != noteID || n.UserID != userID {
			kept = append(kept, n)
		}
	}
	f.notes = kept
	return nil
}
func (f *fakeLineRepo) NotesOnNights(_ context.Context, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		if f.onNight[id] {
			out[id] = true
		}
		for _, n := range f.notes {
			if n.NoteID == id {
				out[id] = true
			}
		}
	}
	return out, nil
}
func (f *fakeLineRepo) MoveNightLog(_ context.Context, fromS, fromD, toS, toD string) error {
	for i, l := range f.lines {
		if l.SessionID == fromS && l.Date == fromD {
			f.lines[i].SessionID, f.lines[i].Date = toS, toD
		}
	}
	for i, n := range f.notes {
		if n.SessionID == fromS && n.Date == fromD {
			f.notes[i].SessionID, f.notes[i].Date = toS, toD
		}
	}
	return nil
}
func (f *fakeLineRepo) MoveNightLogFrom(_ context.Context, fromS, toS, fromD string) error {
	for i, l := range f.lines {
		if l.SessionID == fromS && l.Date >= fromD {
			f.lines[i].SessionID = toS
		}
	}
	for i, n := range f.notes {
		if n.SessionID == fromS && n.Date >= fromD {
			f.notes[i].SessionID = toS
		}
	}
	return nil
}

// fakeResolver knows pages by exact name, ignoring case.
type fakeResolver struct {
	pages map[string]NightPageRef
	asked []string
	// hidden are page ids VisiblePages refuses; checked are the ids it was asked.
	hidden  map[string]bool
	checked []string
}

func (f *fakeResolver) ResolvePage(_ context.Context, _ string, _ permissions.Viewer, name string) (NightPageRef, bool, error) {
	f.asked = append(f.asked, name)
	r, ok := f.pages[strings.ToLower(name)]
	return r, ok, nil
}

// VisiblePages says every page is visible unless hidden names it.
func (f *fakeResolver) VisiblePages(_ context.Context, _ string, _ permissions.Viewer, ids []string) (map[string]bool, error) {
	f.checked = append(f.checked, ids...)
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = !f.hidden[id]
	}
	return out, nil
}

type fakeOffers struct{ notes []NightNote }

func (f *fakeOffers) OwnNotesBetween(context.Context, string, permissions.Viewer, time.Time, time.Time) ([]NightNote, error) {
	return f.notes, nil
}

const (
	sorrelID = "11111111-1111-1111-1111-111111111111"
	veyID    = "22222222-2222-2222-2222-222222222222"
)

type linesRig struct {
	svc      NightEntryService
	repo     *fakeLineRepo
	entries  *fakeEntryRepo
	journal  *fakeJournal
	resolver *fakeResolver
	offers   *fakeOffers
	sess     *Session
}

func newLinesRig() *linesRig {
	date, hhmm, tz := "2026-10-10", "19:00", "UTC"
	r := &linesRig{
		repo:    &fakeLineRepo{},
		entries: &fakeEntryRepo{},
		journal: &fakeJournal{notes: map[string]NightNote{}},
		resolver: &fakeResolver{pages: map[string]NightPageRef{
			"captain sorrel": {ID: sorrelID, Name: "Captain Sorrel"},
			"old vey":        {ID: veyID, Name: "Old Vey"},
		}},
		offers: &fakeOffers{},
		sess:   &Session{ID: "s1", CampaignID: "c1", Name: "Game night", Status: StatusPlanned, ScheduledDate: &date, ScheduledTime: &hhmm, ScheduledTZ: &tz},
	}
	namer := &fakePageNamer{names: map[string]string{sorrelID: "Captain Sorrel", veyID: "Old Vey"}}
	r.svc = NewNightEntryService(&fakeSessionLister{}, r.entries, r.journal, namer, &fakeSightingRepo{})
	r.svc.SetLines(r.repo, r.resolver, r.offers)
	return r
}

const nightOn = "2026-10-10"

func TestNightLines_AddLine(t *testing.T) {
	cancelled := *newLinesRig().sess
	cancelled.Status = StatusCancelled
	admin := permissions.RequestViewer(permissions.RoleNone, "admin")
	tests := []struct {
		name   string
		sess   *Session
		date   string
		v      permissions.Viewer
		in     NightLineInput
		status int
		aud    string
	}{
		{"a party line", nil, nightOn, playerViewer, NightLineInput{Text: "Sorrel has a ledger page", Audience: "party"}, 0, "party"},
		{"no audience means party", nil, nightOn, playerViewer, NightLineInput{Text: "hello"}, 0, "party"},
		{"a just-me line", nil, nightOn, playerViewer, NightLineInput{Text: "ask Vey", Audience: "me"}, 0, "me"},
		{"a bad audience", nil, nightOn, playerViewer, NightLineInput{Text: "x", Audience: "custom"}, http.StatusBadRequest, ""},
		{"empty text", nil, nightOn, playerViewer, NightLineInput{Text: "  \n "}, http.StatusBadRequest, ""},
		{"500 characters fit", nil, nightOn, playerViewer, NightLineInput{Text: strings.Repeat("é", 500)}, 0, "party"},
		{"501 do not", nil, nightOn, playerViewer, NightLineInput{Text: strings.Repeat("é", 501)}, http.StatusBadRequest, ""},
		{"someone who is not a member", nil, nightOn, admin, NightLineInput{Text: "x"}, http.StatusForbidden, ""},
		{"a cancelled night", &cancelled, nightOn, playerViewer, NightLineInput{Text: "x"}, http.StatusBadRequest, ""},
		{"a date the night does not have", nil, "2026-10-11", playerViewer, NightLineInput{Text: "x"}, http.StatusBadRequest, ""},
		{"not a date", nil, "10/10/2026", playerViewer, NightLineInput{Text: "x"}, http.StatusBadRequest, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newLinesRig()
			sess := r.sess
			if tt.sess != nil {
				sess = tt.sess
			}
			it, err := r.svc.AddLine(context.Background(), sess, tt.date, tt.v, tt.in)
			if tt.status != 0 {
				assertAppError(t, err, tt.status)
				if len(r.repo.lines) != 0 {
					t.Errorf("stored %+v on a refusal", r.repo.lines)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if it.Audience != tt.aud || !it.Mine || it.Kind != "line" || len(r.repo.lines) != 1 || r.repo.lines[0].Audience != tt.aud {
				t.Errorf("item = %+v, stored %+v", it, r.repo.lines)
			}
		})
	}
}

func TestNightLines_MentionsAndEscaping(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		contains []string
		absent   []string
		mentions []string
	}{
		{"a page by its exact name", "@Captain Sorrel has a page torn", []string{
			`<a class="entity-link" data-mention-id="` + sorrelID + `" href="/campaigns/c1/entities/` + sorrelID + `"`, `>Captain Sorrel</a> has a page torn`}, nil, []string{sorrelID}},
		{"the end of a sentence is not the name", "Saw @Old Vey.", []string{`>Old Vey</a>.`}, nil, []string{veyID}},
		{"two pages", "@Old Vey and @Captain Sorrel", nil, nil, []string{veyID, sorrelID}},
		{"a name that is no page stays text", "@Nobody Here walks in", []string{"@Nobody Here walks in"}, []string{"<a "}, nil},
		{"an e-mail address is not a mention", "mail me@old vey now", []string{"me@old vey now"}, []string{"<a "}, nil},
		{"markup is escaped", `<script>alert(1)</script> & "q"`, []string{"&lt;script&gt;", "&amp;"}, []string{"<script>"}, nil},
		{"a lookalike anchor is only text", `<a href="javascript:x" data-mention-id="` + sorrelID + `">hi</a>`, []string{"&lt;a href="}, []string{"<a "}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newLinesRig()
			it, err := r.svc.AddLine(context.Background(), r.sess, nightOn, playerViewer, NightLineInput{Text: tt.text})
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range tt.contains {
				if !strings.Contains(it.HTML, c) {
					t.Errorf("html %q lacks %q", it.HTML, c)
				}
			}
			for _, c := range tt.absent {
				if strings.Contains(it.HTML, c) {
					t.Errorf("html %q has %q", it.HTML, c)
				}
			}
			got := lineMentions(it.HTML)
			if !equalStrings(got, tt.mentions) {
				t.Errorf("mentions = %v, want %v", got, tt.mentions)
			}
		})
	}
}

func TestNightLines_EditAndRemoveAreOwnOnly(t *testing.T) {
	r := newLinesRig()
	mine, err := r.svc.AddLine(context.Background(), r.sess, nightOn, playerViewer, NightLineInput{Text: "mine", Audience: "me"})
	if err != nil {
		t.Fatal(err)
	}
	other := permissions.RequestViewer(permissions.RolePlayer, "p2")
	theirs, err := r.svc.AddLine(context.Background(), r.sess, nightOn, other, NightLineInput{Text: "theirs"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	t.Run("an audience-only edit keeps the text", func(t *testing.T) {
		it, err := r.svc.EditLine(ctx, r.sess, mine.ID, playerViewer, EditNightLineInput{Audience: patch.Of("party")})
		if err != nil {
			t.Fatal(err)
		}
		if it.Audience != "party" || it.HTML != "mine" {
			t.Errorf("item = %+v", it)
		}
	})
	t.Run("a text-only edit keeps the audience", func(t *testing.T) {
		it, err := r.svc.EditLine(ctx, r.sess, mine.ID, playerViewer, EditNightLineInput{Text: patch.Of("still mine")})
		if err != nil || it.Audience != "party" || it.HTML != "still mine" {
			t.Errorf("item = %+v, %v", it, err)
		}
	})
	t.Run("refusals", func(t *testing.T) {
		tests := []struct {
			name   string
			id     string
			v      permissions.Viewer
			in     EditNightLineInput
			status int
		}{
			{"someone else's line", theirs.ID, playerViewer, EditNightLineInput{Text: patch.Of("x")}, http.StatusNotFound},
			{"a line that is not there", "nope", playerViewer, EditNightLineInput{Text: patch.Of("x")}, http.StatusNotFound},
			{"a bad audience", mine.ID, playerViewer, EditNightLineInput{Audience: patch.Of("custom")}, http.StatusBadRequest},
			{"an explicit null text", mine.ID, playerViewer, EditNightLineInput{Text: patch.Null[string]()}, http.StatusBadRequest},
			{"too long", mine.ID, playerViewer, EditNightLineInput{Text: patch.Of(strings.Repeat("a", 501))}, http.StatusBadRequest},
			{"not a member", mine.ID, permissions.RequestViewer(permissions.RoleNone, "admin"), EditNightLineInput{Text: patch.Of("x")}, http.StatusForbidden},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := r.svc.EditLine(ctx, r.sess, tt.id, tt.v, tt.in)
				assertAppError(t, err, tt.status)
			})
		}
	})
	t.Run("a line of another night is not found", func(t *testing.T) {
		elsewhere := *r.sess
		elsewhere.ID = "s2"
		assertAppError(t, r.svc.RemoveLine(ctx, &elsewhere, mine.ID, playerViewer), http.StatusNotFound)
	})
	t.Run("removing someone else's line leaves it", func(t *testing.T) {
		assertAppError(t, r.svc.RemoveLine(ctx, r.sess, theirs.ID, playerViewer), http.StatusNotFound)
		if len(r.repo.lines) != 2 {
			t.Errorf("lines = %d", len(r.repo.lines))
		}
	})
	t.Run("removing your own", func(t *testing.T) {
		if err := r.svc.RemoveLine(ctx, r.sess, mine.ID, playerViewer); err != nil || len(r.repo.lines) != 1 {
			t.Errorf("err = %v, lines = %d", err, len(r.repo.lines))
		}
	})
}

func TestNightLines_LogShowsPartyAndOwnJustMe(t *testing.T) {
	r := newLinesRig()
	ctx := context.Background()
	p2 := permissions.RequestViewer(permissions.RolePlayer, "p2")
	mustLine := func(v permissions.Viewer, text, aud string) {
		t.Helper()
		if _, err := r.svc.AddLine(ctx, r.sess, nightOn, v, NightLineInput{Text: text, Audience: aud}); err != nil {
			t.Fatal(err)
		}
	}
	mustLine(playerViewer, "p1 party", "party")
	mustLine(playerViewer, "p1 me", "me")
	mustLine(p2, "p2 party", "party")
	mustLine(p2, "p2 me", "me")
	mustLine(dmViewer, "dm me", "me")
	for i := range r.repo.lines { // a fixed order
		r.repo.lines[i].CreatedAt = time.Date(2026, 10, 10, 21, i, 0, 0, time.UTC)
	}

	texts := func(v permissions.Viewer) []string {
		got, err := r.svc.ForNight(ctx, r.sess, nightOn, v, time.Date(2026, 10, 10, 23, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range got.Items {
			out = append(out, it.HTML)
		}
		return out
	}
	for _, tt := range []struct {
		name string
		v    permissions.Viewer
		want []string
	}{
		{"a player: the party's lines and their own", playerViewer, []string{"p1 party", "p1 me", "p2 party"}},
		{"another player", p2, []string{"p1 party", "p2 party", "p2 me"}},
		{"the Director sees no player's Just me line", dmViewer, []string{"p1 party", "p2 party", "dm me"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := texts(tt.v); !equalStrings(got, tt.want) {
				t.Errorf("items = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNightLines_CheckInReadsOnlyThePartyShare(t *testing.T) {
	r := newLinesRig()
	ctx := context.Background()
	after := time.Date(2026, 10, 10, 23, 0, 0, 0, time.UTC)
	if _, err := r.svc.AddLine(ctx, r.sess, nightOn, playerViewer, NightLineInput{Text: "@Captain Sorrel nods", Audience: "party"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.AddLine(ctx, r.sess, nightOn, playerViewer, NightLineInput{Text: "@Old Vey is lying", Audience: "me"}); err != nil {
		t.Fatal(err)
	}
	// Notes naming pages: only the one shared with the party is read, though
	// the DM can read the GM-shared one too.
	r.journal.notes["n-party"] = NightNote{ID: "n-party", Title: "Party note", AuthorID: "p2", Audience: "party", PageIDs: []string{"p-party"}}
	r.journal.notes["n-gm"] = NightNote{ID: "n-gm", Title: "GM note", AuthorID: "p3", Audience: "gm", PageIDs: []string{"p-gm"}}
	r.journal.notes["n-me"] = NightNote{ID: "n-me", Title: "Private", AuthorID: "dm1", Audience: "private", PageIDs: []string{"p-me"}}
	r.journal.readable = map[string][]string{"n-party": {"dm1"}, "n-gm": {"dm1"}}
	r.entries.rows = []NightEntryRow{
		{SessionID: "s1", Date: nightOn, UserID: "p2", NoteID: "n-party"},
		{SessionID: "s1", Date: nightOn, UserID: "p3", NoteID: "n-gm"},
		{SessionID: "s1", Date: nightOn, UserID: "dm1", NoteID: "n-me"},
	}
	r.repo.notes = []NightNoteRow{{SessionID: "s1", Date: nightOn, UserID: "p2", NoteID: "n-added"}}
	r.journal.notes["n-added"] = NightNote{ID: "n-added", Title: "Added", AuthorID: "p2", Audience: "private", PageIDs: []string{"p-added"}}
	r.journal.readable["n-added"] = []string{"dm1"}

	// Every page the notes name must be nameable for the DM.
	namer := &fakePageNamer{names: map[string]string{sorrelID: "Captain Sorrel", veyID: "Old Vey", "p-party": "Party Page", "p-gm": "GM Page", "p-me": "Mine Page", "p-added": "Added Page"}}
	svc := NewNightEntryService(&fakeSessionLister{}, r.entries, r.journal, namer, &fakeSightingRepo{})
	svc.SetLines(r.repo, r.resolver, r.offers)

	got, err := svc.ForNight(ctx, r.sess, nightOn, dmViewer, after)
	if err != nil {
		t.Fatal(err)
	}
	var g []string
	for _, p := range got.CheckIn {
		g = append(g, p.EntityID+"|"+p.NoteID+"|"+map[bool]string{true: "line", false: ""}[p.FromLine])
	}
	want := []string{"p-party|n-party|", sorrelID + "||line"}
	if !equalStrings(g, want) {
		t.Errorf("check-in = %v, want %v", g, want)
	}
	if got.CheckIn[1].Line != "Captain Sorrel nods" {
		t.Errorf("line = %q", got.CheckIn[1].Line)
	}
}

func TestNightLines_AddedNotes(t *testing.T) {
	ctx := context.Background()
	setup := func() *linesRig {
		r := newLinesRig()
		r.journal.notes["mine"] = NightNote{ID: "mine", Title: "Vey's lighthouse theory", AuthorID: "p1", Audience: "private", Excerpt: strings.Repeat("word ", 60), CreatedAt: time.Date(2026, 10, 10, 21, 40, 0, 0, time.UTC)}
		r.journal.notes["theirs"] = NightNote{ID: "theirs", Title: "Theirs", AuthorID: "p2", Audience: "party"}
		r.journal.readable = map[string][]string{"theirs": {"p1"}}
		return r
	}
	t.Run("adding your own note shows it as an item with a short excerpt", func(t *testing.T) {
		r := setup()
		it, err := r.svc.AddNote(ctx, r.sess, nightOn, playerViewer, "mine")
		if err != nil {
			t.Fatal(err)
		}
		if it.Kind != "note" || !it.Added || it.Audience != "me" || it.NoteURL != "/campaigns/c1/journal/mine" || len([]rune(it.Excerpt)) > 141 {
			t.Errorf("item = %+v", it)
		}
		got, _ := r.svc.ForNight(ctx, r.sess, nightOn, playerViewer, time.Date(2026, 10, 10, 23, 0, 0, 0, time.UTC))
		if len(got.Items) != 1 || got.Items[0].ID != "mine" {
			t.Errorf("items = %+v", got.Items)
		}
		dm, _ := r.svc.ForNight(ctx, r.sess, nightOn, dmViewer, time.Date(2026, 10, 10, 23, 0, 0, 0, time.UTC))
		if len(dm.Items) != 0 {
			t.Errorf("the DM reads a private note: %+v", dm.Items)
		}
	})
	t.Run("refusals", func(t *testing.T) {
		tests := []struct {
			name   string
			note   string
			date   string
			status int
			prep   func(*linesRig)
		}{
			{"someone else's note", "theirs", nightOn, http.StatusNotFound, nil},
			{"a note that is not there", "ghost", nightOn, http.StatusNotFound, nil},
			{"a date the night does not have", "mine", "2026-10-11", http.StatusBadRequest, nil},
			{"already added", "mine", nightOn, http.StatusConflict, func(r *linesRig) {
				r.repo.notes = []NightNoteRow{{SessionID: "s1", Date: nightOn, UserID: "p1", NoteID: "mine"}}
			}},
			{"already the night's entry", "mine", nightOn, http.StatusConflict, func(r *linesRig) {
				r.entries.rows = []NightEntryRow{{SessionID: "s1", Date: nightOn, UserID: "p1", NoteID: "mine"}}
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				r := setup()
				if tt.prep != nil {
					tt.prep(r)
				}
				before := len(r.repo.notes)
				_, err := r.svc.AddNote(ctx, r.sess, tt.date, playerViewer, tt.note)
				assertAppError(t, err, tt.status)
				if len(r.repo.notes) != before {
					t.Errorf("notes = %+v", r.repo.notes)
				}
			})
		}
	})
	t.Run("removing takes your row off, never the note, never another's", func(t *testing.T) {
		r := setup()
		if _, err := r.svc.AddNote(ctx, r.sess, nightOn, playerViewer, "mine"); err != nil {
			t.Fatal(err)
		}
		if err := r.svc.RemoveNote(ctx, r.sess, nightOn, permissions.RequestViewer(permissions.RolePlayer, "p2"), "mine"); err != nil || len(r.repo.notes) != 1 {
			t.Fatalf("another member removed it: %v %+v", err, r.repo.notes)
		}
		if err := r.svc.RemoveNote(ctx, r.sess, nightOn, playerViewer, "mine"); err != nil || len(r.repo.notes) != 0 {
			t.Fatalf("err = %v, notes = %+v", err, r.repo.notes)
		}
		if _, ok := r.journal.notes["mine"]; !ok {
			t.Error("the note itself went")
		}
	})
}

func TestNightLines_Offers(t *testing.T) {
	// The night starts at 19:00: the window is 17:00 to 03:00 the next day.
	at := func(day, h, m int) time.Time { return time.Date(2026, 10, day, h, m, 0, 0, time.UTC) }
	note := func(id string, created, edited time.Time) NightNote {
		return NightNote{ID: id, Title: id, AuthorID: "p1", CreatedAt: created, UpdatedAt: edited}
	}
	tests := []struct {
		name   string
		notes  []NightNote
		onNite map[string]bool
		want   []string
	}{
		{"made in the evening", []NightNote{note("a", at(10, 21, 0), at(10, 21, 0))}, nil, []string{"a"}},
		{"made two hours before the start", []NightNote{note("a", at(10, 17, 0), at(10, 17, 0))}, nil, []string{"a"}},
		{"made earlier but edited that evening", []NightNote{note("a", at(1, 9, 0), at(10, 22, 0))}, nil, []string{"a"}},
		{"too early", []NightNote{note("a", at(10, 16, 59), at(10, 16, 59))}, nil, nil},
		{"eight hours after the start is still in, a minute later is out", []NightNote{note("in", at(11, 3, 0), at(11, 3, 0)), note("out", at(11, 3, 1), at(11, 3, 1))}, nil, []string{"in"}},
		{"already on a night", []NightNote{note("a", at(10, 21, 0), at(10, 21, 0)), note("b", at(10, 22, 0), at(10, 22, 0))}, map[string]bool{"a": true}, []string{"b"}},
		{"someone else's note", []NightNote{{ID: "x", AuthorID: "p2", CreatedAt: at(10, 21, 0), UpdatedAt: at(10, 21, 0)}}, nil, nil},
		{"at most three, most recently edited first", []NightNote{
			note("a", at(10, 18, 0), at(10, 18, 0)), note("b", at(10, 19, 0), at(10, 23, 0)),
			note("c", at(10, 20, 0), at(10, 20, 0)), note("d", at(10, 21, 0), at(10, 22, 0))}, nil, []string{"b", "d", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newLinesRig()
			r.offers.notes = tt.notes
			r.repo.onNight = tt.onNite
			got, err := r.svc.ForNight(context.Background(), r.sess, nightOn, playerViewer, at(10, 23, 0))
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, o := range got.Offers {
				ids = append(ids, o.ID)
			}
			if !equalStrings(ids, tt.want) {
				t.Errorf("offers = %v, want %v", ids, tt.want)
			}
		})
	}
	t.Run("nobody is offered notes on a cancelled night or when not a member", func(t *testing.T) {
		r := newLinesRig()
		r.offers.notes = []NightNote{note("a", at(10, 21, 0), at(10, 21, 0))}
		r.sess.Status = StatusCancelled
		got, _ := r.svc.ForNight(context.Background(), r.sess, nightOn, playerViewer, at(10, 23, 0))
		if len(got.Offers) != 0 || got.CanWrite {
			t.Errorf("night = %+v", got)
		}
	})
}

func TestNightLines_FollowTheNight(t *testing.T) {
	ctx := context.Background()
	newRig := func() *linesRig {
		r := newLinesRig()
		r.repo.lines = []NightLineRow{
			{ID: "l1", SessionID: "s1", Date: "2026-10-10", UserID: "p1", Audience: "party"},
			{ID: "l2", SessionID: "s1", Date: "2026-10-17", UserID: "p1", Audience: "me"},
		}
		r.repo.notes = []NightNoteRow{
			{SessionID: "s1", Date: "2026-10-10", UserID: "p1", NoteID: "n1"},
			{SessionID: "s1", Date: "2026-10-17", UserID: "p1", NoteID: "n2"},
		}
		return r
	}
	where := func(r *linesRig) []string {
		var out []string
		for _, l := range r.repo.lines {
			out = append(out, l.ID+"@"+l.SessionID+"|"+l.Date)
		}
		for _, n := range r.repo.notes {
			out = append(out, n.NoteID+"@"+n.SessionID+"|"+n.Date)
		}
		sort.Strings(out)
		return out
	}
	t.Run("a moved night takes its lines and notes", func(t *testing.T) {
		r := newRig()
		err := r.svc.FollowNight(ctx, "c1", NightRef{"s1", "2026-10-10", "Game night"}, NightRef{"s1", "2026-10-12", "Game night"})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"l1@s1|2026-10-12", "l2@s1|2026-10-17", "n1@s1|2026-10-12", "n2@s1|2026-10-17"}
		if got := where(r); !equalStrings(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("a night moved to another session", func(t *testing.T) {
		r := newRig()
		_ = r.svc.FollowNight(ctx, "c1", NightRef{"s1", "2026-10-10", "Weekly"}, NightRef{"new1", "2026-10-12", "Weekly"})
		want := []string{"l1@new1|2026-10-12", "l2@s1|2026-10-17", "n1@new1|2026-10-12", "n2@s1|2026-10-17"}
		if got := where(r); !equalStrings(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("a series handed on takes the later nights only", func(t *testing.T) {
		r := newRig()
		if err := r.svc.HandOnSeries(ctx, "s1", "s2", "2026-10-15"); err != nil {
			t.Fatal(err)
		}
		want := []string{"l1@s1|2026-10-10", "l2@s2|2026-10-17", "n1@s1|2026-10-10", "n2@s2|2026-10-17"}
		if got := where(r); !equalStrings(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
	t.Run("the same night moves nothing", func(t *testing.T) {
		r := newRig()
		before := where(r)
		_ = r.svc.FollowNight(ctx, "c1", NightRef{"s1", "2026-10-10", "G"}, NightRef{"s1", "2026-10-10", "G"})
		if got := where(r); !equalStrings(got, before) {
			t.Errorf("got %v", got)
		}
	})
}

func TestNightLines_TidyLeavesTheLogAlone(t *testing.T) {
	r := newLinesRig()
	r.repo.lines = []NightLineRow{{ID: "l1", SessionID: "gone", Date: "2026-09-01", UserID: "p1", Audience: "party"}}
	r.repo.notes = []NightNoteRow{{SessionID: "gone", Date: "2026-09-01", UserID: "p1", NoteID: "n1"}}
	r.entries.states = []EntryNightState{{NightEntryRow: NightEntryRow{SessionID: "gone", Date: "2026-09-01", UserID: "p1", NoteID: "n1"}, Deleted: true}}
	r.journal.notes["n1"] = NightNote{ID: "n1", AuthorID: "p1"}
	r.journal.blank = map[string]bool{"n1": true}
	if _, err := r.svc.TidyBlankEntries(context.Background(), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if len(r.repo.lines) != 1 || len(r.repo.notes) != 1 {
		t.Errorf("the tidy touched the log: %+v %+v", r.repo.lines, r.repo.notes)
	}
}

// Lines and notes interleave by time, not by kind.
func TestNightItemsOldestFirstAcrossKinds(t *testing.T) {
	s := &nightEntryService{}
	v := permissions.RequestViewer(permissions.RolePlayer, "p1")
	at := func(h, m int) time.Time { return time.Date(2026, 10, 10, h, m, 0, 0, time.UTC) }
	lines := []NightLineRow{
		{ID: "l1", UserID: "p1", Audience: AudienceParty, CreatedAt: at(21, 12)},
		{ID: "l2", UserID: "p1", Audience: AudienceParty, CreatedAt: at(21, 31)},
		{ID: "l3", UserID: "p1", Audience: AudienceParty, CreatedAt: at(22, 2)},
	}
	entries := []NightNote{{ID: "n1", AuthorID: "p1", Audience: "party", CreatedAt: at(18, 5)}}
	var got []string
	items, err := s.nightItems(context.Background(), "c1", v, entries, nil, lines)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		got = append(got, it.ID)
	}
	if want := "n1,l1,l2,l3"; strings.Join(got, ",") != want {
		t.Fatalf("order = %v, want %s", got, want)
	}
}

// A line's page link is the writer's lookup; another reader keeps it only for
// a page they can view now, otherwise just the typed words.
func TestNightItemsUnlinkPagesTheViewerCannotOpen(t *testing.T) {
	anchor := func(id, name string) string {
		return `<a class="entity-link" data-mention-id="` + id + `" href="/campaigns/c1/entities/` + id + `" data-entity-preview="/campaigns/c1/entities/` + id + `/preview">` + name + `</a>`
	}
	body := "Met " + anchor(sorrelID, "Captain Sorrel") + " and " + anchor(veyID, "Old Vey") + " &amp; co"
	at := time.Date(2026, 10, 10, 21, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		viewer     string
		hidden     map[string]bool
		wantLinked []string
		wantGone   []string
		wantAsked  int
	}{
		{"viewer can see both pages", "p2", nil, []string{sorrelID, veyID}, nil, 2},
		{"one page hidden becomes plain text", "p2", map[string]bool{veyID: true}, []string{sorrelID}, []string{veyID, ">Old Vey</a>"}, 2},
		{"both hidden", "p2", map[string]bool{veyID: true, sorrelID: true}, nil, []string{"data-mention-id", "<a ", "</a>"}, 2},
		{"own line is left alone and not checked", "p1", map[string]bool{veyID: true, sorrelID: true}, []string{sorrelID, veyID}, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := &fakeResolver{hidden: tt.hidden}
			s := &nightEntryService{resolver: res}
			v := permissions.RequestViewer(permissions.RolePlayer, tt.viewer)
			items, err := s.nightItems(context.Background(), "c1", v, nil, nil,
				[]NightLineRow{{ID: "l1", UserID: "p1", Audience: AudienceParty, BodyHTML: body, CreatedAt: at}})
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 {
				t.Fatalf("items = %d", len(items))
			}
			h := items[0].HTML
			for _, id := range tt.wantLinked {
				if !strings.Contains(h, `data-mention-id="`+id+`"`) {
					t.Errorf("link to %s lost: %s", id, h)
				}
			}
			for _, bad := range tt.wantGone {
				if strings.Contains(h, bad) {
					t.Errorf("%q still in %s", bad, h)
				}
			}
			if !strings.Contains(h, "Captain Sorrel") || !strings.Contains(h, "Old Vey") || !strings.Contains(h, "&amp; co") {
				t.Errorf("the typed words must stay: %s", h)
			}
			if len(res.checked) != tt.wantAsked {
				t.Errorf("asked about %v, want %d ids", res.checked, tt.wantAsked)
			}
		})
	}
}

// Another viewer's page ids are asked once each, however often they repeat.
func TestNightItemsDedupesPageChecks(t *testing.T) {
	a := `<a class="entity-link" data-mention-id="` + sorrelID + `" href="/x">Sorrel</a>`
	res := &fakeResolver{}
	s := &nightEntryService{resolver: res}
	v := permissions.RequestViewer(permissions.RolePlayer, "p2")
	_, err := s.nightItems(context.Background(), "c1", v, nil, nil, []NightLineRow{
		{ID: "l1", UserID: "p1", Audience: AudienceParty, BodyHTML: a + a},
		{ID: "l2", UserID: "p1", Audience: AudienceParty, BodyHTML: a},
		{ID: "l3", UserID: "p1", Audience: AudienceMe, BodyHTML: `<a data-mention-id="` + veyID + `">Vey</a>`},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.checked) != 1 {
		t.Errorf("asked %v, want the one page once", res.checked)
	}
}

// A curly opening quote starts a mention like a straight one.
func TestLineHTMLMentionAfterCurlyQuote(t *testing.T) {
	r := newLinesRig()
	r.resolver.pages = map[string]NightPageRef{"old vey": {ID: veyID, Name: "Old Vey"}}
	got, err := r.svc.(*nightEntryService).lineHTML(context.Background(), "c1", playerViewer, "He said “@Old Vey”")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `data-mention-id="`+veyID+`"`) {
		t.Errorf("no mention after a curly quote: %s", got)
	}
}

func (f *fakeLineRepo) ListLinesOfSessions(_ context.Context, ids []string) ([]NightLineRow, error) {
	var out []NightLineRow
	for _, l := range f.lines {
		if slices.Contains(ids, l.SessionID) {
			out = append(out, l)
		}
	}
	return out, nil
}

func (f *fakeLineRepo) ListNotesOfSessions(_ context.Context, ids []string) ([]NightNoteRow, error) {
	var out []NightNoteRow
	for _, n := range f.notes {
		if slices.Contains(ids, n.SessionID) {
			out = append(out, n)
		}
	}
	return out, nil
}

// HeroLineRows applies only the query's hero and audience, the way the SQL
// does; names are left to the service's own check.
func (f *fakeLineRepo) HeroLineRows(_ context.Context, q heroRowQuery) ([]heroRow, error) {
	var out []heroRow
	for _, l := range f.lines {
		v := l.Audience == AudienceParty || (q.ViewerID != "" && l.UserID == q.ViewerID) || (q.SeesDM && l.Audience == AudienceGM)
		if v && l.CampaignID == q.CampaignID && (!q.OwnOnly || l.CharacterID == q.CharacterID) && len(out) < q.Limit {
			out = append(out, heroRow{NightLineRow: l})
		}
	}
	return out, nil
}
