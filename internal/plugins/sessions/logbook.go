package sessions

// The logbook: every game night's recap on one reading page, oldest first,
// beside a rail of dates. Recaps are written on the nights themselves; a
// played night without one holds a quiet place in the story. One night can be
// open, with what its reader may do there. The Journal is each person's own
// notes and is read only for what they put on a night.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// LogbookNight is one night with a recap, as stored: the recap still holds
// whatever its readers may not see, so it goes through serveRecap before it
// is drawn.
type LogbookNight struct {
	ID        string
	Name      string
	Date      string // YYYY-MM-DD, "" for a night with no real date
	RecapHTML string
	// Declined is the reader's own answer for that night, never anyone else's.
	Declined bool
	// PageIDs are the pages linked to the night by hand.
	PageIDs []string
	// PictureID is the media id of the picture that opens the night, "" for none.
	PictureID string
	// Slot is the night's dated record, "" for the row's own.
	Slot string
	// Repeats marks a series, whose links name the date.
	Repeats bool
}

// LogbookSource reads a campaign's written-up nights.
type LogbookSource interface {
	// Nights is all of them, oldest first. userID is the reader, for their
	// own answers.
	Nights(ctx context.Context, campaignID, userID string) ([]LogbookNight, error)
	// Recent is the newest limit of those dated before `before`, newest first,
	// with only the fields that say which night it is and what was written.
	Recent(ctx context.Context, campaignID, before string, limit int) ([]LogbookNight, error)
}

// LogbookPage is one page named beside a night.
type LogbookPage struct {
	Name  string
	ID    string
	Kind  string
	Image string // media id, "" for none
}

// LogbookPageSource names the pages of ids that this reader may open, keyed by
// id. A page they can't see is absent.
type LogbookPageSource interface {
	LogbookPages(ctx context.Context, campaignID string, ids []string, role int, userID string) (map[string]LogbookPage, error)
}

// SetLogbook wires the logbook's readers. Without them the page answers 404.
func (h *Handler) SetLogbook(nights LogbookSource, pages LogbookPageSource) {
	h.logbook, h.logbookPages = nights, pages
}

// LogbookReader is the LogbookSource over the database. Like SinceReader it is
// not part of SessionService, so that interface's fakes need no new method.
type LogbookReader struct {
	db *sql.DB
}

// NewLogbookReader creates the reader.
func NewLogbookReader(db *sql.DB) *LogbookReader { return &LogbookReader{db: db} }

