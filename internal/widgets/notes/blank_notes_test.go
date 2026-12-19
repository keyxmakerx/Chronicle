package notes

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

type fakeAttachments struct {
	AttachmentRepository
	forNote map[string][]NoteAttachment
}

func (f fakeAttachments) ListByNote(_ context.Context, id string) ([]NoteAttachment, error) {
	return f.forNote[id], nil
}

func TestDeleteIfBlank(t *testing.T) {
	const title = "Game night, Sat 10 Oct"
	locked, now := "u1", time.Now()
	tests := []struct {
		name     string
		note     func(*Note)
		versions []NoteVersion
		atts     []NoteAttachment
		missing  bool
		want     bool
	}{
		{"nothing was ever written", func(n *Note) {}, nil, nil, false, true},
		{"whitespace only", func(n *Note) { n.EntryHTML = strPtr("  \n ") }, nil, nil, false, true},
		{"it is already gone", func(n *Note) {}, nil, nil, true, true},
		{"it has text", func(n *Note) { n.EntryHTML = strPtr("<p>We met Maudry.</p>") }, nil, nil, false, false},
		{"it has a picture or a link and no words", func(n *Note) { n.EntryHTML = strPtr(`<img src="/x.png">`) }, nil, nil, false, false},
		{"it has editor state", func(n *Note) { n.Entry = strPtr(`{"type":"doc"}`) }, nil, nil, false, false},
		{"it has legacy blocks", func(n *Note) { n.Content = []Block{{Type: "text"}} }, nil, nil, false, false},
		{"a saved edit left a version", func(n *Note) {}, []NoteVersion{{ID: "v1"}}, nil, false, false},
		{"it has an attachment", func(n *Note) {}, nil, []NoteAttachment{{ID: "a1"}}, false, false},
		{"its writer renamed it", func(n *Note) { n.Title = "Plans" }, nil, nil, false, false},
		{"someone has it open", func(n *Note) { n.LockedBy, n.LockedAt = &locked, &now }, nil, nil, false, false},
		{"it is a folder", func(n *Note) { n.IsFolder = true }, nil, nil, false, false},
		{"its writer shared it", func(n *Note) { n.Visibility = VisibilityGM }, nil, nil, false, false},
		{"its writer pinned it", func(n *Note) { n.Pinned = true }, nil, nil, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			note := &Note{ID: "n1", CampaignID: "c1", UserID: "u1", Title: title, Content: []Block{}, Visibility: VisibilityPrivate, UpdatedAt: now}
			tt.note(note)
			var deleted []string
			repo := &mockNoteRepo{
				findByIDFn: func(_ context.Context, id string) (*Note, error) {
					if tt.missing {
						return nil, apperror.NewNotFound("note not found")
					}
					return note, nil
				},
				listVersionsFn: func(context.Context, string, int) ([]NoteVersion, error) { return tt.versions, nil },
				deleteIfUnchangedFn: func(_ context.Context, id string, at time.Time) (bool, error) {
					if !at.Equal(now) {
						t.Errorf("delete guarded on %v, want the read's updated_at %v", at, now)
					}
					deleted = append(deleted, id)
					return true, nil
				},
			}
			svc := NewNoteServiceWithAttachments(repo, fakeAttachments{forNote: map[string][]NoteAttachment{"n1": tt.atts}})
			got, err := svc.DeleteIfBlank(context.Background(), "n1", title)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("gone = %v, want %v", got, tt.want)
			}
			if wantDeleted := tt.want && !tt.missing; wantDeleted != (len(deleted) == 1) {
				t.Errorf("deleted = %v, want a delete = %v", deleted, wantDeleted)
			}
		})
	}
}

// A save that lands between the checks and the delete wins: the guarded
// delete removes nothing and the note is reported as kept.
func TestDeleteIfBlankLosesToALateSave(t *testing.T) {
	const title = "Game night, Sat 10 Oct"
	note := &Note{ID: "n1", CampaignID: "c1", UserID: "u1", Title: title, Content: []Block{}, Visibility: VisibilityPrivate}
	repo := &mockNoteRepo{
		findByIDFn:          func(context.Context, string) (*Note, error) { return note, nil },
		deleteIfUnchangedFn: func(context.Context, string, time.Time) (bool, error) { return false, nil },
	}
	got, err := NewNoteService(repo).DeleteIfBlank(context.Background(), "n1", title)
	if err != nil || got {
		t.Fatalf("gone = %v, err = %v; want kept", got, err)
	}
}

func TestRetitleIfEquals(t *testing.T) {
	tests := []struct {
		name, title, from, to, want string
		saved                       bool
	}{
		{"the title is still the auto one", "Game night, Sat 10 Oct", "Game night, Sat 10 Oct", "Game night, Sat 17 Oct", "Game night, Sat 17 Oct", true},
		{"the writer changed it", "Plans", "Game night, Sat 10 Oct", "Game night, Sat 17 Oct", "Plans", false},
		{"run twice", "Game night, Sat 17 Oct", "Game night, Sat 10 Oct", "Game night, Sat 17 Oct", "Game night, Sat 17 Oct", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			note := &Note{ID: "n1", UserID: "u1", Title: tt.title}
			saved := false
			repo := &mockNoteRepo{
				findByIDFn: func(context.Context, string) (*Note, error) { return note, nil },
				updateFn:   func(_ context.Context, n *Note) error { saved = true; return nil },
				listVersionsFn: func(context.Context, string, int) ([]NoteVersion, error) {
					t.Error("a retitle by the system must not read or write versions")
					return nil, nil
				},
			}
			svc := NewNoteService(repo)
			if err := svc.RetitleIfEquals(context.Background(), "n1", tt.from, tt.to); err != nil {
				t.Fatal(err)
			}
			if note.Title != tt.want || saved != tt.saved {
				t.Errorf("title = %q (saved %v), want %q (saved %v)", note.Title, saved, tt.want, tt.saved)
			}
			if note.LastEditedBy != nil {
				t.Errorf("last editor = %v: a retitle is not an edit by a person", *note.LastEditedBy)
			}
		})
	}
}
