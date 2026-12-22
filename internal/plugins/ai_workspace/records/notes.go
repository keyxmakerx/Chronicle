package records

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer/htmlconv"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// NotesAPI is the slice of notes.NoteService the note kind uses.
type NotesAPI interface {
	ListByUserAndCampaign(ctx context.Context, userID, campaignID string) ([]notes.Note, error)
	ListVisible(ctx context.Context, campaignID string, v permissions.Viewer, scope notes.ListScope) ([]notes.Note, error)
	GetByID(ctx context.Context, id string) (*notes.Note, error)
	Create(ctx context.Context, campaignID string, creator permissions.Viewer, req notes.CreateNoteRequest) (*notes.Note, error)
	Update(ctx context.Context, id string, editor permissions.Viewer, req notes.UpdateNoteRequest) (*notes.Note, error)
	Delete(ctx context.Context, id string) error
}

// NoteKind reaches the operator's OWN notes: Journal notes and jots on
// pages. A note someone else wrote is changed only when it is shared with
// the operator and the owner's switch for its writer's kind (co-DM or
// Scribe) is on, and then only its title and text: never removed, moved or
// reshared, and never a player's. Apply re-checks all of it on the stored
// note before every write.
type NoteKind struct {
	Svc      NotesAPI
	Entities EntityLookup
	// Access is the owner's switches for shared notes; nil keeps the AI to
	// the operator's own.
	Access NoteAccessAPI
	// Nights tells game night entries apart; nil leaves `night` unusable.
	Nights NoteNightsAPI
}

func (NoteKind) Name() string  { return "note" }
func (NoteKind) Label() string { return "Note" }
func (NoteKind) Doc() string {
	return "One of my own notes, matched by `name` (its title). Without `page` it is a Journal note, my game night entries among them; with `page: <page name>` it is my jot on that page. Notes other members shared with me can be read with a lookup; one a co-DM or Scribe wrote can be updated (title and text only) when the `notes` lookup says so, naming its writer with `by`. Chronicle makes my game night entry for each night itself, in my Game nights folder: to write in it, give `night: <date>` (YYYY-MM-DD) and the text goes into that entry, even on `action: create`; a create whose `name` matches an entry goes into it too, never beside it. When an entry and another note share a title, `night: <date>` picks the entry and `night: none` the other note. " +
		"`folder` is where a Journal note is, written as the `notes` lookup writes it (`Game nights`, `Game nights / Old`, or `none` for no folder): a new note goes there (missing folders are made), and when notes in different folders share a title it picks one; `pick: newest` or `pick: oldest` chooses between copies in one place. A second note with the same title in the same place is refused: change the first instead. " +
		"To add to a note, such as tonight's entry, use `add: end`: the body goes after its text and nothing already written changes. Without it, the body replaces the whole text. Optional on an update: `move_to: <folder>` (or `none`) refiles it, `archive: yes` or `no` puts it in or out of the Journal's Archive. " +
		"Optional `share`: `private` (default), `gm` or `party`; `rename_to`. The body is the note; write `@[Page Name]` or `@[Page Name|words]` in it to link a page.\n\n" +
		"```\n---\nkind: note\nname: Who poisoned the duke?\npage: Duke Varrin\n---\nThe cook had the means. Check the cellar key.\n```\n\n" +
		"```\n---\nkind: note\nname: Game night, Sat 5 Dec\nnight: 2026-12-05\nadd: end\n---\n**Orsen's deal:** the parcel was a bomb.\n```"
}

func (k NoteKind) pageID(ctx context.Context, campaignID string, r Record) (*string, error) {
	name := r.Str("page")
	if name == "" {
		return nil, nil
	}
	e, err := k.Entities.GetBySlug(ctx, campaignID, entities.Slugify(name))
	if err != nil || e == nil || e.CampaignID != campaignID {
		return nil, badRequestf("no page called %s", quote(name))
	}
	return &e.ID, nil
}

// NoteNightsAPI says which of the operator's notes are game night entries.
// Chronicle makes one entry per member per night, titled like "Game night,
// Sat 12 Dec", so a note block that reuses that title has to land in the
// entry instead of beside it.
type NoteNightsAPI interface {
	// NightEntries maps each of v's game night entry ids to its night's
	// date (YYYY-MM-DD), first making the entries that are due, as opening
	// the Journal does.
	NightEntries(ctx context.Context, campaignID string, v permissions.Viewer) (map[string]string, error)
}

