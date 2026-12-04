package sanitize

import (
	"strings"
	"testing"
)

// Only the class names the editor writes survive; anything else, such as the
// site's own layout classes, is dropped token by token, so stored text
// cannot be styled to cover or move page chrome.
func TestHTML_ClassAllowlist(t *testing.T) {
	const id = "0f8fad5b-d9cb-469f-a165-70867728950e"
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"layout classes dropped", `<a class="fixed inset-0 z-50" href="https://example.com/x">go</a>`, `<a href="https://example.com/x" rel="nofollow">go</a>`},
		{"foreign tokens dropped, editor token kept", `<span class="chronicle-secret fixed inset-0" data-secret="true">s</span>`, `<span class="chronicle-secret" data-secret="true">s</span>`},
		{"class on plain element dropped", `<div class="absolute top-0 w-full">x</div>`, `<div>x</div>`},
		{"mention link", `<a class="entity-link" data-mention-id="` + id + `" href="/campaigns/c/entities/` + id + `">Bram</a>`, `class="entity-link"`},
		{"editor link", `<a class="text-accent hover:underline" href="https://example.com/">x</a>`, `class="text-accent hover:underline"`},
		{"legacy mention link", `<a class="mention-link text-accent font-medium hover:underline cursor-pointer" data-mention-id="` + id + `" href="/x">B</a>`, `class="mention-link text-accent font-medium hover:underline cursor-pointer"`},
		{"table", `<table class="chronicle-table"><tbody><tr><td>x</td></tr></tbody></table>`, `<table class="chronicle-table">`},
		{"code language", `<pre><code class="language-go">x</code></pre>`, `<code class="language-go">`},
		{"code language junk", `<pre><code class="language-go fixed">x</code></pre>`, `<code class="language-go">`},
		{"picture", `<figure class="ce-img ce-img--w40 ce-img--right ce-img--gm"><img src="/media/` + id + `"></figure>`, `<figure class="ce-img ce-img--w40 ce-img--right ce-img--gm">`},
		{"picture width not a number", `<figure class="ce-img ce-img--wide"><img src="/media/` + id + `"></figure>`, `<figure class="ce-img">`},
		{"roller", `<div class="ce-roll ce-roll--t-rumours ce-roll--n-3"></div>`, `<div class="ce-roll ce-roll--t-rumours ce-roll--n-3">`},
		{"roller table not an id", `<div class="ce-roll ce-roll--t-Bad_Name ce-roll--n-3"></div>`, `<div class="ce-roll ce-roll--n-3">`},
		{"diagram", `<pre class="ce-diagram ce-diagram--gm"><code>x</code></pre>`, `<pre class="ce-diagram ce-diagram--gm">`},
		{"note link", `<a class="note-link" data-note-id="` + id + `" href="/campaigns/c/journal/` + id + `">n</a>`, `class="note-link"`},
		{"scene mention", `<span data-type="foundry-scene" class="scene-mention">S</span>`, `class="scene-mention"`},
		{"look-alike name dropped", `<div class="ce-rollx ce-img">x</div>`, `<div class="ce-img">x</div>`},
		{"only foreign tokens leaves no attribute", `<p class="hidden">x</p>`, `<p>x</p>`},
		{"text mentioning class untouched", `<p>the class attribute and class="x" in text</p>`, `the class attribute and class=&#34;x&#34; in text`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HTML(tt.in)
			if !strings.Contains(got, tt.want) {
				t.Errorf("HTML(%q)\n got  %q\n want to contain %q", tt.in, got, tt.want)
			}
			for _, bad := range []string{"fixed", "inset-0", "absolute", "z-50", "Bad_Name", "ce-rollx", "ce-img--wide", `class="hidden"`} {
				if strings.Contains(got, bad) && !strings.Contains(tt.name, "text mentioning") {
					t.Errorf("HTML(%q) kept %q: %q", tt.in, bad, got)
				}
			}
		})
	}
}
