package sessions

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// moveTo moves the series' own date, as another request would.
func (f *recapFixture) moveTo(date string) {
	f.t.Helper()
	if _, err := f.update(UpdateSessionInput{ScheduledDate: patch.Of(date)}); err != nil {
		f.t.Fatal(err)
	}
}

// A recap save that overlaps a date change lands on the night it named, or is
// refused; it never takes another night's record.
func TestDB_NightRecaps_SaveOverlapsDateChange(t *testing.T) {
	for _, tt := range []struct {
		name    string
		setup   func(f *recapFixture)
		save    string
		refused bool
		own     string
		dated   map[string]string
	}{
		{"own night, then the series moves onto a written night",
			func(f *recapFixture) { f.write(f.id, "2026-10-10", "ten") },
			"2026-10-03", true, "<p>ten</p>", map[string]string{}},
		{"a written own night, then the series moves onto a written night",
			func(f *recapFixture) { f.write(f.id, "", "three"); f.write(f.id, "2026-10-10", "ten") },
			"2026-10-03", false, "<p>ten</p>", map[string]string{"2026-10-03": "<p>new</p>"}},
		{"a later night, which becomes the series' own date",
			func(f *recapFixture) {},
			"2026-10-10", false, "<p>new</p>", map[string]string{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newRecapFixture(t)
			tt.setup(f)
			html := "<p>new</p>"
			err := f.racing(func() { f.moveTo("2026-10-10") }).UpdateNightRecap(context.Background(), f.id, tt.save, &html, &html)
			if tt.refused != (apperror.SafeCode(err) == http.StatusBadRequest) || (!tt.refused && err != nil) {
				t.Fatalf("err = %v", err)
			}
			f.expect(f.id, tt.own, tt.dated)
		})
	}
}

// A row that changes again while the save is retried refuses the save.
type restlessRepo struct {
	SessionRepository
	between func()
}

func (r restlessRepo) FindByID(ctx context.Context, id string) (*Session, error) {
	s, err := r.SessionRepository.FindByID(ctx, id)
	if err == nil {
		r.between()
	}
	return s, err
}

func TestDB_NightRecaps_SaveWhileRowKeepsChanging(t *testing.T) {
	f := newRecapFixture(t)
	dates := []string{"2026-10-17", "2026-10-24"}
	svc := NewSessionService(restlessRepo{NewSessionRepository(f.db), func() {
		f.moveTo(dates[0])
		dates = append(dates[1:], dates[0])
	}}, nil, nil)
	html := "<p>new</p>"
	err := svc.UpdateNightRecap(context.Background(), f.id, "2026-10-31", &html, &html)
	if apperror.SafeCode(err) != http.StatusBadRequest {
		t.Fatalf("err = %v", err)
	}
	f.expect(f.id, "", map[string]string{})
}

type anyoneOpens struct{}

func (anyoneOpens) PlayersCanOpen(context.Context, string, string) (bool, error) { return true, nil }

// A picture save overlapping a date change stays on the night it named.
func TestDB_NightRecaps_PictureSaveOverlapsDateChange(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	f.write(f.id, "", "three")
	f.write(f.id, "2026-10-10", "ten")
	h := NewHandler(f.racing(func() { f.moveTo("2026-10-10") }))
	store := NewNightPictures(f.db)
	h.SetNightPictures(store, anyoneOpens{})
	c := echo.New().NewContext(httptest.NewRequest(http.MethodPut, "/x?date=2026-10-03",
		strings.NewReader(`{"image_path":"`+fixturePic+`"}`)), httptest.NewRecorder())
	c.SetPathValues(echo.PathValues{{Name: "id", Value: f.camp}, {Name: "sid", Value: f.id}})
	c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: f.camp}, MemberRole: campaigns.RoleScribe, IsMember: true})
	if err := h.SetNightPictureAPI(c); err != nil {
		t.Fatal(err)
	}
	own, _ := store.Picture(ctx, f.id, "")
	old, _ := store.Picture(ctx, f.id, "2026-10-03")
	if own != "" || old != fixturePic {
		t.Errorf("own %q, 3 October %q", own, old)
	}
}

const otherPic = "0b0e7a5e-0000-4000-8000-000000000002"

