package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

type fixedSessionSearch struct{}

func (fixedSessionSearch) SearchSessions(context.Context, string, string) ([]map[string]string, error) {
	return []map[string]string{{"id": "s1"}}, nil
}

func TestSessionSearch_OffWithGameNights(t *testing.T) {
	for _, on := range []bool{true, false} {
		a := &sessionSearchAdapter{addons: fakeComingUpAddons{sessions.SessionsAddonSlug: on}, svc: fixedSessionSearch{}}
		got, err := a.SearchSessions(context.Background(), "c", "night")
		if err != nil || (len(got) == 1) != on {
			t.Errorf("game nights on = %v: found %v (%v)", on, got, err)
		}
	}
}
