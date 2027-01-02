package app

import (
	"context"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/plugins/crafting"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/fieldrules"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
	"github.com/keyxmakerx/chronicle/internal/plugins/systemstate"
	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// workshopDeps is what a feature may need to plug parts, events or actions
// into the Homebrew Workshop. A field is nil while its plugin is degraded.
type workshopDeps struct {
	Entities   entities.EntityService
	FieldRules *fieldRulesWorld
	// FieldRuleStore saves the rules and words field parts describe; nil
	// while the field rules are degraded.
	FieldRuleStore fieldrules.Service
	Health         *database.PluginHealthRegistry
	SystemEntries  systems.SystemEntryService
	SystemState    systemstate.Service
	Systems        *systems.SystemHandler
	Trackers       trackers.Service
	// Respites hears a respite pressed in the Homebrew drawer; nil while
	// crafting is degraded.
	Respites respiteListener
	// Crafting holds the Crafting recipes part's recipes; nil while
	// crafting is degraded.
	Crafting crafting.Service
	// Decks fires the card events and runs the deck actions; nil while the
	// card decks plugin is degraded.
	Decks *decksStory
	// Rolls makes the "rolls first" step's roll; nil while the roll log is
	// degraded. PowerRolls reads the game system's characteristics.
	Rolls      rollTable
	PowerRolls rollFirstStats
	// Rules, Skills, Tries and RespiteLog are what "The player makes a test"
	// judges and limits with: the game system's test rules, a hero's sheet
	// skills, each hero's retry state and when a respite last happened.
	Rules      testRules
	Skills     testSkills
	Tries      homebrew.TryStore
	RespiteLog testRespites
	// Party tells heroes' players of an effect; nil tells nobody.
	Party partyTeller
}

// respiteListener is told of a respite the Director pressed.
type respiteListener interface {
	RespitePressed(ctx context.Context, campaignID string, by homebrew.Viewer) error
}

// workshopSource is one feature's Workshop registration. Label names the
// feature in the error logged when it cannot join.
type workshopSource struct {
	Label    string
	Register func(reg *homebrew.Registry, d workshopDeps) error
}

// workshopSources is filled by each feature's own init through
// addWorkshopSource, so a new feature adds a file instead of editing
// RegisterRoutes or a shared list. Order does not matter: the Workshop
// catalog is sorted by name.
var workshopSources []workshopSource

func addWorkshopSource(label string, register func(reg *homebrew.Registry, d workshopDeps) error) {
	workshopSources = append(workshopSources, workshopSource{Label: label, Register: register})
}

// registerWorkshopParts runs every source. One that fails is logged and left
// out, and the rest still join.
func registerWorkshopParts(reg *homebrew.Registry, d workshopDeps) {
	for _, s := range workshopSources {
		if err := s.Register(reg, d); err != nil {
			slog.Error(s.Label+" could not join the Homebrew Workshop", slog.Any("error", err))
		}
	}
}
