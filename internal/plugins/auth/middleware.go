package auth

import (
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/labstack/echo/v5"
)

// Context keys for storing session data in Echo context. Other plugins
// use these keys (via the exported getter functions below) to access
// the authenticated user's information.
const (
	contextKeySession = "auth_session"
	contextKeyUserID  = "auth_user_id"
)

// RequireAuth returns middleware that validates the session cookie and
// injects session data into the request context. If the session is
// invalid or missing, it redirects browsers to /login or returns 401
// for API requests.
func RequireAuth(service AuthService) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			token := getSessionToken(c)
			if token == "" {
				return handleUnauthenticated(c)
			}

			session, err := service.ValidateSession(c.Request().Context(), token)
			if err != nil {
				// Invalid or expired session -- clear the stale cookie.
				clearSessionCookie(c)
				return handleUnauthenticated(c)
			}

			if session.GuestCampaignID != "" && !guestMayReach(c.Request().URL.Path, session.GuestCampaignID) {
				return guestFenced(c, session.GuestCampaignID)
			}

			// Held provider sign-ins must be decided before anything else.
			if session.SignInReview && !heldReviewExempt(c.Request().URL.Path) {
				return heldReviewRequired(c)
			}

			// Store session data in context for downstream handlers.
			c.Set(contextKeySession, session)
			c.Set(contextKeyUserID, session.UserID)

			return next(c)
		}
	}
}

// heldReviewExempt lists what stays reachable while sign-ins are held: the
// review page and its actions, and the ways out (sign out, static files the
// page needs).
func heldReviewExempt(p string) bool {
	if p == signInCheckPath || strings.HasPrefix(p, signInCheckPath+"/") || p == "/logout" {
		return true
	}
	return p == "/static" || strings.HasPrefix(p, "/static/")
}

// heldReviewRequired answers a request that has to wait for the review page.
// Only GET navigations carry their destination, as with login redirects.
func heldReviewRequired(c *echo.Context) error {
	if isAPIRequest(c) {
		return c.JSON(http.StatusForbidden, map[string]string{
			"error":   "sign_in_review",
			"message": "Check your sign-in methods first: reload the page.",
		})
	}
	target := signInCheckPath
	if m := c.Request().Method; m == http.MethodGet || m == http.MethodHead {
		target = signInCheckHref(navigationURI(c))
	}
	if isHTMXRequest(c) {
		c.Response().Header().Set("HX-Redirect", target)
		return c.NoContent(http.StatusNoContent)
	}
	return c.Redirect(http.StatusSeeOther, target)
}

// handleUnauthenticated returns the appropriate response for unauthenticated
// requests: redirect for browsers, 401 JSON for API clients.
//
// The JSON message is deliberately action-oriented — a widget showing the
// server's message field needs a string the end-user can act on, not the
// bare word "unauthorized". In-app widgets usually hit this when their
// session quietly expires mid-session, so "reload" is the correct next
// step for the user.
func handleUnauthenticated(c *echo.Context) error {
	// API requests get a JSON 401 response.
	if isAPIRequest(c) {
		return c.JSON(http.StatusUnauthorized, map[string]string{
			"error":   "unauthorized",
			"message": "Your session has ended. Please reload the page and sign in again.",
		})
	}

	target := loginRedirectTarget(c)

	// HTMX requests get a redirect header so the full page navigates.
	if isHTMXRequest(c) {
		c.Response().Header().Set("HX-Redirect", target)
		return c.NoContent(http.StatusNoContent)
	}

	// Regular browser requests get a 303 redirect to login.
	return c.Redirect(http.StatusSeeOther, target)
}

