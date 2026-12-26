package extensions

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// ExtensionService handles business logic for extension management.
type ExtensionService interface {
	// Admin operations (site-wide).
	Install(ctx context.Context, zipPath, userID string) (*Extension, error)
	Uninstall(ctx context.Context, extID string) error
	Update(ctx context.Context, zipPath, extID string) (*Extension, error)
	List(ctx context.Context) ([]Extension, error)
	GetByExtID(ctx context.Context, extID string) (*Extension, error)
	Rescan(ctx context.Context) (int, error)

	// Campaign operations.
	ListForCampaign(ctx context.Context, campaignID string) ([]CampaignExtension, error)
	EnableForCampaign(ctx context.Context, campaignID, extID, userID string) error
	DisableForCampaign(ctx context.Context, campaignID, extID string) error
	GetCampaignExtension(ctx context.Context, campaignID, extID string) (*CampaignExtension, error)
	PreviewContributes(ctx context.Context, extID string) (*ManifestContributes, error)

	// LoadEnabledPlugins loads the WASM plugins of every active extension a
	// campaign has enabled. Plugins live only in memory, so this runs at
	// startup; it returns how many loaded.
	LoadEnabledPlugins(ctx context.Context, loader WASMPluginLoader) int

	// Provenance.
	RecordProvenance(ctx context.Context, campaignID, extensionID, tableName, recordID, recordType string) error
	ListProvenance(ctx context.Context, campaignID, extensionID string) ([]Provenance, error)

	// Extension data.
	SetData(ctx context.Context, campaignID, extensionID, namespace, key string, value json.RawMessage) error
	ListData(ctx context.Context, campaignID, extensionID, namespace string) ([]ExtensionData, error)

	// Configuration.
	SetApplier(applier ContentApplier)
	SetMigrationRunner(runner *MigrationRunner)
}

// extensionService implements ExtensionService.
type extensionService struct {
	repo      ExtensionRepository
	extDir    string           // Root directory for extension files (e.g., "data/extensions").
	applier   ContentApplier   // Optional content applier for campaign enable.
	migRunner *MigrationRunner // Optional migration runner for extension schema management.
}

// NewExtensionService creates a new extension service.
func NewExtensionService(repo ExtensionRepository, extDir string) ExtensionService {
	return &extensionService{
		repo:   repo,
		extDir: extDir,
	}
}

// SetApplier configures the content applier for applying extension content
// when enabled for a campaign. Called during app startup after all services
// are wired.
func (s *extensionService) SetApplier(applier ContentApplier) {
	s.applier = applier
}

// SetMigrationRunner configures the per-extension migration runner.
// Called during app startup after the database is connected.
func (s *extensionService) SetMigrationRunner(runner *MigrationRunner) {
	s.migRunner = runner
}

