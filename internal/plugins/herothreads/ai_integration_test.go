package herothreads

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

var (
	aiDir    = aiplug.Actor{UserID: owner, Role: 3}
	aiPlayer = aiplug.Actor{UserID: "tam", Role: 1, ReadsOwnNotes: true}
)

func (w *world) FindPage(_ context.Context, _, name string) (string, string, bool, error) {
	for id, n := range w.names {
		if aiplug.SameName(n, name) {
			return id, n, true, nil
		}
	}
	return "", "", false, nil
}

func (w *world) Slug(name string) string { return strings.ToLower(name) }

func block(name string, fields map[string]any) aiplug.Record {
	return aiplug.Record{Action: aiplug.ActionCreate, Name: name, Fields: fields}
}

// refused says every one of these blocks is turned down with these words.
func refused(t *testing.T, k aiplug.Kind, blocks map[string]aiplug.Record) {
	t.Helper()
	for want, r := range blocks {
		if p := k.Plan(context.Background(), camp, aiDir, r); !strings.Contains(p.Error, want) {
			t.Errorf("error %q, want %q", p.Error, want)
		}
		if err := k.Apply(context.Background(), camp, aiDir, r); err == nil {
			t.Errorf("applied a block that should say %q", want)
		}
	}
}

func (w *world) Names(_ context.Context, _ string, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n := w.names[id]; n != "" {
			out[id] = n
		}
	}
	return out, nil
}

func TestDB_AIDraftsHeroThreads(t *testing.T) {
	r := newRig(t)
	k := NewAI(r.svc, r.w)
	own := r.add(bex, dir, "Find her brother", "")
	in := block("bex", map[string]any{"threads": []any{
		"find her brother",
		map[string]any{"thread": "Owes the temple a favour", "about": "Sister Ilva"},
		map[string]any{"thread": "Fears deep water"},
	}})
	p := k.Plan(r.ctx, camp, aiDir, in)
	if p.Error != "" || strings.Contains(p.Summary, "brother") || !strings.Contains(p.Summary, `"Owes the temple a favour" (about Sister Ilva)`) {
		t.Errorf("plan = %+v", p)
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "Tam plays Bex and will read these") {
		t.Errorf("the review doesn't say who reads them: %q", p.Warnings)
	}
	before, err := k.Before(r.ctx, camp, aiDir, in)
	r.ok(err)
	r.ok(k.Apply(r.ctx, camp, aiDir, in))
	if got := r.dm(bex).Threads; len(got) != 3 {
		t.Fatalf("threads = %+v", got)
	}
	// The player reads the words, but not the name of a page that is hidden.
	mine, _, _, err := r.svc.OnPage(r.ctx, camp, bex, Viewer{UserID: "tam", Role: 1})
	r.ok(err)
	for _, th := range mine.Threads {
		if th.About != nil {
			t.Errorf("the player is given a hidden page: %+v", th.About)
		}
	}
	_, text, err := k.Answer(r.ctx, camp, aiDir, aiplug.Record{})
	r.ok(err)
	if !strings.Contains(text, "### Bex (played by Tam)") || !strings.Contains(text, "- Fears deep water") {
		t.Errorf("lookup = %s", text)
	}
	if _, text, err := k.Answer(r.ctx, camp, aiPlayer, aiplug.Record{}); err == nil || text != "" {
		t.Error("a player's key read the whole party's threads")
	}
	refused(t, k, map[string]aiplug.Record{
		"no thread to add":  in,
		"not a hero's page": block("Innkeeper", map[string]any{"threads": []any{"x"}}),
		"no page called":    block("Nobody", map[string]any{"threads": []any{"x"}}),
		"at most 200":       block("Bex", map[string]any{"threads": []any{strings.Repeat("a", 201)}}),
		"removes a thread":  {Action: aiplug.ActionDelete, Name: "Bex"},
		"must be a list":    block("Bex", map[string]any{"threads": "x"}),
		"holds at most 30":  block("Bex", map[string]any{"threads": numbered(28)}),
		"write the thread":  block("Bex", map[string]any{"threads": []any{""}}),
	})

	mark, err := k.Fingerprint(r.ctx, camp, aiDir, *before)
	r.ok(err)
	r.ok(r.svc.Settle(r.ctx, camp, dir, own, true))
	if now, _ := k.Fingerprint(r.ctx, camp, aiDir, *before); now == mark {
		t.Error("a settled thread reads as untouched")
	}
	r.ok(k.Restore(r.ctx, camp, aiDir, *before))
	if got := r.dm(bex).Threads; len(got) != 1 || got[0].ID != own {
		t.Errorf("after Undo = %+v", got)
	}
	r.w.on = false
	refused(t, k, map[string]aiplug.Record{"Hero threads is off": in})
}

func numbered(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = strings.Repeat("a", i+1)
	}
	return out
}
