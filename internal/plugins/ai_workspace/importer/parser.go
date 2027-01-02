// parser.go splits multi-page AI-generated markdown into ParsedPage
// structs. The canonical multi-page boundary is a YAML front-matter
// opener (`---\n` at the start of a line, only when FM mode is
// active for the input). H1 is NOT a split signal when FM mode is
// active — the AI's body can legitimately contain `#` lines.
//
// When no front-matter blocks appear anywhere in the input, the
// parser falls back to H1 splitting: each `# Heading` starts a new
// page, matching the prompt template's instruction to AI tools.

package importer

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// validVisibilities enumerates the allowed `visibility:` values.
// Anything else (e.g. "PUBLIC") is a parse error per-row.
var validVisibilities = map[string]bool{
	"private": true,
	"dm_only": true,
	"public":  true,
}

// visibilityAliases are the words records take for who can see, read the
// same on a page, so an AI need not keep two vocabularies.
var visibilityAliases = map[string]string{"everyone": "public"}

// h1Re matches a Markdown H1 heading at the start of a line. Used
// for both the per-page name resolution + the fallback split when
// no front-matter exists.
var h1Re = regexp.MustCompile(`(?m)^# +(.+?)\s*$`)

// fmOpenRe matches a `---` fence line (3+ dashes — AI output often
// emits `----`; Markdown treats 3+ as equivalent). Anchored at line
// start; trailing whitespace/CR tolerated for CRLF pastes. NOTE: a
// Markdown horizontal rule is the SAME token — splitPages tells the
// two apart by looking at what follows (see yamlKeyLineRe), so a
// `---` divider inside a page body doesn't corrupt the split.
var fmOpenRe = regexp.MustCompile(`(?m)^-{3,}\s*$`)

// yamlKeyLineRe matches a line that plausibly starts a YAML mapping
// entry (`name: …`, `entity_type: …`). Used to distinguish a real
// front-matter opener (followed by keys) from a horizontal rule
// (followed by prose).
var yamlKeyLineRe = regexp.MustCompile(`^\s*[A-Za-z_][\w-]*\s*:`)

// Parse splits raw multi-page markdown into a slice of ParsedPage.
// Each page is independently parsed + classified; one bad page
// doesn't poison the rest. The slice preserves input order so the
// review screen renders pages top-to-bottom matching the operator's
// paste / file list.
//
// Status classification (StatusConflict / StatusNewCategory) is NOT
// done here: the parser never reads the campaign. The Classifier does
// conflict + category lookup after parsing.
func Parse(input string) []ParsedPage {
	now := time.Now()
	pages := splitPages(input)
	out := make([]ParsedPage, 0, len(pages))
	for i, raw := range pages {
		p := parseOnePage(raw)
		p.SourceIndex = i
		p.Raw = raw
		p.ParsedAt = now
		out = append(out, p)
	}
	return out
}

