// Package sanitize provides HTML sanitization for user-generated content.
// Uses bluemonday to strip dangerous HTML (script tags, event handlers,
// javascript: URLs) while preserving safe formatting and Chronicle-specific
// attributes like data-mention-id for @mention links.
package sanitize

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"sync"

	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html"
)

// noteIDPattern is the shape a note link's data-note-id must have.
var noteIDPattern = regexp.MustCompile(`^[0-9a-fA-F-]{8,64}$`)

// sceneIDPattern is the shape a Foundry scene mention's data-scene-id must
// have: Foundry document ids are letters and digits.
var sceneIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

// The rich editor's checklist markup: which list is a checklist, and whether
// an item is ticked. Only these exact values pass; the checkbox <input> the
// editor draws is not kept, since readers style ticked items from the
// attribute and no stored HTML needs a form control.
var (
	taskTypePattern    = regexp.MustCompile(`^(taskList|taskItem)$`)
	taskCheckedPattern = regexp.MustCompile(`^(true|false)$`)
)

// policy is the singleton bluemonday policy for sanitizing user-generated HTML.
// Initialized once via sync.Once for thread-safe lazy initialization.
var (
	policy     *bluemonday.Policy
	policyOnce sync.Once
)

// getPolicy returns the shared sanitization policy, initializing it on first call.
func getPolicy() *bluemonday.Policy {
	policyOnce.Do(func() {
		policy = bluemonday.UGCPolicy()

		// Allow Chronicle-specific data attributes on anchor tags for @mentions
		// and entity preview tooltips.
		policy.AllowAttrs("data-mention-id").OnElements("a")
		policy.AllowAttrs("data-entity-preview").OnElements("a")

		// A [[link]] to a note: only an id-shaped value survives, since
		// readers resolve it to a title through the viewer's visibility.
		policy.AllowAttrs("data-note-id").Matching(noteIDPattern).OnElements("a")

		// Class is allowed here and narrowed to the editor's own names by
		// keepEditorClasses, since the policy can only judge a whole value.
		policy.AllowAttrs("class").Globally()

		// Allow style attribute with a whitelist of safe CSS properties.
		// Restricts to formatting-only properties to prevent CSS-based attacks
		// (e.g., position/overlay abuse, content exfiltration via background-image).
		policy.AllowStyles("color", "background-color", "text-align",
			"font-weight", "font-style", "text-decoration",
			"font-size", "line-height", "margin", "padding",
		).OnElements("span", "p", "div", "td", "th")

		// Allow table elements for rich text tables.
		policy.AllowElements("table", "thead", "tbody", "tfoot", "tr", "td", "th", "colgroup", "col", "caption")
		policy.AllowAttrs("colspan", "rowspan").OnElements("td", "th")

		// Allow data attributes used by the editor for various features.
		policy.AllowAttrs("data-type").OnElements("div", "span")
		policy.AllowAttrs("data-type").Matching(taskTypePattern).OnElements("ul", "li")
		policy.AllowAttrs("data-checked").Matching(taskCheckedPattern).OnElements("li")

		// A mention of a Foundry scene keeps the scene's Foundry id, so the
		// mention stays tied to that scene; only an id-shaped value survives.
		policy.AllowAttrs("data-scene-id").Matching(sceneIDPattern).OnElements("span")

		// Allow inline secrets (GM-only text wrapped in <span data-secret>).
		policy.AllowAttrs("data-secret").OnElements("span")

		// SECURITY NOTE: bluemonday uses an allowlist model. All attributes not
		// explicitly allowed above are stripped. This includes HTMX attributes
		// (hx-get, hx-post, hx-on:*, data-hx-*) and <meta> tags, which could
		// otherwise be used for request forgery or HTMX config override.
	})
	return policy
}

// HTML sanitizes user-generated HTML content by stripping dangerous elements
// (script, iframe, event handlers, javascript: URLs) while preserving safe
// formatting tags and Chronicle-specific attributes.
//
// This MUST be called on all user-provided HTML before storing it in the database.
// The sanitized output is safe for rendering in browsers via innerHTML or Templ's
// Raw() function.
func HTML(input string) string {
	if input == "" {
		return ""
	}
	return keepEditorClasses(getPolicy().Sanitize(input))
}

