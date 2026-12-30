package sessions

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// A member starts a Journal entry for a game night when they want to write
// one; nothing is made ahead of time, so a night that is cancelled or moved
// leaves no blank notes behind. The entries are ordinary Journal notes, kept
// private until their writer shares them; session_night_entries says which
// night each belongs to, and follows the night if its date moves. After the
// night, the entries the DM can read are read for the pages they name, and
// the night's page asks the DM about each one.

// NightNote is one game-night entry as the night's page needs it. The notes
// widget fills it through NightJournal; PageIDs and Lines come from the page
// links in its body.
type NightNote struct {
	ID        string
	Title     string
	AuthorID  string
	CreatedAt time.Time
	UpdatedAt time.Time
	// Audience is the note's visibility: private, gm, party or custom.
	Audience string
	// Excerpt is the start of the note's text, for the night's log.
	Excerpt string
	// PageIDs are the pages the note links, in order.
	PageIDs []string
	// Lines holds, per linked page, the line of the note that names it.
	Lines map[string]string
}

// NightJournal is the notes side of game-night entries, implemented by an
// adapter over the notes widget so every read applies the notes' own
// visibility rule.
type NightJournal interface {
	// CreateEntry makes v's entry with this id and title, in their Game
	// nights folder. An entry that already exists is not an error.
	CreateEntry(ctx context.Context, campaignID string, v permissions.Viewer, id, title string) error
	// RetitleEntry gives the entry a new title, but only while it still
	// reads oldTitle, so a title its writer chose is kept.
	RetitleEntry(ctx context.Context, campaignID, noteID, writerID, oldTitle, newTitle string) error
	// DeleteBlankEntry deletes the entry only when nothing was ever written
	// in it: no text, links or pictures, no saved edit, no attachment, and
	// its title still reads title. It reports whether it deleted.
	DeleteBlankEntry(ctx context.Context, campaignID, noteID, writerID, title string) (bool, error)
	// ReadableEntries returns the notes among ids that v can read, in the
	// order given; the rest are left out.
	ReadableEntries(ctx context.Context, campaignID string, v permissions.Viewer, ids []string) ([]NightNote, error)
}

// NightPageNamer names the pages a viewer may see; any other id is absent
// from the result.
type NightPageNamer interface {
	PageNames(ctx context.Context, campaignID string, v permissions.Viewer, ids []string) (map[string]string, error)
}

// nightSessionLister is the one session read entries need: the planned
// sessions with a night in [from, to].
type nightSessionLister interface {
	ListByDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error)
	// ListPlayedByDateRange adds the one-off nights already marked played.
	ListPlayedByDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error)
}

// NightNotes is what a night's page shows: the night's log, the notes it
// offers to add, and for the DM the after-night check-in.
type NightNotes struct {
	// Items is every line and note on the night the viewer may see, oldest
	// first: the party's lines, the viewer's own Just me lines, the night's
	// entries and the notes members added, each as far as the viewer can
	// read it.
	Items []NightItem `json:"items"`
	// Offers are the viewer's own recent notes the night could take in.
	Offers []NightOffer `json:"offers"`
	// CheckIn is set only for a viewer who sees DM-only content, once the
	// night has started. It reads only what the night shares with the party.
	CheckIn []CheckInPerson `json:"checkIn,omitempty"`
	// HasEntry is whether the viewer has an entry of their own for the night,
	// and EntryID its note.
	HasEntry bool   `json:"hasEntry"`
	EntryID  string `json:"entryId,omitempty"`
	// CanStart is whether the viewer may start one now: a member, on a night
	// that is still on.
	CanStart bool `json:"canStart"`
	// CanWrite is whether the viewer may add lines and notes to the night.
	CanWrite bool `json:"canWrite"`
}

// NightTonight is the night the Journal offers to start an entry for: one
// today, or begun in the last few hours, that the viewer has no entry for.
type NightTonight struct {
	SessionID string `json:"sessionId"`
	Date      string `json:"date"`
	Name      string `json:"name"`
	Time      string `json:"time,omitempty"`
}

