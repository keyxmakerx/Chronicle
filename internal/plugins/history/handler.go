package history

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// activityLimit is how many recent changes the page reads from each source.
const activityLimit = 200

// Activity is one change on the history list that is not a save point: an
// edit, a sheet change, a calendar move.
type Activity struct {
	At    time.Time
	Who   string
	Words string
	// Area picks the row's mark and tab: page, sheet, dates (the calendar
	// and timelines), people or other.
	Area string
	// Href leads to where the change can be undone or looked at; HrefWord is
	// its word ("Undo…", "Open"). Empty draws no word.
	Href, HrefWord string
}

// Viewer is who is reading the change list. Changes to a page the viewer
// cannot see are left out, so the list never names a hidden page.
type Viewer struct {
	UserID string
	// Role is the campaign role pages are checked against (a co-DM counts
	// as owner for dm-only pages, not for someone's private page).
	Role int
	// Owner skips the check: the owner sees every page.
	Owner bool
}

// ActivitySource lists a campaign's recent changes, newest first, from every
// record that keeps them (the activity log and sheet history). More reports
// that older changes were left out.
type ActivitySource interface {
	Recent(ctx context.Context, campaignID string, viewer Viewer, limit int) (acts []Activity, more bool, err error)
}

// Member is a campaign member the Director can give the history to.
type Member struct {
	UserID, Name string
}

// MemberSource lists the members who are not on the Director team.
type MemberSource interface {
	OtherMembers(ctx context.Context, campaignID string) ([]Member, error)
}

// Recorder writes an entry in the campaign's activity log.
type Recorder interface {
	Record(ctx context.Context, campaignID, userID, action string, details map[string]any)
}

// Handler serves the History page and its actions.
type Handler struct {
	svc      *Service
	activity ActivitySource
	members  MemberSource
	recorder Recorder
	zone     func(ctx context.Context, userID string) *time.Location
}

// SetRecorder logs save point actions in the campaign's activity log.
func (h *Handler) SetRecorder(r Recorder) { h.recorder = r }

func (h *Handler) record(c *echo.Context, campaignID, action string, details map[string]any) {
	if h.recorder != nil {
		h.recorder.Record(c.Request().Context(), campaignID, auth.GetUserID(c), action, details)
	}
}

// Audit actions, written as words by the audit plugin.
const (
	actionMade        = "save_point.made"
	actionRenamed     = "save_point.renamed"
	actionDeleted     = "save_point.deleted"
	actionWentBack    = "save_point.went_back"
	actionAccessGiven = "save_point.access_given"
	actionAccessTaken = "save_point.access_taken"
)

// NewHandler wires the service and the page's sources; activity and members
// may be nil (the page then lists save points only).
func NewHandler(svc *Service, activity ActivitySource, members MemberSource) *Handler {
	return &Handler{svc: svc, activity: activity, members: members}
}

// SetZone gives the page each person's time zone for its days and times.
func (h *Handler) SetZone(zone func(ctx context.Context, userID string) *time.Location) {
	h.zone = zone
}

// Director reports whether the viewer is on the Director team: the owner or a
// co-DM. They rename save points and give access.
func Director(cc *campaigns.CampaignContext) bool {
	return cc != nil && cc.CanAuthorDmOnly()
}

// Owner reports whether the viewer owns the campaign. Only the owner goes
// back, deletes a save point and reads the change list, which is the
// owner-only activity log.
func Owner(cc *campaigns.CampaignContext) bool {
	return cc != nil && cc.MemberRole >= campaigns.RoleOwner
}

// canSee reports whether the viewer may open the history: the Director team,
// or a member they gave it to whose access has not run out.
func (h *Handler) canSee(c *echo.Context, cc *campaigns.CampaignContext) (bool, error) {
	if Director(cc) {
		return true, nil
	}
	uid := auth.GetUserID(c)
	if uid == "" || cc.MemberRole < campaigns.RolePlayer {
		return false, nil
	}
	return h.svc.repo.HasGrant(c.Request().Context(), cc.Campaign.ID, uid, h.svc.now())
}

// Who an action needs.
const (
	needSee = iota
	needDirector
	needOwner
)

