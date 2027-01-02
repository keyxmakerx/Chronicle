package waiting

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// everywhereMax is how many campaigns the bell looks in outside a campaign.
const everywhereMax = 5

// PutBack is what a put-back would write: the field's words and its value.
type PutBack struct {
	Name   string         `json:"name"`
	Values []PutBackValue `json:"values"`
}

// PutBackValue is one field of it.
type PutBackValue struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// PutBacker reads and carries out a put-back. Its caller has checked that the
// person runs the campaign.
type PutBacker interface {
	Preview(ctx context.Context, campaignID, entityID string, rowID int64) (*PutBack, error)
	PutBack(ctx context.Context, campaignID, entityID string, rowID int64, userID string) error
}

// Membership is one campaign a person is in and what they are there.
type Membership struct {
	CampaignID string
	Name       string
	Viewer     Viewer
}

// Reader is what the pages need beyond the service.
type Reader interface {
	// Zone is the person's own time zone, UTC when they set none.
	Zone(ctx context.Context, userID string) *time.Location
	// Memberships lists the campaigns userID is in, most recent first.
	Memberships(ctx context.Context, userID string, limit int) ([]Membership, error)
}

// Handler serves the list and its buttons.
type Handler struct {
	svc    Service
	reader Reader
	putter PutBacker

	// counts keeps each badge for badgeFor: every open page polls it.
	mu     sync.Mutex
	counts map[string]counted
}

type counted struct {
	n  int
	at time.Time
}

const badgeFor = time.Minute

// NewHandler builds the handler.
func NewHandler(svc Service, reader Reader, putter PutBacker) *Handler {
	return &Handler{svc: svc, reader: reader, putter: putter}
}

// Group is one campaign's lines. Only one of Lines and Mine is ever filled.
type Group struct {
	CampaignID string
	// Name is set when several campaigns' lines are drawn together.
	Name  string
	Lines []Line
	Mine  []HeroLine
}

// Count is how many things wait in the group.
func (g Group) Count() int {
	return len(g.Mine) + Count(g.Lines)
}

func total(gs []Group) int {
	n := 0
	for _, g := range gs {
		n += g.Count()
	}
	return n
}

// viewerOf is the viewer a campaign context stands for: a player while the
// owner views the campaign as one.
func viewerOf(c *echo.Context, cc *campaigns.CampaignContext, userID string) Viewer {
	if campaigns.ViewingAsPlayer(c, cc) {
		cc = cc.PlayerPreview()
	}
	return Viewer{UserID: userID, Director: cc.CanAuthorDmOnly(), Owner: cc.MemberRole >= campaigns.RoleOwner}
}

func (h *Handler) now(c *echo.Context) time.Time {
	now := time.Now()
	if z := h.reader.Zone(c.Request().Context(), auth.GetUserID(c)); z != nil {
		return now.In(z)
	}
	return now.UTC()
}

func (h *Handler) group(c *echo.Context, campaignID string, v Viewer, now time.Time) (Group, error) {
	g := Group{CampaignID: campaignID}
	var err error
	if v.Director {
		g.Lines, err = h.svc.Director(c.Request().Context(), campaignID, v, now)
	} else {
		g.Mine, err = h.svc.Mine(c.Request().Context(), campaignID, v.UserID, now)
	}
	return g, err
}

// here is the campaign in the path and who is asking.
func here(c *echo.Context) (string, Viewer, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return "", Viewer{}, apperror.NewMissingContext()
	}
	return cc.Campaign.ID, viewerOf(c, cc, auth.GetUserID(c)), nil
}

// groups is one campaign's lines in a campaign, or those of the person's most
// recent campaigns outside one.
func (h *Handler) groups(c *echo.Context) ([]Group, error) {
	now := h.now(c)
	if campaigns.GetCampaignContext(c) != nil {
		cid, v, err := here(c)
		if err != nil {
			return nil, err
		}
		g, err := h.group(c, cid, v, now)
		return []Group{g}, err
	}
	list, err := h.reader.Memberships(c.Request().Context(), auth.GetUserID(c), everywhereMax)
	if err != nil {
		return nil, err
	}
	var out []Group
	for _, m := range list {
		g, err := h.group(c, m.CampaignID, m.Viewer, now)
		if err != nil {
			warn("bell", m.CampaignID, err)
			continue
		}
		if g.Name = m.Name; g.Count() > 0 {
			out = append(out, g)
		}
	}
	return out, nil
}