// splitPages divides the input into raw page strings using the FM-
// opener as the canonical boundary. Falls back to H1 split when no
// FM appears anywhere — operators sometimes paste AI output that
// has H1s without FM.
//
// A page is "opener `---` line ... closer `---` line ... body". The
// fmOpenRe regex matches BOTH opener and closer fences; we pair
// them odd/even to identify openers, then slice between consecutive
// openers (or to EOF for the last).
func splitPages(input string) []string {
	input = strings.TrimSpace(unwrapFences(input))
	if input == "" {
		return nil
	}

	fmIdx := fmOpenRe.FindAllStringIndex(input, -1)
	if len(fmIdx) == 0 {
		return splitByH1(input)
	}

	// Classify each fence as opener / closer / stray by CONTENT, not
	// by blind odd/even pairing — a horizontal rule in a body or a
	// missing closer would otherwise shift the pairing and corrupt
	// every page after it.
	//
	// A fence is an OPENER iff the first non-blank line after it
	// looks like a YAML key (`name: …`). Its CLOSER is the next
	// fence — consumed only when everything between them still looks
	// like front-matter; otherwise the block is unclosed and the
	// error stays contained to that one page (parseOnePage reports
	// it precisely). A fence followed by prose is a horizontal rule
	// and is ignored.
	// A block runs from its opener to where the next one begins; prevEnd is
	// where the block before it ends, which is past the shared fence when one
	// fence closes a block and opens the next.
	type bound struct{ start, prevEnd int }
	bounds := make([]bound, 0, len(fmIdx)/2+1)
	for i := 0; i < len(fmIdx); i++ {
		after := input[fmIdx[i][1]:]
		if !yamlKeyLineRe.MatchString(firstNonBlankLine(after)) {
			continue // horizontal rule / stray fence — not a page boundary
		}
		bounds = append(bounds, bound{start: fmIdx[i][0], prevEnd: fmIdx[i][0]})
		// Consume the matching closer when the span between reads as
		// front-matter, so the closer can't be misread as an opener.
		for i+1 < len(fmIdx) && plausibleFrontMatter(input[fmIdx[i][1]:fmIdx[i+1][0]]) {
			i++
			// A closer followed straight away by another block's front
			// matter and its own closer opens that block too. An AI that
			// writes one `---` between a block with no body and the next
			// block would otherwise hide the next block in the first one's
			// body, where nothing reads it.
			if i+1 < len(fmIdx) && startsBlock(input[fmIdx[i][1]:fmIdx[i+1][0]]) {
				bounds = append(bounds, bound{start: fmIdx[i][0], prevEnd: fmIdx[i][1]})
				continue
			}
			break
		}
	}
	if len(bounds) == 0 {
		return splitByH1(input)
	}

	out := make([]string, 0, len(bounds))
	for i, b := range bounds {
		end := len(input)
		if i+1 < len(bounds) {
			end = bounds[i+1].prevEnd
		}
		page := strings.TrimSpace(input[b.start:end])
		if page != "" {
			out = append(out, page)
		}
	}
	return out
}

// blockKeyRe matches the keys that name a block: every block has a `kind:` or
// a `name:`.
var blockKeyRe = regexp.MustCompile(`(?m)^(kind|name)\s*:`)

// startsBlock reports whether span, the text between a closing fence and the
// next fence, is a whole front-matter block of its own rather than the start
// of a body: it reads as front matter and carries a `kind:` or `name:` key.
// Body prose that happens to look like `Word: text` lines rarely names a key
// this way, and when it does the extra block shows on the review screen
// rather than vanishing.
func startsBlock(span string) bool {
	return yamlKeyLineRe.MatchString(firstNonBlankLine(span)) &&
		plausibleFrontMatter(span) && blockKeyRe.MatchString(span)
}

// firstNonBlankLine returns the first line of s that contains a
// non-whitespace character ("" when none). Bounded scan — fence
// classification only ever needs the line right after the fence.
func firstNonBlankLine(s string) string {
	for _, line := range strings.SplitN(s, "\n", 64) {
		if strings.TrimSpace(line) != "" {
			return line
		}
	}
	return ""
}

// plausibleFrontMatter reports whether span reads as the inside of a
// front-matter block: every non-blank line is a YAML key line, a
// list/continuation (`- …` or indented), or a comment. Used only to
// decide whether the fence after span is this block's closer — a
// false negative just means a missing-closer error surfaces on that
// page, so this errs strict rather than swallowing body text.
func plausibleFrontMatter(span string) bool {
	for _, line := range strings.Split(span, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if yamlKeyLineRe.MatchString(line) || strings.HasPrefix(t, "- ") ||
			strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		return false
	}
	return true
}

// splitByH1 is the fallback splitter — used only when the input
// has no front-matter anywhere. Each `# Heading` line starts a new
// page; content before the first H1 is discarded as preamble.
func splitByH1(input string) []string {
	matches := h1Re.FindAllStringIndex(input, -1)
	if len(matches) == 0 {
		// Single page, no H1, no FM — treat the whole input as
		// one un-named page. Status classification will mark it as
		// a parse error (no name).
		return []string{input}
	}
	out := make([]string, 0, len(matches))
	for i, ix := range matches {
		start := ix[0]
		end := len(input)
		if i+1 < len(matches) {
			end = matches[i+1][0]
		}
		page := strings.TrimSpace(input[start:end])
		if page != "" {
			out = append(out, page)
		}
	}
	return out
}

