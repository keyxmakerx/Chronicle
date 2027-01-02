// hero_log.go is the hero's log under the pack: one list, newest first and
// grouped by game night, of what happened to the hero and what their player
// wrote. The facts (an item gained or given, something crafted) are read from
// the move history, never copied. A written line is stored once: on a game
// night (the night's own row, carrying the hero) when there is a night to
// write on, else in the armory's table.
package armory

import (
	"context"
	"database/sql"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

const (
	// logFactLimit is how many recent moves the log reads, and logNoteLimit
	// how many written lines.
	logFactLimit = 60
	logNoteLimit = 60
	// maxLogNote is the longest line a player can write.
	maxLogNote = 500
)

// Night is a game night as the log groups by it. Date is YYYY-MM-DD.
type Night struct {
	ID, Name, Date string
}

// NightLister names a campaign's game nights. It keeps the armory from
// importing the sessions plugin.
type NightLister interface {
	Nights(ctx context.Context, campaignID string) ([]Night, error)
}

// HeroNight is the game night a line written now would go on.
type HeroNight struct {
	Name, Date string
	// On is whether the night is going on now.
	On bool
}

// NightLine is a game night's line shown in a hero's log, already filtered to
// what the viewer may read.
type NightLine struct {
	ID, AuthorID           string
	NightID, Night, Date   string
	HTML, Audience, ItemID string
	// Own marks a line written about this hero, not one that only names them.
	Own bool
	At  time.Time
}

// NightDraft is a line to put on the night.
type NightDraft struct {
	CharacterID, ItemID, Body, Audience string
}

// HeroNightLog is the game nights' log as a hero's log reads and writes it. It
// keeps the armory from importing the sessions plugin, which owns the lines
// and decides who reads each one.
type HeroNightLog interface {
	// WriteNight is nil when no night has begun or game nights are off.
	WriteNight(ctx context.Context, campaignID string, a Actor) (*HeroNight, error)
	AddLine(ctx context.Context, campaignID string, a Actor, d NightDraft) error
	// Lines returns lines written about the hero and lines that link them or
	// say one of names, newest first.
	Lines(ctx context.Context, campaignID string, a Actor, characterID string, names []string, limit int) ([]NightLine, error)
	// RemoveLine deletes the viewer's own line about the hero, from the night too.
	RemoveLine(ctx context.Context, campaignID string, a Actor, characterID, lineID string) error
}

// HeroWrite is what the log's box says about where a line will go.
type HeroWrite struct {
	// First is the hero's first name, as the box and its helper say it.
	First string
	// Named is the name the helper says other lines are picked up by.
	Named string
	// Night is nil when a line stays in this log.
	Night *HeroNight
}

// LogNote is one written line.
type LogNote struct {
	ID           int64
	CharacterID  string
	AuthorID     string
	Body         string
	ItemID       string
	DirectorOnly bool
	CreatedAt    time.Time
}

// HeroLogStore keeps the written lines.
type HeroLogStore interface {
	List(ctx context.Context, campaignID, characterID string, limit int) ([]LogNote, error)
	Add(ctx context.Context, n LogNote, campaignID string) error
	// Delete removes a line of this character; it reports whether one went.
	Delete(ctx context.Context, campaignID, characterID string, id int64) (LogNote, bool, error)
}

// LogNoteInput is a line to write. ItemID, when set, must be something the
// hero carries.
type LogNoteInput struct {
	Body         string
	ItemID       string
	DirectorOnly bool
	// Audience is "party", "gm" or "me" when the line goes on a game night,
	// and empty when it stays in this log.
	Audience string
}

// LogEntry is one line of the log as drawn. A fact is a sentence with the
// item's name set apart (Before, Bold, After); a note carries its words in
// Before alone.
type LogEntry struct {
	Note   bool
	NoteID string
	// HTML is a night line's sanitised text, drawn in place of Before.
	HTML   string
	Writer string
	// Audience is "gm" or "me" for a night line not everyone reads, and Mine
	// says the viewer wrote it.
	Audience string
	Mine     bool
	// Night pins the entry to the night its line is on; without it the entry
	// goes by the day it happened.
	Night        *Night
	Before       string
	Bold         string
	After        string
	About        string
	DirectorOnly bool
	CanDelete    bool
	At           time.Time
}

// LogNight is a run of entries under one game night.
type LogNight struct {
	// Name is "" for lines no game night had started for yet.
	Name    string
	Tonight bool
	Entries []LogEntry
}

// splitBold sets the item's name apart inside its sentence.
func splitBold(sentence, name string) (before, bold, after string) {
	if name == "" {
		return sentence, "", ""
	}
	i := strings.Index(sentence, name)
	if i < 0 {
		return sentence, "", ""
	}
	return sentence[:i], name, sentence[i+len(name):]
}

// groupLog puts entries (newest first) under the latest game night that had
// begun on or before each one. A line written between nights belongs to the
// night before it; one from before the first night, or with no nights at all,
// has no night. Groups run newest night first.
func groupLog(entries []LogEntry, nights []Night, today string) []LogNight {
	sorted := append([]Night(nil), nights...)
	for _, e := range entries {
		if e.Night != nil && !slices.Contains(sorted, *e.Night) {
			sorted = append(sorted, *e.Night)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Date < sorted[j].Date })
	idx := func(day string) int {
		at := -1
		for i, n := range sorted {
			if n.Date <= day {
				at = i
			}
		}
		return at
	}
	groups := map[int]*LogNight{}
	var order []int
	for _, e := range entries {
		var k int
		if e.Night != nil {
			k = slices.Index(sorted, *e.Night)
		} else {
			k = idx(e.At.UTC().Format("2006-01-02"))
		}
		g, ok := groups[k]
		if !ok {
			g = &LogNight{}
			if k >= 0 {
				g.Name, g.Tonight = sorted[k].Name, sorted[k].Date == today
			}
			groups[k] = g
			order = append(order, k)
		}
		g.Entries = append(g.Entries, e)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] > order[j] })
	out := make([]LogNight, 0, len(order))
	names := map[string]int{}
	for _, k := range order {
		names[groups[k].Name]++
	}
	for _, k := range order {
		g := *groups[k]
		// A series' nights share a name, so the date tells them apart.
		if d, err := time.Parse(time.DateOnly, sortedDate(sorted, k)); err == nil && names[g.Name] > 1 {
			g.Name += ", " + d.Format("2 Jan")
		}
		out = append(out, g)
	}
	return out
}