// NightRef names one night: a session row on one of its dates.
type NightRef struct {
	SessionID string
	Date      string
	Name      string
}

// CheckInPerson is one page the check-in asks about. NoteID is the first
// shared note naming it, with MoreNotes counting the others; a page named
// only in a line has FromLine, and one only linked to the night as mentioned
// has neither. Answer is "" until the DM answers.
type CheckInPerson struct {
	EntityID  string `json:"entityId"`
	Name      string `json:"name"`
	Answer    string `json:"answer,omitempty"`
	NoteID    string `json:"noteId,omitempty"`
	NoteTitle string `json:"noteTitle,omitempty"`
	MoreNotes int    `json:"moreNotes,omitempty"`
	Line      string `json:"line,omitempty"`
	// FromLine is set when the page was named in a line, not an entry.
	FromLine bool `json:"fromLine,omitempty"`
}

// NightTag is the night a Journal entry belongs to, for the Journal's tag.
type NightTag struct {
	SessionID string
	Date      string
	Name      string
	Time      string
	// Started is whether the night has begun, so the entry is being read.
	Started bool
}

// NightEntryService gives members their game-night entries and reads them.
type NightEntryService interface {
	// HeroLines is the night log as a hero's log reads and writes it.
	HeroLines
	// ForNight returns the entries v can read for one night of sess (date is
	// one of its occurrences) and, for the DM, the check-in. sess must carry
	// its linked pages. It makes nothing: entries start on request.
	ForNight(ctx context.Context, sess *Session, date string, v permissions.Viewer, now time.Time) (*NightNotes, error)
	// StartEntry returns the id of v's entry for one night of sess (date is
	// one of its occurrences), making it when it is missing. Asking again
	// returns the same entry. A cancelled night has no entries.
	StartEntry(ctx context.Context, sess *Session, date string, v permissions.Viewer) (string, error)
	// Margins is ForNight's Items for many nights at once, in a fixed number
	// of reads. A night with nothing for v is absent.
	Margins(ctx context.Context, campaignID string, v permissions.Viewer, nights []NightKey) (map[NightKey][]NightItem, error)
	// SetLines wires the night's lines and added notes; see night_lines.go.
	// Without it a night has entries only.
	SetLines(lines NightLineRepository, pages NightPageResolver, offers NightOfferSource)
	// AddLine writes a line on one night of sess as v.
	AddLine(ctx context.Context, sess *Session, date string, v permissions.Viewer, in NightLineInput) (*NightItem, error)
	// EditLine changes v's own line.
	EditLine(ctx context.Context, sess *Session, lineID string, v permissions.Viewer, in EditNightLineInput) (*NightItem, error)
	// RemoveLine deletes v's own line.
	RemoveLine(ctx context.Context, sess *Session, lineID string, v permissions.Viewer) error
	// AddNote puts one of v's own Journal notes on a night of sess.
	AddNote(ctx context.Context, sess *Session, date string, v permissions.Viewer, noteID string) (*NightItem, error)
	// RemoveNote takes v's note off a night; the note itself stays.
	RemoveNote(ctx context.Context, sess *Session, date string, v permissions.Viewer, noteID string) error
	// Tonight returns the night the Journal should offer to start an entry
	// for, or nil when v has none to offer.
	Tonight(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time) (*NightTonight, error)
	// TonightLog returns tonight's night and the lines v may read on it for
	// the players' screen's Tonight card, or nil when v has no night tonight.
	// Unlike Tonight it keeps answering after v has an entry.
	TonightLog(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time) (*TonightLog, error)
	// FollowNight keeps entries with a night that moved: the entries of
	// from become those of to, and their auto titles are rewritten.
	FollowNight(ctx context.Context, campaignID string, from, to NightRef) error
	// HandOnSeries moves the entries, log and check-in answers of a series
	// row's nights from fromDate on to the row that continues the series.
	HandOnSeries(ctx context.Context, fromSessionID, toSessionID, fromDate string) error
	// TidyBlankEntries deletes entries nobody wrote in that no longer have a
	// night to belong to or were made ahead of one; it is safe to repeat.
	TidyBlankEntries(ctx context.Context, now time.Time) (TidyResult, error)
	// Tags returns, for those of noteIDs that are game-night entries in the
	// campaign, the night each belongs to.
	Tags(ctx context.Context, campaignID string, noteIDs []string, now time.Time) (map[string]NightTag, error)
	// SetBells wires the game-night bell items; see night_bells.go.
	SetBells(campaigns NightBellCampaigns, sessions NightBellSessions, notify NightBellNotifier)
	// SetBellRoster adds the day-before nudge to members who haven't said
	// whether they are coming; see night_bells.go.
	SetBellRoster(roster NightBellRoster)
	// SendBells sends the bell items due at now that haven't gone out.
	SendBells(ctx context.Context, now time.Time) error
	// NightsStarting lists planned game nights whose start falls in
	// [from, to), one entry per night of a repeating series.
	NightsStarting(ctx context.Context, from, to time.Time) ([]NightStart, error)
}

