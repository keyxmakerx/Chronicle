package syncapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

type stubHold struct {
	state    LevelUpHoldState
	err      error
	gotSide  string
	gotActor string
	gotTake  bool
	released bool
}

func (s *stubHold) Status(_ context.Context, _, _, acting, _ string) (LevelUpHoldState, error) {
	s.gotActor = acting
	return s.state, s.err
}

func (s *stubHold) Hold(_ context.Context, _, _, acting, _, side string, takeover bool) (LevelUpHoldState, error) {
	s.gotActor, s.gotSide, s.gotTake = acting, side, takeover
	return s.state, s.err
}

func (s *stubHold) Release(_ context.Context, _, _, acting, _ string) error {
	s.gotActor, s.released = acting, s.err == nil
	return s.err
}

func holdContext(method, body string) (*echo.Context, *httptest.ResponseRecorder) {
	e := echo.New()
	req := httptest.NewRequest(method, "/api/v1/campaigns/camp-1/entities/hero-1/levelup-hold", strings.NewReader(body))
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "entityID", Value: "hero-1"}})
	c.Set(apiKeyContextKey, &APIKey{ID: 1, CampaignID: "camp-1", UserID: "owner-1", IsActive: true})
	return c, rec
}

func TestLevelUpHoldRoutesUnwiredAre404(t *testing.T) {
	h := &APIHandler{}
	for name, fn := range map[string]func(*echo.Context) error{"get": h.GetLevelUpHold, "take": h.TakeLevelUpHold, "release": h.ReleaseLevelUpHold} {
		c, _ := holdContext(http.MethodGet, "")
		err := fn(c)
		var ae *apperror.AppError
		if !errors.As(err, &ae) || ae.Code != http.StatusNotFound {
			t.Fatalf("%s: unwired should be 404, got %v", name, err)
		}
	}
}

func TestTakeLevelUpHoldPassesTheAskThrough(t *testing.T) {
	st := &stubHold{state: LevelUpHoldState{Held: true, Side: "foundry", UserID: "p1", Mine: true, TTLSeconds: 120}}
	h := &APIHandler{levelUpHold: st}
	c, rec := holdContext(http.MethodPost, `{"actingUserId":"p1","side":"foundry","takeover":true}`)
	if err := h.TakeLevelUpHold(c); err != nil {
		t.Fatal(err)
	}
	if st.gotActor != "p1" || st.gotSide != "foundry" || !st.gotTake {
		t.Fatalf("the service got %+v", st)
	}
	var got LevelUpHoldState
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !got.Held || got.Side != "foundry" || got.TTLSeconds != 120 {
		t.Fatalf("body = %s (%v)", rec.Body.String(), err)
	}
}

func TestTakeLevelUpHoldConflictIsPassedOn(t *testing.T) {
	h := &APIHandler{levelUpHold: &stubHold{err: apperror.NewConflict("held")}}
	c, _ := holdContext(http.MethodPost, `{"side":"chronicle"}`)
	var ae *apperror.AppError
	if err := h.TakeLevelUpHold(c); !errors.As(err, &ae) || ae.Code != http.StatusConflict {
		t.Fatalf("a held hero should answer 409, got %v", err)
	}
}

func TestReleaseLevelUpHold(t *testing.T) {
	st := &stubHold{}
	h := &APIHandler{levelUpHold: st}
	c, rec := holdContext(http.MethodDelete, `{"actingUserId":"p1"}`)
	if err := h.ReleaseLevelUpHold(c); err != nil {
		t.Fatal(err)
	}
	if !st.released || st.gotActor != "p1" || rec.Code != http.StatusNoContent {
		t.Fatalf("released=%v actor=%q code=%d", st.released, st.gotActor, rec.Code)
	}
}
