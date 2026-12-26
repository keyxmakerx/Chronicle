package app

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/fieldrules"
	"github.com/keyxmakerx/chronicle/internal/plugins/history"
	"github.com/keyxmakerx/chronicle/internal/plugins/pageblocks"
	"github.com/keyxmakerx/chronicle/internal/plugins/quests"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolltables"
	"github.com/keyxmakerx/chronicle/internal/systems"
	"github.com/keyxmakerx/chronicle/internal/widgets/entity_notes"
)

// fullCalendar stands in for the calendar service with its roll and moon
// halves; no method is called while the kinds are listed.
type fullCalendar struct {
	calendar.CalendarService
	calendar.EventRollService
	calendar.MoonMarkService
}

type stubFieldRules struct{ fieldrules.Service }
type stubPageBlocks struct{ pageblocks.Service }
type stubEncounters struct{ encounters.Service }
type stubQuestSvc struct{ quests.QuestService }
type stubBoardSvc struct{ quests.BoardService }
type stubPlayerNotes struct{ entity_notes.Service }
type stubCrafting struct{ records.CraftingAPI }

type stubShopLooks struct{ records.ShopLooksAPI }

// stubDecks stands in for the decks service; no method is called while the
// kinds are listed.
type stubDecks struct{ decks.Service }

type stubSavedLayouts struct{ entities.LayoutPresetService }
type stubPageTemplates struct {
	entities.ContentTemplateService
}

func aiKindNames(d aiDeps) string {
	var names []string
	for _, k := range records.NewRegistry(aiKinds(newAIDeps(d))...).Kinds() {
		names = append(names, k.Name())
	}
	return strings.Join(names, " ")
}

// stubChoiceRules wires the hero-choice rules, so their kind is registered.
type stubChoiceRules struct{ systems.ChoiceRuleService }

