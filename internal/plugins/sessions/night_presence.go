package sessions

// Who was at a night. A member's answer for that date is taken at its word
// (accepted means there) until whoever runs the night corrects it. Only the
// corrections are stored, and the answers themselves are never changed.

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// PresenceCorrection is one stored correction.
type PresenceCorrection struct {
	Date     string // YYYY-MM-DD
	UserID   string
	WasThere bool
	SetBy    string
}

// PresenceRecords holds the answers and corrections of some game nights.
type PresenceRecords struct {
	// answers and corrections are keyed by nightKey, then user id.
	answers     map[string]map[string]string
	corrections map[string]map[string]bool
}

// There reports whether the member was at the night.
func (p PresenceRecords) There(sessionID, date, userID string) bool {
	k := nightKey(sessionID, date)
	if was, ok := p.corrections[k][userID]; ok {
		return was
	}
	return p.answers[k][userID] == RSVPAccepted
}

// Away reports whether the member was not there and it is known: a correction
// saying so, or their own "can't make it" with no correction.
func (p PresenceRecords) Away(sessionID, date, userID string) bool {
	k := nightKey(sessionID, date)
	if was, ok := p.corrections[k][userID]; ok {
		return !was
	}
	return p.answers[k][userID] == RSVPDeclined
}

// NightPresenceStore reads and writes who was at nights.
type NightPresenceStore interface {
	// Records reads the listed game nights of one campaign, every date.
	Records(ctx context.Context, campaignID string, sessionIDs []string) (PresenceRecords, error)
	// Save replaces the corrections of the listed members for the night
	// resolved as target, keeping only those that differ from their answers.
	Save(ctx context.Context, sessionID string, night NightTarget, date string, there map[string]bool, setBy string) error
	// List returns a game night's corrections, for a backup.
	List(ctx context.Context, sessionID string) ([]PresenceCorrection, error)
	// Restore puts a backup's correction back.
	Restore(ctx context.Context, sessionID string, c PresenceCorrection) error
}

// NightPresenceRepo is the NightPresenceStore over the database.
type NightPresenceRepo struct {
	db *sql.DB
}

// NewNightPresence creates the store.
func NewNightPresence(db *sql.DB) *NightPresenceRepo { return &NightPresenceRepo{db: db} }

// Records implements NightPresenceStore.
func (r *NightPresenceRepo) Records(ctx context.Context, campaignID string, sessionIDs []string) (PresenceRecords, error) {
	out := PresenceRecords{answers: map[string]map[string]string{}, corrections: map[string]map[string]bool{}}
	if len(sessionIDs) == 0 {
		return out, nil
	}
	in := placeholders(len(sessionIDs))
	args := []any{campaignID}
	for _, id := range sessionIDs {
		args = append(args, id)
	}
	answer := func(sid, date, uid, status string) {
		k := nightKey(sid, date)
		if out.answers[k] == nil {
			out.answers[k] = map[string]string{}
		}
		out.answers[k][uid] = status
	}
	// A single night's answer is its attendee row. A series, and a dated
	// record left from one, answer per date.
	err := r.each(ctx,
		`SELECT a.session_id, DATE_FORMAT(s.scheduled_date, '%Y-%m-%d'), a.user_id, a.status
		 FROM session_attendees a INNER JOIN sessions s ON s.id = a.session_id
		 WHERE s.campaign_id = ? AND s.is_recurring = 0 AND s.scheduled_date IS NOT NULL AND s.id IN (`+in+`)`,
		args, func(rows *sql.Rows) error {
			var sid, date, uid, status string
			if err := rows.Scan(&sid, &date, &uid, &status); err != nil {
				return err
			}
			answer(sid, date, uid, status)
			return nil
		})
	if err != nil {
		return out, fmt.Errorf("reading answers for who was there: %w", err)
	}
	err = r.each(ctx,
		`SELECT o.session_id, DATE_FORMAT(o.occurrence_date, '%Y-%m-%d'), o.user_id, o.status
		 FROM session_occurrence_rsvps o INNER JOIN sessions s ON s.id = o.session_id
		 WHERE s.campaign_id = ? AND (s.is_recurring = 1 OR NOT (o.occurrence_date <=> s.scheduled_date))
		   AND s.id IN (`+in+`)`,
		args, func(rows *sql.Rows) error {
			var sid, date, uid, status string
			if err := rows.Scan(&sid, &date, &uid, &status); err != nil {
				return err
			}
			answer(sid, date, uid, status)
			return nil
		})
	if err != nil {
		return out, fmt.Errorf("reading per-night answers for who was there: %w", err)
	}
	err = r.each(ctx,
		`SELECT p.session_id, DATE_FORMAT(p.night_date, '%Y-%m-%d'), p.user_id, p.was_there
		 FROM session_night_presence p INNER JOIN sessions s ON s.id = p.session_id
		 WHERE s.campaign_id = ? AND s.id IN (`+in+`)`,
		args, func(rows *sql.Rows) error {
			var sid, date, uid string
			var was bool
			if err := rows.Scan(&sid, &date, &uid, &was); err != nil {
				return err
			}
			k := nightKey(sid, date)
			if out.corrections[k] == nil {
				out.corrections[k] = map[string]bool{}
			}
			out.corrections[k][uid] = was
			return nil
		})
	if err != nil {
		return out, fmt.Errorf("reading corrections to who was there: %w", err)
	}
	return out, nil
}

