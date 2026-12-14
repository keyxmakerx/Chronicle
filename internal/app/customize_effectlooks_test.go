package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// recordingEffectLooks stands in for the campaign service and records the call.
type recordingEffectLooks struct {
	calls    int
	campaign string
	looks    *campaigns.EffectLooks
}

func (r *recordingEffectLooks) UpdateEffectLooks(_ context.Context, campaignID string, looks *campaigns.EffectLooks) error {
	r.calls++
	r.campaign, r.looks = campaignID, looks
	return nil
}

func TestEffectLooksSection_OwnerOnlyAndShape(t *testing.T) {
	raw := json.RawMessage(`{"defaults":{"dazed":"halo"},"offered":{"dazed":["stars"]},
		"abilities":{"dolabra and net":{"restrained":"stone"}},"no_guess":true,
		"_changes":[{"label":"Tokens and effects","href":"/x"}]}`)
	for _, role := range []campaigns.Role{campaigns.RolePlayer, campaigns.RoleScribe} {
		rec := &recordingEffectLooks{}
		if _, err := newEffectLooksSection(rec).Apply(context.Background(), ccWith(role, true), "u1", raw); err == nil {
			t.Errorf("role %v: saved, want refused", role)
		}
		if rec.calls != 0 {
			t.Errorf("role %v: the service was called", role)
		}
	}
	rec := &recordingEffectLooks{}
	sec := newEffectLooksSection(rec)
	if sec.Key != "effectlooks" {
		t.Fatalf("key = %q", sec.Key)
	}
	if _, err := sec.Apply(context.Background(), ccWith(campaigns.RoleOwner, false), "u1", raw); err != nil {
		t.Fatal(err)
	}
	if rec.calls != 1 || rec.campaign != "camp-1" {
		t.Fatalf("calls %d campaign %q", rec.calls, rec.campaign)
	}
	l := rec.looks
	if l.Defaults["dazed"] != "halo" || len(l.Offered["dazed"]) != 1 || l.Abilities["dolabra and net"]["restrained"] != "stone" || !l.NoGuess {
		t.Errorf("looks = %+v", l)
	}
	if _, err := sec.Apply(context.Background(), ccWith(campaigns.RoleOwner, false), "u1", json.RawMessage(`[1]`)); err == nil {
		t.Error("a list was accepted")
	}
}