type nightEntryService struct {
	sessions  nightSessionLister
	entries   NightEntryRepository
	journal   NightJournal
	pages     NightPageNamer
	sightings SightingRepository

	lines    NightLineRepository
	resolver NightPageResolver
	offers   NightOfferSource

	bellCampaigns NightBellCampaigns
	bellSessions  NightBellSessions
	notify        NightBellNotifier
	roster        NightBellRoster
}

// NewNightEntryService creates the service. All five are required.
func NewNightEntryService(sessions nightSessionLister, entries NightEntryRepository, journal NightJournal, pages NightPageNamer, sightings SightingRepository) NightEntryService {
	return &nightEntryService{sessions: sessions, entries: entries, journal: journal, pages: pages, sightings: sightings}
}

// nightEntryNamespace seeds entry ids, so an entry is found again from its
// night and writer and two loads at once collide on the key instead of
// making two.
var nightEntryNamespace = uuid.MustParse("2bbef4ab-010d-4861-9f3f-2b8cbce9193f")

func nightEntryID(campaignID, sessionID, date, userID string) string {
	return uuid.NewSHA1(nightEntryNamespace, []byte(campaignID+"\x00"+sessionID+"\x00"+date+"\x00"+userID)).String()
}

// maxEntryNameChars keeps the title inside the notes' 200-character limit
// with room for the date.
const maxEntryNameChars = 160

// nightEntryTitle is "Game night 14, Sat 10 Oct": the date tells a series'
// nights apart.
func nightEntryTitle(name, date string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Game night"
	}
	if utf8.RuneCountInString(name) > maxEntryNameChars {
		name = string([]rune(name)[:maxEntryNameChars])
	}
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return name
	}
	return name + ", " + d.Format("Mon 2 Jan")
}

// nightStart is when a night starts: its time on its date, in the zone it
// was scheduled in (UTC when none was saved), or the start of its day when
// it has no time.
func nightStart(date, hhmm, tz string) (time.Time, bool) {
	loc := time.UTC
	if tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			loc = l
		}
	}
	day, err := time.ParseInLocation("2006-01-02", date, loc)
	if err != nil {
		return time.Time{}, false
	}
	if hhmm != "" {
		if t, err := time.ParseInLocation("2006-01-02 15:04", date+" "+hhmm, loc); err == nil {
			return t, true
		}
	}
	return day, true
}

// nightIsOn reports whether the night still stands: only a planned or played
// night has entries, never a cancelled one.
func nightIsOn(sess *Session) bool {
	return sess.Status == StatusPlanned || sess.Status == StatusCompleted
}

