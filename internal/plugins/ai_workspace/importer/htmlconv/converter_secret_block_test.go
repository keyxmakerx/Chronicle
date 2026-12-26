package htmlconv

import (
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// A secret around whole lines stays one block. Read as a mark, its lists and
// headings would lose their shape and its code would come out open.
func TestConvert_SecretBlock(t *testing.T) {
	const inside = `<h2>Notes</h2><p>The <span data-secret="true">cook</span> is a spy</p><ul><li><p>one</p></li></ul><pre><code>cipher</code></pre>`
	for _, open := range []string{`<span data-secret="true" class="chronicle-secret-block">`, `<span data-secret="true">`} {
		out, err := Convert(open + inside + `</span><p>Open</p>`)
		if err != nil {
			t.Fatal(err)
		}
		n := firstChildOfDoc(t, out)
		if n["type"] != "secretBlock" {
			t.Fatalf("got %s", out)
		}
		var kinds []string
		for _, k := range n["content"].([]any) {
			kinds = append(kinds, k.(map[string]any)["type"].(string))
		}
		if got := strings.Join(kinds, " "); got != "heading paragraph bulletList codeBlock" {
			t.Errorf("the block holds %q", got)
		}
		player := sanitize.StripSecretsJSON(out)
		for _, gone := range []string{"Notes", "spy", "one", "cipher"} {
			if strings.Contains(player, gone) {
				t.Errorf("a player still gets %q: %s", gone, player)
			}
		}
		if !strings.Contains(player, "Open") {
			t.Errorf("the open line is gone: %s", player)
		}
	}
	out, err := Convert(`<span data-secret="true" class="chronicle-secret-block"></span>`)
	if err != nil {
		t.Fatal(err)
	}
	if n := firstChildOfDoc(t, out); n["type"] != "secretBlock" || len(n["content"].([]any)) != 1 {
		t.Errorf("an empty block needs a line to be a valid document: %s", out)
	}
}