// loginRedirectTarget builds the /login destination for an unauthenticated
// browser navigation, carrying where the visitor was actually going so the
// login form can send them back there afterwards.
//
// Two deliberate narrowings:
//
//   - Only GET (and HEAD) navigations carry a destination. Replaying a POST
//     target as a post-login GET would either 405 or, worse, look like the
//     write succeeded.
//   - The destination goes through sanitizeRedirect, so a protocol-relative
//     open-redirect ("//evil.example") degrades to a bare /login instead of
//     becoming a Location the login handler would later honour.
func loginRedirectTarget(c *echo.Context) string {
	const bare = "/login"
	req := c.Request()
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return bare
	}
	dest := sanitizeRedirect(navigationURI(c))
	// Bouncing /login back to itself would nest the parameter on every retry.
	if dest == "" || strings.HasPrefix(dest, "/login") {
		return bare
	}
	return bare + "?redirect=" + url.QueryEscape(dest)
}

// OptionalAuth returns middleware that loads the session if a valid cookie
// exists, but does NOT reject unauthenticated requests. Use this on routes
// that should work both with and without authentication (e.g., public campaign
// pages where logged-in users see more features than guests).
func OptionalAuth(service AuthService) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			token := getSessionToken(c)
			if token != "" {
				session, err := service.ValidateSession(c.Request().Context(), token)
				// Outside their campaign a guest is just a visitor, so a
				// public page shows them only what anyone may see.
				if err == nil && session.GuestCampaignID != "" &&
					!guestMayReach(c.Request().URL.Path, session.GuestCampaignID) {
					return next(c)
				}
				if err == nil {
					c.Set(contextKeySession, session)
					c.Set(contextKeyUserID, session.UserID)
				} else {
					clearSessionCookie(c)
				}
			}
			// Proceed regardless of auth state.
			return next(c)
		}
	}
}

// guestMayReach reports whether a guest may use a path: their own campaign
// and what its pages need, nothing else on the site. It is an allow list,
// so a route added later stays closed to guests until it is added here.
func guestMayReach(p, campaignID string) bool {
	// Echo routes the raw path, so a dot segment could carry a guest into a
	// prefix it doesn't name; such paths are never allowed.
	if clean := path.Clean(p); p == "" || (clean != p && clean+"/" != p) {
		return false
	}
	own := []string{
		"/campaigns/" + campaignID,
		"/embed/campaigns/" + campaignID,
		"/api/notes-app/campaigns/" + campaignID,
		"/media",
		"/notifications",
		"/logout",
		"/account/guest",
		"/ws",
		"/extensions",
		"/static",
	}
	// Only the join page itself: /join/:code would add a guest to another
	// campaign. Saving a timezone or view prefs writes only the caller's own
	// row and changes nothing anyone else sees; without them a guest's
	// game-night times stay in UTC and the top bar's light/dark toggle snaps
	// back. Exact matches, so the rest of /account stays closed.
	// TODO(#2605): guests still have no page for text size, contrast and
	// motion, since the My view card lives on /account.
	if p == "/join" || p == "/account/timezone" || p == "/account/view-prefs" {
		return true
	}
	for _, prefix := range own {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

// guestFenced sends a guest who wandered outside back to their campaign.
func guestFenced(c *echo.Context, campaignID string) error {
	home := "/campaigns/" + campaignID
	if isAPIRequest(c) {
		return c.JSON(http.StatusForbidden, map[string]string{
			"error":   "guest",
			"message": "Guests can only use their own campaign. Keep your account to use the rest of the site.",
		})
	}
	if isHTMXRequest(c) {
		c.Response().Header().Set("HX-Redirect", home)
		return c.NoContent(http.StatusNoContent)
	}
	if m := c.Request().Method; m == http.MethodGet || m == http.MethodHead {
		return c.Redirect(http.StatusSeeOther, home)
	}
	return c.JSON(http.StatusForbidden, map[string]string{
		"error":   "guest",
		"message": "Guests can only use their own campaign.",
	})
}

// --- Exported helpers for other plugins ---

// GetSession retrieves the authenticated session from the Echo context.
// Returns nil if the request is not authenticated (middleware not applied).
func GetSession(c *echo.Context) *Session {
	session, ok := c.Get(contextKeySession).(*Session)
	if !ok {
		return nil
	}
	return session
}

// GetUserID retrieves the authenticated user's ID from the Echo context.
// Returns empty string if the request is not authenticated.
func GetUserID(c *echo.Context) string {
	id, ok := c.Get(contextKeyUserID).(string)
	if !ok {
		return ""
	}
	return id
}

// GetSessionTokenFromCookie reads the raw session token from the cookie on
// the incoming request. Exported so that other plugins which implement
// their own session-aware middleware (e.g. the syncapi multi-auth
// middleware that lets in-app widgets authenticate with a cookie instead
// of a Bearer token) can read the cookie without reaching into unexported
// helpers.
func GetSessionTokenFromCookie(c *echo.Context) string {
	return getSessionToken(c)
}

// SetSession stores an authenticated session on the Echo context, using the
// same keys that RequireAuth populates. Exported so other plugins that
// run their own session validation (see syncapi.RequireAuthOrAPIKey) can
// advertise the session to downstream code — anything calling GetSession /
// GetUserID afterwards sees a uniform result regardless of which middleware
// did the validation.
func SetSession(c *echo.Context, session *Session) {
	c.Set(contextKeySession, session)
	c.Set(contextKeyUserID, session.UserID)
}

// RequireSiteAdmin returns middleware that ensures the user has the site-wide
// is_admin flag set. Must be applied AFTER RequireAuth.
//
// Used by: admin plugin routes, SMTP settings routes.
func RequireSiteAdmin() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			session := GetSession(c)
			if session == nil {
				return handleUnauthenticated(c)
			}
			if !session.IsAdmin {
				return c.JSON(http.StatusForbidden, map[string]string{
					"error":   "forbidden",
					"message": "admin access required",
				})
			}
			return next(c)
		}
	}
}

