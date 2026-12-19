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
	UpdatedAt time.Time
	// Audience is the note's visibility: private, gm, party or custom.
	Audience string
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

// NightNotes is what a night's page shows from the entries: the ones the
// viewer can read, and for the DM the after-night check-in.
type NightNotes struct {
	Entries []NightEntryView `json:"entries"`
	// CheckIn is set only for a viewer who sees DM-only content, once the
	// night has started.
	CheckIn []CheckInPerson `json:"checkIn,omitempty"`
	// HasEntry is whether the viewer has an entry of their own for the night.
	HasEntry bool `json:"hasEntry"`
	// CanStart is whether the viewer may start one now: a member, on a night
	// that is still on.
	CanStart bool `json:"canStart"`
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

// NightEntryView is one entry in "Entries for this night".
type NightEntryView struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	AuthorID string `json:"authorId"`
	// AuthorName is filled by the handler from the member list.
	AuthorName string `json:"authorName,omitempty"`
	Audience   string `json:"audience"`
}

// CheckInPerson is one page the check-in asks about. NoteID is the first
// entry naming it, with MoreNotes counting the others; a page only linked to
// the night as mentioned has no entry. Answer is "" until the DM answers.
type CheckInPerson struct {
	EntityID  string `json:"entityId"`
	Name      string `json:"name"`
	Answer    string `json:"answer,omitempty"`
	NoteID    string `json:"noteId,omitempty"`
	NoteTitle string `json:"noteTitle,omitempty"`
	MoreNotes int    `json:"moreNotes,omitempty"`
	Line      string `json:"line,omitempty"`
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
	// ForNight returns the entries v can read for one night of sess (date is
	// one of its occurrences) and, for the DM, the check-in. sess must carry
	// its linked pages. It makes nothing: entries start on request.
	ForNight(ctx context.Context, sess *Session, date string, v permissions.Viewer, now time.Time) (*NightNotes, error)
	// StartEntry returns the id of v's entry for one night of sess (date is
	// one of its occurrences), making it when it is missing. Asking again
	// returns the same entry. A cancelled night has no entries.
	StartEntry(ctx context.Context, sess *Session, date string, v permissions.Viewer) (string, error)
	// Tonight returns the night the Journal should offer to start an entry
	// for, or nil when v has none to offer.
	Tonight(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time) (*NightTonight, error)
	// FollowNight keeps entries with a night that moved: the entries of
	// from become those of to, and their auto titles are rewritten.
	FollowNight(ctx context.Context, campaignID string, from, to NightRef) error
	// HandOnSeries moves the entries of a series row's nights from fromDate
	// on to the row that continues the series.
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

// makeEntry creates the note, then records it; a note made by a load that
// lost the race to record it is the same note, since the id is fixed.
func (s *nightEntryService) makeEntry(ctx context.Context, campaignID string, v permissions.Viewer, sess Session, date string) error {
	id := nightEntryID(campaignID, sess.ID, date, v.UserID())
	if err := s.journal.CreateEntry(ctx, campaignID, v, id, nightEntryTitle(sess.Name, date)); err != nil {
		return err
	}
	return s.entries.InsertNightEntry(ctx, NightEntryRow{SessionID: sess.ID, Date: date, UserID: v.UserID(), NoteID: id})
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
const tonightWindow = 12 * time.Hour

func (s *nightEntryService) Tonight(ctx context.Context, campaignID string, v permissions.Viewer, now time.Time) (*NightTonight, error) {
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
	type night struct {
		sess  Session
		date  string
		start time.Time
	}
	var started, ahead []night
	for _, sess := range append(planned, played...) {
		for _, d := range occurrenceDates(sess, from, to) {
			start, ok := nightStart(d, strPtrVal(sess.ScheduledTime), strPtrVal(sess.ScheduledTZ))
			if !ok {
				continue
			}
			switch {
			case !now.Before(start) && now.Sub(start) < tonightWindow:
				started = append(started, night{sess, d, start})
			case now.Before(start) && start.In(zoneOf(strPtrVal(sess.ScheduledTZ))).Format("2006-01-02") == now.In(zoneOf(strPtrVal(sess.ScheduledTZ))).Format("2006-01-02"):
				ahead = append(ahead, night{sess, d, start})
			}
		}
	}
	// The night under way first, newest first; then the next one today.
	sort.SliceStable(started, func(i, j int) bool { return started[i].start.After(started[j].start) })
	sort.SliceStable(ahead, func(i, j int) bool { return ahead[i].start.Before(ahead[j].start) })
	for _, n := range append(started, ahead...) {
		rows, err := s.entries.ListNightEntries(ctx, n.sess.ID, n.date)
		if err != nil {
			return nil, err
		}
		if id, err := s.ownEntry(ctx, n.sess.CampaignID, v, rows); err != nil {
			return nil, err
		} else if id != "" {
			continue
		}
		return &NightTonight{SessionID: n.sess.ID, Date: n.date, Name: n.sess.Name, Time: strPtrVal(n.sess.ScheduledTime)}, nil
	}
	return nil, nil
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
	return s.entries.MoveNightEntriesFrom(ctx, fromSessionID, toSessionID, fromDate)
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
	ids := make([]string, 0, len(rows))
	owner := make(map[string]string, len(rows))
	for _, r := range rows {
		ids = append(ids, r.NoteID)
		owner[r.NoteID] = r.UserID
	}
	var list []NightNote
	if len(ids) > 0 {
		if list, err = s.journal.ReadableEntries(ctx, sess.CampaignID, v, ids); err != nil {
			return nil, err
		}
	}
	// A note is the night's entry only while its writer still owns it.
	kept := list[:0]
	for _, n := range list {
		if n.AuthorID == owner[n.ID] {
			kept = append(kept, n)
		}
	}
	list = kept
	uid := v.UserID()
	sort.SliceStable(list, func(i, j int) bool { return list[i].AuthorID == uid && list[j].AuthorID != uid })
	out := &NightNotes{Entries: make([]NightEntryView, 0, len(list))}
	for _, n := range list {
		out.Entries = append(out.Entries, NightEntryView{ID: n.ID, Title: n.Title, AuthorID: n.AuthorID, Audience: n.Audience})
		out.HasEntry = out.HasEntry || (uid != "" && n.AuthorID == uid)
	}
	out.CanStart = !out.HasEntry && getsEntries(v) && nightIsOn(sess)
	start, _ := nightStart(date, strPtrVal(sess.ScheduledTime), strPtrVal(sess.ScheduledTZ))
	if !seesDM(v) || now.Before(start) {
		return out, nil
	}
	out.CheckIn, err = s.checkIn(ctx, sess, date, v, list)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// checkIn lists the pages named in the night's entries or linked to the
// night as mentioned, each with the DM's answer if there is one. Pages
// linked as encountered or key are already in Last seen, so they are not
// asked about.
func (s *nightEntryService) checkIn(ctx context.Context, sess *Session, date string, v permissions.Viewer, list []NightNote) ([]CheckInPerson, error) {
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