// nightNone in `night` picks a same-titled note that is not a game night
// entry, the only way to address the loose twin of an entry.
const nightNone = "none"

// noteTarget is the note a block addresses: hit, the jot's page, and the
// night's date when hit is a game night entry.
type noteTarget struct {
	hit   *notes.Note
	page  *string
	night string
	// journal is the operator's own Journal the note was found in.
	journal *ownJournal
	// folder is where a new note goes; nil is the top.
	folder []string
}

func (k NoteKind) nightEntries(ctx context.Context, campaignID string, a Actor) (map[string]string, error) {
	if k.Nights == nil {
		return map[string]string{}, nil
	}
	m, err := k.Nights.NightEntries(ctx, campaignID, a.Viewer())
	if err != nil {
		return nil, apperror.NewBadRequest("could not read your game night entries")
	}
	return m, nil
}

// find matches by title and place (a jot's page, or the Journal), or by
// `night`: a date picks that night's game night entry, `none` the
// same-titled note that is not one.
func (k NoteKind) find(ctx context.Context, campaignID string, a Actor, r Record) (noteTarget, error) {
	var t noteTarget
	page, err := k.pageID(ctx, campaignID, r)
	if err != nil {
		return t, err
	}
	t.page = page
	j, err := k.journal(ctx, campaignID, a)
	if err != nil {
		return t, err
	}
	t.journal = j
	own := j.notes
	path, inFolder := folderArg(r, "folder")
	if page != nil && inFolder && len(path) > 0 {
		return t, badRequestf("a jot sits on its page, never in a folder; leave `folder` out")
	}
	if r.Action == ActionCreate {
		t.folder = path
	}
	var entries map[string]string
	if page == nil {
		if entries, err = k.nightEntries(ctx, campaignID, a); err != nil {
			return t, err
		}
	}
	night := strings.ToLower(strings.TrimSpace(r.Str("night")))
	switch {
	case night == "":
	case page != nil:
		return t, badRequestf("`night` names a Journal entry; leave out `page`")
	case k.Nights == nil:
		return t, badRequestf("game night entries can't be named on this server")
	case night == nightNone:
		if r.Name == "" {
			return t, badRequestf("`night: none` needs the note's `name`")
		}
		// Falls through to matching by title, folder and pick, with the
		// game night entries left out.
	default:
		if !isDate(night) {
			return t, badRequestf("night: %q is not a date like 2026-12-12, or none", r.Str("night"))
		}
		var cands []*notes.Note
		for i := range own {
			if entries[own[i].ID] == night && own[i].EntityID == nil {
				cands = append(cands, &own[i])
			}
		}
		if len(cands) > 1 && r.Name != "" {
			var named []*notes.Note
			for _, n := range cands {
				if sameName(n.Title, r.Name) {
					named = append(named, n)
				}
			}
			cands = named
		}
		switch len(cands) {
		case 0:
			return t, badRequestf("you have no game night entry for %s; the game nights lookup lists the nights", night)
		case 1:
			t.hit, t.night = cands[0], night
			return t, nil
		}
		return t, badRequestf("more than one game night entry is on %s; give the entry's title in `name`", night)
	}
	var same []*notes.Note
	for i := range own {
		n := &own[i]
		samePlace := (page == nil && n.EntityID == nil) || (page != nil && n.EntityID != nil && *n.EntityID == *page)
		if !samePlace || !sameName(n.Title, r.Name) || (night == nightNone && entries[n.ID] != "") {
			continue
		}
		// A create looks past its folder so a game night entry with the title
		// still takes the text; createTarget checks the folder itself.
		if page == nil && inFolder && r.Action != ActionCreate && !j.inPath(n, path) {
			continue
		}
		same = append(same, n)
	}
	if r.Action == ActionCreate {
		return k.createTarget(t, same, entries, r)
	}
	// `by` names someone else's note, so the operator's own matches don't count.
	if r.Str("by") != "" {
		return t, nil
	}
	switch len(same) {
	case 0:
		return t, nil
	case 1:
		t.hit, t.night = same[0], entries[same[0].ID]
		return t, nil
	}
	places := map[string]bool{}
	var list []string
	for _, n := range same {
		w := pathWords(j.path(n.ParentID))
		if !places[w] {
			places[w] = true
			list = append(list, w)
		}
	}
	if len(list) > 1 {
		return t, badRequestf("you have %d notes called %s, in %s; add `folder` to pick one", len(same), quote(r.Name), strings.Join(list, " and "))
	}
	if p := strings.ToLower(r.Str("pick")); p == "newest" || p == "oldest" {
		best := same[0]
		for _, n := range same[1:] {
			if (p == "oldest" && n.UpdatedAt.Before(best.UpdatedAt)) || (p == "newest" && n.UpdatedAt.After(best.UpdatedAt)) {
				best = n
			}
		}
		t.hit, t.night = best, entries[best.ID]
		return t, nil
	}
	for _, n := range same {
		if d := entries[n.ID]; d != "" {
			return t, badRequestf("you have more than one note called %s there; add `night: %s` for your game night entry, or `night: none` for the other one", quote(r.Name), d)
		}
	}
	return t, badRequestf("you have %d notes called %s in %s; add `pick: newest` or `pick: oldest`", len(same), quote(r.Name), list[0])
}

