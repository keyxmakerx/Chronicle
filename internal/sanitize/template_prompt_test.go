package sanitize

import (
	"strings"
	"testing"
)

// A template's writing prompt is an editing hint: players' copies of a page
// never carry it, and the saved HTML never holds it.
func TestTemplatePrompt_NeverReachesPlayersOrHTML(t *testing.T) {
	in := `{"type":"doc","content":[{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Inhabitants"}]},` +
		`{"type":"paragraph","attrs":{"prompt":"Who lives here?"}},` +
		`{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","attrs":{"prompt":"Landmark or feature 1"}}]}]}]}`
	out := StripSecretsJSON(in)
	if strings.Contains(out, "prompt") || strings.Contains(out, "Who lives here") || strings.Contains(out, "Landmark") {
		t.Errorf("player copy still carries a prompt: %s", out)
	}
	if !strings.Contains(out, `"level":2`) || !strings.Contains(out, "Inhabitants") {
		t.Errorf("player copy lost real content: %s", out)
	}

	html := HTML(`<h2>Inhabitants</h2><p data-prompt="Who lives here?"></p>`)
	if strings.Contains(html, "Who lives here") || strings.Contains(html, "data-prompt") {
		t.Errorf("saved HTML holds the prompt: %s", html)
	}
}

// Someone about to write on a starting text gets its hints, and still none of
// its secrets.
func TestStripSecretsKeepPromptsJSON(t *testing.T) {
	in := `{"type":"doc","content":[{"type":"paragraph","attrs":{"prompt":"Who lives here?"}},` +
		`{"type":"paragraph","content":[{"type":"text","text":"The cook is a spy","marks":[{"type":"secret"}]}]}]}`
	out := StripSecretsKeepPromptsJSON(in)
	if !strings.Contains(out, "Who lives here?") {
		t.Errorf("the hint is gone: %s", out)
	}
	if strings.Contains(out, "spy") {
		t.Errorf("the secret is still there: %s", out)
	}
}

// A secret block goes whole from every copy but the game master's: headings,
// lists, code and pictures inside it carry no mark of their own.
func TestSecretBlock_NothingInsideReachesPlayers(t *testing.T) {
	in := `{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Open"}]},` +
		`{"type":"secretBlock","content":[{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"Notes"}]},` +
		`{"type":"paragraph","attrs":{"prompt":"Plot hooks"}},` +
		`{"type":"bulletList","content":[{"type":"listItem","content":[{"type":"paragraph","content":[{"type":"text","text":"The cook is a spy"}]}]}]},` +
		`{"type":"codeBlock","content":[{"type":"text","text":"cipher"}]},{"type":"chronicleImage","attrs":{"mediaId":"map-of-vault"}}]}]}`
	html := HTML(`<p>Open</p><span data-secret="true" class="chronicle-secret-block"><h2>Notes</h2><p data-prompt="Plot hooks"></p>` +
		`<ul><li><p>The <span data-secret="true" class="chronicle-secret">cook</span> is a spy</p></li></ul><pre><code>cipher</code></pre>` +
		`<figure class="ce-img"><img src="/media/map-of-vault"></figure></span><p>After</p>`)
	if !strings.Contains(html, `<span data-secret="true" class="chronicle-secret-block"><h2>`) {
		t.Fatalf("the saved HTML lost the block: %s", html)
	}
	for name, out := range map[string]string{
		"reader": StripSecretsJSON(in), "writer": StripSecretsKeepPromptsJSON(in), "HTML": StripSecretsHTML(html),
	} {
		for _, gone := range []string{"Notes", "Plot hooks", "spy", "cipher", "map-of-vault", "secretBlock"} {
			if strings.Contains(out, gone) {
				t.Errorf("%s copy still has %q: %s", name, gone, out)
			}
		}
		if !strings.Contains(out, "Open") {
			t.Errorf("%s copy lost the open text: %s", name, out)
		}
	}
	if !strings.HasSuffix(StripSecretsHTML(html), "<p>After</p>") {
		t.Errorf("the text after the block is gone: %s", StripSecretsHTML(html))
	}
	if !HasSecrets(in, "") || !HasSecrets("", html) {
		t.Error("a block does not count as a hidden part")
	}
}
