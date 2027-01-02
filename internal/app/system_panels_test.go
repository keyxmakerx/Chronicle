package app

import (
	"context"
	"errors"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

type fakeSystem struct{ manifest *systems.SystemManifest }

func (f fakeSystem) Info() *systems.SystemManifest            { return f.manifest }
func (f fakeSystem) DataProvider() systems.DataProvider       { return nil }
func (f fakeSystem) TooltipRenderer() systems.TooltipRenderer { return nil }

type fakeEnabled struct{ sys systems.System }

func (f fakeEnabled) EnabledSystem(context.Context, string) systems.System { return f.sys }

type fakeNPCTypes struct {
	ids       []int
	creatures []int
	err       error
}

func (f fakeNPCTypes) NPCTypeIDs(context.Context, string) ([]int, error) {
	return f.ids, f.err
}

func (f fakeNPCTypes) CreatureTypeIDs(context.Context, string) ([]int, error) {
	return f.creatures, f.err
}

func TestSystemPanelResolver(t *testing.T) {
	cat := func(s string) *string { return &s }
	types := []entities.EntityType{
		{ID: 1, Slug: "character", PresetCategory: cat("character"), Enabled: true},
		{ID: 2, Slug: "location", Enabled: true},
		{ID: 3, Slug: "drawsteel-monster", Enabled: true},
		{ID: 4, Slug: "player-character", PresetCategory: cat(entities.PresetCategoryPlayerCharacter), Enabled: true},
		{ID: 5, Slug: "drawsteel-creature", PresetCategory: cat("creature"), Enabled: true},
	}
	withPanel := &systems.SystemManifest{
		ID: "drawsteel",
		EntityPanels: []systems.EntityPanelDef{
			{Widget: "negotiation", AppliesTo: systems.EntityPanelAppliesNPC},
		},
	}
	noPanel := &systems.SystemManifest{ID: "plain"}
	creaturePanels := &systems.SystemManifest{
		ID: "drawsteel",
		EntityPanels: []systems.EntityPanelDef{
			{Widget: "statblock", AppliesTo: systems.EntityPanelAppliesNPC},
			{Widget: "statblock", AppliesTo: systems.EntityPanelAppliesCreature},
			{Widget: "negotiation", AppliesTo: systems.EntityPanelAppliesNPC},
		},
	}

	tests := []struct {
		name     string
		sys      systems.System
		typeID   int
		claimed  bool
		typesErr error
		want     []entities.SystemPanel
	}{
		{"npc type, system with panel", fakeSystem{withPanel}, 1, false, nil,
			[]entities.SystemPanel{{Widget: "negotiation", SystemID: "drawsteel"}}},
		{"system monster type", fakeSystem{withPanel}, 3, false, nil,
			[]entities.SystemPanel{{Widget: "negotiation", SystemID: "drawsteel"}}},
		{"a type the owner did not list as NPCs is not an npc", fakeSystem{withPanel}, 2, false, nil, nil},
		{"player character is not an npc", fakeSystem{withPanel}, 4, false, nil, nil},
		{"system without panels", fakeSystem{noPanel}, 1, false, nil, nil},
		{"no system enabled", nil, 1, false, nil, nil},
		{"claimed sheet of an npc type is a player character", fakeSystem{withPanel}, 1, true, nil, nil},
		{"type lookup fails", fakeSystem{withPanel}, 1, false, errors.New("db down"), nil},
		{"creature type gets creature panels without being an npc", fakeSystem{creaturePanels}, 5, false, nil,
			[]entities.SystemPanel{{Widget: "statblock", SystemID: "drawsteel"}}},
		{"npc-listed creature type mounts a shared widget once", fakeSystem{creaturePanels}, 3, false, nil,
			[]entities.SystemPanel{{Widget: "statblock", SystemID: "drawsteel"}, {Widget: "negotiation", SystemID: "drawsteel"}}},
		{"npc-only panel stays off a creature type", fakeSystem{withPanel}, 5, false, nil, nil},
		{"claimed creature page gets no panels", fakeSystem{creaturePanels}, 5, true, nil, nil},
		{"creature lookup fails", fakeSystem{creaturePanels}, 5, false, errors.New("db down"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolve := newSystemPanelResolver(fakeEnabled{tt.sys}, fakeNPCTypes{[]int{1, 3}, []int{3, 5}, tt.typesErr})
			var et *entities.EntityType
			for i := range types {
				if types[i].ID == tt.typeID {
					et = &types[i]
				}
			}
			got := resolve(context.Background(), "camp-1", et, tt.claimed)
			if len(got) != len(tt.want) {
				t.Fatalf("panels = %+v, want %+v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("panel %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

// TestDropsPanel pins where the Drops panel mounts: after the system's own
// panels, on NPC and creature pages only, never on a player's character,
// and only while crafting is on. It needs no game system.
func TestDropsPanel(t *testing.T) {
	sys := func(context.Context, string, *entities.EntityType, bool) []entities.SystemPanel {
		return []entities.SystemPanel{{Widget: "statblock", SystemID: "drawsteel"}}
	}
	on := func(context.Context, string) bool { return true }
	off := func(context.Context, string) bool { return false }
	types := fakeNPCTypes{ids: []int{1}, creatures: []int{5}}
	drops := entities.SystemPanel{Widget: dropsPanelWidget, DirectorOnly: true}
	tests := []struct {
		name    string
		inner   entities.SystemPanelResolver
		types   fakeNPCTypes
		on      func(context.Context, string) bool
		typeID  int
		claimed bool
		want    []entities.SystemPanel
	}{
		{"creature page, after the stat block", sys, types, on, 5, false, []entities.SystemPanel{{Widget: "statblock", SystemID: "drawsteel"}, drops}},
		{"NPC page with no game system", nil, types, on, 1, false, []entities.SystemPanel{drops}},
		{"a place cannot fight", nil, types, on, 2, false, nil},
		{"a player's character", nil, types, on, 1, true, nil},
		{"crafting off", sys, types, off, 5, false, []entities.SystemPanel{{Widget: "statblock", SystemID: "drawsteel"}}},
		{"types unreadable", nil, fakeNPCTypes{err: errors.New("down")}, on, 5, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := withDropsPanel(tt.inner, tt.types, tt.on)(context.Background(), "c1", &entities.EntityType{ID: tt.typeID}, tt.claimed)
			if len(got) != len(tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("panel %d: got %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

// TestTryPanel pins where "Try it in a fight" mounts: first, above the
// system's stat block, on NPC and creature pages only, for the Director team,
// and only while the encounters plugin is up.
func TestTryPanel(t *testing.T) {
	sb := entities.SystemPanel{Widget: "statblock", SystemID: "drawsteel"}
	sys := func(context.Context, string, *entities.EntityType, bool) []entities.SystemPanel {
		return []entities.SystemPanel{sb}
	}
	up := func() bool { return true }
	down := func() bool { return false }
	types := fakeNPCTypes{ids: []int{1}, creatures: []int{5}}
	try := entities.SystemPanel{Widget: tryPanelWidget, DirectorOnly: true}
	tests := []struct {
		name    string
		inner   entities.SystemPanelResolver
		types   fakeNPCTypes
		on      func() bool
		typeID  int
		claimed bool
		want    []entities.SystemPanel
	}{
		{"creature page, above the stat block", sys, types, up, 5, false, []entities.SystemPanel{try, sb}},
		{"NPC page with no game system", nil, types, up, 1, false, []entities.SystemPanel{try}},
		{"a place cannot fight", nil, types, up, 2, false, nil},
		{"a player's character", nil, types, up, 1, true, nil},
		{"encounters down", sys, types, down, 5, false, []entities.SystemPanel{sb}},
		{"types unreadable", nil, fakeNPCTypes{err: errors.New("down")}, up, 5, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := withTryPanel(tt.inner, tt.types, tt.on)(context.Background(), "c1", &entities.EntityType{ID: tt.typeID}, tt.claimed)
			if len(got) != len(tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("panel %d: got %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}
