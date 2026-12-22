package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/extensions"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/settings"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/systems"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

const (
	// mediaUploadPath is the media upload route.
	mediaUploadPath = "/media/upload"

	// calendarImportBodyLimit is the fixed pre-CSRF cap for the calendar import
	// routes: their handlers allow 10 MB of file, plus form overhead.
	calendarImportBodyLimit = 11 << 20

	// systemZipBodyLimit is the pre-CSRF cap for a custom game system zip:
	// the handler's own limit plus 1 MB of form overhead.
	systemZipBodyLimit = systems.MaxSystemZipSize + 1<<20

	// defaultUploadCeiling applies when no upload size can be worked out at
	// all (the setting unreadable and the configured size 0).
	defaultUploadCeiling = 10 << 20

	// uploadCeilingTTL is how long the ceiling is reused. A changed setting
	// applies within this time, without a restart and without a database
	// read on every upload.
	uploadCeilingTTL = 10 * time.Second
)

// ceilingSource is the part of the settings service the ceiling needs.
type ceilingSource interface {
	MaxUploadCeiling(ctx context.Context, fallback int64) (int64, error)
}

// uploadCeiling returns a function giving the largest per-file upload size
// anyone could be allowed, plus 10% for multipart framing, cached for a
// short time. On a read error it keeps the last good value, or else the
// configured size, so a database hiccup neither blocks uploads nor lifts the
// cap.
func uploadCeiling(src ceilingSource, configured int64, ttl time.Duration) func() int64 {
	var (
		mu      sync.Mutex
		value   int64
		expires time.Time
	)
	if configured <= 0 {
		configured = defaultUploadCeiling
	}
	return func() int64 {
		mu.Lock()
		defer mu.Unlock()
		if time.Now().Before(expires) {
			return value
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		c, err := src.MaxUploadCeiling(ctx, configured)
		switch {
		case err != nil:
			slog.Warn("upload size ceiling: settings read failed", slog.Any("error", err))
			if value == 0 {
				value = configured + configured/10
			}
			// Retry soon rather than after a full TTL.
			expires = time.Now().Add(time.Second)
			return value
		case c <= 0:
			c = configured
		}
		value = c + c/10
		expires = time.Now().Add(ttl)
		return value
	}
}

// defaultUploadsPerMin applies until the setting has been read once.
const defaultUploadsPerMin = 30

// storageLimitsSource is the part of the settings service uploadRate needs.
type storageLimitsSource interface {
	GetStorageLimits(ctx context.Context) (*settings.GlobalStorageLimits, error)
}

// uploadRate returns the admin's uploads-per-minute setting (0 = no limit),
// cached like uploadCeiling. On a read error it keeps the last good value.
func uploadRate(src storageLimitsSource, ttl time.Duration) func() int {
	var (
		mu      sync.Mutex
		value   = defaultUploadsPerMin
		expires time.Time
	)
	return func() int {
		mu.Lock()
		defer mu.Unlock()
		if time.Now().Before(expires) {
			return value
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		limits, err := src.GetStorageLimits(ctx)
		if err != nil {
			slog.Warn("upload rate limit: settings read failed", slog.Any("error", err))
			expires = time.Now().Add(time.Second)
			return value
		}
		value = limits.RateLimitUploadsPerMin
		expires = time.Now().Add(ttl)
		return value
	}
}

// registerUploadCaps installs the size caps for the upload routes whose own
// limit is larger than the global 2 MB one. They must be registered before
// the CSRF middleware: CSRF parses the multipart body to find its token, and
// that happens before anyone is signed in.
func registerUploadCaps(e *echo.Echo, mediaCeiling func() int64) {
	e.Use(middleware.BodyLimitFunc(mediaCeiling, func(c *echo.Context) bool {
		return !strings.HasPrefix(c.Request().URL.Path, mediaUploadPath)
	}))
	e.Use(middleware.BodyLimitFunc(
		func() int64 { return calendarImportBodyLimit },
		func(c *echo.Context) bool { return !isCalendarImportPath(c.Request().URL.Path) },
	))
	e.Use(systemZipCap())
	for _, r := range uploadRoutes(mediaCeiling) {
		e.Use(uploadRouteCap(r))
	}
}

// formOverhead is the room left on top of a handler's file limit for the
// multipart framing and the form's other fields.
const formOverhead = 1 << 20

// uploadRoute is one upload path whose handler accepts more than the global
// 2 MB, with the cap that stands in for it.
type uploadRoute struct {
	path  *regexp.Regexp
	limit func() int64
	// needsToken grants the large cap only to a request carrying the CSRF
	// header. CSRF then checks the header without reading the body, so
	// nothing is read before sign-in is checked. Without it the global cap
	// applies. Only for pages whose forms always send the header.
	needsToken bool
}

func fixedCap(n int64) func() int64 { return func() int64 { return n } }

// uploadRoutes lists those paths. Every handler that reads a multipart upload
// is here, in registerUploadCaps above, or small enough for the global cap.
func uploadRoutes(mediaCeiling func() int64) []uploadRoute {
	route := func(pattern string, limit func() int64, needsToken bool) uploadRoute {
		return uploadRoute{regexp.MustCompile("^" + pattern + "$"), limit, needsToken}
	}
	// A note recording is bounded by the media setting and by the handler.
	attachment := func() int64 {
		limit := int64(notes.MaxNoteAttachmentBytes)
		if c := mediaCeiling(); c > 0 {
			limit = min(limit, c)
		}
		return limit + formOverhead
	}
	extension := fixedCap(extensions.DefaultMaxZipSize + formOverhead)
	return []uploadRoute{
		route(`/campaigns/import`, fixedCap(campaigns.MaxImportZipSize+formOverhead), true),
		route(`/campaigns/[^/]+/entities/[^/]+/files`, mediaCeiling, false),
		route(`/campaigns/[^/]+/notes/pictures`, fixedCap(notes.MaxNotePictureBytes+formOverhead), false),
		route(`/api/notes-app/campaigns/[^/]+/notes/pictures`, fixedCap(notes.MaxNotePictureBytes+formOverhead), false),
		route(`/campaigns/[^/]+/notes/[^/]+/attachments`, attachment, true),
		// The notes app signs in with its own grant, not a CSRF token.
		route(`/api/notes-app/campaigns/[^/]+/notes/[^/]+/attachments`, attachment, false),
		route(`/account/avatar`, fixedCap(auth.AvatarMaxUploadBytes+formOverhead), false),
		route(`/api/v1/campaigns/[^/]+/media`, fixedCap(syncapi.MaxAPIUploadBody), false),
		route(`/admin/extensions/install`, extension, true),
		route(`/admin/extensions/[^/]+`, extension, true),
		route(`/campaigns/[^/]+/appearance/picture`, fixedCap(campaigns.MaxAppearancePictureBytes()+formOverhead), false),
		route(`/campaigns/[^/]+/ai-workspace/import/parse`, fixedCap(ai_workspace.ImportBodyCap+formOverhead), false),
		// The review form sends the pasted text back URL-encoded, which can
		// triple its size.
		route(`/campaigns/[^/]+/ai-workspace/import/commit`, fixedCap(3*ai_workspace.ImportBodyCap+formOverhead), false),
	}
}

// uploadRouteFor returns the entry covering path, if any.
func uploadRouteFor(routes []uploadRoute, path string) (uploadRoute, bool) {
	for _, r := range routes {
		if r.path.MatchString(path) {
			return r, true
		}
	}
	return uploadRoute{}, false
}

// globalBodyLimit is the cap for every path with no upload cap of its own.
const globalBodyLimit = 2 << 20

func uploadRouteCap(r uploadRoute) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		large := middleware.BodyLimitFunc(r.limit, nil)(next)
		plain := middleware.BodyLimitFunc(fixedCap(globalBodyLimit), nil)(next)
		return func(c *echo.Context) error {
			switch {
			case !r.path.MatchString(c.Request().URL.Path):
				return next(c)
			case r.needsToken && !middleware.HeaderCSRFValid(c.Request()):
				return plain(c)
			}
			return large(c)
		}
	}
}

// systemZipPathPattern matches the custom game system upload and its preview,
// whose handler reads a zip of up to systems.MaxSystemZipSize.
var systemZipPathPattern = regexp.MustCompile(`^/campaigns/[^/]+/systems/(upload|preview)$`)

func isSystemZipPath(path string) bool { return systemZipPathPattern.MatchString(path) }

// systemZipCap caps the game system zip routes. A body declared over the cap
// is refused with the handler's own wording, so the upload form's message
// says how large a zip may be rather than a bare "Request Entity Too Large".
func systemZipCap() echo.MiddlewareFunc {
	capped := middleware.BodyLimitFunc(
		func() int64 { return systemZipBodyLimit },
		func(c *echo.Context) bool { return !isSystemZipPath(c.Request().URL.Path) },
	)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		h := capped(next)
		return func(c *echo.Context) error {
			if isSystemZipPath(c.Request().URL.Path) && c.Request().ContentLength > systemZipBodyLimit {
				return &apperror.AppError{
					Code:    http.StatusRequestEntityTooLarge,
					Type:    "too_large",
					Message: fmt.Sprintf("file exceeds maximum size of %d MB", systems.MaxSystemZipSize/(1<<20)),
				}
			}
			return h(c)
		}
	}
}
