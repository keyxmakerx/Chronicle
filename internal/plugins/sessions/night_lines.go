package sessions

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// A night's log is what its page shows between the recap and the pages: the
// short lines members jot down while they play, the longer entries they
// write, and Journal notes they add afterwards. Each item says who may read
// it. Only what is shared with the party is read for the recap and the DM's
// check-in; a line marked Just me is read by nobody else, ever.

// Who may read a line. AudienceGM is its writer and whoever sees DM-only
// content.
const (
	AudienceParty = "party"
	AudienceMe    = "me"
	AudienceGM    = "gm"
)

// canReadLine is the one rule for who reads a line. Anything but a party or
// GM line, unknown values included, is its writer's alone.
func canReadLine(l NightLineRow, v permissions.Viewer) bool {
	switch {
	case l.Audience == AudienceParty:
		return true
	case v.UserID() != "" && l.UserID == v.UserID():
		return true
	}
	return l.Audience == AudienceGM && seesDM(v)
}

const (
	// maxLinesPerNight bounds what one member can put on one night.
	maxLinesPerNight = 200
	// maxOffers is how many of a member's notes a night offers to take in.
	maxOffers = 3
	// offerBefore and offerAfter frame the evening: a note made or edited
	// from two hours before the night starts to eight hours after is
	// probably about it.
	offerBefore = 2 * time.Hour
	offerAfter  = 8 * time.Hour
	// noteExcerptChars is the longest excerpt of a note shown in the log.
	noteExcerptChars = 140
)

// NightItem is one line or note on a night's log, as the viewer may read it.
type NightItem struct {
	// Kind is "line" or "note".
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	AuthorID string `json:"authorId"`
	// AuthorName is filled by the handler from the member list.
	AuthorName string `json:"authorName,omitempty"`
	// At is when the line was written, or the note was made (RFC 3339).
	At string `json:"at"`
	// HTML is a line's text, already sanitised.
	HTML string `json:"html,omitempty"`
	// Title and Excerpt describe a note: its title and a short plain-text
	// start of its body.
	Title   string `json:"title,omitempty"`
	Excerpt string `json:"excerpt,omitempty"`
	// Audience is "party" or "me" for a line. For a note it is "party" when
	// the note is shared with the party, "me" when private, otherwise its
	// own sharing ("gm" or "custom").
	Audience string `json:"audience"`
	Mine     bool   `json:"mine"`
	// Added marks a note a member added to the night, as opposed to their
	// entry, which belongs to it.
	Added   bool   `json:"added,omitempty"`
	NoteURL string `json:"noteUrl,omitempty"`
	// CharacterID and CharacterName are the hero a line was written about,
	// left out when the reader may not see that page.
	CharacterID   string `json:"characterId,omitempty"`
	CharacterName string `json:"characterName,omitempty"`
	// marked is HTML with hidden pages' names underlined, set only for a
	// logbook read by the Director's team.
	marked string
}

// NightOffer is one of the viewer's own notes the night offers to take in.
type NightOffer struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// NightLineInput is a new line.
type NightLineInput struct {
	Text string
	// Audience is "party", "gm" or "me"; empty means party.
	Audience string
	// CharacterID and ItemID are set by a line written from a hero's log,
	// whose caller has checked both.
	CharacterID, ItemID string
}

// EditNightLineInput changes a line. An absent field is kept; neither field
// can be cleared, so an explicit null is refused.
type EditNightLineInput struct {
	Text     patch.Field[string]
	Audience patch.Field[string]
}

// NightOfferSource finds the viewer's own Journal notes made or edited in a
// window, for the notes a night offers. It may return more than it should:
// the night applies the window again.
type NightOfferSource interface {
	OwnNotesBetween(ctx context.Context, campaignID string, v permissions.Viewer, from, to time.Time) ([]NightNote, error)
}

func (s *nightEntryService) SetLines(lines NightLineRepository, pages NightPageResolver, offers NightOfferSource) {
	s.lines, s.resolver, s.offers = lines, pages, offers
}

func validAudience(a string) bool {
	return a == AudienceParty || a == AudienceMe || a == AudienceGM
}

