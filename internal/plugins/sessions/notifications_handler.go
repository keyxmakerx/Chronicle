package sessions

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

// In-app notification HTTP surface. These routes are user-scoped, not
// campaign-scoped — the topbar bell is global — so they ride a plain
// authenticated group, not the calendar-addon campaign group. Every
// read/write is scoped to the authenticated user in the service/repo (IDOR
// guard).

// notifDTO is the camelCase list item the bell widget renders.
type notifDTO struct {
	ID      string `json:"id"`
	Message string `json:"message"`
	Link    string `json:"link"`
	Read    bool   `json:"read"`
	Type    string `json:"type"`
	// Detail is the optional second line ("On Bren"), empty for most types.
	Detail string `json:"detail,omitempty"`
	// Action labels the link, shown under the detail.
	Action    string `json:"action,omitempty"`
	CreatedAt string `json:"createdAt"`
}

// ListNotificationsAPI returns the current user's recent notifications as JSON
// (the bell dropdown renders them client-side).
// GET /notifications
func (h *Handler) ListNotificationsAPI(c *echo.Context) error {
	userID := auth.GetUserID(c)
	ns, err := h.svc.ListMyNotifications(c.Request().Context(), userID, 30)
	if err != nil {
		return c.JSON(apperror.SafeCode(err), map[string]string{"error": apperror.SafeMessage(err)})
	}
	recent := len(ns)
	if asks, err := h.svc.ListMyUnreadAsks(c.Request().Context(), userID); err == nil {
		ns = withOlderAsks(ns, asks)
	}
	settled, reworded := h.settledAsks(c.Request().Context(), userID, ns)
	out := make([]notifDTO, 0, len(ns))
	for i, n := range ns {
		if i >= recent && settled[n.ID] {
			continue // an old row is listed only for what it still asks
		}
		if r, ok := reworded[n.ID]; ok {
			n = r
		}
		d := notifDTO{
			ID:   n.ID,
			Type: n.Type,
			// An ask whose night is over stays listed, drawn as read.
			Read:      n.ReadAt != nil || settled[n.ID],
			CreatedAt: n.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			Message:   notificationMessage(n),
			Detail:    notificationDetail(n),
			Action:    notificationAction(n),
		}
		if n.Link != nil {
			d.Link = *n.Link
		}
		out = append(out, d)
	}
	return c.JSON(http.StatusOK, out)
}

// withOlderAsks adds to the newest notifications the unread asks too old to
// be among them. A series' row keeps the day it was first sent, so it would
// sink out of reach while the badge still counts it. Both lists come newest
// first, and so does the result.
func withOlderAsks(recent, asks []Notification) []Notification {
	have := make(map[string]bool, len(recent))
	for _, n := range recent {
		have[n.ID] = true
	}
	for _, n := range asks {
		if !have[n.ID] {
			recent = append(recent, n)
		}
	}
	return recent
}

// NotificationBadgeAPI returns the unread-count badge as an HTML fragment for
// the topbar bell's HTMX poll. Empty output means zero unread (nothing shown).
// GET /notifications/badge
func (h *Handler) NotificationBadgeAPI(c *echo.Context) error {
	userID := auth.GetUserID(c)
	ctx := c.Request().Context()
	n, err := h.svc.CountMyUnreadNotifications(ctx, userID)
	if err != nil || n <= 0 {
		return c.HTML(http.StatusOK, "")
	}
	// An ask about a night that is over is no longer waiting on anyone, so
	// it leaves the count; a failed read leaves the count as it was.
	if asks, err := h.svc.ListMyUnreadAsks(ctx, userID); err == nil {
		settled, _ := h.settledAsks(ctx, userID, asks)
		n -= len(settled)
	}
	if n <= 0 {
		return c.HTML(http.StatusOK, "")
	}
	label := fmt.Sprintf("%d", n)
	if n > 99 {
		label = "99+"
	}
	return c.HTML(http.StatusOK, fmt.Sprintf(
		`<span class="hdr-n" data-count="%d">%s</span>`,
		n, label))
}

// settledAsks returns the ids, among notes, of the member's unread "are you
// coming?" asks that are not to be counted: the night no longer takes an
// answer, the member has given the one asked for, or a newer row (notes come
// newest first) already asks about the same night. The bell lists them as
// read; the rows themselves are not changed, so an ask comes back if its
// night moves. reworded holds the open asks as they should be shown, with a
// series' row naming its next night.
func (h *Handler) settledAsks(ctx context.Context, userID string, notes []Notification) (settled map[string]bool, reworded map[string]Notification) {
	settled, reworded = map[string]bool{}, map[string]Notification{}
	var asks []Notification
	for _, n := range notes {
		if n.Type == NotifSessionScheduled && n.ReadAt == nil && sessionIDFromLink(n.Link) != "" {
			asks = append(asks, n)
		}
	}
	if len(asks) == 0 {
		return settled, reworded
	}
	asked := map[string]bool{}
	for _, n := range h.svc.OpenAsks(ctx, asks, h.viewerDays(ctx, userID, time.Now())) {
		if n.Link != nil && !asked[*n.Link] {
			asked[*n.Link] = true
			reworded[n.ID] = n
		}
	}
	for _, n := range asks {
		if _, ok := reworded[n.ID]; !ok {
			settled[n.ID] = true
		}
	}
	return settled, reworded
}

// MarkNotificationReadAPI marks one of the current user's notifications read.
// POST /notifications/:nid/read
func (h *Handler) MarkNotificationReadAPI(c *echo.Context) error {
	userID := auth.GetUserID(c)
	if err := h.svc.MarkNotificationRead(c.Request().Context(), userID, c.Param("nid")); err != nil {
		return c.JSON(apperror.SafeCode(err), map[string]string{"error": apperror.SafeMessage(err)})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// MarkAllNotificationsReadAPI marks all of the current user's notifications read.
// POST /notifications/read-all
func (h *Handler) MarkAllNotificationsReadAPI(c *echo.Context) error {
	userID := auth.GetUserID(c)
	if err := h.svc.MarkAllNotificationsRead(c.Request().Context(), userID); err != nil {
		return c.JSON(apperror.SafeCode(err), map[string]string{"error": apperror.SafeMessage(err)})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// notificationDetail is the payload's optional second line.
func notificationDetail(n Notification) string {
	if n.Payload == nil {
		return ""
	}
	var p notificationPayload
	if err := json.Unmarshal([]byte(*n.Payload), &p); err != nil {
		return ""
	}
	return p.Detail
}

// notificationAction is the link's label from the payload, empty for rows
// without one.
func notificationAction(n Notification) string {
	if n.Payload == nil {
		return ""
	}
	var p notificationPayload
	if err := json.Unmarshal([]byte(*n.Payload), &p); err != nil {
		return ""
	}
	return p.Action
}

// notificationMessage extracts the human-readable message from a notification's
// JSON payload, falling back to a type-based label if the payload is missing.
func notificationMessage(n Notification) string {
	if n.Payload != nil {
		var p notificationPayload
		if err := json.Unmarshal([]byte(*n.Payload), &p); err == nil && p.Message != "" {
			return p.Message
		}
	}
	switch n.Type {
	case NotifProposalCreated:
		return "New scheduling proposal"
	case NotifProposalResponse:
		return "A player responded to your proposal"
	case NotifAvailabilityNudge:
		return "Your group needs your availability"
	default:
		return "Notification"
	}
}
