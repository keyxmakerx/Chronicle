package records

import (
	"context"
	"errors"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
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
}

func (NoteKind) Name() string  { return "note" }
func (NoteKind) Label() string { return "Note" }
func (NoteKind) Doc() string {
	return "One of my own notes, matched by `name` (its title). Without `page` it is a Journal note, my game night entries among them; with `page: <page name>` it is my jot on that page. " +
		"`folder` is where a Journal note is, written as the `notes` lookup writes it (`Game nights`, `Game nights / Old`, or `none` for no folder): a new note goes there (missing folders are made), and when two notes share a title it picks one. " +
		"To add to a note, such as tonight's game night entry, use `action: update` with `add: end`: the body goes after its text and nothing already written changes. Without `add`, an update replaces the whole text. " +
		"A second note with the same title in the same place is refused; update the first instead. When two copies already sit in one place, `pick: newest` or `pick: oldest` chooses. " +
		"Optional on an update: `move_to: <folder>` (or `none`) refiles it, `archive: yes` or `no` puts it in or out of the Journal's Archive. " +
		"Notes other members shared with me can be read with a lookup; one a co-DM or Scribe wrote can be updated (title and text only) when the `notes` lookup says so, naming its writer with `by`. Optional `share`: `private` (default), `gm` or `party`; `rename_to`. The body is the note; write `@[Page Name]` or `@[Page Name|words]` in it to link a page.\n\n" +
		"```\n---\nkind: note\naction: update\nname: Game night, Sat 5 Dec\nfolder: Game nights\nadd: end\n---\n**Orsen's deal:** the parcel was a bomb.\n```"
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

// noteTarget is what a note block addresses: the matched note (nil when
// none), its page for a jot, and the operator's Journal it was found in.
type noteTarget struct {
	hit     *notes.Note
	page    *string
	journal *ownJournal
	// folder is where a new note goes; nil path is the top.
	folder []string
}

// find matches by title and place: a jot's page, or a Journal folder. A new
// note is checked against its own folder only; a change looks everywhere
// unless `folder` narrows it, and refuses to guess between two matches.
func (k NoteKind) find(ctx context.Context, campaignID string, a Actor, r Record) (noteTarget, error) {
	var t noteTarget
	page, err := k.pageID(ctx, campaignID, r)
	if err != nil {
		return t, err
	}
	t.page = page
	path, given := folderArg(r, "folder")
	if page != nil && given && len(path) > 0 {
		return t, badRequestf("a jot sits on its page, never in a folder; leave `folder` out")
	}
	if r.Action == ActionCreate {
		given = true
		t.folder = path
	}
	j, err := k.journal(ctx, campaignID, a)
	if err != nil {
		return t, err
	}
	t.journal = j
	var hits []*notes.Note
	for i := range j.notes {
		n := &j.notes[i]
		samePlace := (page == nil && n.EntityID == nil) || (page != nil && n.EntityID != nil && *n.EntityID == *page)
		if !samePlace || !sameName(n.Title, r.Name) {
			continue
		}
		if page == nil && given && !samePath(j.path(n.ParentID), path) {
			continue
		}
		hits = append(hits, n)
	}
	// `by` names someone else's note, so the operator's own matches don't count.
	if r.Str("by") != "" && r.Action != ActionCreate {
		return t, nil
	}
	if len(hits) <= 1 || r.Action == ActionCreate {
		if len(hits) > 0 {
			t.hit = hits[0]
		}
		return t, nil
	}
	places := map[string]bool{}
	var list []string
	for _, h := range hits {
		w := pathWords(j.path(h.ParentID))
		if !places[w] {
			places[w] = true
			list = append(list, w)
		}
	}
	if len(list) > 1 {
		return t, badRequestf("you have %d notes called %s, in %s; add `folder` to pick one", len(hits), quote(r.Name), strings.Join(list, " and "))
	}
	switch strings.ToLower(r.Str("pick")) {
	case "newest", "oldest":
		oldest := strings.EqualFold(r.Str("pick"), "oldest")
		best := hits[0]
		for _, h := range hits[1:] {
			if (oldest && h.UpdatedAt.Before(best.UpdatedAt)) || (!oldest && h.UpdatedAt.After(best.UpdatedAt)) {
				best = h
			}
		}
		t.hit = best
		return t, nil
	}
	return t, badRequestf("you have %d notes called %s in %s; add `pick: newest` or `pick: oldest`", len(hits), quote(r.Name), list[0])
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
	p := Plan{Summary: "changes a note " + who + " (" + h.writer.Kind + ") shared with you: its title and text only"}
	if r.Str("share") != "" {
		p.Warnings = append(p.Warnings, "`share` is left out: only "+who+" can change who sees it")
	}
	for _, key := range []string{"move_to", "archive"} {
		if r.Str(key) != "" {
			p.Warnings = append(p.Warnings, "`"+key+"` is left out: only "+who+" can file or archive it")
		}
	}
	if strings.EqualFold(r.Str("add"), "end") {
		p.Summary = "adds to the end of a note " + who + " (" + h.writer.Kind + ") shared with you; its text so far stays as it is"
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

// ownOnly reports a block that names one of the operator's own folders
// without `by`: a miss there is a miss, never someone else's note.
func ownOnly(r Record) bool {
	_, given := folderArg(r, "folder")
	return given && r.Str("by") == ""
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

// makes is the review line for folders a write would make.
func makes(j *ownJournal, path []string) string {
	if _, missing := j.resolve(path); len(missing) > 0 {
		return "makes the folder " + strings.Join(path, " / ") + " in your Journal"
	}
	return ""
}

func (k NoteKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	if r.Name == "" {
		return Plan{Error: "a note needs a name (its title)"}
	}
	if msg := noteOptions(r); msg != "" {
		return Plan{Error: msg}
	}
	t, err := k.find(ctx, campaignID, a, r)
	if err != nil {
		return Plan{Error: planError(err)}
	}
	switch r.Action {
	case ActionCreate:
		if t.hit != nil {
			return Plan{Error: "you already have a note called " + quote(r.Name) + " in " + strings.TrimPrefix(where(r), "your ") + "; change that one with `action: update` (with `add: end` to add to its text) instead of making a second"}
		}
		p := Plan{Summary: "in " + where(r)}
		if t.page == nil {
			if m := makes(t.journal, t.folder); m != "" {
				p.Summary += "; " + m
			}
		}
		for _, key := range []string{"add", "move_to", "archive"} {
			if r.Str(key) != "" {
				p.Warnings = append(p.Warnings, "`"+key+"` is left out: it changes a note that already exists")
			}
		}
		return p
	case ActionUpdate:
		if (t.hit == nil && !ownOnly(r)) || r.Str("by") != "" {
			if sh, err := k.findShared(ctx, campaignID, a, r, t.page); err != nil {
				return Plan{Error: planError(err)}
			} else if sh != nil {
				return k.sharedPlan(ctx, campaignID, r, sh)
			}
		}
		if t.hit == nil || r.Str("by") != "" {
			return Plan{Error: "you have no note called " + quote(r.Name) + " in " + strings.TrimPrefix(where(r), "your ")}
		}
		return k.ownUpdatePlan(r, t)
	default:
		// `by` names someone else's note, so it never removes the operator's
		// own note with the same title.
		if t.hit == nil || r.Str("by") != "" {
			if sh, err := k.findShared(ctx, campaignID, a, r, t.page); !ownOnly(r) && err == nil && sh != nil {
				return k.sharedPlan(ctx, campaignID, r, sh)
			}
			return Plan{Error: "you have no note called " + quote(r.Name) + " in " + strings.TrimPrefix(where(r), "your ")}
		}
		return Plan{Summary: "removes it from " + pathWords(t.journal.path(t.hit.ParentID)) + " in your Journal"}
	}
}

// ownUpdatePlan is the review row for changing one of the operator's notes.
func (k NoteKind) ownUpdatePlan(r Record, t noteTarget) Plan {
	from := where(r)
	if t.page == nil {
		from = "your Journal, " + pathWords(t.journal.path(t.hit.ParentID))
	}
	parts := []string{"changes it in " + from}
	if strings.EqualFold(r.Str("add"), "end") {
		parts = []string{"adds to the end of it in " + from + "; its text so far stays as it is"}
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
	j, h, err := entry(r.Body, linksOf(r))
	if err != nil {
		return err
	}
	vis := notes.Visibility(r.Str("share"))
	if r.Action == ActionCreate {
		req := notes.CreateNoteRequest{EntityID: t.page, Title: r.Name, Content: []notes.Block{}, Visibility: vis}
		if t.page == nil && len(t.folder) > 0 {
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
	if r.Action == ActionUpdate && ((t.hit == nil && !ownOnly(r)) || r.Str("by") != "") {
		return k.applyShared(ctx, campaignID, a, r, t.page, j, h)
	}
	// Re-read the stored note: ownership is checked on what is saved, not
	// on the list it came from.
	if t.hit == nil {
		return apperror.NewBadRequest("it changed while you were reviewing; check it again")
	}
	stored, err := k.Svc.GetByID(ctx, t.hit.ID)
	if err != nil || !stored.IsOwnedBy(a.UserID, campaignID) {
		return apperror.NewBadRequest("that note is not yours")
	}
	if r.Action == ActionDelete {
		return k.Svc.Delete(ctx, stored.ID)
	}
	if strings.EqualFold(r.Str("add"), "end") {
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
	if dest, ok := folderArg(r, "move_to"); ok && t.page == nil {
		id, err := k.folderID(ctx, campaignID, a, t.journal, dest)
		if err != nil {
			return err
		}
		req.ParentID = &id
	}
	req.Archived, _ = archiveArg(r)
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
	if strings.EqualFold(r.Str("add"), "end") {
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
