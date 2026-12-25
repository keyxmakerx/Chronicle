// Package middleware provides HTTP middleware for the Chronicle Echo server.
// Middleware is applied globally (all routes) or per-route group depending
// on the middleware type. See internal/app/routes.go for registration.
package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/labstack/echo/v5"
)

// sensitiveParams are query parameter names whose values should be redacted
// from request logs to prevent leaking secrets (e.g. password reset tokens).
//
// "sig" and "expires" cover media's HMAC-signed URLs
// (internal/plugins/media/signed_url.go): together they are a live,
// time-bounded bearer credential (ADR-058 decision 6), valid for anyone who
// reads it back out of a log file until `expires` (up to media.SignedURLTTL).
var sensitiveParams = []string{
	"token", "key", "password", "secret", "api_key",
	"access_token", "refresh_token", "client_secret", "session",
	"sig", "expires",
}

// RequestLogger returns middleware that logs every HTTP request with
// structured fields: method, path, status, latency, and remote IP.
// Uses Go's built-in slog for structured logging.
//
// Sensitive query parameters (token, key, password, secret) are redacted
// to prevent credential leakage in log files.
func RequestLogger() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			start := time.Now()

			err := next(c)

			// Log after the request completes so we have the status code.
			latency := time.Since(start)
			req := c.Request()
			res := ResponseState(c)
			status := loggedStatus(res, err)

			hidden := hidesVisitor(req.URL.Path)
			if hidden && status < 500 {
				return err
			}

			// Build structured log fields.
			attrs := []slog.Attr{
				slog.String("method", req.Method),
				slog.String("path", redactPath(req.URL.Path)),
				slog.Int("status", status),
				slog.Duration("latency", latency),
			}
			if !hidden {
				attrs = append(attrs, slog.String("remote_ip", c.RealIP()))
			}

			// Include query string if present, redacting sensitive values.
			if req.URL.RawQuery != "" {
				attrs = append(attrs, slog.String("query", redactQuery(req.URL.RawQuery)))
			}

			// Log at different levels based on status code.
			level := slog.LevelInfo
			if status >= 500 {
				level = slog.LevelError
			} else if status >= 400 {
				level = slog.LevelWarn
			}

			slog.LogAttrs(req.Context(), level, "request",
				attrs...,
			)

			return err
		}
	}
}

// loggedStatus is the status the client receives. A handler's returned error
// is only turned into a response by Echo's error handler after this middleware
// returns, so an uncommitted response still reads 200; the log must use the
// status that handler will write (an AppError's code first, as it does).
func loggedStatus(res *echo.Response, err error) int {
	if err == nil || res.Committed {
		return res.Status
	}
	var appErr *apperror.AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	if sc := echo.StatusCode(err); sc != 0 {
		return sc
	}
	return http.StatusInternalServerError
}

// redactQuery replaces values of sensitive query parameters with [REDACTED].
func redactQuery(rawQuery string) string {
	// A signed-out visitor's way back after signing in.
	if strings.Contains(rawQuery, "table-limits") {
		return "[REDACTED]"
	}
	parsed, parseErr := url.ParseQuery(rawQuery)
	if parseErr != nil {
		return rawQuery // Don't fail on malformed queries.
	}

	redacted := false
	for _, param := range sensitiveParams {
		for key := range parsed {
			if strings.EqualFold(key, param) {
				parsed.Set(key, "[REDACTED]")
				redacted = true
			}
		}
	}

	if !redacted {
		return rawQuery // Avoid re-encoding when nothing changed.
	}
	return parsed.Encode()
}

// dropPathPrefix is where an AI app sends a picture to a one-time drop link;
// the rest of the path is the link's secret.
const dropPathPrefix = "/api/ai/drop/"

// redactPath hides a drop link's secret, which stays good until used, so
// whoever reads the logs can't use a link a failed upload left open.
func redactPath(p string) string {
	if strings.HasPrefix(p, dropPathPrefix) && len(p) > len(dropPathPrefix) {
		return dropPathPrefix + "REDACTED"
	}
	return p
}

// hidesVisitor reports whether a request stays out of the log, or on a server
// error is logged without the visitor's address: a member's table limits, the
// page's own files, and a request to pause. All promise that the Director
// isn't told who it was. On a self-hosted server the Director often reads this
// log, and a line's time beside the same visitor's other lines would tell.
func hidesVisitor(p string) bool {
	p = strings.TrimSuffix(p, "/")
	if strings.HasPrefix(p, "/campaigns/") {
		return strings.HasSuffix(p, "/table-limits") || strings.HasSuffix(p, "/table-pause")
	}
	return strings.HasPrefix(p, "/static/plugins/tablelimits/") || p == "/static/css/table_limits.css"
}
