package campaigns

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

func TestAbilityLookKey(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Blue Tears", "blue tears"},
		{"  blue   tears ", "blue tears"},
		{"Repent!", "repent!"},
		{"", ""},
		{"   ", ""},
		{"bad\x07bell", ""},
		{strings.Repeat("a", 81), ""},
		{strings.Repeat("a", 80), strings.Repeat("a", 80)},
	} {
		if got := AbilityLookKey(tc.in); got != tc.want {
			t.Errorf("AbilityLookKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEffectLooksNormalise(t *testing.T) {
	t.Run("nil and empty clear", func(t *testing.T) {
		for _, l := range []*EffectLooks{nil, {}, {Defaults: map[string]string{"dazed": ""}}} {
			got, err := l.Normalise()
			if err != nil || got != nil {
				t.Fatalf("Normalise(%+v) = %+v, %v; want nil, nil", l, got, err)
			}
		}
	})
	t.Run("keeps a full choice", func(t *testing.T) {
		got, err := (&EffectLooks{
			Defaults:   map[string]string{"dazed": "stars", "restrained": "manacles"},
			Offered:    map[string][]string{"dazed": {"stars", "halo", "stars"}, "slowed": {}},
			Abilities:  map[string]map[string]string{"Blue  Tears": {"dazed": "sand"}, "blue tears": {"slowed": "clock"}},
			NoGuess:    true,
			TokenFrame: "fire",
		}).Normalise()
		if err != nil {
			t.Fatal(err)
		}
		if got.Defaults["dazed"] != "stars" || len(got.Offered["dazed"]) != 2 {
			t.Fatalf("defaults or offered lost: %+v", got)
		}
		if l, ok := got.Offered["slowed"]; !ok || len(l) != 0 {
			t.Fatalf("an empty offer must be kept as offering nothing: %+v", got.Offered)
		}
		bt := got.Abilities["blue tears"]
		if len(got.Abilities) != 1 || bt["dazed"] != "sand" || bt["slowed"] != "clock" {
			t.Fatalf("the same ability under two spellings must be one: %+v", got.Abilities)
		}
		if !got.NoGuess || got.TokenFrame != "fire" {
			t.Fatalf("switches lost: %+v", got)
		}
	})
	for name, l := range map[string]*EffectLooks{
		"condition not a slug": {Defaults: map[string]string{"Dazed": "stars"}},
		"look not a slug":      {Defaults: map[string]string{"dazed": "<b>"}},
		"offered not a slug":   {Offered: map[string][]string{"dazed": {"Stars"}}},
		"ability name empty":   {Abilities: map[string]map[string]string{"  ": {"dazed": "stars"}}},
		"ability look bad":     {Abilities: map[string]map[string]string{"web": {"restrained": "x y"}}},
		"frame bad":            {TokenFrame: "../fire"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := l.Normalise(); err == nil {
				t.Fatal("want an error")
			}
		})
	}
	t.Run("bounds", func(t *testing.T) {
		many := map[string]map[string]string{}
		for i := 0; i <= maxLookAbilities; i++ {
			many[strings.Repeat("a", 1+i%70)+string(rune('a'+i%26))+strings.Repeat("b", i/26)] = map[string]string{"dazed": "stars"}
		}
		if _, err := (&EffectLooks{Abilities: many}).Normalise(); err == nil {
			t.Fatal("more abilities than the bound must be refused")
		}
	})
}

func TestEffectLooksJSON(t *testing.T) {
	for _, tc := range []struct{ settings, want string }{
		{`{"effect_looks":{"defaults":{"dazed":"halo"}}}`, `{"defaults":{"dazed":"halo"}}`},
		{`{}`, `{}`},
	} {
		e := echo.New()
		rec := httptest.NewRecorder()
		c := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)
		c.Set(contextKeyCampaign, &CampaignContext{Campaign: &Campaign{ID: "c1", Settings: tc.settings}, MemberRole: RolePlayer, IsMember: true})
		if err := (&Handler{}).EffectLooksJSON(c); err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(rec.Body.String()); got != tc.want {
			t.Errorf("settings %s: got %s, want %s", tc.settings, got, tc.want)
		}
	}
}
