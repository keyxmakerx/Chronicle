package notes

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// A page holds two kinds of note: jots (this package) and Player Notes (the
// entity_notes widget). Each keeps its own table, its own readers and its own
// routes. The Journal lists the ones the viewer wrote, side by side, and the
// Jot notes panel joins the two in the browser from each kind's own gated
// route. Nothing here reads anyone else's note.

// PlayerNotes is the Player Notes side, supplied by an adapter in
// internal/app so this widget never imports the other.
type PlayerNotes interface {
	// On reports whether the campaign has Player Notes switched on.
	On(ctx context.Context, campaignID string) (bool, error)
	// Own returns the Player Notes v wrote in the campaign, none while they
	// are switched off. It must never return another person's note.
	Own(ctx context.Context, campaignID string, v permissions.Viewer) ([]PageNote, error)
}

// The kinds a PageNote can be.
const (
	PageNoteJot    = "jot"
	PageNotePlayer = "player"
)

// VisibilityGMScribe is a Player Note's older audience: the GMs and every
// Scribe. No note in this package has it; a PageNote only reports it.
const VisibilityGMScribe Visibility = "gm_scribe"

// PageNote is one note the viewer left on a page, as the Journal lists it.
type PageNote struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	EntityID   string     `json:"entityId"`
	PageName   string     `json:"pageName,omitempty"` // "" when the viewer can't open the page now
	UserID     string     `json:"userId"`
	Title      string     `json:"title"`
	Snippet    string     `json:"snippet,omitempty"`
	Visibility Visibility `json:"visibility"`
	Pinned     bool       `json:"pinned"`
	Archived   bool       `json:"archived"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`

	// Text is the note in plain words, for the snippet and the search.
	Text string `json:"-"`
}

// SetPlayerNotes wires the Player Notes in. Without it the lists hold jots
// only.
func (h *Handler) SetPlayerNotes(p PlayerNotes) { h.playerNotes = p }

// playerNotesOn is whether the panel should ask for Player Notes. An
// unreadable switch counts as off; the routes check it again.
func (h *Handler) playerNotesOn(c *echo.Context, cc *campaigns.CampaignContext) bool {
	if h.playerNotes == nil {
		return false
	}
	on, err := h.playerNotes.On(c.Request().Context(), cc.Campaign.ID)
	return err == nil && on
}

// OnPages lists the notes the viewer wrote on pages, newest edit first
// (GET /campaigns/:id/notes/on-pages[?q=…]). With q, only those whose title,
// page or text holds it, each with the matching line as its snippet.
func (h *Handler) OnPages(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx := c.Request().Context()
	viewer := viewerFor(c, cc)

	rows := []PageNote{}
	jotsOn := true
	if h.jotsGate != nil {
		on, err := h.jotsGate(ctx, cc.Campaign.ID)
		if err != nil {
			return apperror.NewInternal(err)
		}
		jotsOn = on
	}
	if jotsOn {
		own, err := h.service.OwnJots(ctx, cc.Campaign.ID, viewer)
		if err != nil {
			return err
		}
		rows = append(rows, own...)
	}
	if h.playerNotes != nil {
		own, err := h.playerNotes.Own(ctx, cc.Campaign.ID, viewer)
		if err != nil {
			return err
		}
		rows = append(rows, own...)
	}
	h.namePages(ctx, cc.Campaign.ID, viewer, rows)
	// A Player Note is read on its page, so its writer loses it with the
	// page. A jot stays readable to its writer, page or no page.
	rows = slices.DeleteFunc(rows, func(r PageNote) bool { return r.Kind == PageNotePlayer && r.PageName == "" })
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].UpdatedAt.After(rows[j].UpdatedAt) })
	return c.JSON(http.StatusOK, matchPageNotes(rows, c.QueryParam("q")))
}

// namePages fills PageName for the pages the viewer may open. A failed
// look-up leaves them unnamed, which hides rather than shows.
func (h *Handler) namePages(ctx context.Context, campaignID string, v permissions.Viewer, rows []PageNote) {
	if h.pageNamer == nil || len(rows) == 0 {
		return
	}
	seen := map[string]bool{}
	var ids []string
	for i := range rows {
		if !seen[rows[i].EntityID] {
			seen[rows[i].EntityID] = true
			ids = append(ids, rows[i].EntityID)
		}
	}
	names, err := h.pageNamer.PageNames(ctx, campaignID, v, ids)
	if err != nil {
		slog.Warn("naming the pages of page notes failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return
	}
	for i := range rows {
		rows[i].PageName = names[rows[i].EntityID]
	}
}

// matchPageNotes keeps the rows that hold q and fills each row's snippet.
func matchPageNotes(rows []PageNote, q string) []PageNote {
	q = strings.TrimSpace(q)
	out := make([]PageNote, 0, len(rows))
	for _, r := range rows {
		r.Snippet = snippet(r.Text, snippetLen)
		if q != "" {
			if m := matchSnippet(r.Text, q); m != "" {
				r.Snippet = m
			} else if !containsFold(r.Title, q) && !containsFold(r.PageName, q) {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

// OwnJots returns the jots v wrote, as the Journal lists them. Jots others
// shared with v stay on their pages.
func (s *noteService) OwnJots(ctx context.Context, campaignID string, v permissions.Viewer) ([]PageNote, error) {
	all, err := s.repo.ListVisible(ctx, campaignID, v, ListScope{Kind: "jots"})
	if err != nil {
		return nil, err
	}
	hidden := func(string) string { return "a note" }
	out := make([]PageNote, 0, len(all))
	for i := range all {
		n := &all[i]
		if n.EntityID == nil || n.IsFolder || !n.IsOwnedBy(v.UserID(), campaignID) {
			continue
		}
		out = append(out, PageNote{
			ID: n.ID, Kind: PageNoteJot, EntityID: *n.EntityID, UserID: n.UserID, Title: n.Title,
			Visibility: n.Visibility, Pinned: n.Pinned, Archived: n.Archived,
			CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt, Text: jotText(n, hidden),
		})
	}
	return out, nil
}

// jotText is a jot in plain words: its rich text, or the older blocks it was
// written in, and any checklist lines, which live only in the blocks.
func jotText(n *Note, label func(string) string) string {
	var parts []string
	if body := strings.TrimSpace(bodyOf(n)); body != "" {
		parts = append(parts, PlainText(body, label))
	}
	for _, b := range n.Content {
		if b.Type == "text" && len(parts) == 0 && strings.TrimSpace(b.Value) != "" {
			parts = append(parts, b.Value)
		}
		for _, it := range b.Items {
			if it.Text != "" {
				parts = append(parts, it.Text)
			}
		}
	}
	return strings.Join(parts, " ")
}
