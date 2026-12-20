package systems

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// The rules library lists every glossary entry of the package by kind
// (condition, action, movement ...) and says where the data uses it. A data
// entry uses a rule when its text carries {@category term|shown} markup, so
// the library follows the data: a new entry or a new reference appears
// without anyone writing a list. What a reader sees is what their own book
// lists (book_reading.go): Director-only kinds and fields never reach
// players, and a kind the campaign rewrote is counted from the campaign's
// entries.

// maxLibraryUses bounds the names listed under one source kind; the count
// beside it stays whole.
const maxLibraryUses = 300

// LibraryEntry is one rule as the library's list shows it.
type LibraryEntry struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Summary string `json:"summary,omitempty"`
	// Count is how many data entries use the rule.
	Count int `json:"count"`
}

// LibraryKind is one kind of rule: the glossary's own category.
type LibraryKind struct {
	Slug    string         `json:"slug"`
	Label   string         `json:"label"`
	Count   int            `json:"count"`
	Entries []LibraryEntry `json:"entries"`
}

// LibraryUse is one data entry that uses a rule, with a short line saying
// which one it is (class, level, cost).
type LibraryUse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Meta string `json:"meta,omitempty"`
	// URL is where the row opens, set for a campaign page and absent for
	// package data, which has no page of its own.
	URL string `json:"url,omitempty"`
}

// LibraryUseGroup is the uses from one source kind (abilities, monsters).
type LibraryUseGroup struct {
	Category string       `json:"category"`
	Label    string       `json:"label"`
	Count    int          `json:"count"`
	Items    []LibraryUse `json:"items"`
	// More says the list was cut short, so the count is "at least".
	More bool `json:"more,omitempty"`
}

// LibraryPlace is where the book itself treats a rule.
type LibraryPlace struct {
	Chapter      string `json:"chapter"`
	ChapterTitle string `json:"chapterTitle"`
	Page         int    `json:"page"`
	PageTitle    string `json:"pageTitle,omitempty"`
}

// LibraryFull is the whole entry of one rule.
type LibraryFull struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Summary string `json:"summary,omitempty"`
	// Text is the description in the book's own markup, so the rule words in
	// it are hover terms.
	Text string `json:"text,omitempty"`
}

// LibraryDetail is the answer for one rule.
type LibraryDetail struct {
	Entry  LibraryFull       `json:"entry"`
	UsedBy []LibraryUseGroup `json:"usedBy"`
	Book   *LibraryPlace     `json:"book,omitempty"`
}

// libraryKindLabels name the kinds a package's glossary usually has; any other kind
// is its own word with an s.
var libraryKindLabels = []struct{ slug, label string }{
	{"condition", "Conditions"}, {"action", "Actions"}, {"movement", "Movement"},
	{"combat", "Combat"}, {"keyword", "Keywords"}, {"duration", "Durations"},
	{"resource", "Resources"},
}

func libraryKindLabel(slug string) string {
	for _, k := range libraryKindLabels {
		if k.slug == slug {
			return k.label
		}
	}
	w := strings.ReplaceAll(slug, "_", " ")
	if w == "" {
		return "Terms"
	}
	w = strings.ToUpper(w[:1]) + w[1:]
	switch {
	case strings.HasSuffix(w, "s"):
		return w
	case strings.HasSuffix(w, "y"):
		return w[:len(w)-1] + "ies"
	}
	return w + "s"
}

func libraryKindRank(slug string) int {
	for i, k := range libraryKindLabels {
		if k.slug == slug {
			return i
		}
	}
	return len(libraryKindLabels)
}

// libraryRule is a glossary entry the reader may see.
type libraryRule struct {
	e    glossaryEntry
	slug string
	cat  string
}

