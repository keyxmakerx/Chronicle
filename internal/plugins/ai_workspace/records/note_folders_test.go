package records

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// folderNotes is fakeNotes with real ids, folders and parents, so a note
// block's filing can be followed.
type folderNotes struct {
	fakeNotes
	created []notes.CreateNoteRequest
}

func (f *folderNotes) Create(_ context.Context, campaignID string, v permissions.Viewer, req notes.CreateNoteRequest) (*notes.Note, error) {
	n := notes.Note{ID: fmt.Sprintf("made-%d", len(f.created)+1), CampaignID: campaignID, UserID: v.UserID(), Title: req.Title, IsFolder: req.IsFolder, ParentID: req.ParentID}
	f.created = append(f.created, req)
	f.notes = append(f.notes, n)
	return &n, nil
}

func journalWorld() *folderNotes {
	sp := func(s string) *string { return &s }
	day := time.Date(2026, 12, 5, 20, 0, 0, 0, time.UTC)
	return &folderNotes{fakeNotes: fakeNotes{notes: []notes.Note{
		{ID: "gn", CampaignID: camp, UserID: "owner", Title: "Game nights", IsFolder: true},
		{ID: "old", CampaignID: camp, UserID: "owner", Title: "Old", IsFolder: true, ParentID: sp("gn")},
		{ID: "entry", CampaignID: camp, UserID: "owner", Title: "Game night, Sat 5 Dec", ParentID: sp("gn"),
			Entry: sp(`{"type":"doc","content":[{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Before"}]}]}`), EntryHTML: sp("<h2>Before</h2>")},
		{ID: "loose", CampaignID: camp, UserID: "owner", Title: "Game night, Sat 5 Dec"},
		{ID: "copy1", CampaignID: camp, UserID: "owner", Title: "Brenn", UpdatedAt: day},
		{ID: "copy2", CampaignID: camp, UserID: "owner", Title: "Brenn", UpdatedAt: day.Add(time.Hour)},
		{ID: "theirs", CampaignID: camp, UserID: "mira", Title: "Mira's", IsFolder: true},
	}}}
}