// writableNight checks what every write to a night's log needs: a member,
// a night that is still on, and a date the night really has.
func (s *nightEntryService) writableNight(sess *Session, date string, v permissions.Viewer) error {
	if s.lines == nil {
		return apperror.NewNotFound("night lines are not available")
	}
	if !getsEntries(v) {
		return apperror.NewForbidden("only a member of the campaign can write on a game night")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return apperror.NewBadRequest("date must be YYYY-MM-DD")
	}
	if !nightIsOn(sess) {
		return apperror.NewBadRequest("a cancelled game night has no log")
	}
	if len(occurrenceDates(*sess, date, date)) == 0 {
		return apperror.NewBadRequest("that date is not one of this game night's dates")
	}
	return nil
}

func (s *nightEntryService) AddLine(ctx context.Context, sess *Session, date string, v permissions.Viewer, in NightLineInput) (*NightItem, error) {
	if err := s.writableNight(sess, date, v); err != nil {
		return nil, err
	}
	if in.Audience == "" {
		in.Audience = AudienceParty
	}
	if !validAudience(in.Audience) {
		return nil, apperror.NewBadRequest("audience must be party, gm or me")
	}
	text, err := lineText(in.Text)
	if err != nil {
		return nil, err
	}
	existing, err := s.lines.ListLines(ctx, sess.ID, date)
	if err != nil {
		return nil, err
	}
	mine := 0
	for _, l := range existing {
		if l.UserID == v.UserID() {
			mine++
		}
	}
	if mine >= maxLinesPerNight {
		return nil, apperror.NewBadRequest("that is as many lines as one night holds")
	}
	body, err := s.lineHTML(ctx, sess.CampaignID, v, text)
	if err != nil {
		return nil, err
	}
	row := NightLineRow{ID: uuid.NewString(), CampaignID: sess.CampaignID, SessionID: sess.ID, Date: date,
		UserID: v.UserID(), BodyHTML: body, Audience: in.Audience, CreatedAt: time.Now().UTC(),
		CharacterID: in.CharacterID, ItemID: in.ItemID}
	if err := s.lines.InsertLine(ctx, row); err != nil {
		return nil, err
	}
	it := lineItem(row, v.UserID())
	return &it, nil
}

// ownLine returns the viewer's own line of this night, or a not-found that
// is the same for a missing line and someone else's, so a Just me line's id
// confirms nothing.
func (s *nightEntryService) ownLine(ctx context.Context, sess *Session, lineID string, v permissions.Viewer) (*NightLineRow, error) {
	if s.lines == nil {
		return nil, apperror.NewNotFound("night lines are not available")
	}
	if !getsEntries(v) {
		return nil, apperror.NewForbidden("only a member of the campaign can write on a game night")
	}
	l, err := s.lines.GetLine(ctx, lineID)
	if err != nil {
		return nil, err
	}
	if l == nil || l.SessionID != sess.ID || l.CampaignID != sess.CampaignID || l.UserID != v.UserID() {
		return nil, apperror.NewNotFound("line not found")
	}
	return l, nil
}

func (s *nightEntryService) EditLine(ctx context.Context, sess *Session, lineID string, v permissions.Viewer, in EditNightLineInput) (*NightItem, error) {
	l, err := s.ownLine(ctx, sess, lineID, v)
	if err != nil {
		return nil, err
	}
	if in.Text.IsNull() || in.Audience.IsNull() {
		return nil, apperror.NewBadRequest("a line's text and audience cannot be cleared")
	}
	var body, aud *string
	if t, ok := in.Text.Get(); ok {
		text, err := lineText(t)
		if err != nil {
			return nil, err
		}
		h, err := s.lineHTML(ctx, sess.CampaignID, v, text)
		if err != nil {
			return nil, err
		}
		body = &h
		l.BodyHTML = h
	}
	if a, ok := in.Audience.Get(); ok {
		if !validAudience(a) {
			return nil, apperror.NewBadRequest("audience must be party, gm or me")
		}
		aud = &a
		l.Audience = a
	}
	if body != nil || aud != nil {
		if err := s.lines.UpdateLine(ctx, l.ID, body, aud); err != nil {
			return nil, err
		}
	}
	heroes, err := s.heroNames(ctx, sess.CampaignID, v, []NightLineRow{*l}, 1)
	if err != nil {
		return nil, err
	}
	it := lineItem(*l, v.UserID())
	if name, ok := heroes[l.CharacterID]; ok {
		it.CharacterID, it.CharacterName = l.CharacterID, name
	}
	return &it, nil
}

