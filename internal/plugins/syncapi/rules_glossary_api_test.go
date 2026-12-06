package syncapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/labstack/echo/v5"
)

func glossaryRequest(t *testing.T, systemID string) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/campaigns/camp-1/systems/"+systemID+"/rules-glossary", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "systemId", Value: systemID}})
	h := &APIHandler{}
	if err := h.GetRulesGlossary(c); err != nil {
		e.HTTPErrorHandler(c, err)
	}
	return rec
}

func withSystem(t *testing.T, id, dir string) {
	t.Helper()
	oldDir, oldKnown := systemDir, systemKnown
	systemDir = func(s string) string {
		if s == id {
			return dir
		}
		return ""
	}
	systemKnown = func(s string) bool { return s == id }
	t.Cleanup(func() { systemDir, systemKnown = oldDir, oldKnown })
}

func TestGetRulesGlossary(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `[{"slug":"grabbed","name":"Grabbed"}]`
	if err := os.WriteFile(filepath.Join(dir, "data", "rules-glossary.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()

	tests := []struct {
		name     string
		dir      string
		system   string
		wantCode int
		wantBody string
	}{
		{"serves the package's glossary as it is", dir, "drawsteel", http.StatusOK, body},
		{"a system with no glossary answers an empty list", empty, "drawsteel", http.StatusOK, "[]\n"},
		{"an unknown system is not found", dir, "nope", http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withSystem(t, "drawsteel", tt.dir)
			rec := glossaryRequest(t, tt.system)
			if rec.Code != tt.wantCode {
				t.Fatalf("code = %d, want %d (%s)", rec.Code, tt.wantCode, rec.Body.String())
			}
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestReadRulesGlossaryRefusesAnOversizedFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "data", "rules-glossary.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxGlossaryBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if readRulesGlossary(dir) != nil {
		t.Fatal("an oversized file was read")
	}
	if readRulesGlossary("") != nil {
		t.Fatal("no folder read something")
	}
}