// getsEntries reports whether v is a member, who has a Journal; a site admin
// looking in without joining does not.
func getsEntries(v permissions.Viewer) bool {
	return v.UserID() != "" && v.Role() >= permissions.RolePlayer
}

func (s *nightEntryService) StartEntry(ctx context.Context, sess *Session, date string, v permissions.Viewer) (string, error) {
	if !getsEntries(v) {
		return "", apperror.NewForbidden("only a member of the campaign has a game-night entry")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return "", apperror.NewBadRequest("date must be YYYY-MM-DD")
	}
	if !nightIsOn(sess) {
		return "", apperror.NewBadRequest("a cancelled game night has no entries")
	}
	if len(occurrenceDates(*sess, date, date)) == 0 {
		return "", apperror.NewBadRequest("that date is not one of this game night's dates")
	}
	rows, err := s.entries.ListNightEntries(ctx, sess.ID, date)
	if err != nil {
		return "", err
	}
	// An entry that followed a moved night keeps its original id, so the
	// recorded one wins over the id this night would have made.
	id := nightEntryID(sess.CampaignID, sess.ID, date, v.UserID())
	for _, r := range rows {
		if r.UserID == v.UserID() {
			id = r.NoteID
		}
	}
	// CreateEntry leaves an existing note alone and makes a deleted one
	// again, so asking twice, or after deleting the entry, both end at a note.
	if err := s.journal.CreateEntry(ctx, sess.CampaignID, v, id, nightEntryTitle(sess.Name, date)); err != nil {
		return "", err
	}
	if err := s.entries.InsertNightEntry(ctx, NightEntryRow{SessionID: sess.ID, Date: date, UserID: v.UserID(), NoteID: id}); err != nil {
		return "", err
	}
	return id, nil
}

// tonightWindow is how long after its start a night still counts as tonight.
// A night with no time starts, as far as anyone knows, when its day does, so
// it counts all day and on into the small hours.
func tonightWindow(sess *Session) time.Duration {
	if strPtrVal(sess.ScheduledTime) == "" {
		return untimedNight
	}
	return 12 * time.Hour
}

// untimedNight is how long a night with no start time is taken to last from
// the start of its day.
const untimedNight = 30 * time.Hour

func (s *nightEntryService) Tonight(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time) (*NightTonight, error) {
	return s.tonightNight(ctx, campaignID, v, now, true)
}

// tonightNight finds the night that counts as tonight for v. The Journal's
// line skips a night v already has an entry for (there is nothing left to
// offer); the Tonight card keeps showing the night after v has written, so it
// asks with skipOwnEntry false and both read the same clock rule.
func (s *nightEntryService) tonightNight(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time, skipOwnEntry bool) (*NightTonight, error) {
	n, err := s.tonightSession(ctx, campaignID, v, now, skipOwnEntry)
	if err != nil || n == nil {
		return nil, err
	}
	return &NightTonight{SessionID: n.sess.ID, Date: n.date, Name: n.sess.Name, Time: strPtrVal(n.sess.ScheduledTime)}, nil
}

// tonightCandidate is one night that may count as tonight.
type tonightCandidate struct {
	sess  Session
	date  string
	start time.Time
}