// sortedDate is the date of the night at k, "" for lines before the first.
func sortedDate(nights []Night, k int) string {
	if k < 0 {
		return ""
	}
	return nights[k].Date
}

// logLead is a line's opening words with the campaign's word for its game
// master. A line somebody wrote is left as they wrote it.
func logLead(e LogEntry, gm string) string {
	if e.Note {
		return e.Before
	}
	return inGMTerm(e.Before, gm)
}

// SetHeroLog turns the log on for character panels. nights may be nil, in
// which case every line is ungrouped.
func (s *stashService) SetHeroLog(store HeroLogStore, nights NightLister) {
	s.notes, s.nights = store, nights
}

// SetHeroNights puts the hero's written lines on game nights.
func (s *stashService) SetHeroNights(log HeroNightLog) { s.nightLog = log }

// heroNames is the hero's first name and the names that point at this hero in
// a line's plain text: the full name, and the first name when no other
// character in the campaign has it too.
func (s *stashService) heroNames(ctx context.Context, campaignID string, a Actor, ref *EntityRef) (first string, names []string, err error) {
	full := strings.Join(strings.Fields(ref.Name), " ")
	if full == "" {
		return "", nil, nil
	}
	names = []string{full}
	first = strings.Trim(strings.Fields(full)[0], `"'“”‘’,.()`)
	if first == "" || first == full {
		return full, names, nil
	}
	switch strings.ToLower(first) {
	case "a", "an", "the":
		return full, names, nil
	}
	if utf8.RuneCountInString(first) < 2 {
		return first, names, nil
	}
	// Read as the Owner, so a page the viewer can't see still makes the first
	// name ambiguous. A list cut short proves nothing either way.
	all, truncated, err := s.Directory.ListCharactersChecked(ctx, campaignID, permissions.RoleOwner, a.UserID)
	if err != nil || truncated {
		return first, names, err
	}
	for _, c := range all {
		if f := strings.Fields(c.Name); c.ID != ref.ID && len(f) > 0 && strings.EqualFold(strings.Trim(f[0], `"'“”‘’,.()`), first) {
			return first, names, nil
		}
	}
	return first, append(names, first), nil
}

// heroWrite says where a line written now would go.
func (s *stashService) heroWrite(ctx context.Context, campaignID string, a Actor, ref *EntityRef) (HeroWrite, error) {
	var w HeroWrite
	first, names, err := s.heroNames(ctx, campaignID, a, ref)
	if err != nil {
		return w, err
	}
	w.First, w.Named = first, first
	if len(names) == 1 {
		w.Named = names[0]
	}
	if s.nightLog != nil {
		w.Night, err = s.nightLog.WriteNight(ctx, campaignID, a)
	}
	return w, err
}

