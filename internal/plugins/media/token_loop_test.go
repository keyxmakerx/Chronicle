// token_loop_test.go pins the token loop's upload, storage, links and route.

package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

func goodLoopBytes() []byte { return chromeLoop(3000, 500) }

func loopRow(campaign string) *MediaFile {
	f := publicMediaFileIn(campaign)
	f.UsageType = UsageTokenLoop
	f.MimeType = MimeWebMVideo
	f.OriginalName = "goblin.token.mov"
	return f
}

func TestClientUsageType_TokenLoop(t *testing.T) {
	got, err := ClientUsageType(UsageTokenLoop)
	if err != nil || got != UsageTokenLoop {
		t.Errorf("ClientUsageType(token_loop) = %q, %v", got, err)
	}
	for _, bad := range []string{UsageNoteImage, UsagePageFile, UsageAvatar, UsageBackdrop} {
		if _, err := ClientUsageType(bad); err == nil {
			t.Errorf("ClientUsageType(%q) was accepted", bad)
		}
	}
}

// video/webm is stored for a token loop and for nothing else; the bytes decide,
// whatever the form declared.
func TestUpload_TokenLoop(t *testing.T) {
	tests := []struct {
		name      string
		usage     string
		campaign  string
		mime      string
		data      []byte
		wantCode  int
		wantStore bool
	}{
		{"a loop declared video/webm", UsageTokenLoop, "camp-1", "video/webm", goodLoopBytes(), 0, true},
		{"a loop declared with codecs", UsageTokenLoop, "camp-1", "video/webm;codecs=vp9", goodLoopBytes(), 0, true},
		{"a loop declared as a picture", UsageTokenLoop, "camp-1", "image/png", goodLoopBytes(), 0, true},
		{"a loop with no campaign", UsageTokenLoop, "", "video/webm", goodLoopBytes(), 400, false},
		{"a PNG declared video/webm", UsageTokenLoop, "camp-1", "video/webm", []byte("\x89PNG\r\n\x1a\n000000"), 400, false},
		{"a loop with sound", UsageTokenLoop, "camp-1", "video/webm", joinBytes(loopHeader("webm"), sizedSegment(loopTracksEl(1, 2))), 400, false},
		{"video/webm as a page picture", UsageEntityImage, "camp-1", "video/webm", goodLoopBytes(), 400, false},
		{"video/webm as an attachment", UsageAttachment, "camp-1", "video/webm", goodLoopBytes(), 400, false},
		{"video/webm as a note picture", UsageNoteImage, "camp-1", "video/webm", goodLoopBytes(), 400, false},
		{"video/webm as a page file", UsagePageFile, "camp-1", "video/webm", goodLoopBytes(), 400, false},
		{"video/webm as an avatar", UsageAvatar, "", "video/webm", goodLoopBytes(), 400, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stored *MediaFile
			repo := &mockMediaRepo{
				createFn: func(_ context.Context, f *MediaFile) error { stored = f; return nil },
				findByContentHashFn: func(context.Context, string, string) (*MediaFile, error) {
					t.Error("a token loop must never be offered a content-hash merge")
					return nil, nil
				},
			}
			svc := newTestMediaService(repo)
			svc.mediaPath = t.TempDir()
			f, err := svc.Upload(context.Background(), UploadInput{
				CampaignID: tt.campaign, UploadedBy: "u", OriginalName: "goblin.mov",
				MimeType: tt.mime, FileSize: int64(len(tt.data)), UsageType: tt.usage, FileBytes: tt.data,
			})
			if tt.wantCode != 0 {
				assertMediaAppError(t, err, tt.wantCode)
				return
			}
			if err != nil {
				t.Fatalf("Upload: %v", err)
			}
			if stored == nil || !tt.wantStore {
				t.Fatal("the loop was not recorded")
			}
			if f.MimeType != MimeWebMVideo || f.UsageType != UsageTokenLoop {
				t.Errorf("stored as %q / %q", f.MimeType, f.UsageType)
			}
			if !strings.HasPrefix(f.Filename, "loops"+string(filepath.Separator)) || !strings.HasSuffix(f.Filename, ".webm") {
				t.Errorf("filename %q is not under loops/ with a .webm extension", f.Filename)
			}
			onDisk, err := os.ReadFile(filepath.Join(svc.mediaPath, f.Filename))
			if err != nil || string(onDisk) != string(tt.data) {
				t.Errorf("the stored bytes were changed or missing: %v", err)
			}
			if len(f.ThumbnailPaths) != 0 {
				t.Errorf("a loop got thumbnails: %v", f.ThumbnailPaths)
			}
		})
	}
}

