package sessions

import (
	"fmt"
	"html"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

// The player call-to-action endpoint. See callout.go for why this is one
// banner rather than two, and why it is state rather than an event.

// calloutNotificationScan bounds how many of the viewer's newest notifications
// are examined. It is a fuse, not a page size: the banner only needs to know
// whether any unanswered request exists and roughly how many, so reading a
// player's whole notification history to render one sentence would be wasteful.
const calloutNotificationScan = 50

// CalloutAPI renders the player's one outstanding call-to-action, or nothing.
// GET /notifications/call-to-action
//
// An empty body means an empty banner, matching NotificationBadgeAPI's
// contract: the caller is an HTMX poll swapping innerHTML.
//
// Every error path returns empty HTML with 200 rather than failing the poll:
// a banner that cannot be built should read the same as one with nothing to
// say, not as a page-wide error toast.
func (h *Handler) CalloutAPI(c *echo.Context) error {
	body, _ := h.CalloutHTML(c)
	return c.HTML(http.StatusOK, body)
}

// CalloutHTML is the banner the endpoint answers. The page draws it into the
// strip itself on a full load, so the strip has its height from the first
// paint instead of pushing the page down when a poll fills it. ok is false
// when the banner could not be built; the strip then asks for itself as before.
func (h *Handler) CalloutHTML(c *echo.Context) (body string, ok bool) {
	ctx := c.Request().Context()
	userID := auth.GetUserID(c)
	if userID == "" {
		return "", true
	}

	notes, err := h.svc.ListMyNotifications(ctx, userID, calloutNotificationScan)
	if err != nil {
		return "", false
	}
	if asks, err := h.svc.ListMyUnreadAsks(ctx, userID); err == nil {
		notes = withOlderAsks(notes, asks)
	}
	// Only asks that can still be answered raise the banner, judged on the
	// reader's own day: the day the night's chapter marks it Played by.
	notes = h.svc.OpenAsks(ctx, notes, h.viewerDays(ctx, userID, time.Now()))

	// storedTZ is the account-level zone. The availability zone is
	// campaign-scoped and this banner is not, so a player who only set that
	// one still sees the ask here; accepting it sets the account zone too.
	zoneSet := h.storedTZ(ctx, userID) != ""

	out := BuildCallout(notes, zoneSet, time.Now().UTC())
	// A hero that can't play comes after an answer the table waits for, and
	// before the time zone, which keeps until tomorrow.
	if out.Kind != CalloutRSVP && h.heroStrip != nil {
		if hero := h.heroStrip(ctx, userID); hero != nil {
			out = *hero
			out.Kind = CalloutHero
		}
	}
	if out.Kind == CalloutNone {
		return "", true
	}
	if sess := auth.GetSession(c); sess != nil && sess.GuestCampaignID != "" {
		out.NoAccountPage = true
	}
	return renderCallout(out), true
}

// timezoneShortMessage is the timezone sentence on a phone, where the banner
// is one line (phone_shell.css shows it in place of the full message).
const timezoneShortMessage = "Times aren't in your zone yet"

// renderCallout builds the banner fragment.
//
// Every interpolation must be escaped: Link and Message come from a stored
// notification row, and this fragment is assembled with Sprintf.
func renderCallout(o Callout) string {
	switch o.Kind {
	case CalloutRSVP:
		count := ""
		if o.Count > 1 {
			count = fmt.Sprintf(`<span class="cta-count">%d</span>`, o.Count)
		}
		action := ""
		if o.Link != "" {
			action = fmt.Sprintf(`<a class="cta-go" href="%s">Answer now</a>`, html.EscapeString(o.Link))
		}
		return fmt.Sprintf(
			`<div class="cta-bar" data-cta="rsvp" role="status">`+
				`<i class="fa-solid fa-hourglass-half cta-ico" aria-hidden="true"></i>`+
				`<span class="cta-msg">%s</span>%s%s`+
				`<button type="button" class="cta-x" data-cta-dismiss aria-label="Dismiss">`+
				`<i class="fa-solid fa-xmark" aria-hidden="true"></i></button></div>`,
			html.EscapeString(o.Message), count, action)

	case CalloutHero:
		return fmt.Sprintf(
			`<div class="cta-bar" data-cta="hero" data-cta-url="%s" data-cta-key="%s" role="status">`+
				`<i class="fa-solid fa-user-pen cta-ico" aria-hidden="true"></i>`+
				`<span class="cta-msg">%s</span><a class="cta-go" href="%s">%s</a>`+
				`<button type="button" class="cta-x" data-cta-dismiss aria-label="Not now" title="Not now">`+
				`<i class="fa-solid fa-xmark" aria-hidden="true"></i></button></div>`,
			html.EscapeString(o.DismissURL), html.EscapeString(o.DismissKey),
			html.EscapeString(o.Message), html.EscapeString(o.Link), html.EscapeString(o.Action))

	case CalloutTimezone:
		// The browser-reported zone is filled in by the widget, which replaces
		// [data-cta-zone] once it has read it; the server does not know it.
		choose := `<a class="cta-alt" href="/account">Choose</a>`
		if o.NoAccountPage {
			choose = ""
		}
		return fmt.Sprintf(
			`<div class="cta-bar" data-cta="timezone" role="status">`+
				`<i class="fa-solid fa-clock cta-ico" aria-hidden="true"></i>`+
				`<span class="cta-msg"><span class="cta-long">%s</span><span class="cta-short">%s</span></span>`+
				`<button type="button" class="cta-go" data-cta-tz-accept hidden>`+
				`Use <span data-cta-zone>my timezone</span></button>%s`+
				`<button type="button" class="cta-x" data-cta-dismiss aria-label="Dismiss">`+
				`<i class="fa-solid fa-xmark" aria-hidden="true"></i></button></div>`,
			html.EscapeString(o.Message), html.EscapeString(timezoneShortMessage), choose)
	}
	return ""
}