func (h *Handler) guard(c *echo.Context, need int) (*campaigns.CampaignContext, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return nil, apperror.NewNotFound("campaign not found")
	}
	if need == needOwner {
		if !Owner(cc) {
			return nil, apperror.NewForbidden("Only the campaign's owner can do this.")
		}
		return cc, nil
	}
	if need == needDirector {
		if !Director(cc) {
			return nil, apperror.NewForbidden("Only the game master and co-game masters can do this.")
		}
		return cc, nil
	}
	ok, err := h.canSee(c, cc)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperror.NewForbidden("Only the game master and co-game masters can see the campaign's history.")
	}
	return cc, nil
}

func (h *Handler) loc(c *echo.Context) *time.Location {
	if h.zone != nil {
		if l := h.zone(c.Request().Context(), auth.GetUserID(c)); l != nil {
			return l
		}
	}
	return time.UTC
}

// Page draws Campaign settings › History.
func (h *Handler) Page(c *echo.Context) error {
	cc, err := h.guard(c, needSee)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	v := PageView{
		CC: cc, CSRF: middleware.GetCSRFToken(c), Director: Director(cc), Owner: Owner(cc),
		Filter: c.QueryParam("show"), Loc: h.loc(c), Now: h.svc.now(),
	}
	if v.Points, err = h.svc.repo.SavePoints(ctx, cc.Campaign.ID); err != nil {
		return err
	}
	if v.Rewinds, err = h.svc.repo.Rewinds(ctx, cc.Campaign.ID, 50); err != nil {
		return err
	}
	// The change list is the owner's: it is the activity log, which only the
	// owner reads. Co-DMs and members let in see the save points.
	more := false
	if h.activity != nil && v.Owner {
		viewer := Viewer{UserID: auth.GetUserID(c), Role: cc.VisibilityRole(), Owner: cc.MemberRole >= campaigns.RoleOwner}
		if v.Activity, more, err = h.activity.Recent(ctx, cc.Campaign.ID, viewer, activityLimit); err != nil {
			return err
		}
	}
	v.Selected = pickSavePoint(v.Points, c.QueryParam("point"))
	if v.Selected != nil {
		v.Since = changesSince(v.Activity, v.Selected.CreatedAt, more)
	}
	if v.Director {
		if v.Grants, err = h.svc.repo.Grants(ctx, cc.Campaign.ID); err != nil {
			return err
		}
		if h.members != nil {
			if v.Members, err = h.members.OtherMembers(ctx, cc.Campaign.ID); err != nil {
				return err
			}
		}
		if v.Owner {
			v.Progress = h.svc.Progress(cc.Campaign.ID)
			if v.Progress != nil && (v.Progress.Done || v.Progress.Failed) {
				h.svc.ClearProgress(cc.Campaign.ID)
			}
		}
	}
	v.Rows = historyRows(v)
	return middleware.Render(c, http.StatusOK, HistoryPage(v))
}

// pickSavePoint is the save point the side panel shows: the one asked for,
// else the newest.
func pickSavePoint(points []SavePoint, id string) *SavePoint {
	for i := range points {
		if points[i].ID == id {
			return &points[i]
		}
	}
	if len(points) > 0 {
		return &points[0]
	}
	return nil
}

// SinceCount is what going back to a save point would undo, as far as the
// records read show. AtLeast marks a count cut short: the list read did not
// reach back to the save point.
type SinceCount struct {
	Total   int
	ByArea  map[string]int
	AtLeast bool
}

func changesSince(acts []Activity, at time.Time, more bool) SinceCount {
	out := SinceCount{ByArea: map[string]int{}}
	reached := false
	for _, a := range acts {
		if a.At.After(at) {
			out.Total++
			out.ByArea[a.Area]++
		} else {
			reached = true
		}
	}
	out.AtLeast = more && !reached
	return out
}

