package sessions

// The logbook: every game night's recap on one reading page, oldest first,
// beside a rail of dates. It only shows recaps already written on the nights
// themselves. The Journal is a different thing (each person's own notes) and
// is not read here.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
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

// LogbookSource reads a campaign's written-up nights, oldest first. userID is
// the reader, for their own answers.
type LogbookSource interface {
	Nights(ctx context.Context, campaignID, userID string) ([]LogbookNight, error)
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

// Nights lists every kept, not cancelled night with a recap, a series' own
// date and each of its other written dates being separate nights. A night with
// no real date sorts by the day it was made, so an undated one keeps its place
// in the story. Each night's answer is the reader's for that date.
func (r *LogbookReader) Nights(ctx context.Context, campaignID, userID string) ([]LogbookNight, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT s.id, s.name, s.scheduled_date AS night, '' AS slot, s.is_recurring, s.recap_html,
		        COALESCE(s.picture_id, ''),
		        COALESCE(CASE WHEN s.is_recurring THEN o.status ELSE a.status END, ''), s.created_at
		 FROM sessions s
		 LEFT JOIN session_attendees a ON a.session_id = s.id AND a.user_id = ?
		 LEFT JOIN session_occurrence_rsvps o
		        ON o.session_id = s.id AND o.user_id = ? AND o.occurrence_date = s.scheduled_date
		 WHERE s.campaign_id = ? AND s.deleted_at IS NULL AND s.status <> ?
		   AND s.recap_html IS NOT NULL AND s.recap_html <> ''
		 UNION ALL
		 SELECT s.id, s.name, n.night_date, DATE_FORMAT(n.night_date, '%Y-%m-%d'), s.is_recurring, n.recap_html,
		        COALESCE(n.picture_id, ''), COALESCE(o.status, ''), s.created_at
		 FROM session_night_recaps n
		 INNER JOIN sessions s ON s.id = n.session_id
		 LEFT JOIN session_occurrence_rsvps o
		        ON o.session_id = s.id AND o.user_id = ? AND o.occurrence_date = n.night_date
		 WHERE s.campaign_id = ? AND s.deleted_at IS NULL AND s.status <> ?
		   AND n.recap_html IS NOT NULL AND n.recap_html <> ''`+
			// A union orders by its output columns only.
			` ORDER BY COALESCE(night, DATE(created_at)), created_at, id, slot`,
		userID, userID, campaignID, StatusCancelled, userID, campaignID, StatusCancelled)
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
		if err := rows.Scan(&n.ID, &n.Name, &date, &n.Slot, &n.Repeats, &n.RecapHTML, &n.PictureID, &answer, &made); err != nil {
			return nil, fmt.Errorf("scanning a logbook night: %w", err)
		}
		// A DATE arrives as RFC 3339 when parseTime is on.
		if len(date.String) >= 10 {
			n.Date = date.String[:10]
		}
		n.Declined = answer == RSVPDeclined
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

// DeclinedOn is whether the member said they weren't coming on one night: their
// answer for that date of a series, or for a single night its own answer.
func (r *LogbookReader) DeclinedOn(ctx context.Context, sessionID, date, userID string) (bool, error) {
	var answer string
	err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(CASE WHEN s.is_recurring THEN o.status ELSE a.status END, '')
		 FROM sessions s
		 LEFT JOIN session_attendees a ON a.session_id = s.id AND a.user_id = ?
		 LEFT JOIN session_occurrence_rsvps o
		        ON o.session_id = s.id AND o.user_id = ? AND o.occurrence_date = ?
		 WHERE s.id = ? AND s.deleted_at IS NULL`,
		userID, userID, date, sessionID).Scan(&answer)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading an answer for a night: %w", err)
	}
	return answer == RSVPDeclined, nil
}

