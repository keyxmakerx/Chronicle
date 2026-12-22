package auth

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/sitelook"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

func renderAuthPage(t *testing.T, look sitelook.Settings, c templ.Component) string {
	t.Helper()
	ctx := layouts.ApplySiteLook(layouts.SetSiteLook(context.Background(), look))
	var b bytes.Buffer
	if err := c.Render(ctx, &b); err != nil {
		t.Fatalf("render: %v", err)
	}
	return b.String()
}

// TestAuthPagesCarryTheSiteBrand renders every page that shares the sign-in
// stage, saved and unsaved. Only the ways in carry the tabs.
func TestAuthPagesCarryTheSiteBrand(t *testing.T) {
	pages := []struct {
		name string
		page templ.Component
		tabs bool
	}{
		{"login", LoginPage("tok", "", "", "", "", LoginOptions{}, nil), true},
		{"register", RegisterPage("tok", &RegisterRequest{}, "", "", false, "open", nil), true},
		{"forgot password", ForgotPasswordPage("tok", "", "", true), false},
		{"forgot password, sent", ForgotPasswordSentPage("tok", "pat@example.test"), false},
		{"reset password", ResetPasswordPage("tok", "t", "", ""), false},
		{"reset password, old link", ResetPasswordPage("tok", "", "", "this reset link doesn't work any more"), false},
		{"email changed", EmailVerifyResultPage(true, ""), false},
		{"email not changed", EmailVerifyResultPage(false, "this link has expired"), false},
	}
	saved := sitelook.Settings{Configured: true, Name: "Dragon Hold", Look: "ember", Background: sitelook.BackgroundLook}
	for _, p := range pages {
		t.Run(p.name+"/saved", func(t *testing.T) {
			out := renderAuthPage(t, saved, p.page)
			for _, want := range []string{
				"<title>", "| Dragon Hold</title>", `aria-label="Dragon Hold"`, ">D<",
				"linear-gradient(135deg, #1f2937, #4a1512)", "doors-panel",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q", want)
				}
			}
			if strings.Contains(out, "fa-book-open") {
				t.Errorf("still shows Chronicle's book icon")
			}
		})
		t.Run(p.name+"/unsaved is as shipped", func(t *testing.T) {
			out := renderAuthPage(t, sitelook.Settings{}, p.page)
			for _, want := range []string{"| Chronicle</title>", "fa-book-open", `data-mode="scenes"`} {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q", want)
				}
			}
			for _, not := range []string{"rounded-2xl bg-surface shadow-2xl", "linear-gradient(135deg", "data-site-welcome"} {
				if strings.Contains(out, not) {
					t.Errorf("unsaved site changed the page: %q", not)
				}
			}
			if got := strings.Contains(out, "doors-tabs"); got != p.tabs {
				t.Errorf("tabs = %v, want %v", got, p.tabs)
			}
		})
	}
}

// A mistake on a password page answers with the whole page, so each form must
// take only itself back out of it, or the page is drawn inside its own form.
func TestPasswordFormsTakeOnlyThemselves(t *testing.T) {
	for form, page := range map[string]templ.Component{
		"forgot-form": ForgotPasswordPage("tok", "", "", true),
		"reset-form":  ResetPasswordPage("tok", "t", "", "passwords do not match"),
	} {
		out := renderAuthPage(t, sitelook.Settings{}, page)
		for _, want := range []string{`id="` + form + `"`, `hx-target="#` + form + `"`, `hx-select="#` + form + `"`} {
			if !strings.Contains(out, want) {
				t.Errorf("%s lacks %s", form, want)
			}
		}
	}
}

func TestLoginPageSiteLook(t *testing.T) {
	tests := []struct {
		name string
		look sitelook.Settings
		want []string
		not  []string
	}{
		{"name in the sentence", sitelook.Settings{Configured: true, Name: "Dragon Hold"}, []string{"Sign in to your Dragon Hold account"}, nil},
		{"unsaved sentence", sitelook.Settings{}, []string{"Sign in to your Chronicle account"}, nil},
		{"welcome line", sitelook.Settings{Configured: true, Welcome: "Roll for initiative"}, []string{`data-site-welcome>Roll for initiative</p>`}, nil},
		{"welcome is escaped", sitelook.Settings{Configured: true, Welcome: `<img src=x onerror=alert(1)>`},
			[]string{`&lt;img src=x onerror=alert(1)&gt;`}, []string{"<img src=x"}},
		{"name is escaped", sitelook.Settings{Configured: true, Name: `<script>x</script>`}, []string{`&lt;script&gt;x&lt;/script&gt;`}, []string{"<script>x"}},
		{"picture background", sitelook.Settings{Configured: true, Background: sitelook.BackgroundPicture, Picture: "2026/10/bg.jpg"},
			[]string{`data-mode="picture"`, `<img src="/media/bg" alt="">`}, []string{"doors-set"}},
		{"plain background keeps the page colour", sitelook.Settings{Configured: true, Look: "ember", Background: sitelook.BackgroundPlain},
			[]string{`data-mode="plain"`}, []string{"linear-gradient(135deg", "doors-set"}},
		{"never saved shows the scenes", sitelook.Settings{},
			[]string{`data-mode="scenes"`, "castle-1-back", "dragon-4-action", "tavern-2-mid"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out := renderAuthPage(t, tc.look, LoginPage("tok", "", "", "", "", LoginOptions{}, nil))
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q", w)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(out, n) {
					t.Errorf("unexpected %q", n)
				}
			}
		})
	}
}

// TestSiteLookAccentOnAuthPages checks the look's accent reaches the sign-in
// pages (they are outside a campaign) through the layout's accent CSS.
func TestSiteLookAccentOnAuthPages(t *testing.T) {
	out := renderAuthPage(t, sitelook.Settings{Configured: true, Look: "forest"}, LoginPage("tok", "", "", "", "", LoginOptions{}, nil))
	if !strings.Contains(out, "--color-accent:#2f7d4f") {
		t.Errorf("accent of the forest look missing from the page head")
	}
}
