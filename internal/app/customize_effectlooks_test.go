package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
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
		if _, err := newEffectLooksSection(rec, nil).Apply(context.Background(), ccWith(role, true), "u1", raw); err == nil {
			t.Errorf("role %v: saved, want refused", role)
		}
		if rec.calls != 0 {
			t.Errorf("role %v: the service was called", role)
		}
	}
	rec := &recordingEffectLooks{}
	sec := newEffectLooksSection(rec, nil)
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

// effectLooksBus records what a save publishes.
type effectLooksBus struct{ msgs []*ws.Message }

func (b *effectLooksBus) Publish(m *ws.Message) { b.msgs = append(b.msgs, m) }

func TestEffectLooksSection_TellsFoundryOnSave(t *testing.T) {
	raw := json.RawMessage(`{"defaults":{"restrained":"manacles"}}`)
	bus := &effectLooksBus{}
	sec := newEffectLooksSection(&recordingEffectLooks{}, &effectLooksLive{bus: bus})
	if _, err := sec.Apply(context.Background(), ccWith(campaigns.RolePlayer, true), "u1", raw); err == nil {
		t.Fatal("a player saved")
	}
	if len(bus.msgs) != 0 {
		t.Fatalf("a refused save published %d messages", len(bus.msgs))
	}
	if _, err := sec.Apply(context.Background(), ccWith(campaigns.RoleOwner, false), "u1", raw); err != nil {
		t.Fatal(err)
	}
	if len(bus.msgs) != 1 {
		t.Fatalf("published %d messages, want 1", len(bus.msgs))
	}
	m := bus.msgs[0]
	if m.Type != ws.MsgEffectLooksChanged || m.CampaignID != "camp-1" || !m.RequiresDM {
		t.Errorf("message = type %q campaign %q requiresDM %v", m.Type, m.CampaignID, m.RequiresDM)
	}
	var p map[string]string
	if err := json.Unmarshal(m.Payload, &p); err != nil || len(p) != 1 || p["campaignId"] != "camp-1" {
		t.Errorf("payload = %#v, want only the campaign id", m.Payload)
	}
}

func TestTableRulesChanged_TellsFoundry(t *testing.T) {
	bus := &effectLooksBus{}
	(&effectLooksLive{bus: bus}).TableRulesChanged("camp-1")
	(&effectLooksLive{}).TableRulesChanged("camp-1") // no socket yet: tells nobody, no panic
	if len(bus.msgs) != 1 || bus.msgs[0].Type != ws.MsgTableRulesChanged || !bus.msgs[0].RequiresDM || bus.msgs[0].CampaignID != "camp-1" {
		t.Fatalf("messages = %+v", bus.msgs)
	}
}
