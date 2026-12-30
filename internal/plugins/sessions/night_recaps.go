package sessions

// Which record holds a night's recap and picture. A one-off night, and a
// series on its own date, use the sessions row's columns. Every other date of
// a series has its own session_night_recaps row. recapSlot is the only place
// that decides; every reader and writer goes through it.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// notANightMessage refuses a date the game night has no recap record for.
const notANightMessage = "that date is not one of this game night's dates"

// recapClashMessage refuses a date change that would need one of two written
// recaps to replace the other.
const recapClashMessage = "both this date and the new one already have their own written recap, so the date was not changed"

// DatedRecap is the stored recap and picture of one later night of a series.
// Its recap holds whatever was saved, so it goes through serveRecap before a
// reader sees it.
type DatedRecap struct {
	Date      string // YYYY-MM-DD
	Recap     *string
	RecapHTML *string
	PictureID string // "" for none
}

// NightRecap is the recap of one night of a game night.
type NightRecap struct {
	// Date is the night's date, "" for a night with no real date.
	Date string
	// Slot is "" for the sessions row's own columns, else the date of the
	// session_night_recaps row.
	Slot      string
	Recap     *string
	RecapHTML *string
}

// On is a copy of s that stands for this night: its recap and its date.
func (n NightRecap) On(s *Session) *Session {
	c := *s
	c.Recap, c.RecapHTML = n.Recap, n.RecapHTML
	if n.Date != "" {
		date := n.Date
		c.ScheduledDate = &date
	}
	return &c
}

// recapSlot is the one rule for which record holds a night: "" for the row's
// own columns (no date given, or the row's own date), else the date.
func recapSlot(s *Session, date string) string {
	if date == "" || date == strPtrVal(s.ScheduledDate) {
		return ""
	}
	return date
}

// repeatsOn reports whether s still has later nights of its own. A series
// marked played is one night, its own date.
func repeatsOn(s *Session) bool {
	return s.IsRecurring && s.RecurrenceType != nil && s.Status != StatusCompleted
}

// ResolveNight finds the recap of the night of session on date; "" means the
// row's own date. A date is accepted when it is the row's own, one of the
// series' nights, or already holds a recap (a night the series has since moved
// away from stays readable). session must come from GetSession or FindByID.
func (s *sessionService) ResolveNight(ctx context.Context, session *Session, date string) (NightRecap, error) {
	if date != "" && !isPlainDate(date) {
		return NightRecap{}, apperror.NewBadRequest("date must look like 2026-12-24")
	}
	slot := recapSlot(session, date)
	if slot == "" {
		return NightRecap{Date: strPtrVal(session.ScheduledDate), Recap: session.Recap, RecapHTML: session.RecapHTML}, nil
	}
	stored, err := s.repo.GetNightRecap(ctx, session.ID, slot)
	if err != nil {
		return NightRecap{}, apperror.NewInternal(err)
	}
	if stored != nil {
		return NightRecap{Date: slot, Slot: slot, Recap: stored.Recap, RecapHTML: stored.RecapHTML}, nil
	}
	if !repeatsOn(session) || len(occurrenceDates(*session, slot, slot)) == 0 {
		return NightRecap{}, apperror.NewBadRequest(notANightMessage)
	}
	return NightRecap{Date: slot, Slot: slot}, nil
}

// UpdateNightRecap saves the recap of one night of a game night; date "" is
// the row's own. It cleans the text exactly as UpdateSessionRecap does.
func (s *sessionService) UpdateNightRecap(ctx context.Context, id, date string, recap, recapHTML *string) error {
	if date == "" {
		return s.UpdateSessionRecap(ctx, id, recap, recapHTML)
	}
	session, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	night, err := s.ResolveNight(ctx, session, date)
	if err != nil {
		return err
	}
	if night.Slot == "" {
		return s.UpdateSessionRecap(ctx, id, recap, recapHTML)
	}
	recap, recapHTML = cleanRecap(recap, recapHTML)
	return s.repo.UpsertNightRecap(ctx, id, night.Slot, recap, recapHTML)
}

