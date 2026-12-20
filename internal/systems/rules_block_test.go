package systems

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// dsLikeRules is a three-band 2d10 roll with a natural 19 or 20 crit.
func dsLikeRules() *RulesBlock {
	return &RulesBlock{
		Roll: &RollRules{
			Dice:  "2d10",
			Tiers: []RollTier{{Tier: 1, Max: intp(11)}, {Tier: 2, Min: intp(12), Max: intp(16)}, {Tier: 3, Min: intp(17)}},
			Crit:  &RollCrit{NaturalMin: 19, Tier: 3}, Edge: 2, Bane: -2, DoubleShiftsTier: true,
		},
		Characteristics: []CraftingStat{{Key: "might", Label: "Might"}, {Key: "agility", Label: "Agility"}},
	}
}

func TestValidateRules(t *testing.T) {
	with := func(f func(b *RulesBlock)) *RulesBlock { b := dsLikeRules(); f(b); return b }
	tests := []struct {
		name string
		in   *RulesBlock
		want string // part of the error, "" for none
	}{
		{"no block", nil, ""},
		{"a full block", dsLikeRules(), ""},
		{"characteristics only", &RulesBlock{Characteristics: []CraftingStat{{Key: "str", Label: "Strength"}}}, ""},
		{"dice written wrong", with(func(b *RulesBlock) { b.Roll.Dice = "2d7" }), "dice"},
		{"edge negative", with(func(b *RulesBlock) { b.Roll.Edge = -1 }), "edge"},
		{"bane positive", with(func(b *RulesBlock) { b.Roll.Bane = 2 }), "bane"},
		{"edge too big", with(func(b *RulesBlock) { b.Roll.Edge = 11 }), "edge"},
		{"one band", with(func(b *RulesBlock) { b.Roll.Tiers = b.Roll.Tiers[:1] }), "bands"},
		{"too many bands", with(func(b *RulesBlock) {
			b.Roll.Tiers = nil
			for i := 1; i <= 7; i++ {
				t := RollTier{Tier: i}
				if i < 7 {
					t.Max = intp(i * 3)
				}
				if i > 1 {
					t.Min = intp((i-1)*3 + 1)
				}
				b.Roll.Tiers = append(b.Roll.Tiers, t)
			}
			b.Roll.Crit = nil
		}), "bands"},
		{"bands mis-numbered", with(func(b *RulesBlock) { b.Roll.Tiers[1].Tier = 3 }), "numbered"},
		{"a gap between bands", with(func(b *RulesBlock) { b.Roll.Tiers[2].Min = intp(18) }), "start right after"},
		{"an overlap between bands", with(func(b *RulesBlock) { b.Roll.Tiers[2].Min = intp(16) }), "start right after"},
		{"lowest band with a min", with(func(b *RulesBlock) { b.Roll.Tiers[0].Min = intp(1) }), "no min"},
		{"highest band with a max", with(func(b *RulesBlock) { b.Roll.Tiers[2].Max = intp(30) }), "no max"},
		{"middle band without a max", with(func(b *RulesBlock) { b.Roll.Tiers[1].Max = nil }), "needs a max"},
		{"bound out of range", with(func(b *RulesBlock) { b.Roll.Tiers[0].Max = intp(5000); b.Roll.Tiers[1].Min = intp(5001) }), "bounds"},
		{"crit above the dice", with(func(b *RulesBlock) { b.Roll.Crit.NaturalMin = 21 }), "natural_min"},
		{"crit below the dice", with(func(b *RulesBlock) { b.Roll.Crit.NaturalMin = 1 }), "natural_min"},
		{"crit with no dice", with(func(b *RulesBlock) { b.Roll.Dice = "" }), "dice"},
		{"crit on a missing tier", with(func(b *RulesBlock) { b.Roll.Crit.Tier = 4 }), "crit tier"},
		{"shift with no tiers", &RulesBlock{Roll: &RollRules{DoubleShiftsTier: true}}, "tiers"},
		{"bad characteristic key", &RulesBlock{Characteristics: []CraftingStat{{Key: "Might", Label: "Might"}}}, "key"},
		{"characteristic twice", &RulesBlock{Characteristics: []CraftingStat{{Key: "a", Label: "A"}, {Key: "a", Label: "B"}}}, "twice"},
		{"label with markup", &RulesBlock{Characteristics: []CraftingStat{{Key: "a", Label: "<b>A"}}}, "label"},
		{"too many characteristics", &RulesBlock{Characteristics: func() []CraftingStat {
			var out []CraftingStat
			for i := 0; i < 13; i++ {
				out = append(out, CraftingStat{Key: "k" + strings.Repeat("a", i), Label: "Label"})
			}
			return out
		}()}, "too many"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRules(tt.in)
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)):
				t.Fatalf("error = %v, want one naming %q", err, tt.want)
			}
		})
	}
}