// libraryRules reads the glossary the book names. Entries of a Director-only
// kind are left out for players, as the hover words are (rules_terms.go).
// glossCat is the data category of the glossary file itself, which is never
// a source of uses. A package with no book glossary has no library.
func libraryRules(sysDir string, m *SystemManifest, director bool) (rules []libraryRule, glossCat string, err error) {
	if !HasBook(sysDir) {
		return nil, "", nil
	}
	var idx bookIndexYAML
	if err := decodeBookFile(filepath.Join(sysDir, bookDirName, bookIndexFile), &idx); err != nil {
		return nil, "", fmt.Errorf("%s: %w", bookIndexFile, err)
	}
	if idx.Glossary == "" {
		return nil, "", nil
	}
	glossCat = strings.TrimSuffix(idx.Glossary, ".json")
	entries, err := readGlossaryEntries(sysDir, idx.Glossary)
	if err != nil {
		return nil, "", fmt.Errorf("%s: glossary: %w", bookIndexFile, err)
	}
	seen := map[string]bool{}
	for _, e := range entries {
		name := strings.TrimSpace(e.Name)
		if name == "" {
			continue
		}
		cat := strings.ToLower(strings.TrimSpace(e.Category))
		if cat == "" {
			cat = "term"
		}
		if !director && m != nil && m.DirectorOnly(cat) {
			continue
		}
		slug := strings.TrimSpace(e.Slug)
		if slug == "" {
			slug = NormalizeTermKey(name)
		}
		if seen[cat+"/"+slug] {
			continue
		}
		seen[cat+"/"+slug] = true
		rules = append(rules, libraryRule{e: e, slug: slug, cat: cat})
	}
	return rules, glossCat, nil
}

// libraryTermIndex maps every key a reference may name a rule by (its slug
// or its words, as NormalizeTermKey reads them) to the rule's place in
// rules. A name wins a clash with another rule's slug, as in the hover words.
func libraryTermIndex(rules []libraryRule) map[string]int {
	out := map[string]int{}
	for i, r := range rules {
		if k := NormalizeTermKey(r.slug); k != "" {
			if _, taken := out[k]; !taken {
				out[k] = i
			}
		}
	}
	for i, r := range rules {
		out[NormalizeTermKey(r.e.Name)] = i
	}
	return out
}

// itemRefs are the rule keys an entry's text names: all of them, and those
// outside the Director-only fields.
type itemRefs struct{ all, open []string }

