package campaigns

import (
	"encoding/json"
	"testing"
)

// A page in an import file that doesn't say who may see it is read as hidden.
func TestExportEntity_MissingPrivacyIsHidden(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"name":"A"}`:                    true,
		`{"name":"A","is_private":null}`:  true,
		`{"name":"A","is_private":true}`:  true,
		`{"name":"A","is_private":false}`: false,
	} {
		var e ExportEntity
		if err := json.Unmarshal([]byte(raw), &e); err != nil {
			t.Fatal(err)
		}
		if e.IsPrivate != want || e.Name != "A" {
			t.Errorf("%s: private = %v, name %q; want %v", raw, e.IsPrivate, e.Name, want)
		}
	}
	b, _ := json.Marshal(ExportEntity{Name: "Open", IsPrivate: false})
	var back ExportEntity
	if err := json.Unmarshal(b, &back); err != nil || back.IsPrivate {
		t.Errorf("an open page came back hidden from its own export: %s (%v)", b, err)
	}
}