// TestAIKindsPromptOrder pins the prompt order of AI Import's kinds and that
// a degraded plugin's kinds are left out.
func TestAIKindsPromptOrder(t *testing.T) {
	healthy := database.NewPluginHealthRegistry()
	healthy.Register(rolltables.PluginSlug, true, nil, 1, 1)
	degraded := database.NewPluginHealthRegistry()
	degraded.Register(rolltables.PluginSlug, false, nil, 1, 1)

	tests := []struct {
		name string
		deps aiDeps
		want string
	}{
		{
			name: "everything wired",
			deps: aiDeps{Calendar: fullCalendar{}, Health: healthy, FieldRules: stubFieldRules{},
				PageBlocks: stubPageBlocks{}, Encounters: stubEncounters{}, Quests: stubQuestSvc{}, Boards: stubBoardSvc{}, PlayerNotes: stubPlayerNotes{}, Crafting: stubCrafting{}, ShopLooks: stubShopLooks{}, SavedLayouts: stubSavedLayouts{}, PageTemplates: stubPageTemplates{}, Decks: stubDecks{}, ChoiceRules: stubChoiceRules{}, HistoryAI: history.NewAI(nil, nil)},
			want: "calendar event weather roll_night moon table shop-stock carried-item relation pin map hex-map road note player-note house-rule system-entry hero-choice-rule quest notice-board field-rule local-word category-field encounter folder game-night tag menu-order category home look member campaign-default layout category-home saved-layout page-template material recipe drops bench deck card token shop-room storefront page-map save-point history-access generator",
		},
		{
			name: "optional plugins degraded",
			deps: aiDeps{Health: degraded},
			want: "calendar event weather shop-stock carried-item relation pin map hex-map road note house-rule system-entry category-field folder game-night tag menu-order category home look member campaign-default layout category-home token generator",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := aiKindNames(tt.deps); got != tt.want {
				t.Errorf("kinds =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// Every kind says in the prompt's opening list what it does, not only its
// label, so the AI can tell what a block is for before reading its format.
func TestAIKindsEachHaveABrief(t *testing.T) {
	healthy := database.NewPluginHealthRegistry()
	healthy.Register(rolltables.PluginSlug, true, nil, 1, 1)
	reg := records.NewRegistry(aiKinds(newAIDeps(aiDeps{Calendar: fullCalendar{}, Health: healthy, FieldRules: stubFieldRules{},
		PageBlocks: stubPageBlocks{}, Encounters: stubEncounters{}, Quests: stubQuestSvc{}, Boards: stubBoardSvc{}, Crafting: stubCrafting{}, ShopLooks: stubShopLooks{}, SavedLayouts: stubSavedLayouts{}, PageTemplates: stubPageTemplates{}, Decks: stubDecks{}, ChoiceRules: stubChoiceRules{}}))...)
	caps := reg.Capabilities()
	for _, k := range reg.Kinds() {
		if strings.Contains(caps, "`kind: "+k.Name()+"`: "+k.Label()+"\n") {
			t.Errorf("kind %s has only its label in the prompt", k.Name())
		}
	}
}

// A kind's format never holds a line opening with "## ": the connector cuts
// its guide at those headings, so one inside a format would pull every later
// format out of the blocks index and past the guide's size.
func TestAIKindDocsHoldNoSectionHeadings(t *testing.T) {
	healthy := database.NewPluginHealthRegistry()
	healthy.Register(rolltables.PluginSlug, true, nil, 1, 1)
	reg := records.NewRegistry(aiKinds(newAIDeps(aiDeps{Calendar: fullCalendar{}, Health: healthy, FieldRules: stubFieldRules{},
		PageBlocks: stubPageBlocks{}, Encounters: stubEncounters{}, Quests: stubQuestSvc{}, Boards: stubBoardSvc{}, Crafting: stubCrafting{}, ShopLooks: stubShopLooks{}, SavedLayouts: stubSavedLayouts{}, PageTemplates: stubPageTemplates{}, Decks: stubDecks{}, ChoiceRules: stubChoiceRules{}}))...)
	for _, k := range reg.Kinds() {
		for _, line := range strings.Split(k.Doc(), "\n") {
			if strings.HasPrefix(line, "## ") {
				t.Errorf("kind %s's format has a section heading: %q", k.Name(), line)
			}
		}
	}
}

// The campaign's look is answered as a lookup and offered as an owner-only
// tool, beside the block that writes it.
func TestAIPluggedLookupsIncludeTheLook(t *testing.T) {
	for _, l := range newAIDeps(aiDeps{}).plugged() {
		if in := l.LookupInfo(); in.What == "campaign-look" {
			if in.Tool.Name != "campaign_look" || !in.Tool.Owner {
				t.Errorf("tool = %+v, want campaign_look, owner only", in.Tool)
			}
			return
		}
	}
	t.Error("the campaign's look is not a plugged lookup")
}

// answeredBy records that a plugged lookup was the one asked.
type answeredBy struct {
	aiplug.Lookup
	asked bool
}

func (l *answeredBy) Answer(context.Context, string, aiplug.Actor, aiplug.Record) (string, string, error) {
	l.asked = true
	return "x", "x", nil
}

// A name a built-in lookup also takes never reaches the feature that
// registered it, so every plugged lookup must answer to all of its own.
func TestAIPluggedLookupsAnswerToTheirNames(t *testing.T) {
	d := aiDeps{FightLog: encounters.NewFightRecordService(nil), RollLog: rolls.NewService(nil, nil, nil, nil)}
	for _, p := range newAIDeps(d).plugged() {
		in := p.LookupInfo()
		for _, name := range append([]string{in.What}, in.Aliases...) {
			spy := &answeredBy{Lookup: p}
			rec := records.Record{Fields: map[string]any{"what": name}}
			(&records.Lookups{Plugged: []aiplug.Lookup{spy}}).Answer(context.Background(), "c", records.Actor{}, []records.Record{rec})
			if !spy.asked {
				t.Errorf("`what: %s` is answered by a built-in lookup, not by %s", name, in.What)
			}
		}
	}
}

// The fight log and the roll log are lookups a player's key may call, plugged
// only while their plugins are up.
func TestAIPluggedLookupsIncludeFightsAndRolls(t *testing.T) {
	has := func(d aiDeps, what string) (aiplug.LookupInfo, bool) {
		for _, l := range newAIDeps(d).plugged() {
			if in := l.LookupInfo(); in.What == what {
				return in, true
			}
		}
		return aiplug.LookupInfo{}, false
	}
	for _, what := range []string{"fights", "rolls"} {
		if _, ok := has(aiDeps{}, what); ok {
			t.Errorf("%s is plugged without its plugin", what)
		}
	}
	d := aiDeps{FightLog: encounters.NewFightRecordService(nil), RollLog: rolls.NewService(nil, nil, nil, nil)}
	for what, tool := range map[string]string{"fights": "fights", "rolls": "rolls"} {
		in, ok := has(d, what)
		if !ok || in.Tool.Name != tool || in.Tool.Owner {
			t.Errorf("%s: plugged %v, tool %+v; want a tool a player may call", what, ok, in.Tool)
		}
	}
}