// RestoreNightRecap puts back a dated recap from a backup. It does not ask
// that the date is still one of the series' nights, because a backup holds
// recaps of nights the series has since moved away from.
func (s *sessionService) RestoreNightRecap(ctx context.Context, id, date string, recap, recapHTML *string) error {
	if !isPlainDate(date) {
		return apperror.NewBadRequest("date must look like 2026-12-24")
	}
	recap, recapHTML = cleanRecap(recap, recapHTML)
	return s.repo.UpsertNightRecap(ctx, id, date, recap, recapHTML)
}

// latestNightIn is the last night of s inside [from, to], "" for none.
func latestNightIn(s Session, from, to string) string {
	// The date walk is capped, so a long-running series is read from near the
	// end of the range first.
	if t, err := time.Parse("2006-01-02", to); err == nil {
		if near := t.AddDate(0, 0, -400).Format("2006-01-02"); near > from {
			if d := occurrenceDates(s, near, to); len(d) > 0 {
				return d[len(d)-1]
			}
		}
	}
	if d := occurrenceDates(s, from, to); len(d) > 0 {
		return d[len(d)-1]
	}
	return ""
}

// pageNight is the night a series' page shows when none is asked for: the
// latest one already begun by today, else "" for the row's own.
func pageNight(s *Session, today string) string {
	if !repeatsOn(s) || s.ScheduledDate == nil {
		return ""
	}
	return latestNightIn(*s, *s.ScheduledDate, today)
}

// recapNightsShown caps the other nights named beside a recap; the logbook
// holds every one.
const recapNightsShown = 8

// otherRecapNights lists, newest first, the nights of s a reader can turn to
// from the one shown: those written up, and for a writer those already begun.
// s must hold the row's own recap, not another night's.
func otherRecapNights(s *Session, shown, today string, canWrite bool) []string {
	own := strPtrVal(s.ScheduledDate)
	set := map[string]bool{}
	if own != "" && (hasRecap(s) || (canWrite && own <= today)) {
		set[own] = true
	}
	for _, n := range s.NightRecaps {
		if n.RecapHTML != nil && strings.TrimSpace(*n.RecapHTML) != "" {
			set[n.Date] = true
		}
	}
	if canWrite && repeatsOn(s) && own != "" {
		if t, err := time.Parse("2006-01-02", today); err == nil {
			from := max(own, t.AddDate(0, 0, -400).Format("2006-01-02"))
			dates := occurrenceDates(*s, from, today)
			for _, d := range dates[max(0, len(dates)-recapNightsShown-1):] {
				set[d] = true
			}
		}
	}
	delete(set, shown)
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	slices.Sort(out)
	slices.Reverse(out)
	return out[:min(len(out), recapNightsShown)]
}

// RecapRekey says a row's own date is changing from Was to Now.
type RecapRekey struct {
	Was, Now string
	// KeepOnDate leaves the own recap on Was as a dated record, for a series,
	// whose row outlives its own night. A one-off night takes its recap along.
	KeepOnDate bool
	// Begun is whether Was has arrived; a picture with no text stays behind
	// only then, since one set ahead of time belongs to the coming night.
	Begun bool
}

// recapRecord is the recap columns as stored, the same in both places.
type recapRecord struct {
	recap, html, picture sql.NullString
	posted               sql.NullTime
}

func (r recapRecord) written() bool {
	return strings.TrimSpace(r.html.String) != "" || strings.TrimSpace(r.recap.String) != ""
}

func (r recapRecord) empty() bool { return !r.written() && !r.picture.Valid }

// mergeRecords joins two records of one night without overwriting written
// text; ok is false when both are written. The written one's picture wins.
func mergeRecords(into, from recapRecord) (recapRecord, bool) {
	if into.written() && from.written() {
		return into, false
	}
	out := into
	if from.written() {
		out.recap, out.html, out.posted = from.recap, from.html, from.posted
		if from.picture.Valid {
			out.picture = from.picture
		}
	} else if !out.picture.Valid {
		out.picture = from.picture
	}
	return out, true
}