// editorClassPatterns are the class names the editor, the importers and the
// mention converter write into stored text, and the only ones the stylesheet
// needs there. Any other name would let a writer borrow the site's own layout
// classes (fixed, inset-0 and the like) to cover or move page chrome.
// Names with a variable part match a pattern; the rest are exact.
var editorClassPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^(entity-link|mention-link|note-link|scene-mention|chronicle-secret|chronicle-secret-block|chronicle-table)$`),
	// Link styling the editor puts on every link it writes.
	regexp.MustCompile(`^(text-accent|hover:underline|font-medium|cursor-pointer)$`),
	// Picture, roller and diagram blocks.
	regexp.MustCompile(`^ce-img(--(w\d{1,3}|left|right|center|gm))?$`),
	regexp.MustCompile(`^ce-roll(--t-[a-z][a-z0-9-]{0,63}|--n-\d{1,2})?$`),
	regexp.MustCompile(`^ce-diagram(--gm)?$`),
	// Code block language, as the editor and Markdown import write it.
	regexp.MustCompile(`^language-[A-Za-z0-9_+#.-]{1,32}$`),
}

func editorClass(name string) bool {
	for _, re := range editorClassPatterns {
		if re.MatchString(name) {
			return true
		}
	}
	return false
}

// keepEditorClasses narrows every class attribute of already-sanitised HTML to
// the names in editorClassPatterns, dropping the attribute when none remain.
// Tags without a class are copied byte for byte.
func keepEditorClasses(s string) string {
	if !strings.Contains(s, "class") {
		return s
	}
	z := html.NewTokenizer(strings.NewReader(s))
	var b strings.Builder
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			if z.Err() != io.EOF {
				// The input is a string, so this cannot happen; the
				// sanitised text is the safer thing to hand back than none.
				return s
			}
			return b.String()
		}
		raw := z.Raw()
		if (tt != html.StartTagToken && tt != html.SelfClosingTagToken) || !bytes.Contains(raw, []byte("class")) {
			b.Write(raw)
			continue
		}
		tok := z.Token()
		attrs := tok.Attr[:0:0]
		for _, a := range tok.Attr {
			if a.Key != "class" {
				attrs = append(attrs, a)
				continue
			}
			var keep []string
			for _, name := range strings.Fields(a.Val) {
				if editorClass(name) {
					keep = append(keep, name)
				}
			}
			if len(keep) > 0 {
				a.Val = strings.Join(keep, " ")
				attrs = append(attrs, a)
			}
		}
		tok.Attr = attrs
		b.WriteString(tok.String())
	}
}

// HTMLPtr sanitizes the HTML behind a nullable string pointer and returns a
// fresh pointer to the sanitized value; nil input returns nil. The original
// *p is not mutated.
//
// Defense-in-depth companion to HTML: ingress sanitization (write path) is
// the primary guarantee; calling HTMLPtr on response fields covers
// historical or otherwise-unsanitized rows on the egress path.
func HTMLPtr(p *string) *string {
	if p == nil {
		return nil
	}
	s := HTML(*p)
	return &s
}

// gmPictureRe matches a GM-only picture from the editor: a <figure> whose
// class list holds ce-img--gm. The editor writes a figure as one img plus an
// optional plain-text figcaption, never a nested figure, so the lazy match
// ends at its own closing tag.
var gmPictureRe = regexp.MustCompile(`(?s)<figure\b[^>]*\bclass="[^"]*\bce-img--gm\b[^"]*"[^>]*>.*?</figure>`)

// rollerRe matches a rolling-table roller from the editor: an empty <div>
// whose class list holds ce-roll. The roller is a DM tool, so players never
// get it; only what the DM puts into the text reaches them.
var rollerRe = regexp.MustCompile(`(?s)<div\b[^>]*\bclass="[^"]*\bce-roll\b[^"]*"[^>]*>.*?</div>`)

// gmDiagramRe matches a GM-only diagram from the editor: a <pre> whose class
// list holds ce-diagram--gm. The diagram's Mermaid source is stored as the
// <pre>'s escaped text, so a literal closing tag cannot occur inside it and
// the lazy match ends at the diagram's own </pre>.
var gmDiagramRe = regexp.MustCompile(`(?s)<pre\b[^>]*\bclass="[^"]*\bce-diagram--gm\b[^"]*"[^>]*>.*?</pre>`)