func (s *nightEntryService) RemoveLine(ctx context.Context, sess *Session, lineID string, v permissions.Viewer) error {
	l, err := s.ownLine(ctx, sess, lineID, v)
	if err != nil {
		return err
	}
	return s.lines.DeleteLine(ctx, l.ID)
}

func (s *nightEntryService) AddNote(ctx context.Context, sess *Session, date string, v permissions.Viewer, noteID string) (*NightItem, error) {
	if err := s.writableNight(sess, date, v); err != nil {
		return nil, err
	}
	// ReadableEntries leaves out folders, jots and other campaigns' notes.
	list, err := s.journal.ReadableEntries(ctx, sess.CampaignID, v, []string{noteID})
	if err != nil {
		return nil, err
	}
	if len(list) != 1 || list[0].AuthorID != v.UserID() {
		return nil, apperror.NewNotFound("note not found")
	}
	entries, err := s.entries.ListNightEntries(ctx, sess.ID, date)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.NoteID == noteID {
			return nil, apperror.NewConflict("that note is already on this night")
		}
	}
	fresh, err := s.lines.InsertNightNote(ctx, NightNoteRow{SessionID: sess.ID, Date: date, UserID: v.UserID(), NoteID: noteID})
	if err != nil {
		return nil, err
	}
	if !fresh {
		return nil, apperror.NewConflict("that note is already on this night")
	}
	it := s.noteItem(sess.CampaignID, v, list[0], true)
	return &it, nil
}

func (s *nightEntryService) RemoveNote(ctx context.Context, sess *Session, date string, v permissions.Viewer, noteID string) error {
	if s.lines == nil {
		return apperror.NewNotFound("night lines are not available")
	}
	if !getsEntries(v) {
		return apperror.NewForbidden("only a member of the campaign can write on a game night")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return apperror.NewBadRequest("date must be YYYY-MM-DD")
	}
	// Only the member's own row goes, so nobody takes another's note off.
	return s.lines.DeleteNightNote(ctx, sess.ID, date, noteID, v.UserID())
}

func lineItem(l NightLineRow, viewerID string) NightItem {
	return NightItem{Kind: "line", ID: l.ID, AuthorID: l.UserID, At: l.CreatedAt.UTC().Format(time.RFC3339),
		HTML: l.BodyHTML, Audience: l.Audience, Mine: viewerID != "" && l.UserID == viewerID}
}

// noteAudience maps a note's sharing onto the log's: shared with the party,
// kept private (Just me), or shared some narrower way.
func noteAudience(visibility string) string {
	switch visibility {
	case "party":
		return AudienceParty
	case "private", "":
		return AudienceMe
	}
	return visibility
}

func (s *nightEntryService) noteItem(campaignID string, v permissions.Viewer, n NightNote, added bool) NightItem {
	return NightItem{Kind: "note", ID: n.ID, AuthorID: n.AuthorID, At: n.CreatedAt.UTC().Format(time.RFC3339),
		Title: n.Title, Excerpt: excerpt(n.Excerpt, noteExcerptChars), Audience: noteAudience(n.Audience),
		Mine: v.UserID() != "" && n.AuthorID == v.UserID(), Added: added, NoteURL: journalLink(campaignID, n.ID)}
}

// maxMentionChecks bounds the pages one log asks the resolver about.
const maxMentionChecks = 100

// nightItems merges what the viewer may read into one log, oldest first.
// Lines are those canReadLine gives the viewer; the notes arrive
// already filtered to what the viewer can read. A line written by someone else
// keeps a page link only while the viewer can view that page now: the writer's
// own lookup said nothing about the reader, and sharing changes later.
func (s *nightEntryService) nightItems(ctx context.Context, campaignID string, v permissions.Viewer, entries, added []NightNote, lines []NightLineRow) ([]NightItem, error) {
	visible, err := s.visibleMentions(ctx, campaignID, v, lines, maxMentionChecks)
	if err != nil {
		return nil, err
	}
	heroes, err := s.heroNames(ctx, campaignID, v, lines, maxMentionChecks)
	if err != nil {
		return nil, err
	}
	return s.assembleItems(campaignID, v, entries, added, lines, visible, heroes), nil
}

