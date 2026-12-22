package middleware

import (
	"path"
	"strings"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"
)

// staticGzipExts are the text assets worth compressing. Images, fonts and
// archives are already compressed; gzipping them again only costs CPU.
var staticGzipExts = map[string]bool{
	".js": true, ".mjs": true, ".css": true, ".svg": true,
	".json": true, ".map": true, ".txt": true,
}

// StaticGzip compresses text assets under urlPrefix. A page's scripts and
// styles come to a few megabytes, and a phone on a slow link spends most of
// its first visit downloading them. Pages themselves are never compressed
// here: they carry CSRF tokens, which compression exposes to BREACH-style
// guessing, while static files hold nothing secret. A reverse proxy that
// compresses too sees Content-Encoding already set and passes it through.
func StaticGzip(urlPrefix string) echo.MiddlewareFunc {
	return echomw.GzipWithConfig(echomw.GzipConfig{
		Level:     5,
		MinLength: 1024,
		Skipper: func(c *echo.Context) bool {
			return !staticGzipWanted(urlPrefix, c.Request().URL.Path)
		},
	})
}

// RulesGzip compresses the routes that serve a game system's scripts and rules
// data. They run to megabytes and, like static files, carry no CSRF token or
// session value, so compressing them exposes nothing. Put it on those routes
// only: a page or fragment holds tokens (see StaticGzip).
func RulesGzip() echo.MiddlewareFunc {
	return echomw.GzipWithConfig(echomw.GzipConfig{Level: 5, MinLength: 1024})
}

// staticGzipWanted reports whether a request path is a compressible static asset.
func staticGzipWanted(urlPrefix, p string) bool {
	return strings.HasPrefix(p, urlPrefix) && staticGzipExts[strings.ToLower(path.Ext(p))]
}