// Nights lists every kept night with a recap, a series' own date and each of
// its other written dates being separate nights. Cancelling a game on one date
// takes that night out; cancelling a repeating one ends it, and the nights
// already written stay in the story. A night with
// no real date sorts by the day it was made, so an undated one keeps its place
// in the story. Each night's answer is the reader's for that date.
func (r *LogbookReader) Nights(ctx context.Context, campaignID, userID string) ([]LogbookNight, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT s.id, s.name, s.scheduled_date AS night, '' AS slot, s.is_recurring, s.recap_html,
		        COALESCE(s.picture_id, ''),
		        COALESCE(CASE WHEN s.is_recurring THEN o.status ELSE a.status END, ''), p.was_there, s.created_at
		 FROM sessions s
		 LEFT JOIN session_attendees a ON a.session_id = s.id AND a.user_id = ?
		 LEFT JOIN session_occurrence_rsvps o
		        ON o.session_id = s.id AND o.user_id = ? AND o.occurrence_date = s.scheduled_date
		 LEFT JOIN session_night_presence p
		        ON p.session_id = s.id AND p.user_id = ? AND p.night_date = s.scheduled_date
		 WHERE s.campaign_id = ? AND s.deleted_at IS NULL AND (s.status <> ? OR s.is_recurring)
		   AND s.recap_html IS NOT NULL AND s.recap_html <> ''
		 UNION ALL
		 SELECT s.id, s.name, n.night_date, DATE_FORMAT(n.night_date, '%Y-%m-%d'), s.is_recurring, n.recap_html,
		        COALESCE(n.picture_id, ''), COALESCE(o.status, ''), p.was_there, s.created_at
		 FROM session_night_recaps n
		 INNER JOIN sessions s ON s.id = n.session_id
		 LEFT JOIN session_occurrence_rsvps o
		        ON o.session_id = s.id AND o.user_id = ? AND o.occurrence_date = n.night_date
		 LEFT JOIN session_night_presence p
		        ON p.session_id = s.id AND p.user_id = ? AND p.night_date = n.night_date
		 WHERE s.campaign_id = ? AND s.deleted_at IS NULL
		   AND n.recap_html IS NOT NULL AND n.recap_html <> ''`+
			// A union orders by its output columns only.
			` ORDER BY COALESCE(night, DATE(created_at)), created_at, id, slot`,
		userID, userID, userID, campaignID, StatusCancelled, userID, userID, campaignID)
	if err != nil {
		return nil, fmt.Errorf("reading the logbook's nights: %w", err)
	}
	defer rows.Close()
	var out []LogbookNight
	at := map[string][]int{}
	for rows.Next() {
		var n LogbookNight
		var date sql.NullString
		var answer string
		var made time.Time
		var was sql.NullBool
		if err := rows.Scan(&n.ID, &n.Name, &date, &n.Slot, &n.Repeats, &n.RecapHTML, &n.PictureID, &answer, &was, &made); err != nil {
			return nil, fmt.Errorf("scanning a logbook night: %w", err)
		}
		// A DATE arrives as RFC 3339 when parseTime is on.
		if len(date.String) >= 10 {
			n.Date = date.String[:10]
		}
		n.Declined = answer == RSVPDeclined
		if was.Valid {
			n.Declined = !was.Bool
		}
		at[n.ID] = append(at[n.ID], len(out))
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the logbook's nights: %w", err)
	}
	if len(out) == 0 {
		return nil, nil
	}

	links, err := r.db.QueryContext(ctx,
		`SELECT se.session_id, se.entity_id FROM session_entities se
		 INNER JOIN sessions s ON s.id = se.session_id
		 WHERE s.campaign_id = ? ORDER BY se.id`, campaignID)
	if err != nil {
		return nil, fmt.Errorf("reading the logbook's linked pages: %w", err)
	}
	defer links.Close()
	for links.Next() {
		var sid, eid string
		if err := links.Scan(&sid, &eid); err != nil {
			return nil, fmt.Errorf("scanning a logbook link: %w", err)
		}
		// Pages are linked to the game night, so each of its dates names them.
		for _, i := range at[sid] {
			out[i].PageIDs = append(out[i].PageIDs, eid)
		}
	}
	return out, links.Err()
}

// Recent reads the same nights as Nights, the dated ones only, without
// answers, pictures or linked pages.
func (r *LogbookReader) Recent(ctx context.Context, campaignID, before string, limit int) ([]LogbookNight, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT s.id, s.name, s.scheduled_date AS night, '' AS slot, s.recap_html, s.created_at
		 FROM sessions s
		 WHERE s.campaign_id = ? AND s.deleted_at IS NULL AND (s.status <> ? OR s.is_recurring)
		   AND s.recap_html IS NOT NULL AND s.recap_html <> '' AND s.scheduled_date < ?
		 UNION ALL
		 SELECT s.id, s.name, n.night_date, DATE_FORMAT(n.night_date, '%Y-%m-%d'), n.recap_html, s.created_at
		 FROM session_night_recaps n
		 INNER JOIN sessions s ON s.id = n.session_id
		 WHERE s.campaign_id = ? AND s.deleted_at IS NULL
		   AND n.recap_html IS NOT NULL AND n.recap_html <> '' AND n.night_date < ?
		 ORDER BY night DESC, created_at DESC, id, slot LIMIT ?`,
		campaignID, StatusCancelled, before, campaignID, before, limit)
	if err != nil {
		return nil, fmt.Errorf("reading the latest written nights: %w", err)
	}
	defer rows.Close()
	var out []LogbookNight
	for rows.Next() {
		var n LogbookNight
		var date sql.NullString
		var made time.Time
		if err := rows.Scan(&n.ID, &n.Name, &date, &n.Slot, &n.RecapHTML, &made); err != nil {
			return nil, fmt.Errorf("scanning a written night: %w", err)
		}
		if len(date.String) >= 10 {
			n.Date = date.String[:10]
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the latest written nights: %w", err)
	}
	return out, nil
}