// A loop's link is on the loop route, signed so Verify accepts it unchanged; a
// picture's stays on /media/.
func TestSignFile_LoopPath(t *testing.T) {
	s := NewURLSigner("secret")
	loop := &MediaFile{ID: "11111111-1111-1111-1111-111111111111", UsageType: UsageTokenLoop}
	pic := &MediaFile{ID: "22222222-2222-2222-2222-222222222222", UsageType: UsageEntityImage}

	link := s.SignFile(loop, ViewerAPIKey, SignedURLTTL)
	if !strings.HasPrefix(link, "/media/loops/"+loop.ID+"?expires=") {
		t.Fatalf("loop link = %q", link)
	}
	q := strings.SplitN(link, "?", 2)[1]
	var expires, sig string
	for _, kv := range strings.Split(q, "&") {
		switch {
		case strings.HasPrefix(kv, "expires="):
			expires = strings.TrimPrefix(kv, "expires=")
		case strings.HasPrefix(kv, "sig="):
			sig = strings.TrimPrefix(kv, "sig=")
		}
	}
	if !s.Verify(loop.ID, ViewerAnonymous, expires, sig) {
		t.Error("the cookieless Foundry request is refused for a loop link minted for the API key")
	}
	if got := s.SignFile(pic, ViewerAPIKey, SignedURLTTL); !strings.HasPrefix(got, "/media/"+pic.ID+"?") {
		t.Errorf("picture link = %q", got)
	}
	if got := UnsignedPath(loop); got != "/media/loops/"+loop.ID {
		t.Errorf("unsigned loop path = %q", got)
	}
	if got := UnsignedPath(pic); got != "/media/"+pic.ID {
		t.Errorf("unsigned picture path = %q", got)
	}
}

