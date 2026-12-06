package app

import (
	"context"
	"errors"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

type fakeCompanionLookup struct {
	tied map[string]bool
	err  error
}

func (f fakeCompanionLookup) CompanionHero(_ context.Context, id string) (string, bool, error) {
	return "hero", f.tied[id], f.err
}

// A companion hidden from players after its tie gives its player nothing
// through the owner-keyed readers; heroes and shown companions are unchanged.
func TestPlayerHolds(t *testing.T) {
	owner := "u1"
	page := func(id string, private bool, vis entities.VisibilityMode) *entities.Entity {
		return &entities.Entity{ID: id, OwnerUserID: &owner, IsPrivate: private, Visibility: vis}
	}
	tied := fakeCompanionLookup{tied: map[string]bool{"pet": true}}
	cases := []struct {
		name string
		src  any
		e    *entities.Entity
		user string
		want bool
	}{
		{"a shown companion", tied, page("pet", false, ""), owner, true},
		{"a companion made private", tied, page("pet", true, ""), owner, false},
		{"a companion shown to chosen people", tied, page("pet", false, entities.VisibilityCustom), owner, false},
		{"a private hero", tied, page("hero", true, ""), owner, true},
		{"someone else", tied, page("pet", false, ""), "u2", false},
		{"no user", tied, page("pet", false, ""), "", false},
		{"no page", tied, nil, owner, false},
		{"a reader without companions", struct{}{}, page("pet", true, ""), owner, true},
		{"a failed lookup on a hidden page", fakeCompanionLookup{err: errors.New("down")}, page("x", true, ""), owner, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := playerHolds(context.Background(), tc.src, tc.e, tc.user); got != tc.want {
				t.Errorf("playerHolds = %v, want %v", got, tc.want)
			}
		})
	}
}
