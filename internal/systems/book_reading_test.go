package systems

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// readingBook is a book with a rules-index chapter of ancestries, as the
// package lays it out, and a written chapter whose cards name their entries.
func readingBook() *Book {
	return &Book{Parts: []BookPart{{Title: "Heroes", Chapters: []BookChapter{
		{ID: "peoples-index", Title: "Peoples", Generated: true, Pages: []BookPage{{Title: "Peoples",
			Blocks: []BookBlock{{Type: "index", Category: "ancestries", Count: 4}}}}},
		{ID: "peoples", Title: "Ancestries", Pages: []BookPage{
			{Title: "Part one", Blocks: []BookBlock{{Type: "cards", Items: []BookItem{
				{Title: "Devil", Summary: "Horned.", Entry: "ancestries/devil"},
				{Title: "Dwarf", Summary: "Stout.", Entry: "ancestries/dwarf"},
				{Title: "Elf", Summary: "Printed elf words.", Entry: "ancestries/elf"},
				{Title: "Polder", Summary: "Small.", Entry: "ancestries/polder"},
				{Title: "A card about nothing", Summary: "Stays."},
			}}}},
			{Title: "Part two", Blocks: []BookBlock{{Type: "text", Text: "More."}}},
		}},
	}}}}
}

func cardTitles(b *Book) string {
	var out []string
	for _, p := range b.Parts[0].Chapters[1].Pages {
		for _, blk := range p.Blocks {
			for _, it := range blk.Items {
				w := it.Title
				if strings.HasPrefix(it.Summary, rewrittenWord) {
					w += "[Rewritten]"
				}
				out = append(out, w)
			}
		}
	}
	return strings.Join(out, ",")
}

func TestReaderBook_PerReader(t *testing.T) {
	p, svc, _, sys := newRulesPages(t)
	ctx := context.Background()
	elf, err := svc.Rewrite(ctx, "c1", dirActor, RewriteInput{FieldKey: "ancestry", Slug: "elf", Name: "Sea Elf"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, "c1", dirActor, elf.ID, UpdateSystemEntryInput{Visibility: patch.Of(EntryVisibilityEveryone)}); err != nil {
		t.Fatal(err)
	}
	for _, in := range []LeftOutInput{{FieldKey: "ancestry", Slug: "polder", Sentence: "The halflings drowned."}, {FieldKey: "ancestry", Slug: "devil"}} {
		if _, err := svc.LeaveOut(ctx, "c1", dirActor, in); err != nil {
			t.Fatal(err)
		}
	}
	const polderLine = "Polder is not a people of Therin. The halflings drowned."
	tests := []struct {
		name   string
		reader EntryActor
		index  string // the index chapter's entries, in order
		cards  string // the written chapter's cards
	}{
		{"a player", playerActor, "Ashborn,Dwarf,Dwarf,Sea Elf[Rewritten]",
			"Dwarf,Sea Elf[Rewritten],A card about nothing,Ashborn,Dwarf"},
		{"Wren's player has the Fairy kept to Wren", tyneActor, "Ashborn,Dwarf,Dwarf,Fairy,Sea Elf[Rewritten]",
			"Dwarf,Sea Elf[Rewritten],A card about nothing,Ashborn,Dwarf,Fairy"},
		{"the Director has the Directors-only Tideling", dirActor, "Ashborn,Dwarf,Dwarf,Fairy,Sea Elf[Rewritten],Tideling",
			"Dwarf,Sea Elf[Rewritten],A card about nothing,Ashborn,Dwarf,Fairy,Tideling"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := reader(tt.reader)
			kinds := func(cat string) (*CatalogList, error) { return p.BookKind(ctx, sys, cat, r) }
			b, err := readerBook(FilterBook(readingBook(), tt.reader.IsDirector), sys.Info(), kinds, "Therin")
			if err != nil {
				t.Fatal(err)
			}
			// The index: laid out again from the catalog and counted.
			ix := b.Parts[0].Chapters[0].Pages
			if len(ix) != 1 || ix[0].Blocks[0].Count != strings.Count(tt.index, ",")+1 {
				t.Fatalf("index pages = %+v", ix)
			}
			l, _ := kinds("ancestries")
			ie := catalogIndex(l, findCategory(sys.Info(), "ancestries"), "Therin")
			var names []string
			for _, it := range ie.slice(bookIndexSlice{}) {
				w := it.Name
				if strings.HasPrefix(it.Summary, rewrittenWord) {
					w += "[Rewritten]"
				}
				names = append(names, w)
			}
			if strings.Join(names, ",") != tt.index {
				t.Fatalf("index = %s\nwant    %s", strings.Join(names, ","), tt.index)
			}
			if len(ie.closing) != 1 || ie.closing[0].Summary != polderLine {
				t.Fatalf("closing = %+v", ie.closing)
			}
			// The cards: the printed Elf never reaches anyone who reads it
			// rewritten, left-out peoples are gone, the campaign's follow.
			if got := cardTitles(b); got != tt.cards {
				t.Fatalf("cards = %s\nwant    %s", got, tt.cards)
			}
			pages := b.Parts[0].Chapters[1].Pages
			end := pages[len(pages)-1].Blocks
			if end[len(end)-1].Type != "text" || end[len(end)-1].Text != polderLine {
				t.Fatalf("the chapter must end with the left-out line: %+v", end[len(end)-1])
			}
			var words strings.Builder
			for _, pg := range pages {
				for _, blk := range pg.Blocks {
					for _, it := range blk.Items {
						words.WriteString(it.Summary + it.Text)
					}
				}
			}
			if strings.Contains(words.String(), "Printed elf") {
				t.Fatal("printed words reached a reader who reads the Elf rewritten")
			}
			if strings.Contains(words.String(), "Cursed") != tt.reader.IsDirector {
				t.Fatal("a secret span is the Director's alone")
			}
			// The search finds the entries the reader's chapter lists and
			// answers a left-out name with its one line.
			idx := buildBookFindIndexWith(b, func(cat string) (*indexEntries, error) { return ie, nil })
			if hits := idx.search("elf"); len(hits) != 1 || hits[0].Name != "Sea Elf" {
				t.Fatalf("find elf = %+v", hits)
			}
			if hits := idx.search("polder"); len(hits) != 1 || hits[0].Summary != polderLine {
				t.Fatalf("find polder = %+v", hits)
			}
		})
	}
	// The loaded book is never changed by a reader's copy.
	orig := readingBook()
	r := reader(playerActor)
	if _, err := readerBook(FilterBook(orig, false), sys.Info(), func(cat string) (*CatalogList, error) { return p.BookKind(ctx, sys, cat, r) }, "Therin"); err != nil {
		t.Fatal(err)
	}
	if got := cardTitles(orig); got != "Devil,Dwarf,Elf,Polder,A card about nothing" {
		t.Fatalf("the package's book changed: %s", got)
	}
	// Another system's book reads as its package.
	other := fakeSystem{m: &SystemManifest{ID: "other", Categories: sys.Info().Categories, EntityPresets: sys.Info().EntityPresets}}
	if l, err := p.BookKind(ctx, other, "ancestries", r); l != nil || err != nil {
		t.Fatalf("another system: %v %v", l, err)
	}
}

