package sessions

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

// NightRecords answers what the nights say about a campaign's story: which
// were played and who missed them, which are still planned, and when each page
// was last seen.
type NightRecords interface {
	// PlayedNights lists the nights marked played, oldest first.
	PlayedNights(ctx context.Context, campaignID string) ([]PlayedNight, error)
	// PlannedNights lists the nights still planned, earliest first. It reaches
	// back a few weeks, because a night often waits to be marked played.
	PlannedNights(ctx context.Context, campaignID string, now time.Time) ([]PlannedNight, error)
	// LastSeenAmong gives the latest day a record says the party saw each
	// page, by the same rules as SeenPages. Pages never seen are left out.
	LastSeenAmong(ctx context.Context, campaignID string, entityIDs []string) (map[string]string, error)
}

// PlayedNight is one night marked played.
type PlayedNight struct {
	Date string
	// Declined holds the members whose answer was no.
	Declined map[string]bool
}

// PlannedNight is one night still planned.
type PlannedNight struct {
	SessionID string
	Date      string
	Recurring bool
	// At is its start, or the end of the day without a start time.
	At time.Time
}

// unmarkedNightDays is how long a night nobody marked played still counts as
// planned.
const unmarkedNightDays = 30

type nightRecords struct {
	db   *sql.DB
	repo SessionRepository
}

// NewNightRecords creates the reader.
func NewNightRecords(db *sql.DB) NightRecords {
	return &nightRecords{db: db, repo: NewSessionRepository(db)}
}

// A repeating night marked played stands for its own date, and its answers are
// kept per night; a one-off night's are on the session.
func (r *nightRecords) PlayedNights(ctx context.Context, campaignID string) ([]PlayedNight, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT s.id, DATE_FORMAT(s.scheduled_date, '%Y-%m-%d'), COALESCE(a.user_id, o.user_id, '')
		FROM sessions s
		LEFT JOIN session_attendees a ON s.is_recurring = 0 AND a.session_id = s.id AND a.status = ?
		LEFT JOIN session_occurrence_rsvps o ON s.is_recurring = 1 AND o.session_id = s.id
		      AND o.occurrence_date = s.scheduled_date AND o.status = ?
		WHERE s.campaign_id = ? AND s.deleted_at IS NULL AND s.status = ? AND s.scheduled_date IS NOT NULL
		ORDER BY s.scheduled_date, s.id`, RSVPDeclined, RSVPDeclined, campaignID, StatusCompleted)
	if err != nil {
		return nil, fmt.Errorf("listing played nights: %w", err)
	}
	defer rows.Close()
	var out []PlayedNight
	last := ""
	for rows.Next() {
		var id, date, user string
		if err := rows.Scan(&id, &date, &user); err != nil {
			return nil, fmt.Errorf("scanning played night: %w", err)
		}
		if id != last {
			out, last = append(out, PlayedNight{Date: date, Declined: map[string]bool{}}), id
		}
		if user != "" {
			out[len(out)-1].Declined[user] = true
		}
	}
	return out, rows.Err()
}

func (r *nightRecords) PlannedNights(ctx context.Context, campaignID string, now time.Time) ([]PlannedNight, error) {
	from := now.UTC().AddDate(0, 0, -unmarkedNightDays).Format("2006-01-02")
	to := now.UTC().AddDate(0, 0, nextNightWindowDays).Format("2006-01-02")
	list, err := r.repo.ListByDateRange(ctx, campaignID, from, to)
	if err != nil {
		return nil, fmt.Errorf("listing planned nights: %w", err)
	}
	var out []PlannedNight
	for _, s := range list {
		for _, d := range occurrenceDates(s, from, to) {
			if at, ok := nightInstant(d, strPtrVal(s.ScheduledTime), strPtrVal(s.ScheduledTZ)); ok {
				out = append(out, PlannedNight{SessionID: s.ID, Date: d, Recurring: s.IsRecurring, At: at})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out, nil
}

func (r *nightRecords) LastSeenAmong(ctx context.Context, campaignID string, entityIDs []string) (map[string]string, error) {
	out := map[string]string{}
	if len(entityIDs) == 0 {
		return out, nil
	}
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(entityIDs)), ", ")
	args := make([]any, 0, 2*len(entityIDs)+2)
	for range 2 {
		args = append(args, campaignID)
		for _, id := range entityIDs {
			args = append(args, id)
		}
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT entity_id, DATE_FORMAT(MAX(seen_on), '%Y-%m-%d') FROM (
			SELECT ns.entity_id, ns.occurrence_date AS seen_on FROM session_night_sightings ns
			INNER JOIN sessions s ON s.id = ns.session_id AND s.deleted_at IS NULL
			WHERE s.campaign_id = ? AND ns.state = 'seen' AND ns.entity_id IN (`+marks+`)
			UNION ALL
			SELECT se.entity_id, s.scheduled_date FROM session_entities se
			INNER JOIN sessions s ON s.id = se.session_id AND s.deleted_at IS NULL
			WHERE s.campaign_id = ? AND s.status = 'completed' AND s.scheduled_date IS NOT NULL
			  AND se.role IN ('encountered', 'key') AND se.entity_id IN (`+marks+`)
			  AND NOT EXISTS (SELECT 1 FROM session_night_sightings n
			                  WHERE n.session_id = se.session_id AND n.entity_id = se.entity_id AND n.state = 'not_seen')
		) seen GROUP BY entity_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing when pages were seen: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, date string
		if err := rows.Scan(&id, &date); err != nil {
			return nil, fmt.Errorf("scanning when a page was seen: %w", err)
		}
		out[id] = date
	}
	return out, rows.Err()
}