func TestNoteKind_Folders(t *testing.T) {
	tests := []struct {
		name    string
		r       Record
		wantErr string
		updated string // the note changed, if any
		check   func(t *testing.T, f *folderNotes)
	}{
		{name: "two notes with one title in different folders need folder",
			r:       rec("note", ActionUpdate, "Game night, Sat 5 Dec", nil, "x"),
			wantErr: "in the folder Game nights and no folder; add `folder` to pick one"},
		{name: "folder picks the game night entry",
			r:       rec("note", ActionUpdate, "Game night, Sat 5 Dec", map[string]any{"folder": "game nights"}, "x"),
			updated: "entry"},
		{name: "folder none picks the loose copy",
			r:       rec("note", ActionUpdate, "Game night, Sat 5 Dec", map[string]any{"folder": "none"}, "x"),
			updated: "loose"},
		{name: "copies in one place need pick",
			r:       rec("note", ActionDelete, "Brenn", nil, ""),
			wantErr: "add `pick: newest` or `pick: oldest`"},
		{name: "pick oldest", r: rec("note", ActionUpdate, "Brenn", map[string]any{"pick": "oldest"}, "x"), updated: "copy1"},
		{name: "pick newest", r: rec("note", ActionUpdate, "Brenn", map[string]any{"pick": "newest"}, "x"), updated: "copy2"},
		{name: "a second note with the same title in one place is refused",
			r:       rec("note", ActionCreate, "Game night, Sat 5 Dec", map[string]any{"folder": "Game nights"}, "x"),
			wantErr: "already have a note called"},
		{name: "a new note is filed in an existing folder",
			r: rec("note", ActionCreate, "Recap", map[string]any{"folder": "Game nights / Old"}, ""),
			check: func(t *testing.T, f *folderNotes) {
				if len(f.created) != 1 || f.created[0].ParentID == nil || *f.created[0].ParentID != "old" {
					t.Fatalf("created %+v", f.created)
				}
			}},
		{name: "missing folders are made, in the operator's Journal",
			r: rec("note", ActionCreate, "Recap", map[string]any{"folder": "Game nights / 2027 / Spring"}, ""),
			check: func(t *testing.T, f *folderNotes) {
				if len(f.created) != 3 || !f.created[0].IsFolder || *f.created[0].ParentID != "gn" ||
					!f.created[1].IsFolder || *f.created[1].ParentID != "made-1" || f.created[2].IsFolder || *f.created[2].ParentID != "made-2" {
					t.Fatalf("created %+v", f.created)
				}
			}},
		{name: "another member's folder is never used",
			r: rec("note", ActionCreate, "Recap", map[string]any{"folder": "Mira's"}, ""),
			check: func(t *testing.T, f *folderNotes) {
				if len(f.created) != 2 || *f.created[1].ParentID != "made-1" {
					t.Fatalf("created %+v", f.created)
				}
			}},
		{name: "a title used at the top can still be made in a folder",
			r: rec("note", ActionCreate, "Brenn", map[string]any{"folder": "Game nights"}, ""),
			check: func(t *testing.T, f *folderNotes) {
				if len(f.created) != 1 || *f.created[0].ParentID != "gn" {
					t.Fatalf("created %+v", f.created)
				}
			}},
		{name: "a jot never takes a folder",
			r:       rec("note", ActionCreate, "Knots", map[string]any{"page": "Rope", "folder": "Game nights"}, ""),
			wantErr: "never in a folder"},
		{name: "move_to refiles and archive archives",
			r:       rec("note", ActionUpdate, "Game night, Sat 5 Dec", map[string]any{"folder": "none", "move_to": "Game nights / Old", "archive": "yes"}, ""),
			updated: "loose",
			check: func(t *testing.T, f *folderNotes) {
				u := f.lastUpdate
				if u.ParentID == nil || *u.ParentID != "old" || u.Archived == nil || !*u.Archived || u.Entry != nil {
					t.Fatalf("update %+v", u)
				}
			}},
		{name: "move_to none lifts it to the top",
			r:       rec("note", ActionUpdate, "Game night, Sat 5 Dec", map[string]any{"folder": "Game nights", "move_to": "none"}, ""),
			updated: "entry",
			check: func(t *testing.T, f *folderNotes) {
				if f.lastUpdate.ParentID == nil || *f.lastUpdate.ParentID != "" {
					t.Fatalf("update %+v", f.lastUpdate)
				}
			}},
		{name: "a bad archive value is refused", r: rec("note", ActionUpdate, "Brenn", map[string]any{"pick": "newest", "archive": "maybe"}, ""), wantErr: "archive must be yes or no"},
		{name: "add takes only end", r: rec("note", ActionUpdate, "Brenn", map[string]any{"pick": "newest", "add": "start"}, "x"), wantErr: "add takes only `end`"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := journalWorld()
			k := NoteKind{Svc: f, Entities: fakeEntities{"rope": {ID: "rope", CampaignID: camp, Name: "Rope"}}}
			err := k.Apply(context.Background(), camp, owner, tt.r)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				if len(f.updated)+len(f.deleted)+len(f.created) != 0 {
					t.Fatalf("a refused block wrote: updated %v deleted %v created %d", f.updated, f.deleted, len(f.created))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(f.updated, ","); got != tt.updated {
				t.Fatalf("updated %q, want %q", got, tt.updated)
			}
			if tt.check != nil {
				tt.check(t, f)
			}
		})
	}
}

// add: end keeps every stored node as it was and puts the body after it.
func TestNoteKind_AddToEnd(t *testing.T) {
	f := journalWorld()
	k := NoteKind{Svc: f, Entities: fakeEntities{}}
	r := rec("note", ActionUpdate, "Game night, Sat 5 Dec", map[string]any{"folder": "Game nights", "add": "end"}, "**Orsen's deal:** the parcel was a bomb.")
	if p := k.Plan(context.Background(), camp, owner, r); !strings.Contains(p.Summary, "adds to the end") {
		t.Fatalf("plan = %+v", p)
	}
	if err := k.Apply(context.Background(), camp, owner, r); err != nil {
		t.Fatal(err)
	}
	u := f.lastUpdate
	if u.Entry == nil || u.EntryHTML == nil {
		t.Fatalf("update %+v", u)
	}
	if !strings.HasPrefix(*u.Entry, `{"content":[{"attrs":{"level":2},"content":[{"text":"Before","type":"text"}],"type":"heading"},`) ||
		!strings.Contains(*u.Entry, "the parcel was a bomb.") {
		t.Errorf("entry = %s", *u.Entry)
	}
	if !strings.HasPrefix(*u.EntryHTML, "<h2>Before</h2>") || !strings.Contains(*u.EntryHTML, "the parcel was a bomb.") {
		t.Errorf("html = %s", *u.EntryHTML)
	}
}

