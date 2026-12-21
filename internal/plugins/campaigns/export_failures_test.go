package campaigns

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

type failingNotes struct{ err error }

func (f failingNotes) ExportNotes(context.Context, string, func(string) string) ([]ExportNote, error) {
	return nil, f.err
}

// A part that cannot be read fails the export; a part that is not there does not.
func TestExportFailsOnAnUnreadablePart(t *testing.T) {
	svc := NewExportImportService(exportStubCampaignSvc{})
	svc.SetNoteExporter(failingNotes{errors.New("table gone")})
	_, err := svc.Export(context.Background(), "c1")
	if got := apperror.SafeMessage(err); !strings.Contains(got, "shared notes") {
		t.Errorf("err = %v (%q), want the part named", err, got)
	}
	svc.SetNoteExporter(failingNotes{apperror.NewNotFound("none")})
	if _, err := svc.Export(context.Background(), "c1"); err != nil {
		t.Errorf("an absent part failed the export: %v", err)
	}
}

type oneMissingFile struct{}

func (oneMissingFile) ExportMedia(context.Context, string) ([]ExportMediaFile, error) {
	return []ExportMediaFile{{OriginalName: "Old map.png", Filename: "gone.png"}}, nil
}

func (oneMissingFile) BundleMedia(context.Context, string) ([]BundledMediaFile, error) {
	return []BundledMediaFile{{Filename: "2026/03/gone.png", Open: func() (io.ReadCloser, error) { return nil, fs.ErrNotExist }}}, nil
}

func TestExportNamesAMissingMediaFile(t *testing.T) {
	svc := NewExportImportService(exportStubCampaignSvc{})
	svc.SetMediaExporter(oneMissingFile{})
	svc.SetMediaBundler(oneMissingFile{})
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest("GET", "/export?include_media=1", nil), rec)
	c.Set(contextKeyCampaign, &CampaignContext{Campaign: &Campaign{ID: "c1", Name: "Big"}, MemberRole: RoleOwner})
	if err := NewExportHandler(svc).ExportCampaign(c); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 {
		t.Fatalf("zip entries = %d, want only campaign.json", len(zr.File))
	}
	data, _, err := extractCampaignJSONFromZip(rec.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var out CampaignExport
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "Old map.png") {
		t.Fatalf("warnings = %q", out.Warnings)
	}

	// The import report shows it.
	_, report, err := NewExportImportService(importStubCampaignSvc{}).Import(context.Background(), "u1", &CampaignExport{
		Campaign: ExportCampaignMeta{Name: "Big"}, Warnings: out.Warnings}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var page bytes.Buffer
	if err := ImportResultPanel("c2", "Big", report).Render(context.Background(), &page); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "Old map.png") || strings.Contains(page.String(), "Imported with losses") {
		t.Errorf("panel = %s", page.String())
	}
}

// The Data tab must not leave an owner thinking these are backed up.
func TestDataTabNamesWhatACopyLeavesOut(t *testing.T) {
	var page bytes.Buffer
	cc := &CampaignContext{Campaign: &Campaign{ID: "c1", Name: "Big"}}
	if err := dataExport(cc).Render(context.Background(), &page); err != nil {
		t.Fatal(err)
	}
	_, left, ok := strings.Cut(page.String(), "Not in it:")
	for _, want := range []string{"homebrew entries", "card decks", "cut scenes", "files attached to pages"} {
		if !ok || !strings.Contains(left, want) {
			t.Errorf("the left-out list does not name %q", want)
		}
	}
}
