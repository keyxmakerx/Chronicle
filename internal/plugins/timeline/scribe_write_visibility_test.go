package timeline

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// A Scribe's writes on a timeline follow what their reads show them: a
// timeline hidden from them, an event hidden from them, a connection that
// touches a hidden event, all answer as missing and change nothing.

func scribeWriteCtx(coDM bool) *campaigns.CampaignContext {
	return &campaigns.CampaignContext{
		Campaign:    &campaigns.Campaign{ID: "camp-1"},
		MemberRole:  campaigns.RoleScribe,
		IsDmGranted: coDM,
	}
}

func TestTimelineWrites_ScribeSeesWhatReadsShow(t *testing.T) {
	forOthers := `{"allowed_users":["u-other"]}`
	denyScribe := `{"denied_users":["u-scribe"]}`

	type call func(h *Handler, c *echo.Context) error
	updateEvt := func(h *Handler, c *echo.Context) error { return h.UpdateStandaloneEventAPI(c) }
	deleteEvt := func(h *Handler, c *echo.Context) error { return h.DeleteStandaloneEventAPI(c) }
	createEvt := func(h *Handler, c *echo.Context) error { return h.CreateStandaloneEventAPI(c) }
	unlink := func(h *Handler, c *echo.Context) error { return h.UnlinkEventAPI(c) }
	link := func(h *Handler, c *echo.Context) error { return h.LinkEventAPI(c) }
	connect := func(h *Handler, c *echo.Context) error { return h.CreateConnectionAPI(c) }
	disconnect := func(h *Handler, c *echo.Context) error { return h.DeleteConnectionAPI(c) }

	tests := []struct {
		name    string
		tl      Timeline
		coDM    bool
		do      call
		method  string
		body    string
		eid     string
		want    int
		wantNot bool // a refused request must not write
	}{
		{"scribe edits an event on a Director-only timeline", Timeline{Visibility: "dm_only"}, false, updateEvt, http.MethodPut, `{"name":"x"}`, "se-open", 404, true},
		{"scribe deletes an event on a timeline hidden from them", Timeline{Visibility: "everyone", VisibilityRules: &denyScribe}, false, deleteEvt, http.MethodDelete, ``, "se-open", 404, true},
		{"scribe adds an event to a Director-only timeline", Timeline{Visibility: "dm_only"}, false, createEvt, http.MethodPost, `{"name":"x","year":1,"month":1,"day":1}`, "", 404, true},
		{"scribe edits an event restricted to other players", Timeline{Visibility: "everyone"}, false, updateEvt, http.MethodPut, `{"name":"x"}`, "se-rules", 404, true},
		{"scribe deletes an event restricted to other players", Timeline{Visibility: "everyone"}, false, deleteEvt, http.MethodDelete, ``, "se-rules", 404, true},
		{"scribe edits an open event", Timeline{Visibility: "everyone"}, false, updateEvt, http.MethodPut, `{"name":"x"}`, "se-open", 0, false},
		{"co-DM edits an event restricted to other players", Timeline{Visibility: "dm_only"}, true, updateEvt, http.MethodPut, `{"name":"x"}`, "se-rules", 0, false},
		{"scribe unlinks a Director-only calendar event", Timeline{Visibility: "everyone"}, false, unlink, http.MethodDelete, ``, "cal-secret", 404, true},
		{"scribe unlinks an open calendar event", Timeline{Visibility: "everyone"}, false, unlink, http.MethodDelete, ``, "cal-open", 0, false},
		{"scribe links a Director-only calendar event", Timeline{Visibility: "everyone"}, false, link, http.MethodPost, `{"event_id":"cal-secret"}`, "", 404, true},
		{"scribe links an open calendar event", Timeline{Visibility: "everyone"}, false, link, http.MethodPost, `{"event_id":"cal-open"}`, "", 0, false},
		{"scribe connects to a hidden event", Timeline{Visibility: "everyone"}, false, connect, http.MethodPost, `{"source_id":"se-open","target_id":"se-rules","source_type":"standalone","target_type":"standalone"}`, "", 404, true},
		{"scribe connects two open events", Timeline{Visibility: "everyone"}, false, connect, http.MethodPost, `{"source_id":"se-open","target_id":"cal-open","source_type":"standalone","target_type":"calendar"}`, "", 0, false},
		{"scribe removes a connection touching a hidden event", Timeline{Visibility: "everyone"}, false, disconnect, http.MethodDelete, ``, "7", 404, true},
		{"scribe removes a connection between open events", Timeline{Visibility: "everyone"}, false, disconnect, http.MethodDelete, ``, "8", 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			writes := 0
			tl := tc.tl
			tl.ID, tl.CampaignID, tl.CalendarID = "tl-1", "camp-1", strPtr("cal-1")
			repo := &mockTimelineRepo{
				getByIDFn: func(context.Context, string) (*Timeline, error) { t := tl; return &t, nil },
				getEventFn: func(_ context.Context, id string) (*TimelineEvent, error) {
					switch id {
					case "se-open":
						return &TimelineEvent{ID: id, TimelineID: "tl-1", Name: "Open", Visibility: "everyone"}, nil
					case "se-rules":
						return &TimelineEvent{ID: id, TimelineID: "tl-1", Name: "Closed", Visibility: "everyone", VisibilityRules: &forOthers}, nil
					}
					return nil, nil
				},
				listEventLinksFn: func(context.Context, string, int) ([]EventLink, error) {
					return []EventLink{{EventID: "cal-open"}, {EventID: "cal-secret"}}, nil
				},
				listStandaloneEventsFn: func(context.Context, string, int) ([]TimelineEvent, error) {
					return []TimelineEvent{
						{ID: "se-open", TimelineID: "tl-1", Name: "Open", Visibility: "everyone"},
						{ID: "se-rules", TimelineID: "tl-1", Name: "Closed", Visibility: "everyone", VisibilityRules: &forOthers},
					}, nil
				},
				listConnectionsFn: func(context.Context, string) ([]EventConnection, error) {
					return []EventConnection{
						{ID: 7, SourceID: "se-open", SourceType: "standalone", TargetID: "se-rules", TargetType: "standalone"},
						{ID: 8, SourceID: "se-open", SourceType: "standalone", TargetID: "cal-open", TargetType: "calendar"},
					}, nil
				},
				updateEventFn:      func(context.Context, *TimelineEvent) error { writes++; return nil },
				deleteEventFn:      func(context.Context, string) error { writes++; return nil },
				createEventFn:      func(context.Context, *TimelineEvent) error { writes++; return nil },
				linkEventFn:        func(context.Context, *EventLink) error { writes++; return nil },
				unlinkEventFn:      func(context.Context, string, string) error { writes++; return nil },
				createConnectionFn: func(context.Context, *EventConnection) error { writes++; return nil },
				deleteConnectionFn: func(context.Context, int, string) error { writes++; return nil },
			}
			svc := newTestTimelineService(repo)
			svc.(interface {
				SetCalendarEventLinkLister(CalendarEventLinkLister)
			}).SetCalendarEventLinkLister(&fakeCalEventLinkLister{events: []EventLink{
				{EventID: "cal-open", EventVisibility: "everyone"},
				{EventID: "cal-secret", EventVisibility: "dm_only"},
			}})
			h := NewHandler(svc)

			e := echo.New()
			req := httptest.NewRequest(tc.method, "/campaigns/camp-1/timelines/tl-1", strings.NewReader(orEmpty(tc.body)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "tid", Value: "tl-1"}, {Name: "eid", Value: tc.eid}, {Name: "cid", Value: tc.eid}})
			c.Set("campaign_context", scribeWriteCtx(tc.coDM))
			c.Set("auth_user_id", "u-scribe")

			err := tc.do(h, c)
			if tc.want == 0 {
				if err != nil {
					t.Fatalf("want ok, got %v", err)
				}
				return
			}
			if got := apperror.SafeCode(err); got != tc.want {
				t.Fatalf("code = %d (err %v), want %d", got, err, tc.want)
			}
			if writes > 0 {
				t.Fatal("refused request still wrote")
			}
		})
	}
}

func orEmpty(s string) string {
	if s == "" {
		return "{}"
	}
	return s
}

// ownerViewer writes as the owner, who sees every event.
var ownerViewer = permissions.RequestViewer(int(campaigns.RoleOwner), "u-owner")
