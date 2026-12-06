package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
)

// fakeKeeper keeps pictures in memory; used marks the ones a page uses.
type fakeKeeper struct {
	kept    map[string][]byte
	used    map[string]bool
	trashed []string
	n       int
}

func newFakeKeeper() *fakeKeeper {
	return &fakeKeeper{kept: map[string][]byte{}, used: map[string]bool{}}
}

func (k *fakeKeeper) Keep(_ context.Context, _, _, _, _ string, data []byte) (string, error) {
	k.n++
	id := fmt.Sprintf("00000000-0000-0000-0000-%012d", k.n)
	k.kept[id] = data
	return id, nil
}
func (k *fakeKeeper) Unused(_ context.Context, _, id string) (bool, error) { return !k.used[id], nil }
func (k *fakeKeeper) Trash(_ context.Context, _, id string) error {
	k.trashed = append(k.trashed, id)
	return nil
}

// fakeBrought is BroughtStore in memory; waiting and answered say which
// pictures a request names.
type fakeBrought struct {
	rows              map[string]Brought
	waiting, answered map[string]bool
}

func newFakeBrought() *fakeBrought {
	return &fakeBrought{rows: map[string]Brought{}, waiting: map[string]bool{}, answered: map[string]bool{}}
}

func (s *fakeBrought) Add(_ context.Context, b Brought) error { s.rows[b.MediaID] = b; return nil }
func (s *fakeBrought) Source(_ context.Context, _, id string) (string, bool, error) {
	b, ok := s.rows[id]
	return b.Source, ok, nil
}
func (s *fakeBrought) Older(_ context.Context, t time.Time, _ int) ([]Brought, error) {
	var out []Brought
	for _, b := range s.rows {
		if b.CreatedAt.Before(t) {
			out = append(out, b)
		}
	}
	return out, nil
}
func (s *fakeBrought) Named(_ context.Context, _, id string) (bool, bool, error) {
	return s.waiting[id], s.answered[id], nil
}
func (s *fakeBrought) Forget(_ context.Context, id string) error { delete(s.rows, id); return nil }

type bringRig struct {
	b     *Bringer
	k     *fakeKeeper
	s     *fakeBrought
	clock time.Time
}

