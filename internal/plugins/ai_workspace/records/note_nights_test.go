package records

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// fakeNights maps note ids to their game night's date.
type fakeNights map[string]string

func (f fakeNights) NightEntries(context.Context, string, permissions.Viewer) (map[string]string, error) {
	return f, nil
}

const nightTitle = "Game night, Sat 12 Dec"

func folderID() *string { s := "folder"; return &s }

// entryOnly is a Journal holding the night's entry and nothing else.
func entryOnly(body string) []notes.Note {
	n := notes.Note{ID: "entry", CampaignID: camp, UserID: "owner", Title: nightTitle, ParentID: folderID()}
	if body != "" {
		n.EntryHTML = &body
	}
	return []notes.Note{n, {ID: "other", CampaignID: camp, UserID: "owner", Title: "Bugs"}}
}

// withTwin adds a loose note with the entry's title, as the AI used to make.
func withTwin() []notes.Note {
	return append(entryOnly(""), notes.Note{ID: "twin", CampaignID: camp, UserID: "owner", Title: nightTitle})
}

var nights = fakeNights{"entry": "2026-12-12"}

func TestNoteKind_GameNightEntries(t *testing.T) {
	tests := []struct {
		name        string
		notes       []notes.Note
		r           Record
		wantErr     string
		wantSummary string
		wantWarn    string
		created     bool
		updated     string
		deleted     string
	}{
		{"a create titled like the entry goes into it", entryOnly(""), rec("note", ActionCreate, nightTitle, nil, "Prep."),
			"", "goes into your game night entry for 2026-12-12", "", false, "entry", ""},
		{"a create naming the night goes into its entry", entryOnly(""), rec("note", ActionCreate, "Tonight's prep", map[string]any{"night": "2026-12-12"}, "Prep."),
			"", "goes into your game night entry for 2026-12-12", "", false, "entry", ""},
		{"a create into the entry says what else it changes", entryOnly(""), rec("note", ActionCreate, nightTitle, map[string]any{"share": "party", "rename_to": "Session 2"}, "Prep."),
			"", "renames it to \"Session 2\"; shares it as party", "", false, "entry", ""},
		{"the night alone is enough", entryOnly(""), rec("note", ActionUpdate, "", map[string]any{"night": "2026-12-12"}, "Recap."),
			"", "changes your game night entry for 2026-12-12", "", false, "entry", ""},
		{"writing over an entry's text warns", entryOnly("<p>Already here.</p>"), rec("note", ActionCreate, nightTitle, nil, "Prep."),
			"", "goes into your game night entry", "already has text; this replaces it", false, "entry", ""},
		{"a create beside a twin is refused with how to name the night", withTwin(), rec("note", ActionCreate, nightTitle, nil, "Prep."),
			"add `night: 2026-12-12`", "", "", false, "", ""},
		{"an update beside a twin is refused the same way", withTwin(), rec("note", ActionUpdate, nightTitle, nil, "x"),
			"you have more than one note called", "", "", false, "", ""},
		{"a date picks the entry beside its twin", withTwin(), rec("note", ActionUpdate, nightTitle, map[string]any{"night": "2026-12-12"}, "Merged."),
			"", "changes your game night entry", "", false, "entry", ""},
		{"none picks the twin to change", withTwin(), rec("note", ActionUpdate, nightTitle, map[string]any{"night": "none"}, "x"),
			"", "changes it in your Journal", "", false, "twin", ""},
		{"none picks the twin to remove", withTwin(), rec("note", ActionDelete, nightTitle, map[string]any{"night": "none"}, ""),
			"", "removes it from your Journal", "", false, "", "twin"},
		{"none cannot make a note", entryOnly(""), rec("note", ActionCreate, nightTitle, map[string]any{"night": "none"}, "x"),
			"picks a note that already exists", "", "", false, "", ""},
		{"a night with no entry is refused", entryOnly(""), rec("note", ActionCreate, "Prep", map[string]any{"night": "2026-12-19"}, "x"),
			"no game night entry for 2026-12-19", "", "", false, "", ""},
		{"a night that is not a date is refused", entryOnly(""), rec("note", ActionUpdate, "Prep", map[string]any{"night": "tonight"}, "x"),
			"is not a date", "", "", false, "", ""},
		{"a night is not a jot", entryOnly(""), rec("note", ActionUpdate, "Prep", map[string]any{"night": "2026-12-12", "page": "Rope"}, "x"),
			"leave out `page`", "", "", false, "", ""},
		{"a note with another title is still new", entryOnly(""), rec("note", ActionCreate, "Dark hooks", nil, "x"),
			"", "in your Journal", "", true, "new", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeNotes{notes: tt.notes}
			k := NoteKind{Svc: f, Entities: fakeEntities{"rope": {ID: "rope", CampaignID: camp}}, Nights: nights}
			p := k.Plan(context.Background(), camp, owner, tt.r)
			if tt.wantErr != "" {
				if !strings.Contains(p.Error, tt.wantErr) {
					t.Fatalf("plan error = %q, want %q", p.Error, tt.wantErr)
				}
				if err := k.Apply(context.Background(), camp, owner, tt.r); err == nil {
					t.Fatal("applied a refused block")
				}
				if len(f.updated)+len(f.deleted) > 0 || len(f.notes) != len(tt.notes) {
					t.Fatalf("a refused block wrote: updated %v deleted %v", f.updated, f.deleted)
				}
				return
			}
			if p.Error != "" {
				t.Fatalf("plan error %q", p.Error)
			}
			if !strings.Contains(p.Summary, tt.wantSummary) {
				t.Errorf("summary = %q, want %q", p.Summary, tt.wantSummary)
			}
			if tt.wantWarn != "" && !strings.Contains(strings.Join(p.Warnings, "|"), tt.wantWarn) {
				t.Errorf("warnings = %v, want %q", p.Warnings, tt.wantWarn)
			}
			if err := k.Apply(context.Background(), camp, owner, tt.r); err != nil {
				t.Fatal(err)
			}
			if made := len(f.notes) > len(tt.notes); made != tt.created {
				t.Errorf("created a note = %v, want %v", made, tt.created)
			}
			if strings.Join(f.updated, ",") != tt.updated || strings.Join(f.deleted, ",") != tt.deleted {
				t.Errorf("updated %v deleted %v, want %q %q", f.updated, f.deleted, tt.updated, tt.deleted)
			}
		})
	}
}

