package packages

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/semver"
)

// SettingsReader provides read access to site settings without importing
// the full settings package. Matches settings.SettingsRepository.Get.
type SettingsReader interface {
	Get(ctx context.Context, key string) (string, error)
}

// SettingsWriter provides write access to site settings.
type SettingsWriter interface {
	Set(ctx context.Context, key, value string) error
}

// defaultMaxFileSize is 50 MB in bytes — used when the setting is not configured.
const defaultMaxFileSize int64 = 50 * 1024 * 1024

// PackageService handles business logic for package management.
// It coordinates between the repository (database), GitHub API client,
// and the local filesystem to manage installed package versions.
type PackageService interface {
	// Package CRUD (admin).
	ListPackages(ctx context.Context) ([]Package, error)
	GetPackage(ctx context.Context, id string) (*Package, error)
	AddPackage(ctx context.Context, input AddPackageInput) (*Package, error)
	RemovePackage(ctx context.Context, id string) error

	// Version management.
	CheckForUpdates(ctx context.Context, packageID string) ([]PackageVersion, error)
	CheckAllForUpdates(ctx context.Context) error
	ListVersions(ctx context.Context, packageID string) ([]PackageVersion, error)
	InstallVersion(ctx context.Context, packageID, version string) error
	SetPinnedVersion(ctx context.Context, packageID, version string) error
	ClearPinnedVersion(ctx context.Context, packageID string) error
	SetAutoUpdate(ctx context.Context, packageID string, policy UpdatePolicy) error

	// Usage tracking.
	GetUsage(ctx context.Context, packageID string) ([]PackageUsage, error)

	// Auto-update worker.
	RunAutoUpdates(ctx context.Context) error
	StartAutoUpdateWorker(ctx context.Context)

	// --- Submission/Approval Workflow ---

	// SubmitPackage lets a campaign owner submit a repo URL for review.
	SubmitPackage(ctx context.Context, userID string, input SubmitPackageInput) (*Package, error)

	// ListMySubmissions returns packages submitted by the given user.
	ListMySubmissions(ctx context.Context, userID string) ([]Package, error)

	// ListPendingSubmissions returns all packages awaiting admin approval.
	ListPendingSubmissions(ctx context.Context) ([]Package, error)

	// CountPendingSubmissions returns the number of packages awaiting approval.
	CountPendingSubmissions(ctx context.Context) (int, error)

	// CountUpdatesReady returns how many packages the Updates tab offers an
	// update for: installed, not pinned, not failing, with a newer release.
	CountUpdatesReady(ctx context.Context) (int, error)

	// ReviewPackage approves or rejects a pending package submission.
	ReviewPackage(ctx context.Context, packageID, adminUserID string, input ReviewPackageInput) error

	// --- Lifecycle Management ---

	// DeprecatePackage marks a package as nearing end-of-life.
	DeprecatePackage(ctx context.Context, packageID, msg string) error

	// ArchivePackage hides a package from active listings.
	ArchivePackage(ctx context.Context, packageID string) error

	// UnarchivePackage restores an archived package to approved status.
	UnarchivePackage(ctx context.Context, packageID string) error

	// UpdateRepoURL changes a package's repository URL (admin only).
	UpdateRepoURL(ctx context.Context, packageID, newURL string) error

	// --- Settings ---

	// GetSecuritySettings returns the current package security configuration.
	GetSecuritySettings(ctx context.Context) (*PackageSecuritySettings, error)

	// SaveSecuritySettings persists updated security settings.
	SaveSecuritySettings(ctx context.Context, s *PackageSecuritySettings) error

	// PruneStaleVersions reclaims old on-disk version dirs of installed
	// SYSTEM packages (never foundry-module — those are pin-served).
	// Always keeps the top keepNewest versions, the DB-installed version,
	// and any currently-loaded dir. dryRun previews without deleting.
	PruneStaleVersions(ctx context.Context, keepNewest int, dryRun bool) (*PruneResult, error)

	// GetRetentionSettings / SaveRetentionSettings are the site-wide
	// automatic old-version rule (default: manual, nothing automatic).
	GetRetentionSettings(ctx context.Context) (*RetentionSettings, error)
	SaveRetentionSettings(ctx context.Context, r RetentionSettings) error

	// SetPackageRetention sets (non-nil) or clears (nil) one package's own
	// "keep the newest N" rule, which overrides the site rule.
	SetPackageRetention(ctx context.Context, packageID string, keepNewest *int) error

	// RunRetention applies the effective rule to every package through the
	// same protected-set code path as PruneStaleVersions.
	RunRetention(ctx context.Context) (*PruneResult, error)

	// InstallDirForVersion returns the on-disk path for a SPECIFIC
	// historical version of a package — regardless of which version
	// is marked "installed" in the DB. Used by sub-plugins (foundry_vtt)
	// to serve a campaign-pinned version that may not be the package's
	// currently-active install.
	//
	// The path is computed deterministically from (type, slug, version);
	// no filesystem check is performed. Callers needing existence
	// confirmation should stat the returned path themselves. Empty string
	// return if pkgType is unknown.
	InstallDirForVersion(pkgType PackageType, slug, version string) string
}

// PostInstallHook is the extension point sub-plugins use to attach
// package-type-specific logic to the generic install pipeline. The
// foundry_vtt sub-plugin registers a hook for PackageTypeFoundryModule
// that rewrites the version field in the on-disk module.json so served
// manifests reflect the installed version, not the upstream GitHub tag.
//
// The hook list is iterated after the zip is extracted and validated but
// BEFORE the DB row is updated, so a hook failure aborts the install with
// the catalog untouched. Hook errors fail the install loudly — no silent
// warn-and-continue.
type PostInstallHook interface {
	// PackageType returns the type this hook fires for. The packages
	// service iterates registered hooks and calls only those matching
	// the installed package's type. No matching type → no-op.
	PackageType() PackageType

	// AfterInstall runs after extraction + validation but BEFORE the
	// package row is committed to the DB: a hook failure must leave the
	// catalog pointing at the old version, never at a directory the
	// failure path just deleted. pkg.InstalledVersion still holds the
	// PREVIOUS version at hook time; previousVersion is "" on a
	// first-ever install (foundry_vtt's auto-pin hook uses that to know
	// what to preserve). Returning an error fails the install:
	// InstallVersion removes destDir and never writes the DB row.
	AfterInstall(ctx context.Context, pkg *Package, version, previousVersion, destDir string) error
}

// PostCommitHook is an optional extension of PostInstallHook: AfterCommit runs
// once the install is committed (DB row updated). Failures are logged, never
// fatal, because the install is already done. Use it for state that must not
// exist for an install that was refused.
type PostCommitHook interface {
	AfterCommit(ctx context.Context, pkg *Package, version, previousVersion string) error
}