func (s *nightEntryService) tonightSession(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time, skipOwnEntry bool) (*tonightCandidate, error) {
	if !getsEntries(v) {
		return nil, nil
	}
	// A day either side covers every zone a night can be scheduled in.
	from := now.UTC().AddDate(0, 0, -1).Format("2006-01-02")
	to := now.UTC().AddDate(0, 0, 1).Format("2006-01-02")
	planned, err := s.sessions.ListByDateRange(ctx, campaignID, from, to)
	if err != nil {
		return nil, err
	}
	played, err := s.sessions.ListPlayedByDateRange(ctx, campaignID, from, to)
	if err != nil {
		return nil, err
	}
	var started, ahead []tonightCandidate
	for _, sess := range append(planned, played...) {
		for _, d := range occurrenceDates(sess, from, to) {
			start, ok := nightStart(d, strPtrVal(sess.ScheduledTime), strPtrVal(sess.ScheduledTZ))
			if !ok {
				continue
			}
			switch {
			case !now.Before(start) && now.Sub(start) < tonightWindow(&sess):
				started = append(started, tonightCandidate{sess, d, start})
			case now.Before(start) && start.In(zoneOf(strPtrVal(sess.ScheduledTZ))).Format("2006-01-02") == now.In(zoneOf(strPtrVal(sess.ScheduledTZ))).Format("2006-01-02"):
				ahead = append(ahead, tonightCandidate{sess, d, start})
			}
		}
	}
	// The night under way first, newest first; then the next one today.
	sort.SliceStable(started, func(i, j int) bool { return started[i].start.After(started[j].start) })
	sort.SliceStable(ahead, func(i, j int) bool { return ahead[i].start.Before(ahead[j].start) })
	for _, n := range append(started, ahead...) {
		if skipOwnEntry {
			rows, err := s.entries.ListNightEntries(ctx, n.sess.ID, n.date)
			if err != nil {
				return nil, err
			}
			if id, err := s.ownEntry(ctx, n.sess.CampaignID, v, rows); err != nil {
				return nil, err
			} else if id != "" {
				continue
			}
		}
		n := n
		return &n, nil
	}
	return nil, nil
}

// TonightLog is what the players' screen's Tonight card shows: tonight's
// night and the lines v may read on it, oldest first.
type TonightLog struct {
	SessionID string `json:"sessionId"`
	Date      string `json:"date"`
	Name      string `json:"name"`
	Time      string `json:"time,omitempty"`
	// CanWrite is whether v may add lines now; a night that is off has none.
	CanWrite bool        `json:"canWrite"`
	Items    []NightItem `json:"items"`
}

func (s *nightEntryService) TonightLog(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time) (*TonightLog, error) {
	if s.lines == nil {
		return nil, nil
	}
	n, err := s.tonightSession(ctx, campaignID, v, now, false)
	if err != nil || n == nil || !nightIsOn(&n.sess) {
		return nil, err
	}
	rows, err := s.lines.ListLines(ctx, n.sess.ID, n.date)
	if err != nil {
		return nil, err
	}
	// The same filter the night's page uses, so Just me lines of others and
	// mentions of pages v cannot open are handled in one place.
	items, err := s.nightItems(ctx, campaignID, v, nil, nil, rows)
	if err != nil {
		return nil, err
	}
	return &TonightLog{SessionID: n.sess.ID, Date: n.date, Name: n.sess.Name, Time: strPtrVal(n.sess.ScheduledTime), CanWrite: true, Items: items}, nil
}

// zoneOf is the zone a night was scheduled in, UTC when none was saved.
func zoneOf(tz string) *time.Location {
	if tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			return l
		}
	}
	return time.UTC
}