// Install processes a zip upload: extracts, validates, and registers the extension.
func (s *extensionService) Install(ctx context.Context, zipPath, userID string) (*Extension, error) {
	// Extract to a temporary directory first.
	tmpDir, err := os.MkdirTemp("", "chronicle-ext-*")
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("creating temp dir: %w", err))
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	manifest, err := ExtractZip(zipPath, tmpDir)
	if err != nil {
		return nil, apperror.NewBadRequest("invalid extension package: " + err.Error())
	}

	// Check for duplicate.
	existing, err := s.repo.FindByExtID(ctx, manifest.ID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("checking existing extension: %w", err))
	}
	if existing != nil {
		return nil, apperror.NewConflict(fmt.Sprintf("extension %q is already installed (version %s)", manifest.ID, existing.Version))
	}
	if err := s.requireOwnTablePrefix(ctx, manifest.ID); err != nil {
		return nil, err
	}

	// Validate extracted content files (CSS, SVG safety).
	if err := ValidateExtractedFiles(tmpDir); err != nil {
		return nil, apperror.NewBadRequest("unsafe extension content: " + err.Error())
	}

	// Move extracted files to final location.
	destDir := filepath.Join(s.extDir, manifest.ID)
	if err := os.MkdirAll(filepath.Dir(destDir), 0o755); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("creating extension dir: %w", err))
	}
	if err := os.Rename(tmpDir, destDir); err != nil {
		// Rename may fail across filesystems; fall back to copy.
		if err := copyDir(tmpDir, destDir); err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("moving extension files: %w", err))
		}
	}

	// Serialize manifest for storage.
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("serializing manifest: %w", err))
	}

	now := time.Now().UTC()
	ext := &Extension{
		ID:          generateUUID(),
		ExtID:       manifest.ID,
		Name:        manifest.Name,
		Version:     manifest.Version,
		Description: manifest.Description,
		Manifest:    manifestJSON,
		InstalledBy: userID,
		Status:      StatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := s.repo.Create(ctx, ext); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("saving extension: %w", err))
	}

	// Run extension migrations if the extension has a migrations/ directory.
	if s.migRunner != nil {
		migDir := filepath.Join(s.extDir, manifest.ID, "migrations")
		if info, err := os.Stat(migDir); err == nil && info.IsDir() {
			migrations, err := ParseMigrations(migDir)
			if err != nil {
				slog.Warn("failed to parse extension migrations",
					slog.String("ext_id", manifest.ID),
					slog.Any("error", err),
				)
			} else if len(migrations) > 0 {
				slug := sanitizeSlug(manifest.ID)
				if err := s.migRunner.RunUp(ctx, ext.ID, slug, migrations); err != nil {
					slog.Error("extension migration failed",
						slog.String("ext_id", manifest.ID),
						slog.Any("error", err),
					)
					return nil, apperror.NewInternal(fmt.Errorf("running extension migrations: %w", err))
				}
			}
		}
	}

	slog.Info("extension installed",
		slog.String("ext_id", manifest.ID),
		slog.String("name", manifest.Name),
		slog.String("version", manifest.Version),
	)

	return ext, nil
}

// Uninstall removes an extension site-wide and cleans up files.
func (s *extensionService) Uninstall(ctx context.Context, extID string) error {
	ext, err := s.repo.FindByExtID(ctx, extID)
	if err != nil {
		return err
	}
	if ext == nil {
		return apperror.NewNotFound("extension not found")
	}

	// Run down migrations before DB delete (needs extension_schema_versions rows).
	if s.migRunner != nil {
		slug := sanitizeSlug(ext.ExtID)
		migDir := filepath.Join(s.extDir, ext.ExtID, "migrations")
		if info, err := os.Stat(migDir); err == nil && info.IsDir() {
			migrations, err := ParseMigrations(migDir)
			if err != nil {
				slog.Warn("failed to parse extension migrations for rollback",
					slog.String("ext_id", ext.ExtID),
					slog.Any("error", err),
				)
			} else if len(migrations) > 0 {
				if err := s.migRunner.RunDown(ctx, ext.ID, slug, migrations); err != nil {
					slog.Warn("extension down-migration failed",
						slog.String("ext_id", ext.ExtID),
						slog.Any("error", err),
					)
				}
			}
		}
		// Safety net: drop any remaining ext_<slug>_* tables.
		if err := s.migRunner.DropExtensionTables(ctx, slug, s.otherSlugs(ctx, ext.ExtID)); err != nil {
			slog.Warn("failed to drop extension tables",
				slog.String("ext_id", ext.ExtID),
				slog.Any("error", err),
			)
		}
	}

	// Delete from database (CASCADE handles campaign_extensions, provenance, data).
	if err := s.repo.Delete(ctx, ext.ID); err != nil {
		return apperror.NewInternal(fmt.Errorf("deleting extension record: %w", err))
	}

	// Remove files from disk.
	extDir := filepath.Join(s.extDir, ext.ExtID)
	if err := os.RemoveAll(extDir); err != nil {
		slog.Warn("failed to remove extension files",
			slog.String("ext_id", ext.ExtID),
			slog.Any("error", err),
		)
	}

	slog.Info("extension uninstalled",
		slog.String("ext_id", ext.ExtID),
		slog.String("name", ext.Name),
	)

	return nil
}

