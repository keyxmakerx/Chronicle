package sessions

// The logbook's margin: the logs of many nights read together. Filtering is
// assembleItems', the same as one night's page, so the two can't disagree.

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// NightKey names one night of a game night.
type NightKey struct {
	SessionID, Date string
}

// maxMarginMentionChecks bounds the pages one margin read asks about. Lines
// naming pages beyond it keep the names as plain words.
const maxMarginMentionChecks = 2000

func anys(ids []string) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

func (s *nightEntryService) Margins(ctx context.Context, campaignID string, v permissions.Viewer, nights []NightKey) (map[NightKey][]NightItem, error) {
	want := map[NightKey]bool{}
	var ids []string
	seen := map[string]bool{}
	for _, n := range nights {
		if n.Date == "" {
			continue // a night with no date has no log
		}
		want[n] = true
		if !seen[n.SessionID] {
			seen[n.SessionID] = true
			ids = append(ids, n.SessionID)
		}
	}
	out := map[NightKey][]NightItem{}
	if len(ids) == 0 {
		return out, nil
	}
	allEntries, err := s.entries.ListEntriesOfSessions(ctx, ids)
	if err != nil {
		return nil, err
	}
	var allNotes []NightNoteRow
	var allLines []NightLineRow
	if s.lines != nil {
		if allNotes, err = s.lines.ListNotesOfSessions(ctx, ids); err != nil {
			return nil, err
		}
		if allLines, err = s.lines.ListLinesOfSessions(ctx, ids); err != nil {
			return nil, err
		}
	}

	entries := map[NightKey][]noteOwner{}
	added := map[NightKey][]noteOwner{}
	lines := map[NightKey][]NightLineRow{}
	var noteIDs []string
	var listed []NightLineRow
	for _, r := range allEntries {
		if k := (NightKey{r.SessionID, r.Date}); want[k] {
			entries[k] = append(entries[k], noteOwner{r.NoteID, r.UserID})
			noteIDs = append(noteIDs, r.NoteID)
		}
	}
	for _, r := range allNotes {
		if k := (NightKey{r.SessionID, r.Date}); want[k] {
			added[k] = append(added[k], noteOwner{r.NoteID, r.UserID})
			noteIDs = append(noteIDs, r.NoteID)
		}
	}
	for _, l := range allLines {
		if k := (NightKey{l.SessionID, l.Date}); want[k] {
			lines[k] = append(lines[k], l)
			listed = append(listed, l)
		}
	}

	readable := map[string]NightNote{}
	if len(noteIDs) > 0 {
		list, err := s.journal.ReadableEntries(ctx, campaignID, v, noteIDs)
		if err != nil {
			return nil, err
		}
		for _, n := range list {
			readable[n.ID] = n
		}
	}
	visible, err := s.visibleMentions(ctx, campaignID, v, listed, maxMarginMentionChecks)
	if err != nil {
		return nil, err
	}
	heroes, err := s.heroNames(ctx, campaignID, v, listed, maxMarginMentionChecks)
	if err != nil {
		return nil, err
	}
	// A note is on a night only while the member it was recorded for owns it.
	pick := func(recorded []noteOwner) []NightNote {
		var list []NightNote
		for _, r := range recorded {
			if n, ok := readable[r.noteID]; ok && n.AuthorID == r.userID {
				list = append(list, n)
			}
		}
		return list
	}
	for k := range want {
		items := s.assembleItems(campaignID, v, pick(entries[k]), pick(added[k]), lines[k], visible, heroes)
		if len(items) > 0 {
			out[k] = items
		}
	}
	return out, nil
}
