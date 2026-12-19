package sessions

// The Tonight card on the players' screen reads tonight's lines through
// TonightLog and TonightLinesAPI. These pin what it must never do: show
// another member's Just me line, answer for a non-member, or invent a night.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func tonightRig(sess []Session, entries []NightEntryRow) (NightEntryService, *fakeLineRepo) {
	repo := &fakeLineRepo{}
	svc := NewNightEntryService(&fakeSessionLister{list: sess}, &fakeEntryRepo{rows: entries}, &fakeJournal{notes: map[string]NightNote{}},
		&fakePageNamer{}, &fakeSightingRepo{})
	svc.SetLines(repo, &fakeResolver{pages: map[string]NightPageRef{}}, &fakeOffers{})
	return svc, repo
}

func TestTonightLog(t *testing.T) {
	date, hhmm, tz := "2026-10-10", "19:00", "UTC"
	night := Session{ID: "s1", CampaignID: "c1", Name: "Shattered Heroes", Status: StatusPlanned, ScheduledDate: &date, ScheduledTime: &hhmm, ScheduledTZ: &tz}
	cancelled := night
	cancelled.Status = StatusCancelled
	during := time.Date(2026, 10, 10, 21, 30, 0, 0, time.UTC)
	p2 := permissions.RequestViewer(permissions.RolePlayer, "p2")
	ctx := context.Background()

	t.Run("a player reads the party's lines and their own Just me ones, oldest first", func(t *testing.T) {
		svc, repo := tonightRig([]Session{night}, nil)
		add := func(v permissions.Viewer, text, aud string, min int) {
			t.Helper()
			if _, err := svc.AddLine(ctx, &night, date, v, NightLineInput{Text: text, Audience: aud}); err != nil {
				t.Fatal(err)
			}
			repo.lines[len(repo.lines)-1].CreatedAt = time.Date(2026, 10, 10, 21, min, 0, 0, time.UTC)
		}
		add(playerViewer, "p1 party", "party", 12)
		add(p2, "p2 me", "me", 14)
		add(p2, "p2 party", "party", 20)
		add(playerViewer, "p1 me", "me", 31)
		got, err := svc.TonightLog(ctx, "c1", playerViewer, during)
		if err != nil || got == nil {
			t.Fatalf("log = %+v, %v", got, err)
		}
		var texts []string
		for _, it := range got.Items {
			texts = append(texts, it.HTML)
			if it.Kind != "line" {
				t.Errorf("kind = %s, want only lines", it.Kind)
			}
			if it.Mine != (it.AuthorID == "p1") {
				t.Errorf("%s: mine = %v", it.HTML, it.Mine)
			}
		}
		if want := []string{"p1 party", "p2 party", "p1 me"}; !equalStrings(texts, want) {
			t.Errorf("items = %v, want %v", texts, want)
		}
		if got.SessionID != "s1" || got.Date != date || got.Name != "Shattered Heroes" || got.Time != "19:00" || !got.CanWrite {
			t.Errorf("log = %+v", got)
		}
	})

	t.Run("another member's Just me line is never returned, not even to the Director", func(t *testing.T) {
		svc, _ := tonightRig([]Session{night}, nil)
		if _, err := svc.AddLine(ctx, &night, date, p2, NightLineInput{Text: "secret", Audience: "me"}); err != nil {
			t.Fatal(err)
		}
		for _, v := range []permissions.Viewer{playerViewer, dmViewer} {
			got, err := svc.TonightLog(ctx, "c1", v, during)
			if err != nil || got == nil {
				t.Fatalf("log = %+v, %v", got, err)
			}
			if len(got.Items) != 0 {
				t.Errorf("%s saw %+v", v.UserID(), got.Items)
			}
		}
	})

	t.Run("the night stays after the member has written an entry", func(t *testing.T) {
		svc, _ := tonightRig([]Session{night}, []NightEntryRow{{SessionID: "s1", Date: date, UserID: "p1", NoteID: "n1"}})
		got, err := svc.TonightLog(ctx, "c1", playerViewer, during)
		if err != nil || got == nil {
			t.Fatalf("log = %+v, %v", got, err)
		}
	})

	for _, tt := range []struct {
		name string
		sess []Session
		v    permissions.Viewer
		now  time.Time
	}{
		{"no night tonight", nil, playerViewer, during},
		{"a night tomorrow is not tonight", []Session{night}, playerViewer, time.Date(2026, 10, 9, 20, 0, 0, 0, time.UTC)},
		{"a night long over", []Session{night}, playerViewer, time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)},
		{"a cancelled night has no log", []Session{cancelled}, playerViewer, during},
		{"someone looking in without joining", []Session{night}, permissions.RequestViewer(permissions.RoleNone, "admin"), during},
		{"a visitor with no account", []Session{night}, permissions.RequestViewer(permissions.RoleNone, ""), during},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := tonightRig(tt.sess, nil)
			got, err := svc.TonightLog(ctx, "c1", tt.v, tt.now)
			if err != nil || got != nil {
				t.Errorf("log = %+v, %v; want none", got, err)
			}
		})
	}
}