// parseOnePage extracts front-matter + body + classifies one raw
// page string. Returns a ParsedPage with Status set to StatusNew
// on success or StatusParseError with ParseError populated.
//
// Category/conflict classification happens in the Classifier: this
// function is repo-free.
func parseOnePage(raw string) ParsedPage {
	p := ParsedPage{Body: strings.TrimSpace(raw)}

	// Detect + strip front-matter.
	if strings.HasPrefix(p.Body, "---") {
		body, fm, fmRaw, err := extractFrontMatter(p.Body)
		if err != nil {
			p.Status = StatusParseError
			p.ParseError = err.Error()
			return p
		}
		p.HasFrontMatter = true
		p.FrontMatter = fm
		p.Body = dropTrailingFence(body)
		_ = yaml.Unmarshal([]byte(fmRaw), &p.Fields)
		// A key the page committer doesn't read would be dropped while the
		// rest of the block applies, so the change would be reported done
		// without it. Refuse the block instead (records check their own keys).
		if unknown := unknownYAMLKeys(fmRaw); len(unknown) > 0 && !p.IsRecord() {
			p.Status = StatusParseError
			p.ParseError = unknownKeysError(unknown)
			return p
		}
	}

	// Resolve the page name.
	if p.FrontMatter.Name != "" {
		p.Name = strings.TrimSpace(p.FrontMatter.Name)
	} else if m := h1Re.FindStringSubmatch(p.Body); len(m) >= 2 {
		p.Name = strings.TrimSpace(m[1])
		if p.HasFrontMatter {
			p.Warnings = append(p.Warnings,
				"No `name:` in front-matter; using first H1 as name")
		}
	}

	p.Body = dropTitleHeading(p.Body, p.Name)

	// A record's keys, name and body are checked by its kind, not here.
	if p.IsRecord() {
		switch p.FrontMatter.Action {
		case "":
			p.FrontMatter.Action = ActionCreate
		case ActionCreate, ActionUpdate, ActionDelete:
		default:
			p.Status = StatusParseError
			p.ParseError = fmt.Sprintf(
				"action: %q is not valid (must be one of create, update, delete)", p.FrontMatter.Action)
			return p
		}
		p.Status = StatusNew
		return p
	}

	// known_as renames the page inside one era, so it means nothing alone.
	if strings.TrimSpace(p.FrontMatter.KnownAs) != "" && !p.FrontMatter.IsEra() {
		p.Status = StatusParseError
		p.ParseError = "known_as: only works together with era: (it is the page's name in that era). " +
			"Add the era's name as `era:`, or remove known_as."
		return p
	}

	// rename_to renames a page that exists; an era's own name is known_as.
	if _, has := p.Fields["rename_to"]; has {
		if msg := renameProblem(p.FrontMatter); msg != "" {
			p.Status = StatusParseError
			p.ParseError = msg
			return p
		}
	}

	// A page sits in a folder or under a parent page, never both.
	// ("none" on either side is fine: it only takes the page out of one.)
	_, hasParent := p.FrontMatter.ParentKey()
	_, hasFolder := p.FrontMatter.FolderName()
	if hasParent && hasFolder {
		p.Status = StatusParseError
		p.ParseError = "parent: and folder: can't be used together (a page sits under a parent page or in a folder, not both). " +
			"Keep one of them."
		return p
	}

	// Validate visibility enum BEFORE checking name — a bad
	// visibility value is the noisier failure mode and the operator
	// notices it first. An era block never changes the usual page's
	// settings, so its visibility is ignored (with a warning) unchecked.
	if v := strings.TrimSpace(p.FrontMatter.Visibility); v != "" && !p.FrontMatter.IsEra() {
		if a, ok := visibilityAliases[v]; ok {
			v, p.FrontMatter.Visibility = a, a
		}
		if !validVisibilities[v] {
			p.Status = StatusParseError
			p.ParseError = fmt.Sprintf(
				"visibility: %q is not valid (must be one of private, dm_only, public)", v)
			return p
		}
	}

	// Validate + default the action field. Empty defaults to "create".
	// Per-action required-field validation lives below (after the
	// name check).
	switch p.FrontMatter.Action {
	case "":
		p.FrontMatter.Action = ActionCreate
	case ActionCreate, ActionUpdate, ActionDelete:
		// ok
	default:
		p.Status = StatusParseError
		p.ParseError = fmt.Sprintf(
			"action: %q is not valid (must be one of create, update, delete)",
			p.FrontMatter.Action)
		return p
	}

	// Empty body is a soft warning, not an error: a create makes a page
	// with no text and an update keeps the page's text. A delete ignores
	// its body, so text there is warned about without blocking the commit.
	if p.FrontMatter.IsEra() {
		p.Warnings = append(p.Warnings, eraIgnoredWarnings(p.FrontMatter)...)
	}
	// An empty body is meaningful on an era block: it leaves that era's
	// text as it was.
	if strings.TrimSpace(p.Body) == "" {
		if p.FrontMatter.Action != ActionDelete && !p.FrontMatter.IsEra() {
			p.Warnings = append(p.Warnings, "Page body is empty")
		}
	} else if p.FrontMatter.Action == ActionDelete {
		p.Warnings = append(p.Warnings,
			"Body content is ignored for action: delete; the entity is removed by name")
	}

	if !p.HasName() {
		p.Status = StatusParseError
		p.ParseError = "Could not determine page name " +
			"(no `name:` in front-matter and no `#` H1 heading in body)"
		return p
	}

	// Status remains "new" at parser-level; the Classifier may change it
	// to StatusConflict or StatusNewCategory once it has campaign
	// context.
	p.Status = StatusNew
	return p
}

