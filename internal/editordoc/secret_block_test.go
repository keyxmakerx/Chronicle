package editordoc

import "testing"

// Foundry sends a secret block back with each line marked on its own and
// empty lines around it. The lines go back into one block, and so does the
// empty line under a heading: it is where the next note is written.
func TestKeepSecretBlock(t *testing.T) {
	const (
		had  = `<p>Open</p><span data-secret="true" class="chronicle-secret-block"><h2>DM Notes</h2><p></p></span>`
		in   = `<span data-secret="true" class="chronicle-secret-block">`
		mark = `<span data-secret="true">`
	)
	tests := []struct{ name, stored, in, want string }{
		{"a heading with nothing under it yet", had, `<p>Open</p><p></p><h2>` + mark + `DM Notes</span></h2><p></p><p></p>`, `<p>Open</p>` + in + `<h2>DM Notes</h2><p></p></span>`},
		{"every kind of line", had,
			`<p>Open</p><h2>` + mark + `DM Notes</span></h2><p>` + mark + `The</span> ` + mark + `<strong>cook</strong></span></p><p></p><ul><li><p>` + mark + `one</span></p></li></ul><pre>` + mark + `<code>c</code></span></pre><figure class="ce-img ce-img--gm"><img src="/media/x"/></figure><p>After</p>`,
			`<p>Open</p>` + in + `<h2>DM Notes</h2><p>The <strong>cook</strong></p><p></p><ul><li><p>one</p></li></ul><pre><code>c</code></pre><figure class="ce-img ce-img--gm"><img src="/media/x"/></figure></span><p>After</p>`},
		{"a line partly open stays out", had, `<h2>` + mark + `DM Notes</span></h2><p>He ` + mark + `lies</span></p>`, in + `<h2>DM Notes</h2><p></p></span><p>He ` + mark + `lies</span></p>`},
		{"open pictures and rules stay out", had, `<p>` + mark + `x</span></p><hr/><figure class="ce-img"><img src="/media/x"/></figure>`, in + `<p>x</p></span><hr/><figure class="ce-img"><img src="/media/x"/></figure>`},
		{"a rule between hidden lines goes in", had, `<p>` + mark + `x</span></p><hr/><p>` + mark + `y</span></p>`, in + `<p>x</p><hr/><p>y</p></span>`},
		{"nothing hidden came back", had, `<p>Open &amp; free</p><p></p>`, `<p>Open &amp; free</p><p></p>`},
		{"a block of its own", had, had, had},
		{"a page that had none", `<p>` + mark + `x</span></p>`, `<h2>` + mark + `x</span></h2><p></p>`, `<h2>` + mark + `x</span></h2><p></p>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := KeepSecretBlock(tt.stored, tt.in); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}