// refKeys lists the distinct rule keys the {@category term|shown} markup in
// the strings names, in the order first met.
func refKeys(strs []string, seen map[string]bool, out []string) []string {
	for _, s := range strs {
		if !strings.Contains(s, "{@") {
			continue
		}
		for _, m := range glossaryRefPattern.FindAllStringSubmatch(s, -1) {
			k := NormalizeTermKey(m[1])
			if k != "" && !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

// walkStrings collects every string inside a decoded JSON value.
func walkStrings(v any, out []string) []string {
	switch x := v.(type) {
	case string:
		return append(out, x)
	case []any:
		for _, e := range x {
			out = walkStrings(e, out)
		}
	case map[string]any:
		for _, e := range x {
			out = walkStrings(e, out)
		}
	}
	return out
}

// scanItemRefs reads the rule markup out of one entry. Properties a manifest
// field marks Director-only count only for Directors.
func scanItemRefs(it ReferenceItem, ie *indexEntries) itemRefs {
	var open, all []string
	open = append(open, it.Summary, it.Description)
	for k, v := range it.Properties {
		if ie != nil && ie.gmOnly(k) {
			all = walkStrings(v, all)
			continue
		}
		open = walkStrings(v, open)
	}
	seenOpen, seenAll := map[string]bool{}, map[string]bool{}
	r := itemRefs{open: refKeys(open, seenOpen, nil)}
	for _, k := range r.open {
		seenAll[k] = true
	}
	r.all = refKeys(all, seenAll, append([]string(nil), r.open...))
	return r
}

// A package's data changes only with a package update, so each file's
// references are read once. Entries are keyed by id.
const maxLibraryRefFiles = 32

var libraryRefCache = struct {
	sync.Mutex
	m map[string]libraryRefEntry
}{m: map[string]libraryRefEntry{}}

type libraryRefEntry struct {
	size, mtime int64
	refs        map[string]itemRefs
}

// packageRefs is each entry's rule references of one package data file.
func packageRefs(sysDir, cat string, ie *indexEntries) map[string]itemRefs {
	path := filepath.Join(sysDir, "data", cat+".json")
	info, err := os.Stat(path)
	if err != nil {
		return scanAll(ie)
	}
	libraryRefCache.Lock()
	ce, ok := libraryRefCache.m[path]
	libraryRefCache.Unlock()
	if ok && ce.size == info.Size() && ce.mtime == info.ModTime().UnixNano() {
		return ce.refs
	}
	refs := scanAll(ie)
	libraryRefCache.Lock()
	evictOne(libraryRefCache.m, path, maxLibraryRefFiles)
	libraryRefCache.m[path] = libraryRefEntry{size: info.Size(), mtime: info.ModTime().UnixNano(), refs: refs}
	libraryRefCache.Unlock()
	return refs
}

func scanAll(ie *indexEntries) map[string]itemRefs {
	out := make(map[string]itemRefs, len(ie.items))
	for _, it := range ie.items {
		out[it.ID] = scanItemRefs(it, ie)
	}
	return out
}

// libraryInput is what one reader's library is built from.
type libraryInput struct {
	sysDir       string
	manifest     *SystemManifest
	director     bool
	kinds        BookKindList
	campaignName string
}

// library is the built answer, ready to list or to open one rule.
type library struct {
	glossCat string
	rules    []libraryRule
	kinds    []LibraryKind
	// uses holds, per rule index, each source kind's uses in name order.
	uses  []map[string][]LibraryUse
	order []string // source categories in manifest order
	label map[string]string
}

func (l *library) groups(i int) []LibraryUseGroup {
	var out []LibraryUseGroup
	for _, cat := range l.order {
		u := l.uses[i][cat]
		if len(u) == 0 {
			continue
		}
		g := LibraryUseGroup{Category: cat, Label: l.label[cat], Count: len(u), Items: u}
		if len(g.Items) > maxLibraryUses {
			g.Items = g.Items[:maxLibraryUses]
		}
		out = append(out, g)
	}
	return out
}

func (l *library) total(i int) int {
	n := 0
	for _, u := range l.uses[i] {
		n += len(u)
	}
	return n
}

// buildLibrary reads the rules and counts, for the reader, which entries of
// every data category use each one.
func buildLibrary(in libraryInput) (*library, error) {
	rules, glossCat, err := libraryRules(in.sysDir, in.manifest, in.director)
	if err != nil {
		return nil, err
	}
	l := &library{glossCat: glossCat, rules: rules, label: map[string]string{}}
	l.uses = make([]map[string][]LibraryUse, len(rules))
	for i := range l.uses {
		l.uses[i] = map[string][]LibraryUse{}
	}
	terms := libraryTermIndex(rules)
	kinds := memoKinds(in.kinds)
	if in.manifest != nil && len(rules) > 0 {
		for _, def := range in.manifest.Categories {
			if def.Slug == glossCat || (!in.director && in.manifest.DirectorOnly(def.Slug)) {
				continue
			}
			var ie *indexEntries
			var refs map[string]itemRefs
			if list, kerr := kinds(def.Slug); kerr == nil && list != nil {
				// The reader's own entries: rewritten ones read as the campaign's.
				ie = catalogIndex(list, &def, in.campaignName)
			} else if pe, perr := loadIndexEntries(in.sysDir, in.manifest, def.Slug); perr == nil {
				ie, refs = pe, packageRefs(in.sysDir, def.Slug, pe)
			}
			if ie == nil {
				continue
			}
			l.order = append(l.order, def.Slug)
			l.label[def.Slug] = def.Name
			for _, it := range ie.items {
				r, ok := refs[it.ID]
				if refs == nil {
					r = scanItemRefs(it, ie)
				} else if !ok {
					continue
				}
				keys := r.open
				if in.director {
					keys = r.all
				}
				used := map[int]bool{}
				for _, k := range keys {
					if i, found := terms[k]; found && !used[i] {
						used[i] = true
						l.uses[i][def.Slug] = append(l.uses[i][def.Slug], LibraryUse{Slug: it.ID, Name: it.Name, Meta: useMeta(it, ie, in.director)})
					}
				}
			}
		}
	}
	byKind := map[string]*LibraryKind{}
	for i, r := range rules {
		k := byKind[r.cat]
		if k == nil {
			k = &LibraryKind{Slug: r.cat, Label: libraryKindLabel(r.cat)}
			byKind[r.cat] = k
		}
		sum := r.e.Summary
		if sum == "" {
			sum = r.e.Description
		}
		k.Entries = append(k.Entries, LibraryEntry{Slug: r.slug, Name: strings.TrimSpace(r.e.Name), Summary: PlainTermText(sum), Count: l.total(i)})
	}
	for _, k := range byKind {
		sort.SliceStable(k.Entries, func(a, b int) bool { return lessFold(k.Entries[a].Name, k.Entries[b].Name) })
		k.Count = len(k.Entries)
		l.kinds = append(l.kinds, *k)
	}
	sort.SliceStable(l.kinds, func(a, b int) bool {
		ra, rb := libraryKindRank(l.kinds[a].Slug), libraryKindRank(l.kinds[b].Slug)
		if ra != rb {
			return ra < rb
		}
		return l.kinds[a].Slug < l.kinds[b].Slug
	})
	return l, nil
}

// useMeta is the short line under a use: who it belongs to, its level and
// its cost or role, from whichever of those the data has.
func useMeta(it ReferenceItem, ie *indexEntries, director bool) string {
	get := func(keys ...string) string {
		for _, k := range keys {
			if !director && ie.gmOnly(k) {
				continue
			}
			if v := groupValue(it, k); v != "" {
				return v
			}
		}
		return ""
	}
	var parts []string
	if v := get("class", "organization", "type", "group"); v != "" {
		parts = append(parts, v)
	}
	if v := get("level"); v != "" {
		parts = append(parts, "level "+v)
	}
	if v := get("cost", "role"); v != "" {
		parts = append(parts, v)
	}
	return strings.Join(parts, " · ")
}

// find is the rule of one kind and slug.
func (l *library) find(cat, slug string) (int, bool) {
	for i, r := range l.rules {
		if r.cat == cat && r.slug == slug {
			return i, true
		}
	}
	return 0, false
}

// detail is the full entry of the rule at index i.
func (l *library) detail(i int) LibraryDetail {
	r := l.rules[i]
	text := strings.TrimSpace(r.e.Description)
	if text == "" {
		text = strings.TrimSpace(r.e.Summary)
	}
	full := LibraryFull{Slug: r.slug, Name: strings.TrimSpace(r.e.Name), Kind: r.cat, Label: libraryKindLabel(r.cat),
		Summary: PlainTermText(r.e.Summary), Text: refMarkupToTerms(text)}
	if full.Summary == PlainTermText(text) {
		full.Summary = ""
	}
	return LibraryDetail{Entry: full, UsedBy: l.groups(i)}
}

// bookPlace is the first page of the reader's book that treats the rule: a
// card or flap tied to it with entry:, the generated page that lists it, or
// else a page whose text uses its [[term]]. Nil when the book has none.
func bookPlace(b *Book, glossCat string, r libraryRule, load func() (*indexEntries, error)) *LibraryPlace {
	if b == nil {
		return nil
	}
	ref := glossCat + "/" + r.slug
	keys := map[string]bool{NormalizeTermKey(r.slug): true, NormalizeTermKey(r.e.Name): true}
	var mention *LibraryPlace
	for _, p := range b.Parts {
		for _, ch := range p.Chapters {
			if ch.Generated {
				continue
			}
			for pi, pg := range ch.Pages {
				for _, blk := range pg.Blocks {
					for _, it := range blk.Items {
						if it.Entry == ref {
							return &LibraryPlace{Chapter: ch.ID, ChapterTitle: ch.Title, Page: pi, PageTitle: pg.Title}
						}
					}
					if mention == nil && blockNamesTerm(blk, keys) {
						mention = &LibraryPlace{Chapter: ch.ID, ChapterTitle: ch.Title, Page: pi, PageTitle: pg.Title}
					}
				}
			}
		}
	}
	if glossCat != "" {
		if _, hit, err := findBookEntry(b, glossCat, r.slug, load); err == nil && hit != nil {
			title := hit.Chapter
			for _, ch := range indexChapters(b) {
				if ch.ID == hit.Chapter {
					title = ch.Title
				}
			}
			return &LibraryPlace{Chapter: hit.Chapter, ChapterTitle: title, Page: hit.Page, PageTitle: hit.PageTitle}
		}
	}
	return mention
}

// blockNamesTerm reports whether a written block uses [[term]] for one of
// the keys. A Director-only block is not looked at: the reader's book has
// already dropped what they may not see.
func blockNamesTerm(b BookBlock, keys map[string]bool) bool {
	texts := []string{b.Text, b.Title, b.Note}
	texts = append(texts, b.Steps...)
	for _, it := range b.Items {
		texts = append(texts, it.Text, it.Summary)
	}
	for _, t := range texts {
		if !strings.Contains(t, "[[") {
			continue
		}
		for _, m := range termBracketPattern.FindAllStringSubmatch(t, -1) {
			if keys[NormalizeTermKey(m[1])] {
				return true
			}
		}
	}
	return false
}

// LibraryHit is one rule the editor's @ picker offers: the same fields a page
// row carries (name, and its kind where a page shows its type) plus the two
// addresses the inserted link needs.
type LibraryHit struct {
	Cat      string `json:"cat"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	TypeName string `json:"type_name"`
	URL      string `json:"url"`
	Preview  string `json:"preview"`
	// Same is the address of the rule's own entry among the system's pages,
	// which the page search lists too; the picker drops that row so the rule
	// is offered once.
	Same string `json:"same"`
}

// maxLibraryHits keeps the picker's rule rows to a handful below the pages.
const maxLibraryHits = 6

// libraryKindWord is the kind as one rule is described by it ("Condition"),
// where the library's list labels the whole group ("Conditions").
func libraryKindWord(slug string) string {
	w := strings.TrimSpace(strings.ReplaceAll(slug, "_", " "))
	if w == "" {
		return "Rule"
	}
	return strings.ToUpper(w[:1]) + w[1:]
}

// search finds rules whose name contains q, names that start with it first.
// The library is already sliced to the reader, so a Director-only rule can
// never come back for a player. root is the Rules page address the links are
// built on.
func (l *library) search(q, root string) []LibraryHit {
	q = strings.ToLower(strings.TrimSpace(q))
	if len([]rune(q)) < 2 {
		return []LibraryHit{}
	}
	type scored struct {
		i      int
		prefix bool
	}
	var found []scored
	for i, r := range l.rules {
		n := strings.ToLower(strings.TrimSpace(r.e.Name))
		if strings.HasPrefix(n, q) {
			found = append(found, scored{i, true})
		} else if strings.Contains(n, q) {
			found = append(found, scored{i, false})
		}
	}
	sort.SliceStable(found, func(a, b int) bool {
		if found[a].prefix != found[b].prefix {
			return found[a].prefix
		}
		return lessFold(l.rules[found[a].i].e.Name, l.rules[found[b].i].e.Name)
	})
	if len(found) > maxLibraryHits {
		found = found[:maxLibraryHits]
	}
	out := make([]LibraryHit, 0, len(found))
	for _, f := range found {
		r := l.rules[f.i]
		// The segments are slugs the package author chose, so they are escaped
		// before they land in an address. The hash uses __ rather than / so it
		// stays a valid CSS id: htmx looks the hash up with querySelector on a
		// boosted visit and throws on a slash.
		seg := url.PathEscape(r.cat) + "/" + url.PathEscape(r.slug)
		out = append(out, LibraryHit{
			Cat: r.cat, Slug: r.slug, Name: strings.TrimSpace(r.e.Name), TypeName: libraryKindWord(r.cat),
			URL:     root + "#library__" + url.PathEscape(r.cat) + "__" + url.PathEscape(r.slug),
			Preview: root + "/book/library/" + seg + "/preview",
			Same:    root + "/" + url.PathEscape(l.glossCat) + "/" + url.PathEscape(r.slug),
		})
	}
	return out
}

// LibraryPreview is the hover card of one rule, in the shape the shared card
// (entity_tooltip.js) reads for a page, so a rule word shows the same card.
type LibraryPreview struct {
	Name      string `json:"name"`
	TypeName  string `json:"type_name"`
	TypeIcon  string `json:"type_icon"`
	TypeLabel string `json:"type_label"`
	// LinkLabel names the card's link, which opens the Rules page rather than a page.
	LinkLabel    string            `json:"link_label"`
	ImagePath    string            `json:"image_path"`
	TokenPath    string            `json:"token_path"`
	IsPrivate    bool              `json:"is_private"`
	Attributes   []previewAttrJSON `json:"attributes"`
	EntryExcerpt string            `json:"entry_excerpt"`
}

type previewAttrJSON struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// maxPreviewExcerpt keeps the card to a few lines.
const maxPreviewExcerpt = 400

// preview is the card for the rule at index i. The text is the plain form of
// the rule's own words, cut at a word, and the book's place is one row when
// the reader's book treats the rule.
func (l *library) preview(i int, place *LibraryPlace) LibraryPreview {
	r := l.rules[i]
	text := strings.TrimSpace(r.e.Description)
	if text == "" {
		text = strings.TrimSpace(r.e.Summary)
	}
	text = PlainTermText(text)
	if rs := []rune(text); len(rs) > maxPreviewExcerpt {
		cut := string(rs[:maxPreviewExcerpt])
		if sp := strings.LastIndex(cut, " "); sp > maxPreviewExcerpt/2 {
			cut = cut[:sp]
		}
		text = strings.TrimRight(cut, " ,;:.") + "\u2026"
	}
	p := LibraryPreview{
		Name: strings.TrimSpace(r.e.Name), TypeName: libraryKindWord(r.cat),
		Attributes: []previewAttrJSON{}, EntryExcerpt: text, LinkLabel: "Open in Rules",
	}
	if place != nil {
		where := place.ChapterTitle
		if place.PageTitle != "" {
			where += " \u00B7 " + place.PageTitle
		}
		p.Attributes = append(p.Attributes, previewAttrJSON{Label: "In the book", Value: where})
	}
	return p
}