func readOwnRecord(ctx context.Context, tx *sql.Tx, id string) (recapRecord, error) {
	var r recapRecord
	err := tx.QueryRowContext(ctx,
		`SELECT recap, recap_html, picture_id, recap_posted_at FROM sessions WHERE id = ? FOR UPDATE`, id).
		Scan(&r.recap, &r.html, &r.picture, &r.posted)
	if err != nil {
		return r, fmt.Errorf("reading a game night's recap: %w", err)
	}
	return r, nil
}

func writeOwnRecord(ctx context.Context, tx *sql.Tx, id string, r recapRecord) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE sessions SET recap = ?, recap_html = ?, picture_id = ?, recap_posted_at = ?, updated_at = ? WHERE id = ?`,
		r.recap, r.html, r.picture, r.posted, time.Now().UTC(), id); err != nil {
		return fmt.Errorf("writing a game night's recap: %w", err)
	}
	return nil
}

func readDatedRecord(ctx context.Context, tx *sql.Tx, id, date string) (recapRecord, bool, error) {
	var r recapRecord
	err := tx.QueryRowContext(ctx,
		`SELECT recap, recap_html, picture_id, recap_posted_at FROM session_night_recaps
		 WHERE session_id = ? AND night_date = ? FOR UPDATE`, id, date).
		Scan(&r.recap, &r.html, &r.picture, &r.posted)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	if err != nil {
		return r, false, fmt.Errorf("reading a night's recap: %w", err)
	}
	return r, true, nil
}

func writeDatedRecord(ctx context.Context, tx *sql.Tx, id, date string, r recapRecord) error {
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO session_night_recaps
		   (session_id, night_date, recap, recap_html, picture_id, recap_posted_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE recap = VALUES(recap), recap_html = VALUES(recap_html),
		   picture_id = VALUES(picture_id), recap_posted_at = VALUES(recap_posted_at), updated_at = VALUES(updated_at)`,
		id, date, r.recap, r.html, r.picture, r.posted, now, now); err != nil {
		return fmt.Errorf("writing a night's recap: %w", err)
	}
	return nil
}

// foldNight moves the dated record of (fromID, date) into toID's own columns.
// When both are written, both are kept where they are.
func foldNight(ctx context.Context, tx *sql.Tx, fromID, date, toID string) error {
	dated, found, err := readDatedRecord(ctx, tx, fromID, date)
	if err != nil || !found {
		return err
	}
	own, err := readOwnRecord(ctx, tx, toID)
	if err != nil {
		return err
	}
	merged, ok := mergeRecords(own, dated)
	if !ok {
		return nil
	}
	if err := writeOwnRecord(ctx, tx, toID, merged); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM session_night_recaps WHERE session_id = ? AND night_date = ?`, fromID, date); err != nil {
		return fmt.Errorf("folding a night's recap: %w", err)
	}
	return nil
}

// applyRekey keeps recaps on their dates while a row's own date changes.
func applyRekey(ctx context.Context, tx *sql.Tx, id string, k RecapRekey) error {
	if k.KeepOnDate && k.Was != "" {
		own, err := readOwnRecord(ctx, tx, id)
		if err != nil {
			return err
		}
		if own.written() || (!own.empty() && k.Begun) {
			dated, found, err := readDatedRecord(ctx, tx, id, k.Was)
			if err != nil {
				return err
			}
			if found {
				merged, ok := mergeRecords(dated, own)
				if !ok {
					return apperror.NewConflict(recapClashMessage)
				}
				own = merged
			}
			if err := writeDatedRecord(ctx, tx, id, k.Was, own); err != nil {
				return err
			}
			if err := writeOwnRecord(ctx, tx, id, recapRecord{}); err != nil {
				return err
			}
		}
	}
	if k.Now == "" {
		return nil
	}
	return foldNight(ctx, tx, id, k.Now, id)
}

// moveNightRecord gives the night at slot of a series to the one-off night
// made in its place.
func moveNightRecord(ctx context.Context, tx *sql.Tx, seriesID, slot, toID string) error {
	if slot != "" {
		return foldNight(ctx, tx, seriesID, slot, toID)
	}
	own, err := readOwnRecord(ctx, tx, seriesID)
	if err != nil || own.empty() {
		return err
	}
	if err := writeOwnRecord(ctx, tx, toID, own); err != nil {
		return err
	}
	return writeOwnRecord(ctx, tx, seriesID, recapRecord{})
}

// inTx runs fn in one transaction.
func (r *sessionRepository) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("starting a transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing: %w", err)
	}
	return nil
}

// HandOnNightRecaps gives the row that continues a series the recaps of the
// nights it now stands for: nextDate's into its own columns, later dates as
// dated records. Earlier dates stay with the played row.
func (r *sessionRepository) HandOnNightRecaps(ctx context.Context, fromID, toID, nextDate string) error {
	return r.inTx(ctx, func(tx *sql.Tx) error {
		if err := foldNight(ctx, tx, fromID, nextDate, toID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE session_night_recaps SET session_id = ? WHERE session_id = ? AND night_date > ?`,
			toID, fromID, nextDate); err != nil {
			return fmt.Errorf("handing on night recaps: %w", err)
		}
		return nil
	})
}