// A note with no text yet just takes the body.
func TestNoteKind_AddToEmpty(t *testing.T) {
	f := journalWorld()
	k := NoteKind{Svc: f, Entities: fakeEntities{}}
	r := rec("note", ActionUpdate, "Game night, Sat 5 Dec", map[string]any{"folder": "none", "add": "end"}, "First line.")
	if err := k.Apply(context.Background(), camp, owner, r); err != nil {
		t.Fatal(err)
	}
	if h := f.lastUpdate.EntryHTML; h == nil || !strings.HasPrefix(*h, "<p>First line.") {
		t.Fatalf("html = %v", h)
	}
}

func TestLookups_JournalFolders(t *testing.T) {
	l := &Lookups{Journal: fakeJournal{
		{ID: "gn", Title: "Game nights", AuthorID: "owner", IsFolder: true},
		{ID: "old", Title: "Old", AuthorID: "owner", Folder: "Game nights", IsFolder: true},
		{ID: "e", Title: "Game night, Sat 5 Dec", AuthorID: "owner", Folder: "Game nights", Night: "Game night, 2026-12-05", Body: strp("<p>The entry.</p>")},
		{ID: "l", Title: "Game night, Sat 5 Dec", AuthorID: "owner", Body: strp("<p>The loose copy.</p>")},
	}}
	ask := func(r Record) LookupAnswer {
		return l.Answer(context.Background(), camp, owner, []Record{r})[0]
	}
	got := ask(lookup("notes", nil))
	for _, w := range []string{"## My Journal (2)", "## My Journal folders (2)", "- Game nights (1 note)", "- Game nights / Old (0 notes)", "`add: end`"} {
		if !strings.Contains(got.Text, w) {
			t.Errorf("notes lack %q:\n%s", w, got.Text)
		}
	}
	got = ask(lookup("note", map[string]any{"name": "Game night, Sat 5 Dec", "folder": "Game nights"}))
	if !strings.Contains(got.Text, "The entry.") || strings.Contains(got.Text, "have this title") {
		t.Errorf("folder pick = %s %s", got.Text, got.Error)
	}
	got = ask(lookup("note", map[string]any{"name": "Game night, Sat 5 Dec", "folder": "none"}))
	if !strings.Contains(got.Text, "The loose copy.") {
		t.Errorf("no-folder pick = %s %s", got.Text, got.Error)
	}
	got = ask(lookup("note", map[string]any{"name": "Game night, Sat 5 Dec"}))
	if !strings.Contains(got.Text, "in: Game nights; no folder") {
		t.Errorf("ambiguous read = %s", got.Text)
	}
}

// A folder names one of the operator's own notes: a miss there never falls
// through to a note a co-DM shared under the same title.
func TestNoteKind_FolderNeverReachesShared(t *testing.T) {
	f := journalWorld()
	f.notes = append(f.notes, notes.Note{ID: "codm", CampaignID: camp, UserID: "cody", Title: "Game night, Sat 5 Dec", Visibility: notes.VisibilityGM, IsShared: true})
	k := NoteKind{Svc: f, Entities: fakeEntities{}, Access: &fakeAccess{access: NoteAccess{CoDMs: true}, writers: map[string]NoteWriter{"cody": {Name: "Cody", Kind: WriterCoDM}}}}
	r := rec("note", ActionUpdate, "Game night, Sat 5 Dec", map[string]any{"folder": "Typo", "add": "end"}, "x")
	if err := k.Apply(context.Background(), camp, owner, r); err == nil || !strings.Contains(err.Error(), "no note called") {
		t.Fatalf("err = %v", err)
	}
	if len(f.updated) != 0 {
		t.Fatalf("updated %v", f.updated)
	}
	r = rec("note", ActionUpdate, "Game night, Sat 5 Dec", map[string]any{"by": "Cody", "add": "end"}, "x")
	if err := k.Apply(context.Background(), camp, owner, r); err != nil || strings.Join(f.updated, ",") != "codm" {
		t.Fatalf("err = %v, updated %v", err, f.updated)
	}
}

