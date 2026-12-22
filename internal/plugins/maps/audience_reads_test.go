package maps

import (
	"strings"
	"testing"
)

// A live event for players says a pin is restricted without saying to whom,
// and the stand-in admits nobody a client checks it for.
func TestRulesOnTheWire(t *testing.T) {
	str := func(s string) *string { return &s }
	for name, raw := range map[string]*string{"none": nil, "empty": str(""), "no lists": str(`{}`)} {
		if got := RulesOnTheWire(raw); got != raw {
			t.Errorf("%s: changed to %v", name, *got)
		}
	}
	for name, raw := range map[string]string{
		"allowed": `{"allowed_users":["u-ana"]}`, "denied": `{"denied_users":["u-ana"]}`, "unreadable": `{u-ana`,
	} {
		got := RulesOnTheWire(&raw)
		if got == nil || strings.Contains(*got, "u-ana") {
			t.Fatalf("%s: sent %v", name, got)
		}
		if r := ParseVisibilityRules(got); r == nil || r.Allows("u-ana") || r.Allows("u-bo") {
			t.Errorf("%s: the stand-in admits someone", name)
		}
	}
}
