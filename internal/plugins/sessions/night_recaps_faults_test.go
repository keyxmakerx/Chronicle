package sessions

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func handlerFor(s func() *Session, dated map[string][]DatedRecap) *Handler {
	h := NewHandler(NewSessionService(&mockSessionRepo{
		findByIDFn:  func(context.Context, string) (*Session, error) { return s(), nil },
		nightRecaps: dated,
	}, nil, &stubEntityVisibility{}))
	h.SetMentionHider(recapSeesOnly{})
	return h
}

// playedRow is the series after its 3 October night was marked played.
func playedRow() *Session {
	s := weekly()
	s.Status = StatusCompleted
	return s
}

// A page asked for a night the row no longer holds opens its default night.
func TestShowSession_RefusedDateRedirects(t *testing.T) {
	h := handlerFor(playedRow, nil)
	for _, date := range []string{"2026-10-17", "nonsense"} {
		c, rec := dateCtx(date)
		if err := h.ShowSession(c); err != nil {
			t.Fatalf("%s: %v", date, err)
		}
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/campaigns/camp-1/sessions/s1" {
			t.Errorf("%s: %d %q", date, rec.Code, rec.Header().Get("Location"))
		}
	}
}

// A refused save says the text was not saved and why.
func TestRecapSaveRefusal(t *testing.T) {
	moved := func() *Session {
		s := weekly()
		s.Skipped = map[string]bool{"2026-10-17": true}
		return s
	}
	for _, tt := range []struct {
		name    string
		session func() *Session
		date    string
		why     string
	}{
		{"marked played", playedRow, "2026-10-17", "marked played"},
		{"moved", moved, "2026-10-17", "moved to another day"},
		{"never a night", weekly, "2026-10-11", "not one of this game night's dates"},
	} {
		h := handlerFor(tt.session, nil)
		c, rec := recapCtx(campaigns.RoleScribe, true, http.MethodPut, `{"entry_html":"<p>x</p>"}`)
		c.Request().URL.RawQuery = "date=" + tt.date
		if err := h.UpdateRecapAPI(c); err != nil {
			t.Fatalf("%s: returned %v, want the refusal in the body", tt.name, err)
		}
		body := rec.Body.String()
		if rec.Code != http.StatusBadRequest || !strings.Contains(body, `"not_saved"`) ||
			!strings.Contains(body, "Your text was not saved") || !strings.Contains(body, tt.why) {
			t.Errorf("%s: %d %s", tt.name, rec.Code, body)
		}
	}
}

// The button completes the series' own date, so a page showing another night
// names the one it completes.
func TestShowSession_MarkCompleteNamesItsNight(t *testing.T) {
	h := handlerFor(weekly, nil)
	for _, tt := range []struct{ date, want string }{
		{"2026-10-10", "Mark 3 October complete"},
		{"2026-10-03", "Mark Complete"},
	} {
		c, rec := dateCtx(tt.date)
		if err := h.ShowSession(c); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(rec.Body.String(), tt.want) {
			t.Errorf("%s: no %q button", tt.date, tt.want)
		}
	}
}

func TestOwnDateMovedAwayIsNotOffered(t *testing.T) {
	moved := func() *Session {
		s := weekly()
		end := "2026-10-03"
		s.RecurrenceEndDate = &end
		s.Skipped = map[string]bool{"2026-10-03": true}
		return s
	}
	h := handlerFor(moved, nil)
	for _, date := range []string{"", "2026-10-03"} {
		c, rec := dateCtx(date)
		if err := h.ShowSession(c); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(rec.Body.String(), `id="session-recap"`) {
			t.Errorf("date %q: the moved night is offered for writing", date)
		}
	}

	s := weekly()
	s.Skipped = map[string]bool{"2026-10-03": true}
	if got := otherRecapNights(s, "2026-10-17", "2026-10-17", true); !slices.Equal(got, []string{"2026-10-10"}) {
		t.Errorf("other nights = %v", got)
	}
}

func TestHandOnFailureStillCompletes(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(context.Context, string) (*Session, error) { return weekly(), nil },
		handOnErr:  apperror.NewInternal(nil),
	}
	next, err := NewSessionService(repo, nil, nil).UpdateSession(context.Background(), "s1",
		UpdateSessionInput{Status: patch.Of(StatusCompleted)})
	if err != nil || next == nil {
		t.Fatalf("next = %v, err = %v", next, err)
	}
}

// A dated record on a row that is played or no longer repeats is still the
// night `date` names.
func TestAIGameNights_DatedRecordOnAOneNightRow(t *testing.T) {
	for _, tt := range []struct {
		name string
		n    aiNight
	}{
		{"played series", aiNight{ID: "f", Name: "Friday", Date: "2026-10-03", Status: StatusCompleted, Repeats: "repeats weekly"}},
		{"repeat switched off", aiNight{ID: "f", Name: "Friday", Date: "2026-10-03", Status: StatusPlanned}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeNights{list: []aiNight{tt.n}, updates: map[string]aiNightInput{}, recaps: map[string]string{},
				later: map[string]bool{"f2026-10-10": true}, written: []string{"2026-10-10"},
				stored: map[string]string{"f2026-10-10": "<p>two</p>"}}
			k := &AIGameNights{store: store, recapText: func(h *string) (string, error) { return strPtrVal(h), nil }}
			r := night("update", "Friday", map[string]any{"date": "2026-10-10"}, "New words")
			if err := k.Apply(context.Background(), "c", aiOwner, r); err != nil {
				t.Fatal(err)
			}
			if len(store.updates) != 0 || store.recaps["f2026-10-10"] != "<p>New words</p>" {
				t.Errorf("updates = %v, recaps = %v", store.updates, store.recaps)
			}
			_, out, err := k.oneNight(context.Background(), "c", night("", "Friday", map[string]any{}, ""))
			if err != nil || !strings.Contains(out, "2026-10-10") {
				t.Errorf("lookup does not list the dated recap: %v\n%s", err, out)
			}
		})
	}
}