// createTarget is where a create lands: a game night entry with its title
// takes the text, else a note with that title in the new note's own place
// is the hit the review refuses.
func (k NoteKind) createTarget(t noteTarget, same []*notes.Note, entries map[string]string, r Record) (noteTarget, error) {
	var nights []*notes.Note
	for _, n := range same {
		if entries[n.ID] != "" {
			nights = append(nights, n)
		}
	}
	// Naming the entry's own folder tells it from a twin elsewhere.
	if _, inFolder := folderArg(r, "folder"); inFolder && len(nights) == 1 && t.journal.inPath(nights[0], t.folder) {
		t.hit, t.night = nights[0], entries[nights[0].ID]
		return t, nil
	}
	switch {
	case len(nights) == 1 && len(same) == 1:
		t.hit, t.night = nights[0], entries[nights[0].ID]
		return t, nil
	case len(nights) > 0:
		// The entry has a twin or another entry shares its title: say how to
		// name the one meant rather than guess.
		return t, badRequestf("you have more than one note called %s there; add `night: %s` for your game night entry, or `night: none` for the other one", quote(r.Name), entries[nights[0].ID])
	}
	for _, n := range same {
		if t.page != nil || t.journal.inPath(n, t.folder) {
			t.hit = n
			return t, nil
		}
	}
	return t, nil
}

// isDate reports whether s is a YYYY-MM-DD day.
func isDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// sharedHit is a note another member wrote and shared with the operator,
// matched for an update, with its writer.
type sharedHit struct {
	note   *notes.Note
	writer NoteWriter
}

// findShared matches a note someone else wrote by title, place and the
// optional `by` (the writer's name). Only notes the operator can view are
// candidates, through the notes' own visibility rule.
func (k NoteKind) findShared(ctx context.Context, campaignID string, a Actor, r Record, page *string) (*sharedHit, error) {
	if k.Access == nil {
		return nil, nil
	}
	all, err := k.Svc.ListVisible(ctx, campaignID, a.Viewer(), notes.ListScope{})
	if err != nil {
		return nil, apperror.NewBadRequest("could not read the notes shared with you")
	}
	by := r.Str("by")
	var hits []sharedHit
	for i := range all {
		n := &all[i]
		if n.IsOwnedBy(a.UserID, campaignID) || n.IsFolder || !n.CanView(a.Viewer(), campaignID) {
			continue
		}
		samePlace := (page == nil && n.EntityID == nil) || (page != nil && n.EntityID != nil && *n.EntityID == *page)
		if !samePlace || !sameName(n.Title, r.Name) {
			continue
		}
		w, err := k.Access.NoteWriter(ctx, campaignID, n.UserID)
		if err != nil {
			return nil, apperror.NewBadRequest("could not tell who wrote " + quote(r.Name))
		}
		if by != "" && !sameName(w.Name, by) {
			continue
		}
		hits = append(hits, sharedHit{note: n, writer: w})
	}
	switch len(hits) {
	case 0:
		return nil, nil
	case 1:
		return &hits[0], nil
	}
	return nil, badRequestf("more than one note called %s is shared with you there; add `by` with the writer's name", quote(r.Name))
}