func TestBookText(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Plain words.", "Plain words."},
		{"<p>One &amp; two.</p><p>Three<br>four</p>", "One & two.\n\nThree\n\nfour"},
	}
	for _, tt := range tests {
		if got := bookText(tt.in); got != tt.want {
			t.Fatalf("bookText(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// A chapter grouped by a property keeps every entry when the Director wrote
// one whose value is a list: it is listed on a last page named with the
// kind's own word, and the chapter is never dropped.
func TestReaderIndexChapter_EntryOutsideTheGroups(t *testing.T) {
	m := readingManifest()
	m.Categories[0].Name = "Ancestries"
	l := &CatalogList{Category: "ancestries", FieldKey: "ancestry", Entries: []CatalogEntry{
		{Slug: "dwarf", Name: "Dwarf", Origin: OriginStandard, Properties: map[string]any{"size": "1M"}},
		{Slug: "polder", Name: "Polder", Origin: OriginStandard, Properties: map[string]any{"size": "1S"}},
		{Slug: "shifter", Name: "Shifter", Origin: OriginCampaign, Properties: map[string]any{"size": []any{"1S", "1M"}}},
	}}
	kinds := func(string) (*CatalogList, error) { return l, nil }
	ch := BookChapter{ID: "peoples-index", Title: "Peoples", Generated: true, Pages: []BookPage{
		{Title: "Size 1M", Blocks: []BookBlock{{Type: "index", Category: "ancestries", Key: "size", Value: "1M", Count: 1}}},
		{Title: "Size 1S", Blocks: []BookBlock{{Type: "index", Category: "ancestries", Key: "size", Value: "1S", Count: 1}}},
	}}
	b, err := readerBook(&Book{Parts: []BookPart{{Title: "Heroes", Chapters: []BookChapter{ch}}}}, m, kinds, "Therin")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Parts[0].Chapters) != 1 {
		t.Fatal("the chapter went because of an entry the Director wrote")
	}
	var titles []string
	pages := b.Parts[0].Chapters[0].Pages
	for _, p := range pages {
		titles = append(titles, p.Title)
	}
	if got := strings.Join(titles, ","); got != "1M,1S,Other ancestries" {
		t.Fatalf("pages = %s", got)
	}
	last := pages[len(pages)-1].Blocks[0]
	ie := catalogIndex(l, findCategory(m, "ancestries"), "Therin")
	got := ie.slice(bookIndexSlice{Key: last.Key, Value: last.Value})
	if last.Count != 1 || len(got) != 1 || got[0].Name != "Shifter" {
		t.Fatalf("the last page = %+v lists %+v", last, got)
	}
}

// TestReaderBook_EntryChapters: a chapter about one entry (a class's own
// chapter) and the links that turn to it follow the reader's catalog, as the
// cards do: gone when left out, the campaign's text when rewritten.
func TestReaderBook_EntryChapters(t *testing.T) {
	p, svc, _, sys := newRulesPages(t)
	ctx := context.Background()
	elf, err := svc.Rewrite(ctx, "c1", dirActor, RewriteInput{FieldKey: "ancestry", Slug: "elf", Name: "Sea Elf"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, "c1", dirActor, elf.ID, UpdateSystemEntryInput{Visibility: patch.Of(EntryVisibilityEveryone)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.LeaveOut(ctx, "c1", dirActor, LeftOutInput{FieldKey: "ancestry", Slug: "polder"}); err != nil {
		t.Fatal(err)
	}
	page := func(text string) []BookPage {
		return []BookPage{{Title: "Basics", Blocks: []BookBlock{{Type: "text", Text: text}}}}
	}
	book := &Book{Parts: []BookPart{{Title: "Heroes", Chapters: []BookChapter{
		{ID: "peoples", Title: "Peoples", Pages: []BookPage{{Title: "All", Blocks: []BookBlock{{Type: "links", Items: []BookItem{
			{Title: "Dwarf", Summary: "Stout.", Chapter: "people-dwarf", Entry: "ancestries/dwarf"},
			{Title: "Elf", Summary: "Printed elf words.", Chapter: "people-elf", Entry: "ancestries/elf"},
			{Title: "Polder", Summary: "Small.", Chapter: "people-polder", Entry: "ancestries/polder"},
		}}}}}},
		{ID: "people-dwarf", Title: "Dwarf", Entry: "ancestries/dwarf", Pages: page("Package dwarf pages.")},
		{ID: "people-elf", Title: "Elf", Entry: "ancestries/elf", Pages: page("Package elf pages.")},
		{ID: "people-polder", Title: "Polder", Entry: "ancestries/polder", Pages: page("Package polder pages.")},
	}}}}
	r := reader(playerActor)
	kinds := func(cat string) (*CatalogList, error) { return p.BookKind(ctx, sys, cat, r) }
	b, err := readerBook(FilterBook(book, false), sys.Info(), kinds, "Therin")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, ch := range b.Parts[0].Chapters {
		ids = append(ids, ch.ID)
	}
	if got := strings.Join(ids, ","); got != "peoples,people-dwarf,people-elf" {
		t.Fatalf("chapters = %s; the left-out Polder's chapter must go", got)
	}
	if got := b.Parts[0].Chapters[1].Pages[0].Blocks[0].Text; got != "Package dwarf pages." {
		t.Fatalf("an entry the campaign keeps reads as the package: %q", got)
	}
	elfCh := b.Parts[0].Chapters[2]
	var text strings.Builder
	for _, pg := range elfCh.Pages {
		for _, blk := range pg.Blocks {
			text.WriteString(blk.Title + "|" + blk.Text + "|")
		}
	}
	if elfCh.Title != "Sea Elf" || strings.Contains(text.String(), "Package elf") || !strings.Contains(text.String(), "Rewritten for Therin") {
		t.Fatalf("a rewritten entry's chapter must be the campaign's: %q %q", elfCh.Title, text.String())
	}
	blocks := b.Parts[0].Chapters[0].Pages[0].Blocks
	var links []string
	for _, it := range blocks[0].Items {
		links = append(links, it.Title+">"+it.Chapter)
		if strings.Contains(it.Summary, "Printed elf") {
			t.Fatal("the printed Elf's words reached a reader who reads it rewritten")
		}
	}
	if got := strings.Join(links, ","); got != "Dwarf>people-dwarf,Sea Elf>people-elf" {
		t.Fatalf("links = %s", got)
	}
	// The campaign's own entries have no chapter, so they follow as cards.
	if len(blocks) != 2 || blocks[1].Type != "cards" || len(blocks[1].Items) == 0 {
		t.Fatalf("the campaign's own entries must follow the links as cards: %+v", blocks)
	}
	// The package's book is never changed by a reader's copy.
	if book.Parts[0].Chapters[2].Title != "Elf" || len(book.Parts[0].Chapters[0].Pages[0].Blocks) != 1 {
		t.Fatal("the package's book changed")
	}
}
