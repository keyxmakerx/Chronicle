package connector

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestPublicAddr(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{"93.184.216.34", true},
		{"2606:2800:220:1:248:1893:25c8:1946", true},
		{"127.0.0.1", false},
		{"10.1.2.3", false},
		{"172.16.0.9", false},
		{"192.168.1.10", false},
		{"169.254.169.254", false}, // cloud metadata
		{"100.64.0.1", false},      // carrier NAT
		{"0.0.0.0", false},
		{"198.18.0.1", false},
		{"203.0.113.5", false},
		{"224.0.0.1", false},
		{"255.255.255.255", false},
		{"::1", false},
		{"fe80::1", false},
		{"fc00::1", false},
		{"fd12:3456::1", false},
		{"::ffff:127.0.0.1", false}, // mapped loopback
		{"::ffff:10.0.0.1", false},
		{"64:ff9b::a00:1", false}, // NAT64 of a private address
		{"2002:a00:1::", false},   // 6to4 of a private address
		{"2001:db8::1", false},
	}
	for _, tt := range tests {
		if got := publicAddr(netip.MustParseAddr(tt.addr)); got != tt.want {
			t.Errorf("publicAddr(%s) = %v, want %v", tt.addr, got, tt.want)
		}
	}
}

func TestCheckPictureURL(t *testing.T) {
	tests := []struct {
		link, wantErr string
	}{
		{"https://art.example.com/wolf.png", ""},
		{"https://art.example.com:443/wolf.png", ""},
		{"http://art.example.com/wolf.png", "https://"},
		{"file:///etc/passwd", "https://"},
		{"gopher://art.example.com/", "https://"},
		{"https://me:secret@art.example.com/wolf.png", "user name"},
		{"https://art.example.com:8443/wolf.png", "standard https port"},
		{"https://127.0.0.1/wolf.png", "public internet"},
		{"https://[::1]/wolf.png", "public internet"},
		{"https://169.254.169.254/latest/meta-data", "public internet"},
		{"https:///wolf.png", "no site"},
	}
	for _, tt := range tests {
		u, _ := url.Parse(tt.link)
		err := checkPictureURL(u)
		if tt.wantErr == "" && err != nil {
			t.Errorf("%s: %v", tt.link, err)
		}
		if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
			t.Errorf("%s: err = %v, want %q", tt.link, err, tt.wantErr)
		}
	}
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// testFetcher reaches srv as https://example.com (the name its certificate
// carries), through the real dialer and its address check, with allow
// judging the address actually dialled.
func testFetcher(srv *httptest.Server, allow func(netip.Addr) bool) *pictureFetcher {
	f := newPictureFetcher(allow)
	tr := f.client.Transport.(*http.Transport)
	tr.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	dial := tr.DialContext
	target := srv.Listener.Addr().String()
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr == "example.com:443" {
			addr = target
		}
		return dial(ctx, network, addr)
	}
	return f
}

func anyAddr(netip.Addr) bool { return true }

func TestFetch(t *testing.T) {
	pic := pngBytes(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/wolf.png", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(pic) })
	mux.HandleFunc("/page.html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png") // lies: the bytes decide
		_, _ = w.Write([]byte("<html><body>not a picture</body></html>"))
	})
	mux.HandleFunc("/huge.png", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(pic)
		_, _ = w.Write(make([]byte, BroughtPictureMax)) // no length sent: the cap must cut it off
	})
	mux.HandleFunc("/gone.png", func(w http.ResponseWriter, _ *http.Request) { http.NotFound(w, nil) })
	mux.HandleFunc("/to-metadata", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://169.254.169.254/latest/meta-data", http.StatusFound)
	})
	mux.HandleFunc("/to-http", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/wolf.png", http.StatusFound)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/loop", http.StatusFound)
	})
	mux.HandleFunc("/to-wolf", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/wolf.png", http.StatusFound)
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	ctx := context.Background()

	t.Run("a picture is read, typed from its bytes and named", func(t *testing.T) {
		got, err := testFetcher(srv, anyAddr).Fetch(ctx, "https://example.com/wolf.png")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Data, pic) || got.Type != "image/png" || got.Host != "example.com" || got.Name != "wolf.png" {
			t.Errorf("got type %q host %q name %q, %d bytes", got.Type, got.Host, got.Name, len(got.Data))
		}
	})
	t.Run("a good redirect is followed", func(t *testing.T) {
		if _, err := testFetcher(srv, anyAddr).Fetch(ctx, "https://example.com/to-wolf"); err != nil {
			t.Fatal(err)
		}
	})

	refused := []struct {
		name, link, want string
		allow            func(netip.Addr) bool
	}{
		// The name resolves (here: is sent) to 127.0.0.1; the dial-time check
		// refuses it whatever the link said, as it would a name that
		// resolves to a private address.
		{"a name that lands on a private address", "https://example.com/wolf.png", "public internet", publicAddr},
		{"a redirect to the metadata address", "https://example.com/to-metadata", "public internet", anyAddr},
		{"a redirect down to http", "https://example.com/to-http", "https://", anyAddr},
		{"endless redirects", "https://example.com/loop", "redirects too many times", anyAddr},
		{"not a picture, whatever its type says", "https://example.com/page.html", "not a JPEG", anyAddr},
		{"over the size cap", "https://example.com/huge.png", "over 10 MB", anyAddr},
		{"not found", "https://example.com/gone.png", "answered 404", anyAddr},
		{"plain http", "http://example.com/wolf.png", "https://", anyAddr},
	}
	for _, tt := range refused {
		t.Run(tt.name, func(t *testing.T) {
			_, err := testFetcher(srv, tt.allow).Fetch(ctx, tt.link)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestFetch_NoProxy(t *testing.T) {
	tr := newPictureFetcher(publicAddr).client.Transport.(*http.Transport)
	if tr.Proxy != nil {
		t.Fatal("the fetch must not go through a proxy: the address check would judge the proxy, not the picture's site")
	}
}
