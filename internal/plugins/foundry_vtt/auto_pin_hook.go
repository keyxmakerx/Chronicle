package foundry_vtt

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/packages"
)

// AutoPinHook implements packages.PostInstallHook, pinning DB state
// (auto-tracking campaigns) alongside the separate on-disk
// version-rewrite hook. The two hooks are independent; either
// failing fails the install. Running order is registration order
// (internal/app/routes.go).
type AutoPinHook struct {
	svc Service
}

// NewAutoPinHook constructs the hook, taking the service that holds
// the repo, settings and events dependencies for AutoPinOnInstall.
func NewAutoPinHook(svc Service) *AutoPinHook {
	return &AutoPinHook{svc: svc}
}

// PackageType identifies which package type this hook fires on.
func (h *AutoPinHook) PackageType() packages.PackageType {
	return packages.PackageTypeFoundryModule
}

// AfterInstall runs AutoPinOnInstall: each campaign with no pin and the
// "preserve" pin mode is pinned to previousVersion, so it stays on the
// version it was running. The admin sees the spread in the "Campaigns
// Using" card and can move campaigns from there.
//
// Errors fail the install loudly: a post-install failure leaves the
// catalog state pristine (destDir cleaned by packages.InstallVersion)
// rather than producing a half-applied state.
//
// actor* are recorded in security_events for the audit trail but are
// currently always empty strings — the admin handler that triggers
// the install doesn't thread actor info through to the hook context.
func (h *AutoPinHook) AfterInstall(ctx context.Context, pkg *packages.Package, version, previousVersion, destDir string) error {
	_ = pkg     // not needed; service infers the foundry-module package itself
	_ = destDir // on-disk path is the PostInstallHook's domain
	_, err := h.svc.AutoPinOnInstall(ctx, previousVersion, version, "", "", "")
	return err
}
