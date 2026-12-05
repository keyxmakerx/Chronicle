package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// A password reset or "sign out everywhere" means someone may have had access
// to the account, and a linked provider sign-in would let them straight back
// in. So those links are put on hold, not removed: the owner keeps the ones
// that are theirs and removes the rest the next time they sign in with their
// password. Nothing is lost by a hold; it only asks.

// HeldSignIn is one link on hold, as the review page lists it.
type HeldSignIn struct {
	ID           int64
	ProviderName string
	Email        string
	LinkedAt     time.Time
}

// SignOutEverywhere ends every session and connected app for the person and
// puts their provider sign-ins on hold, so a sign-out really does shut the
// door on whoever else was in.
func (s *authService) SignOutEverywhere(ctx context.Context, userID string) (int, error) {
	// Hold first: if ending sessions fails halfway the links are already safe.
	s.protectSignIns(ctx, userID)
	return s.DestroyAllUserSessions(ctx, userID)
}

// protectSignIns applies the hold after a reset or sign-out-everywhere. It
// never fails the caller: the password change or sign-out it follows has
// already happened and must not be undone by a problem here.
//
// With password sign-in hidden for non-admins the person could never reach the
// review page, so a hold would only lock them out. In that mode nothing is
// held; the owner is emailed the list instead, to raise with the admin.
// Someone with no password of their own is never held either, since their
// provider is their only way in.
func (s *authService) protectSignIns(ctx context.Context, userID string) {
	if s.oidc == nil {
		return
	}
	row, err := s.oidc.store.GetOIDCSettings(ctx)
	if err != nil {
		slog.Warn("reading sign-in provider to protect links", slog.Any("error", err))
		return
	}
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		slog.Warn("finding user to protect links", slog.String("user_id", userID), slog.Any("error", err))
		return
	}
	if row.HidePassword {
		s.mailLinkedSignIns(ctx, user, row)
		return
	}
	if !hasUsablePassword(user) {
		return
	}
	n, err := s.oidc.store.HoldIdentities(ctx, userID)
	if err != nil {
		slog.Error("holding linked sign-ins", slog.String("user_id", userID), slog.Any("error", err))
		return
	}
	if n > 0 {
		slog.Info("linked sign-ins put on hold", slog.String("user_id", userID), slog.Int("count", n))
	}
}

// mailLinkedSignIns tells the owner which sign-ins are linked to the account.
func (s *authService) mailLinkedSignIns(ctx context.Context, user *User, row oidcSettingsRow) {
	if s.mail == nil || !s.mail.IsConfigured(ctx) {
		return
	}
	all, err := s.oidc.store.ListIdentities(ctx, user.ID)
	if err != nil {
		slog.Warn("listing linked sign-ins to email", slog.String("user_id", user.ID), slog.Any("error", err))
		return
	}
	if len(all) == 0 {
		return
	}
	site := s.siteName(ctx)
	var b strings.Builder
	fmt.Fprintf(&b, "Your %s account's sessions were just ended. These sign-in methods are linked to it:\n\n", site)
	for _, id := range all {
		fmt.Fprintf(&b, "- %s", providerLabel(row, id.Issuer))
		if id.Email != "" {
			fmt.Fprintf(&b, " (linked with %s)", id.Email)
		}
		fmt.Fprintf(&b, ", linked %s\n", id.CreatedAt.UTC().Format("2 Jan 2006"))
	}
	b.WriteString("\nIf one of these isn't yours, ask your site admin to remove it.")
	if err := s.mail.SendMail(ctx, []string{user.Email}, "Sign-in methods linked to your account — "+site, b.String()); err != nil {
		slog.Warn("failed to send linked sign-ins email", slog.Any("error", err))
	}
}

// providerLabel names a link's provider: the button name for the current
// provider, otherwise the issuer's host, which is all that was stored.
func providerLabel(row oidcSettingsRow, issuer string) string {
	if issuer == row.Issuer && row.ButtonName != "" {
		return row.ButtonName
	}
	if u, err := url.Parse(issuer); err == nil && u.Host != "" {
		return u.Host
	}
	return issuer
}

// HeldSignIns lists the person's links on hold, oldest first.
func (s *authService) HeldSignIns(ctx context.Context, userID string) ([]HeldSignIn, error) {
	if s.oidc == nil {
		return nil, nil
	}
	row, err := s.oidc.store.GetOIDCSettings(ctx)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	all, err := s.oidc.store.ListIdentities(ctx, userID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	var out []HeldSignIn
	for _, id := range all {
		if id.HeldAt == nil {
			continue
		}
		out = append(out, HeldSignIn{ID: id.ID, ProviderName: providerLabel(row, id.Issuer), Email: id.Email, LinkedAt: id.CreatedAt})
	}
	return out, nil
}

// HasHeldSignIns reports whether anything is awaiting review. It fails open
// on a read error: the hold itself still refuses provider sign-in, and a
// database hiccup must not lock every signed-in person out of the site.
func (s *authService) HasHeldSignIns(ctx context.Context, userID string) bool {
	held, err := s.HeldSignIns(ctx, userID)
	if err != nil {
		slog.Warn("checking held sign-ins", slog.String("user_id", userID), slog.Any("error", err))
		return false
	}
	return len(held) > 0
}

// KeepSignIn clears the hold on one of the person's own links.
func (s *authService) KeepSignIn(ctx context.Context, userID string, id int64) error {
	if s.oidc == nil {
		return apperror.NewNotFound("sign-in not found")
	}
	return s.oidc.store.KeepIdentity(ctx, userID, id)
}

// RemoveSignIn unlinks one of the person's own links. Like UnlinkOIDC it
// needs a password of their own to fall back on.
func (s *authService) RemoveSignIn(ctx context.Context, userID string, id int64) error {
	if s.oidc == nil {
		return apperror.NewNotFound("sign-in not found")
	}
	user, err := s.repo.FindByID(ctx, userID)
	if err != nil {
		return err
	}
	if !hasUsablePassword(user) {
		return apperror.NewBadRequest("set a password first, so you can still sign in")
	}
	return s.oidc.store.RemoveIdentity(ctx, userID, id)
}
