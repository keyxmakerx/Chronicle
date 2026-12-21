package entities

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// hero_changes_handler.go is the Directors' side of when players may change
// their hero's picks: the section on the Characters page that sets the times
// and reopens one hero. The player's side is the lock the hero builder shows
// and the fields door enforces (hero_changes.go).

// HeroChangesView is the Directors' section; nil for everyone else.
type HeroChangesView struct {
	CampaignID string
	CSRFToken  string
	// Ruled is false when players may change their picks any time.
	Ruled   bool
	Summary string
	// The form starts from the stored rule, or from suggested numbers.
	AfterMaking bool
	MakingDays  int
	AfterLevel  bool
	FromLevel   int
	LevelDays   int
	// Rows is each claimed hero with its state, shown only under a rule.
	Rows []HeroChangeRow
	// Open keeps the form unfolded after a save that was refused.
	Open bool
}

// HeroChangeRow is one claimed hero in the Directors' list.
type HeroChangeRow struct {
	ID     string
	Name   string
	Player string
	State  string
	Open   bool
	// Asked says the player asked for more time and the ask waits.
	Asked bool
}

// heroRuleSummary says the rule in one sentence, as the Directors read it.
func heroRuleSummary(rule *campaigns.HeroChangeRule) string { return rule.Summary() }

// heroLockState is a hero's lock as the Directors' list says it.
func heroLockState(l HeroLock, now time.Time) string {
	switch {
	case l.Open && l.Until != nil:
		s := "Open " + dayWord(l.DaysLeft(now)) + " more"
		if l.Reopened {
			s += ", reopened by a Director"
		}
		return s
	case l.Open:
		return "Open"
	case l.NextLevel > 0:
		return fmt.Sprintf("Locked until level %d", l.NextLevel)
	}
	return "Locked"
}

// heroChangesSection gathers the Directors' section. heroes are the claimed
// characters the page lists. nil when the viewer is not a Director or the
// feature is not wired; a failed read leaves the section out.
func (h *Handler) heroChangesSection(c *echo.Context, cc *campaigns.CampaignContext, heroes []CastMember) *HeroChangesView {
	if h.heroChanges == nil || !cc.CanAuthorDmOnly() {
		return nil
	}
	ctx := c.Request().Context()
	rule, err := h.heroChanges.Rule(ctx, cc.Campaign.ID)
	if err != nil {
		slog.Warn("cast page: hero change rule failed", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return nil
	}
	f := rule.FormValues()
	v := &HeroChangesView{
		CampaignID: cc.Campaign.ID, CSRFToken: middleware.GetCSRFToken(c),
		Ruled: f.Ruled, Summary: heroRuleSummary(rule),
		AfterMaking: f.AfterMaking, MakingDays: f.MakingDays,
		AfterLevel: f.AfterLevel, FromLevel: f.FromLevel, LevelDays: f.LevelDays,
	}
	if rule == nil {
		return v
	}
	var claimed []Entity
	for _, m := range heroes {
		if m.Entity.OwnerUserID != nil {
			claimed = append(claimed, m.Entity)
		}
	}
	if len(claimed) == 0 {
		return v
	}
	locks, err := h.heroChanges.Locks(ctx, cc.Campaign.ID, claimed)
	if err != nil {
		slog.Warn("cast page: hero locks failed", slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return v
	}
	names := map[string]string{}
	if h.memberLister != nil {
		if members, err := h.memberLister.ListMembers(ctx, cc.Campaign.ID); err == nil {
			for _, m := range members {
				names[m.UserID] = m.DisplayName
			}
		}
	}
	now := h.heroChanges.now()
	for _, e := range claimed {
		player := strings.TrimSpace(names[*e.OwnerUserID])
		if player == "" {
			player = "a player"
		}
		l := locks[e.ID]
		row := HeroChangeRow{ID: e.ID, Name: e.Name, Player: player, State: heroLockState(l, now), Open: l.Open, Asked: l.Asked != nil}
		if row.Asked {
			row.State += ", " + player + " asked for more time on " + l.Asked.Format("2 Jan")
		}
		v.Rows = append(v.Rows, row)
	}
	return v
}

// SaveHeroChanges stores when players may change their hero's picks.
// Directors only; anyone else is answered as if the route were absent.
//
// Route: POST /campaigns/:id/characters/hero-changes
func (h *Handler) SaveHeroChanges(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.heroChanges == nil || !cc.CanAuthorDmOnly() {
		return apperror.NewNotFound("page not found")
	}
	var form campaigns.HeroChangeForm
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 8*1024)
	if err := c.Bind(&form); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	rule, err := form.Rule()
	if err != nil {
		return h.castClaimedPageAlert(c, cc, heroSentence(apperror.SafeMessage(err)))
	}
	if err := h.heroChanges.SaveRule(c.Request().Context(), cc.Campaign.ID, rule); err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusBadRequest {
			return h.castClaimedPageAlert(c, cc, heroSentence(apperror.SafeMessage(err)))
		}
		return err
	}
	return h.castClaimedPage(c, cc, "Saved. "+heroRuleSummary(rule))
}

