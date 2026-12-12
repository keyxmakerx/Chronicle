package calendarai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// audienceTiers is the importance-level source that also lists members, as
// the campaigns service does.
type audienceTiers struct {
	fakeTiers
	members []campaigns.CampaignMember
}

func (a audienceTiers) ListMembers(context.Context, string) ([]campaigns.CampaignMember, error) {
	return a.members, nil
}

func TestEventKind_Audience(t *testing.T) {
	ctx := context.Background()
	members := []campaigns.CampaignMember{
		{UserID: "u-owner", Role: campaigns.RoleOwner, DisplayName: "Ada"},
		{UserID: "u-pat", Role: campaigns.RolePlayer, DisplayName: "Pat"},
		{UserID: "u-lee", Role: campaigns.RolePlayer, DisplayName: "Lee"},
		{UserID: "u-s1", Role: campaigns.RolePlayer, DisplayName: "Sam"},
		{UserID: "u-s2", Role: campaigns.RolePlayer, DisplayName: "sam"},
	}
	scribe := Actor{UserID: "u-sc", Role: 2}
	stored := []calendar.Event{{ID: "e1", Name: "Feast", Year: 1492, Month: 1, Day: 5}}
	day := map[string]any{"year": 1492, "month": 1, "day": 5}
	with := func(kv ...any) map[string]any {
		m := map[string]any{}
		for k, v := range day {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}
	rules := func(t *testing.T, raw string) calendar.VisibilityRules {
		t.Helper()
		var v calendar.VisibilityRules
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	tests := []struct {
		name    string
		actor   Actor
		action  string
		fields  map[string]any
		noList  bool // the importance source cannot list members
		wantErr string
		summary string
		check   func(t *testing.T, c *fakeCal)
	}{
		{name: "update hides from two players", action: ActionUpdate, fields: with("hidden_from", []any{"pat", "Lee"}),
			summary: "hidden from Pat, Lee", check: func(t *testing.T, c *fakeCal) {
				raw, _ := c.updates[0].VisibilityRules.Get()
				if v := rules(t, raw); strings.Join(v.DeniedUsers, ",") != "u-pat,u-lee" || len(v.AllowedUsers) != 0 {
					t.Errorf("rules %s", raw)
				}
			}},
		{name: "update shows to one player only", action: ActionUpdate, fields: with("only_for", "Pat"),
			summary: "visible only to Pat", check: func(t *testing.T, c *fakeCal) {
				raw, _ := c.updates[0].VisibilityRules.Get()
				if v := rules(t, raw); strings.Join(v.AllowedUsers, ",") != "u-pat" || len(v.DeniedUsers) != 0 {
					t.Errorf("rules %s", raw)
				}
			}},
		{name: "none clears", action: ActionUpdate, fields: with("only_for", "none"), summary: "usual audience", check: func(t *testing.T, c *fakeCal) {
			if in := c.updates[0]; !in.VisibilityRules.Present() || !in.VisibilityRules.IsNull() {
				t.Errorf("rules not cleared: %+v", in.VisibilityRules)
			}
		}},
		{name: "absent key keeps the rules", action: ActionUpdate, fields: with("color", "#aabbcc"), check: func(t *testing.T, c *fakeCal) {
			if c.updates[0].VisibilityRules.Present() {
				t.Error("rules changed without a key")
			}
		}},
		{name: "create carries the rule", action: ActionCreate, fields: with("hidden_from", []any{"Lee"}), check: func(t *testing.T, c *fakeCal) {
			if r := c.events[0].VisibilityRules; r == nil || !strings.Contains(*r, "u-lee") {
				t.Errorf("rules %v", r)
			}
		}},
		{name: "duplicate names collapse", action: ActionUpdate, fields: with("hidden_from", []any{"Pat", "pat"}), summary: "hidden from Pat", check: func(t *testing.T, c *fakeCal) {
			raw, _ := c.updates[0].VisibilityRules.Get()
			if v := rules(t, raw); len(v.DeniedUsers) != 1 {
				t.Errorf("rules %s", raw)
			}
		}},
		{name: "scribe refused", actor: scribe, action: ActionUpdate, fields: with("hidden_from", "Pat"), wantErr: "only the owner or a co-DM"},
		{name: "player refused", actor: player, action: ActionUpdate, fields: with("only_for", "Pat"), wantErr: "only the owner or a co-DM"},
		{name: "scribe may still edit without the keys", actor: scribe, action: ActionUpdate, fields: with("color", "#aabbcc")},
		{name: "unknown member", action: ActionUpdate, fields: with("hidden_from", "Nobody"), wantErr: `no member is called "Nobody"`},
		{name: "ambiguous member", action: ActionUpdate, fields: with("hidden_from", "Sam"), wantErr: "more than one member"},
		{name: "owner cannot be hidden from", action: ActionUpdate, fields: with("hidden_from", "Ada"), wantErr: "owns the campaign"},
		{name: "both keys", action: ActionUpdate, fields: with("hidden_from", "Pat", "only_for", "Lee"), wantErr: "not both"},
		{name: "empty list", action: ActionUpdate, fields: with("only_for", []any{}), wantErr: "needs a list of member names"},
		{name: "none on create", action: ActionCreate, fields: with("hidden_from", "none"), wantErr: "only applies to action: update"},
		{name: "keys with delete", action: ActionDelete, fields: with("hidden_from", "Pat"), wantErr: "don't go with action: delete"},
		{name: "no member list", action: ActionUpdate, fields: with("hidden_from", "Pat"), noList: true, wantErr: "can't be set here"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCal()
			c.stored = append([]calendar.Event(nil), stored...)
			k := EventKind{Svc: c, Tiers: audienceTiers{defaultTiers(), members}}
			if tt.noList {
				k.Tiers = defaultTiers()
			}
			a := tt.actor
			if a == (Actor{}) {
				a = owner
			}
			r := rec("event", tt.action, "Feast", tt.fields, "")
			p := k.Plan(ctx, camp, a, r)
			err := k.Apply(ctx, camp, a, r)
			if tt.wantErr != "" {
				if !strings.Contains(p.Error, tt.wantErr) || err == nil {
					t.Fatalf("plan %+v, apply %v; want refusal %q", p, err, tt.wantErr)
				}
				if len(c.updates)+len(c.events) != 0 {
					t.Fatal("a refused row wrote")
				}
				return
			}
			if p.Error != "" || err != nil {
				t.Fatalf("plan %+v, apply %v", p, err)
			}
			if !strings.Contains(p.Summary, tt.summary) {
				t.Errorf("summary %q lacks %q", p.Summary, tt.summary)
			}
			if tt.check != nil {
				tt.check(t, c)
			}
		})
	}
}
