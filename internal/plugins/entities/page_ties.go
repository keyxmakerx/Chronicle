package entities

// page_ties.go gathers what one page is tied to, as one viewer may know it:
// the pages it is linked with, the maps it is marked on, the quests and other
// pages that mention it, and the game nights it was part of. The "How it fits
// in" block reads it as a sentence (page_fit.go) and quick search as rows to
// step through (TiesAPI). It stores nothing and decides nothing about who may
// see what: every source answers for the viewer it is given.

import (
	"context"
	"github.com/keyxmakerx/chronicle/internal/nightlink"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// TiedPage is a page linked with another one. Label reads from the other page:
// "ruled by" on a town names who rules it.
type TiedPage struct {
	Label, ID, Name string
	DmOnly          bool
}

// TiedMap is a map a page is marked on.
type TiedMap struct {
	ID, Name string
	DmOnly   bool
}

// TiedNight is a game night a page belongs to.
type TiedNight struct {
	ID, Name string
	Date     string // YYYY-MM-DD
	// Away is set when the viewer said they weren't coming, or isn't a
	// player: the page then speaks of the party, not of them.
	Away bool
}

// TieSource reads the ties other plugins keep. Every answer is for the viewer
// in cc and userID; what they may not see is absent. A tie only the DM team
// can see is marked DmOnly.
type TieSource interface {
	TiedPages(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string) ([]TiedPage, error)
	TiedMaps(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string) ([]TiedMap, error)
	// TiedNights is the last night the party saw the page and the coming one
	// it is part of; either may be nil. Someone who is not in the campaign
	// gets neither.
	TiedNights(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string, now time.Time) (last, next *TiedNight, err error)
}

// SetTieSource wires the ties other plugins keep.
func (h *Handler) SetTieSource(s TieSource) { h.ties = s }

// pageTies is everything one viewer may know a page is tied to.
type pageTies struct {
	Pages    []TiedPage
	Maps     []TiedMap
	Quests   []TiedPage // pages of a quest category that mention it
	Mentions []TiedPage // any other page that does
	Last     *TiedNight
	Next     *TiedNight
}

// isQuestSlug is whether a category is the campaign's quests.
func isQuestSlug(slug string) bool { return slug == "quest" || slug == "quests" }

// asPlayerReader is the context a page is read in: the viewer's own, or a
// plain player's while an owner or co-DM is viewing as one.
func asPlayerReader(cc *campaigns.CampaignContext, asPlayer bool) *campaigns.CampaignContext {
	if !asPlayer {
		return cc
	}
	pc := *cc
	pc.MemberRole = campaigns.RolePlayer
	pc.IsDmGranted = false
	pc.IsSiteAdmin = false
	return &pc
}

// tiesOf gathers a page's ties. The caller has checked that the viewer may
// open the page. One source failing leaves its ties out rather than the rest.
func (h *Handler) tiesOf(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string, now time.Time) pageTies {
	var t pageTies
	failed := func(what string, err error) {
		slog.Warn("reading what a page is tied to failed", slog.String("what", what),
			slog.String("campaign_id", cc.Campaign.ID), slog.String("entity_id", entityID), slog.Any("error", err))
	}
	var err error
	if h.ties != nil {
		if t.Pages, err = h.ties.TiedPages(ctx, cc, entityID, userID); err != nil {
			failed("pages", err)
		}
		if t.Maps, err = h.ties.TiedMaps(ctx, cc, entityID, userID); err != nil {
			failed("maps", err)
		}
		if t.Last, t.Next, err = h.ties.TiedNights(ctx, cc, entityID, userID, now); err != nil {
			failed("nights", err)
		}
	}
	back, err := h.backlinksFor(ctx, cc.Campaign.ID, entityID, cc.VisibilityRole(), userID, cc.CanAuthorDmOnly())
	if err != nil {
		failed("mentions", err)
	}
	// A page already named by its link isn't named again for mentioning it.
	named := map[string]bool{}
	for _, p := range t.Pages {
		named[p.ID] = true
	}
	for _, b := range back {
		if named[b.Entity.ID] {
			continue
		}
		p := TiedPage{ID: b.Entity.ID, Name: b.Entity.Name, DmOnly: b.DmOnly}
		if isQuestSlug(b.Entity.TypeSlug) {
			t.Quests = append(t.Quests, p)
		} else {
			t.Mentions = append(t.Mentions, p)
		}
	}
	return t
}

// tieRow is one thing a page is tied to, as quick search lists it.
type tieRow struct {
	Label string `json:"label"`
	Name  string `json:"name"`
	Line  string `json:"line,omitempty"`
	// Date and DateForm say a night's date for the browser to write the
	// reader's own way; Line has it in words already, for a reader without.
	Date     string            `json:"date,omitempty"`
	DateForm timeutil.DateForm `json:"dateForm,omitempty"`
	// ID is set for a page, which can be stepped into in its turn.
	ID     string `json:"id,omitempty"`
	Href   string `json:"href"`
	DmOnly bool   `json:"dmOnly,omitempty"`
}

// tieRowLimits keep one page's list short enough to step through.
const (
	tieRowPages    = 10
	tieRowQuests   = 5
	tieRowMentions = 6
)

// TiesAPI is a page's first line and what it is tied to, for quick search.
// GET /campaigns/:id/entities/:eid/ties
func (h *Handler) TiesAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	cc = asPlayerReader(cc, campaigns.ViewingAsPlayer(c, cc))
	ctx, userID := c.Request().Context(), auth.GetUserID(c)
	entity, err := h.service.GetByID(ctx, c.Param("eid"))
	if err != nil {
		return err
	}
	if entity.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("entity not found")
	}
	access, err := h.service.CheckEntityAccess(ctx, entity.ID, cc.VisibilityRole(), userID)
	if err != nil || access == nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}

	base := "/campaigns/" + cc.Campaign.ID
	line := h.firstLines(ctx, cc, userID)
	t := h.tiesOf(ctx, cc, entity.ID, userID, time.Now())
	rows := []tieRow{}
	add := func(label string, list []TiedPage, limit int) {
		for i, p := range list {
			if i == limit {
				break
			}
			l := label
			if l == "" {
				l = labelCase(p.Label)
			}
			rows = append(rows, tieRow{Label: l, Name: p.Name, Line: line(p.ID), ID: p.ID, Href: base + "/entities/" + p.ID, DmOnly: p.DmOnly})
		}
	}
	add("", t.Pages, tieRowPages)
	add("Quest", t.Quests, tieRowQuests)
	add("Mentioned on", t.Mentions, tieRowMentions)
	for _, m := range t.Maps {
		rows = append(rows, tieRow{Label: "On the map", Name: m.Name, Href: base + "/maps/" + m.ID, DmOnly: m.DmOnly})
	}
	night := func(label string, n *TiedNight) {
		if n == nil {
			return
		}
		words, form := nightDay(n.Date, timeutil.DateWeekday, time.Now())
		rows = append(rows, tieRow{Label: label, Name: n.Name, Line: words, Date: n.Date, DateForm: form, Href: nightlink.Href(cc.Campaign.ID, n.ID, n.Date, false)})
	}
	night("Last seen", t.Last)
	night("Next game", t.Next)
	return c.JSON(http.StatusOK, map[string]any{
		"id": entity.ID, "name": entity.Name, "kind": entity.TypeName, "line": line(entity.ID),
		"href": base + "/entities/" + entity.ID, "rows": rows,
	})
}

