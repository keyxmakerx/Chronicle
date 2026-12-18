package connector

import (
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

// DropURLPrefix and DropPath are where an AI app uploads a picture to a
// one-time drop link. Under /api/ so the cookie CSRF check skips it: the
// link's secret is the only thing it reads, never a session.
const (
	DropURLPrefix = "/api/ai/drop/"
	DropPath      = DropURLPrefix + ":token"
)

// dropReads caps the drop uploads read at once across the site; each may
// hold up to DropBodyMax in memory.
var dropReads = make(chan struct{}, 4)

// DropBodyMax is a picture at its largest plus room for a form around it.
const DropBodyMax = BroughtPictureMax + 64*1024

// Drop takes one picture for a drop link. A wrong link is counted against
// the address like a wrong key, though at 32 random bytes it can't be
// guessed; a good one is used up by this one upload, picture or not.
func (e *Endpoint) Drop(c *echo.Context) error {
	req := c.Request()
	if o := req.Header.Get("Origin"); o != "" && o != e.origin {
		return refuse(c, http.StatusForbidden, "requests from web pages are not accepted")
	}
	b := e.server.Bringer
	if b == nil {
		return refuse(c, http.StatusNotFound, "drop links aren't available on this Chronicle site")
	}
	ip := c.RealIP()
	if e.failures.count(ip, time.Now()) > failuresPerMinute {
		c.Response().Header().Set("Retry-After", "60")
		return refuse(c, http.StatusTooManyRequests, "Too many wrong links from this address. Wait a minute.")
	}
	// An unknown or past-time link is answered before any body is read, so
	// a made-up link can't make the server take in 10 MB.
	if !b.DropWaiting(c.Param("token")) {
		e.failures.add(ip, time.Now())
		return refuse(c, http.StatusNotFound, aiplug.PlanError(errDropGone))
	}
	select {
	case dropReads <- struct{}{}:
		defer func() { <-dropReads }()
	default:
		c.Response().Header().Set("Retry-After", "5")
		return refuse(c, http.StatusServiceUnavailable, "Too many pictures arriving at once. Try again in a few seconds.")
	}
	name, data, err := readDropped(req, c.Response())
	if err != nil {
		return refuse(c, http.StatusBadRequest, aiplug.PlanError(err))
	}
	ctx := req.Context()
	var conn Connection
	id, err := b.Drop(ctx, c.Param("token"), func(cn Connection) bool {
		// The key's access may have changed since the link was made: it
		// must still read as the owner and may still ask for changes.
		fresh, ok := e.svc.StillLive(ctx, cn)
		if !ok || !fresh.CanAsk || !readsAsOwner(fresh) {
			return false
		}
		conn = *fresh
		return true
	}, name, data)
	if errors.Is(err, errDropGone) {
		e.failures.add(ip, time.Now())
		return refuse(c, http.StatusNotFound, aiplug.PlanError(err))
	}
	if err != nil {
		if !isAppError(err) {
			slog.Warn("ai connector: keeping a dropped picture", slog.Any("error", err))
		}
		return refuse(c, http.StatusBadRequest, "Not kept: "+strings.TrimRight(aiplug.PlanError(err), ".")+".")
	}
	e.svc.Record(ctx, &conn, toolBring, "Sent a picture to its drop link", "", true)
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, map[string]string{
		"picture": id,
		"message": "Kept as picture id " + id + ". Name it as picture on a token block in " + toolAsk + ".",
	})
}

// readDropped reads the picture from a form's file field, or the raw body
// when it isn't a form. The body is capped before anything reads it.
func readDropped(req *http.Request, w http.ResponseWriter) (string, []byte, error) {
	body := http.MaxBytesReader(w, req.Body, DropBodyMax)
	mt, params, _ := mime.ParseMediaType(req.Header.Get("Content-Type"))
	var r io.Reader = body
	name := "picture"
	if mt == "multipart/form-data" {
		mr := multipart.NewReader(body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if err != nil {
				return "", nil, formError(err)
			}
			if part.FormName() == "file" {
				r = part
				if fn := part.FileName(); fn != "" {
					name = fn
				}
				break
			}
		}
	}
	data, err := io.ReadAll(io.LimitReader(r, BroughtPictureMax+1))
	if err != nil {
		return "", nil, formError(err)
	}
	if len(data) == 0 {
		return "", nil, refusal("no picture came with it")
	}
	if len(data) > BroughtPictureMax {
		return "", nil, refusalf("the picture is over %d MB", BroughtPictureMax>>20)
	}
	return dropName(name), data, nil
}

// dropName keeps a sent file's name short and plain for the media library.
func dropName(n string) string {
	if i := strings.LastIndexAny(n, `/\`); i >= 0 {
		n = n[i+1:]
	}
	n = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			return r
		}
		return -1
	}, n)
	n = strings.TrimLeft(n, ".")
	if len(n) > 80 {
		n = n[:80]
	}
	if n == "" {
		return "picture"
	}
	return n
}

// formError says why an upload couldn't be read: too big, cut off, or a
// form with no file field.
func formError(err error) error {
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		return refusalf("the picture is over %d MB", BroughtPictureMax>>20)
	case errors.Is(err, io.EOF):
		return refusal("send the picture in a form field named file")
	}
	return refusal("the upload stopped part way; send it again")
}
