package pages

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/sitelook"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// The front pages wear the name, mark and colours an admin saved, as the
// preview on Admin > Site look shows them, and stay as shipped until then.
func TestFrontPagesCarryTheSiteBrand(t *testing.T) {
	for name, page := range map[string]templ.Component{"discover": DiscoverPublicPage(campaigns.DiscoverView{}), "about": AboutPage()} {
		render := func(look sitelook.Settings) string {
			t.Helper()
			var b bytes.Buffer
			if err := page.Render(layouts.ApplySiteLook(layouts.SetSiteLook(context.Background(), look)), &b); err != nil {
				t.Fatalf("%s: render: %v", name, err)
			}
			out := b.String()
			i, j := strings.Index(out, "<header"), strings.Index(out, "</header>")
			if i < 0 || j < i {
				t.Fatalf("%s: no bar", name)
			}
			return out[i:j]
		}
		for _, tc := range []struct {
			name      string
			look      sitelook.Settings
			want, not []string
		}{
			{"unsaved is as shipped", sitelook.Settings{},
				[]string{">Chronicle<", "fa-book-open", "bg-gray-900"}, []string{"linear-gradient", "header-motion"}},
			{"name and look", sitelook.Settings{Configured: true, Name: "Dragon Hold", Look: "ember"},
				[]string{">Dragon Hold<", ">D<", "linear-gradient(to right, #1f2937, #4a1512)"}, []string{">Chronicle<", "fa-book-open", "bg-gray-900", "header-motion"}},
			{"name only keeps the bar's colours", sitelook.Settings{Configured: true, Name: "Dragon Hold"},
				[]string{">Dragon Hold<", "bg-gray-900"}, []string{"linear-gradient", "fa-book-open"}},
			{"moving", sitelook.Settings{Configured: true, Look: "ember", Move: true},
				[]string{`data-widget="header-motion"`}, nil},
			{"logo", sitelook.Settings{Configured: true, Name: "Dragon Hold", Logo: "a/b.png"},
				[]string{"<img src=\"/media/b"}, []string{">D<"}},
		} {
			bar := render(tc.look)
			for _, w := range tc.want {
				if !strings.Contains(bar, w) {
					t.Errorf("%s, %s: missing %q in %s", name, tc.name, w, bar)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(bar, n) {
					t.Errorf("%s, %s: should not have %q", name, tc.name, n)
				}
			}
		}
	}
}