// stubNights answers only TonightLog; every other method would panic, which
// is the point: the handler must call nothing else.
type stubNights struct {
	NightEntryService
	log    *TonightLog
	viewer permissions.Viewer
}

func (s *stubNights) TonightLog(_ context.Context, _ string, v permissions.Viewer, _ time.Time) (*TonightLog, error) {
	s.viewer = v
	return s.log, nil
}

func TestTonightLinesAPI(t *testing.T) {
	call := func(t *testing.T, h *Handler) (*httptest.ResponseRecorder, error) {
		t.Helper()
		e := echo.New()
		rec := httptest.NewRecorder()
		c := e.NewContext(httptest.NewRequest(http.MethodGet, "/campaigns/c1/sessions/tonight/lines", nil), rec)
		c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}})
		c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RolePlayer})
		auth.SetSession(c, &auth.Session{UserID: "p1"})
		return rec, h.TonightLinesAPI(c)
	}

	t.Run("answers the night and its lines as the requester", func(t *testing.T) {
		h := NewHandler(nil)
		stub := &stubNights{log: &TonightLog{SessionID: "s1", Date: "2026-10-10", Name: "Night", CanWrite: true, Items: []NightItem{{Kind: "line", ID: "l1", AuthorID: "p1", HTML: "hi", Mine: true}}}}
		h.SetNightEntryService(stub)
		rec, err := call(t, h)
		if err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%d, %v", rec.Code, err)
		}
		var out TonightLog
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.SessionID != "s1" || len(out.Items) != 1 || !out.CanWrite {
			t.Errorf("body = %s, %v", rec.Body.String(), err)
		}
		if stub.viewer.UserID() != "p1" || stub.viewer.Role() != permissions.RolePlayer {
			t.Errorf("viewer = %s / %v, want the requester", stub.viewer.UserID(), stub.viewer.Role())
		}
	})

	t.Run("no night tonight is an empty answer, with an array not null", func(t *testing.T) {
		h := NewHandler(nil)
		h.SetNightEntryService(&stubNights{})
		rec, err := call(t, h)
		if err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%d, %v", rec.Code, err)
		}
		var raw map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatal(err)
		}
		if raw["sessionId"] != "" || raw["canWrite"] != false {
			t.Errorf("body = %s", rec.Body.String())
		}
		if items, ok := raw["items"].([]any); !ok || len(items) != 0 {
			t.Errorf("items = %v, want []", raw["items"])
		}
	})

	t.Run("without the night service it is not found", func(t *testing.T) {
		if _, err := call(t, NewHandler(nil)); err == nil {
			t.Error("want a not-found error")
		}
	})
}
