package systems

import (
	"strings"
	"testing"
)

func fillFixture(t *testing.T) (string, *SystemManifest) {
	t.Helper()
	dir := writeBook(t, map[string]string{
		"data/rules-glossary.json": `[
 {"slug":"edge","name":"Edge","summary":"A boost.","description":"Gain +2 on a {@combat power roll|roll}.\n\nSee {@condition taunted}."},
 {"slug":"bare","name":"Bare","summary":"Only a summary."}]`,
		"data/secrets.json": `[{"slug":"x","name":"X","description":"Hidden."}]`,
	})
	return dir, &SystemManifest{ID: "t", Categories: []CategoryDef{
		{Slug: "rules-glossary", Name: "Rules"},
		{Slug: "secrets", Name: "Secrets", Director: true},
	}}
}

func fillBook(blockType string, items ...BookItem) *Book {
	return &Book{Parts: []BookPart{{Chapters: []BookChapter{{Pages: []BookPage{{
		Blocks: []BookBlock{{Type: blockType, Items: items}}}}}}}}}
}

func TestFillBookEntries(t *testing.T) {
	dir, m := fillFixture(t)
	tests := []struct {
		name     string
		block    string
		item     BookItem
		director bool
		want     *BookItem // nil: dropped
	}{
		{"flaps glossary entry fills title and text", "flaps", BookItem{Entry: "rules-glossary/edge"}, false,
			&BookItem{Title: "Edge", Text: "Gain +2 on a [[power roll|roll]].\n\nSee [[taunted|taunted]].", Entry: "rules-glossary/edge"}},
		{"cards also take the summary", "cards", BookItem{Entry: "rules-glossary/edge"}, false,
			&BookItem{Title: "Edge", Summary: "A boost.", Text: "Gain +2 on a [[power roll|roll]].\n\nSee [[taunted|taunted]].", Entry: "rules-glossary/edge"}},
		{"own title and summary stay", "cards", BookItem{Title: "Mine", Summary: "Mine too.", Entry: "rules-glossary/bare"}, false,
			&BookItem{Title: "Mine", Summary: "Mine too.", Text: "Only a summary.", Entry: "rules-glossary/bare"}},
		{"written text is left alone", "flaps", BookItem{Title: "T", Text: "Typed.", Entry: "rules-glossary/edge"}, false,
			&BookItem{Title: "T", Text: "Typed.", Entry: "rules-glossary/edge"}},
		{"missing slug: player drops it", "flaps", BookItem{Title: "T", Entry: "rules-glossary/nope"}, false, nil},
		{"missing slug: Director sees the problem", "flaps", BookItem{Title: "T", Entry: "rules-glossary/nope"}, true,
			&BookItem{Title: "T", Text: `Problem: rules-glossary has no entry "nope"`, Entry: "rules-glossary/nope"}},
		{"missing category: player drops it", "cards", BookItem{Entry: "nowhere/x"}, false, nil},
		{"Director-only category is dropped for a player", "flaps", BookItem{Entry: "secrets/x"}, false, nil},
		{"Director-only category fills for a Director", "flaps", BookItem{Entry: "secrets/x"}, true,
			&BookItem{Title: "X", Text: "Hidden.", Entry: "secrets/x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := fillBook(tt.block, tt.item)
			fillBookEntries(b, dir, m, tt.director)
			got := b.Parts[0].Chapters[0].Pages[0].Blocks[0].Items
			if tt.want == nil {
				if len(got) != 0 {
					t.Fatalf("items = %+v, want dropped", got)
				}
				return
			}
			if len(got) != 1 || got[0] != *tt.want {
				t.Errorf("got %+v, want %+v", got, *tt.want)
			}
		})
	}
}

func TestFillBookEntries_KeepsSharedItemsAndOtherBlocks(t *testing.T) {
	dir, m := fillFixture(t)
	shared := []BookItem{{Entry: "rules-glossary/edge"}}
	b := fillBook("flaps", shared...)
	b.Parts[0].Chapters[0].Pages[0].Blocks = append(b.Parts[0].Chapters[0].Pages[0].Blocks,
		BookBlock{Type: "links", Items: []BookItem{{Title: "Go", Chapter: "x", Entry: "rules-glossary/edge"}}})
	b.Parts[0].Chapters[0].Pages[0].Blocks[0].Items = shared
	fillBookEntries(b, dir, m, false)
	if shared[0].Text != "" {
		t.Error("the loaded book's items were changed in place")
	}
	if l := b.Parts[0].Chapters[0].Pages[0].Blocks[1].Items[0]; l.Text != "" {
		t.Errorf("a links item was filled: %+v", l)
	}
	if !strings.Contains(b.Parts[0].Chapters[0].Pages[0].Blocks[0].Items[0].Text, "[[") {
		t.Error("the flaps item was not filled")
	}
}