// heroLog builds the log for a hero the viewer may act for.
func (s *stashService) heroLog(ctx context.Context, campaignID string, a Actor, ref *EntityRef) ([]LogNight, error) {
	if s.notes == nil {
		return nil, nil
	}
	ep := Endpoint{Kind: EndpointCharacter, ID: ref.ID}
	moves, err := s.Repo.ListMoves(ctx, campaignID, MoveFilter{Endpoint: &ep, Status: MoveApplied, Limit: logFactLimit})
	if err != nil {
		return nil, err
	}
	items := moves[:0:0]
	for _, m := range moves {
		if m.Kind == MoveKindItem {
			items = append(items, m)
		}
	}
	lines, err := s.lines(ctx, campaignID, a, items)
	if err != nil {
		return nil, err
	}
	var entries []LogEntry
	for _, l := range lines {
		before, bold, after := splitBold(MoveSummary(l), l.ItemName)
		entries = append(entries, LogEntry{Before: before, Bold: bold, After: after, At: l.CreatedAt})
	}

	notes, err := s.notes.List(ctx, campaignID, ref.ID, logNoteLimit)
	if err != nil {
		return nil, err
	}
	var night []NightLine
	if s.nightLog != nil {
		_, names, err := s.heroNames(ctx, campaignID, a, ref)
		if err != nil {
			return nil, err
		}
		if night, err = s.nightLog.Lines(ctx, campaignID, a, ref.ID, names, logNoteLimit); err != nil {
			return nil, err
		}
	}
	writers := map[string]string{}
	if s.UserNames != nil && len(night)+len(notes) > 0 {
		var ids []string
		for _, l := range night {
			ids = append(ids, l.AuthorID)
		}
		for _, n := range notes {
			ids = append(ids, n.AuthorID)
		}
		slices.Sort(ids)
		// A line still reads without its writer's name.
		writers, _ = s.UserNames.DisplayNames(ctx, campaignID, slices.Compact(ids))
	}
	// about names a line's item by the same viewer rule as the other log
	// lines: a hidden item is not named.
	about := func(itemID string) string {
		if itemID == "" {
			return ""
		}
		if ok, err := s.viewable(ctx, campaignID, a, itemID); err == nil && ok {
			if it, err := s.Directory.GetEntity(ctx, campaignID, itemID); err == nil && it != nil {
				return it.Name
			}
		}
		return ""
	}
	seen := map[string]bool{}
	for _, l := range night {
		if seen[l.ID] {
			continue
		}
		seen[l.ID] = true
		e := LogEntry{Note: true, NoteID: l.ID, HTML: l.HTML, Writer: writers[l.AuthorID], At: l.At,
			Mine:  l.AuthorID == a.UserID,
			Night: &Night{ID: l.NightID, Name: l.Night, Date: l.Date}, About: about(l.ItemID)}
		if l.Audience != "party" {
			e.Audience = l.Audience
		}
		// A night's line is changed by its writer alone, from either place.
		e.CanDelete = l.Own && e.Mine
		entries = append(entries, e)
	}
	for _, n := range notes {
		if n.DirectorOnly && !a.SeesDmOnly() {
			continue
		}
		e := LogEntry{Note: true, NoteID: strconv.FormatInt(n.ID, 10), Before: n.Body, Writer: writers[n.AuthorID],
			DirectorOnly: n.DirectorOnly, Mine: n.AuthorID == a.UserID, At: n.CreatedAt,
			CanDelete: a.IsOwner() || n.AuthorID == a.UserID, About: about(n.ItemID)}
		entries = append(entries, e)
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].At.After(entries[j].At) })

	var nights []Night
	if s.nights != nil {
		// Nights only group lines; the log still reads without them.
		nights, _ = s.nights.Nights(ctx, campaignID)
	}
	return groupLog(entries, nights, time.Now().UTC().Format("2006-01-02")), nil
}

