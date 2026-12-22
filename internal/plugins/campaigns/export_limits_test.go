package campaigns

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

type exportStubCampaignSvc struct{ CampaignService }

func (exportStubCampaignSvc) GetByID(context.Context, string) (*Campaign, error) {
	return &Campaign{ID: "c1", Name: "Big"}, nil
}

type manyMedia int

func (n manyMedia) ExportMedia(context.Context, string) ([]ExportMediaFile, error) {
	return make([]ExportMediaFile, n), nil
}

func (n manyMedia) BundleMedia(context.Context, string) ([]BundledMediaFile, error) {
	return make([]BundledMediaFile, n), nil
}

// An export the import would refuse is not written at all.
func TestExportRefusesWhatImportWouldNot(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		wire         func(*ExportImportService)
	}{
		{"too many media rows", "/export", func(s *ExportImportService) { s.SetMediaExporter(manyMedia(maxImportMediaFiles + 1)) }},
		{"too many zip files", "/export?include_media=1", func(s *ExportImportService) { s.SetMediaBundler(manyMedia(maxImportMediaFiles + 1)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewExportImportService(exportStubCampaignSvc{})
			tc.wire(svc)
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(httptest.NewRequest("GET", tc.target, nil), rec)
			c.Set(contextKeyCampaign, &CampaignContext{Campaign: &Campaign{ID: "c1", Name: "Big"}, MemberRole: RoleOwner})
			err := NewExportHandler(svc).ExportCampaign(c)
			if err == nil || !strings.Contains(err.Error(), "import can take") || rec.Body.Len() != 0 {
				t.Errorf("err = %v after %d bytes, want a refusal and nothing written", err, rec.Body.Len())
			}
		})
	}
}

func TestImportLimits(t *testing.T) {
	if err := checkImportable(MaxImportSize+1, 0); err == nil {
		t.Error("JSON over the import limit was allowed")
	}
	if err := checkImportableZip(1, []BundledMediaFile{{SizeBytes: MaxImportZipSize}}); err == nil {
		t.Error("zip over the upload limit was allowed")
	}
	// A campaign.json well past 10 MB reads back.
	zipped := buildZip(t, map[string]string{"campaign.json": strings.Repeat("a", 20<<20)})
	if _, _, err := extractCampaignJSONFromZip(zipped); err != nil {
		t.Errorf("20 MB campaign.json refused: %v", err)
	}
}