// sharedPlan is the review row for changing a note someone else wrote.
func (k NoteKind) sharedPlan(ctx context.Context, campaignID string, r Record, h *sharedHit) Plan {
	who := firstNonEmpty(h.writer.Name, "another member")
	if r.Action == ActionDelete {
		return Plan{Error: "only " + who + " can remove " + quote(r.Name) + "; your AI can change its title and text at most"}
	}
	access, err := k.Access.NoteAccess(ctx, campaignID)
	if err != nil {
		return Plan{Error: "could not read which shared notes your AI may change"}
	}
	if !access.Allows(h.writer.Kind) {
		return Plan{Error: access.Refusal(h.writer.Kind)}
	}
	p := Plan{Summary: "changes a note " + who + " (" + h.writer.Kind + ") shared with you: its title and text only" + renameWords(r)}
	if r.Str("share") != "" {
		p.Warnings = append(p.Warnings, "`share` is left out: only "+who+" can change who sees it")
	}
	for _, key := range []string{"move_to", "archive"} {
		if r.Str(key) != "" {
			p.Warnings = append(p.Warnings, "`"+key+"` is left out: only "+who+" can file or archive it")
		}
	}
	if adds(r) {
		if err := canAppend(h.note); err != nil {
			return Plan{Error: planError(err)}
		}
		p.Summary = "adds to the end of a note " + who + " (" + h.writer.Kind + ") shared with you; its text so far stays as it is" + renameWords(r)
	}
	return p
}

func where(r Record) string {
	if p := r.Str("page"); p != "" {
		return "your jot on " + p
	}
	if path, _ := folderArg(r, "folder"); len(path) > 0 {
		return "your Journal folder " + strings.Join(path, " / ")
	}
	return "your Journal"
}

// ownOnly reports a block that names its place in the operator's own
// Journal (a folder or a night) without `by`: a miss there is a miss, never
// someone else's note.
func ownOnly(r Record) bool {
	_, inFolder := folderArg(r, "folder")
	return (inFolder || r.Str("night") != "") && r.Str("by") == ""
}

// noteOptions checks the options a note block takes beyond its text.
func noteOptions(r Record) string {
	if s := r.Str("share"); s != "" && s != "private" && s != "gm" && s != "party" {
		return "share must be private, gm or party"
	}
	if s := strings.ToLower(r.Str("add")); s != "" && s != "end" {
		return "add takes only `end`: the body goes after the note's text"
	}
	if s := strings.ToLower(r.Str("pick")); s != "" && s != "newest" && s != "oldest" {
		return "pick must be newest or oldest"
	}
	if _, ok := archiveArg(r); !ok {
		return "archive must be yes or no"
	}
	return ""
}

// archiveArg reads `archive`; nil when absent, ok false when unreadable.
func archiveArg(r Record) (*bool, bool) {
	switch strings.ToLower(r.Str("archive")) {
	case "":
		return nil, true
	case "yes", "true":
		v := true
		return &v, true
	case "no", "false":
		v := false
		return &v, true
	}
	return nil, false
}

// adds reports a block that adds its body after the note's text.
func adds(r Record) bool { return strings.EqualFold(r.Str("add"), "end") }

// makes is the review line for folders a write would make.
func makes(j *ownJournal, path []string) string {
	if _, missing := j.resolve(path); len(missing) > 0 {
		return "makes the folder " + strings.Join(path, " / ") + " in your Journal"
	}
	return ""
}