// Update replaces an installed extension with a new version.
func (s *extensionService) Update(ctx context.Context, zipPath, extID string) (*Extension, error) {
	existing, err := s.repo.FindByExtID(ctx, extID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, apperror.NewNotFound("extension not found")
	}

	// Extract to temp.
	tmpDir, err := os.MkdirTemp("", "chronicle-ext-update-*")
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("creating temp dir: %w", err))
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	manifest, err := ExtractZip(zipPath, tmpDir)
	if err != nil {
		return nil, apperror.NewBadRequest("invalid extension package: " + err.Error())
	}

	if manifest.ID != extID {
		return nil, apperror.NewBadRequest(fmt.Sprintf("manifest ID %q does not match extension %q", manifest.ID, extID))
	}

	if err := ValidateExtractedFiles(tmpDir); err != nil {
		return nil, apperror.NewBadRequest("unsafe extension content: " + err.Error())
	}

	// Replace files on disk.
	destDir := filepath.Join(s.extDir, manifest.ID)
	if err := os.RemoveAll(destDir); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("removing old extension files: %w", err))
	}
	if err := os.Rename(tmpDir, destDir); err != nil {
		if err := copyDir(tmpDir, destDir); err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("moving extension files: %w", err))
		}
	}

	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("serializing manifest: %w", err))
	}

	if err := s.repo.UpdateVersion(ctx, existing.ID, manifest.Version, manifestJSON); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("updating extension version: %w", err))
	}

	oldVersion := existing.Version
	existing.Version = manifest.Version
	existing.Manifest = manifestJSON

	slog.Info("extension updated",
		slog.String("ext_id", manifest.ID),
		slog.String("old_version", oldVersion),
		slog.String("new_version", manifest.Version),
	)

	return existing, nil
}

// List returns all installed extensions.
func (s *extensionService) List(ctx context.Context) ([]Extension, error) {
	return s.repo.List(ctx)
}

// GetByExtID returns an extension by manifest ID.
func (s *extensionService) GetByExtID(ctx context.Context, extID string) (*Extension, error) {
	ext, err := s.repo.FindByExtID(ctx, extID)
	if err != nil {
		return nil, err
	}
	if ext == nil {
		return nil, apperror.NewNotFound("extension not found")
	}
	return ext, nil
}

// Rescan discovers extensions from the filesystem that aren't in the database.
func (s *extensionService) Rescan(ctx context.Context) (int, error) {
	entries, err := os.ReadDir(s.extDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, apperror.NewInternal(fmt.Errorf("reading extensions dir: %w", err))
	}

	discovered := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		manifestPath := filepath.Join(s.extDir, entry.Name(), "manifest.json")
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			continue // No manifest, skip.
		}

		manifest, err := ParseManifest(data)
		if err != nil {
			slog.Warn("skipping invalid extension",
				slog.String("dir", entry.Name()),
				slog.Any("error", err),
			)
			continue
		}

		// Check if already registered.
		existing, _ := s.repo.FindByExtID(ctx, manifest.ID)
		if existing != nil {
			continue
		}
		if err := s.requireOwnTablePrefix(ctx, manifest.ID); err != nil {
			slog.Warn("skipping extension", slog.String("dir", entry.Name()), slog.Any("error", err))
			continue
		}

		// Validate content files.
		extDir := filepath.Join(s.extDir, entry.Name())
		if err := ValidateExtractedFiles(extDir); err != nil {
			slog.Warn("skipping unsafe extension",
				slog.String("dir", entry.Name()),
				slog.Any("error", err),
			)
			continue
		}

		manifestJSON, _ := json.Marshal(manifest)
		now := time.Now().UTC()
		ext := &Extension{
			ID:          generateUUID(),
			ExtID:       manifest.ID,
			Name:        manifest.Name,
			Version:     manifest.Version,
			Description: manifest.Description,
			Manifest:    manifestJSON,
			InstalledBy: "system",
			Status:      StatusActive,
			CreatedAt:   now,
			UpdatedAt:   now,
		}

		if err := s.repo.Create(ctx, ext); err != nil {
			slog.Warn("failed to register discovered extension",
				slog.String("ext_id", manifest.ID),
				slog.Any("error", err),
			)
			continue
		}

		discovered++
		slog.Info("discovered extension from filesystem",
			slog.String("ext_id", manifest.ID),
			slog.String("name", manifest.Name),
		)
	}

	return discovered, nil
}

// --- Campaign Operations ---

// ListForCampaign returns all extensions with their enabled status for a campaign.
func (s *extensionService) ListForCampaign(ctx context.Context, campaignID string) ([]CampaignExtension, error) {
	return s.repo.ListForCampaign(ctx, campaignID)
}

