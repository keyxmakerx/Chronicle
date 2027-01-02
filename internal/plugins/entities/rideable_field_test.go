package entities

import "testing"

func TestCheckRideable(t *testing.T) {
	cases := []struct {
		name    string
		in      map[string]any
		want    any
		carried bool
	}{
		{"absent", map[string]any{"ev": 4}, nil, false},
		{"marked", map[string]any{"rideable": true}, true, true},
		{"false is stored as cleared", map[string]any{"rideable": false}, nil, true},
		{"null clears", map[string]any{"rideable": nil}, nil, true},
		{"a category's own text field is left alone", map[string]any{"rideable": "yes"}, "yes", true},
	}
	for _, c := range cases {
		checkRideable(c.in)
		v, carried := c.in[RideableFieldKey]
		if carried != c.carried || v != c.want {
			t.Errorf("%s: got %v (carried %v), want %v", c.name, v, carried, c.want)
		}
	}
}