// A folder whose own name holds a "/" is found, not made again in parts.
func TestNoteKind_SlashInFolderName(t *testing.T) {
	f := journalWorld()
	f.notes = append(f.notes, notes.Note{ID: "q", CampaignID: camp, UserID: "owner", Title: "Q1/Q2", IsFolder: true})
	k := NoteKind{Svc: f, Entities: fakeEntities{}}
	if err := k.Apply(context.Background(), camp, owner, rec("note", ActionCreate, "Plan", map[string]any{"folder": "Q1 / Q2"}, "")); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 1 || f.created[0].IsFolder || *f.created[0].ParentID != "q" {
		t.Fatalf("created %+v", f.created)
	}
}

// Text kept only in an older stored form is never appended to.
func TestNoteKind_AddRefusesOldForms(t *testing.T) {
	f := journalWorld()
	f.notes = append(f.notes, notes.Note{ID: "legacy", CampaignID: camp, UserID: "owner", Title: "Legacy", Content: []notes.Block{{Type: "text"}}})
	k := NoteKind{Svc: f, Entities: fakeEntities{}}
	err := k.Apply(context.Background(), camp, owner, rec("note", ActionUpdate, "Legacy", map[string]any{"add": "end"}, "x"))
	if err == nil || !strings.Contains(err.Error(), "older form") || len(f.updated) != 0 {
		t.Fatalf("err = %v, updated %v", err, f.updated)
	}
}

// Logging mid-session into a night's entry keeps what is already written.
func TestNoteKind_AddToNightEntry(t *testing.T) {
	f := journalWorld()
	k := NoteKind{Svc: f, Entities: fakeEntities{}, Nights: fakeNights{"entry": "2026-12-05"}}
	r := rec("note", ActionUpdate, "", map[string]any{"night": "2026-12-05", "add": "end"}, "Orsen backed down.")
	if p := k.Plan(context.Background(), camp, owner, r); p.Error != "" || !strings.Contains(p.Summary, "adds to the end of it in your game night entry for 2026-12-05") {
		t.Fatalf("plan = %+v", p)
	}
	if err := k.Apply(context.Background(), camp, owner, r); err != nil {
		t.Fatal(err)
	}
	if h := f.lastUpdate.EntryHTML; strings.Join(f.updated, ",") != "entry" || h == nil || !strings.HasPrefix(*h, "<h2>Before</h2>") || !strings.Contains(*h, "Orsen backed down.") {
		t.Fatalf("updated %v html %v", f.updated, h)
	}
	// A create with the entry's title adds to it too, rather than replacing.
	f = journalWorld()
	k.Svc = f
	r = rec("note", ActionCreate, "Game night, Sat 5 Dec", map[string]any{"folder": "Game nights", "add": "end"}, "More.")
	if p := k.Plan(context.Background(), camp, owner, r); p.Error != "" || !strings.Contains(p.Summary, "adds to the end") || len(p.Warnings) != 0 {
		t.Fatalf("plan = %+v", p)
	}
	if err := k.Apply(context.Background(), camp, owner, r); err != nil || len(f.created) != 0 || !strings.HasPrefix(*f.lastUpdate.EntryHTML, "<h2>Before</h2>") {
		t.Fatalf("err %v created %d", err, len(f.created))
	}
}