// trailingFenceRe is a `---` on its own as the last line of a body.
var trailingFenceRe = regexp.MustCompile(`(?:^|\n)[ \t]*-{3,}[ \t]*$`)

// dropTrailingFence takes off a `---` an AI wrote to close its block. Left in,
// Markdown reads it as an underline and turns the last paragraph into a
// heading. A divider with nothing after it divides nothing, so none is lost.
func dropTrailingFence(body string) string {
	for {
		cut := strings.TrimRight(trailingFenceRe.ReplaceAllString(body, ""), " \t\r\n")
		if cut == body {
			return body
		}
		body = cut
	}
}

// extractFrontMatter splits a page's leading `---...---` block from
// the body. Returns the body (front-matter and its fences removed),
// the parsed FrontMatter, the RAW yaml bytes (for unknown-key
// detection), or an error if the block is malformed.
//
// Error wording is operator-facing — kept human-readable; no raw
// library prefixes ("yaml:") reach the review screen.
func extractFrontMatter(s string) (body string, fm FrontMatter, rawYAML string, err error) {
	// Match: opening `---\n`, then yaml content, then `---\n` on its
	// own line. The opening fence is already known to start at
	// position 0 (caller checks HasPrefix).
	lines := strings.SplitN(s, "\n", 2)
	if len(lines) < 2 {
		return "", fm, "", fmt.Errorf(
			"front-matter block is missing its closing `---` line (the opening fence is on the only line)")
	}
	rest := lines[1]
	closeIdx := fmOpenRe.FindStringIndex(rest)
	if closeIdx == nil {
		return "", fm, "", fmt.Errorf(
			"front-matter block is missing its closing `---` line — add `---` on its own line after the YAML keys")
	}
	// If the span up to that fence doesn't read as front-matter, the
	// fence we found is a horizontal rule in the body and the REAL
	// closer is missing — say that precisely instead of letting the
	// YAML parser emit a confusing error about body prose.
	if !plausibleFrontMatter(rest[:closeIdx[0]]) {
		return "", fm, "", fmt.Errorf(
			"front-matter block is missing its closing `---` line (the next `---` found looks like a divider inside the body) — add `---` on its own line right after the YAML keys")
	}
	rawYAML = rest[:closeIdx[0]]
	body = strings.TrimSpace(rest[closeIdx[1]:])

	if err := yaml.Unmarshal([]byte(rawYAML), &fm); err != nil {
		return "", FrontMatter{}, "",
			fmt.Errorf("front-matter could not be read as YAML — %s",
				humanizeYAMLError(err))
	}
	return body, fm, rawYAML, nil
}