// firstLines answers a page's first paragraph as this viewer may read it: the
// version for the calendar's era, with secrets and hidden names left out, and
// nothing for a page that keeps its text out of its hover card or whose layout
// keeps it for the Director's team.
func (h *Handler) firstLines(ctx context.Context, cc *campaigns.CampaignContext, userID string) func(id string) string {
	era := sync.OnceValue(func() int { return h.currentEraID(ctx, cc, userID) })
	return func(id string) string {
		e, err := h.service.GetByID(ctx, id)
		if err != nil || e.CampaignID != cc.Campaign.ID {
			return ""
		}
		if et, err := h.service.GetEntityTypeByID(ctx, e.EntityTypeID); err == nil && h.wearsEras(ctx, cc, e, et) {
			e = h.inEra(ctx, e, era())
		}
		if e.EntryHTML == nil || !e.EffectivePopupConfig().ShowEntry {
			return ""
		}
		if !cc.CanAuthorDmOnly() && h.service.KeptFromPlayers(ctx, entryBlock, e)[e.ID] {
			return ""
		}
		_, served, _ := serveText(ctx, h.service, cc.Campaign.ID, cc.VisibilityRole(), userID, nil, e.EntryHTML)
		return startHereFirstLine(deref(served))
	}
}

// nightDay is a night's date in words and the form they are in: the one asked
// for, or the full date when it is not this year's.
func nightDay(date string, form timeutil.DateForm, now time.Time) (string, timeutil.DateForm) {
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return "", ""
	}
	if d.Year() != now.Year() {
		form = timeutil.DateLong
	}
	return timeutil.FixedDate(d, form), form
}

// labelCase is a link's name as a label: "In Inventory Of" reads "In inventory of".
func labelCase(label string) string {
	s := lowerWords(label)
	if s == "" {
		return "Linked with"
	}
	return upperFirst(s)
}

// viewedAsPlayer is the block's half of asPlayerReader's question.
func viewedAsPlayer(ctx context.Context, cc *campaigns.CampaignContext) bool {
	return cc.CanAuthorDmOnly() && layouts.IsViewingAsPlayer(ctx)
}

// lowerWords lowers each word that is only capitalised, and leaves one with
// capitals of its own ("NPC of") as it is.
func lowerWords(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if rest := []rune(w)[1:]; string(rest) == strings.ToLower(string(rest)) {
			words[i] = strings.ToLower(w)
		}
	}
	return strings.Join(words, " ")
}