func newBringRig() *bringRig {
	r := &bringRig{k: newFakeKeeper(), s: newFakeBrought(), clock: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	r.b = NewBringer(r.k, r.s)
	r.b.now = func() time.Time { return r.clock }
	return r
}

var ownerConn = &Connection{ID: 1, CampaignID: "camp-1", UserID: "owner-1", Privacy: aiexport.PrivacyModePermitted, CanAsk: true}

func TestDropLinks(t *testing.T) {
	ctx := context.Background()
	pic := pngBytes(t)
	live := func(Connection) bool { return true }

	t.Run("one picture, then the link is gone", func(t *testing.T) {
		r := newBringRig()
		tok, err := r.b.NewDrop(ownerConn)
		if err != nil || len(tok) < 40 {
			t.Fatalf("token %q, err %v", tok, err)
		}
		id, err := r.b.Drop(ctx, tok, live, "wolf.png", pic)
		if err != nil {
			t.Fatal(err)
		}
		if src, ok, _ := r.s.Source(ctx, "camp-1", id); !ok || src != BroughtSourceDrop {
			t.Errorf("source = %q, %v", src, ok)
		}
		if _, err := r.b.Drop(ctx, tok, live, "wolf.png", pic); !errors.Is(err, errDropGone) {
			t.Errorf("second use: err = %v", err)
		}
	})
	t.Run("a bad file still uses the link up", func(t *testing.T) {
		r := newBringRig()
		tok, _ := r.b.NewDrop(ownerConn)
		if _, err := r.b.Drop(ctx, tok, live, "x.html", []byte("<html></html>")); err == nil || !strings.Contains(err.Error(), "not a JPEG") {
			t.Fatalf("err = %v", err)
		}
		if _, err := r.b.Drop(ctx, tok, live, "wolf.png", pic); !errors.Is(err, errDropGone) {
			t.Errorf("a refused file left the link open: %v", err)
		}
		if len(r.k.kept) != 0 {
			t.Errorf("kept %d files", len(r.k.kept))
		}
	})
	t.Run("past its time", func(t *testing.T) {
		r := newBringRig()
		tok, _ := r.b.NewDrop(ownerConn)
		r.clock = r.clock.Add(dropLife + time.Second)
		if _, err := r.b.Drop(ctx, tok, live, "wolf.png", pic); !errors.Is(err, errDropGone) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("a key no longer live", func(t *testing.T) {
		r := newBringRig()
		tok, _ := r.b.NewDrop(ownerConn)
		if _, err := r.b.Drop(ctx, tok, func(Connection) bool { return false }, "wolf.png", pic); !errors.Is(err, errDropGone) {
			t.Errorf("err = %v", err)
		}
		if len(r.k.kept) != 0 {
			t.Error("kept a picture for a dead key")
		}
	})
	t.Run("an unknown link", func(t *testing.T) {
		r := newBringRig()
		if _, err := r.b.Drop(ctx, "nope", live, "wolf.png", pic); !errors.Is(err, errDropGone) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("at most a few waiting per key", func(t *testing.T) {
		r := newBringRig()
		for i := 0; i < dropLinksMax; i++ {
			if _, err := r.b.NewDrop(ownerConn); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := r.b.NewDrop(ownerConn); err == nil {
			t.Fatal("handed out more drop links than the cap")
		}
		other := *ownerConn
		other.ID = 2
		if _, err := r.b.NewDrop(&other); err != nil {
			t.Errorf("another key was capped too: %v", err)
		}
		r.clock = r.clock.Add(dropLife + time.Second)
		if _, err := r.b.NewDrop(ownerConn); err != nil {
			t.Errorf("expired links still counted: %v", err)
		}
	})
}

func TestSweep(t *testing.T) {
	ctx := context.Background()
	r := newBringRig()
	add := func(id string, age time.Duration) {
		r.s.rows[id] = Brought{MediaID: id, CampaignID: "camp-1", ConnectionID: 1, Source: "drop", CreatedAt: r.clock.Add(-age)}
	}
	add("fresh-answered", time.Minute) // too new to judge
	add("young-unnamed", 2*time.Hour)  // no request yet: still tracked
	add("old-unnamed", 25*time.Hour)   // never named: no longer tracked, never trashed
	add("answered", 2*time.Hour)       // its request was answered and nothing uses it: Trash
	add("waiting", 30*time.Hour)       // a waiting request names it: keep
	add("on-a-page", 30*time.Hour)     // answered, and a page uses it: keep, forget
	r.s.answered["fresh-answered"] = true
	r.s.answered["answered"] = true
	r.s.waiting["waiting"], r.s.answered["waiting"] = true, true
	r.s.answered["on-a-page"] = true
	r.k.used["on-a-page"] = true

	n, err := r.b.Sweep(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || strings.Join(r.k.trashed, ",") != "answered" {
		t.Fatalf("trashed %d: %v, want only the answered, unused one", n, r.k.trashed)
	}
	for _, kept := range []string{"fresh-answered", "young-unnamed", "waiting"} {
		if _, ok := r.s.rows[kept]; !ok {
			t.Errorf("%s was forgotten", kept)
		}
	}
	for _, gone := range []string{"old-unnamed", "on-a-page", "answered"} {
		if _, ok := r.s.rows[gone]; ok {
			t.Errorf("%s is still tracked", gone)
		}
	}
}

// pictureAnswer is a tool answer's words, its image count and whether it erred.
func pictureAnswer(t *testing.T, out Outcome) (string, int, bool) {
	t.Helper()
	var res struct {
		Content []struct{ Type, Text string } `json:"content"`
		IsError bool                          `json:"isError"`
	}
	if err := json.Unmarshal(decode(t, out).Result, &res); err != nil {
		t.Fatalf("%v: %s", err, out.Body)
	}
	var b strings.Builder
	images := 0
	for _, c := range res.Content {
		if c.Type == "image" {
			images++
		}
		b.WriteString(c.Text)
	}
	return b.String(), images, res.IsError
}

func TestBringPictureTool(t *testing.T) {
	pic := pngBytes(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/wolf.png", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(pic) })
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	ctx := context.Background()
	asker := Session{Conn: ownerConn, Actor: actorFor(ownerConn)}

	newServer := func() (*Server, *bringRig) {
		r := newBringRig()
		r.b.fetch = testFetcher(srv, anyAddr)
		return &Server{Bringer: r.b, Pictures: &fakePictures{}, DropBase: site}, r
	}

	t.Run("by link: kept, shown back, and its id given", func(t *testing.T) {
		s, r := newServer()
		out := s.Handle(ctx, asker, callBody(toolBring, map[string]any{"link": "https://example.com/wolf.png"}))
		text, images, isErr := pictureAnswer(t, out)
		if isErr || images != 1 || len(r.k.kept) != 1 {
			t.Fatalf("isErr=%v images=%d kept=%d: %s", isErr, images, len(r.k.kept), text)
		}
		for id := range r.k.kept {
			if !strings.Contains(text, "picture: "+id) {
				t.Errorf("answer does not give the id %s: %s", id, text)
			}
			if src, _, _ := r.s.Source(ctx, "camp-1", id); src != "example.com" {
				t.Errorf("source = %q", src)
			}
		}
		if out.Called == nil || !out.Called.OK || !strings.Contains(out.Called.Summary, "example.com") {
			t.Errorf("log line = %+v", out.Called)
		}
	})
	t.Run("by link to a private address: refused, nothing kept", func(t *testing.T) {
		s, r := newServer()
		r.b.fetch = testFetcher(srv, publicAddr)
		text, _, isErr := pictureAnswer(t, s.Handle(ctx, asker, callBody(toolBring, map[string]any{"link": "https://example.com/wolf.png"})))
		if !isErr || !strings.Contains(text, "public internet") || len(r.k.kept) != 0 {
			t.Fatalf("isErr=%v kept=%d: %s", isErr, len(r.k.kept), text)
		}
	})
	t.Run("no link: a drop link on this site", func(t *testing.T) {
		s, _ := newServer()
		out := s.Handle(ctx, asker, callBody(toolBring, nil))
		text, _, isErr := pictureAnswer(t, out)
		if isErr || !strings.Contains(text, site+DropURLPrefix) {
			t.Fatalf("isErr=%v: %s", isErr, text)
		}
		if strings.Contains(out.Called.Summary+out.Called.Note, DropURLPrefix) {
			t.Error("the activity log carries the drop link's secret")
		}
	})

	refusals := []struct {
		name string
		conn *Connection
	}{
		{"a key that may not ask", &Connection{ID: 3, CampaignID: "camp-1", UserID: "owner-1", Privacy: aiexport.PrivacyModePermitted}},
		{"a Safe key", &Connection{ID: 4, CampaignID: "camp-1", UserID: "owner-1", Privacy: aiexport.PrivacyModeSafe, CanAsk: true}},
		{"a player's key", &Connection{ID: 5, CampaignID: "camp-1", UserID: "p-1", ForPlayer: true, Privacy: aiexport.PrivacyModeSafe, CanAsk: true}},
	}
	for _, tt := range refusals {
		t.Run(tt.name+" can't bring or list pictures", func(t *testing.T) {
			s, r := newServer()
			s.Library = fakeLibrary{}
			sess := Session{Conn: tt.conn, Actor: actorFor(tt.conn)}
			for _, name := range []string{toolBring, toolPictures} {
				out := s.Handle(ctx, sess, callBody(name, map[string]any{"link": "https://example.com/wolf.png"}))
				if !strings.Contains(string(out.Body), "no tool called") {
					t.Errorf("%s: offered to %s: %s", name, tt.name, out.Body)
				}
			}
			if len(r.k.kept) != 0 {
				t.Error("kept a picture")
			}
		})
	}
}

type fakeLibrary struct{}

func (fakeLibrary) ListPictures(_ context.Context, _ string, page, per int) ([]LibraryPicture, int, error) {
	all := make([]LibraryPicture, 0, 60)
	for i := 0; i < 60; i++ {
		all = append(all, LibraryPicture{ID: fmt.Sprintf("00000000-0000-0000-0000-%012d", i), Name: fmt.Sprintf("art-%d.png", i), Pages: i % 3})
	}
	from := (page - 1) * per
	if from >= len(all) {
		return nil, len(all), nil
	}
	to := from + per
	if to > len(all) {
		to = len(all)
	}
	return all[from:to], len(all), nil
}

func TestListPicturesTool(t *testing.T) {
	ctx := context.Background()
	s := &Server{Library: fakeLibrary{}}
	asker := Session{Conn: ownerConn, Actor: actorFor(ownerConn)}
	text, _, isErr := pictureAnswer(t, s.Handle(ctx, asker, callBody(toolPictures, nil)))
	if isErr || !strings.Contains(text, "60 files") || !strings.Contains(text, "piece 1 of 2") || !strings.Contains(text, "00000000-0000-0000-0000-000000000000 · art-0.png · on no page") {
		t.Fatalf("%s", text)
	}
	text, _, _ = pictureAnswer(t, s.Handle(ctx, asker, callBody(toolPictures, map[string]any{"piece": "2"})))
	if !strings.Contains(text, "art-59.png") || strings.Contains(text, "art-0.png ") {
		t.Errorf("piece 2: %s", text)
	}
}

func TestViewPictureByID(t *testing.T) {
	ctx := context.Background()
	id := "dddddddd-dddd-dddd-dddd-dddddddddddd"
	pics := &fakePictures{}
	owner := session(aiexport.PrivacyModePermitted)
	s := &Server{Lookups: &records.Lookups{Pages: picturePages{}}, Pictures: pics}
	text, images, isErr := pictureAnswer(t, s.Handle(ctx, owner, callBody(toolPicture, map[string]any{"id": id})))
	if isErr || images != 1 {
		t.Fatalf("owner by id: %s", text)
	}
	safe := session(aiexport.PrivacyModeSafe)
	pics.asked = nil
	text, _, isErr = pictureAnswer(t, s.Handle(ctx, safe, callBody(toolPicture, map[string]any{"id": id})))
	if !isErr || len(pics.asked) != 0 || !strings.Contains(text, "only a key that reads as the campaign's owner") {
		t.Errorf("Safe key by id: isErr=%v read=%v %s", isErr, pics.asked, text)
	}
	text, _, isErr = pictureAnswer(t, s.Handle(ctx, owner, callBody(toolPicture, map[string]any{"id": "../../etc/passwd"})))
	if !isErr || !strings.Contains(text, "not a picture id") {
		t.Errorf("bad id: %s", text)
	}
	text, _, isErr = pictureAnswer(t, s.Handle(ctx, owner, callBody(toolPicture, map[string]any{})))
	if !isErr || !strings.Contains(text, "name") {
		t.Errorf("neither name nor id: %s", text)
	}
}

// dropRig is an endpoint with a live owner key that may ask, and bringing on.
func dropRig(t *testing.T) (*endpointRig, *bringRig) {
	t.Helper()
	svc, repo, _, _ := newTestService()
	key, _, err := svc.Connect(context.Background(), "camp-1", "owner-1", aiexport.PrivacyModePermitted, true)
	if err != nil {
		t.Fatal(err)
	}
	ep := NewEndpoint(svc, site+"/")
	br := newBringRig()
	br.b.now = time.Now
	ep.SetBringer(br.b, fakeLibrary{})
	return &endpointRig{ep: ep, svc: svc, repo: repo, key: key}, br
}

func (r *endpointRig) drop(tok string, body []byte, contentType, origin string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, DropURLPrefix+tok, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "token", Value: tok}})
	if err := r.ep.Drop(c); err != nil {
		panic(err)
	}
	return rec
}

func formFile(t *testing.T, field, name string, data []byte) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	fw, err := w.CreateFormFile(field, name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(data)
	_ = w.Close()
	return b.Bytes(), w.FormDataContentType()
}

func TestDropRoute(t *testing.T) {
	ctx := context.Background()
	pic := pngBytes(t)
	conn := func(r *endpointRig) *Connection {
		c, _ := r.svc.Current(ctx, "camp-1", "owner-1")
		return c
	}

	t.Run("a form upload is kept, logged, and the link is used up", func(t *testing.T) {
		r, br := dropRig(t)
		tok, _ := br.b.NewDrop(conn(r))
		body, ct := formFile(t, "file", "../../goblin sneak.png", pic)
		rec := r.drop(tok, body, ct, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		var got struct{ Picture string }
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if _, ok := br.k.kept[got.Picture]; !ok {
			t.Fatalf("answer %s names no kept picture", rec.Body)
		}
		calls, _ := r.repo.RecentCalls(ctx, "camp-1", "owner-1", 5)
		if len(calls) == 0 || calls[0].Tool != toolBring {
			t.Errorf("not logged: %+v", calls)
		}
		if again := r.drop(tok, body, ct, ""); again.Code != http.StatusNotFound {
			t.Errorf("second use answered %d", again.Code)
		}
	})
	t.Run("a raw picture body works too", func(t *testing.T) {
		r, br := dropRig(t)
		tok, _ := br.b.NewDrop(conn(r))
		if rec := r.drop(tok, pic, "image/png", ""); rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("a disconnected key's link takes nothing", func(t *testing.T) {
		r, br := dropRig(t)
		tok, _ := br.b.NewDrop(conn(r))
		if err := r.svc.Disconnect(ctx, "camp-1", "owner-1"); err != nil {
			t.Fatal(err)
		}
		if rec := r.drop(tok, pic, "image/png", ""); rec.Code != http.StatusNotFound || len(br.k.kept) != 0 {
			t.Fatalf("%d, kept %d", rec.Code, len(br.k.kept))
		}
	})
	t.Run("a key changed to Safe since takes nothing", func(t *testing.T) {
		r, br := dropRig(t)
		c := conn(r)
		tok, _ := br.b.NewDrop(c)
		if _, err := r.svc.ChangeAccess(ctx, "camp-1", "owner-1", c.ID, aiexport.PrivacyModeSafe, true); err != nil {
			t.Fatal(err)
		}
		if rec := r.drop(tok, pic, "image/png", ""); rec.Code != http.StatusNotFound || len(br.k.kept) != 0 {
			t.Fatalf("%d, kept %d", rec.Code, len(br.k.kept))
		}
	})
	t.Run("another site's page is refused", func(t *testing.T) {
		r, br := dropRig(t)
		tok, _ := br.b.NewDrop(conn(r))
		if rec := r.drop(tok, pic, "image/png", "https://evil.example"); rec.Code != http.StatusForbidden {
			t.Fatalf("%d", rec.Code)
		}
	})
	t.Run("not a picture", func(t *testing.T) {
		r, br := dropRig(t)
		tok, _ := br.b.NewDrop(conn(r))
		body, ct := formFile(t, "file", "x.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
		if rec := r.drop(tok, body, ct, ""); rec.Code != http.StatusBadRequest || len(br.k.kept) != 0 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("too big", func(t *testing.T) {
		r, br := dropRig(t)
		tok, _ := br.b.NewDrop(conn(r))
		big := append(append([]byte{}, pic...), make([]byte, BroughtPictureMax)...)
		if rec := r.drop(tok, big, "image/png", ""); rec.Code != http.StatusBadRequest || len(br.k.kept) != 0 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	})
	t.Run("an unknown link", func(t *testing.T) {
		r, _ := dropRig(t)
		if rec := r.drop("not-a-link", pic, "image/png", ""); rec.Code != http.StatusNotFound {
			t.Fatalf("%d", rec.Code)
		}
	})
}

func TestDropName(t *testing.T) {
	for in, want := range map[string]string{
		"../../etc/passwd": "passwd", `C:\pics\wolf.png`: "wolf.png", "goblin sneak.png": "goblinsneak.png",
		"...": "picture", "": "picture", "<script>.png": "script.png",
	} {
		if got := dropName(in); got != want {
			t.Errorf("dropName(%q) = %q, want %q", in, got, want)
		}
	}
}

// neverRead fails the test if a handler reads the body.
type neverRead struct{ t *testing.T }

func (n neverRead) Read([]byte) (int, error) {
	n.t.Error("the body of a made-up link was read")
	return 0, errors.New("read")
}

func TestDropRoute_UnknownLinkReadsNoBody(t *testing.T) {
	r, _ := dropRig(t)
	req := httptest.NewRequest(http.MethodPost, DropURLPrefix+"made-up", neverRead{t})
	req.Header.Set("Content-Type", "image/png")
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "token", Value: "made-up"}})
	if err := r.ep.Drop(c); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestDropRoute_FormMessages(t *testing.T) {
	ctx := context.Background()
	r, br := dropRig(t)
	c, _ := r.svc.Current(ctx, "camp-1", "owner-1")
	tok, _ := br.b.NewDrop(c)
	body, ct := formFile(t, "picture", "wolf.png", pngBytes(t))
	rec := r.drop(tok, body, ct, "")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "field named file") {
		t.Errorf("wrong field: %d %s", rec.Code, rec.Body)
	}
	tok, _ = br.b.NewDrop(c)
	body, ct = formFile(t, "file", "wolf.png", pngBytes(t))
	rec = r.drop(tok, body[:len(body)/2], ct, "")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "stopped part way") {
		t.Errorf("cut off: %d %s", rec.Code, rec.Body)
	}
}
