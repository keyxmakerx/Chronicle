package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
)

// holdRig is an OIDC rig with one provider link for "mara" and a reset token.
type holdRig struct {
	*oidcRig
	key string
}

func newHoldRig(t *testing.T) *holdRig {
	t.Helper()
	r := newOIDCRig(t)
	r.repo.findResetTokenFn = func(context.Context, string) (string, string, time.Time, *time.Time, error) {
		return "mara", "mara@example.com", time.Now().Add(time.Hour), nil, nil
	}
	issuer := r.store.row.Issuer
	if err := r.store.LinkIdentity(context.Background(), "mara", issuer, "sub-1", "mara@example.com"); err != nil {
		t.Fatal(err)
	}
	return &holdRig{oidcRig: r, key: issuer + "|sub-1"}
}

func (r *holdRig) providerSignIn(t *testing.T) error {
	t.Helper()
	r.op.claims = map[string]any{"sub": "sub-1", "email": "mara@example.com", "email_verified": true}
	_, err := r.roundTrip(t, OIDCModeLogin, "", "", "good-code")
	return err
}

func TestSignInsHeldAfterPasswordEvents(t *testing.T) {
	tests := []struct {
		name         string
		hidePassword bool
		act          func(t *testing.T, r *holdRig)
		wantHeld     bool
		wantMail     bool
	}{
		{"reset holds links", false, func(t *testing.T, r *holdRig) {
			if err := r.svc.ResetPassword(context.Background(), "tok", "a-new-password"); err != nil {
				t.Fatal(err)
			}
		}, true, false},
		{"sign out everywhere holds links", false, func(t *testing.T, r *holdRig) {
			if _, err := r.svc.SignOutEverywhere(context.Background(), "mara"); err != nil {
				t.Fatal(err)
			}
		}, true, false},
		{"reset with password sign-in hidden mails instead", true, func(t *testing.T, r *holdRig) {
			if err := r.svc.ResetPassword(context.Background(), "tok", "a-new-password"); err != nil {
				t.Fatal(err)
			}
		}, false, true},
		{"sign out everywhere with password sign-in hidden mails instead", true, func(t *testing.T, r *holdRig) {
			if _, err := r.svc.SignOutEverywhere(context.Background(), "mara"); err != nil {
				t.Fatal(err)
			}
		}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newHoldRig(t)
			r.store.row.HidePassword = tt.hidePassword
			r.svc.regPolicy = fakeRegPolicy{mode: "invite"}
			tt.act(t, r)
			if got := r.store.held[r.key]; got != tt.wantHeld {
				t.Fatalf("held = %v, want %v", got, tt.wantHeld)
			}
			if tt.wantMail {
				if r.mail.sendCount != 1 || !strings.Contains(r.mail.lastBody, "Authentik") ||
					!strings.Contains(r.mail.lastBody, "mara@example.com") || !strings.Contains(r.mail.lastBody, "ask your site admin") {
					t.Fatalf("mail = %d %q", r.mail.sendCount, r.mail.lastBody)
				}
			} else if r.mail.sendCount != 0 {
				t.Fatalf("unexpected mail %q", r.mail.lastBody)
			}
		})
	}
}

func TestHeldSignInRefusesProviderLogin(t *testing.T) {
	r := newHoldRig(t)
	r.svc.regPolicy = fakeRegPolicy{mode: "invite"}
	if err := r.providerSignIn(t); err != nil {
		t.Fatalf("before the hold: %v", err)
	}
	r.store.held = map[string]bool{r.key: true}
	err := r.providerSignIn(t)
	assertAppError(t, err, http.StatusForbidden)
	if !strings.Contains(err.Error(), "Sign in with your password") {
		t.Fatalf("message = %v", err)
	}
	// Keeping it makes it usable again.
	if err := r.svc.KeepSignIn(context.Background(), "mara", r.store.ids[r.key]); err != nil {
		t.Fatal(err)
	}
	if err := r.providerSignIn(t); err != nil {
		t.Fatalf("after keep: %v", err)
	}
}