// Without the game night lookup wired, a same-titled create in the same
// place is refused like any other second copy.
func TestNoteKind_NoNightsRefusesASecondCopy(t *testing.T) {
	f := &fakeNotes{notes: entryOnly("")}
	k := NoteKind{Svc: f, Entities: fakeEntities{}}
	p := k.Plan(context.Background(), camp, owner, rec("note", ActionCreate, nightTitle, nil, "x"))
	if !strings.Contains(p.Error, "already have a note called") {
		t.Fatalf("plan = %+v", p)
	}
	if p := k.Plan(context.Background(), camp, owner, rec("note", ActionUpdate, nightTitle, map[string]any{"night": "2026-12-12"}, "x")); !strings.Contains(p.Error, "can't be named on this server") {
		t.Fatalf("plan error = %q", p.Error)
	}
}

// read_note's `night` picks the entry or its loose twin, which a title
// alone cannot.
func TestLookups_NoteByNight(t *testing.T) {
	l := &Lookups{Journal: fakeJournal{
		{ID: "entry", Title: nightTitle, AuthorID: "owner", Folder: "Game nights", Night: "Game night, 2026-12-12", NightDate: "2026-12-12", Audience: "private", Body: strp("<p>In the folder.</p>")},
		{ID: "twin", Title: nightTitle, AuthorID: "owner", Audience: "private", Body: strp("<p>Loose.</p>")},
		{ID: "theirs", Title: nightTitle, AuthorID: "mira", Author: "Mira", Folder: "Game nights", NightDate: "2026-12-12", Audience: "gm", Body: strp("<p>Mira's.</p>")},
	}}
	tests := []struct {
		name    string
		fields  map[string]any
		want    string
		notWant string
		wantErr string
	}{
		{"the entry by date, no title needed", map[string]any{"night": "2026-12-12"}, "In the folder.", "Loose.", ""},
		{"the twin by none", map[string]any{"name": nightTitle, "night": "none"}, "Loose.", "In the folder.", ""},
		{"a title alone says how to pick", map[string]any{"name": nightTitle}, "`night` (a game night's date, or none)", "", ""},
		{"a night with no entry", map[string]any{"night": "2026-12-19"}, "", "", "no game night entry for 2026-12-19"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ans := l.Answer(context.Background(), camp, owner, []Record{lookup("note", tt.fields)})
			got := ans[0]
			if tt.wantErr != "" {
				if !strings.Contains(got.Error, tt.wantErr) {
					t.Fatalf("error = %q, want %q", got.Error, tt.wantErr)
				}
				return
			}
			if got.Error != "" {
				t.Fatalf("error %q", got.Error)
			}
			if !strings.Contains(got.Text, tt.want) || (tt.notWant != "" && strings.Contains(got.Text, tt.notWant)) {
				t.Fatalf("answer:\n%s", got.Text)
			}
		})
	}
}
