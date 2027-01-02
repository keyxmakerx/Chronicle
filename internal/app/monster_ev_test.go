package app

import (
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// An actor made from a page with no EV holds Foundry's starting number.
func TestMonsterEV(t *testing.T) {
	tests := []struct {
		name   string
		m      syncapi.FoundryMonster
		ev     string
		onPage bool
	}{
		{"made from a page", syncapi.FoundryMonster{EV: "4", Linked: true}, "", true},
		{"Foundry's own", syncapi.FoundryMonster{EV: "4"}, "4", false},
		{"a system without EV", syncapi.FoundryMonster{Linked: true}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if ev, onPage := monsterEV(tt.m); ev != tt.ev || onPage != tt.onPage {
				t.Errorf("got %q, %v", ev, onPage)
			}
		})
	}
}
