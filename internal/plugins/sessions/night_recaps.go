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
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// notANightMessage refuses a date the game night has no recap record for.
const notANightMessage = "that date is not one of this game night's dates"

// recapClash refuses a date change that would need one of two written recaps
// of date to replace the other.
func recapClash(date string) error {
	return apperror.NewConflict("There is already a written recap for " + nightLabel(date) +
		", and this night has one too, so the date was not changed. Delete the text of one of them (copy anything you want to keep first), then change the date again.")
}

// Why a date is refused when the night has gone somewhere else.
const (
	handedOnMessage  = "this night was marked played, so later dates now belong to the series' next game night; open it from Game nights"
	movedAwayMessage = "that night was moved to another day; open it from Game nights"
)

// refusedNight words the refusal of a date session holds no night for.
func refusedNight(s *Session, date string) error {
	switch {
	case s.Skipped[date]:
		return apperror.NewBadRequest(movedAwayMessage)
	case s.IsRecurring && s.Status == StatusCompleted && date > strPtrVal(s.ScheduledDate):
		return apperror.NewBadRequest(handedOnMessage)
	}
	return apperror.NewBadRequest(notANightMessage)
}

// movedAway reports whether the row's own date was moved to another day and
// has no recap, so there is no night there to write up.
func movedAway(s *Session) bool {
	return s.Skipped[strPtrVal(s.ScheduledDate)] && !hasRecap(s)
}

// blankRecapMarkup is what the editor leaves behind once its text is deleted.
var blankRecapMarkup = regexp.MustCompile(`(?i)</?(p|br)\b[^>]*>|&nbsp;`)

// recapWritten reports whether a stored recap holds words. A recap emptied in
// the editor is left as blank markup, which is none. The HTML is judged when
// there is any, else the text.
func recapWritten(recap, html *string) bool {
	if h := strings.TrimSpace(strPtrVal(html)); h != "" {
		return strings.TrimSpace(blankRecapMarkup.ReplaceAllString(h, "")) != ""
	}
	return strings.TrimSpace(strPtrVal(recap)) != ""
}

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
		return NightRecap{}, refusedNight(session, slot)
	}
	return NightRecap{Date: slot, Slot: slot}, nil
}

