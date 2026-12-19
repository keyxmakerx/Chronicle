package dmscreen

import (
	"encoding/json"
	"testing"
)

func TestBuildPatchPackageFeatures(t *testing.T) {
	tests := []struct {
		name string
		cur  any
		want string
	}{
		{"empty sheet", nil, `[{"description":"d","level":2,"name":"Rage"}]`},
		{"name already there, any case, is kept as is", `[{"name":"RAGE"}]`, `[{"name":"RAGE"}]`},
		{"existing entries stay, new one is added after", `["Old"]`, `["Old",{"description":"d","level":2,"name":"Rage"}]`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			row := &LevelRow{Level: 2, Gives: []LevelGive{{Kind: "feature", Name: "Rage", Description: "d", Level: 2}}}
			hero := &LevelUpHero{Fields: map[string]any{"features_json": tc.cur}}
			patch, err := buildPatch(2, row, hero, &LevelUpPicks{}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := patch["features_json"].(string)
			if !ok {
				if tc.want != tc.cur {
					t.Fatalf("no write, want %s", tc.want)
				}
				return
			}
			var a, b any
			_ = json.Unmarshal([]byte(got), &a)
			_ = json.Unmarshal([]byte(tc.want), &b)
			ga, _ := json.Marshal(a)
			gb, _ := json.Marshal(b)
			if string(ga) != string(gb) {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}
