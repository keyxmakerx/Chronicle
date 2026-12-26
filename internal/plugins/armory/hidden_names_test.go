package armory

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// visTo shows every page to everyone but the ones it lists, which only the
// named user sees.
type visTo map[string]string

func (v visTo) FilterViewableEntityIDs(_ context.Context, _ string, ids []string, _ int, userID string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		only, listed := v[id]
		out[id] = !listed || (only != "" && only == userID)
	}
	return out, nil
}

// The whole table reads the roll log, so a page shared with the roller alone
// is not named in it.
func TestShopRoll_LogNamesOnlyWhatPlayersSee(t *testing.T) {
	for _, tt := range []struct {
		name, label, from string
		roller            string
		only              visTo
		dmOnly            bool
	}{
		{"open pages", "Haggle: Potion", "The Gilded Cup", "Thorin", visTo{}, false},
		{"the good is the roller's secret", "Haggle: an item", "The Gilded Cup", "Thorin", visTo{"i1": "u1"}, false},
		{"the shop is the roller's secret", "Haggle: Potion", "the shop", "Thorin", visTo{"shop-1": "u1"}, false},
		{"the hero is hidden from the others", "Haggle: Potion", "The Gilded Cup", "A hero", visTo{"c1": "u1"}, false},
		{"the good is sold to the GM alone", "Haggle: an item", "The Gilded Cup", "Thorin", visTo{}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newRollFx(dcRules(), rollsOn)
			f.svc.(*shopRollService).Stash.Visibility = tt.only
			who := pU1
			if tt.dmOnly {
				f.listings.rels[1].DmOnly = true
				who = gm
			}
			if _, err := f.roll(who, "c1", 1, RollHaggle, 18); err != nil {
				t.Fatal(err)
			}
			if e := f.log.entries[0]; e.Label != tt.label || e.From != tt.from || e.RollerName != tt.roller {
				t.Errorf("logged %q by %q from %q, want %q by %q from %q", e.Label, e.RollerName, e.From, tt.label, tt.roller, tt.from)
			}
		})
	}
}

// A history line is stored with the item's name, and a reader who can't open
// that page never reads it, however old the line is; the GM still does.
func TestHistory_HidesTheNameOfAHiddenItem(t *testing.T) {
	ctx := context.Background()
	g, _ := newCraftFx()
	if _, err := g.svc.CraftSpend(ctx, "camp", mirasPlayer, CraftSpendInput{CharacterID: "c2", Label: "Sword", Items: []CraftItem{{ItemID: "i3", Quantity: 2}}}); err != nil {
		t.Fatal(err)
	}
	if err := g.svc.CraftGive(ctx, "camp", mirasPlayer, "c2", "i3", 1, "", Memory{}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.svc.SetCarried(ctx, "camp", gm, "c2", "i3", 1); err != nil {
		t.Fatal(err)
	}
	if len(g.repo.moves) != 3 {
		t.Fatalf("%d lines written, want 3", len(g.repo.moves))
	}
	g.vis.hidden["i3"] = true
	for _, tt := range []struct {
		who   Actor
		named bool
	}{{mirasPlayer, false}, {gm, true}} {
		lines, err := g.svc.CharacterHistory(ctx, "camp", tt.who, "c2")
		if err != nil || len(lines) != 3 {
			t.Fatalf("%d lines, %v", len(lines), err)
		}
		raw, _ := json.Marshal(apiLines(lines))
		for _, l := range lines {
			raw = append(raw, (l.Summary + l.Reason + l.ItemName + MoveSummary(l))...)
		}
		if got := strings.Contains(string(raw), "Iron"); got != tt.named {
			t.Errorf("role %d reads the name = %v, want %v: %s", tt.who.Role, got, tt.named, raw)
		}
	}
}

// What went off is named in the line about what it became only when every
// player may see its page: more people than the holder read that line.
func TestGoOff_NamesWhatPlayersSee(t *testing.T) {
	for _, tt := range []struct {
		name string
		only visTo
		want string
	}{
		{"everyone sees it", visTo{}, "Potion"},
		{"its holder's player alone sees it", visTo{"i1": "u1"}, "an item"},
		{"nobody at the table sees it", visTo{"i1": ""}, "an item"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, cs := newCopyFx(t)
			f.svc.(*stashService).Visibility = tt.only
			mustAdd(t, cs, "camp", HolderCharacter, "c1", Copy{ItemID: "i1", Quantity: 1, Memory: Memory{OffDay: 10, Becomes: "i2"}})
			if n, err := f.svc.GoOff(context.Background(), "camp", gm, 10); err != nil || n != 1 {
				t.Fatalf("%d, %v", n, err)
			}
			got := f.repo.moves[len(f.repo.moves)-1].Reason
			if !strings.HasPrefix(got, "1 × "+tt.want+" went off") {
				t.Errorf("line %q, want it to name %q", got, tt.want)
			}
		})
	}
}