// DeclinedOn is whether the member was away from one night: a correction to who
// was there, else their "can't make it" for that date of a series, or for a
// single night its own answer.
func (r *LogbookReader) DeclinedOn(ctx context.Context, sessionID, date, userID string) (bool, error) {
	var answer string
	var was sql.NullBool
	err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(CASE WHEN s.is_recurring THEN o.status ELSE a.status END, ''), p.was_there
		 FROM sessions s
		 LEFT JOIN session_attendees a ON a.session_id = s.id AND a.user_id = ?
		 LEFT JOIN session_occurrence_rsvps o
		        ON o.session_id = s.id AND o.user_id = ? AND o.occurrence_date = ?
		 LEFT JOIN session_night_presence p
		        ON p.session_id = s.id AND p.user_id = ? AND p.night_date = ?
		 WHERE s.id = ? AND s.deleted_at IS NULL`,
		userID, userID, date, userID, date, sessionID).Scan(&answer, &was)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading an answer for a night: %w", err)
	}
	if was.Valid {
		return !was.Bool, nil
	}
	return answer == RSVPDeclined, nil
}

// logbookEntry is one night as the page draws it.
type logbookEntry struct {
	ID string
	// Anchor is the night's place on the page; Href the address that opens it.
	Anchor, Href string
	Name         string
	Date         string // YYYY-MM-DD, empty when the night has none
	Form         timeutil.DateForm
	Away         bool
	HTML         string
	Pages        []LogbookPage
	// Picture is a media id the whole table may open, "" for none.
	Picture string
	// ByDate is how the date is written when it heads the night, "" when the
	// name does.
	ByDate timeutil.DateForm
	// Unwritten is a played night with no recap; WriteHref is where this
	// reader may write it, "" if they may not.
	Unwritten bool
	WriteHref string

	// Slot is the night's dated record, "" for the row's own.
	Slot string
	// Open marks a night drawn with what its reader may do there; Asked the one
	// the address names.
	Open, Asked bool
	// Writing swaps the recap for the editor.
	Writing   bool
	Cancelled bool
	// Ahead is a night with no story yet to tell: still to come, undated or
	// cancelled. Next marks the campaign's coming night, and Wait says how far
	// off a night still to come is.
	Ahead, Next bool
	Wait        string
	// Current marks a night that has begun and is not over, or is today's;
	// Ongoing one still going. stored is that something is written for it,
	// seen by this reader or not.
	Current, Ongoing, stored bool
	// Margin is what the party wrote on the night that this reader may see,
	// and their own private lines, oldest first.
	Margin []NightItem
	// There is every member with whether they were at the night, nil for one
	// that has not happened.
	There []logbookPerson
	// Coming is the roster and the reader's own answer for a night that still
	// takes answers or is still ahead.
	Coming *GameNight
	// Detail is set for an open night only.
	Detail *logbookDetail

	// pageIDs are the pages the served text names, then those linked by hand;
	// roles words how a page was linked, where that says something.
	pageIDs []string
	roles   map[string]string
}

// logbookPerson is one member and whether they were at a night.
type logbookPerson struct {
	UserID, Name string
	There        bool
}

// logbookDetail is what heads an open night besides its name.
type logbookDetail struct {
	// When is the date and time in the reader's zone, "" for a night with no
	// real date, which DateNote words instead.
	When     string
	DateNote NightDateNote
	Summary  string
	// Repeats words a series' rule, "" for a single night.
	Repeats     string
	CreatorName string
	Status      string
	// LevelUp asks whoever runs the game whether to level the party.
	LevelUp bool
	// LookBackCount and LookBackURL are the calendar events waiting for the
	// owner now the night is over (LookBackFinder); 0 shows nothing.
	LookBackCount int
	LookBackURL   string
	// LineDate is the date this reader may write lines and start an entry on,
	// "" when they may not.
	LineDate string
	// AnswersOpen offers the reader Going, Maybe and Can't; AnswerDate names
	// the night of a series they answer about.
	AnswersOpen bool
	AnswerDate  string
	// Tools is nil for a reader with nothing to run here.
	Tools *logbookTools
	// Kept are sentences from the evening, offered beside the recap while its
	// Director writes it. They are in the recap only once used, because every
	// member reads a recap as it is saved.
	Kept []string
}

// logbookTools is what a Scribe or co-Director may do on an open night. Each
// flag follows the role its route asks for.
type logbookTools struct {
	// SessionURL takes PUT (edit, Mark complete, set the date) and DELETE.
	SessionURL string
	// RecapURL and PictureURL carry the night's date query.
	RecapURL, PictureURL, PresenceURL string
	// Query is that "?date=..." alone, "" when the night is the row's only one.
	Query string
	// CanWrite opens the recap editor; Locked means parts are hidden from this
	// writer, so it is read only.
	CanWrite, Locked bool
	// Picture is the night's picture box, set when CanWrite.
	Picture                        nightPictureView
	CanEdit, CanTrash, CanComplete bool
	// TrashAsk is asked before the Trash takes more than the night shown: every
	// date of its game. Empty for a night that is the row's only one.
	TrashAsk string
	// Completes labels the date Mark complete completes (the row's own) when
	// that is not the night shown.
	Completes                      string
	CanSetRealDate, CanSetPresence bool
	// EveningURL is where the Director reads and ends this night; "" for
	// anyone else, and for a night that can't have been played.
	EveningURL string
	// Session is the row, for the edit dialog, without recap or GM notes.
	Session *Session
}

// hasMarginTools reports whether an open night's margin offers anything of its
// own: a line to add, or sentences from the evening.
func (n logbookEntry) hasMarginTools() bool {
	return n.Detail != nil && (n.Detail.LineDate != "" || len(n.Detail.Kept) > 0)
}

// Where the evening stands on an open night.
const (
	eveningNone = iota
	// eveningOpen is a night waiting to be ended: the evening stands over its
	// text, in place of Mark complete, which ending it does too.
	eveningOpen
	// eveningKept is one already played, folded behind a word.
	eveningKept
)

func (t *logbookTools) evening() int {
	switch {
	case t == nil || t.EveningURL == "":
		return eveningNone
	case t.CanComplete && t.Completes == "":
		return eveningOpen
	}
	return eveningKept
}

// label is the night's heading as plain words, for accessible names.
func (e logbookEntry) label() string {
	if d, err := time.Parse("2006-01-02", e.Date); e.ByDate != "" && err == nil {
		return timeutil.FixedDate(d, e.ByDate)
	}
	return e.Name
}

// logbookView is what the page draws.
type logbookView struct {
	CampaignID   string
	CampaignName string
	Nights       []logbookEntry
	// WriteUp is where an empty book's writer starts: the latest played night.
	WriteUp string
	// CC is the reader's context, which is a player's while viewing as one.
	CC                  *campaigns.CampaignContext
	CSRFToken, ViewerID string
	// WhoSees says who a page revealed from the margin opens to, "" for a
	// reader who may not reveal one.
	WhoSees string
}

// logbookPagesShown caps the names beside one night; the text links the rest.
const logbookPagesShown = 8

// logbookAnchor is a night's place on the page, for links from elsewhere. The
// row's own night keeps the plain id; a series' other dates add theirs.
func logbookAnchor(sessionID, slot string) string {
	if slot != "" {
		return "night-" + sessionID + "-" + slot
	}
	return "night-" + sessionID
}

// logbookHeadingID is the id of the name heading a night.
func logbookHeadingID(anchor string) string { return "lb-h-" + strings.TrimPrefix(anchor, "night-") }

// logbookHref opens the logbook at one night.
func logbookHref(campaignID, sessionID, slot string) string {
	return "/campaigns/" + campaignID + "/logbook#" + logbookAnchor(sessionID, slot)
}

// asReader is the context a recap is served for: the viewer's own, or a
// plain player's for an owner or co-DM who is viewing as a player.
func asReader(c *echo.Context, cc *campaigns.CampaignContext) *campaigns.CampaignContext {
	if !campaigns.ViewingAsPlayer(c, cc) {
		return cc
	}
	pc := *cc
	pc.MemberRole = campaigns.RolePlayer
	pc.IsDmGranted = false
	return &pc
}

// nightForm writes a night's day and month, with the year when it is not this one.
func nightForm(date string, now time.Time) timeutil.DateForm {
	if strings.HasPrefix(date, now.Format("2006-")) {
		return timeutil.DateDay
	}
	return timeutil.DateShort
}

// defaultNightName is the name the planning form starts with.
const defaultNightName = "Game night"

// headedByDate says how a night's date is written when it heads the night in
// place of its name, or "" when the name does: a name left as the form's
// default tells one night from another by nothing.
func headedByDate(name, date string, now time.Time) timeutil.DateForm {
	if !strings.EqualFold(strings.TrimSpace(name), defaultNightName) {
		return ""
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return ""
	}
	if strings.HasPrefix(date, now.Format("2006-")) {
		return timeutil.DateDayLong
	}
	return timeutil.DateLong
}

// placeUnwritten puts the unwritten nights among the written ones by date,
// keeping the written order, so an undated night stays where it was.
func placeUnwritten(written, unwritten []logbookEntry) []logbookEntry {
	out := make([]logbookEntry, 0, len(written)+len(unwritten))
	for _, w := range written {
		for w.Date != "" && len(unwritten) > 0 && unwritten[0].Date < w.Date {
			out, unwritten = append(out, unwritten[0]), unwritten[1:]
		}
		out = append(out, w)
	}
	return append(out, unwritten...)
}

// waitWords says how far off a night is, counting calendar days: "tonight",
// "tomorrow", "in 4 days".
func waitWords(date, today string) string {
	d, err1 := time.Parse("2006-01-02", date)
	t, err2 := time.Parse("2006-01-02", today)
	if err1 != nil || err2 != nil {
		return ""
	}
	switch days := int(d.Sub(t).Hours() / 24); {
	case days < 0:
		return ""
	case days == 0:
		return "tonight"
	case days == 1:
		return "tomorrow"
	default:
		return fmt.Sprintf("in %d days", days)
	}
}

// pickPages is the first pages of ids the reader may see, each once, in the
// order the night names them.
func pickPages(ids []string, pages map[string]LogbookPage) []LogbookPage {
	var out []LogbookPage
	seen := map[string]bool{}
	for _, id := range ids {
		p, ok := pages[id]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		if out = append(out, p); len(out) == logbookPagesShown {
			break
		}
	}
	return out
}

// hasStory reports whether any night has something to read or a place for it;
// without one the page is the introduction and the coming night.
func hasStory(nights []logbookEntry) bool {
	return slices.ContainsFunc(nights, func(e logbookEntry) bool { return !e.Ahead })
}

// showsMargin reports whether a night's side column holds the party's margin,
// which widens it.
func showsMargin(e logbookEntry) bool {
	return len(e.Margin) > 0 || (e.Detail != nil && e.Detail.LineDate != "")
}

// myAnswer is the reader's own answer for a night, "" for none. One given
// before the night moved is owed again, so it is not shown as given.
func myAnswer(n *GameNight) string {
	if n == nil || n.Mine == nil || n.Mine.Recheck {
		return ""
	}
	return n.Mine.Answer
}

// capitalFirst starts a sentence with words written for the middle of one.
func capitalFirst(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