// The rules block fills what a crafting block leaves out, and what a
// crafting block says wins, so a package written before the rules block
// keeps its numbers.
func TestCraftingRulesReadTheRulesBlock(t *testing.T) {
	stats := []CraftingStat{{Key: "might", Label: "Might"}, {Key: "agility", Label: "Agility"}}
	tests := []struct {
		name string
		m    *SystemManifest
		want CraftingRules
	}{
		{"neither block: the host defaults", &SystemManifest{}, DefaultCraftingRules()},
		{"rules block alone", &SystemManifest{Rules: dsLikeRules()},
			CraftingRules{Dice: "2d10", Edge: 2, Bane: -2, Tiers: []int{11, 16}, Characteristics: stats, Labels: DefaultCraftingRules().Labels}},
		{"crafting block alone, as before", &SystemManifest{Crafting: &CraftingRules{Dice: "1d20", Edge: 1, Bane: -1, Tiers: []int{9, 14}}},
			CraftingRules{Dice: "1d20", Edge: 1, Bane: -1, Tiers: []int{9, 14}, Labels: DefaultCraftingRules().Labels}},
		{"crafting says nothing about the roll", &SystemManifest{Rules: dsLikeRules(), Crafting: &CraftingRules{Labels: CraftingLabels{Goal: "Aim"}}},
			CraftingRules{Dice: "2d10", Edge: 2, Bane: -2, Tiers: []int{11, 16}, Characteristics: stats,
				Labels: CraftingLabels{Goal: "Aim", Prerequisite: "Item prerequisite", Source: "Project source"}}},
		{"crafting wins where it speaks", &SystemManifest{Rules: dsLikeRules(), Crafting: &CraftingRules{Dice: "1d20", Tiers: []int{9, 14}, Edge: 1, Bane: -1,
			Characteristics: []CraftingStat{{Key: "wit", Label: "Wit"}}}},
			CraftingRules{Dice: "1d20", Edge: 1, Bane: -1, Tiers: []int{9, 14}, Characteristics: []CraftingStat{{Key: "wit", Label: "Wit"}}, Labels: DefaultCraftingRules().Labels}},
		{"four bands cannot be two breaks", &SystemManifest{Rules: &RulesBlock{Roll: &RollRules{Dice: "1d20",
			Tiers: []RollTier{{Tier: 1, Max: intp(5)}, {Tier: 2, Min: intp(6), Max: intp(10)}, {Tier: 3, Min: intp(11), Max: intp(15)}, {Tier: 4, Min: intp(16)}}}}},
			CraftingRules{Dice: "1d20", Tiers: []int{11, 16}, Labels: DefaultCraftingRules().Labels}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.CraftingRules(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("CraftingRules = %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestPowerRollFromRulesBlock(t *testing.T) {
	m := &SystemManifest{Rules: dsLikeRules()}
	got, ok := m.PowerRoll()
	if !ok || got.Dice != "2d10" || got.Edge != 2 || got.Bane != -2 || !reflect.DeepEqual(got.Tiers, []int{11, 16}) || len(got.Characteristics) != 2 {
		t.Fatalf("PowerRoll = %+v, %v", got, ok)
	}
	if _, ok := (&SystemManifest{Rules: &RulesBlock{Roll: dsLikeRules().Roll}}).PowerRoll(); ok {
		t.Error("a roll with no characteristics is not a power roll line")
	}
	shop := m.ShopTestRules()
	if shop.Dice != "2d10" || shop.Style != ShopTestTiers || !reflect.DeepEqual(shop.Tiers, []int{11, 16}) {
		t.Errorf("shop tests read the rules block, got %+v", shop)
	}
}

// A manifest carrying the key loads, validates and round-trips, and a bad
// one is refused at load like any other block.
func TestManifestRulesKey(t *testing.T) {
	const good = `{"id":"x","name":"X","rules":{"roll":{"dice":"2d10","tiers":[{"tier":1,"max":11},{"tier":2,"min":12,"max":16},{"tier":3,"min":17}],"crit":{"natural_min":19,"tier":3},"edge":2,"bane":-2,"double_shifts_tier":true},"characteristics":[{"key":"might","label":"Might"}]}}`
	var m SystemManifest
	if err := json.Unmarshal([]byte(good), &m); err != nil {
		t.Fatal(err)
	}
	if err := validateRules(m.Rules); err != nil {
		t.Fatal(err)
	}
	b := m.RulesBlock()
	if b == nil || *b.Roll.Tiers[1].Min != 12 || b.Roll.Crit.NaturalMin != 19 {
		t.Fatalf("RulesBlock = %+v", b)
	}
	*b.Roll.Tiers[1].Min = 99
	if *m.Rules.Roll.Tiers[1].Min != 12 {
		t.Error("RulesBlock hands out a copy")
	}
	if (&SystemManifest{}).RulesBlock() != nil {
		t.Error("no block, no copy")
	}
}

func TestRulesBlockAPI_Serves(t *testing.T) {
	tests := []struct {
		name string
		rb   *RulesBlock
		want string
	}{
		{"a system with a block", dsLikeRules(), `"natural_min":19`},
		{"a system with none", nil, `{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &SystemManifest{ID: "customds", Rules: tt.rb}
			h := NewSystemHandler()
			h.SetCampaignSystems(&CampaignSystemManager{
				modules:   map[string]*GenericSystem{testCampaign: {manifest: m}},
				manifests: map[string]*SystemManifest{testCampaign: m},
			})
			e := echo.New()
			g := e.Group("/campaigns/:id/systems/:mod", func(next echo.HandlerFunc) echo.HandlerFunc {
				return func(c *echo.Context) error {
					c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: c.Param("id")}})
					return next(c)
				}
			})
			g.GET("/rules-block", h.RulesBlockAPI)
			req := httptest.NewRequest(http.MethodGet, "/campaigns/"+testCampaign+"/systems/customds/rules-block", nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), tt.want) {
				t.Fatalf("status %d body %s, want %q", rec.Code, rec.Body, tt.want)
			}
			if tt.rb == nil && strings.TrimSpace(rec.Body.String()) != "{}" {
				t.Errorf("no block is an empty object, got %s", rec.Body)
			}
		})
	}
}
