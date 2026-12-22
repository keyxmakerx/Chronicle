package sanitize

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestSecretsInWrappedJSON pins that a document stored as a JSON string of
// itself loses its GM-only parts like any other, and still opens afterwards.
func TestSecretsInWrappedJSON(t *testing.T) {
	doc := `{"type":"doc","content":[{"type":"paragraph","content":[` +
		`{"type":"text","text":"Lore."},{"type":"text","text":"vampire","marks":[{"type":"secret"}]}]}]}`
	b, _ := json.Marshal(doc)
	wrapped := string(b)

	if !HasSecrets(wrapped, "") {
		t.Error("HasSecrets missed a secret in a wrapped document")
	}
	out := StripSecretsJSON(wrapped)
	if strings.Contains(out, "vampire") || !strings.Contains(out, "Lore.") {
		t.Errorf("StripSecretsJSON = %s", out)
	}
	var inner string
	if err := json.Unmarshal([]byte(out), &inner); err != nil || !json.Valid([]byte(inner)) {
		t.Errorf("the answer is no longer a wrapped document: %s", out)
	}
	if got := StripSecretsJSON(`"just words"`); got != `"just words"` || HasSecrets(got, "") {
		t.Errorf("a plain string changed: %s", got)
	}
}