func (k NoteKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	night := strings.ToLower(strings.TrimSpace(r.Str("night")))
	if r.Name == "" && (night == "" || night == nightNone) {
		return Plan{Error: "a note needs a name (its title)"}
	}
	if msg := noteOptions(r); msg != "" {
		return Plan{Error: msg}
	}
	if night != "" && r.Str("by") != "" {
		return Plan{Error: "`night` names your own entry; leave out `by`"}
	}
	t, err := k.find(ctx, campaignID, a, r)
	if err != nil {
		return Plan{Error: planError(err)}
	}
	hit, page := t.hit, t.page
	switch r.Action {
	case ActionCreate:
		if night == nightNone {
			return Plan{Error: "`night: none` picks a note that already exists; leave it out to add a note"}
		}
		var p Plan
		switch {
		case t.night != "":
			// A twin of the night's entry helps nobody: the text goes in
			// the entry, which keeps its folder and its place on the night.
			p.Summary = "goes into your game night entry for " + t.night + " (" + quote(hit.Title) + "), not a second note" + entryChanges(r)
			if path, ok := folderArg(r, "folder"); ok && !t.journal.inPath(hit, path) {
				p.Warnings = append(p.Warnings, "`folder` is left out: the entry stays where it is")
			}
			switch {
			case adds(r):
				if err := canAppend(hit); err != nil {
					return Plan{Error: planError(err)}
				}
				p.Summary += "; adds to the end, its text so far stays as it is"
			case hasText(hit) && strings.TrimSpace(r.Body) != "":
				p.Warnings = append(p.Warnings, "That entry already has text; this replaces it. Add `add: end` to keep it and add after it")
			}
		case hit != nil:
			return Plan{Error: "you already have a note called " + quote(r.Name) + " in " + strings.TrimPrefix(where(r), "your ") + "; change that one with `action: update` (with `add: end` to add to its text) instead of making a second"}
		default:
			p.Summary = "in " + where(r) + newShareWords(r)
			if page == nil {
				if m := makes(t.journal, t.folder); m != "" {
					p.Summary += "; " + m
				}
			}
		}
		for _, key := range []string{"move_to", "archive"} {
			if r.Str(key) != "" {
				p.Warnings = append(p.Warnings, "`"+key+"` is left out: it changes a note that already exists")
			}
		}
		if adds(r) && t.night == "" {
			p.Warnings = append(p.Warnings, "`add` is left out: this is a new note")
		}
		return p
	case ActionUpdate:
		if (hit == nil && !ownOnly(r)) || r.Str("by") != "" {
			if sh, err := k.findShared(ctx, campaignID, a, r, page); err != nil {
				return Plan{Error: planError(err)}
			} else if sh != nil {
				return k.sharedPlan(ctx, campaignID, r, sh)
			}
		}
		if hit == nil || r.Str("by") != "" {
			return Plan{Error: "you have no note called " + quote(r.Name) + " in " + strings.TrimPrefix(where(r), "your ")}
		}
		return k.ownUpdatePlan(r, t)
	default:
		// `by` names someone else's note, so it never removes the operator's
		// own note with the same title.
		if (hit == nil && !ownOnly(r)) || r.Str("by") != "" {
			if sh, err := k.findShared(ctx, campaignID, a, r, page); err == nil && sh != nil {
				return k.sharedPlan(ctx, campaignID, r, sh)
			}
		}
		if hit == nil || r.Str("by") != "" {
			return Plan{Error: "you have no note called " + quote(r.Name) + " in " + strings.TrimPrefix(where(r), "your ")}
		}
		if t.night != "" {
			return Plan{Summary: "removes your game night entry for " + t.night + " (" + quote(hit.Title) + ")"}
		}
		if page != nil {
			return Plan{Summary: "removes it from " + where(r)}
		}
		return Plan{Summary: "removes it from " + journalPlace(t.journal.path(hit.ParentID))}
	}
}

// ownUpdatePlan is the review row for changing one of the operator's notes.
func (k NoteKind) ownUpdatePlan(r Record, t noteTarget) Plan {
	from := where(r)
	switch {
	case t.night != "":
		from = "your game night entry for " + t.night + " (" + quote(t.hit.Title) + ")"
	case t.page == nil:
		from = journalPlace(t.journal.path(t.hit.ParentID))
	}
	parts := []string{"changes it in " + from + entryChanges(r)}
	if t.night != "" {
		parts = []string{"changes " + from + entryChanges(r)}
	}
	if adds(r) {
		if err := canAppend(t.hit); err != nil {
			return Plan{Error: planError(err)}
		}
		parts = []string{"adds to the end of it in " + from + "; its text so far stays as it is" + entryChanges(r)}
	}
	var warnings []string
	if dest, ok := folderArg(r, "move_to"); ok {
		if t.page != nil {
			warnings = append(warnings, "`move_to` is left out: a jot stays on its page")
		} else {
			parts = append(parts, "moves it to "+pathWords(dest))
			if m := makes(t.journal, dest); m != "" {
				parts = append(parts, m)
			}
		}
	}
	if v, _ := archiveArg(r); v != nil {
		if *v {
			parts = append(parts, "puts it in the Archive")
		} else {
			parts = append(parts, "takes it out of the Archive")
		}
	}
	return Plan{Summary: strings.Join(parts, "; "), Warnings: warnings}
}