// The upload answers with the loop route's signed link.
func TestUpload_LoopResponseURL(t *testing.T) {
	svc := &fakeUploadService{uploadFn: func(_ context.Context, in UploadInput) (*MediaFile, error) {
		return &MediaFile{ID: "11111111-1111-1111-1111-111111111111", UsageType: in.UsageType, MimeType: MimeWebMVideo, FileSize: 99, ThumbnailPaths: map[string]string{}}, nil
	}}
	h := &Handler{service: svc, signer: NewURLSigner("s"),
		memberChecker: &stubMemberChecker{roles: map[string]map[string]int{"camp-1": {"scribe-user": 2}}}}
	c, rec := newUploadTestContext(t, "scribe-user", "camp-1",
		[2]string{"usage_type", UsageTokenLoop}, [2]string{"entity_id", "hero-1"})
	if err := h.Upload(c); err != nil {
		t.Fatalf("Upload: %v", err)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"url":"/media/loops/11111111-1111-1111-1111-111111111111?expires=`) ||
		!strings.Contains(body, `"mime_type":"video/webm"`) {
		t.Errorf("response = %s", body)
	}
}

// A loop upload has the same authorization as a page picture: Scribe and up, or
// a Player for the page they claimed; and it must name its page, for everyone.
func TestUpload_TokenLoopAuthorization(t *testing.T) {
	tests := []struct {
		name     string
		user     string
		entityID string
		usage    string
		want     string // "", "forbidden", "badrequest"
	}{
		{"a Scribe, with a page", "scribe-user", "npc-1", UsageTokenLoop, ""},
		{"a Scribe, no page", "scribe-user", "", UsageTokenLoop, "badrequest"},
		{"a Player, their own hero", "player-user", "hero-1", UsageTokenLoop, ""},
		{"a Player, someone else's page", "player-user", "npc-1", UsageTokenLoop, "forbidden"},
		{"a Player, no page", "player-user", "", UsageTokenLoop, "badrequest"},
		{"a non-member", "stranger", "hero-1", UsageTokenLoop, "forbidden"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got UploadInput
			svc := &fakeUploadService{uploadFn: func(_ context.Context, in UploadInput) (*MediaFile, error) {
				got = in
				return &MediaFile{ID: "new", UsageType: in.UsageType, ThumbnailPaths: map[string]string{}}, nil
			}}
			h := &Handler{
				service: svc,
				memberChecker: &stubMemberChecker{roles: map[string]map[string]int{
					"camp-1": {"scribe-user": 2, "player-user": 1}}},
				ownPages: stubOwnPages{"camp-1/hero-1/player-user": true},
			}
			c, _ := newUploadTestContext(t, tt.user, "camp-1",
				[2]string{"usage_type", tt.usage}, [2]string{"entity_id", tt.entityID})
			err := h.Upload(c)
			switch tt.want {
			case "forbidden":
				assertForbidden(t, err)
			case "badrequest":
				assertMediaAppError(t, err, http.StatusBadRequest)
			default:
				if err != nil {
					t.Fatalf("Upload: %v", err)
				}
				if tt.user == "player-user" && !got.NoMerge {
					t.Error("a player's loop must never merge")
				}
				return
			}
			if svc.uploadCalled {
				t.Error("a refused upload reached the service")
			}
		})
	}
}

// loopServeFixture serves one stored file through both routes.
func loopServeFixture(t *testing.T, file *MediaFile, body []byte) (*Handler, *servedFileService) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "original.png"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	h, _, _ := cardGuardFixture(&fakeCardPictureGuard{})
	h.mapImages = &fakeMapImageGuard{}
	h.refusalFloor = 0
	svc := &servedFileService{file: file, dir: dir}
	h.service = svc
	return h, svc
}

func serveAs(t *testing.T, h *Handler, serve func(*echo.Context) error, user string) (*httptest.ResponseRecorder, error) {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/media/x", nil), rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "file-1"}})
	if s := sessionOf(user); s != nil {
		auth.SetSession(c, s)
	}
	return rec, serve(c)
}