func (s *nightEntryService) FollowNight(ctx context.Context, campaignID string, from, to NightRef) error {
	if from.SessionID == to.SessionID && from.Date == to.Date {
		return nil
	}
	moved, err := s.entries.MoveNightEntries(ctx, from.SessionID, from.Date, to.SessionID, to.Date)
	if err != nil {
		return err
	}
	// The night's lines and added notes go with its entries.
	if s.lines != nil {
		if err := s.lines.MoveNightLog(ctx, from.SessionID, from.Date, to.SessionID, to.Date); err != nil {
			return err
		}
	}
	oldTitle, newTitle := nightEntryTitle(from.Name, from.Date), nightEntryTitle(to.Name, to.Date)
	if oldTitle == newTitle {
		return nil
	}
	var firstErr error
	for _, r := range moved {
		// A title the writer changed no longer reads oldTitle and stays.
		if err := s.journal.RetitleEntry(ctx, campaignID, r.NoteID, r.UserID, oldTitle, newTitle); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *nightEntryService) HandOnSeries(ctx context.Context, fromSessionID, toSessionID, fromDate string) error {
	if err := s.entries.MoveNightEntriesFrom(ctx, fromSessionID, toSessionID, fromDate); err != nil {
		return err
	}
	// The check-in's answers go too, or those nights ask about the same
	// people again.
	if err := s.sightings.MoveSightingsFrom(ctx, fromSessionID, toSessionID, fromDate); err != nil {
		return err
	}
	if s.lines == nil {
		return nil
	}
	return s.lines.MoveNightLogFrom(ctx, fromSessionID, toSessionID, fromDate)
}

func (s *nightEntryService) Tags(ctx context.Context, campaignID string, noteIDs []string, now time.Time) (map[string]NightTag, error) {
	out := map[string]NightTag{}
	if len(noteIDs) == 0 {
		return out, nil
	}
	rows, err := s.entries.ListNightEntriesByNote(ctx, campaignID, noteIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		start, ok := nightStart(r.Date, r.Time, r.TZ)
		out[r.NoteID] = NightTag{SessionID: r.SessionID, Date: r.Date, Name: r.Name, Time: r.Time, Started: ok && !now.Before(start)}
	}
	return out, nil
}

func (s *nightEntryService) ForNight(ctx context.Context, sess *Session, date string, v permissions.Viewer, now time.Time) (*NightNotes, error) {
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return nil, apperror.NewBadRequest("date must be YYYY-MM-DD")
	}
	if len(occurrenceDates(*sess, date, date)) == 0 {
		return nil, apperror.NewBadRequest("that date is not one of this game night's dates")
	}
	rows, err := s.entries.ListNightEntries(ctx, sess.ID, date)
	if err != nil {
		return nil, err
	}
	entries, err := s.readableNotes(ctx, sess.CampaignID, v, noteOwners(rows, func(r NightEntryRow) (string, string) { return r.NoteID, r.UserID }))
	if err != nil {
		return nil, err
	}
	var added []NightNote
	var lines []NightLineRow
	if s.lines != nil {
		nrows, err := s.lines.ListNightNotes(ctx, sess.ID, date)
		if err != nil {
			return nil, err
		}
		if added, err = s.readableNotes(ctx, sess.CampaignID, v, noteOwners(nrows, func(r NightNoteRow) (string, string) { return r.NoteID, r.UserID })); err != nil {
			return nil, err
		}
		if lines, err = s.lines.ListLines(ctx, sess.ID, date); err != nil {
			return nil, err
		}
	}
	uid := v.UserID()
	out := &NightNotes{Items: []NightItem{}, Offers: []NightOffer{}}
	for _, n := range entries {
		if uid != "" && n.AuthorID == uid {
			out.HasEntry, out.EntryID = true, n.ID
		}
	}
	out.CanStart = !out.HasEntry && getsEntries(v) && nightIsOn(sess)
	out.CanWrite = s.lines != nil && getsEntries(v) && nightIsOn(sess)
	if out.Items, err = s.nightItems(ctx, sess.CampaignID, v, entries, added, lines); err != nil {
		return nil, err
	}
	if out.CanWrite {
		if out.Offers, err = s.offersFor(ctx, sess, date, v); err != nil {
			return nil, err
		}
	}
	start, _ := nightStart(date, strPtrVal(sess.ScheduledTime), strPtrVal(sess.ScheduledTZ))
	if !seesDM(v) || now.Before(start) {
		return out, nil
	}
	// The check-in reads only what the night shares with the party: a note
	// the DM can read because its writer kept it for the GM, or a line marked
	// Just me, is not read.
	var shared []NightNote
	for _, n := range append(append([]NightNote{}, entries...), added...) {
		if n.Audience == "party" {
			shared = append(shared, n)
		}
	}
	var partyLines []NightLineRow
	for _, l := range lines {
		if l.Audience == AudienceParty {
			partyLines = append(partyLines, l)
		}
	}
	out.CheckIn, err = s.checkIn(ctx, sess, date, v, shared, partyLines)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// noteOwners pairs each recorded note with the member it is recorded for.
func noteOwners[R any](rows []R, f func(R) (noteID, userID string)) []noteOwner {
	out := make([]noteOwner, 0, len(rows))
	for _, r := range rows {
		id, u := f(r)
		out = append(out, noteOwner{id, u})
	}
	return out
}

type noteOwner struct{ noteID, userID string }

// readableNotes returns the notes among the recorded ones that v can read,
// in the order recorded. A note is on the night only while the member it was
// recorded for still owns it.
func (s *nightEntryService) readableNotes(ctx context.Context, campaignID string, v permissions.Viewer, recorded []noteOwner) ([]NightNote, error) {
	if len(recorded) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(recorded))
	owner := make(map[string]string, len(recorded))
	for _, r := range recorded {
		ids = append(ids, r.noteID)
		owner[r.noteID] = r.userID
	}
	list, err := s.journal.ReadableEntries(ctx, campaignID, v, ids)
	if err != nil {
		return nil, err
	}
	kept := list[:0]
	for _, n := range list {
		if n.AuthorID == owner[n.ID] {
			kept = append(kept, n)
		}
	}
	return kept, nil
}