// packageService implements PackageService.
type packageService struct {
	repo           PackageRepository
	github         *GitHubClient
	settings       SettingsReader
	settingsWriter SettingsWriter
	mediaDir       string // Root media directory (e.g., ./media).
	// baseURL is the chronicle host's external URL (BASE_URL config). Used
	// to rewrite the in-zip Foundry module manifest at install time so
	// Foundry's on-disk module.json polls chronicle, not the upstream
	// GitHub repo. Always trimmed of trailing slash.
	baseURL string
	// onSystemInstall is called after a system package install with the
	// just-installed dir, so the app layer can rescan AND force-load that
	// exact dir (a deliberate rollback would otherwise lose to the
	// rescan's highest-version policy). Empty string = plain rescan.
	onSystemInstall func(installPath string)

	// onSystemUnload is called with a system package's folder (every version
	// under it) when the package is removed or archived, so the app layer
	// stops serving it at once instead of at the next restart.
	onSystemUnload func(packageRoot string)

	// postInstallHooks are the type-specific extension hooks. Slice
	// (not map) so registration order is preserved and multiple hooks
	// per type are allowed. Sub-plugins call RegisterPostInstallHook
	// at boot to attach themselves.
	postInstallHooks []PostInstallHook

	// manifestValidator, when set, runs the FULL system-manifest validation
	// (the same rules the loader enforces at boot) on an extracted system
	// package before the install is committed. Injected from the app layer
	// (packages must not import systems) — see SetManifestValidator. Nil
	// skips the check. Closes the "installed green but rejected at load"
	// shadow-failure class.
	manifestValidator func(manifestPath string) error

	// systemDirFn returns the folder a package-installed system with this id
	// is served from, or "" when none is; injected via SetSystemDirProvider.
	// An install whose system id another package already serves is refused.
	systemDirFn func(systemID string) string

	// installLocks serializes InstallVersion per package ID. Without it a
	// double-click, or the auto-update worker racing an admin, can share
	// destDir mid-extract and corrupt the install.
	installLocks sync.Map // packageID → *sync.Mutex

	// loadedDirsFn returns the set of on-disk dirs the systems loader is
	// currently serving; injected via SetLoadedDirsProvider (packages
	// must not import systems). PruneStaleVersions FAILS CLOSED when nil.
	loadedDirsFn func() map[string]bool

	// campaignVersionsFn returns, per system package slug, every version some
	// campaign is on or holds for approval; injected via
	// SetCampaignVersionsProvider. PruneStaleVersions FAILS CLOSED when it is
	// nil or returns an error.
	campaignVersionsFn func(ctx context.Context) (map[string]map[string]bool, error)

	// postInstallVerifier, when set, checks AFTER a system install (and
	// the registry rescan) that the loader is actually SERVING the newly
	// installed dir+version. Injected from the app layer over
	// systems.LoadedHealth/DiagnosticEvents. A verification failure does
	// NOT fail the install (files+DB are consistent); it is persisted as
	// the package's last_error so the admin UI surfaces "installed X but
	// serving Y" durably.
	postInstallVerifier func(installPath, version string) error
}

// NewPackageService creates a new package service with the given dependencies.
// baseURL is the chronicle host's external URL (BASE_URL config); it is used
// only to rewrite the manifest/download URLs inside the cached Foundry-module
// zip so Foundry's installed copy points at chronicle rather than upstream.
func NewPackageService(repo PackageRepository, github *GitHubClient, mediaDir, baseURL string) PackageService {
	return &packageService{
		repo:     repo,
		github:   github,
		mediaDir: mediaDir,
		baseURL:  strings.TrimRight(baseURL, "/"),
	}
}

// SetOnSystemInstall wires a callback invoked after a system package is
// installed, receiving the installed dir. Used to rescan the system
// registry AND force-load the exact installed dir so explicit installs
// (including rollbacks to an older version) always take effect.
func SetOnSystemInstall(svc PackageService, fn func(installPath string)) {
	if s, ok := svc.(*packageService); ok {
		s.onSystemInstall = fn
	}
}

// SetOnSystemUnload wires the callback that stops serving a removed or
// archived system package.
func SetOnSystemUnload(svc PackageService, fn func(packageRoot string)) {
	if s, ok := svc.(*packageService); ok {
		s.onSystemUnload = fn
	}
}

// SetSystemDirProvider wires the lookup of which folder serves a system id,
// so one package can't replace a system another package provides.
func SetSystemDirProvider(svc PackageService, fn func(systemID string) string) {
	if s, ok := svc.(*packageService); ok {
		s.systemDirFn = fn
	}
}

// SetManifestValidator wires full system-manifest validation into the
// install pipeline (dependency inversion — packages must not import
// systems). The app layer passes systems.LoadManifest so a manifest the
// loader would reject at boot is rejected at INSTALL time instead, with
// the real validation message surfaced to the admin, and no DB/disk
// state change.
func SetManifestValidator(svc PackageService, fn func(manifestPath string) error) {
	if s, ok := svc.(*packageService); ok {
		s.manifestValidator = fn
	}
}

// SetPostInstallVerifier wires the loaded-state check that runs after a
// system install's registry rescan (dependency inversion — packages must
// not import systems). The app layer passes a closure over
// systems.LoadedHealth + DiagnosticEvents.
func SetPostInstallVerifier(svc PackageService, fn func(installPath, version string) error) {
	if s, ok := svc.(*packageService); ok {
		s.postInstallVerifier = fn
	}
}

// RegisterPostInstallHook attaches a PostInstallHook to the install
// pipeline. Sub-plugins call this at boot; the hook fires after every
// install whose package type matches. Multiple hooks per type are
// allowed; they fire in registration order.
func RegisterPostInstallHook(svc PackageService, h PostInstallHook) {
	if s, ok := svc.(*packageService); ok {
		s.postInstallHooks = append(s.postInstallHooks, h)
	}
}

// ConfigureSettings wires settings reader/writer into the package service.
// Called from routes.go after both services are initialized.
func ConfigureSettings(svc PackageService, settings SettingsReader) {
	if s, ok := svc.(*packageService); ok {
		s.settings = settings
		// If the reader also implements Set(), use it as writer too.
		if w, ok := settings.(SettingsWriter); ok {
			s.settingsWriter = w
		}
	}
}

// packagesDir returns the root directory for package storage.
func (s *packageService) packagesDir() string {
	return filepath.Join(s.mediaDir, "packages")
}

// downloadsDir returns the directory for cached ZIP downloads.
func (s *packageService) downloadsDir() string {
	return filepath.Join(s.packagesDir(), "downloads")
}

// installDir returns the extraction directory for a package version.
// It refuses versions that fail ValidVersionString so no caller can build a
// path from an unvalidated version.
// It returns "" for an invalid version.
func (s *packageService) installDir(pkgType PackageType, slug, version string) string {
	if !ValidVersionString(version) {
		return ""
	}
	switch pkgType {
	case PackageTypeFoundryModule:
		return filepath.Join(s.packagesDir(), "foundry-module", version)
	default:
		return filepath.Join(s.packagesDir(), "systems", slug, version)
	}
}

// InstallDirForVersion is the public counterpart of installDir. foundry_vtt
// calls this to resolve a campaign-pinned historical version to its
// on-disk extracted directory, since Package.InstallPath only tracks the
// currently-active install, not every version still on disk.
// Returns "" for an empty or invalid version.
func (s *packageService) InstallDirForVersion(pkgType PackageType, slug, version string) string {
	return s.installDir(pkgType, slug, version)
}

// --- Package CRUD ---

// ListPackages returns all registered packages.
func (s *packageService) ListPackages(ctx context.Context) ([]Package, error) {
	return s.repo.ListPackages(ctx)
}

// GetPackage returns a single package by ID.
func (s *packageService) GetPackage(ctx context.Context, id string) (*Package, error) {
	return s.repo.GetPackage(ctx, id)
}

