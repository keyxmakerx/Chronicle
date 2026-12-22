package app

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

// uploadRequest is a well-formed upload of size bytes carrying a CSRF cookie
// and, when token is set, the matching header.
func uploadRequest(t *testing.T, method, path string, size int, token bool) *http.Request {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	f, err := w.CreateFormFile("file", "x.bin")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(bytes.Repeat([]byte("a"), size))
	_ = w.Close()
	req := httptest.NewRequest(method, path, &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "chronicle_csrf", Value: "tok"})
	if token {
		req.Header.Set("X-CSRF-Token", "tok")
	}
	return req
}

// Every route whose handler reads an upload bigger than the global cap must
// let one just over 2 MB through the real middleware chain.
func TestUploadRoutesAcceptOver2MB(t *testing.T) {
	ceiling := int64(20 << 20)
	a := newUploadCapApp(&ceiling)

	routes := []struct{ method, path string }{
		{"POST", "/media/upload"},
		{"POST", "/campaigns/import"},
		{"POST", "/campaigns/c1/entities/e1/files"},
		{"POST", "/campaigns/c1/notes/pictures"},
		{"POST", "/api/notes-app/campaigns/c1/notes/pictures"},
		{"POST", "/campaigns/c1/notes/n1/attachments"},
		{"POST", "/api/notes-app/campaigns/c1/notes/n1/attachments"},
		{"POST", "/account/avatar"},
		{"POST", "/api/v1/campaigns/c1/media"},
		{"POST", "/admin/extensions/install"},
		{"PUT", "/admin/extensions/x1"},
		{"POST", "/campaigns/c1/appearance/picture"},
		{"POST", "/campaigns/c1/ai-workspace/import/parse"},
		{"POST", "/campaigns/c1/ai-workspace/import/commit"},
		{"POST", "/campaigns/c1/calendars/wizard/import/preview"},
		{"POST", "/campaigns/c1/calendars/import"},
		{"POST", "/campaigns/c1/systems/upload"},
		{"POST", "/campaigns/c1/import/markdown/preview"},
		{"POST", "/admin/site-look"},
	}
	ok := func(c *echo.Context) error {
		if _, err := c.FormFile("file"); err != nil {
			return err
		}
		return c.NoContent(http.StatusOK)
	}
	have := map[string]bool{}
	for _, r := range a.Echo.Router().Routes() {
		have[r.Method+" "+r.Path] = true
	}
	for _, r := range routes {
		if !have[r.method+" "+r.path] {
			a.Echo.Add(r.method, r.path, ok)
		}
	}
	for _, r := range routes {
		rec := httptest.NewRecorder()
		a.Echo.ServeHTTP(rec, uploadRequest(t, r.method, r.path, 2<<20+1024, true))
		if rec.Code != http.StatusOK {
			t.Errorf("%s %s with 2 MB upload: status %d, want 200", r.method, r.path, rec.Code)
		}
	}
}

// The largest caps are only for requests whose token CSRF can check without
// reading the body; a caller without one is held to the global cap.
func TestLargeUploadCapsNeedTheCSRFHeader(t *testing.T) {
	ceiling := int64(200 << 20)
	a := newUploadCapApp(&ceiling)
	for _, path := range []string{"/campaigns/import", "/admin/extensions/install", "/campaigns/c1/notes/n1/attachments"} {
		cr := &countingReader{r: strings.NewReader("")}
		rec := httptest.NewRecorder()
		a.Echo.ServeHTTP(rec, multipartRequest(path, cr, 3<<20))
		if rec.Code != http.StatusRequestEntityTooLarge || cr.n != 0 {
			t.Errorf("%s without a token: status %d after %d bytes, want 413 and none read", path, rec.Code, cr.n)
		}
	}
}

// multipartReaders counts the calls that read an upload, per file. A new one
// needs its route in uploadRoutes (or a cap in registerUploadCaps) and in
// TestUploadRoutesAcceptOver2MB, unless the global 2 MB is enough for it.
var multipartReaders = map[string]int{
	"extensions/handler.go":                   2,
	"plugins/admin/site_look_handler.go":      1,
	"plugins/ai_workspace/handler.go":         1,
	"plugins/auth/handler.go":                 1,
	"plugins/calendar/handler.go":             1,
	"plugins/campaigns/appearance_handler.go": 1,
	"plugins/campaigns/export_handler.go":     1,
	"plugins/media/handler.go":                1,
	"plugins/media/page_file_handler.go":      1,
	"plugins/syncapi/media_api_handler.go":    1,
	"plugins/vault_import/handler.go":         1,
	"systems/campaign_system_handler.go":      1,
	"widgets/notes/handler.go":                2,
}

func TestEveryMultipartReaderIsCapped(t *testing.T) {
	got := map[string]int{}
	root := ".."
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "FormFile", "MultipartForm", "MultipartReader", "ParseMultipartForm":
					rel, _ := filepath.Rel(root, p)
					got[filepath.ToSlash(rel)]++
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for f, n := range got {
		if multipartReaders[f] != n {
			t.Errorf("%s reads uploads %d time(s), listed %d: give its route a cap and list it", f, n, multipartReaders[f])
		}
	}
	for f := range multipartReaders {
		if got[f] == 0 {
			t.Errorf("%s no longer reads an upload; drop it from the list", f)
		}
	}
}
