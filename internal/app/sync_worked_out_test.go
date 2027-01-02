package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/mysteries"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// workedOutTable is a campaign with its owner "gm", two players and one line
// from a page only "jo" may open. Everything between it and the HTTP answer is
// the real code.
type workedOutTable struct {
	mysteries.Repository
	campaigns.CampaignService
	told []mysteries.Told
	on   bool
}

func (w *workedOutTable) Told(context.Context, string) ([]mysteries.Told, error) { return w.told, nil }

func (w *workedOutTable) Untell(context.Context, string, int64) error {
	w.told = nil
	return nil
}

func (w *workedOutTable) On(context.Context, string) (bool, error) { return w.on, nil }

// workedOutPages opens the abbey to jo and the Director only.
type workedOutPages struct{ mysteries.Pages }

func (workedOutPages) Openable(_ context.Context, _ string, _ []string, v mysteries.Viewer) (map[string]string, error) {
	if v.UserID == "jo" || v.Director {
		return map[string]string{"abbey": "The drowned abbey"}, nil
	}
	return nil, nil
}

func (w *workedOutTable) GetMember(_ context.Context, campaignID, userID string) (*campaigns.CampaignMember, error) {
	role, ok := map[string]campaigns.Role{"c1/gm": campaigns.RoleOwner, "c1/jo": campaigns.RolePlayer, "c1/kit": campaigns.RolePlayer, "c2/elsewhere": campaigns.RolePlayer}[campaignID+"/"+userID]
	if !ok {
		return nil, apperror.NewNotFound("member")
	}
	return &campaigns.CampaignMember{CampaignID: campaignID, UserID: userID, Role: role}, nil
}

func (w *workedOutTable) IsUserDmGranted(context.Context, string, string) (bool, error) {
	return false, nil
}

func newWorkedOutTable() (*workedOutTable, mysteries.Service) {
	w := &workedOutTable{on: true, told: []mysteries.Told{
		{MysteryID: 1, Heading: "Who rings the bell?", Body: "A name cut into the clapper.", PageID: "abbey", At: time.Unix(1000, 0).UTC()},
	}}
	return w, mysteries.NewService(w, workedOutPages{}, nil, nil, w)
}

// readWorkedOut asks the route, giving the status and the body.
func readWorkedOut(t *testing.T, w *workedOutTable, svc mysteries.Service, keyUser, query string) (int, string) {
	t.Helper()
	h := syncapi.NewWorkedOutAPIHandler(&syncWorkedOutAdapter{svc: svc}, w)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/?"+query, nil), rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}})
	c.Set("api_key", &syncapi.APIKey{CampaignID: "c1", UserID: keyUser})
	if err := h.WorkedOut(c); err != nil {
		return apperror.SafeCode(err), apperror.SafeMessage(err)
	}
	return rec.Code, rec.Body.String()
}

func TestWorkedOutReadsAsTheMember(t *testing.T) {
	w, svc := newWorkedOutTable()

	code, jo := readWorkedOut(t, w, svc, "gm", "user=jo")
	if code != 200 || !strings.Contains(jo, "The drowned abbey") || !strings.Contains(jo, "A name cut into the clapper.") {
		t.Fatalf("the player who may open the page: %d %s", code, jo)
	}
	// Naming a wider role in the request changes nothing.
	code, kit := readWorkedOut(t, w, svc, "gm", "user=kit&role=3&director=true&as=gm")
	if code != 200 || strings.Contains(kit, "abbey") || !strings.Contains(kit, "A name cut into the clapper.") {
		t.Fatalf("the player who may not: %d %s", code, kit)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(kit), &body); err != nil || len(body) != 1 {
		t.Errorf("only data is answered, got %s", kit)
	}
	if code, _ := readWorkedOut(t, w, svc, "jo", "user=jo"); code != http.StatusForbidden {
		t.Errorf("a player's key: %d, want 403", code)
	}
	if code, _ := readWorkedOut(t, w, svc, "gm", ""); code != http.StatusBadRequest {
		t.Errorf("nobody named: %d, want 400", code)
	}
}

func TestWorkedOutRefusalsAreTheSame(t *testing.T) {
	w, svc := newWorkedOutTable()
	_, want := readWorkedOut(t, w, svc, "gm", "user=stranger")
	for _, user := range []string{"stranger", "elsewhere"} {
		if code, msg := readWorkedOut(t, w, svc, "gm", "user="+user); code != 404 || msg != want {
			t.Errorf("%s: %d %q", user, code, msg)
		}
	}
	w.on = false
	if code, msg := readWorkedOut(t, w, svc, "gm", "user=jo"); code != 404 || msg != want {
		t.Errorf("add-on off: %d %q", code, msg)
	}
	if code, msg := readWorkedOut(t, w, nil, "gm", "user=jo"); code != 404 || msg != want {
		t.Errorf("plugin degraded: %d %q", code, msg)
	}
}

func TestWorkedOutTakenBackAndNothingTold(t *testing.T) {
	w, real := newWorkedOutTable()
	bus := &trackersCaptureBus{}
	svc := &workedOutLive{Service: real, bus: bus}
	if err := svc.Untell(context.Background(), "c1", mysteries.Viewer{UserID: "jo", Role: 1}, 7); err == nil || bus.count() != 0 {
		t.Fatalf("a player's write: err %v, %d messages", err, bus.count())
	}
	if err := svc.Untell(context.Background(), "c1", mysteries.Viewer{UserID: "gm", Role: 3, Director: true}, 7); err != nil {
		t.Fatal(err)
	}
	// Nothing told reads the same whether or not the Director holds mysteries.
	if code, body := readWorkedOut(t, w, svc, "gm", "user=jo"); code != 200 || strings.TrimSpace(body) != `{"data":[]}` {
		t.Errorf("after taking the line back: %d %s", code, body)
	}
	svc.addonToggled("c1", "quests")
	svc.addonToggled("c1", mysteries.AddonSlug)
	if bus.count() != 2 {
		t.Fatalf("published %d, want 2", bus.count())
	}
	for _, m := range bus.msgs {
		if m.Type != ws.MsgWorkedOutChanged || !m.RequiresDM || string(m.Payload) != `{"campaignId":"c1"}` {
			t.Errorf("message = %+v %s", m, m.Payload)
		}
	}
}