func (r *NightPresenceRepo) each(ctx context.Context, q string, args []any, scan func(*sql.Rows) error) error {
	rows, err := r.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Save implements NightPresenceStore.
func (r *NightPresenceRepo) Save(ctx context.Context, sessionID string, night NightTarget, date string, there map[string]bool, setBy string) error {
	return writeNight(ctx, r.db, sessionID, night, func(tx *sql.Tx, _ string) error {
		q := `SELECT user_id, status FROM session_occurrence_rsvps WHERE session_id = ? AND occurrence_date = ?`
		args := []any{sessionID, date}
		if !night.recurring && date == night.own {
			q, args = `SELECT user_id, status FROM session_attendees WHERE session_id = ?`, args[:1]
		}
		rows, err := tx.QueryContext(ctx, q, args...)
		if err != nil {
			return fmt.Errorf("reading a night's answers: %w", err)
		}
		defer rows.Close()
		accepted := map[string]bool{}
		for rows.Next() {
			var uid, status string
			if err := rows.Scan(&uid, &status); err != nil {
				return fmt.Errorf("scanning a night's answer: %w", err)
			}
			accepted[uid] = status == RSVPAccepted
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("reading a night's answers: %w", err)
		}
		rows.Close()
		now := time.Now().UTC()
		for uid, was := range there {
			if was == accepted[uid] {
				_, err = tx.ExecContext(ctx,
					`DELETE FROM session_night_presence WHERE session_id = ? AND night_date = ? AND user_id = ?`,
					sessionID, date, uid)
			} else {
				_, err = tx.ExecContext(ctx,
					`INSERT INTO session_night_presence (session_id, night_date, user_id, was_there, set_by, updated_at)
					 VALUES (?, ?, ?, ?, ?, ?)
					 ON DUPLICATE KEY UPDATE was_there = VALUES(was_there), set_by = VALUES(set_by), updated_at = VALUES(updated_at)`,
					sessionID, date, uid, was, setBy, now)
			}
			if err != nil {
				return fmt.Errorf("saving who was there: %w", err)
			}
		}
		return nil
	})
}

// List implements NightPresenceStore.
func (r *NightPresenceRepo) List(ctx context.Context, sessionID string) ([]PresenceCorrection, error) {
	var out []PresenceCorrection
	err := r.each(ctx,
		`SELECT DATE_FORMAT(night_date, '%Y-%m-%d'), user_id, was_there, set_by
		 FROM session_night_presence WHERE session_id = ? ORDER BY night_date, user_id`,
		[]any{sessionID}, func(rows *sql.Rows) error {
			var p PresenceCorrection
			if err := rows.Scan(&p.Date, &p.UserID, &p.WasThere, &p.SetBy); err != nil {
				return err
			}
			out = append(out, p)
			return nil
		})
	if err != nil {
		return nil, fmt.Errorf("listing who was there: %w", err)
	}
	return out, nil
}

// Restore implements NightPresenceStore.
func (r *NightPresenceRepo) Restore(ctx context.Context, sessionID string, c PresenceCorrection) error {
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO session_night_presence (session_id, night_date, user_id, was_there, set_by, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE was_there = VALUES(was_there)`,
		sessionID, c.Date, c.UserID, c.WasThere, c.SetBy, time.Now().UTC()); err != nil {
		return fmt.Errorf("restoring who was there: %w", err)
	}
	return nil
}

// moveNightPresence takes one night's corrections to another night. Whatever
// the target held before is from an earlier move and gives way.
func moveNightPresence(ctx context.Context, tx *sql.Tx, fromID, fromDate, toID, toDate string) error {
	if fromDate == "" || toDate == "" || (fromID == toID && fromDate == toDate) {
		return nil
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM session_night_presence WHERE session_id = ? AND night_date = ?`, toID, toDate); err != nil {
		return fmt.Errorf("clearing who was there: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE session_night_presence SET session_id = ?, night_date = ? WHERE session_id = ? AND night_date = ?`,
		toID, toDate, fromID, fromDate); err != nil {
		return fmt.Errorf("moving who was there: %w", err)
	}
	return nil
}

// setPresence records who was at one night. today is the writer's own date;
// members are everyone in the campaign, and there those of them who came.
func setPresence(ctx context.Context, svc SessionService, store NightPresenceStore, sessionID string,
	load func() (*Session, error), date, today, setBy string, members, there []string) error {
	if !isPlainDate(date) {
		return apperror.NewBadRequest("date must look like 2026-12-24")
	}
	if date > today {
		return apperror.NewBadRequest("that night hasn't happened yet")
	}
	came := make(map[string]bool, len(members))
	for _, id := range members {
		came[id] = false
	}
	for _, id := range there {
		if _, ok := came[id]; !ok {
			return apperror.NewBadRequest("only members of the campaign can be at a game night")
		}
		came[id] = true
	}
	return saveNight(func() (NightTarget, error) {
		s, err := load()
		if err != nil {
			return NightTarget{}, err
		}
		if s.Status == StatusCancelled {
			return NightTarget{}, apperror.NewBadRequest("a cancelled game night has nobody at it")
		}
		night, err := svc.ResolveNight(ctx, s, date)
		if err != nil {
			return NightTarget{}, err
		}
		if night.Slot == "" && movedAway(s) {
			return NightTarget{}, apperror.NewBadRequest(movedAwayMessage)
		}
		return targetOf(s, date), nil
	}, func(target NightTarget) error {
		return store.Save(ctx, sessionID, target, date, came, setBy)
	})
}

// SetNightPresence wires who was at each night. Without it the logbook says
// nothing about it and none can be corrected.
func (h *Handler) SetNightPresence(p NightPresenceStore) { h.presence = p }

// SetPresenceAPI records who was at one night.
// PUT /campaigns/:id/sessions/:sid/presence  {"date": "YYYY-MM-DD", "there": ["user id"]}
func (h *Handler) SetPresenceAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	session, err := h.requireSessionInCampaign(c, c.Param("sid"), cc.Campaign.ID)
	if err != nil {
		return err
	}
	if h.presence == nil || h.memberLister == nil {
		return apperror.NewNotFound("page not found")
	}
	var req struct {
		Date  string    `json:"date"`
		There *[]string `json:"there"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil || req.There == nil {
		return apperror.NewBadRequest("date and there are required")
	}
	ctx := c.Request().Context()
	list, err := h.memberLister.ListMembers(ctx, cc.Campaign.ID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	members := make([]string, 0, len(list))
	for _, m := range list {
		members = append(members, m.UserID)
	}
	userID := auth.GetUserID(c)
	today := time.Now().In(timeutil.LoadLocation(h.resolveViewerTZ(c, userID))).Format("2006-01-02")
	// The first accept uses the night already loaded; a second reads it again.
	loaded := session
	err = setPresence(ctx, h.svc, h.presence, session.ID, func() (*Session, error) {
		if s := loaded; s != nil {
			loaded = nil
			return s, nil
		}
		return h.requireSessionInCampaign(c, session.ID, cc.Campaign.ID)
	}, req.Date, today, userID, members, *req.There)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}