// entryChanges names what a change to a stored note does besides its text,
// so the review row says it.
func entryChanges(r Record) string {
	return renameWords(r) + shareWords(r)
}

func renameWords(r Record) string {
	if s := r.Str("rename_to"); s != "" {
		return "; renames it to " + quote(s)
	}
	return ""
}

func shareWords(r Record) string {
	if s := r.Str("share"); s != "" {
		return "; shares it as " + s
	}
	return ""
}

// newShareWords is shareWords for a new note, which is private already.
func newShareWords(r Record) string {
	if r.Str("share") == "private" {
		return ""
	}
	return shareWords(r)
}

// hasText reports whether a stored note has any words in it.
func hasText(n *notes.Note) bool {
	if n == nil || n.EntryHTML == nil {
		return false
	}
	body, _ := aiexport.RenderNoteText(notes.Note{EntryHTML: n.EntryHTML})
	return strings.TrimSpace(body) != ""
}

// entry converts the body to the editor's stored pair (ProseMirror JSON +
// sanitized HTML); the notes service sanitizes the HTML again on save.
func entry(body string, links *importer.PageLinks) (*string, *string, error) {
	h, err := bodyHTML(body, links)
	if err != nil || h == nil {
		return nil, nil, err
	}
	j, err := htmlconv.Convert(*h)
	if err != nil {
		return nil, nil, err
	}
	return &j, h, nil
}

