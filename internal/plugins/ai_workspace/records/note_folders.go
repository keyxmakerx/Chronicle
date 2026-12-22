package records

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer/htmlconv"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// noFolderWords name the top of the Journal, which the Journal itself shows
// as "No folder".
var noFolderWords = map[string]bool{"none": true, "no folder": true, "top": true}

// folderArg reads a folder path the way my_notes writes it ("Game nights /
// Deep"). given is false when the key is absent; an empty path is the top.
func folderArg(r Record, key string) (path []string, given bool) {
	raw, ok := r.Fields[key]
	if !ok || raw == nil {
		return nil, false
	}
	s := strings.TrimSpace(r.Str(key))
	if s == "" || noFolderWords[strings.ToLower(s)] {
		return nil, true
	}
	for _, part := range strings.Split(s, "/") {
		if part = strings.TrimSpace(part); part != "" {
			path = append(path, part)
		}
	}
	return path, true
}

// samePath compares folder paths name by name, as titles are matched.
func samePath(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameName(a[i], b[i]) {
			return false
		}
	}
	return true
}

func splitPath(s string) []string {
	var out []string
	for _, part := range strings.Split(s, "/") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func pathWords(path []string) string {
	if len(path) == 0 {
		return "no folder"
	}
	return "the folder " + strings.Join(path, " / ")
}

// journalPlace names a place in the operator's Journal for a review row.
func journalPlace(path []string) string {
	if len(path) == 0 {
		return "your Journal"
	}
	return "your Journal folder " + strings.Join(path, " / ")
}

// ownJournal is the operator's own Journal: notes and folders. Shared-with-me
// rows are dropped, so nothing built on it can address them.
type ownJournal struct {
	notes   []notes.Note
	folders map[string]*notes.Note
	// seen is every folder the operator can open, theirs or shared with
	// them, so a note's path reads as the Journal shows it. Only folders
	// files into.
	seen map[string]*notes.Note
}

func (k NoteKind) journal(ctx context.Context, campaignID string, a Actor) (*ownJournal, error) {
	all, err := k.Svc.ListByUserAndCampaign(ctx, a.UserID, campaignID)
	if err != nil {
		return nil, badRequestf("could not read your notes")
	}
	j := &ownJournal{folders: map[string]*notes.Note{}, seen: map[string]*notes.Note{}}
	for i := range all {
		n := all[i]
		if n.IsFolder && n.CampaignID == campaignID {
			j.seen[n.ID] = &n
		}
		if !n.IsOwnedBy(a.UserID, campaignID) {
			continue
		}
		if n.IsFolder {
			j.folders[n.ID] = &n
		} else {
			j.notes = append(j.notes, n)
		}
	}
	return j, nil
}

// path is a note's folders from the top. A folder missing from the list
// ends the path, as the Journal adapter does.
func (j *ownJournal) path(parent *string) []string {
	var out []string
	seen := map[string]bool{}
	for p := parent; p != nil && !seen[*p]; {
		seen[*p] = true
		f, ok := j.seen[*p]
		if !ok {
			break
		}
		out = append([]string{f.Title}, out...)
		p = f.ParentID
	}
	return out
}

// inPath reports whether note n sits in the folder at path, comparing
// name parts so a folder whose own name holds a "/" matches as it is written.
func (j *ownJournal) inPath(n *notes.Note, path []string) bool {
	return samePath(splitPath(strings.Join(j.path(n.ParentID), "/")), path)
}

// resolve walks path from the top: the id of each folder that exists, and
// the names still to make below the deepest one found. A folder whose own
// name holds a "/" is matched by joining the parts back, and between two
// same-named folders the lower id wins, so a write never picks at random.
func (j *ownJournal) resolve(path []string) (parent *string, missing []string) {
	for i := 0; i < len(path); {
		var hit *notes.Note
		used := 0
		for end := len(path); end > i && hit == nil; end-- {
			name := strings.Join(path[i:end], "/")
			for _, f := range j.folders {
				sameParent := (parent == nil && f.ParentID == nil) || (parent != nil && f.ParentID != nil && *f.ParentID == *parent)
				if sameParent && sameName(strings.ReplaceAll(f.Title, " / ", "/"), name) && (hit == nil || f.ID < hit.ID) {
					hit = f
					used = end - i
				}
			}
		}
		if hit == nil {
			return parent, path[i:]
		}
		id := hit.ID
		parent = &id
		i += used
	}
	return parent, nil
}

// folderID returns the folder at path, making the missing ones as the
// operator's own private folders. "" is the top of the Journal.
func (k NoteKind) folderID(ctx context.Context, campaignID string, a Actor, j *ownJournal, path []string) (string, error) {
	parent, missing := j.resolve(path)
	for _, name := range missing {
		f, err := k.Svc.Create(ctx, campaignID, a.Viewer(), notes.CreateNoteRequest{Title: name, ParentID: parent, IsFolder: true, Content: []notes.Block{}})
		if err != nil {
			return "", err
		}
		id := f.ID
		j.folders[id] = &notes.Note{ID: id, CampaignID: campaignID, UserID: a.UserID, Title: name, IsFolder: true, ParentID: parent}
		j.seen[id] = j.folders[id]
		parent = &id
	}
	if parent == nil {
		return "", nil
	}
	return *parent, nil
}

// canAppend refuses a note whose text is kept only in one of the two stored
// forms, or in the old block list: adding to it would lose some of it.
func canAppend(stored *notes.Note) error {
	hasDoc := stored.Entry != nil && strings.TrimSpace(*stored.Entry) != ""
	if (hasDoc && stored.EntryHTML == nil) || (!hasDoc && len(stored.Content) > 0) {
		return badRequestf("this note's text is stored in an older form; open it in the Journal and save it once, then add to it")
	}
	return nil
}

// appended is a note's stored text with body added at the end. The stored
// document's nodes are kept as they are, so adding never rewrites what is
// already written.
func appended(stored *notes.Note, doc, html *string) (*string, *string, error) {
	if doc == nil || html == nil {
		return nil, nil, nil
	}
	if err := canAppend(stored); err != nil {
		return nil, nil, err
	}
	hasDoc := stored.Entry != nil && strings.TrimSpace(*stored.Entry) != ""
	oldHTML := ""
	if stored.EntryHTML != nil {
		oldHTML = *stored.EntryHTML
	}
	var oldDoc string
	switch {
	case hasDoc:
		oldDoc = *stored.Entry
	case strings.TrimSpace(oldHTML) != "":
		d, err := htmlconv.Convert(oldHTML)
		if err != nil {
			return nil, nil, err
		}
		oldDoc = d
	default:
		return doc, html, nil
	}
	// UseNumber keeps attribute numbers exactly as stored.
	var before, add map[string]any
	dec := json.NewDecoder(strings.NewReader(oldDoc))
	dec.UseNumber()
	if err := dec.Decode(&before); err != nil {
		return nil, nil, badRequestf("the note's stored text could not be read, so nothing was added")
	}
	if err := json.Unmarshal([]byte(*doc), &add); err != nil {
		return nil, nil, err
	}
	content, _ := before["content"].([]any)
	more, _ := add["content"].([]any)
	before["content"] = append(content, more...)
	if before["type"] == nil {
		before["type"] = "doc"
	}
	out, err := json.Marshal(before)
	if err != nil {
		return nil, nil, err
	}
	d, h := string(out), oldHTML+*html
	return &d, &h, nil
}