// Where a date change brings two pictures together, neither is dropped: one
// stays on the old date.
func TestDB_NightRecaps_NoPictureDropped(t *testing.T) {
	for _, tt := range []struct {
		name            string
		oneOff          bool
		ownText, atText string
		ownPic, oldPic  string // after the move
		own             string
		dated           map[string]string
	}{
		{"a picture alone stays behind", false, "", "", otherPic, fixturePic,
			"", map[string]string{"2026-10-03": ""}},
		{"a picture alone stays behind a written night", false, "", "ten", otherPic, fixturePic,
			"<p>ten</p>", map[string]string{"2026-10-03": ""}},
		{"a one-off's picture alone stays behind", true, "", "", otherPic, fixturePic,
			"", map[string]string{"2026-10-03": ""}},
		{"a written one-off takes its own picture and leaves the other", true, "one", "", fixturePic, otherPic,
			"<p>one</p>", map[string]string{"2026-10-03": ""}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newRecapFixture(t)
			ctx := context.Background()
			// Before 3 October, so a picture alone is one set ahead of time.
			f.svc.(*sessionService).clock = func() time.Time { return time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC) }
			f.exec(`INSERT INTO media_files (id, campaign_id, uploaded_by, filename, original_name, mime_type, file_size) VALUES (?,?,?,'b.jpg','b.jpg','image/jpeg',1)`, otherPic, f.camp, f.user)
			store := NewNightPictures(f.db)
			f.exec(`UPDATE sessions SET picture_id = ? WHERE id = ?`, fixturePic, f.id)
			f.exec(`INSERT INTO session_night_recaps (session_id, night_date, picture_id, created_at, updated_at) VALUES (?, '2026-10-10', ?, NOW(), NOW())`, f.id, otherPic)
			if tt.atText != "" {
				f.write(f.id, "2026-10-10", tt.atText)
			}
			if tt.oneOff {
				f.exec(`UPDATE sessions SET is_recurring = 0 WHERE id = ?`, f.id)
			}
			if tt.ownText != "" {
				f.write(f.id, "", tt.ownText)
			}
			f.moveTo("2026-10-10")
			f.expect(f.id, tt.own, tt.dated)
			own, _ := store.Picture(ctx, f.id, "")
			old, _ := store.Picture(ctx, f.id, "2026-10-03")
			if own != tt.ownPic || old != tt.oldPic {
				t.Errorf("own %q, old date %q", own, old)
			}
		})
	}
}

// A recap cleared in the editor is unwritten to the home card and movedAway.
func TestDB_NightRecaps_ClearedIsUnwritten(t *testing.T) {
	f := newRecapFixture(t)
	f.exec(`UPDATE sessions SET recap_html = '<p></p>' WHERE id = ?`, f.id)
	s, err := f.svc.LastNightToWriteUp(context.Background(), f.camp, "2026-10-05")
	if err != nil || s == nil {
		t.Errorf("write-up card = %+v, %v", s, err)
	}
}

type handOnFailsOnce struct {
	SessionRepository
	failed *bool
}

func (r handOnFailsOnce) HandOnNightRecaps(ctx context.Context, from, to, date string) error {
	if !*r.failed {
		*r.failed = true
		return errors.New("boom")
	}
	return r.SessionRepository.HandOnNightRecaps(ctx, from, to, date)
}

func TestDB_NightRecaps_HandOnRetried(t *testing.T) {
	f := newRecapFixture(t)
	f.write(f.id, "2026-10-10", "two")
	svc := NewSessionService(handOnFailsOnce{NewSessionRepository(f.db), new(bool)}, nil, nil)
	next, err := svc.UpdateSession(context.Background(), f.id, UpdateSessionInput{Status: patch.Of(StatusCompleted)})
	if err != nil || next == nil {
		t.Fatalf("complete: %v, %v", next, err)
	}
	f.expect(next.ID, "<p>two</p>", map[string]string{})
}

// Moving a night takes the series row before it writes anything, so it queues
// behind a recap save instead of deadlocking with it.
func TestDB_NightRecaps_SkipLocksTheSeriesFirst(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	holder, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback() }()
	var id string
	if err := holder.QueryRow(`SELECT id FROM sessions WHERE id = ? LOCK IN SHARE MODE`, f.id).Scan(&id); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- NewSessionRepository(f.db).SkipOccurrence(ctx, f.id, "2026-10-24", nil, "2026-10-24") }()
	select {
	case err := <-done:
		t.Fatalf("did not wait for the series row: %v", err)
	case <-time.After(time.Second):
	}
	dirty, err := f.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadUncommitted})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	err = dirty.QueryRow(`SELECT COUNT(*) FROM session_occurrence_skips WHERE session_id = ?`, f.id).Scan(&n)
	_ = dirty.Rollback()
	if err != nil || n != 0 {
		t.Errorf("wrote %d skips before holding the series row, %v", n, err)
	}
	if err := holder.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// A rename that began before the night was marked played does not turn it back.
func TestDB_NightRecaps_EditOverlapsMarkComplete(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	svc := f.racing(func() {
		if _, err := f.update(UpdateSessionInput{Status: patch.Of(StatusCompleted)}); err != nil {
			t.Fatal(err)
		}
	})
	next, err := svc.UpdateSession(ctx, f.id, UpdateSessionInput{Name: patch.Of("Renamed")})
	if err != nil || next != nil {
		t.Fatalf("rename: %v, %v", next, err)
	}
	s, err := f.svc.GetSession(ctx, f.id)
	if err != nil || s.Status != StatusCompleted || s.Name != "Renamed" {
		t.Errorf("row = %+v, %v", s, err)
	}
	var rows int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&rows); err != nil || rows != 2 {
		t.Errorf("rows = %d, %v", rows, err)
	}
}

// A restored picture goes to the record the backup names, night or not.
func TestDB_NightRecaps_RestoredPictureSlot(t *testing.T) {
	f := newRecapFixture(t)
	ctx := context.Background()
	store := NewNightPictures(f.db)
	if err := store.RestorePicture(ctx, f.id, "2026-10-05", fixturePic); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Picture(ctx, f.id, "2026-10-05"); err != nil || got != fixturePic {
		t.Errorf("picture = %q, %v", got, err)
	}
}
