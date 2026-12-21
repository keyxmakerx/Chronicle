// Package campaigns — export_handler.go provides HTTP handlers for campaign
// export and import. Export downloads a JSON file (or a zip with media bytes
// when ?include_media=1 is set). Import accepts either format and creates a
// new campaign from it.
package campaigns

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

// MaxImportSize is the largest campaign JSON an import reads, uploaded on its
// own or as campaign.json inside a zip (which bounds a zip bomb). Export
// refuses to write a larger one.
const MaxImportSize = 100 * 1024 * 1024

// MaxImportZipSize is the maximum allowed size for zip uploads. Zip
// imports include media bytes, so the cap is larger than the JSON-only
// path. Mirrors the export-side cap to keep round-trips symmetric.
const MaxImportZipSize = 500 * 1024 * 1024

// maxExportMediaBytes caps the total uncompressed media size we are
// willing to embed in one export bundle. Refuse before opening any
// file when the campaign exceeds this — the operator should partition
// the campaign or ask the admin for a server-side backup instead.
const maxExportMediaBytes int64 = 500 * 1024 * 1024

// zipMagic is the four-byte signature at the start of every zip archive
// (PK\x03\x04). We sniff this to distinguish zip uploads from raw JSON
// uploads in ImportCampaign without forcing the operator to pick a
// content-type.
var zipMagic = []byte{0x50, 0x4B, 0x03, 0x04}

// ExportHandler handles export/import HTTP requests.
type ExportHandler struct {
	exportSvc *ExportImportService
}

// NewExportHandler creates a new export/import handler.
func NewExportHandler(exportSvc *ExportImportService) *ExportHandler {
	return &ExportHandler{exportSvc: exportSvc}
}

