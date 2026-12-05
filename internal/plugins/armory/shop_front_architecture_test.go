package armory

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestShopFrontArchitecture(t *testing.T) {
	const base = `"style":"stone","colour":"#A68562","awning":"none","sign":"board","wares":[],"lamp":true,"closed":"shutters"`
	const architecture = `{"layout":"canal","roof":"gable","windows":"leaded","entry":"square","masonry":"timber"}`
	raw := `{"facade":"quiet-foundry",` + base + `,"architecture":` + architecture + `}`
	canonical, err := NormalizeShopFront([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}

	var saved ShopFront
	if err := json.Unmarshal(canonical, &saved); err != nil {
		t.Fatal(err)
	}
	want := ShopFrontArchitecture{Layout: "canal", Roof: "gable", Windows: "leaded", Entry: "square", Masonry: "timber"}
	if saved.Architecture == nil || *saved.Architecture != want || saved.Facade != "quiet-foundry" {
		t.Fatalf("bad round-trip: %s", canonical)
	}

	saved.Facade = ""
	parts, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	parts, err = NormalizeShopFront(parts)
	if err != nil || !strings.Contains(string(parts), architecture) || strings.Contains(string(parts), `"facade"`) {
		t.Fatalf("switching back to parts lost architecture: %s (%v)", parts, err)
	}

	for _, old := range []string{`{` + base + `}`, `{` + base + `,"architecture":null}`} {
		got, err := NormalizeShopFront([]byte(old))
		if err != nil || strings.Contains(string(got), "architecture") {
			t.Fatalf("classic front changed: %s (%v)", got, err)
		}
	}

	invalid := map[string]string{
		"empty":         `{}`,
		"string":        `"canal"`,
		"array":         `[]`,
		"roof":          strings.Replace(architecture, "gable", "glass", 1),
		"layout":        strings.Replace(architecture, "canal", "theatre", 1),
		"windows":       strings.Replace(architecture, "leaded", "none", 1),
		"entry":         strings.Replace(architecture, "square", "spherical", 1),
		"masonry":       strings.Replace(architecture, "timber", "glazed", 1),
		"unknown field": strings.TrimSuffix(architecture, "}") + `,"extra":"value"}`,
	}
	for name, shape := range invalid {
		t.Run(name, func(t *testing.T) {
			got, err := NormalizeShopFront([]byte(`{` + base + `,"architecture":` + shape + `}`))
			if err == nil {
				t.Fatalf("invalid architecture accepted: %s", got)
			}
		})
	}
}

func TestShopFrontRooftopAndSigns(t *testing.T) {
	const base = `"style":"stone","colour":"#a68562","awning":"none","wares":[],"lamp":true,"closed":"shutters"`
	const parts = `"layout":"market","roof":"gable","windows":"sash","entry":"arch","masonry":"brick"`
	for _, ok := range []string{
		`{` + base + `,"sign":"trade","architecture":{` + parts + `,"feature":"bell"}}`,
		`{` + base + `,"sign":"window","architecture":{` + parts + `,"feature":""}}`,
		`{` + base + `,"sign":"carved"}`,
	} {
		if _, err := NormalizeShopFront([]byte(ok)); err != nil {
			t.Errorf("refused %s: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`{` + base + `,"sign":"neon"}`,
		`{` + base + `,"sign":"board","architecture":{` + parts + `,"feature":"dragon"}}`,
	} {
		if _, err := NormalizeShopFront([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	got, _ := NormalizeShopFront([]byte(`{` + base + `,"sign":"board","architecture":{` + parts + `}}`))
	if strings.Contains(string(got), "feature") {
		t.Errorf("an empty feature should not be stored: %s", got)
	}
}