// StripSecretsHTML removes all <span data-secret>...</span> elements,
// GM-only pictures, GM-only diagrams and rolling-table rollers from HTML, used
// to hide GM-only content from players.
func StripSecretsHTML(html string) string {
	return RedactSecretsHTML(html, "")
}

// RedactSecretsHTML is StripSecretsHTML that leaves marker where each GM-only
// part was, so a caller that shows the stripped text can say a part is not
// shown instead of presenting a sentence with a hole in it. marker is spliced
// in as is, so it must be text that is safe in HTML.
func RedactSecretsHTML(html, marker string) string {
	if html == "" {
		return ""
	}
	html = gmPictureRe.ReplaceAllString(html, marker)
	html = gmDiagramRe.ReplaceAllString(html, marker)
	html = rollerRe.ReplaceAllString(html, marker)
	out, _ := stripSecretSpans(html, marker)
	return out
}

// stripSecretSpans removes every <span data-secret> element and returns the
// remaining HTML plus how many secret spans it removed. It tracks span depth
// from each secret's opening tag because API and import paths can submit
// nested spans, and a lazy "first </span>" match would leave the tail of the
// secret in the output. An unclosed secret is removed to the end of the
// input: failing closed is safer than leaking. Untouched markup is copied
// byte for byte from the tokenizer's raw output.
func stripSecretSpans(src, marker string) (string, int) {
	z := html.NewTokenizer(strings.NewReader(src))
	var out strings.Builder
	out.Grow(len(src))
	depth, count := 0, 0
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			// Raw bytes already consumed are emitted below; the error token
			// itself carries none, so stopping here keeps the input intact.
			return out.String(), count
		}
		raw := z.Raw()
		if depth > 0 {
			switch tt {
			case html.StartTagToken:
				if name, _ := z.TagName(); string(name) == "span" {
					depth++
				}
			case html.EndTagToken:
				if name, _ := z.TagName(); string(name) == "span" {
					depth--
				}
			}
			continue
		}
		if tt == html.StartTagToken || tt == html.SelfClosingTagToken {
			name, hasAttr := z.TagName()
			if string(name) == "span" && hasAttr && hasSecretAttr(z) {
				count++
				out.WriteString(marker)
				if tt == html.StartTagToken {
					depth = 1
				}
				continue
			}
		}
		out.Write(raw)
	}
}

// hasSecretAttr reports whether the tokenizer's current tag carries data-secret.
func hasSecretAttr(z *html.Tokenizer) bool {
	for {
		key, _, more := z.TagAttr()
		if string(key) == "data-secret" {
			return true
		}
		if !more {
			return false
		}
	}
}

// CountSecrets reports how many GM-only parts a page's HTML holds: secret
// passages, GM-only pictures and GM-only diagrams. It uses the same patterns
// and order as StripSecretsHTML so the count matches exactly what a player
// copy would lose; rollers are a DM tool, not page content, and are not
// counted. Pictures and diagrams are removed before spans are counted so a
// part is never counted twice.
func CountSecrets(html string) (passages, pictures, diagrams int) {
	if html == "" {
		return 0, 0, 0
	}
	pictures = len(gmPictureRe.FindAllStringIndex(html, -1))
	html = gmPictureRe.ReplaceAllString(html, "")
	diagrams = len(gmDiagramRe.FindAllStringIndex(html, -1))
	html = gmDiagramRe.ReplaceAllString(html, "")
	_, passages = stripSecretSpans(html, "")
	return passages, pictures, diagrams
}

// CountRollers reports how many rolling-table rollers a page's HTML holds,
// for an import that would replace the text around them.
func CountRollers(html string) int {
	return len(rollerRe.FindAllStringIndex(html, -1))
}

// StripSecretsJSON removes nodes marked with the "secret" mark, secret blocks,
// GM-only pictures, GM-only diagrams and rolling-table rollers from ProseMirror JSON content,
// and template prompts from the lines that carry them. Returns the modified JSON string. If the input
// is not valid ProseMirror JSON, it is returned unchanged.
func StripSecretsJSON(jsonStr string) string {
	return stripSecretsJSON(jsonStr, false)
}

// StripSecretsKeepPromptsJSON is StripSecretsJSON for someone about to write
// on the text: the prompts stay, since they are there to be read by a writer.
func StripSecretsKeepPromptsJSON(jsonStr string) string {
	return stripSecretsJSON(jsonStr, true)
}