func TestKeepAndRemoveSignIn(t *testing.T) {
	tests := []struct {
		name       string
		act        func(r *holdRig) error
		wantLinked bool
	}{
		{"keep clears the hold", func(r *holdRig) error {
			return r.svc.KeepSignIn(context.Background(), "mara", r.store.ids[r.key])
		}, true},
		{"remove unlinks", func(r *holdRig) error {
			return r.svc.RemoveSignIn(context.Background(), "mara", r.store.ids[r.key])
		}, false},
		{"someone else cannot keep it", func(r *holdRig) error {
			return r.svc.KeepSignIn(context.Background(), "sam", r.store.ids[r.key])
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newHoldRig(t)
			r.store.held = map[string]bool{r.key: true}
			if err := tt.act(r); err != nil {
				t.Fatal(err)
			}
			_, linked := r.store.links[r.key]
			if linked != tt.wantLinked {
				t.Fatalf("linked = %v", linked)
			}
			stillHeld := r.store.held[r.key]
			if tt.name == "someone else cannot keep it" && !stillHeld {
				t.Fatal("another account cleared the hold")
			}
			if tt.name == "keep clears the hold" && stillHeld {
				t.Fatal("hold not cleared")
			}
		})
	}
}

func TestValidateSessionFlagsHeldSignIns(t *testing.T) {
	r := newHoldRig(t)
	ctx := context.Background()
	token, err := r.svc.createSession(ctx, &User{ID: "mara", Email: "mara@example.com"}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		sess, err := r.svc.ValidateSession(ctx, token)
		if err != nil || sess.SignInReview != want {
			t.Fatalf("SignInReview = %v (%v), want %v", sess.SignInReview, err, want)
		}
	}
	check(false)
	r.store.held = map[string]bool{r.key: true}
	check(true)
	if err := r.svc.KeepSignIn(ctx, "mara", r.store.ids[r.key]); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestHeldSignInsList(t *testing.T) {
	r := newHoldRig(t)
	ctx := context.Background()
	if r.svc.HasHeldSignIns(ctx, "mara") {
		t.Fatal("nothing is held yet")
	}
	r.store.held = map[string]bool{r.key: true}
	got, err := r.svc.HeldSignIns(ctx, "mara")
	if err != nil || len(got) != 1 || got[0].ProviderName != "Authentik" || got[0].Email != "mara@example.com" || got[0].LinkedAt.IsZero() {
		t.Fatalf("held = %+v, %v", got, err)
	}
	if !r.svc.HasHeldSignIns(ctx, "mara") {
		t.Fatal("expected a hold")
	}
}

// holdStub is the service the middleware and handlers see.
type holdStub struct {
	AuthService
	held    []HeldSignIn
	kept    int64
	removed int64
}

func (s *holdStub) ValidateSession(context.Context, string) (*Session, error) {
	return &Session{UserID: "u1", SignInReview: len(s.held) > 0}, nil
}
func (s *holdStub) HasHeldSignIns(context.Context, string) bool { return len(s.held) > 0 }
func (s *holdStub) HeldSignIns(context.Context, string) ([]HeldSignIn, error) {
	return s.held, nil
}
func (s *holdStub) KeepSignIn(_ context.Context, _ string, id int64) error { s.kept = id; return nil }
func (s *holdStub) RemoveSignIn(_ context.Context, _ string, id int64) error {
	s.removed = id
	return nil
}
func (s *holdStub) Login(context.Context, LoginInput) (string, *User, error) {
	return "tok", &User{ID: "u1"}, nil
}

func TestRequireAuthSendsHeldAccountsToTheCheckPage(t *testing.T) {
	held := []HeldSignIn{{ID: 1}}
	tests := []struct {
		name     string
		held     []HeldSignIn
		method   string
		target   string
		htmx     bool
		wantCode int
		wantLoc  string
	}{
		{"nothing held passes", nil, http.MethodGet, "/dashboard", false, http.StatusOK, ""},
		{"held page redirects, carrying the destination", held, http.MethodGet, "/campaigns/c1", false, http.StatusSeeOther, "/account/sign-in/check?redirect=%2Fcampaigns%2Fc1"},
		{"held htmx fragment returns to the page it was on", held, http.MethodGet, "/notifications/call-to-action", true, http.StatusNoContent, "/account/sign-in/check?redirect=%2Fdashboard"},
		{"held api call is refused", held, http.MethodGet, "/api/v1/x", false, http.StatusForbidden, ""},
		{"held post goes to the bare page", held, http.MethodPost, "/campaigns/c1/x", false, http.StatusSeeOther, "/account/sign-in/check"},
		{"the check page itself passes", held, http.MethodGet, "/account/sign-in/check", false, http.StatusOK, ""},
		{"keep passes", held, http.MethodPost, "/account/sign-in/check/keep", false, http.StatusOK, ""},
		{"logout passes", held, http.MethodPost, "/logout", false, http.StatusOK, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest(tt.method, tt.target, nil)
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "tok"})
			if tt.htmx {
				req.Header.Set("HX-Request", "true")
				req.Header.Set("HX-Current-URL", "http://example.com/dashboard")
			}
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			next := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }
			if err := RequireAuth(&holdStub{held: tt.held})(next)(c); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tt.wantCode {
				t.Fatalf("code = %d, want %d", rec.Code, tt.wantCode)
			}
			loc := rec.Header().Get("Location")
			if tt.htmx {
				loc = rec.Header().Get("HX-Redirect")
			}
			if loc != tt.wantLoc {
				t.Fatalf("redirect = %q, want %q", loc, tt.wantLoc)
			}
		})
	}
}

