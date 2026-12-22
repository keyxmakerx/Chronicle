package sessions

import (
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// The pages an email's links open need no sign-in, so they stand on the
// sign-in scene; whatever a form sends goes by POST with the CSRF token, and
// nothing from the address or a night's name reaches the page as markup.
func TestLinkPages(t *testing.T) {
	const bad = `"><script>x</script>`
	for name, tc := range map[string]struct {
		page templ.Component
		form string
	}{
		"result":  {LinkResultPage("Your answer is saved", "You answered "+bad), ""},
		"confirm": {LinkConfirmPage("Confirm your answer", bad, "/rsvp/abc", "Confirm: Going", "tok"), "/rsvp/abc"},
		"suggest": {SuggestTimePage("/rsvp/abc/suggest", "tok"), "/rsvp/abc/suggest"},
	} {
		t.Run(name, func(t *testing.T) {
			var sb strings.Builder
			if err := tc.page.Render(context.Background(), &sb); err != nil {
				t.Fatal(err)
			}
			out := sb.String()
			if !strings.Contains(out, `id="doors-stage"`) {
				t.Error("not on the sign-in scene")
			}
			if strings.Contains(out, "<script>x") {
				t.Error("text reached the page as markup")
			}
			if tc.form == "" {
				if strings.Contains(out, `action="/rsvp`) {
					t.Error("a result page has a form")
				}
				return
			}
			for _, want := range []string{`method="POST"`, `action="` + tc.form + `"`, `name="csrf_token" value="tok"`} {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q", want)
				}
			}
		})
	}
}
