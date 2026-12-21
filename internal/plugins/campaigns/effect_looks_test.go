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
		for _, l := range []*EffectLooks{nil, {}, {Defaults: map[string]string{"dazed": ""}}, {Kinds: map[string]map[string]string{"weapon": {}}}} {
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
			Kinds:      map[string]map[string]string{"weapon": {"restrained": "stone"}, "magic": {"dazed": ""}},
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
		if len(got.Kinds) != 1 || got.Kinds["weapon"]["restrained"] != "stone" {
			t.Fatalf("a kind's look must be kept and an empty kind dropped: %+v", got.Kinds)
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
		"kind unknown":         {Kinds: map[string]map[string]string{"melee": {"dazed": "stars"}}},
		"kind look bad":        {Kinds: map[string]map[string]string{"weapon": {"dazed": "<b>"}}},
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
	const boss = `{"effect_looks":{"defaults":{"dazed":"halo"},"abilities":{"holy word":{"dazed":"stars"},"grasp of the deep":{"restrained":"net"}}}}`
	for _, tc := range []struct {
		name, settings, query, want string
		role                        Role
		dm                          bool
	}{
		{"owner sees every ability", boss, "", `{"defaults":{"dazed":"halo"},"abilities":{"grasp of the deep":{"restrained":"net"},"holy word":{"dazed":"stars"}}}`, RoleOwner, false},
		{"co-DM sees every ability", boss, "", `{"defaults":{"dazed":"halo"},"abilities":{"grasp of the deep":{"restrained":"net"},"holy word":{"dazed":"stars"}}}`, RolePlayer, true},
		{"a player sees no ability unasked", boss, "", `{"defaults":{"dazed":"halo"}}`, RolePlayer, false},
		{"a player sees only the abilities they name", boss, "?ability=Holy%20Word&ability=Slam", `{"defaults":{"dazed":"halo"},"abilities":{"holy word":{"dazed":"stars"}}}`, RolePlayer, false},
		{"a scribe is not a Director", boss, "", `{"defaults":{"dazed":"halo"}}`, RoleScribe, false},
		{"nothing chosen", `{}`, "", `{}`, RolePlayer, false},
	} {
		e := echo.New()
		rec := httptest.NewRecorder()
		c := e.NewContext(httptest.NewRequest(http.MethodGet, "/"+tc.query, nil), rec)
		c.Set(contextKeyCampaign, &CampaignContext{Campaign: &Campaign{ID: "c1", Settings: tc.settings}, MemberRole: tc.role, IsDmGranted: tc.dm, IsMember: true})
		if err := (&Handler{}).EffectLooksJSON(c); err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(rec.Body.String()); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
		if strings.Contains(rec.Body.String(), "grasp") && tc.role < RoleOwner && !tc.dm {
			t.Errorf("%s: a creature's ability name reached a player", tc.name)
		}
	}
}
