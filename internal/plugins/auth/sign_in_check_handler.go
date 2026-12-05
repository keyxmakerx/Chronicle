package auth

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
)

// signInCheckPath is the review page for held sign-ins. RequireAuth lets it
// (and its Keep/Remove posts) through while a hold stands, and sends every
// other page here.
const signInCheckPath = "/account/sign-in/check"

// signInCheckHref is the page's address, carrying where the person was going.
func signInCheckHref(redirect string) string {
	if redirect = sanitizeRedirect(redirect); redirect != "" {
		return signInCheckPath + "?redirect=" + url.QueryEscape(redirect)
	}
	return signInCheckPath
}

// afterSignIn is where a fresh password sign-in goes: the review page when
// anything is held, otherwise the destination.
func (h *Handler) afterSignIn(c *echo.Context, userID, redirectTo, redirect string) string {
	if h.service.HasHeldSignIns(c.Request().Context(), userID) {
		return signInCheckHref(redirect)
	}
	return redirectTo
}

// SignInCheckPage lists the held sign-ins (GET /account/sign-in/check). With
// nothing left to decide it sends the person on.
func (h *Handler) SignInCheckPage(c *echo.Context) error {
	redirect := sanitizeRedirect(c.QueryParam("redirect"))
	held, err := h.service.HeldSignIns(c.Request().Context(), GetUserID(c))
	if err != nil {
		return err
	}
	if len(held) == 0 {
		dest := "/dashboard"
		if redirect != "" {
			dest = redirect
		}
		return c.Redirect(http.StatusSeeOther, dest)
	}
	return middleware.Render(c, http.StatusOK, SignInCheckPage(middleware.GetCSRFToken(c), redirect, held))
}

// KeepSignInAPI clears the hold on one sign-in (POST /account/sign-in/check/keep).
func (h *Handler) KeepSignInAPI(c *echo.Context) error {
	return h.decideSignIn(c, "sign_in.kept", h.service.KeepSignIn)
}

// RemoveSignInAPI unlinks one held sign-in (POST /account/sign-in/check/remove).
func (h *Handler) RemoveSignInAPI(c *echo.Context) error {
	return h.decideSignIn(c, "sign_in.removed", h.service.RemoveSignIn)
}

// decideSignIn runs one Keep or Remove and returns to the page, which then
// shows what is left or moves on.
func (h *Handler) decideSignIn(c *echo.Context, event string, act func(ctx context.Context, userID string, id int64) error) error {
	userID := GetUserID(c)
	id, err := strconv.ParseInt(c.FormValue("id"), 10, 64)
	if err != nil {
		return apperror.NewBadRequest("unknown sign-in")
	}
	if err := act(c.Request().Context(), userID, id); err != nil {
		return err
	}
	h.logSecurityEvent(c.Request().Context(), event, userID, userID, c.RealIP(), c.Request().UserAgent(), nil)
	return c.Redirect(http.StatusSeeOther, signInCheckHref(c.FormValue("redirect")))
}
