package notes

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// isUntouched reports whether nobody ever wrote in n: no text, links or
// pictures in any body form. An editor that opened the note and saved it
// leaves a version behind, which the caller checks separately.
func isUntouched(n *Note) bool {
	if n.IsFolder || len(n.Content) > 0 {
		return false
	}
	return strings.TrimSpace(deref(n.Entry)) == "" && strings.TrimSpace(deref(n.EntryHTML)) == ""
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *noteService) RetitleIfEquals(ctx context.Context, id, oldTitle, newTitle string) error {
	note, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	newTitle = strings.TrimSpace(newTitle)
	if note.Title != oldTitle || newTitle == "" || len(newTitle) > 200 || newTitle == oldTitle {
		return nil
	}
	before := audienceOf(note)
	note.Title = newTitle
	// LastEditedBy stays: this is the system keeping a date current, not an
	// edit by a person, and a version would read as one.
	if err := s.repo.Update(ctx, note); err != nil {
		return err
	}
	s.publish("updated", note, before.union(audienceOf(note)))
	return nil
}

func (s *noteService) DeleteIfBlank(ctx context.Context, id, title string) (bool, error) {
	note, err := s.repo.FindByID(ctx, id)
	if err != nil {
		if isMissing(err) {
			return true, nil
		}
		return false, err
	}
	// A note its writer shared or pinned was looked after, even with no words.
	if note.Title != title || !isUntouched(note) || note.IsLocked() ||
		note.Visibility != VisibilityPrivate || note.Pinned {
		return false, nil
	}
	versions, err := s.repo.ListVersions(ctx, id, 1)
	if err != nil {
		return false, err
	}
	if len(versions) > 0 {
		return false, nil
	}
	if s.attRepo != nil {
		atts, err := s.attRepo.ListByNote(ctx, id)
		if err != nil {
			return false, err
		}
		if len(atts) > 0 {
			return false, nil
		}
	}
	// The delete itself re-checks that nothing was saved since the read, so
	// someone typing into the entry right now keeps it.
	gone, err := s.repo.DeleteIfUnchanged(ctx, id, note.UpdatedAt)
	if err != nil || !gone {
		return false, err
	}
	s.publish("deleted", note, audienceOf(note))
	return true, nil
}

// isMissing reports whether err says the note does not exist.
func isMissing(err error) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code == http.StatusNotFound
}