// checkIn lists the pages named in the night's shared entries and lines or
// linked to the night as mentioned, each with the DM's answer if there is one. Pages
// linked as encountered or key are already in Last seen, so they are not
// asked about.
func (s *nightEntryService) checkIn(ctx context.Context, sess *Session, date string, v permissions.Viewer, list []NightNote, lines []NightLineRow) ([]CheckInPerson, error) {
	settled := map[string]bool{}
	for _, e := range sess.Entities {
		if e.Role == EntityRoleEncountered || e.Role == EntityRoleKey {
			settled[e.EntityID] = true
		}
	}
	var order []string
	people := map[string]*CheckInPerson{}
	add := func(id string) *CheckInPerson {
		if settled[id] {
			return nil
		}
		if p := people[id]; p != nil {
			return p
		}
		p := &CheckInPerson{EntityID: id}
		people[id] = p
		order = append(order, id)
		return p
	}
	for _, n := range list {
		for _, id := range n.PageIDs {
			p := add(id)
			if p == nil {
				continue
			}
			if p.NoteID != "" {
				p.MoreNotes++
				continue
			}
			p.NoteID, p.NoteTitle, p.Line = n.ID, n.Title, n.Lines[id]
		}
	}
	for _, l := range lines {
		for _, id := range lineMentions(l.BodyHTML) {
			p := add(id)
			if p == nil || p.NoteID != "" || p.FromLine {
				continue
			}
			p.FromLine, p.Line = true, excerpt(linePlainText(l.BodyHTML), 200)
		}
	}
	for _, e := range sess.Entities {
		if e.Role == EntityRoleMentioned {
			add(e.EntityID)
		}
	}
	answers, err := s.sightings.ListSightingsForNight(ctx, sess.ID, date)
	if err != nil {
		return nil, err
	}
	// A page answered by hand stays listed with its answer, so the DM can
	// change it here.
	answered := make([]string, 0, len(answers))
	for id := range answers {
		answered = append(answered, id)
	}
	sort.Strings(answered)
	for _, id := range answered {
		if p := add(id); p != nil {
			p.Answer = answers[id]
		}
	}
	if len(order) == 0 {
		return nil, nil
	}
	names, err := s.pages.PageNames(ctx, sess.CampaignID, v, order)
	if err != nil {
		return nil, err
	}
	out := make([]CheckInPerson, 0, len(order))
	for _, id := range order {
		name, ok := names[id]
		if !ok {
			continue
		}
		p := people[id]
		p.Name = name
		out = append(out, *p)
	}
	return out, nil
}