func (k NoteKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	if p := k.Plan(ctx, campaignID, a, r); p.Error != "" {
		return apperror.NewBadRequest(p.Error)
	}
	t, err := k.find(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	hit, page := t.hit, t.page
	j, h, err := entry(r.Body, linksOf(r))
	if err != nil {
		return err
	}
	vis := notes.Visibility(r.Str("share"))
	if r.Action == ActionCreate && t.night == "" {
		req := notes.CreateNoteRequest{EntityID: page, Title: r.Name, Content: []notes.Block{}, Visibility: vis}
		if page == nil && len(t.folder) > 0 {
			id, err := k.folderID(ctx, campaignID, a, t.journal, t.folder)
			if err != nil {
				return err
			}
			req.ParentID = &id
		}
		n, err := k.Svc.Create(ctx, campaignID, a.Viewer(), req)
		if err != nil {
			return err
		}
		if j == nil {
			return nil
		}
		_, err = k.Svc.Update(ctx, n.ID, a.Viewer(), notes.UpdateNoteRequest{Entry: j, EntryHTML: h})
		return err
	}
	if r.Action == ActionUpdate && ((hit == nil && !ownOnly(r)) || r.Str("by") != "") {
		return k.applyShared(ctx, campaignID, a, r, page, j, h)
	}
	// Re-read the stored note: ownership is checked on what is saved, not
	// on the list it came from.
	if hit == nil {
		return apperror.NewBadRequest("it changed while you were reviewing; check it again")
	}
	stored, err := k.Svc.GetByID(ctx, hit.ID)
	if err != nil || !stored.IsOwnedBy(a.UserID, campaignID) {
		return apperror.NewBadRequest("that note is not yours")
	}
	if r.Action == ActionDelete {
		return k.Svc.Delete(ctx, stored.ID)
	}
	if adds(r) {
		if j, h, err = appended(stored, j, h); err != nil {
			return err
		}
	}
	req := notes.UpdateNoteRequest{Entry: j, EntryHTML: h}
	if s := r.Str("rename_to"); s != "" {
		req.Title = &s
	}
	if vis != "" {
		req.Visibility = &vis
	}
	// Filing and archiving change a note that already exists, never a create
	// that landed in a night's entry.
	if r.Action == ActionUpdate {
		if dest, ok := folderArg(r, "move_to"); ok && page == nil {
			id, err := k.folderID(ctx, campaignID, a, t.journal, dest)
			if err != nil {
				return err
			}
			req.ParentID = &id
		}
		req.Archived, _ = archiveArg(r)
	}
	_, err = k.Svc.Update(ctx, stored.ID, a.Viewer(), req)
	return err
}

// applyShared changes the title and text of a note someone else wrote,
// after checking again on the stored note that the operator can view it,
// that its writer's switch is still on, and that nobody is editing it.
func (k NoteKind) applyShared(ctx context.Context, campaignID string, a Actor, r Record, page *string, j, h *string) error {
	sh, err := k.findShared(ctx, campaignID, a, r, page)
	if err != nil {
		return err
	}
	if sh == nil {
		return apperror.NewBadRequest("it changed while you were reviewing; check it again")
	}
	stored, err := k.Svc.GetByID(ctx, sh.note.ID)
	if err != nil || stored.CampaignID != campaignID || stored.IsFolder ||
		stored.IsOwnedBy(a.UserID, campaignID) || !stored.CanView(a.Viewer(), campaignID) {
		return apperror.NewBadRequest("that note is no longer shared with you")
	}
	w, err := k.Access.NoteWriter(ctx, campaignID, stored.UserID)
	if err != nil {
		return apperror.NewBadRequest("could not tell who wrote " + quote(r.Name))
	}
	access, err := k.Access.NoteAccess(ctx, campaignID)
	if err != nil {
		return apperror.NewBadRequest("could not read which shared notes your AI may change")
	}
	if !access.Allows(w.Kind) {
		return apperror.NewBadRequest(access.Refusal(w.Kind))
	}
	if stored.IsLocked() && !stored.IsLockedByUser(a.UserID) {
		return apperror.NewBadRequest(firstNonEmpty(w.Name, "Its writer") + " is editing " + quote(r.Name) + " right now; paste it again later")
	}
	if adds(r) {
		if j, h, err = appended(stored, j, h); err != nil {
			return err
		}
	}
	// Title and text only, as when someone the note is shared with edits it
	// in the Journal.
	req := notes.UpdateNoteRequest{Entry: j, EntryHTML: h}
	if s := r.Str("rename_to"); s != "" {
		req.Title = &s
	}
	_, err = k.Svc.Update(ctx, stored.ID, a.Viewer(), req)
	return err
}

// Export is empty: the Notes category of the export already lists the
// operator's own notes.
func (NoteKind) Export(context.Context, string, Actor) (string, error) { return "", nil }

// bodyText is the engine's aiplug.Text: bodies rendered with the paste's
// @[Page] links, GM-only markers refused.
type bodyText struct{ links *importer.PageLinks }

// BodyText is the Text a record applied from a paste carries; links may be
// nil, which leaves @[Page] mentions as written.
func BodyText(links *importer.PageLinks) aiplug.Text { return bodyText{links: links} }

func (t bodyText) HTML(body string) (*string, error) { return bodyHTML(body, t.links) }

// bodyHTML renders markdown as sanitized HTML with the paste's links; nil
// for an empty body. A GM-only marker is refused, never stored.
func bodyHTML(body string, links *importer.PageLinks) (*string, error) {
	if strings.TrimSpace(body) == "" {
		return nil, nil
	}
	var opts []importer.RenderOption
	if links != nil {
		opts = append(opts, importer.WithPageLinks(links))
	}
	h, err := importer.MarkdownToHTML(body, opts...)
	if errors.Is(err, importer.ErrSecretNotInText) {
		return nil, apperror.NewBadRequest(importer.SecretNotInTextReason)
	}
	if err != nil {
		return nil, err
	}
	return &h, nil
}

func (t bodyText) Entry(body string) (*string, *string, error) { return entry(body, t.links) }

// linksOf is the paste's link resolver behind a record's Text, if any.
func linksOf(r Record) *importer.PageLinks {
	if t, ok := r.Text.(bodyText); ok {
		return t.links
	}
	return nil
}
