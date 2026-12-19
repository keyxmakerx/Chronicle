package systems

import (
	"fmt"
	"strings"
)

// A cards or flaps item that names its entry and leaves out its text takes
// the text from the package's data, so a rule is written once in data/*.json
// and the book shows it instead of a retyped copy. The data is read through
// loadIndexEntries, the same cached loader the rules-index chapters and the
// entry card use, so any category the manifest declares counts, the rules
// glossary included. Only the entry's name, summary and description are
// used, never its properties, so no gm_only field can reach the book.

// fillBookEntries fills b in place; b is FilterBook's copy, whose blocks are
// its own, but an item list is shared with the loaded book, so it is
// replaced, never changed in place.
func fillBookEntries(b *Book, sysDir string, m *SystemManifest, director bool) {
	if b == nil || m == nil {
		return
	}
	loaded := map[string]*indexEntries{}
	loadErr := map[string]error{}
	lookup := func(cat, slug string) (ReferenceItem, string) {
		if m.DirectorOnly(cat) && !director {
			return ReferenceItem{}, "not available"
		}
		ie, ok := loaded[cat]
		if !ok {
			var err error
			if ie, err = loadIndexEntries(sysDir, m, cat); err != nil {
				loadErr[cat] = err
			}
			loaded[cat] = ie
		}
		if err := loadErr[cat]; err != nil {
			return ReferenceItem{}, err.Error()
		}
		for _, it := range ie.items {
			if it.ID == slug {
				return it, ""
			}
		}
		return ReferenceItem{}, fmt.Sprintf("%s has no entry %q", cat, slug)
	}

	for pi := range b.Parts {
		for ci := range b.Parts[pi].Chapters {
			pages := b.Parts[pi].Chapters[ci].Pages
			for gi := range pages {
				for bi := range pages[gi].Blocks {
					blk := &pages[gi].Blocks[bi]
					if blk.Type != "cards" && blk.Type != "flaps" {
						continue
					}
					blk.Items = fillItems(blk.Type, blk.Items, director, lookup)
				}
			}
		}
	}
}

// fillItems returns the block's items with each entry-only item filled. A
// problem is shown to Directors in the item's own text, so the author sees
// which entry is wrong; a player's copy drops the item.
func fillItems(blockType string, items []BookItem, director bool, lookup func(cat, slug string) (ReferenceItem, string)) []BookItem {
	need := false
	for _, it := range items {
		if it.Entry != "" && strings.TrimSpace(it.Text) == "" {
			need = true
		}
	}
	if !need {
		return items
	}
	out := make([]BookItem, 0, len(items))
	for _, it := range items {
		if it.Entry == "" || strings.TrimSpace(it.Text) != "" {
			out = append(out, it)
			continue
		}
		cat, slug, _ := strings.Cut(it.Entry, "/")
		ref, problem := lookup(cat, slug)
		text := ref.Description
		if strings.TrimSpace(text) == "" {
			text = ref.Summary
		}
		if problem == "" && strings.TrimSpace(text) == "" {
			problem = it.Entry + " has no text"
		}
		if problem != "" {
			if director {
				if strings.TrimSpace(it.Title) == "" {
					it.Title = it.Entry
				}
				it.Text = "Problem: " + problem
				out = append(out, it)
			}
			continue
		}
		if strings.TrimSpace(it.Title) == "" {
			it.Title = ref.Name
		}
		it.Text = refMarkupToTerms(strings.TrimSpace(text))
		if it.Summary == "" && blockType == "cards" {
			it.Summary = flattenRefMarkup(ref.Summary)
		}
		out = append(out, it)
	}
	return out
}
