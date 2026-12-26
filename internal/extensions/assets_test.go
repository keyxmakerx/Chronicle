package extensions

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// The address a widget is registered under must find the file its manifest
// names, in the package's assets/ folder, for the bundled dice roller too.
// Nothing outside that folder is served.
func TestServeAsset_FindsTheManifestsFile(t *testing.T) {
	dir := t.TempDir()
	write := func(path, body string) {
		t.Helper()
		full := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("in-assets/assets/icons/a.svg", "<svg/>")
	write("in-assets/assets/notes.json", "{}")
	write("in-assets/data/map.png", "p")
	write("in-assets-two/widgets/b.js", "b")

	bundled := NewHandler(nil, "../../extensions")
	own := NewHandler(nil, dir)
	tests := []struct {
		name string
		h    *Handler
		url  string
		want int
	}{
		{"the bundled dice roller", bundled, "/extensions/dice-roller/assets/widgets/dice-roller.js", http.StatusOK},
		{"a file kept in assets/", own, "/extensions/in-assets/assets/icons/a.svg", http.StatusOK},
		{"no such file", own, "/extensions/in-assets/assets/icons/b.svg", http.StatusNotFound},
		{"a folder", own, "/extensions/in-assets/assets/icons", http.StatusBadRequest},
		{"a file type that is never served", own, "/extensions/in-assets/assets/notes.json", http.StatusBadRequest},
		{"a file outside assets/", own, "/extensions/in-assets/assets/data/map.png", http.StatusNotFound},
		{"another package's file", own, "/extensions/in-assets/assets/..%2Fin-assets-two/widgets/b.js", http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			RegisterAssetRoutes(e, tt.h)
			e.HTTPErrorHandler = func(c *echo.Context, err error) {
				_ = c.NoContent(apperror.SafeCode(err))
			}
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.url, nil))
			if rec.Code != tt.want {
				t.Fatalf("GET %s = %d, want %d", tt.url, rec.Code, tt.want)
			}
		})
	}
}

// dataRepo keeps what the applier registers; any other call panics.
type dataRepo struct {
	provRepo
	data []ExtensionData
}

func (r *dataRepo) SetData(_ context.Context, d *ExtensionData) error {
	r.data = append(r.data, *d)
	return nil
}

// fieldTypes records what each template asked for.
type fieldTypes struct{ asked []EntityTypeCreateInput }

func (f *fieldTypes) CreateEntityType(_ context.Context, _ string, in EntityTypeCreateInput) (EntityTypeResult, error) {
	f.asked = append(f.asked, in)
	return EntityTypeResult{ID: len(f.asked), Slug: "s"}, nil
}

// Turning an extension on keeps what its manifest says about a widget's tile
// sizes and a category's fields.
func TestApply_KeepsTileSizesAndFields(t *testing.T) {
	repo, types := &dataRepo{}, &fieldTypes{}
	a := NewContentApplier(t.TempDir(), repo, types, nil)
	m := &ExtensionManifest{Contributes: &ManifestContributes{
		Widgets: []WidgetContribution{{Slug: "w", Name: "W", File: "w.js", TileSizes: []string{"2x2", "4x2"}}},
		EntityTypeTemplates: []EntityTypeTemplate{{Slug: "ship", Name: "Ship",
			Fields: []TemplateField{{Key: "crew", Label: "Crew", Type: "number"}}}},
	}}
	if err := a.Apply(context.Background(), "camp", "owner", &Extension{ID: "row", ExtID: "ext"}, m); err != nil {
		t.Fatal(err)
	}
	if len(repo.data) != 1 {
		t.Fatalf("registered %d widgets, want 1", len(repo.data))
	}
	var w struct {
		TileSizes []string `json:"tile_sizes"`
	}
	if err := json.Unmarshal(repo.data[0].DataValue, &w); err != nil || strings.Join(w.TileSizes, " ") != "2x2 4x2" {
		t.Errorf("tile sizes = %v (%v), want 2x2 4x2", w.TileSizes, err)
	}
	if len(types.asked) != 1 || len(types.asked[0].Fields) != 1 || types.asked[0].Fields[0].Key != "crew" {
		t.Errorf("asked for %+v, want the crew field", types.asked)
	}
}

// updateRepo holds one installed extension.
type updateRepo struct {
	ExtensionRepository
	ext Extension
}

func (r *updateRepo) FindByExtID(context.Context, string) (*Extension, error) {
	e := r.ext
	return &e, nil
}
func (r *updateRepo) UpdateVersion(_ context.Context, _, version string, _ json.RawMessage) error {
	r.ext.Version = version
	return nil
}

func TestUpdate_LogsBothVersions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ext.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"manifest_version":1,"id":"my-ext","name":"My","version":"1.1.0","description":"d"}`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	svc := NewExtensionService(&updateRepo{ext: Extension{ID: "row", ExtID: "my-ext", Version: "1.0.0"}}, t.TempDir())
	if _, err := svc.Update(context.Background(), path, "my-ext"); err != nil {
		t.Fatal(err)
	}
	if out := buf.String(); !strings.Contains(out, "old_version=1.0.0") || !strings.Contains(out, "new_version=1.1.0") {
		t.Errorf("log = %q, want both versions", out)
	}
}