// visibleMentions asks, once, which of the pages named in other people's
// readable lines v can view, up to max pages. One not asked about is left out,
// so it reads as hidden.
func (s *nightEntryService) visibleMentions(ctx context.Context, campaignID string, v permissions.Viewer, lines []NightLineRow, max int) (map[string]bool, error) {
	var ids []string
	seen := map[string]bool{}
	for _, l := range lines {
		if !canReadLine(l, v) || (v.UserID() != "" && l.UserID == v.UserID()) {
			continue
		}
		for _, id := range lineMentions(l.BodyHTML) {
			if !seen[id] && len(ids) < max {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 || s.resolver == nil {
		return nil, nil
	}
	return s.resolver.VisiblePages(ctx, campaignID, v, ids)
}

// assembleItems is one night's log as v reads it, given which mentioned pages
// they can view and the names of the heroes they may see. It is the only place lines and notes are filtered.
func (s *nightEntryService) assembleItems(campaignID string, v permissions.Viewer, entries, added []NightNote, lines []NightLineRow, visible map[string]bool, heroes map[string]string) []NightItem {
	out := make([]NightItem, 0, len(entries)+len(added)+len(lines))
	for _, l := range lines {
		if !canReadLine(l, v) {
			continue
		}
		if v.UserID() == "" || l.UserID != v.UserID() {
			l.BodyHTML = unlinkHiddenMentions(l.BodyHTML, visible)
		}
		it := lineItem(l, v.UserID())
		if name, ok := heroes[l.CharacterID]; ok {
			it.CharacterID, it.CharacterName = l.CharacterID, name
		}
		out = append(out, it)
	}
	for _, n := range entries {
		out = append(out, s.noteItem(campaignID, v, n, false))
	}
	for _, n := range added {
		out = append(out, s.noteItem(campaignID, v, n, true))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	return out
}

// offersFor lists the viewer's own recent notes that fit the evening.
func (s *nightEntryService) offersFor(ctx context.Context, sess *Session, date string, v permissions.Viewer) ([]NightOffer, error) {
	out := []NightOffer{}
	if s.offers == nil || s.lines == nil {
		return out, nil
	}
	start, ok := nightStart(date, strPtrVal(sess.ScheduledTime), strPtrVal(sess.ScheduledTZ))
	if !ok {
		return out, nil
	}
	from, to := start.Add(-offerBefore), start.Add(offerAfter)
	if strPtrVal(sess.ScheduledTime) == "" {
		from, to = start, start.Add(untimedNight)
	}
	cands, err := s.offers.OwnNotesBetween(ctx, sess.CampaignID, v, from, to)
	if err != nil {
		return nil, err
	}
	cands = notesInWindow(cands, v.UserID(), from, to)
	if len(cands) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(cands))
	for _, n := range cands {
		ids = append(ids, n.ID)
	}
	used, err := s.lines.NotesOnNights(ctx, ids)
	if err != nil {
		return nil, err
	}
	return pickOffers(cands, used, maxOffers), nil
}

// notesInWindow keeps the viewer's notes made or edited within [from, to].
func notesInWindow(list []NightNote, userID string, from, to time.Time) []NightNote {
	in := func(t time.Time) bool { return !t.IsZero() && !t.Before(from) && !t.After(to) }
	var out []NightNote
	for _, n := range list {
		if n.AuthorID == userID && (in(n.CreatedAt) || in(n.UpdatedAt)) {
			out = append(out, n)
		}
	}
	return out
}

// pickOffers keeps the notes that are on no night yet, most recently edited
// first, at most max.
func pickOffers(list []NightNote, onNight map[string]bool, max int) []NightOffer {
	free := make([]NightNote, 0, len(list))
	for _, n := range list {
		if !onNight[n.ID] {
			free = append(free, n)
		}
	}
	sort.SliceStable(free, func(i, j int) bool { return free[i].UpdatedAt.After(free[j].UpdatedAt) })
	out := make([]NightOffer, 0, max)
	for _, n := range free {
		if len(out) == max {
			break
		}
		out = append(out, NightOffer{ID: n.ID, Title: n.Title})
	}
	return out
}