// AddPackage registers a new GitHub repository as a package (admin action).
// Admin-created packages are auto-approved and immediately fetched.
func (s *packageService) AddPackage(ctx context.Context, input AddPackageInput) (*Package, error) {
	repoURL := strings.TrimSpace(input.RepoURL)
	if repoURL == "" {
		return nil, fmt.Errorf("repository URL is required")
	}

	// Validate URL against security policy.
	settings, _ := s.GetSecuritySettings(ctx)
	if err := ValidateRepoURL(repoURL, settings.RepoPolicy); err != nil {
		return nil, err
	}

	// Check for duplicates.
	existing, err := s.repo.FindByRepoURL(ctx, repoURL)
	if err != nil {
		return nil, fmt.Errorf("checking for duplicate: %w", err)
	}
	if existing != nil {
		return nil, fmt.Errorf("package already registered: %s", existing.Name)
	}

	pkgType := PackageType(input.Type)
	if pkgType == "" {
		pkgType = PackageTypeSystem
	}
	if pkgType == PackageTypeFoundryModule {
		if err := s.ensureSingleFoundryModule(ctx, ""); err != nil {
			return nil, err
		}
	}

	owner, repo, _ := parseRepo(repoURL)
	slug := repo
	name := input.Name
	if name == "" {
		name = repo
	}

	now := time.Now()
	pkg := &Package{
		ID:          generateUUID(),
		Type:        pkgType,
		Slug:        slug,
		Name:        name,
		RepoURL:     repoURL,
		Description: fmt.Sprintf("Package from %s/%s", owner, repo),
		// Auto-update is opt-in. The admin can switch this to nightly /
		// weekly / on-release in the package settings UI after install.
		// Defaulting to off prevents the server from making unattended
		// outbound fetches on a schedule.
		AutoUpdate:    UpdateOff,
		Status:        StatusApproved, // Admin-created = auto-approved.
		LastCheckedAt: &now,
	}

	if err := s.repo.CreatePackage(ctx, pkg); err != nil {
		return nil, fmt.Errorf("creating package record: %w", err)
	}

	// Fetch releases from GitHub and import versions.
	newVersions, err := s.fetchAndImportVersions(ctx, pkg)
	if err != nil {
		slog.Warn("failed to fetch initial releases",
			slog.String("package", pkg.Slug),
			slog.Any("error", err),
		)
		return pkg, nil
	}

	// Auto-install the latest stable version if available.
	if latest := latestStableVersion(newVersions); latest != nil {
		if err := s.InstallVersion(ctx, pkg.ID, latest.Version); err != nil {
			slog.Warn("failed to auto-install latest version",
				slog.String("package", pkg.Slug),
				slog.String("version", latest.Version),
				slog.Any("error", err),
			)
		}
	}

	return s.repo.GetPackage(ctx, pkg.ID)
}

// RemovePackage deletes a package and cleans up its installed files.
func (s *packageService) RemovePackage(ctx context.Context, id string) error {
	mu := s.lockForPackage(id)
	mu.Lock()
	defer mu.Unlock()

	pkg, err := s.repo.GetPackage(ctx, id)
	if err != nil {
		return fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return fmt.Errorf("package not found")
	}

	if err := s.repo.DeletePackage(ctx, id); err != nil {
		return fmt.Errorf("deleting package: %w", err)
	}

	// Every version goes, not only the installed one: a leftover version
	// folder would be served again, or handed to the next package that
	// takes this one's place. Every Foundry module entry shares one folder,
	// and a turned-down one owns nothing in it.
	root := s.packageRoot(pkg)
	sharedFolder := pkg.Type == PackageTypeFoundryModule && pkg.Status == StatusRejected
	if root != "" && !sharedFolder {
		if s.onSystemUnload != nil && pkg.Type != PackageTypeFoundryModule {
			s.onSystemUnload(root)
		}
		if err := os.RemoveAll(root); err != nil {
			slog.Warn("failed to remove package files",
				slog.String("package", pkg.Slug),
				slog.String("path", root),
				slog.Any("error", err),
			)
		}
	}
	if zips, _ := filepath.Glob(filepath.Join(s.downloadsDir(), pkg.Slug+"-*.zip")); len(zips) > 0 {
		for _, z := range zips {
			_ = os.Remove(z)
		}
	}

	slog.Info("package removed",
		slog.String("id", id),
		slog.String("slug", pkg.Slug),
	)

	return nil
}