// UpdateNightRecap saves the recap of one night of a game night; date "" is
// the row's own. It cleans the text exactly as UpdateSessionRecap does.
func (s *sessionService) UpdateNightRecap(ctx context.Context, id, date string, recap, recapHTML *string) error {
	if date == "" {
		return s.UpdateSessionRecap(ctx, id, recap, recapHTML)
	}
	_, err := s.SaveRecap(ctx, id, date, recap, recapHTML, nil)
	return err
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
	if own != "" && !movedAway(s) && (hasRecap(s) || (canWrite && own <= today)) {
		set[own] = true
	}
	for _, n := range s.NightRecaps {
		if recapWritten(n.Recap, n.RecapHTML) {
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

// written reports whether the record holds words.
func (r recapRecord) written() bool {
	return recapWritten(&r.recap.String, &r.html.String)
}

func (r recapRecord) empty() bool { return !r.written() && !r.picture.Valid }

// picturesMeet reports whether the two records hold different pictures, of
// which one record could keep only one.
func picturesMeet(a, b recapRecord) bool {
	return a.picture.Valid && b.picture.Valid && a.picture.String != b.picture.String
}

// mergeRecords joins two records of one night without losing anything; ok is
// false when both are written or each has its own picture.
func mergeRecords(into, from recapRecord) (recapRecord, bool) {
	if (into.written() && from.written()) || picturesMeet(into, from) {
		return into, false
	}
	out := into
	if from.written() {
		out.recap, out.html, out.posted = from.recap, from.html, from.posted
	}
	if from.picture.Valid {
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
// When both are written, both are kept where they are and clash is true.
func foldNight(ctx context.Context, tx *sql.Tx, fromID, date, toID string) (clash bool, err error) {
	dated, found, err := readDatedRecord(ctx, tx, fromID, date)
	if err != nil || !found {
		return false, err
	}
	own, err := readOwnRecord(ctx, tx, toID)
	if err != nil {
		return false, err
	}
	merged, ok := mergeRecords(own, dated)
	if !ok {
		return true, nil
	}
	if err := writeOwnRecord(ctx, tx, toID, merged); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM session_night_recaps WHERE session_id = ? AND night_date = ?`, fromID, date); err != nil {
		return false, fmt.Errorf("folding a night's recap: %w", err)
	}
	return false, nil
}

// pictureClash refuses a date change that would leave one night two pictures.
func pictureClash(date string) error {
	return apperror.NewConflict("There is already a picture for " + nightLabel(date) +
		", and this night has one too, so the date was not changed. Take one of the pictures off first, then change the date again.")
}

// parkRecord files r on date as a dated record, joining one already there.
func parkRecord(ctx context.Context, tx *sql.Tx, id, date string, r recapRecord) error {
	dated, found, err := readDatedRecord(ctx, tx, id, date)
	if err != nil {
		return err
	}
	if found {
		merged, ok := mergeRecords(dated, r)
		if !ok {
			if dated.written() && r.written() {
				return recapClash(date)
			}
			return pictureClash(date)
		}
		r = merged
	}
	return writeDatedRecord(ctx, tx, id, date, r)
}

// applyRekey keeps recaps on their dates while a row's own date changes. Where
// the row and its new date each have a picture, one stays on the old date, so
// that neither is lost.
func applyRekey(ctx context.Context, tx *sql.Tx, id string, k RecapRekey) error {
	own, err := readOwnRecord(ctx, tx, id)
	if err != nil {
		return err
	}
	var target recapRecord
	if k.Now != "" {
		if target, _, err = readDatedRecord(ctx, tx, id, k.Now); err != nil {
			return err
		}
	}
	meet := picturesMeet(own, target)
	stays := (k.KeepOnDate && (own.written() || (!own.empty() && k.Begun))) || (meet && !own.written())
	if k.Was != "" && stays {
		if err := parkRecord(ctx, tx, id, k.Was, own); err != nil {
			return err
		}
		if err := writeOwnRecord(ctx, tx, id, recapRecord{}); err != nil {
			return err
		}
	} else if k.Was != "" && meet {
		// A written one-off takes its own picture along, so the other one is
		// left on the old date.
		if err := parkRecord(ctx, tx, id, k.Was, recapRecord{picture: target.picture}); err != nil {
			return err
		}
		target.picture = sql.NullString{}
		if err := writeDatedRecord(ctx, tx, id, k.Now, target); err != nil {
			return err
		}
	}
	if k.Now == "" {
		return nil
	}
	clash, err := foldNight(ctx, tx, id, k.Now, id)
	if err != nil || !clash {
		return err
	}
	if target.written() {
		return recapClash(k.Now)
	}
	return pictureClash(k.Now)
}

// moveNightRecord gives the night at slot of a series to the one-off night
// made in its place.
func moveNightRecord(ctx context.Context, tx *sql.Tx, seriesID, slot, toID string) error {
	if slot != "" {
		_, err := foldNight(ctx, tx, seriesID, slot, toID)
		return err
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
	return inTx(ctx, r.db, fn)
}

func inTx(ctx context.Context, db *sql.DB, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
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
		if err := lockSession(ctx, tx, fromID); err != nil {
			return err
		}
		if _, err := foldNight(ctx, tx, fromID, nextDate, toID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE session_night_recaps SET session_id = ? WHERE session_id = ? AND night_date > ?`,
			toID, fromID, nextDate); err != nil {
			return fmt.Errorf("handing on night recaps: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE session_night_presence SET session_id = ? WHERE session_id = ? AND night_date >= ?`,
			toID, fromID, nextDate); err != nil {
			return fmt.Errorf("handing on who was there: %w", err)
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

// SaveNightRecap saves the recap of the night resolved as target, in
// whichever record holds that night once the row is locked. base, when given,
// is the version the writer loaded (see recapRev).
func (r *sessionRepository) SaveNightRecap(ctx context.Context, id string, night NightTarget, recap, recapHTML *string, base *int64) (RecapSaved, error) {
	var out RecapSaved
	err := writeNight(ctx, r.db, id, night, func(tx *sql.Tx, slot string) error {
		out = RecapSaved{Rev: recapRev(recap, recapHTML)}
		if base != nil {
			var cur recapRecord
			var err error
			if slot == "" {
				cur, err = readOwnRecord(ctx, tx, id)
			} else {
				cur, _, err = readDatedRecord(ctx, tx, id, slot)
			}
			if err != nil {
				return err
			}
			stored := DatedRecap{Date: slot}
			if cur.recap.Valid {
				stored.Recap = &cur.recap.String
			}
			if cur.html.Valid {
				stored.RecapHTML = &cur.html.String
			}
			if rev := recapRev(stored.Recap, stored.RecapHTML); recapClashes(base, rev, out.Rev) {
				out = RecapSaved{Rev: rev, Clash: &stored}
				return nil
			}
		}
		if slot == "" {
			return updateOwnRecap(ctx, tx, id, recap, recapHTML)
		}
		return upsertNightRecap(ctx, tx, id, slot, recap, recapHTML)
	})
	return out, err
}

// UpsertNightRecap saves one dated record's text, stamping recap_posted_at
// the first time it goes from empty to written.
func (r *sessionRepository) UpsertNightRecap(ctx context.Context, sessionID, date string, recap, recapHTML *string) error {
	return upsertNightRecap(ctx, r.db, sessionID, date, recap, recapHTML)
}

func upsertNightRecap(ctx context.Context, db execer, sessionID, date string, recap, recapHTML *string) error {
	now := time.Now().UTC()
	// MariaDB assigns left to right, so the stamp is judged before recap_html changes.
	if _, err := db.ExecContext(ctx,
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