// Where folders and game night entries meet: a create never makes a twin
// of an entry whatever folder it names, and `night: none` honours folder
// and pick like any other match.
func TestNoteKind_FoldersAndNights(t *testing.T) {
	entryOnly := func() *folderNotes {
		f := journalWorld()
		var keep []notes.Note
		for _, n := range f.notes {
			if n.ID != "loose" {
				keep = append(keep, n)
			}
		}
		f.notes = keep
		return f
	}
	nights := fakeNights{"entry": "2026-12-05"}
	for _, folder := range []string{"none", "Recaps"} {
		f := entryOnly()
		k := NoteKind{Svc: f, Entities: fakeEntities{}, Nights: nights}
		r := rec("note", ActionCreate, "Game night, Sat 5 Dec", map[string]any{"folder": folder}, "x")
		p := k.Plan(context.Background(), camp, owner, r)
		if !strings.Contains(p.Summary, "goes into your game night entry") || !strings.Contains(strings.Join(p.Warnings, "|"), "`folder` is left out") {
			t.Fatalf("folder %s: plan = %+v", folder, p)
		}
		if err := k.Apply(context.Background(), camp, owner, r); err != nil || len(f.created) != 0 || strings.Join(f.updated, ",") != "entry" {
			t.Fatalf("folder %s: err %v created %+v updated %v", folder, err, f.created, f.updated)
		}
	}
	// night: none with a folder picks only a non-entry note there.
	f := journalWorld()
	k := NoteKind{Svc: f, Entities: fakeEntities{}, Nights: nights}
	if p := k.Plan(context.Background(), camp, owner, rec("note", ActionDelete, "Game night, Sat 5 Dec", map[string]any{"night": "none", "folder": "Game nights"}, "")); !strings.Contains(p.Error, "no note called") {
		t.Fatalf("plan = %+v", p)
	}
	if err := k.Apply(context.Background(), camp, owner, rec("note", ActionDelete, "Game night, Sat 5 Dec", map[string]any{"night": "none"}, "")); err != nil || strings.Join(f.deleted, ",") != "loose" {
		t.Fatalf("err %v deleted %v", err, f.deleted)
	}
	// night: none takes pick between copies.
	f = journalWorld()
	k.Svc = f
	if err := k.Apply(context.Background(), camp, owner, rec("note", ActionUpdate, "Brenn", map[string]any{"night": "none", "pick": "newest"}, "x")); err != nil || strings.Join(f.updated, ",") != "copy2" {
		t.Fatalf("err %v updated %v", err, f.updated)
	}
}

// A note sitting in a folder whose name holds "/", or in a folder another
// member shared, is matched by that folder as the Journal shows it.
func TestNoteKind_FolderPathsAsShown(t *testing.T) {
	sp := func(s string) *string { return &s }
	f := journalWorld()
	f.notes = append(f.notes,
		notes.Note{ID: "q", CampaignID: camp, UserID: "owner", Title: "Q1/Q2", IsFolder: true},
		notes.Note{ID: "plan", CampaignID: camp, UserID: "owner", Title: "Plan", ParentID: sp("q")},
		notes.Note{ID: "loot", CampaignID: camp, UserID: "owner", Title: "Loot", ParentID: sp("theirs")},
	)
	k := NoteKind{Svc: f, Entities: fakeEntities{}}
	if p := k.Plan(context.Background(), camp, owner, rec("note", ActionCreate, "Plan", map[string]any{"folder": "Q1/Q2"}, "")); !strings.Contains(p.Error, "already have a note called") {
		t.Fatalf("slash create = %+v", p)
	}
	if p := k.Plan(context.Background(), camp, owner, rec("note", ActionUpdate, "Plan", map[string]any{"folder": "Q1 / Q2"}, "x")); p.Error != "" {
		t.Fatalf("slash update = %+v", p)
	}
	if p := k.Plan(context.Background(), camp, owner, rec("note", ActionUpdate, "Loot", map[string]any{"folder": "Mira's"}, "x")); p.Error != "" || !strings.Contains(p.Summary, "folder Mira's") {
		t.Fatalf("shared folder update = %+v", p)
	}
}

// Plan refuses add: end on text kept in an older form, as Apply does.
func TestNoteKind_PlanRefusesOldFormAppend(t *testing.T) {
	f := journalWorld()
	f.notes = append(f.notes, notes.Note{ID: "legacy", CampaignID: camp, UserID: "owner", Title: "Legacy", Content: []notes.Block{{Type: "text"}}})
	k := NoteKind{Svc: f, Entities: fakeEntities{}}
	if p := k.Plan(context.Background(), camp, owner, rec("note", ActionUpdate, "Legacy", map[string]any{"add": "end"}, "x")); !strings.Contains(p.Error, "older form") {
		t.Fatalf("plan = %+v", p)
	}
}
