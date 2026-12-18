package syncapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

func systemDataRequest(t *testing.T, systemID, file string, key *APIKey) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/campaigns/camp-1/systems/"+systemID+"/data/"+file, nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "systemId", Value: systemID}, {Name: "file", Value: file}})
	if key != nil {
		c.Set(apiKeyContextKey, key)
	}
	h := &APIHandler{}
	if err := h.GetSystemData(c); err != nil {
		e.HTTPErrorHandler(c, err)
	}
	return rec
}

func TestGetSystemData(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	plain := `[{"slug":"common","name":"Common"}]`
	secret := `[{"slug":"brutal","name":"Brutal Effectiveness"}]`
	for name, body := range map[string]string{"languages.json": plain, "malice-features.json": secret, "director-notes.json": secret} {
		if err := os.WriteFile(filepath.Join(dir, "data", name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	withSystem(t, "drawsteel", dir)
	oldManifest, oldCheck := systemManifest, directorCheck
	systemManifest = func(id string) *systems.SystemManifest {
		return &systems.SystemManifest{
			Categories:   []systems.CategoryDef{{Slug: "languages"}, {Slug: "malice-features", Director: true}},
			DirectorData: []string{"director-notes.json"},
		}
	}
	directorCheck = func(k *APIKey) bool { return k.UserID == "director" }
	t.Cleanup(func() { systemManifest, directorCheck = oldManifest, oldCheck })

	player := &APIKey{CampaignID: "camp-1", UserID: "player"}
	director := &APIKey{CampaignID: "camp-1", UserID: "director"}
	tests := []struct {
		name     string
		system   string
		file     string
		key      *APIKey
		wantCode int
		wantBody string
	}{
		{"a plain file is served to any key", "drawsteel", "languages.json", player, http.StatusOK, plain},
		{"a Director-only category is served to a Director", "drawsteel", "malice-features.json", director, http.StatusOK, secret},
		{"a Director-only category is hidden from a player", "drawsteel", "malice-features.json", player, http.StatusNotFound, ""},
		{"director_data is hidden from a player", "drawsteel", "director-notes.json", player, http.StatusNotFound, ""},
		{"director_data is served to a Director", "drawsteel", "director-notes.json", director, http.StatusOK, secret},
		{"a Director-only file with no key is hidden", "drawsteel", "malice-features.json", nil, http.StatusNotFound, ""},
		{"a missing file is not found", "drawsteel", "nope.json", director, http.StatusNotFound, ""},
		{"an unknown system is not found", "other", "languages.json", director, http.StatusNotFound, ""},
		{"a path that climbs is refused", "drawsteel", "..%2Fmanifest.json", director, http.StatusNotFound, ""},
		{"a file that is not json is refused", "drawsteel", "languages.txt", director, http.StatusNotFound, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := systemDataRequest(t, tt.system, tt.file, tt.key)
			if rec.Code != tt.wantCode {
				t.Fatalf("code = %d, want %d (%s)", rec.Code, tt.wantCode, rec.Body.String())
			}
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Fatalf("body = %q, want %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestReadSystemDataRefusesAnOversizedFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "data", "big.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxSystemDataBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if got := readSystemData(dir, "big.json"); got != nil {
		t.Fatalf("oversized file read, %d bytes", len(got))
	}
}
