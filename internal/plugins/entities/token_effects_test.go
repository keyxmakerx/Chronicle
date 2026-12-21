package entities

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func TestNormaliseTokenEffects(t *testing.T) {
	got, err := normaliseTokenEffects(map[string]any{"Repent!": map[string]any{"dazed": "halo"}, "Blue  Tears": map[string]any{"dazed": ""}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"repent!": map[string]any{"dazed": "halo"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	for _, v := range []any{nil, map[string]any{}, map[string]any{"web": map[string]any{}}} {
		if got, err := normaliseTokenEffects(v); err != nil || got != nil {
			t.Fatalf("normaliseTokenEffects(%#v) = %#v, %v; want nil", v, got, err)
		}
	}
	for _, v := range []any{"halo", []any{"x"}, map[string]any{"web": "net"}, map[string]any{"web": map[string]any{"restrained": 3}}, map[string]any{"web": map[string]any{"Restrained": "net"}}} {
		if _, err := normaliseTokenEffects(v); err == nil {
			t.Fatalf("normaliseTokenEffects(%#v) must be refused", v)
		}
	}
}

func TestOwnerMayWriteTokenEffects(t *testing.T) {
	if !tokenFieldKeys[TokenEffectsFieldKey] {
		t.Fatal("token_effects must be a token key, so an owner may set their hero's looks")
	}
	if err := checkOwnerTokenField(TokenEffectsFieldKey, map[string]any{"judgment": map[string]any{"judged": "mark"}}); err != nil {
		t.Fatal(err)
	}
	if err := checkOwnerTokenField(TokenEffectsFieldKey, "not an object"); err == nil {
		t.Fatal("a value that is not an object must be refused")
	}
}

// The Hero stage limits a hero to the looks offered to players; a hero is a
// page of a claimable category or a system's character preset.
func TestIsHeroCategory(t *testing.T) {
	character, creature := "character", "creature"
	cases := []struct {
		name string
		et   *EntityType
		want bool
	}{
		{"none", nil, false},
		{"character preset", &EntityType{PresetCategory: &character}, true},
		{"creature preset", &EntityType{PresetCategory: &creature}, false},
		{"plain", &EntityType{Slug: "places"}, false},
	}
	for _, c := range cases {
		if got := isHeroCategory(c.et); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestEffectLooksTab(t *testing.T) {
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "camp-1", Settings: `{"effect_looks":{"defaults":{"dazed":"halo"}}}`}}
	tab := EffectLooksTabFactory(nil)(cc)
	if tab.ID != EffectLooksTabID || tab.Section != "effectlooks" || tab.Label != "Tokens and effects" {
		t.Fatalf("tab = %+v", tab)
	}
	var buf bytes.Buffer
	if err := tab.Content.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{`data-widget="effect-looks"`, `data-campaign-id="camp-1"`, `&#34;dazed&#34;:&#34;halo&#34;`, "/static/js/condition_looks/preview.js"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s\n%s", want, out)
		}
	}
	empty := EffectLooksTabFactory(nil)(&campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c2"}})
	buf.Reset()
	if err := empty.Content.Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `data-current="{}"`) {
		t.Errorf("an unset campaign does not start from {}\n%s", buf.String())
	}
}