// ReopenHeroChanges opens one claimed hero's picks for some days, whatever
// the campaign's times say. Directors only.
//
// Route: POST /campaigns/:id/characters/hero-changes/:eid/reopen
func (h *Handler) ReopenHeroChanges(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.heroChanges == nil || !cc.CanAuthorDmOnly() {
		return apperror.NewNotFound("page not found")
	}
	var req struct {
		Days string `form:"days"`
	}
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 8*1024)
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	ctx := c.Request().Context()
	e, err := h.service.GetByID(ctx, c.Param("eid"))
	if err != nil {
		return err
	}
	if e.CampaignID != cc.Campaign.ID || e.OwnerUserID == nil {
		return apperror.NewNotFound("character not found")
	}
	n := formInt(req.Days)
	if err := h.heroChanges.Reopen(ctx, e, n, auth.GetUserID(c)); err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == http.StatusBadRequest {
			return h.castClaimedPageAlert(c, cc, apperror.SafeMessage(err)+".")
		}
		return err
	}
	return h.castClaimedPage(c, cc, fmt.Sprintf("%s's picks are open for %s.", e.Name, dayWord(n)))
}

// AskHeroChanges is a hero's player asking the Directors for more time to
// change its picks, once the campaign's times have shut them. Only the
// player who holds the hero may ask; anyone else is told it isn't there.
//
// Route: POST /campaigns/:id/entities/:eid/hero-changes/ask
func (h *Handler) AskHeroChanges(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.heroChanges == nil {
		return apperror.NewNotFound("page not found")
	}
	ctx := c.Request().Context()
	e, err := h.service.GetByID(ctx, c.Param("eid"))
	if err != nil {
		return err
	}
	user := auth.GetUserID(c)
	if e.CampaignID != cc.Campaign.ID || e.OwnerUserID == nil || *e.OwnerUserID != user || user == "" {
		return apperror.NewNotFound("character not found")
	}
	lock, err := h.heroChanges.Ask(ctx, e, user)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"lock": lock})
}

// HeroChangesAPI is a hero's change window as its player's page shows it:
// the lock, and where the creator opens on the hero while its picks are
// open. Only the player who holds the hero reads it.
//
// Route: GET /campaigns/:id/entities/:eid/hero-changes
func (h *Handler) HeroChangesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx := c.Request().Context()
	e, err := h.service.GetByID(ctx, c.Param("eid"))
	if err != nil {
		return err
	}
	user := auth.GetUserID(c)
	if e.CampaignID != cc.Campaign.ID || e.OwnerUserID == nil || *e.OwnerUserID != user || user == "" {
		return apperror.NewNotFound("character not found")
	}
	lock := HeroLock{Open: true}
	if h.heroChanges != nil {
		if lock, err = h.heroChanges.Lock(ctx, e); err != nil {
			return err
		}
	}
	out := map[string]any{"lock": lock}
	if lock.Open {
		out["builder"] = "/campaigns/" + cc.Campaign.ID + "/characters/new?hero=" + e.ID
	}
	return c.JSON(http.StatusOK, out)
}

// NotNowHeroChanges drops one hero's waiting ask for more time; its picks
// stay shut. Directors only.
//
// Route: POST /campaigns/:id/characters/hero-changes/:eid/not-now
func (h *Handler) NotNowHeroChanges(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.heroChanges == nil || !cc.CanAuthorDmOnly() {
		return apperror.NewNotFound("page not found")
	}
	ctx := c.Request().Context()
	e, err := h.service.GetByID(ctx, c.Param("eid"))
	if err != nil {
		return err
	}
	if e.CampaignID != cc.Campaign.ID || e.OwnerUserID == nil {
		return apperror.NewNotFound("character not found")
	}
	if err := h.heroChanges.NotNow(ctx, e); err != nil {
		return err
	}
	return h.castClaimedPage(c, cc, e.Name+"'s picks stay as they are.")
}

// heroSentence ends a refusal with a full stop and starts it with a capital,
// as the page's alerts read.
func heroSentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// formInt reads a whole number from a form field; 0 when it is not one.
func formInt(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}