func TestPasswordLoginWithHeldLinksLandsOnTheCheckPage(t *testing.T) {
	tests := []struct {
		name string
		held []HeldSignIn
		want string
	}{
		{"nothing held", nil, "/dashboard"},
		{"held", []HeldSignIn{{ID: 1}}, "/account/sign-in/check"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			form := url.Values{"email": {"a@example.com"}, "password": {"x"}}
			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
			rec := httptest.NewRecorder()
			h := NewHandler(&holdStub{held: tt.held}, time.Hour)
			if err := h.Login(e.NewContext(req, rec)); err != nil {
				t.Fatal(err)
			}
			if got := rec.Header().Get("Location"); got != tt.want {
				t.Fatalf("Location = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSignInCheckPageAndActions(t *testing.T) {
	e := echo.New()
	stub := &holdStub{held: []HeldSignIn{{ID: 7, ProviderName: "Authentik", Email: "mara@example.com", LinkedAt: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)}}}
	h := NewHandler(stub, time.Hour)
	do := func(method, target string, form url.Values, fn func(*echo.Context) error) *httptest.ResponseRecorder {
		var req *http.Request
		if form != nil {
			req = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
		} else {
			req = httptest.NewRequest(method, target, nil)
		}
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		SetSession(c, &Session{UserID: "u1"})
		if err := fn(c); err != nil {
			t.Fatal(err)
		}
		return rec
	}

	rec := do(http.MethodGet, "/account/sign-in/check", nil, h.SignInCheckPage)
	body := rec.Body.String()
	for _, want := range []string{"Check your sign-in methods", "Authentik", "mara@example.com", "2 Mar 2026", "Keep", "Remove", "/account/sign-in/check/keep", "/logout"} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	rec = do(http.MethodPost, "/account/sign-in/check/keep", url.Values{"id": {"7"}, "redirect": {"/campaigns/c1"}}, h.KeepSignInAPI)
	if stub.kept != 7 || rec.Header().Get("Location") != "/account/sign-in/check?redirect=%2Fcampaigns%2Fc1" {
		t.Fatalf("keep: kept=%d loc=%q", stub.kept, rec.Header().Get("Location"))
	}
	do(http.MethodPost, "/account/sign-in/check/remove", url.Values{"id": {"7"}}, h.RemoveSignInAPI)
	if stub.removed != 7 {
		t.Fatalf("removed = %d", stub.removed)
	}

	// Once nothing is held the page sends the person on to where they were going.
	stub.held = nil
	rec = do(http.MethodGet, "/account/sign-in/check?redirect=/campaigns/c1", nil, h.SignInCheckPage)
	if rec.Header().Get("Location") != "/campaigns/c1" {
		t.Fatalf("done: loc=%q", rec.Header().Get("Location"))
	}
}