// Make saves the campaign as it is now under the name typed. The Director
// team and anyone they gave the history to may.
func (h *Handler) Make(c *echo.Context) error {
	cc, err := h.guard(c, needSee)
	if err != nil {
		return err
	}
	if h.svc.pause.Paused(cc.Campaign.ID) {
		return apperror.NewConflict("This campaign is going back right now.")
	}
	sp, err := h.svc.MakeSavePoint(c.Request().Context(), cc.Campaign.ID, c.FormValue("name"), KindYours, auth.GetUserID(c), "")
	if err != nil {
		return err
	}
	h.record(c, cc.Campaign.ID, actionMade, map[string]any{"name": sp.Name})
	return redirect(c, historyURL(cc.Campaign.ID)+"?point="+sp.ID)
}

// Rename changes a save point's name.
func (h *Handler) Rename(c *echo.Context) error {
	cc, err := h.guard(c, needDirector)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(c.FormValue("name"))
	if name == "" {
		return apperror.NewBadRequest("Give the save point a name.")
	}
	if len([]rune(name)) > maxNameLen {
		name = string([]rune(name)[:maxNameLen])
	}
	if err := h.svc.repo.RenameSavePoint(c.Request().Context(), cc.Campaign.ID, c.Param("sid"), name); err != nil {
		return err
	}
	h.record(c, cc.Campaign.ID, actionRenamed, map[string]any{"name": name})
	return redirect(c, historyURL(cc.Campaign.ID)+"?point="+c.Param("sid"))
}

// Delete removes a save point for good. The page asks first.
func (h *Handler) Delete(c *echo.Context) error {
	cc, err := h.guard(c, needOwner)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	sp, err := h.svc.repo.SavePoint(ctx, cc.Campaign.ID, c.Param("sid"))
	if err != nil {
		return err
	}
	if sp == nil {
		return apperror.NewNotFound("That save point is gone.")
	}
	// The copy made before going back is how going back is undone; Chronicle
	// deletes old ones itself.
	if sp.Kind == KindBeforeGoingBack {
		return apperror.NewBadRequest("This copy is how going back is undone, so it can't be deleted. Chronicle removes old ones by itself.")
	}
	if err := h.svc.repo.DeleteSavePoint(ctx, cc.Campaign.ID, sp.ID); err != nil {
		return err
	}
	h.record(c, cc.Campaign.ID, actionDeleted, map[string]any{"name": sp.Name})
	return redirect(c, historyURL(cc.Campaign.ID))
}

// Back starts taking the campaign back to a save point and returns to the
// page, which shows how it is going.
func (h *Handler) Back(c *echo.Context) error {
	cc, err := h.guard(c, needOwner)
	if err != nil {
		return err
	}
	if _, err := h.svc.GoBack(c.Request().Context(), cc.Campaign.ID, c.Param("sid"), auth.GetUserID(c)); err != nil {
		return err
	}
	h.record(c, cc.Campaign.ID, actionWentBack, map[string]any{"save_point_id": c.Param("sid")})
	return redirect(c, historyURL(cc.Campaign.ID))
}

// Status answers the page's look at how going back is getting on. Once it has
// finished, it sends the page to reload, which shows the outcome.
func (h *Handler) Status(c *echo.Context) error {
	cc, err := h.guard(c, needOwner)
	if err != nil {
		return err
	}
	p := h.svc.Progress(cc.Campaign.ID)
	if p == nil || p.Done || p.Failed {
		c.Response().Header().Set("HX-Redirect", historyURL(cc.Campaign.ID))
		return c.NoContent(http.StatusNoContent)
	}
	return middleware.Render(c, http.StatusOK, progressBlock(cc.Campaign.ID, p))
}

// Grant gives a member the history for a week, a month or for good.
func (h *Handler) Grant(c *echo.Context) error {
	cc, err := h.guard(c, needDirector)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	uid := c.FormValue("user_id")
	if h.members == nil {
		return apperror.NewBadRequest("Members could not be read.")
	}
	members, err := h.members.OtherMembers(ctx, cc.Campaign.ID)
	if err != nil {
		return err
	}
	found := false
	for _, m := range members {
		found = found || m.UserID == uid
	}
	if !found {
		return apperror.NewBadRequest("Pick a member of this campaign.")
	}
	var until *time.Time
	switch c.FormValue("for") {
	case "week":
		t := h.svc.now().Add(7 * 24 * time.Hour)
		until = &t
	case "month":
		t := h.svc.now().AddDate(0, 1, 0)
		until = &t
	case "good":
	default:
		return apperror.NewBadRequest("Choose how long.")
	}
	if err := h.svc.repo.SetGrant(ctx, cc.Campaign.ID, uid, auth.GetUserID(c), until); err != nil {
		return err
	}
	h.record(c, cc.Campaign.ID, actionAccessGiven, map[string]any{"user_id": uid, "for": c.FormValue("for")})
	return redirect(c, historyURL(cc.Campaign.ID)+"#access")
}