// A line without its item's name still says whether it was gained or lost.
func TestUnnamedReason(t *testing.T) {
	for in, want := range map[string]string{
		"The GM took away 2 × Moon Blade":              "The GM took away 2 × it",
		"Used 2 × Moon Blade to make Traitor's Poison": "Used 2 × it",
		"Made 2 × Moon Blade (Secret forging)":         "Made 2 × it",
		"Got 2 × Moon Blade back by breaking down Orb": "Got 2 × it",
		"2 × Orb went off and became Moon Blade":       "2 × it came or went",
		"Given back: Moon Blade was cancelled":         "2 × it came or went",
		"Used Moon Blade":                              "2 × it came or went",
	} {
		if got := unnamedReason(in, 2, "it"); got != want {
			t.Errorf("%q retold as %q, want %q", in, got, want)
		}
	}
}

type fakeFieldHider struct{ err error }

func (f fakeFieldHider) HideFields(_ context.Context, _ string, cards []ItemCard, _ string) error {
	for i := range cards {
		delete(cards[i].Fields, "rarity")
	}
	return f.err
}

// An item card carries only the values its reader finds on the page, and
// none when that can't be told.
func TestListItems_HidesFields(t *testing.T) {
	for _, tt := range []struct {
		name           string
		role           int
		hider          FieldHider
		rarity, weight string
	}{
		{"a player", permissions.RolePlayer, fakeFieldHider{}, "", "Light"},
		{"a scribe", permissions.RoleScribe, fakeFieldHider{}, "", "Light"},
		{"the owner", permissions.RoleOwner, fakeFieldHider{}, "Legendary", "Light"},
		{"the rule can't be read", permissions.RolePlayer, fakeFieldHider{err: errors.New("db down")}, "", ""},
		{"no rule wired", permissions.RolePlayer, nil, "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestArmoryService(&mockArmoryRepo{
				listIDsFn: func(context.Context, string, []int, ItemListOptions) ([]string, error) { return []string{"i"}, nil },
				getByIDsFn: func(context.Context, string, []string) ([]ItemCard, error) {
					return []ItemCard{{ID: "i", Fields: map[string]any{"rarity": "Legendary", "weight": "Light"}}}, nil
				},
			}, &mockTypeFinder{findIDsFn: func(context.Context, string) ([]int, error) { return []int{1}, nil }}, visTo{})
			if tt.hider != nil {
				svc.SetFieldHider(tt.hider)
			}
			cards, _, err := svc.ListItems(context.Background(), "camp", tt.role, "u", DefaultItemListOptions())
			if err != nil || len(cards) != 1 {
				t.Fatalf("%v, %v", cards, err)
			}
			if r, w := cards[0].FieldString("rarity"), cards[0].FieldString("weight"); r != tt.rarity || w != tt.weight {
				t.Errorf("rarity %q weight %q, want %q %q", r, w, tt.rarity, tt.weight)
			}
		})
	}
}