// humanizeYAMLError strips the `yaml:` prefix from a yaml.v3 error
// and surfaces a friendly hint when the error message matches common
// failure patterns (unindented mapping, unquoted colon-bearing
// value, etc.). Falls back to the cleaned message verbatim when no
// pattern matches.
func humanizeYAMLError(err error) string {
	msg := err.Error()
	// yaml.v3 always prefixes with "yaml:" — strip it so operator
	// doesn't see library jargon.
	msg = strings.TrimPrefix(msg, "yaml: ")
	msg = strings.TrimPrefix(msg, "yaml:")
	switch {
	case strings.Contains(msg, "mapping values are not allowed"):
		return msg + " (check that values containing `:` are quoted, e.g. `name: \"Some: Name\"`)"
	case strings.Contains(msg, "did not find expected"):
		return msg + " (check the indentation + that lists use `-` markers)"
	case strings.Contains(msg, "could not find expected ':'"):
		return msg + " (each key must be followed by `:` and a space before the value)"
	default:
		return msg
	}
}

// eraIgnoredWarnings names the front-matter keys an era block carries that
// it does not act on: an era's version never changes the usual page's type,
// visibility, parent or tags.
func eraIgnoredWarnings(f FrontMatter) []string {
	var ignored []string
	if f.Type != "" {
		ignored = append(ignored, "type")
	}
	if f.Subcategory != "" {
		ignored = append(ignored, "subcategory")
	}
	if f.Visibility != "" {
		ignored = append(ignored, "visibility")
	}
	if f.Parent != "" {
		ignored = append(ignored, "parent")
	}
	if f.Folder != "" {
		ignored = append(ignored, "folder")
	}
	if len(f.Tags) > 0 {
		ignored = append(ignored, "tags")
	}
	if f.Layout != "" {
		ignored = append(ignored, "layout")
	}
	if len(ignored) == 0 {
		return nil
	}
	return []string{"An era block only writes that era's version of the page, so these keys are ignored: " +
		strings.Join(ignored, ", ")}
}

// renameProblem is why a page block's `rename_to` can't be used, "" when it can.
func renameProblem(fm FrontMatter) string {
	switch {
	case fm.IsEra():
		return "rename_to: can't be used with era:; the page's name in an era is known_as:."
	case fm.Action != ActionUpdate:
		return "rename_to: only renames a page that exists; add `action: update` and name the page by its current name."
	case fm.NewName() == "":
		return "rename_to: needs the page's new name."
	case len(fm.NewName()) > 200:
		return "rename_to: is too long (a page name is at most 200 characters)."
	}
	return ""
}

// unknownKeysError names the keys a page block can't use and the ones it can.
func unknownKeysError(unknown []string) string {
	return "Unknown key(s) on a page block: " + strings.Join(unknown, ", ") +
		". Nothing in this block was changed. A page block takes name, type, subcategory, visibility, tags, " +
		"action, parent, folder, layout, fields, era, known_as, rename_to and reason; " +
		"a sheet value goes under fields:."
}

// unknownYAMLKeys returns the top-level YAML keys that aren't in
// the FrontMatter schema; a page block with any is refused
// (unknownKeysError). Tolerant of comments + blank lines.
func unknownYAMLKeys(rawYAML string) []string {
	known := map[string]bool{
		"name": true, "type": true, "subcategory": true,
		"visibility": true, "tags": true,
		"action": true, "kind": true, "parent": true,
		"era": true, "known_as": true, "reason": true, "fields": true,
		"folder": true, "layout": true, "rename_to": true,
	}
	var unknown []string
	for _, line := range strings.Split(rawYAML, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		// Top-level key is `<word>:` (with indentation 0).
		// Skip indented lines (those are values of multi-line keys).
		if line != strings.TrimLeft(line, " \t") {
			continue
		}
		colon := strings.IndexByte(t, ':')
		if colon < 0 {
			continue
		}
		key := strings.TrimSpace(t[:colon])
		if key == "" {
			continue
		}
		if !known[key] {
			unknown = append(unknown, key)
		}
	}
	return unknown
}

// dropTitleHeading takes off a body's opening `# Name` line when it repeats
// the block's name. The page already shows its name as its title, so a kept
// heading shows the name twice, and the export would hand it back to the AI
// as part of the text.
func dropTitleHeading(body, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return body
	}
	first, rest, _ := strings.Cut(strings.TrimLeft(body, " \t\r\n"), "\n")
	m := h1Re.FindStringSubmatch(first)
	if len(m) < 2 || !strings.EqualFold(strings.TrimSpace(m[1]), name) {
		return body
	}
	return strings.TrimSpace(rest)
}
