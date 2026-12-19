package sanitize

import (
	"strings"
	"testing"
)

// A rule link in page text is a plain link with a hover-card address and no
// data-mention-id, so it survives saving and is never mistaken for a page
// mention (which readers' views replace with "a hidden page" when the id is
// not a page they may open).
func TestRuleLinkSurvivesAndIsNotAMention(t *testing.T) {
	in := `<p><a href="/campaigns/c/systems/ds#library__condition__bleeding" data-entity-preview="/campaigns/c/systems/ds/book/library/condition/bleeding/preview">Bleeding</a></p>`
	out := HTML(in)
	for _, want := range []string{`href="/campaigns/c/systems/ds#library__condition__bleeding"`, `data-entity-preview="/campaigns/c/systems/ds/book/library/condition/bleeding/preview"`} {
		if !strings.Contains(out, want) {
			t.Errorf("sanitized link lacks %s: %s", want, out)
		}
	}
	if ids := MentionIDs(out); len(ids) != 0 {
		t.Errorf("rule link read as page mentions %v", ids)
	}
	if hidden, n := HideMentions(out, func(string) bool { return false }); n != 0 || hidden != out {
		t.Errorf("rule link hidden for a reader: %s", hidden)
	}
}