func stripSecretsJSON(jsonStr string, keepPrompts bool) string {
	if jsonStr == "" {
		return ""
	}

	var doc map[string]interface{}
	if err := json.Unmarshal([]byte(jsonStr), &doc); err != nil {
		if inner, ok := wrappedJSON(jsonStr); ok {
			if out, err := json.Marshal(stripSecretsJSON(inner, keepPrompts)); err == nil {
				return string(out)
			}
		}
		return jsonStr
	}

	stripSecretNodes(doc, keepPrompts)

	out, err := json.Marshal(doc)
	if err != nil {
		return jsonStr
	}
	return string(out)
}

// stripSecretNodes recursively walks ProseMirror JSON and removes every
// node that carries a "secret" mark: text, and inline nodes such as a
// [[note]] link, which would otherwise show a player what a secret links to.
func stripSecretNodes(node map[string]interface{}, keepPrompts bool) {
	content, ok := node["content"].([]interface{})
	if !ok {
		return
	}

	var filtered []interface{}
	for _, child := range content {
		childMap, ok := child.(map[string]interface{})
		if !ok {
			filtered = append(filtered, child)
			continue
		}

		if isGMOnly(childMap) {
			continue // strip this node
		}

		// A template's writing prompt is an editing hint, never page content.
		if attrs, ok := childMap["attrs"].(map[string]interface{}); ok && !keepPrompts {
			delete(attrs, "prompt")
		}
		// Recurse into child nodes.
		stripSecretNodes(childMap, keepPrompts)
		filtered = append(filtered, childMap)
	}
	node["content"] = filtered
}

// isGMOnly reports whether a player's copy leaves this node out.
func isGMOnly(node map[string]interface{}) bool {
	return hasSecretMark(node) || node["type"] == "secretBlock" || isGMPicture(node) || isGMDiagram(node) || node["type"] == "rollTable"
}

// isGMPicture reports whether a node is an editor picture marked GM-only.
func isGMPicture(node map[string]interface{}) bool {
	if node["type"] != "chronicleImage" {
		return false
	}
	attrs, _ := node["attrs"].(map[string]interface{})
	gm, _ := attrs["gmOnly"].(bool)
	return gm
}

// isGMDiagram reports whether a node is an editor diagram marked GM-only.
func isGMDiagram(node map[string]interface{}) bool {
	if node["type"] != "diagram" {
		return false
	}
	attrs, _ := node["attrs"].(map[string]interface{})
	gm, _ := attrs["gmOnly"].(bool)
	return gm
}

// hasSecretMark returns true if a ProseMirror node has a mark of type "secret".
func hasSecretMark(node map[string]interface{}) bool {
	marks, ok := node["marks"].([]interface{})
	if !ok {
		return false
	}
	for _, m := range marks {
		markMap, ok := m.(map[string]interface{})
		if !ok {
			continue
		}
		if markMap["type"] == "secret" {
			return true
		}
	}
	return false
}

// HasSecrets reports whether stored editor content holds anything
// StripSecretsHTML or StripSecretsJSON would remove: secret passages, GM-only
// pictures and diagrams, and rollers. A writer who is served the stripped
// copy must not save over such content, or the GM-only parts are lost.
func HasSecrets(jsonStr, htmlStr string) bool {
	if htmlStr != "" && StripSecretsHTML(htmlStr) != htmlStr {
		return true
	}
	if jsonStr == "" {
		return false
	}
	var doc map[string]interface{}
	if err := json.Unmarshal([]byte(jsonStr), &doc); err != nil {
		inner, ok := wrappedJSON(jsonStr)
		return ok && HasSecrets(inner, "")
	}
	return hasSecretNodes(doc)
}

// wrappedJSON opens a document that was stored as a JSON string of itself,
// so its GM-only parts are found the same as in a plain one.
func wrappedJSON(s string) (string, bool) {
	var inner string
	if err := json.Unmarshal([]byte(s), &inner); err != nil {
		return "", false
	}
	return inner, true
}

// hasSecretNodes reports whether any node under node is one stripSecretNodes
// removes.
func hasSecretNodes(node map[string]interface{}) bool {
	content, _ := node["content"].([]interface{})
	for _, child := range content {
		childMap, ok := child.(map[string]interface{})
		if !ok {
			continue
		}
		if isGMOnly(childMap) {
			return true
		}
		if hasSecretNodes(childMap) {
			return true
		}
	}
	return false
}