func TestServeLoop_RouteSeparation(t *testing.T) {
	body := goodLoopBytes()

	t.Run("a loop on the loop route", func(t *testing.T) {
		h, _ := loopServeFixture(t, loopRow("camp-1"), body)
		rec, err := serveAs(t, h, h.ServeLoop, "owner")
		if err != nil {
			t.Fatalf("ServeLoop: %v", err)
		}
		want := map[string]string{
			"Content-Type":            "video/webm",
			"X-Content-Type-Options":  "nosniff",
			"Content-Disposition":     `inline; filename="goblin.token.webm"`,
			"Content-Security-Policy": "default-src 'none'; media-src 'self'",
			"X-Frame-Options":         "DENY",
			"Referrer-Policy":         "no-referrer",
		}
		for k, v := range want {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s = %q, want %q", k, got, v)
			}
		}
		if rec.Code != http.StatusOK || rec.Body.Len() != len(body) {
			t.Errorf("status %d, %d bytes", rec.Code, rec.Body.Len())
		}
	})

	t.Run("a loop on /media/:id", func(t *testing.T) {
		h, _ := loopServeFixture(t, loopRow("camp-1"), body)
		_, err := serveAs(t, h, h.Serve, "owner")
		assertMediaAppError(t, err, http.StatusNotFound)
	})

	t.Run("a loop on the thumbnail route", func(t *testing.T) {
		h, _ := loopServeFixture(t, loopRow("camp-1"), body)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/media/file-1/thumb/300", nil), rec)
		c.SetPathValues(echo.PathValues{{Name: "id", Value: "file-1"}, {Name: "size", Value: "300"}})
		auth.SetSession(c, sessionOf("owner"))
		assertMediaAppError(t, h.ServeThumbnail(c), http.StatusNotFound)
	})

	t.Run("a picture on the loop route", func(t *testing.T) {
		h, _ := loopServeFixture(t, publicMediaFileIn("camp-1"), []byte("png"))
		_, err := serveAs(t, h, h.ServeLoop, "owner")
		assertMediaAppError(t, err, http.StatusNotFound)
	})

	t.Run("a page file on the loop route", func(t *testing.T) {
		f := publicMediaFileIn("camp-1")
		f.UsageType = UsagePageFile
		h, _ := loopServeFixture(t, f, []byte("x"))
		_, err := serveAs(t, h, h.ServeLoop, "owner")
		assertMediaAppError(t, err, http.StatusNotFound)
	})

	t.Run("an unknown id on the loop route", func(t *testing.T) {
		h, _ := loopServeFixture(t, loopRow("camp-1"), body)
		h.service = &fakeAccessMediaService{}
		_, err := serveAs(t, h, h.ServeLoop, "owner")
		assertMediaAppError(t, err, http.StatusNotFound)
	})
}

// The same access layers apply to a loop: a signed link is checked, a trashed
// loop is gone, and a stranger without a link is refused in a private campaign.
func TestServeLoop_AccessLayers(t *testing.T) {
	body := goodLoopBytes()

	t.Run("a private campaign's loop, no link, a non-member", func(t *testing.T) {
		f := loopRow("camp-1")
		f.CampaignIsPublic = boolPtr(false)
		h, _ := loopServeFixture(t, f, body)
		_, err := serveAs(t, h, h.ServeLoop, "stranger")
		if err == nil {
			t.Error("a non-member opened a private campaign's loop with no link")
		}
	})

	t.Run("a bad signature", func(t *testing.T) {
		f := loopRow("camp-1")
		f.CampaignIsPublic = boolPtr(false)
		h, _ := loopServeFixture(t, f, body)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/media/loops/file-1?expires=9999999999&sig=bad", nil), rec)
		c.SetPathValues(echo.PathValues{{Name: "id", Value: "file-1"}})
		if err := h.ServeLoop(c); err == nil {
			t.Error("a forged signature opened a loop")
		}
	})

	t.Run("a valid API-key link, no cookie", func(t *testing.T) {
		f := loopRow("camp-1")
		f.CampaignIsPublic = boolPtr(false)
		h, _ := loopServeFixture(t, f, body)
		link := h.signer.SignFile(f, ViewerAPIKey, SignedURLTTL)
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, link, nil), rec)
		c.SetPathValues(echo.PathValues{{Name: "id", Value: "file-1"}})
		if err := h.ServeLoop(c); err != nil {
			t.Fatalf("a signed link was refused: %v", err)
		}
		if rec.Header().Get("Content-Type") != "video/webm" {
			t.Errorf("Content-Type = %q", rec.Header().Get("Content-Type"))
		}
	})
}

func TestLoopFilename(t *testing.T) {
	tests := map[string]string{
		"goblin.mov":           "goblin.webm",
		"goblin":               "goblin.webm",
		"a\"b\r\nX: y.webm":    "a_b__X_ y.webm",
		"../../etc/passwd.png": ".._.._etc_passwd.webm",
		"":                     "token.webm",
	}
	for in, want := range tests {
		if got := loopFilename(in); got != want {
			t.Errorf("loopFilename(%q) = %q, want %q", in, got, want)
		}
	}
}