// EnableForCampaign enables an extension for a campaign and applies its content.
func (s *extensionService) EnableForCampaign(ctx context.Context, campaignID, extID, userID string) error {
	ext, err := s.repo.FindByExtID(ctx, extID)
	if err != nil {
		return err
	}
	if ext == nil {
		return apperror.NewNotFound("extension not found")
	}
	if ext.Status != StatusActive {
		return apperror.NewBadRequest("extension is disabled")
	}

	now := time.Now().UTC()
	ce := &CampaignExtension{
		CampaignID:      campaignID,
		ExtensionID:     ext.ID,
		Enabled:         true,
		AppliedContents: json.RawMessage("{}"),
		EnabledAt:       now,
		EnabledBy:       &userID,
	}

	if err := s.repo.EnableForCampaign(ctx, ce); err != nil {
		return err
	}

	// Apply extension content to the campaign if an applier is configured.
	if s.applier != nil {
		var manifest ExtensionManifest
		if err := json.Unmarshal(ext.Manifest, &manifest); err != nil {
			slog.Warn("failed to parse manifest for content application",
				slog.String("ext_id", ext.ExtID),
				slog.Any("error", err),
			)
			return nil // Extension is enabled even if apply fails.
		}

		if err := s.applier.Apply(ctx, campaignID, userID, ext, &manifest); err != nil {
			slog.Warn("content application had errors",
				slog.String("ext_id", ext.ExtID),
				slog.Any("error", err),
			)
			// Don't fail the enable — extension is enabled, content partially applied.
		}
	}

	return nil
}

// DisableForCampaign disables an extension for a campaign (keeps imported data).
func (s *extensionService) DisableForCampaign(ctx context.Context, campaignID, extID string) error {
	ext, err := s.repo.FindByExtID(ctx, extID)
	if err != nil {
		return err
	}
	if ext == nil {
		return apperror.NewNotFound("extension not found")
	}

	return s.repo.DisableForCampaign(ctx, campaignID, ext.ID)
}

// GetCampaignExtension returns a campaign's extension record.
func (s *extensionService) GetCampaignExtension(ctx context.Context, campaignID, extID string) (*CampaignExtension, error) {
	ext, err := s.repo.FindByExtID(ctx, extID)
	if err != nil {
		return nil, err
	}
	if ext == nil {
		return nil, apperror.NewNotFound("extension not found")
	}

	return s.repo.GetCampaignExtension(ctx, campaignID, ext.ID)
}

// LoadEnabledPlugins loads the WASM plugins of every active extension that at
// least one campaign has enabled. A plugin that fails to load is logged and
// skipped so one broken extension cannot keep the rest out.
func (s *extensionService) LoadEnabledPlugins(ctx context.Context, loader WASMPluginLoader) int {
	exts, err := s.repo.List(ctx)
	if err != nil {
		slog.Warn("listing extensions for plugin load", slog.Any("error", err))
		return 0
	}
	loaded := 0
	for _, ext := range exts {
		if ext.Status != StatusActive {
			continue
		}
		var manifest ExtensionManifest
		if err := json.Unmarshal(ext.Manifest, &manifest); err != nil || manifest.Contributes == nil || len(manifest.Contributes.WASMPlugins) == 0 {
			continue
		}
		n, err := s.repo.CountCampaignsUsing(ctx, ext.ID)
		if err != nil || n == 0 {
			continue
		}
		for _, wp := range manifest.Contributes.WASMPlugins {
			if err := loader.Load(ctx, ext.ExtID, wp); err != nil {
				slog.Warn("failed to load WASM plugin at startup",
					slog.String("ext_id", ext.ExtID),
					slog.String("slug", wp.Slug),
					slog.Any("error", err),
				)
				continue
			}
			loaded++
		}
	}
	return loaded
}

// PreviewContributes returns what an extension will contribute when enabled.
func (s *extensionService) PreviewContributes(ctx context.Context, extID string) (*ManifestContributes, error) {
	ext, err := s.repo.FindByExtID(ctx, extID)
	if err != nil {
		return nil, err
	}
	if ext == nil {
		return nil, apperror.NewNotFound("extension not found")
	}

	var manifest ExtensionManifest
	if err := json.Unmarshal(ext.Manifest, &manifest); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("parsing stored manifest: %w", err))
	}

	if manifest.Contributes == nil {
		return &ManifestContributes{}, nil
	}

	return manifest.Contributes, nil
}