// packageRoot is the folder holding every installed version of pkg, or ""
// when its slug can't name a single folder.
func (s *packageService) packageRoot(pkg *Package) string {
	if pkg.Type == PackageTypeFoundryModule {
		return filepath.Join(s.packagesDir(), string(PackageTypeFoundryModule))
	}
	if pkg.Slug == "" || !filepath.IsLocal(pkg.Slug) || strings.ContainsAny(pkg.Slug, `/\`) {
		return ""
	}
	return filepath.Join(s.packagesDir(), "systems", pkg.Slug)
}

// --- Version Management ---

// CheckForUpdates fetches new releases from GitHub for a single package.
func (s *packageService) CheckForUpdates(ctx context.Context, packageID string) ([]PackageVersion, error) {
	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return nil, fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return nil, fmt.Errorf("package not found")
	}

	return s.fetchAndImportVersions(ctx, pkg)
}

// CheckAllForUpdates fetches releases for all registered packages.
func (s *packageService) CheckAllForUpdates(ctx context.Context) error {
	packages, err := s.repo.ListPackages(ctx)
	if err != nil {
		return fmt.Errorf("listing packages: %w", err)
	}

	for i := range packages {
		if _, err := s.fetchAndImportVersions(ctx, &packages[i]); err != nil {
			slog.Warn("failed to check for updates",
				slog.String("package", packages[i].Slug),
				slog.Any("error", err),
			)
		}
	}
	return nil
}

// ListVersions returns all known versions for a package, newest first.
func (s *packageService) ListVersions(ctx context.Context, packageID string) ([]PackageVersion, error) {
	return s.repo.ListVersions(ctx, packageID)
}

// lockForPackage returns the per-package install mutex, creating it on
// first use. Shared by InstallVersion and PruneStaleVersions so a reclaim
// can never RemoveAll a version dir an install is mid-extract into (and
// vice-versa) for the same package. Different packages don't contend.
func (s *packageService) lockForPackage(packageID string) *sync.Mutex {
	lockAny, _ := s.installLocks.LoadOrStore(packageID, &sync.Mutex{})
	return lockAny.(*sync.Mutex)
}

// InstallVersion downloads and extracts a specific version of a package.
// It serializes per package (a double-click or the auto-update worker
// racing an admin would otherwise share destDir mid-extract) and is the
// single durable log point for install failures — the admin handler maps
// errors to a 400 toast which the global error handler does NOT log, so
// without this line a failed install leaves no server-side record.
func (s *packageService) InstallVersion(ctx context.Context, packageID, version string) error {
	mu := s.lockForPackage(packageID)
	mu.Lock()
	defer mu.Unlock()

	err := s.installVersion(ctx, packageID, version)
	if err != nil {
		slog.Error("package install failed",
			slog.String("package_id", packageID),
			slog.String("version", version),
			slog.Any("error", err),
		)
		// Durable failure record → /admin/packages badge + banner. Best
		// effort: a bookkeeping failure must not mask the install error.
		_ = s.repo.SetLastError(ctx, packageID, fmt.Sprintf("install %s failed: %v", version, err))
	}
	return err
}

// installVersion is the unsynchronized install pipeline body. Ordering
// contract (fail-loud): every validation and every post-install hook runs
// BEFORE the DB row update, so any failure leaves the catalog pointing at
// the old version with the old install dir intact — never a DB row that
// references a missing or unloadable directory.
func (s *packageService) installVersion(ctx context.Context, packageID, version string) error {
	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return fmt.Errorf("package not found")
	}

	ver, err := s.repo.GetVersion(ctx, packageID, version)
	if err != nil {
		return fmt.Errorf("fetching version: %w", err)
	}
	if ver == nil {
		return fmt.Errorf("version %s not found for package %s", version, pkg.Slug)
	}

	if ver.DownloadURL == "" {
		return fmt.Errorf("no download URL for version %s", version)
	}

	dlDir := s.downloadsDir()
	if err := os.MkdirAll(dlDir, 0o755); err != nil {
		return fmt.Errorf("creating downloads directory: %w", err)
	}

	destDir := s.installDir(pkg.Type, pkg.Slug, version)
	if destDir == "" {
		return apperror.NewValidation("invalid package version")
	}
	// Extract and validate in a scratch folder outside the scanned version
	// folders, and swap it in only once everything passed. Extracting onto
	// destDir would mutate, then on failure delete, a live install when the
	// same version is installed again (a re-install or an admin pin).
	stagingRoot := filepath.Join(s.packagesDir(), "staging")
	if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
		return fmt.Errorf("creating staging directory: %w", err)
	}
	stageDir, err := os.MkdirTemp(stagingRoot, "install-")
	if err != nil {
		return fmt.Errorf("creating staging directory: %w", err)
	}
	// MkdirTemp makes the folder 0700; it becomes the install folder, which
	// has always been 0755.
	if err := os.Chmod(stageDir, 0o755); err != nil {
		_ = os.RemoveAll(stageDir)
		return fmt.Errorf("creating staging directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	zipName := fmt.Sprintf("%s-%s.zip", pkg.Slug, version)
	// The slug comes from a repository address, so it must name one file in
	// the downloads folder and nothing above or beside it.
	if strings.ContainsAny(zipName, `/\`) || !filepath.IsLocal(zipName) {
		return apperror.NewValidation("package name can't be used as a file name")
	}
	zipPath := filepath.Join(dlDir, zipName)
	_, err = s.github.DownloadAsset(ctx, ver.DownloadURL, zipPath)
	if err != nil {
		return fmt.Errorf("downloading version %s: %w", version, err)
	}
	if err := s.checkVersionDigest(ctx, ver, zipPath); err != nil {
		_ = os.Remove(zipPath)
		return err
	}

	if err := extractZip(zipPath, stageDir); err != nil {
		return fmt.Errorf("extracting version %s: %w", version, err)
	}

	// Run content validation on extracted files.
	secSettings, _ := s.GetSecuritySettings(ctx)
	if err := ValidatePackageContents(stageDir, secSettings.ValidateManifest, secSettings.ScanContent, secSettings.MaxFileSize); err != nil {
		return fmt.Errorf("content validation failed for %s: %w", version, err)
	}

	if err := s.repo.MarkVersionDownloaded(ctx, ver.ID); err != nil {
		slog.Warn("failed to mark version as downloaded",
			slog.String("version_id", ver.ID),
			slog.Any("error", err),
		)
	}

	// foundry_vtt's PostInstallHook (registered in routes.go) performs the
	// module.json version rewrite for foundry-module typed installs; it
	// runs BEFORE the DB update below, so a failing hook leaves the
	// catalog pointing at the old (still-intact) install dir (see the
	// hook dispatch loop further down).
	//
	// For system packages, rewrite manifest.json version to match the
	// release tag: the manifest embedded in the GitHub release may have a
	// stale version. Fail loudly on rewrite errors — a served manifest.json
	// with a stale version misleads downstream tooling. Cleanup + retry on
	// failure.
	if pkg.Type == PackageTypeSystem {
		if err := rewriteSystemManifestVersion(stageDir, version); err != nil {
			return fmt.Errorf("rewriting system manifest.json version: %w", err)
		}

		// Full manifest validation — the SAME rules the system loader
		// enforces at boot (content caps, slugs, field types, renderer
		// bindings…), injected from the app layer. Without this, a
		// manifest the loader will reject installs "green" and then
		// fails at load. Runs
		// after the version rewrite so it validates exactly the bytes
		// that will be served.
		if s.manifestValidator != nil {
			if err := s.manifestValidator(filepath.Join(stageDir, "manifest.json")); err != nil {
				return fmt.Errorf("manifest validation failed for %s: %w", version, err)
			}
		}
		if err := s.checkSystemIDOwner(pkg, stageDir); err != nil {
			return err
		}
	}

	// Capture the previous installed version BEFORE updating the package
	// row, so the post-install hook receives both the new and the previous
	// version (foundry_vtt's auto-pin hook needs this to know which
	// version campaigns were effectively running). Empty string on
	// first-ever install — the hook treats that as "no auto-pin needed".
	previousVersion := pkg.InstalledVersion

	// Run any registered PostInstallHook whose PackageType matches —
	// BEFORE the DB row update. A hook failure removes destDir and aborts
	// with the catalog untouched, so a failing hook (e.g. foundry_vtt's
	// module.json rewrite) never leaves the DB pointing at a deleted
	// install dir. Order is registration order.
	for _, hook := range s.postInstallHooks {
		if hook.PackageType() != pkg.Type {
			continue
		}
		if err := hook.AfterInstall(ctx, pkg, version, previousVersion, stageDir); err != nil {
			return fmt.Errorf("post-install hook for %q: %w", pkg.Type, err)
		}
	}

	// Everything validated: swap the new folder in. The old folder is kept
	// aside until the catalog row is written so a failed update can restore it.
	rollback, commit, err := swapInstallDir(stageDir, destDir)
	if err != nil {
		return fmt.Errorf("installing version %s: %w", version, err)
	}

	now := time.Now()
	pkg.InstalledVersion = version
	pkg.InstallPath = destDir
	pkg.LastInstalledAt = &now
	if err := s.repo.SetInstalled(ctx, pkg.ID, version, destDir, now); err != nil {
		// Keep disk consistent with the DB: leaving the new dir behind
		// would make the next boot's highest-version scan serve a
		// version the catalog doesn't record.
		rollback()
		return fmt.Errorf("updating package record: %w", err)
	}
	commit()

	slog.Info("package version installed",
		slog.String("package", pkg.Slug),
		slog.String("version", version),
		slog.String("path", destDir),
	)

	// The replaced version's folder time becomes "unused since now", which
	// is what the unused-for-N-days rule measures (nothing else records when
	// a version stopped being the installed one). Best effort.
	if previousVersion != "" && previousVersion != version {
		now := time.Now()
		_ = os.Chtimes(s.installDir(pkg.Type, pkg.Slug, previousVersion), now, now)
	}

	for _, hook := range s.postInstallHooks {
		pc, ok := hook.(PostCommitHook)
		if !ok || hook.PackageType() != pkg.Type {
			continue
		}
		if err := pc.AfterCommit(ctx, pkg, version, previousVersion); err != nil {
			slog.Error("post-commit hook failed (install is done)",
				slog.String("package", pkg.Slug), slog.Any("error", err))
		}
	}

	// Notify system registry to rescan after a system package install,
	// passing the installed dir so the app layer can force-load it
	// (rollbacks must beat the rescan's highest-version policy).
	if pkg.Type != PackageTypeFoundryModule && s.onSystemInstall != nil {
		s.onSystemInstall(destDir)
	}

	// Success clears any prior failure record; the verifier below may
	// immediately re-set it if the loader did NOT pick up this install.
	_ = s.repo.SetLastError(ctx, pkg.ID, "")

	// Verify the loader is actually serving what we just installed —
	// "success" must mean serving, not just "DB row written". Verification
	// failure does not fail the install: the files and DB are consistent;
	// the mismatch is persisted for the admin badge/banner instead.
	if pkg.Type != PackageTypeFoundryModule && s.postInstallVerifier != nil {
		if verr := s.postInstallVerifier(destDir, version); verr != nil {
			msg := fmt.Sprintf("installed %s but it is not being served: %v", version, verr)
			slog.Error("post-install verification failed",
				slog.String("package", pkg.Slug),
				slog.String("version", version),
				slog.Any("error", verr),
			)
			_ = s.repo.SetLastError(ctx, pkg.ID, msg)
		}
	}

	return nil
}

// swapInstallDir moves stageDir to destDir. A folder already at destDir is set
// aside first. rollback puts things back as they were (the old folder
// restored, or none if there was none); commit discards the old folder. The
// aside folder is a sibling of stageDir so the renames stay on one filesystem.
func swapInstallDir(stageDir, destDir string) (rollback, commit func(), err error) {
	if err := os.MkdirAll(filepath.Dir(destDir), 0o755); err != nil {
		return nil, nil, err
	}
	aside := ""
	if _, err := os.Stat(destDir); err == nil {
		aside = stageDir + ".old"
		_ = os.RemoveAll(aside)
		if err := os.Rename(destDir, aside); err != nil {
			return nil, nil, err
		}
	}
	if err := os.Rename(stageDir, destDir); err != nil {
		if aside != "" {
			_ = os.Rename(aside, destDir)
		}
		return nil, nil, err
	}
	rollback = func() {
		_ = os.RemoveAll(destDir)
		if aside != "" {
			_ = os.Rename(aside, destDir)
		}
	}
	commit = func() {
		if aside != "" {
			_ = os.RemoveAll(aside)
		}
	}
	return rollback, commit, nil
}

// SetPinnedVersion pins a package to a specific version, preventing auto-updates.
func (s *packageService) SetPinnedVersion(ctx context.Context, packageID, version string) error {
	if !ValidVersionString(version) {
		return apperror.NewValidation("invalid package version")
	}

	// Same per-package lock as install and prune, so a clean-up that already
	// chose its deletions cannot race a pin on one of them.
	mu := s.lockForPackage(packageID)
	mu.Lock()
	defer mu.Unlock()

	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return fmt.Errorf("package not found")
	}

	ver, err := s.repo.GetVersion(ctx, packageID, version)
	if err != nil {
		return fmt.Errorf("fetching version: %w", err)
	}
	if ver == nil {
		return fmt.Errorf("version %s not found", version)
	}

	return s.repo.SetPinnedVersion(ctx, pkg.ID, version)
}

// ClearPinnedVersion removes the version pin, allowing auto-updates again.
func (s *packageService) ClearPinnedVersion(ctx context.Context, packageID string) error {
	mu := s.lockForPackage(packageID)
	mu.Lock()
	defer mu.Unlock()

	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return fmt.Errorf("package not found")
	}

	return s.repo.SetPinnedVersion(ctx, pkg.ID, "")
}

// SetAutoUpdate changes the auto-update policy for a package.
func (s *packageService) SetAutoUpdate(ctx context.Context, packageID string, policy UpdatePolicy) error {
	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return fmt.Errorf("package not found")
	}

	return s.repo.SetAutoUpdate(ctx, pkg.ID, policy)
}

// GetUsage returns which campaigns are using a given package. It looks up
// the package by ID, then queries campaign_addons for campaigns that have
// enabled an addon matching the package's addon slug.
//
// For system packages, the addon slug is the manifest ID (e.g., "drawsteel"),
// NOT the package slug (e.g., "Chronicle-Draw-Steel"). We read the manifest
// to resolve the correct addon slug. For Foundry module packages, the addon
// slug is always "sync-api" (the builtin sync API addon).
func (s *packageService) GetUsage(ctx context.Context, packageID string) ([]PackageUsage, error) {
	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return nil, fmt.Errorf("getting package for usage: %w", err)
	}
	if pkg == nil {
		return []PackageUsage{}, nil
	}

	addonSlug := resolveAddonSlug(pkg)
	return s.repo.GetUsageByCampaign(ctx, addonSlug)
}

// resolveAddonSlug maps a package to its corresponding addon slug in the
// campaign_addons table. Package slugs (e.g., "Chronicle-Draw-Steel") don't
// match addon slugs (e.g., "drawsteel"), so we resolve based on package type.
func resolveAddonSlug(pkg *Package) string {
	switch pkg.Type {
	case PackageTypeSystem:
		// System packages register addons using the manifest ID.
		if id := getManifestIDFromDir(pkg.InstallPath); id != "" {
			return id
		}
		return pkg.Slug
	case PackageTypeFoundryModule:
		// The Foundry sync module always corresponds to the "sync-api" addon.
		return "sync-api"
	default:
		return pkg.Slug
	}
}

// getManifestIDFromDir reads the "id" field from a system package's
// manifest.json. Returns empty string on any error (missing file, bad JSON).
func getManifestIDFromDir(installPath string) string {
	if installPath == "" {
		slog.Warn("getManifestIDFromDir: empty install path")
		return ""
	}
	manifestPath := filepath.Join(installPath, "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		slog.Warn("getManifestIDFromDir: cannot read manifest",
			slog.String("path", manifestPath),
			slog.Any("error", err),
		)
		return ""
	}
	var m struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		slog.Warn("getManifestIDFromDir: invalid manifest JSON",
			slog.String("path", manifestPath),
			slog.Any("error", err),
		)
		return ""
	}
	if m.ID == "" {
		slog.Warn("getManifestIDFromDir: manifest has no id field",
			slog.String("path", manifestPath),
		)
	}
	return m.ID
}

// --- Auto-Update Worker ---

// RunAutoUpdates checks all approved packages with auto-update enabled and
// installs new versions according to their update policy schedule.
// Skips packages that are not approved or are deprecated.
func (s *packageService) RunAutoUpdates(ctx context.Context) error {
	packages, err := s.repo.ListPackages(ctx)
	if err != nil {
		return fmt.Errorf("listing packages: %w", err)
	}

	now := time.Now()
	for i := range packages {
		pkg := &packages[i]

		// Only auto-update approved packages.
		if pkg.Status != StatusApproved {
			continue
		}

		if pkg.PinnedVersion != "" {
			continue
		}

		shouldCheck := false
		switch pkg.AutoUpdate {
		case UpdateNightly:
			shouldCheck = pkg.LastCheckedAt == nil || now.Sub(*pkg.LastCheckedAt) >= 24*time.Hour
		case UpdateWeekly:
			shouldCheck = pkg.LastCheckedAt == nil || now.Sub(*pkg.LastCheckedAt) >= 7*24*time.Hour
		case UpdateOnRelease:
			shouldCheck = pkg.LastCheckedAt == nil || now.Sub(*pkg.LastCheckedAt) >= 1*time.Hour
		case UpdateOff:
			continue
		}

		if !shouldCheck {
			continue
		}

		newVersions, err := s.fetchAndImportVersions(ctx, pkg)
		if err != nil {
			slog.Warn("auto-update check failed",
				slog.String("package", pkg.Slug),
				slog.Any("error", err),
				slog.Any("cause", errors.Unwrap(err)),
			)
			// GitHub being down is not the package's problem: keep the last
			// good result and try again next hour (last_checked_at is only
			// moved on success). Anything else is persisted so a
			// rate-limited / renamed / private repo shows up on
			// /admin/packages instead of only in the logs.
			if !isTemporaryGitHubError(err) {
				_ = s.repo.SetLastError(ctx, pkg.ID, updateCheckErrPrefix+err.Error())
			}
			continue
		}

		// Automatic updates only move forward: an admin's rollback, or an
		// older release published late, is never "updated" back over.
		if latest := latestStableVersion(newVersions); latest != nil {
			if pkg.InstalledVersion == "" || semver.Less(pkg.InstalledVersion, latest.Version) {
				if err := s.InstallVersion(ctx, pkg.ID, latest.Version); err != nil {
					slog.Warn("auto-update install failed",
						slog.String("package", pkg.Slug),
						slog.String("version", latest.Version),
						slog.Any("error", err),
					)
				} else {
					slog.Info("auto-updated package",
						slog.String("package", pkg.Slug),
						slog.String("from", pkg.InstalledVersion),
						slog.String("to", latest.Version),
					)
				}
			}
		}
	}
	return nil
}

// StartAutoUpdateWorker runs a background loop that checks for updates hourly.
func (s *packageService) StartAutoUpdateWorker(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	slog.Info("package auto-update worker started")

	for {
		select {
		case <-ctx.Done():
			slog.Info("package auto-update worker stopped")
			return
		case <-ticker.C:
			if err := s.RunAutoUpdates(ctx); err != nil {
				slog.Error("auto-update run failed", slog.Any("error", err))
			}
			// Clean-up runs after the update pass so a freshly replaced
			// version is already "previous" when the rule looks at it. A
			// failure here is logged and never stops the loop.
			if _, err := s.RunRetention(ctx); err != nil {
				slog.Warn("automatic old-version clean-up failed", slog.Any("error", err))
			}
		}
	}
}

// --- Submission/Approval Workflow ---

// SubmitPackage lets a campaign owner submit a repo URL for admin review.
// The submission always lands in the admin review queue as StatusPending,
// regardless of any settings. Install only happens after an admin explicitly
// approves the package via ReviewPackage. This prevents any non-admin user
// from triggering an outbound network fetch through this route.
//
// Submissions are also gated by OwnerUploadPolicy: when set to "disabled",
// this method refuses the submission outright before any DB write.
func (s *packageService) SubmitPackage(ctx context.Context, userID string, input SubmitPackageInput) (*Package, error) {
	repoURL := strings.TrimSpace(input.RepoURL)
	if repoURL == "" {
		return nil, fmt.Errorf("repository URL is required")
	}

	// Validate URL against security policy.
	secSettings, _ := s.GetSecuritySettings(ctx)
	if err := ValidateRepoURL(repoURL, secSettings.RepoPolicy); err != nil {
		return nil, err
	}

	// Honor the owner upload policy. "disabled" rejects the submission
	// before any DB write; the other values let it through to the admin
	// review queue.
	if secSettings.OwnerUploadPolicy == OwnerUploadDisabled {
		return nil, fmt.Errorf("owner submissions are disabled")
	}

	// Check for duplicates.
	existing, err := s.repo.FindByRepoURL(ctx, repoURL)
	if err != nil {
		return nil, fmt.Errorf("checking for duplicate: %w", err)
	}
	if existing != nil {
		return nil, fmt.Errorf("this repository has already been submitted: %s", existing.Name)
	}

	pkgType := PackageType(input.Type)
	if pkgType == "" {
		pkgType = PackageTypeSystem
	}
	if pkgType == PackageTypeFoundryModule {
		if err := s.ensureSingleFoundryModule(ctx, ""); err != nil {
			return nil, err
		}
	}

	// Try to parse owner/repo for GitHub URLs (non-GitHub URLs might not parse).
	owner, repo, _ := parseRepo(repoURL)
	slug := repo
	if slug == "" {
		// For non-GitHub URLs, derive slug from URL path.
		parts := strings.Split(strings.TrimSuffix(repoURL, "/"), "/")
		if len(parts) > 0 {
			slug = strings.TrimSuffix(parts[len(parts)-1], ".git")
		}
	}
	name := input.Name
	if name == "" {
		name = slug
	}

	now := time.Now()
	description := "Submitted by user"
	if owner != "" && repo != "" {
		description = fmt.Sprintf("Package from %s/%s", owner, repo)
	}

	pkg := &Package{
		ID:          generateUUID(),
		Type:        pkgType,
		Slug:        slug,
		Name:        name,
		RepoURL:     repoURL,
		Description: description,
		// Auto-update is opt-in (see AddPackage for rationale).
		AutoUpdate:    UpdateOff,
		SubmittedBy:   userID,
		Status:        StatusPending,
		LastCheckedAt: &now,
	}

	if err := s.repo.CreatePackage(ctx, pkg); err != nil {
		return nil, fmt.Errorf("creating package record: %w", err)
	}

	slog.Info("package submitted",
		slog.String("slug", pkg.Slug),
		slog.String("submitted_by", userID),
	)

	return s.repo.GetPackage(ctx, pkg.ID)
}

// ListMySubmissions returns packages submitted by the given user.
func (s *packageService) ListMySubmissions(ctx context.Context, userID string) ([]Package, error) {
	return s.repo.ListBySubmitter(ctx, userID)
}

// ListPendingSubmissions returns all packages awaiting admin approval.
func (s *packageService) ListPendingSubmissions(ctx context.Context) ([]Package, error) {
	return s.repo.ListByStatus(ctx, StatusPending)
}

// CountPendingSubmissions returns the number of packages awaiting approval.
func (s *packageService) CountPendingSubmissions(ctx context.Context) (int, error) {
	return s.repo.CountPendingSubmissions(ctx)
}

// CountUpdatesReady counts with the same rule as the page's pills, so the
// site check-up and the Updates tab never disagree.
func (s *packageService) CountUpdatesReady(ctx context.Context) (int, error) {
	pkgs, err := s.repo.ListPackages(ctx)
	if err != nil {
		return 0, fmt.Errorf("listing packages: %w", err)
	}
	n := 0
	for _, pkg := range pkgs {
		if pkg.InstalledVersion == "" {
			continue
		}
		versions, err := s.repo.ListVersions(ctx, pkg.ID)
		if err != nil {
			return 0, fmt.Errorf("listing versions of %s: %w", pkg.Slug, err)
		}
		if derivePackageStatus(pkg, newerVersion(pkg, versions)) == statusUpdateReady {
			n++
		}
	}
	return n, nil
}

// ReviewPackage approves or rejects a pending package submission.
func (s *packageService) ReviewPackage(ctx context.Context, packageID, adminUserID string, input ReviewPackageInput) error {
	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return fmt.Errorf("package not found")
	}
	if pkg.Status != StatusPending {
		return fmt.Errorf("package is not pending review (current status: %s)", pkg.Status)
	}

	switch input.Action {
	case "approve":
		// Re-validate the URL before approving (could have been tampered).
		secSettings, _ := s.GetSecuritySettings(ctx)
		if err := ValidateRepoURL(pkg.RepoURL, secSettings.RepoPolicy); err != nil {
			return fmt.Errorf("URL no longer passes validation: %w", err)
		}

		if pkg.Type == PackageTypeFoundryModule {
			if err := s.ensureSingleFoundryModule(ctx, pkg.ID); err != nil {
				return err
			}
		}
		if err := s.repo.UpdateStatus(ctx, packageID, StatusApproved, adminUserID, input.Note); err != nil {
			return fmt.Errorf("approving package: %w", err)
		}

		slog.Info("package approved",
			slog.String("package", pkg.Slug),
			slog.String("approved_by", adminUserID),
		)

		// Fetch versions and install in background.
		s.fetchAndInstallLatest(ctx, pkg)

	case "reject":
		if err := s.repo.UpdateStatus(ctx, packageID, StatusRejected, adminUserID, input.Note); err != nil {
			return fmt.Errorf("rejecting package: %w", err)
		}

		slog.Info("package rejected",
			slog.String("package", pkg.Slug),
			slog.String("rejected_by", adminUserID),
			slog.String("reason", input.Note),
		)

	default:
		return fmt.Errorf("invalid review action: %s (expected 'approve' or 'reject')", input.Action)
	}

	return nil
}

// --- Lifecycle Management ---

// DeprecatePackage marks a package as nearing end-of-life.
func (s *packageService) DeprecatePackage(ctx context.Context, packageID, msg string) error {
	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return fmt.Errorf("package not found")
	}

	if err := s.repo.SetDeprecated(ctx, packageID, msg); err != nil {
		return fmt.Errorf("deprecating package: %w", err)
	}

	slog.Info("package deprecated",
		slog.String("package", pkg.Slug),
		slog.String("message", msg),
	)
	return nil
}

// ArchivePackage hides a package from active listings and stops serving it;
// only approved packages are served.
func (s *packageService) ArchivePackage(ctx context.Context, packageID string) error {
	mu := s.lockForPackage(packageID)
	mu.Lock()
	defer mu.Unlock()
	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return apperror.NewNotFound("package not found")
	}
	if err := s.repo.UpdateStatus(ctx, packageID, StatusArchived, "", ""); err != nil {
		return err
	}
	if root := s.packageRoot(pkg); root != "" && pkg.Type != PackageTypeFoundryModule && s.onSystemUnload != nil {
		s.onSystemUnload(root)
	}
	return nil
}

// UnarchivePackage restores an archived package to approved status and
// serves its installed version again.
func (s *packageService) UnarchivePackage(ctx context.Context, packageID string) error {
	mu := s.lockForPackage(packageID)
	mu.Lock()
	defer mu.Unlock()
	pkg, err := s.repo.GetPackage(ctx, packageID)
	if err != nil {
		return fmt.Errorf("fetching package: %w", err)
	}
	if pkg == nil {
		return apperror.NewNotFound("package not found")
	}
	if err := s.repo.UpdateStatus(ctx, packageID, StatusApproved, "", ""); err != nil {
		return err
	}
	if pkg.Type != PackageTypeFoundryModule && pkg.InstallPath != "" && s.onSystemInstall != nil {
		s.onSystemInstall(pkg.InstallPath)
	}
	return nil
}

// UpdateRepoURL changes a package's repository URL (admin only).
func (s *packageService) UpdateRepoURL(ctx context.Context, packageID, newURL string) error {
	newURL = strings.TrimSpace(newURL)

	secSettings, _ := s.GetSecuritySettings(ctx)
	if err := ValidateRepoURL(newURL, secSettings.RepoPolicy); err != nil {
		return err
	}

	return s.repo.UpdateRepoURL(ctx, packageID, newURL)
}

// --- Settings ---

// GetSecuritySettings returns the current package security configuration.
// Returns safe defaults if settings are not configured or the reader is nil.
func (s *packageService) GetSecuritySettings(ctx context.Context) (*PackageSecuritySettings, error) {
	defaults := &PackageSecuritySettings{
		RepoPolicy:        RepoPolicyGitHubOnly,
		RequireApproval:   true,
		MaxFileSize:       defaultMaxFileSize,
		ValidateManifest:  true,
		ScanContent:       true,
		OwnerUploadPolicy: OwnerUploadAutoApprove,
	}

	if s.settings == nil {
		return defaults, nil
	}

	if v, err := s.settings.Get(ctx, "packages.repo_policy"); err == nil {
		defaults.RepoPolicy = v
	}
	if v, err := s.settings.Get(ctx, "packages.require_approval"); err == nil {
		defaults.RequireApproval = v != "false"
	}
	if v, err := s.settings.Get(ctx, "packages.max_file_size"); err == nil {
		if n, parseErr := strconv.ParseInt(v, 10, 64); parseErr == nil && n > 0 {
			defaults.MaxFileSize = n
		}
	}
	if v, err := s.settings.Get(ctx, "packages.validate_manifest"); err == nil {
		defaults.ValidateManifest = v != "false"
	}
	if v, err := s.settings.Get(ctx, "packages.scan_content"); err == nil {
		defaults.ScanContent = v != "false"
	}
	if v, err := s.settings.Get(ctx, "packages.owner_upload_policy"); err == nil {
		defaults.OwnerUploadPolicy = v
	}

	return defaults, nil
}

// SaveSecuritySettings persists the security settings to the site_settings table.
func (s *packageService) SaveSecuritySettings(ctx context.Context, settings *PackageSecuritySettings) error {
	if s.settingsWriter == nil {
		return fmt.Errorf("settings writer not configured")
	}

	pairs := map[string]string{
		"packages.repo_policy":         settings.RepoPolicy,
		"packages.require_approval":    fmt.Sprintf("%t", settings.RequireApproval),
		"packages.max_file_size":       strconv.FormatInt(settings.MaxFileSize, 10),
		"packages.validate_manifest":   fmt.Sprintf("%t", settings.ValidateManifest),
		"packages.scan_content":        fmt.Sprintf("%t", settings.ScanContent),
		"packages.owner_upload_policy": settings.OwnerUploadPolicy,
	}

	for key, value := range pairs {
		if err := s.settingsWriter.Set(ctx, key, value); err != nil {
			return fmt.Errorf("saving %s: %w", key, err)
		}
	}

	return nil
}

// dirSize calculates the total size of all files in a directory tree.
func dirSize(path string) int64 {
	var total int64
	_ = filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}

// --- Internal Helpers ---

// fetchAndInstallLatest fetches releases and installs the latest version.
// Logs warnings on failure but does not return errors (fire-and-forget).
func (s *packageService) fetchAndInstallLatest(ctx context.Context, pkg *Package) {
	newVersions, err := s.fetchAndImportVersions(ctx, pkg)
	if err != nil {
		slog.Warn("failed to fetch releases after approval",
			slog.String("package", pkg.Slug),
			slog.Any("error", err),
		)
		return
	}

	if latest := latestStableVersion(newVersions); latest != nil {
		if err := s.InstallVersion(ctx, pkg.ID, latest.Version); err != nil {
			slog.Warn("failed to auto-install latest version",
				slog.String("package", pkg.Slug),
				slog.String("version", latest.Version),
				slog.Any("error", err),
			)
		}
	}
}

// updateCheckErrPrefix starts every persisted update-check failure, so a
// later working check knows which banner is its own to clear.
const updateCheckErrPrefix = "update check failed: "

// fetchAndImportVersions fetches releases from GitHub and upserts them into
// the database. Returns all versions sorted by published_at descending.
func (s *packageService) fetchAndImportVersions(ctx context.Context, pkg *Package) ([]PackageVersion, error) {
	releases, err := s.github.ListReleases(ctx, pkg.RepoURL)
	if err != nil {
		return nil, err
	}
	// A check that works clears a failed check's banner. Install and
	// serving failures are left for a working install to clear.
	if strings.HasPrefix(pkg.LastError, updateCheckErrPrefix) {
		_ = s.repo.SetLastError(ctx, pkg.ID, "")
		pkg.LastError = ""
	}

	var versions []PackageVersion
	rp := repoPath(pkg.RepoURL)
	for _, rel := range releases {
		downloadURL, fileSize := pickDownloadAsset(rel.Assets)

		// Fall back to GitHub's auto-generated source zipball when the
		// release has no uploaded assets (common for pre-releases).
		if downloadURL == "" && rp != "" {
			downloadURL = fmt.Sprintf("https://api.github.com/repos/%s/zipball/%s", rp, rel.TagName)
		}

		v := PackageVersion{
			ID:           generateUUID(),
			PackageID:    pkg.ID,
			Version:      normalizeVersion(rel.TagName),
			TagName:      rel.TagName,
			ReleaseURL:   fmt.Sprintf("https://github.com/%s/releases/tag/%s", rp, rel.TagName),
			DownloadURL:  downloadURL,
			ReleaseNotes: rel.Body,
			Prerelease:   rel.Prerelease,
			PublishedAt:  rel.PublishedAt,
			FileSize:     fileSize,
		}

		if err := s.repo.UpsertVersion(ctx, &v); err != nil {
			slog.Warn("failed to upsert version",
				slog.String("package", pkg.Slug),
				slog.String("version", v.Version),
				slog.Any("error", err),
			)
			continue
		}
		versions = append(versions, v)
	}

	now := time.Now()
	pkg.LastCheckedAt = &now
	if err := s.repo.SetLastChecked(ctx, pkg.ID, now); err != nil {
		slog.Warn("failed to update last_checked_at",
			slog.String("package", pkg.Slug),
			slog.Any("error", err),
		)
	}

	return versions, nil
}

// pickDownloadAsset selects the best download URL from a release's assets.
func pickDownloadAsset(assets []GitHubAsset) (url string, size int64) {
	for _, a := range assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".zip") {
			return a.BrowserDownloadURL, a.Size
		}
	}
	if len(assets) > 0 {
		return assets[0].BrowserDownloadURL, assets[0].Size
	}
	return "", 0
}

// latestStableVersion returns the highest non-prerelease version in the list,
// or the highest pre-release when there is nothing else. It goes by version
// number, never by the order GitHub lists releases in: a maintenance release
// cut after a newer one (1.9.5 after 2.0.0) is not the latest.
func latestStableVersion(versions []PackageVersion) *PackageVersion {
	var best *PackageVersion
	for i := range versions {
		v := &versions[i]
		switch {
		case best == nil:
			best = v
		case best.Prerelease && !v.Prerelease:
			best = v
		case best.Prerelease == v.Prerelease && semver.Less(best.Version, v.Version):
			best = v
		}
	}
	return best
}

// normalizeVersion strips a leading "v" from tag names.
func normalizeVersion(tag string) string {
	return strings.TrimPrefix(tag, "v")
}

// repoPath extracts "owner/repo" from a GitHub URL.
func repoPath(repoURL string) string {
	owner, repo, err := parseRepo(repoURL)
	if err != nil {
		return ""
	}
	return owner + "/" + repo
}

// checkVersionDigest binds a version to the bytes of its first download.
// GitHub release assets and tags can be replaced after the fact; without this
// a reinstall or a campaign moving to an old version could get different code
// under the same version number.
func (s *packageService) checkVersionDigest(ctx context.Context, ver *PackageVersion, zipPath string) error {
	f, err := os.Open(zipPath)
	if err != nil {
		return fmt.Errorf("reading download: %w", err)
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	_ = f.Close()
	if err != nil {
		return fmt.Errorf("reading download: %w", err)
	}
	digest := hex.EncodeToString(h.Sum(nil))
	stored, err := s.repo.RecordVersionDigest(ctx, ver.ID, digest)
	if err != nil {
		return err
	}
	if stored != digest {
		return apperror.NewConflict(fmt.Sprintf(
			"version %s on GitHub is no longer the file first downloaded for it (it was replaced upstream); refusing to install it", ver.Version))
	}
	return nil
}

// checkSystemIDOwner refuses a system package whose manifest id is already
// served from another package's folder: the loader keys systems by id, so
// installing it would replace that package's system for every campaign.
func (s *packageService) checkSystemIDOwner(pkg *Package, stageDir string) error {
	if s.systemDirFn == nil {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(stageDir, "manifest.json"))
	if err != nil {
		return fmt.Errorf("read manifest.json: %w", err)
	}
	var m struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("parse manifest.json: %w", err)
	}
	served := s.systemDirFn(m.ID)
	if served == "" {
		return nil
	}
	root := s.packageRoot(pkg)
	served = filepath.Clean(served)
	if root != "" && strings.HasPrefix(served, root+string(filepath.Separator)) {
		return nil
	}
	return apperror.NewConflict(fmt.Sprintf("game system %q is already provided by another package", m.ID))
}

// ensureSingleFoundryModule refuses a second Foundry module package. Every
// version of the module shares one folder and the Foundry integration serves
// whichever such package it finds first, so a second one would replace the
// module for every campaign. exceptID is the package being approved.
func (s *packageService) ensureSingleFoundryModule(ctx context.Context, exceptID string) error {
	all, err := s.repo.ListPackages(ctx)
	if err != nil {
		return fmt.Errorf("listing packages: %w", err)
	}
	for _, p := range all {
		if p.Type == PackageTypeFoundryModule && p.ID != exceptID && p.Status != StatusRejected {
			return apperror.NewConflict(fmt.Sprintf("a Foundry module package is already registered: %s", p.Name))
		}
	}
	return nil
}

// rewriteSystemManifestVersion updates the "version" field in a system
// package's manifest.json to match the installed version tag. Same purpose
// as rewriteModuleJSONVersion but for system packages: the GitHub release
// tag is the source of truth, not the version embedded in the manifest.
func rewriteSystemManifestVersion(dir, version string) error {
	manifestPath := filepath.Join(dir, "manifest.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return fmt.Errorf("read manifest.json: %w", err)
	}

	var manifest map[string]any
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("parse manifest.json: %w", err)
	}

	manifest["version"] = version

	out, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest.json: %w", err)
	}
	out = append(out, '\n')

	if err := os.WriteFile(manifestPath, out, 0644); err != nil {
		return fmt.Errorf("write manifest.json: %w", err)
	}
	return nil
}

// Bounds on one package release. A system pack or the Foundry module is a few
// megabytes; these leave room to grow while stopping a release, or a zip bomb
// inside one, from filling the server's disk.
const (
	maxPackageEntries        = 5000
	maxPackageExtractedBytes = 200 << 20
)

// extractZip extracts a ZIP file to a destination directory.
// If the zip contains a single top-level directory (common for GitHub source
// archives), the contents are "unwrapped" so files land directly in destDir.
// It stops past maxPackageEntries entries or maxPackageExtractedBytes written,
// counting the bytes actually inflated rather than what the zip declares.
func extractZip(zipPath, destDir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("opening zip: %w", err)
	}
	defer func() { _ = zr.Close() }()
	if len(zr.File) > maxPackageEntries {
		return fmt.Errorf("the release holds more than %d files", maxPackageEntries)
	}
	budget := int64(maxPackageExtractedBytes)

	// Detect single top-level directory wrapper (e.g. "owner-repo-hash/").
	prefix := detectSingleRootDir(zr.File)

	for _, zf := range zr.File {
		name := zf.Name
		if strings.Contains(name, "..") {
			return fmt.Errorf("invalid path in zip: %s", name)
		}

		// Strip the wrapper directory prefix when present.
		if prefix != "" {
			name = strings.TrimPrefix(name, prefix)
			if name == "" {
				continue // skip the wrapper directory entry itself
			}
		}

		destPath := filepath.Join(destDir, name)

		// Canonicalize and verify the path is still under destDir to prevent
		// path traversal attacks (e.g., symlink tricks that bypass ".." checks).
		cleanDest := filepath.Clean(destPath)
		cleanBase := filepath.Clean(destDir) + string(os.PathSeparator)
		if !strings.HasPrefix(cleanDest, cleanBase) && cleanDest != filepath.Clean(destDir) {
			return fmt.Errorf("path traversal detected in zip: %s", name)
		}

		if zf.FileInfo().IsDir() {
			if err := os.MkdirAll(destPath, 0o755); err != nil {
				return fmt.Errorf("creating directory %s: %w", destPath, err)
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			return fmt.Errorf("creating parent dir: %w", err)
		}

		n, err := extractSingleFile(zf, destPath, budget)
		if err != nil {
			return err
		}
		budget -= n
	}
	return nil
}

// detectSingleRootDir checks whether all entries in the zip share a single
// top-level directory prefix (e.g. "owner-repo-abc123/"). Returns the prefix
// to strip, or "" if the zip has files at its root.
func detectSingleRootDir(files []*zip.File) string {
	if len(files) == 0 {
		return ""
	}

	var prefix string
	for _, f := range files {
		parts := strings.SplitN(f.Name, "/", 2)
		if len(parts) < 2 {
			// File at root level — no wrapper.
			return ""
		}
		dir := parts[0] + "/"
		if prefix == "" {
			prefix = dir
		} else if dir != prefix {
			return ""
		}
	}
	return prefix
}

// extractSingleFile extracts one file from the ZIP archive to disk, writing
// at most budget bytes, and returns how many it wrote.
func extractSingleFile(zf *zip.File, destPath string, budget int64) (int64, error) {
	if zf.UncompressedSize64 > uint64(budget) {
		return 0, fmt.Errorf("the release is larger than %d MB unpacked", maxPackageExtractedBytes>>20)
	}
	rc, err := zf.Open()
	if err != nil {
		return 0, fmt.Errorf("opening %s in zip: %w", zf.Name, err)
	}
	defer func() { _ = rc.Close() }()

	out, err := os.Create(destPath)
	if err != nil {
		return 0, fmt.Errorf("creating %s: %w", destPath, err)
	}
	defer out.Close()

	n, err := io.Copy(out, io.LimitReader(rc, budget+1))
	if err != nil {
		return n, fmt.Errorf("writing %s: %w", destPath, err)
	}
	if n > budget {
		return n, fmt.Errorf("the release is larger than %d MB unpacked", maxPackageExtractedBytes>>20)
	}
	return n, nil
}