// RequireReauth returns middleware that ensures the admin has recently confirmed
// their password (within the 5-minute reauth window). Must be applied AFTER
// RequireAuth. If reauth has not been confirmed, returns 403 with an
// HX-Trigger header that tells the client JS to show the password modal.
func RequireReauth(service AuthService) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			session := GetSession(c)
			if session == nil {
				return handleUnauthenticated(c)
			}

			valid, err := service.IsReauthValid(c.Request().Context(), session.UserID, getSessionToken(c))
			if err != nil {
				return err
			}
			if !valid {
				// Signal to HTMX that the reauth modal should be shown.
				c.Response().Header().Set("HX-Trigger", "reauth-required")
				return c.JSON(http.StatusForbidden, map[string]string{
					"error":   "reauth_required",
					"message": "please confirm your password to continue",
				})
			}

			return next(c)
		}
	}
}

// --- Helpers ---

// isAPIRequest returns true if the request targets the /api/ path.
func isAPIRequest(c *echo.Context) bool {
	path := c.Request().URL.Path
	return len(path) >= 4 && path[:4] == "/api"
}

// navigationURI is the page a GET request stands for, as a path and query.
// A plain or boosted request is itself the page. A non-boosted HTMX request
// fetches a fragment (a banner, a panel) that renders as a blank page when
// opened on its own, so the page is the one the browser was showing, which
// HTMX sends as HX-Current-URL. Returns "" when that is missing or unusable;
// callers still pass the result through sanitizeRedirect.
func navigationURI(c *echo.Context) string {
	req := c.Request()
	if !isHTMXRequest(c) || req.Header.Get("HX-Boosted") == "true" {
		return req.URL.RequestURI()
	}
	cur, err := url.Parse(req.Header.Get("HX-Current-URL"))
	if err != nil || cur.Path == "" || (cur.Host != "" && cur.Host != req.Host) {
		return ""
	}
	return cur.RequestURI()
}

// isHTMXRequest returns true if the request was made by HTMX.
func isHTMXRequest(c *echo.Context) bool {
	return c.Request().Header.Get("HX-Request") == "true"
}