// ExportCampaign exports a campaign as a JSON download (GET /campaigns/:id/export).
// When ?include_media=1 is set, the response is a zip containing the JSON
// envelope as campaign.json plus a media/ directory with each campaign-owned
// media file. Requires campaign owner role.
func (h *ExportHandler) ExportCampaign(c *echo.Context) error {
	cc := GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	ctx := c.Request().Context()
	export, err := h.exportSvc.Export(ctx, cc.Campaign.ID)
	if err != nil {
		return err
	}

	jsonData, err := json.MarshalIndent(export, "", "  ")
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("marshal export: %w", err))
	}

	if err := checkImportable(int64(len(jsonData)), len(export.Media)); err != nil {
		return err
	}

	includeMedia := c.QueryParam("include_media") == "1"
	bundler := h.exportSvc.MediaBundlerImpl()
	safeName := sanitizeFilename(cc.Campaign.Name)
	dateStamp := time.Now().Format("2006-01-02")

	if !includeMedia || bundler == nil {
		filename := fmt.Sprintf("chronicle-%s-%s.json", safeName, dateStamp)
		c.Response().Header().Set("Content-Disposition",
			fmt.Sprintf(`attachment; filename="%s"`, filename))
		return c.Blob(http.StatusOK, "application/json", jsonData)
	}

	// Media-bundle path. List files first so we can enforce the size
	// cap before doing any IO on the actual file bytes.
	files, err := bundler.BundleMedia(ctx, cc.Campaign.ID)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("list bundled media: %w", err))
	}
	var totalBytes int64
	for _, f := range files {
		totalBytes += f.SizeBytes
	}
	if totalBytes > maxExportMediaBytes {
		return apperror.NewBadRequest(fmt.Sprintf(
			"campaign media is %d MB which exceeds the %d MB bundle cap; export without ?include_media=1 and back up media separately",
			totalBytes/(1024*1024), maxExportMediaBytes/(1024*1024),
		))
	}

	if err := checkImportableZip(int64(len(jsonData)), files); err != nil {
		return err
	}

	zipName := fmt.Sprintf("chronicle-%s-%s.zip", safeName, dateStamp)
	c.Response().Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="%s"`, zipName))
	c.Response().Header().Set("Content-Type", "application/zip")

	// The zip streams directly to the response writer, so the first byte
	// written commits the 200 OK + headers and we can no longer signal
	// failure with a 5xx. zip.Writer.Create is metadata-only, so a Create
	// failure before the first entry's Write can still 5xx cleanly; once
	// entry bodies are being written, per-file failures are logged and
	// skipped rather than returned — a partial file beats a truncated
	// download with no signal.
	zw := zip.NewWriter(c.Response())
	defer func() { _ = zw.Close() }()

	// 1. campaign.json at the root. Create is metadata-only; if it
	// fails here, no bytes are on the wire yet and 5xx is honest.
	jsonEntry, err := zw.Create("campaign.json")
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("create campaign.json entry: %w", err))
	}
	// First Write commits the response — headers are sent now. From
	// here on we log failures rather than return them.
	if _, err := jsonEntry.Write(jsonData); err != nil {
		slog.Warn("export: failed to write campaign.json into zip; bundle will be truncated",
			slog.String("campaign", cc.Campaign.ID),
			slog.Any("error", err),
		)
		return nil
	}

	// 2. media/<basename> for each file. Stored names carry date folders
	// ("2026/03/<id>.png"); the entry is the UUID-based basename, which the
	// manifest's Filename names, so no collisions and no path traversal.
	for _, f := range files {
		name := MediaZipName(f.Filename)
		if name == "" || name == "." || name == "/" || strings.Contains(name, "..") {
			slog.Warn("export: skipping media file with unsafe basename",
				slog.String("filename", f.Filename),
			)
			continue
		}
		entry, err := zw.Create("media/" + name)
		if err != nil {
			slog.Warn("export: failed to create zip entry; skipping",
				slog.String("filename", f.Filename),
				slog.Any("error", err),
			)
			continue
		}
		src, err := f.Open()
		if err != nil {
			// Don't abort the whole bundle for one missing file —
			// the JSON manifest still records its metadata, and the
			// operator can investigate from logs.
			slog.Warn("export: failed to open media file; skipping",
				slog.String("filename", f.Filename),
				slog.Any("error", err),
			)
			continue
		}
		_, copyErr := io.Copy(entry, src)
		_ = src.Close()
		if copyErr != nil {
			slog.Warn("export: failed to copy media bytes; bundle entry truncated",
				slog.String("filename", f.Filename),
				slog.Any("error", copyErr),
			)
			continue
		}
	}
	return nil
}

// checkImportable refuses an export whose JSON import would turn away.
func checkImportable(jsonBytes int64, mediaRows int) error {
	switch {
	case jsonBytes > MaxImportSize:
		return apperror.NewBadRequest(fmt.Sprintf(
			"this campaign's export is %d MB of text and records, more than the %d MB an import can read, so it was not made; ask your server admin for a server backup",
			jsonBytes/(1024*1024), MaxImportSize/(1024*1024)))
	case mediaRows > maxImportMediaFiles:
		return apperror.NewBadRequest(fmt.Sprintf(
			"this campaign has %d media files, more than the %d an import can take, so the export was not made; ask your server admin for a server backup",
			mediaRows, maxImportMediaFiles))
	}
	return nil
}

// checkImportableZip is checkImportable for the zip: its file count and its
// upload size. Media barely compresses, so the sum of the parts stands for
// the zip.
func checkImportableZip(jsonBytes int64, files []BundledMediaFile) error {
	total := jsonBytes
	for _, f := range files {
		total += f.SizeBytes
	}
	if err := checkImportable(jsonBytes, len(files)); err != nil {
		return err
	}
	if total > MaxImportZipSize {
		return apperror.NewBadRequest(fmt.Sprintf(
			"this campaign with its media is %d MB, more than the %d MB an import can take; export without ?include_media=1 and back up media separately",
			total/(1024*1024), MaxImportZipSize/(1024*1024)))
	}
	return nil
}

// ImportCampaignForm renders the import page with a file upload form
// (GET /campaigns/import).
func (h *ExportHandler) ImportCampaignForm(c *echo.Context) error {
	csrfToken := middleware.GetCSRFToken(c)
	return middleware.Render(c, http.StatusOK, ImportCampaignPage(csrfToken))
}

// ImportCampaign imports a campaign from an uploaded JSON file or zip
// bundle (POST /campaigns/import). Creates a new campaign owned by the
// current user. A zip from ?include_media=1 also restores its picture
// files; a JSON upload carries none, and the report says which are missing.
func (h *ExportHandler) ImportCampaign(c *echo.Context) error {
	userID := auth.GetUserID(c)
	if userID == "" {
		return apperror.NewUnauthorized("authentication required")
	}

	file, err := c.FormFile("file")
	if err != nil {
		return apperror.NewBadRequest("file upload required")
	}

	// Uses the larger zip ceiling since the format isn't sniffed yet; a
	// zip's embedded campaign.json is re-capped at MaxImportSize inside
	// extractCampaignJSONFromZip, and non-zip uploads below.
	if file.Size > MaxImportZipSize {
		return apperror.NewBadRequest(fmt.Sprintf("file too large, maximum %d MB", MaxImportZipSize/(1024*1024)))
	}

	src, err := file.Open()
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("open uploaded file: %w", err))
	}
	defer func() { _ = src.Close() }()

	data, err := io.ReadAll(io.LimitReader(src, MaxImportZipSize+1))
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("read uploaded file: %w", err))
	}
	if int64(len(data)) > MaxImportZipSize {
		return apperror.NewBadRequest(fmt.Sprintf("file too large, maximum %d MB", MaxImportZipSize/(1024*1024)))
	}

	jsonData := data
	var media *ImportMediaBundle
	if isZip(data) {
		extracted, bundle, extractErr := extractCampaignJSONFromZip(data)
		if extractErr != nil {
			return apperror.NewBadRequest(extractErr.Error())
		}
		jsonData = extracted
		media = bundle
	} else {
		// JSON-only upload — enforce the tighter cap.
		if int64(len(data)) > MaxImportSize {
			return apperror.NewBadRequest(fmt.Sprintf("JSON file too large, maximum %d MB; export with media as a zip if larger", MaxImportSize/(1024*1024)))
		}
	}

	export, err := DetectCampaignExport(jsonData)
	if err != nil {
		return err
	}

	if err := h.exportSvc.Validate(export); err != nil {
		return err
	}

	campaign, report, err := h.exportSvc.Import(c.Request().Context(), userID, export, media)
	if err != nil {
		return err
	}

	// A partial import must say so. Redirecting to the shiny new campaign
	// when rows were dropped is how a restore quietly lies; only a clean
	// import earns the straight-through redirect.
	if report.HasFailures() {
		if middleware.IsHTMX(c) {
			return middleware.Render(c, http.StatusOK,
				ImportResultPanel(campaign.ID, campaign.Name, report))
		}
		return middleware.Render(c, http.StatusOK,
			ImportResultPage(campaign.ID, campaign.Name, report))
	}

	redirectURL := "/campaigns/" + campaign.ID
	return middleware.HTMXRedirect(c, redirectURL)
}

// isZip checks the four-byte zip magic. False for any input shorter
// than the magic so a stub upload isn't misclassified.
func isZip(data []byte) bool {
	return len(data) >= len(zipMagic) && bytes.Equal(data[:len(zipMagic)], zipMagic)
}

// extractCampaignJSONFromZip pulls campaign.json from a zip blob and
// returns its bytes plus the zip's media/ entries. Refuses zips that don't
// have campaign.json at the root (those aren't ours).
func extractCampaignJSONFromZip(data []byte) ([]byte, *ImportMediaBundle, error) {
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, nil, fmt.Errorf("invalid zip: %w", err)
	}
	var jsonBytes []byte
	for _, entry := range r.File {
		if entry.Name != "campaign.json" {
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			return nil, nil, fmt.Errorf("open campaign.json in zip: %w", err)
		}
		b, err := io.ReadAll(io.LimitReader(rc, MaxImportSize+1))
		_ = rc.Close()
		if err != nil {
			return nil, nil, fmt.Errorf("read campaign.json in zip: %w", err)
		}
		if int64(len(b)) > MaxImportSize {
			return nil, nil, fmt.Errorf("campaign.json inside zip exceeds %d MB", MaxImportSize/(1024*1024))
		}
		jsonBytes = b
	}
	if jsonBytes == nil {
		return nil, nil, fmt.Errorf("zip is missing campaign.json at the root; upload a chronicle export")
	}
	bundle, err := NewImportMediaBundle(r)
	if err != nil {
		return nil, nil, err
	}
	return jsonBytes, bundle, nil
}

// sanitizeFilename converts a campaign name to a safe filename component.
func sanitizeFilename(name string) string {
	// Replace spaces and special chars with hyphens.
	replacer := strings.NewReplacer(
		" ", "-", "/", "-", "\\", "-", ":", "-",
		"*", "", "?", "", "\"", "", "<", "", ">", "", "|", "",
	)
	safe := replacer.Replace(strings.ToLower(name))

	// Collapse multiple hyphens.
	for strings.Contains(safe, "--") {
		safe = strings.ReplaceAll(safe, "--", "-")
	}

	// Trim leading/trailing hyphens and limit length.
	safe = strings.Trim(safe, "-")
	if len(safe) > 50 {
		safe = safe[:50]
	}
	if safe == "" {
		safe = "campaign"
	}
	return safe
}
