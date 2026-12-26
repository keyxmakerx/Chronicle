package connector

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// A picture an AI names by a web link is fetched once, by the server, on the
// AI's behalf. The link is untrusted, so the fetch is fenced: https only on
// port 443, every address the name resolves to must be a public one (never
// this machine, the home network, a cloud's metadata address or anything
// else private), redirects are re-checked the same way, and the body is cut
// off at BroughtPictureMax. The address check runs on the socket's own
// dial, after resolution, so a name that resolves to a public address for
// the check and a private one for the connection cannot slip through.

// BroughtPictureMax is the largest picture an AI may bring, by link or drop.
const BroughtPictureMax = 10 << 20

const (
	fetchTimeout   = 20 * time.Second
	fetchRedirects = 3
)

// broughtTypes are the formats a brought picture may be, read from its bytes.
var broughtTypes = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif"}

// errNotPublic is a link whose address is not on the public internet.
var errNotPublic = refusal("that address is not on the public internet")

// publicAddr reports whether an address is one a fetch may reach: a global
// unicast address that is not private, shared (carrier NAT), loopback,
// link-local, documentation or otherwise reserved.
func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// blockedPrefixes are ranges IsGlobalUnicast still counts as global but no
// public picture lives at.
var blockedPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "255.255.255.255/32",
		"::/96", "::ffff:0:0:0/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "fc00::/7", "fec0::/10",
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

// pictureFetcher fetches one picture by link. newPictureFetcher's allow is the
// socket check; a test passes its own to reach a local server.
type pictureFetcher struct {
	client *http.Client
}

func newPictureFetcher(allow func(netip.Addr) bool) *pictureFetcher {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		// Control runs for every address the dialer tries, after the name
		// was resolved, so it judges the address actually connected to.
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil || !allow(ap.Addr()) {
				return errNotPublic
			}
			return nil
		},
	}
	tr := &http.Transport{
		// No proxy: a proxy would make the connection, and the address check
		// above would judge the proxy instead of the picture's host.
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		DisableCompression:    false,
	}
	return &pictureFetcher{client: &http.Client{
		Transport: tr,
		Timeout:   fetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= fetchRedirects {
				return refusal("the link redirects too many times")
			}
			return checkPictureURL(req.URL)
		},
	}}
}

// checkPictureURL is the link's own shape: https, the standard port, a host
// name or address, and no user name or password.
func checkPictureURL(u *url.URL) error {
	if u == nil || u.Scheme != "https" {
		return refusal("a picture link must start with https://")
	}
	if u.User != nil {
		return refusal("a picture link can't carry a user name or password")
	}
	if p := u.Port(); p != "" && p != "443" {
		return refusal("a picture link must use the standard https port")
	}
	if u.Hostname() == "" {
		return refusal("that link has no site in it")
	}
	if a, err := netip.ParseAddr(u.Hostname()); err == nil && !publicAddr(a) {
		return errNotPublic
	}
	return nil
}

// fetched is a picture read from a link.
type fetched struct {
	Data []byte
	Type string // image/jpeg, image/png, image/webp or image/gif, from the bytes
	Host string // the site it came from, for the review to show
	Name string // the file name in the link, for the media library
}

// Fetch reads a picture from link, or says plainly why not.
func (f *pictureFetcher) Fetch(ctx context.Context, link string) (*fetched, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return nil, refusal("that is not a link")
	}
	if err := checkPictureURL(u); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, refusal("that is not a link")
	}
	req.Header.Set("Accept", "image/png,image/jpeg,image/webp,image/gif")
	req.Header.Set("User-Agent", "Chronicle picture fetch")
	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, errNotPublic) {
			return nil, errNotPublic
		}
		// A redirect the fence refused carries its own reason.
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			return nil, ae
		}
		var ue *url.Error
		if errors.As(err, &ue) && ue.Timeout() {
			return nil, refusal("the site took too long to answer")
		}
		return nil, refusal("the site could not be reached")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, refusalf("the site answered %d instead of a picture", resp.StatusCode)
	}
	if resp.ContentLength > BroughtPictureMax {
		return nil, refusalf("the picture is over %d MB", BroughtPictureMax>>20)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, BroughtPictureMax+1))
	if err != nil {
		return nil, refusal("the picture stopped part way")
	}
	if len(data) > BroughtPictureMax {
		return nil, refusalf("the picture is over %d MB", BroughtPictureMax>>20)
	}
	typ, ok := pictureType(data)
	if !ok {
		return nil, refusal("that link is not a JPEG, PNG, WebP or GIF picture")
	}
	return &fetched{Data: data, Type: typ, Host: resp.Request.URL.Hostname(), Name: linkName(resp.Request.URL, typ)}, nil
}

// refusal is a plain-language no the AI is shown as written.
func refusal(msg string) error { return apperror.NewBadRequest(msg) }

func refusalf(format string, a ...any) error {
	return apperror.NewBadRequest(fmt.Sprintf(format, a...))
}

// pictureType names a picture's format from its bytes; anything else is not
// a picture, whatever the server said it was.
func pictureType(data []byte) (string, bool) {
	t := http.DetectContentType(data)
	_, ok := broughtTypes[t]
	return t, ok
}

// linkName is the last part of the link's path, kept short and plain, with
// the extension the bytes call for.
func linkName(u *url.URL, typ string) string {
	name := u.Path
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.LastIndex(name, "."); i > 0 {
		name = name[:i]
	}
	name = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return -1
	}, name)
	if len(name) > 60 {
		name = name[:60]
	}
	if name == "" {
		name = "picture"
	}
	return name + broughtTypes[typ]
}