// AddLogNote writes a line in a hero's log for a viewer who may act for the
// hero. Only a viewer who sees DM-only content may mark a line Director only.
func (s *stashService) AddLogNote(ctx context.Context, campaignID string, a Actor, characterID string, in LogNoteInput) error {
	if s.notes == nil {
		return apperror.NewBadRequest("The log is not available right now.")
	}
	ref, err := s.loadCharacter(ctx, campaignID, characterID)
	if err != nil {
		return err
	}
	ok, err := s.canAct(ctx, campaignID, a, ref.ID)
	if err != nil {
		return err
	}
	if !ok {
		return forbidden()
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		return apperror.NewBadRequest("Write a line first.")
	}
	if utf8.RuneCountInString(body) > maxLogNote {
		return apperror.NewBadRequest("Keep a line under 500 characters.")
	}
	if in.DirectorOnly && !a.SeesDmOnly() {
		return forbidden()
	}
	if in.Audience != "" {
		// The box offered a night. Nothing else may take the line: this log's
		// readers are not the ones that were picked.
		switch {
		case s.nightLog == nil:
			return apperror.NewBadRequest("Game nights are not available. Reload the page and try again.")
		case in.DirectorOnly || (in.Audience != "party" && in.Audience != "gm" && in.Audience != "me"):
			return apperror.NewBadRequest("Choose who can read this line.")
		}
	}
	if in.ItemID != "" {
		rel, err := s.hasItem(ctx, campaignID, ref.ID, in.ItemID, a.SeesDmOnly())
		if err != nil {
			return err
		}
		if rel == nil {
			return apperror.NewBadRequest("The hero doesn't carry that item.")
		}
	}
	if in.Audience != "" {
		return s.nightLog.AddLine(ctx, campaignID, a, NightDraft{CharacterID: ref.ID, ItemID: in.ItemID, Body: body, Audience: in.Audience})
	}
	return s.notes.Add(ctx, LogNote{CharacterID: ref.ID, AuthorID: a.UserID, Body: body, ItemID: in.ItemID, DirectorOnly: in.DirectorOnly}, campaignID)
}

// DeleteLogNote removes a line. One kept in this log goes by its author or
// the Owner; one on a game night by its author, and leaves the night too. A
// line the viewer may not see is reported as missing.
func (s *stashService) DeleteLogNote(ctx context.Context, campaignID string, a Actor, characterID, lineID string) error {
	if s.notes == nil {
		return notFound("note")
	}
	ref, err := s.loadCharacter(ctx, campaignID, characterID)
	if err != nil {
		return err
	}
	ok, err := s.canAct(ctx, campaignID, a, ref.ID)
	if err != nil {
		return err
	}
	if !ok {
		return notFound("note")
	}
	id, err := strconv.ParseInt(lineID, 10, 64)
	if err != nil {
		if s.nightLog == nil {
			return notFound("note")
		}
		return s.nightLog.RemoveLine(ctx, campaignID, a, ref.ID, lineID)
	}
	notes, err := s.notes.List(ctx, campaignID, ref.ID, 500)
	if err != nil {
		return err
	}
	for _, n := range notes {
		if n.ID != id {
			continue
		}
		if (n.DirectorOnly && !a.SeesDmOnly()) || (!a.IsOwner() && n.AuthorID != a.UserID) {
			return notFound("note")
		}
		_, _, err := s.notes.Delete(ctx, campaignID, ref.ID, id)
		return err
	}
	return notFound("note")
}

type heroLogRepository struct{ db *sql.DB }

// NewHeroLogRepository returns the SQL store for written log lines.
func NewHeroLogRepository(db *sql.DB) HeroLogStore { return &heroLogRepository{db: db} }

func (r *heroLogRepository) List(ctx context.Context, campaignID, characterID string, limit int) ([]LogNote, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, author_id, body, COALESCE(item_entity_id, ''), director_only, created_at
		FROM armory_hero_notes WHERE campaign_id = ? AND character_id = ?
		ORDER BY created_at DESC, id DESC LIMIT ?`, campaignID, characterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LogNote
	for rows.Next() {
		n := LogNote{CharacterID: characterID}
		if err := rows.Scan(&n.ID, &n.AuthorID, &n.Body, &n.ItemID, &n.DirectorOnly, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *heroLogRepository) Add(ctx context.Context, n LogNote, campaignID string) error {
	var item any
	if n.ItemID != "" {
		item = n.ItemID
	}
	_, err := r.db.ExecContext(ctx, `INSERT INTO armory_hero_notes
		(campaign_id, character_id, author_id, body, item_entity_id, director_only) VALUES (?, ?, ?, ?, ?, ?)`,
		campaignID, n.CharacterID, n.AuthorID, n.Body, item, n.DirectorOnly)
	return err
}

func (r *heroLogRepository) Delete(ctx context.Context, campaignID, characterID string, id int64) (LogNote, bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM armory_hero_notes WHERE id = ? AND campaign_id = ? AND character_id = ?`, id, campaignID, characterID)
	if err != nil {
		return LogNote{}, false, err
	}
	n, _ := res.RowsAffected()
	return LogNote{ID: id}, n > 0, nil
}
