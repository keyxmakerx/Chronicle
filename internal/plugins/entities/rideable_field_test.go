package entities

import "testing"

func TestCheckRideable(t *testing.T) {
	cases := []struct {
		name    string
		in      map[string]any
		wantErr bool
		want    any
		carried bool
	}{
		{"absent", map[string]any{"ev": 4}, false, nil, false},
		{"marked", map[string]any{"rideable": true}, false, true, true},
		{"false is stored as nothing", map[string]any{"rideable": false}, false, nil, true},
		{"null clears", map[string]any{"rideable": nil}, false, nil, true},
		{"text refused", map[string]any{"rideable": "yes"}, true, nil, true},
		{"number refused", map[string]any{"rideable": float64(1)}, true, nil, true},
	}
	for _, c := range cases {
		err := checkRideable(c.in)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v", c.name, err)
			continue
		}
		if c.wantErr {
			continue
		}
		v, carried := c.in[RideableFieldKey]
		if carried != c.carried || v != c.want {
			t.Errorf("%s: got %v (carried %v), want %v", c.name, v, carried, c.want)
		}
	}
}
