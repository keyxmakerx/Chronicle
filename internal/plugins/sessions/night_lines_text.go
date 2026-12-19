package sessions

import (
	"context"
	"html"
	"regexp"
	"strings"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/pagelink"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// A line is typed into one small input, where the editor's @ picker cannot
// attach (it is a TipTap extension and needs a document). So a line is plain
// text that is turned into HTML here, when it is saved: an `@Exact Page Name`
// the writer may see becomes the same mention anchor the editor writes, and
// everything else is escaped. The check-in reads a line's pages from those
// anchors exactly as it reads a note's.

const (
	// maxLineChars is the longest line, in characters.
	maxLineChars = 500
	// maxLineMentions and maxMentionWords bound the page lookups one line
	// can cause: each @ tries its longest run of words first.
	maxLineMentions = 5
	maxMentionWords = 5
	maxLineLookups  = 15
)

// NightPageRef is a page a line names.
type NightPageRef struct {
	ID   string
	Name string
}

// NightPageResolver finds the page a viewer may see by its exact name
// (ignoring case). It reports false for a name no visible page has, and
// when two visible pages share the name, so a mention never guesses.
type NightPageResolver interface {
	ResolvePage(ctx context.Context, campaignID string, v permissions.Viewer, name string) (NightPageRef, bool, error)
	// VisiblePages reports which of ids v may view now. An id that is absent,
	// belongs to another campaign or is hidden from v maps to false (or is
	// left out). Callers pass a deduplicated, bounded list.
	VisiblePages(ctx context.Context, campaignID string, v permissions.Viewer, ids []string) (map[string]bool, error)
}

// lineText collapses a typed line to one trimmed line and checks its length.
func lineText(raw string) (string, error) {
	t := strings.Join(strings.Fields(raw), " ")
	if t == "" {
		return "", apperror.NewBadRequest("a line needs some text")
	}
	if utf8.RuneCountInString(t) > maxLineChars {
		return "", apperror.NewBadRequest("a line can be at most 500 characters")
	}
	return t, nil
}

// mentionTrail is punctuation that ends a sentence, not a page name.
const mentionTrail = ".,;:!?)]}\"'”’"

func (s *nightEntryService) lineHTML(ctx context.Context, campaignID string, v permissions.Viewer, text string) (string, error) {
	var b strings.Builder
	mentions, lookups := 0, 0
	for i := 0; i < len(text); {
		at := strings.IndexByte(text[i:], '@')
		if at < 0 || s.resolver == nil || mentions >= maxLineMentions {
			b.WriteString(html.EscapeString(text[i:]))
			break
		}
		at += i
		// An @ inside a word (an e-mail address) is not a mention.
		if at > 0 && !strings.ContainsRune(" ([\"'“", lastRune(text[:at])) {
			b.WriteString(html.EscapeString(text[i : at+1]))
			i = at + 1
			continue
		}
		b.WriteString(html.EscapeString(text[i:at]))
		rest := text[at+1:]
		matched := false
		ends := wordEnds(rest, maxMentionWords)
		for n := len(ends); n >= 1 && lookups < maxLineLookups; n-- {
			cand := strings.TrimRight(rest[:ends[n-1]], mentionTrail)
			if utf8.RuneCountInString(cand) < 2 {
				continue
			}
			lookups++
			ref, ok, err := s.resolver.ResolvePage(ctx, campaignID, v, cand)
			if err != nil {
				return "", err
			}
			if !ok {
				continue
			}
			href := html.EscapeString(pagelink.Href(campaignID, ref.ID))
			b.WriteString(`<a class="entity-link" data-mention-id="` + html.EscapeString(ref.ID) + `" href="` + href +
				`" data-entity-preview="` + href + `/preview">` + html.EscapeString(ref.Name) + `</a>`)
			i = at + 1 + len(cand)
			mentions++
			matched = true
			break
		}
		if !matched {
			b.WriteByte('@')
			i = at + 1
		}
	}
	// The same policy every note body passes before it is stored.
	return sanitize.HTML(b.String()), nil
}

// lastRune is the character that ends s, whatever its width.
func lastRune(s string) rune {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

// unlinkHiddenMentions drops the mention anchors of a stored line whose page
// is not in visible, keeping their text. A line's anchors are resolved for its
// writer only, so another reader must not get the id or link of a page they
// cannot open; the words the writer typed stay, since they chose to share
// them. A stored line holds only escaped text and those anchors, so a token
// pass that skips the anchor's start and end tags is enough; the result goes
// through the same sanitizer as every note body.
func unlinkHiddenMentions(body string, visible map[string]bool) string {
	if !strings.Contains(body, "data-mention-id") {
		return body
	}
	var b strings.Builder
	z := xhtml.NewTokenizer(strings.NewReader(body))
	unlinking := false
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			break
		}
		raw := string(z.Raw())
		switch tt {
		case xhtml.StartTagToken:
			tok := z.Token()
			if tok.DataAtom == atom.A {
				id, has := "", false
				for _, a := range tok.Attr {
					if a.Key == "data-mention-id" {
						id, has = a.Val, true
					}
				}
				if has && !visible[id] {
					unlinking = true
					continue
				}
			}
		case xhtml.EndTagToken:
			if unlinking {
				if name, _ := z.TagName(); string(name) == "a" {
					unlinking = false
					continue
				}
			}
		}
		b.WriteString(raw)
	}
	return sanitize.HTML(b.String())
}

// wordEnds returns the byte offset where each of the first max
// space-separated words of s ends.
func wordEnds(s string, max int) []int {
	var ends []int
	for i := 0; i < len(s) && len(ends) < max; {
		j := strings.IndexByte(s[i:], ' ')
		if j < 0 {
			ends = append(ends, len(s))
			break
		}
		if j > 0 {
			ends = append(ends, i+j)
		}
		i += j + 1
	}
	return ends
}

// pageIDPattern is the shape of a page id in a mention anchor; anything else
// is ignored rather than trusted.
var pageIDPattern = regexp.MustCompile(`^[0-9a-fA-F-]{8,64}$`)

// lineMentions returns the distinct page ids a stored line links, in order.
func lineMentions(body string) []string {
	if !strings.Contains(body, "data-mention-id") {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	z := xhtml.NewTokenizer(strings.NewReader(body))
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			return out
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			tok := z.Token()
			if tok.DataAtom != atom.A {
				continue
			}
			for _, a := range tok.Attr {
				if a.Key == "data-mention-id" && pageIDPattern.MatchString(a.Val) && !seen[a.Val] {
					seen[a.Val] = true
					out = append(out, a.Val)
				}
			}
		}
	}
}

// linePlainText is a stored line's text without its markup.
func linePlainText(body string) string {
	var b strings.Builder
	z := xhtml.NewTokenizer(strings.NewReader(body))
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			return strings.Join(strings.Fields(b.String()), " ")
		case xhtml.TextToken:
			b.Write(z.Text())
		}
	}
}

// excerpt cuts text to at most max characters, on a word when it can.
func excerpt(text string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	cut := string(r[:max])
	if i := strings.LastIndexByte(cut, ' '); i > max/2 {
		cut = cut[:i]
	}
	return strings.TrimSpace(cut) + "…"
}
