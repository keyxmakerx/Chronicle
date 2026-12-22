package ai_workspace

import (
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/editordoc"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// A page's secret block goes to the AI and comes back: every kind of line is
// read as kept, and all of them sit in one block again, so a line written
// there later is hidden too.
func TestSecretBlockRoundTrip(t *testing.T) {
	const block = `<h2>DM Notes</h2><p>The <span data-secret="true" class="chronicle-secret">cook</span> is a spy.</p>` +
		`<ul><li><p>one</p></li><li><p>two <strong>bold</strong></p><ul><li><p>deep</p></li></ul></li></ul>` +
		"<pre><code>first `tick`\n\nsecond</code></pre>" +
		`<table><tbody><tr><th><p>Who</p></th><th><p>Where</p></th></tr><tr><td><p>a|b</p></td><td><p></p></td></tr></tbody></table>` +
		`<hr><blockquote><p>He said so</p></blockquote>`
	stored := sanitize.HTML(`<p>Open</p><span data-secret="true" class="` + editordoc.SecretBlockClass + `">` + block + `</span><p>After</p>`)
	page := &entities.Entity{EntryHTML: &stored}

	md, err := aiexport.RecapMarkdown(&stored)
	if err != nil {
		t.Fatal(err)
	}
	if lost := importer.GMOnlyPartsForMarkdown(page, md, nil); lost.Any() {
		t.Errorf("its own export reads as losing %+v:\n%s", lost, md)
	}
	links := importer.NewPageLinks(t.Context(), nil, "c1", importer.Viewer{Role: 3})
	back, err := importer.MarkdownToHTML(md, importer.WithPageLinks(links), importer.WithGMOnlyPassages())
	if err != nil {
		t.Fatalf("%v:\n%s", err, md)
	}
	kept := editordoc.KeepSecretBlock(stored, back)
	if n := strings.Count(kept, "data-secret"); n != 1 {
		t.Errorf("%d secrets, want the one block: %s", n, kept)
	}
	for name, public := range map[string]string{"as the AI sent it": sanitize.StripSecretsHTML(back), "as stored": sanitize.StripSecretsHTML(kept)} {
		for _, gone := range []string{"DM Notes", "cook", "spy", "one", "two", "bold", "deep", "first", "second", "Who", "Where", "a|b", "He said"} {
			if strings.Contains(public, gone) {
				t.Errorf("%s, a player still gets %q: %s", name, gone, public)
			}
		}
		if !strings.Contains(public, "Open") || !strings.Contains(public, "After") {
			t.Errorf("%s, the open text is gone: %s", name, public)
		}
	}
	if got := strings.Join(strings.Fields(sanitize.StripSecretsHTML(kept)), ""); got != "<p>Open</p><p>After</p>" {
		t.Errorf("a player gets %q", got)
	}
}