const datedRecapColumns = `DATE_FORMAT(night_date, '%Y-%m-%d'), recap, recap_html, COALESCE(picture_id, '')`

// GetNightRecap returns one dated record, nil when there is none.
func (r *sessionRepository) GetNightRecap(ctx context.Context, sessionID, date string) (*DatedRecap, error) {
	var d DatedRecap
	err := r.db.QueryRowContext(ctx,
		`SELECT `+datedRecapColumns+` FROM session_night_recaps WHERE session_id = ? AND night_date = ?`,
		sessionID, date).Scan(&d.Date, &d.Recap, &d.RecapHTML, &d.PictureID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading a night's recap: %w", err)
	}
	return &d, nil
}

// ListNightRecaps returns a game night's dated records, oldest first.
func (r *sessionRepository) ListNightRecaps(ctx context.Context, sessionID string) ([]DatedRecap, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+datedRecapColumns+` FROM session_night_recaps WHERE session_id = ? ORDER BY night_date`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("listing night recaps: %w", err)
	}
	defer rows.Close()
	var out []DatedRecap
	for rows.Next() {
		var d DatedRecap
		if err := rows.Scan(&d.Date, &d.Recap, &d.RecapHTML, &d.PictureID); err != nil {
			return nil, fmt.Errorf("scanning a night recap: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// UpsertNightRecap saves one dated record's text, stamping recap_posted_at
// the first time it goes from empty to written.
func (r *sessionRepository) UpsertNightRecap(ctx context.Context, sessionID, date string, recap, recapHTML *string) error {
	now := time.Now().UTC()
	// MariaDB assigns left to right, so the stamp is judged before recap_html changes.
	if _, err := r.db.ExecContext(ctx,
		`INSERT INTO session_night_recaps (session_id, night_date, recap, recap_html, recap_posted_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, IF(TRIM(COALESCE(?, '')) <> '', ?, NULL), ?, ?)
		 ON DUPLICATE KEY UPDATE
		   recap_posted_at = IF(TRIM(COALESCE(recap_html, '')) = '' AND TRIM(COALESCE(VALUES(recap_html), '')) <> '', VALUES(updated_at), recap_posted_at),
		   recap = VALUES(recap), recap_html = VALUES(recap_html), updated_at = VALUES(updated_at)`,
		sessionID, date, recap, recapHTML, recapHTML, now, now, now); err != nil {
		return fmt.Errorf("saving a night's recap: %w", err)
	}
	return nil
}
