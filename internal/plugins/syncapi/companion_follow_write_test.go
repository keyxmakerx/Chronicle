package syncapi

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// followWriteInner is the service behind the reader in these tests: the
// partial-update stub plus the hero-fields read the reader needs.
type followWriteInner struct {
	*stubEntityServiceForPartialUpdate
	hero map[string]any // the page's hero's stored fields; nil when untied
}

func (*followWriteInner) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return nil
}

func (f *followWriteInner) CompanionHeroFields(_ context.Context, ids []string) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	if f.hero != nil {
		for _, id := range ids {
			out[id] = f.hero
		}
	}
	return out, nil
}

type followWriteRules []entities.CompanionFollowRule

func (r followWriteRules) CompanionFollowRules(context.Context, string) []entities.CompanionFollowRule {
	return r
}

// The stub page's "hp" stands in for a followed companion field.
var followHP = followWriteRules{{
	HeroClassField: "class", HeroClassValue: "Beastheart",
	Copies: []entities.CompanionFollowCopy{{HeroField: "stamina_max", CompanionField: "hp"}},
}}

// A tied companion is served its hero's number, so a sync write of that key
// must not store it; every other key and every untied or non-matching page
// writes as before.
func TestSyncWritesLeaveFollowedFieldsAlone(t *testing.T) {
	beastheart := map[string]any{"class": "Beastheart", "stamina_max": float64(41)}
	tests := []struct {
		name       string
		hero       map[string]any
		body       string
		wantMerges []map[string]any
	}{
		{"tied: the followed key is dropped, the rest kept", beastheart, `{"fields_data":{"hp":99,"ac":15}}`, []map[string]any{{"ac": float64(15)}}},
		{"tied: only the followed key means no write", beastheart, `{"fields_data":{"hp":99}}`, nil},
		{"tied to another class: stored as before", map[string]any{"class": "Fury", "stamina_max": float64(41)}, `{"fields_data":{"hp":99,"ac":15}}`, []map[string]any{{"hp": float64(99), "ac": float64(15)}}},
		{"untied: stored as before", nil, `{"fields_data":{"hp":99,"ac":15}}`, []map[string]any{{"hp": float64(99), "ac": float64(15)}}},
		{"hero number not a number: nothing is served, so stored", map[string]any{"class": "Beastheart", "stamina_max": "lots"}, `{"fields_data":{"hp":99}}`, []map[string]any{{"hp": float64(99)}}},
	}
	for _, tt := range tests {
		for _, door := range []string{"PUT entity", "PUT fields"} {
			t.Run(door+"/"+tt.name, func(t *testing.T) {
				stub := &stubEntityServiceForPartialUpdate{}
				svc := entities.NewCompanionFollowReader(&followWriteInner{stub, tt.hero}, followHP)
				h := NewAPIHandler(nil, svc, stubCampaignSvcOwner{}, nil)
				c, rec := newPartialUpdateContext(http.MethodPut, "/api/v1/campaigns/camp-1/entities/ent-1", tt.body)
				var err error
				if door == "PUT entity" {
					err = h.UpdateEntity(c)
				} else {
					err = h.UpdateEntityFields(c)
				}
				if err != nil {
					t.Fatalf("%v (status %d)", err, rec.Code)
				}
				if !reflect.DeepEqual(stub.merges, tt.wantMerges) {
					t.Errorf("merged %v, want %v", stub.merges, tt.wantMerges)
				}
			})
		}
	}
}

// A write whose only key was the rule's changes nothing, so it must not touch
// the row through an empty update either.
func TestSyncWriteOfOnlyFollowedKeyCallsNoUpdate(t *testing.T) {
	stub := &stubEntityServiceForPartialUpdate{}
	svc := entities.NewCompanionFollowReader(&followWriteInner{stub, map[string]any{"class": "Beastheart", "stamina_max": float64(41)}}, followHP)
	h := NewAPIHandler(nil, svc, stubCampaignSvcOwner{}, nil)
	c, _ := newPartialUpdateContext(http.MethodPut, "/api/v1/campaigns/camp-1/entities/ent-1", `{"fields_data":{"hp":99}}`)
	if err := h.UpdateEntity(c); err != nil {
		t.Fatal(err)
	}
	if len(stub.updates) != 0 || len(stub.merges) != 0 {
		t.Errorf("updates=%v merges=%v, want none", stub.updates, stub.merges)
	}
}

// The response to a write is the same served page a GET gives, and a rename
// beside a dropped key still goes through Update with no field merge.
func TestSyncUpdateResponseIsServed(t *testing.T) {
	stub := &stubEntityServiceForPartialUpdate{}
	svc := entities.NewCompanionFollowReader(&followWriteInner{stub, map[string]any{"class": "Beastheart", "stamina_max": float64(41)}}, followHP)
	h := NewAPIHandler(nil, svc, stubCampaignSvcOwner{}, nil)
	c, rec := newPartialUpdateContext(http.MethodPut, "/api/v1/campaigns/camp-1/entities/ent-1", `{"name":"Hawk","fields_data":{"hp":99}}`)
	if err := h.UpdateEntity(c); err != nil {
		t.Fatal(err)
	}
	if len(stub.updates) != 1 || len(stub.merges) != 0 {
		t.Errorf("updates=%d merges=%d, want 1 and 0", len(stub.updates), len(stub.merges))
	}
	if body := rec.Body.String(); !strings.Contains(body, `"hp":41`) {
		t.Errorf("response %s does not carry the served hp 41", body)
	}
}