// --- Provenance ---

// RecordProvenance tracks that an extension created a record.
func (s *extensionService) RecordProvenance(ctx context.Context, campaignID, extensionID, tableName, recordID, recordType string) error {
	return s.repo.CreateProvenance(ctx, &Provenance{
		CampaignID:  campaignID,
		ExtensionID: extensionID,
		TableName:   tableName,
		RecordID:    recordID,
		RecordType:  recordType,
		CreatedAt:   time.Now().UTC(),
	})
}

// ListProvenance returns provenance records for a campaign+extension.
func (s *extensionService) ListProvenance(ctx context.Context, campaignID, extensionID string) ([]Provenance, error) {
	return s.repo.ListProvenance(ctx, campaignID, extensionID)
}

// --- Extension Data ---

// SetData stores a key-value pair for an extension in a campaign.
func (s *extensionService) SetData(ctx context.Context, campaignID, extensionID, namespace, key string, value json.RawMessage) error {
	return s.repo.SetData(ctx, &ExtensionData{
		CampaignID:  campaignID,
		ExtensionID: extensionID,
		Namespace:   namespace,
		DataKey:     key,
		DataValue:   value,
	})
}

// ListData returns all data for an extension+namespace in a campaign.
func (s *extensionService) ListData(ctx context.Context, campaignID, extensionID, namespace string) ([]ExtensionData, error) {
	return s.repo.ListData(ctx, campaignID, extensionID, namespace)
}

// --- Helpers ---

// requireOwnTablePrefix refuses an extension whose table prefix begins with,
// or is the start of, an installed extension's: with "foo" installed,
// "foo-bar" would own ext_foo_bar_* tables that "foo"'s migrations may also
// name, and uninstalling "foo" would drop them.
func (s *extensionService) requireOwnTablePrefix(ctx context.Context, extID string) error {
	installed, err := s.repo.List(ctx)
	if err != nil {
		return apperror.NewInternal(fmt.Errorf("listing extensions: %w", err))
	}
	for _, other := range installed {
		if other.ExtID != extID && tablePrefixesOverlap(sanitizeSlug(extID), sanitizeSlug(other.ExtID)) {
			return apperror.NewConflict(fmt.Sprintf("extension %q can't be installed alongside %q: their table names would overlap", extID, other.ExtID))
		}
	}
	return nil
}

// otherSlugs lists the slugs of every installed extension but extID. A failed
// lookup returns nil, which only makes the uninstall safety net drop less.
func (s *extensionService) otherSlugs(ctx context.Context, extID string) []string {
	installed, err := s.repo.List(ctx)
	if err != nil {
		return nil
	}
	var slugs []string
	for _, other := range installed {
		if other.ExtID != extID {
			slugs = append(slugs, sanitizeSlug(other.ExtID))
		}
	}
	return slugs
}

// tablePrefixesOverlap reports whether one slug's table prefix starts the
// other's.
func tablePrefixesOverlap(a, b string) bool {
	pa, pb := ExtensionTablePrefix(a), ExtensionTablePrefix(b)
	return strings.HasPrefix(pa, pb) || strings.HasPrefix(pb, pa)
}

// sanitizeSlug converts an extension ID (e.g., "my-cool-extension") into a
// safe table prefix component (e.g., "my_cool_extension") by replacing
// non-alphanumeric characters with underscores.
func sanitizeSlug(extID string) string {
	var result []byte
	for _, ch := range []byte(extID) {
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' {
			result = append(result, ch)
		} else if ch >= 'A' && ch <= 'Z' {
			result = append(result, ch+32) // lowercase
		} else {
			result = append(result, '_')
		}
	}
	return string(result)
}

// generateUUID creates a new v4 UUID.
func generateUUID() string {
	uuid := make([]byte, 16)
	if _, err := rand.Read(uuid); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	uuid[6] = (uuid[6] & 0x0f) | 0x40
	uuid[8] = (uuid[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

// copyDir recursively copies a directory tree.
func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)

		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