// logbookEntry is one night as the page draws it.
type logbookEntry struct {
	ID string
	// Anchor is the night's place on the page; Href its own page.
	Anchor, Href string
	Name         string
	Date         string // YYYY-MM-DD, empty when the night has none
	Form         timeutil.DateForm
	Away         bool
	HTML         string
	Pages        []LogbookPage
	// Picture is a media id the whole table may open, "" for none.
	Picture string
}

// logbookNext is the coming night at the foot of the rail.
type logbookNext struct {
	Href string
	Name string
	Date string
	Form timeutil.DateForm
	Wait string
}

// logbookView is what the page draws.
type logbookView struct {
	CampaignID   string
	CampaignName string
	Nights       []logbookEntry
	Next         *logbookNext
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

// Logbook draws the page.
// GET /campaigns/:id/logbook
func (h *Handler) Logbook(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.logbook == nil {
		return apperror.NewNotFound("page not found")
	}
	ctx := c.Request().Context()
	userID := auth.GetUserID(c)
	reader := asReader(c, cc)
	stored, err := h.logbook.Nights(ctx, cc.Campaign.ID, userID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	now := time.Now().In(timeutil.LoadLocation(h.resolveViewerTZ(c, userID)))
	view := logbookView{CampaignID: cc.Campaign.ID, CampaignName: cc.Campaign.Name}

	// Every recap is served to this reader first, and the pages beside a night
	// are taken from what is left, so a page named only in a GM-only passage
	// is not named in the margin either.
	ids := make([][]string, 0, len(stored))
	var all []string
	asked := map[string]bool{}
	shown := map[string]bool{} // game night id and date
	for i := range stored {
		n := &stored[i]
		s := Session{ID: n.ID, CampaignID: cc.Campaign.ID, RecapHTML: &n.RecapHTML}
		h.serveRecap(c, reader, &s)
		if !recapReadable(*s.RecapHTML, SinceViewer{DMTeam: reader.CanAuthorDmOnly()}) {
			continue
		}
		entry := logbookEntry{
			ID: n.ID, Name: n.Name, Date: n.Date, Form: nightForm(n.Date, now), Away: n.Declined, HTML: *s.RecapHTML,
			Anchor: logbookAnchor(n.ID, n.Slot),
			Href:   "/campaigns/" + cc.Campaign.ID + "/sessions/" + n.ID,
		}
		if (n.Repeats || n.Slot != "") && n.Date != "" {
			entry.Href += "?date=" + n.Date
		}
		if h.pictureShows(ctx, cc.Campaign.ID, n.PictureID) {
			entry.Picture = n.PictureID
		}
		view.Nights = append(view.Nights, entry)
		mine := append(sanitize.MentionIDs(*s.RecapHTML), n.PageIDs...)
		ids = append(ids, mine)
		for _, id := range mine {
			if !asked[id] {
				asked[id] = true
				all = append(all, id)
			}
		}
		shown[n.ID+"|"+n.Date] = true
	}
	if h.logbookPages != nil && len(all) > 0 {
		pages, err := h.logbookPages.LogbookPages(ctx, cc.Campaign.ID, all, int(reader.VisibilityRole()), userID)
		if err != nil {
			// The names in the margin are a help; the story reads without them.
			slog.Warn("sessions: naming the logbook's pages failed",
				slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		}
		for i := range view.Nights {
			view.Nights[i].Pages = pickPages(ids[i], pages)
		}
	}

	next, err := h.svc.NextGameNight(ctx, cc.Campaign.ID, now)
	if err != nil {
		slog.Warn("sessions: finding the logbook's next night failed",
			slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
	}
	// Tonight's recap may already be written; the night is then in the list.
	if next != nil && !shown[next.SessionID+"|"+next.Date] {
		view.Next = &logbookNext{
			Href: "/campaigns/" + cc.Campaign.ID + "/sessions/" + next.SessionID,
			Name: next.Name,
			Date: next.Date,
			Form: nightForm(next.Date, now),
			Wait: waitWords(next.Date, now.Format("2006-01-02")),
		}
	}
	return middleware.Render(c, http.StatusOK, logbookPage(view))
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