// Ungrant takes the history back from a member.
func (h *Handler) Ungrant(c *echo.Context) error {
	cc, err := h.guard(c, needDirector)
	if err != nil {
		return err
	}
	if err := h.svc.repo.RemoveGrant(c.Request().Context(), cc.Campaign.ID, c.Param("uid")); err != nil {
		return err
	}
	h.record(c, cc.Campaign.ID, actionAccessTaken, map[string]any{"user_id": c.Param("uid")})
	return redirect(c, historyURL(cc.Campaign.ID)+"#access")
}

func historyURL(campaignID string) string { return "/campaigns/" + campaignID + "/history" }

// redirect sends a form post back to a page, the htmx way when htmx sent it.
func redirect(c *echo.Context, to string) error {
	if middleware.IsHTMX(c) {
		c.Response().Header().Set("HX-Redirect", to)
		return c.NoContent(http.StatusNoContent)
	}
	return c.Redirect(http.StatusSeeOther, to)
}

// RowKind tells the page how to draw a row.
type RowKind int

const (
	RowChange RowKind = iota
	RowSavePoint
	RowRewind
)

// Row is one line of the history list.
type Row struct {
	Kind   RowKind
	At     time.Time
	Change Activity
	Point  *SavePoint
	Rewind *Rewind
}

// Day is the rows of one day, newest first. Label is "Today" or "Yesterday"
// for those two days and empty for the rest, which show At as a date.
type Day struct {
	Key   string
	Label string
	At    time.Time
	Rows  []Row
}

// PageView is everything the History page draws.
type PageView struct {
	CC       *campaigns.CampaignContext
	CSRF     string
	Director bool
	Owner    bool
	Filter   string
	Loc      *time.Location
	Now      time.Time

	Points   []SavePoint
	Rewinds  []Rewind
	Activity []Activity
	Selected *SavePoint
	Since    SinceCount
	Grants   []Grant
	Members  []Member
	Progress *Progress
	Rows     []Day
}

// historyFilters are the page's tabs, by the areas each shows.
var historyFilters = map[string]map[string]bool{
	"pages":  {"page": true},
	"sheets": {"sheet": true},
	"dates":  {"dates": true},
}

// historyRows merges save points, times the campaign went back and changes
// into one list, newest first, cut into days in the viewer's zone.
func historyRows(v PageView) []Day {
	var rows []Row
	areas := historyFilters[v.Filter]
	for i := range v.Points {
		rows = append(rows, Row{Kind: RowSavePoint, At: v.Points[i].CreatedAt, Point: &v.Points[i]})
	}
	for i := range v.Rewinds {
		rows = append(rows, Row{Kind: RowRewind, At: v.Rewinds[i].StartedAt, Rewind: &v.Rewinds[i]})
	}
	for _, a := range v.Activity {
		if areas != nil && !areas[a.Area] {
			continue
		}
		rows = append(rows, Row{Kind: RowChange, At: a.At, Change: a})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].At.After(rows[j].At) })

	loc := v.Loc
	if loc == nil {
		loc = time.UTC
	}
	today := v.Now.In(loc).Format("2006-01-02")
	yesterday := v.Now.In(loc).AddDate(0, 0, -1).Format("2006-01-02")
	var out []Day
	for _, r := range rows {
		t := r.At.In(loc)
		key := t.Format("2006-01-02")
		label := ""
		switch key {
		case today:
			label = "Today"
		case yesterday:
			label = "Yesterday"
		}
		if len(out) == 0 || out[len(out)-1].Key != key {
			out = append(out, Day{Key: key, Label: label, At: t})
		}
		out[len(out)-1].Rows = append(out[len(out)-1].Rows, r)
	}
	return out
}