func private(c *echo.Context) { c.Response().Header().Set("Cache-Control", "private, no-store") }

// List draws the lines, for the bell and the DM Screen.
func (h *Handler) List(c *echo.Context) error {
	gs, err := h.groups(c)
	if err != nil {
		return err
	}
	// The DM Screen draws some queues with their own buttons, so it asks for
	// the list without them.
	for _, skip := range strings.Split(c.QueryParam("without"), ",") {
		for i := range gs {
			gs[i].Lines = slices.DeleteFunc(gs[i].Lines, func(l Line) bool { return l.Key == "request:"+skip })
		}
	}
	private(c)
	return middleware.Render(c, http.StatusOK, List(gs))
}

// Badge draws the bell's count. Nothing waiting is an empty body, and so is a
// list that can't be read: a poll must not raise an error over the page.
func (h *Handler) Badge(c *echo.Context) error {
	private(c)
	n := h.count(c)
	if n == 0 {
		return c.HTML(http.StatusOK, "")
	}
	return middleware.Render(c, http.StatusOK, Badge(n))
}

func (h *Handler) count(c *echo.Context) int {
	key := auth.GetUserID(c)
	if campaigns.GetCampaignContext(c) != nil {
		cid, v, err := here(c)
		if err != nil {
			return 0
		}
		key = fmt.Sprint(cid, v)
	}
	now := time.Now()
	h.mu.Lock()
	got, ok := h.counts[key]
	h.mu.Unlock()
	if ok && now.Sub(got.at) < badgeFor && c.QueryParam("fresh") == "" {
		return got.n
	}
	gs, err := h.groups(c)
	if err != nil {
		warn("badge", c.Param("id"), err)
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.counts == nil || len(h.counts) > 5000 {
		h.counts = map[string]counted{}
	}
	h.counts[key] = counted{n: total(gs), at: now}
	return total(gs)
}

// Page is the list on a page of its own, where a ring and its email lead.
func (h *Handler) Page(c *echo.Context) error {
	cid, _, err := here(c)
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, Page(cid))
}

func (h *Handler) onLine(c *echo.Context, fn func(ctx context.Context, campaignID string, v Viewer, key string, now time.Time) error) error {
	cid, v, err := here(c)
	if err != nil {
		return err
	}
	key := strings.TrimSpace(c.FormValue("key"))
	if key == "" || len(key) > 120 {
		return apperror.NewBadRequest("which line is missing")
	}
	if err := fn(c.Request().Context(), cid, v, key, h.now(c)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// Hide is "Not now".
func (h *Handler) Hide(c *echo.Context) error { return h.onLine(c, h.svc.Hide) }

// Remind is "Ask Devin".
func (h *Handler) Remind(c *echo.Context) error { return h.onLine(c, h.svc.Remind) }

func (h *Handler) sheet(c *echo.Context) (cid, eid string, row int64, v Viewer, err error) {
	cid, v, err = here(c)
	if err != nil {
		return
	}
	if !v.Director || h.putter == nil {
		return "", "", 0, v, apperror.NewNotFound("nothing to put back")
	}
	row, err = strconv.ParseInt(c.Param("row"), 10, 64)
	if err != nil || row <= 0 {
		return "", "", 0, v, apperror.NewBadRequest("which change is missing")
	}
	return cid, c.Param("eid"), row, v, nil
}

// PutBackPreview says what "Put them back" will write, before it writes.
func (h *Handler) PutBackPreview(c *echo.Context) error {
	cid, eid, row, _, err := h.sheet(c)
	if err != nil {
		return err
	}
	p, err := h.putter.Preview(c.Request().Context(), cid, eid, row)
	if err != nil {
		return err
	}
	private(c)
	return middleware.Render(c, http.StatusOK, PutBackAsk(c.Request().URL.Path, p))
}

// PutBack writes the values the preview showed, leaving any filled in since.
func (h *Handler) PutBack(c *echo.Context) error {
	cid, eid, row, v, err := h.sheet(c)
	if err != nil {
		return err
	}
	if err := h.putter.PutBack(c.Request().Context(), cid, eid, row, v.UserID); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
