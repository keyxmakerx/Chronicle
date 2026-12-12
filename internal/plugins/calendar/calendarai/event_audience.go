package calendarai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// audienceDoc is the event kind's description of `only_for` and `hidden_from`.
const audienceDoc = "To keep an event from some players, for the owner or a co-DM: `only_for` is a list of member names, and only those players see the event; `hidden_from` is a list of member names who do not see it, while everyone else does. Give one of them, not both (`only_for` wins when both are stored). Names are the members' display names; the owner is never listed, as they see every event. On update, `only_for: none` or `hidden_from: none` takes the rule away so the event is open to its usual audience again, and leaving both out keeps the rule as it is. `visibility: dm_only` still hides the event from every player."

// memberLister reads a campaign's members. The campaigns service handed to
// the event kind as its importance-level source is one; without it the two
// audience keys are refused rather than guessed at.
type memberLister interface {
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
}

// audienceSpec is an event row's per-player rule: absent (keep), cleared, or
// set to the ids its names resolve to.
type audienceSpec struct {
	rules   patch.Field[string]
	summary string // for the review line; "" when the row names no rule
}

func (s audienceSpec) toCreate(in *calendar.CreateEventInput) {
	if v, ok := s.rules.Get(); ok {
		in.VisibilityRules = &v
	}
}

func (s audienceSpec) toUpdate(in *calendar.UpdateEventInput) { in.VisibilityRules = s.rules }

func withAudience(summary string, s audienceSpec) string {
	if s.summary == "" {
		return summary
	}
	return summary + ", " + s.summary
}

// readAudience resolves `only_for` and `hidden_from` to member ids. It holds
// the same gate as the calendar service (the Director team only), so the
// review refuses a row that Apply would be refused anyway.
func (k EventKind) readAudience(ctx context.Context, campaignID string, a Actor, r Record) (audienceSpec, error) {
	var none audienceSpec
	only, hidden := r.Has("only_for"), r.Has("hidden_from")
	if !only && !hidden {
		return none, nil
	}
	if !a.CanAuthorDmOnly() {
		return none, badRequestf("only the owner or a co-DM can choose who sees an event")
	}
	if r.Action == ActionDelete {
		return none, badRequestf("only_for and hidden_from don't go with action: delete")
	}
	if only && hidden {
		return none, badRequestf("give only_for or hidden_from, not both")
	}
	key := "hidden_from"
	if only {
		key = "only_for"
	}
	items := r.List(key)
	if len(items) == 1 && strings.EqualFold(strings.TrimSpace(fmt.Sprint(items[0])), pageNone) {
		if r.Action != ActionUpdate {
			return none, badRequestf("%s: none only applies to action: update; leave %s out instead", key, key)
		}
		return audienceSpec{rules: patch.Null[string](), summary: "open to its usual audience again"}, nil
	}
	var names []string
	for _, it := range items {
		if n := strings.TrimSpace(fmt.Sprint(it)); n != "" && it != nil {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return none, badRequestf("%s needs a list of member names, or none to take the rule away", key)
	}
	ml, ok := k.Tiers.(memberLister)
	if !ok {
		return none, badRequestf("%s can't be set here; leave it out", key)
	}
	members, err := ml.ListMembers(ctx, campaignID)
	if err != nil {
		return none, badRequestf("could not read the campaign's members; try again in a moment")
	}
	var ids, shown []string
	seen := map[string]bool{}
	for _, n := range names {
		var hit *campaigns.CampaignMember
		dup := false
		for i := range members {
			if sameName(members[i].DisplayName, n) {
				dup = dup || hit != nil
				hit = &members[i]
			}
		}
		switch {
		case hit == nil:
			return none, badRequestf("%s: no member is called %s", key, quote(n))
		case dup:
			return none, badRequestf("%s: more than one member is called %s; set it on the event's own page", key, quote(n))
		case hit.Role >= campaigns.RoleOwner:
			return none, badRequestf("%s: %s owns the campaign and sees every event", key, quote(n))
		}
		if !seen[hit.UserID] {
			seen[hit.UserID] = true
			ids = append(ids, hit.UserID)
			shown = append(shown, hit.DisplayName)
		}
	}
	rules := calendar.VisibilityRules{DeniedUsers: ids}
	line := "hidden from " + strings.Join(shown, ", ")
	if only {
		rules = calendar.VisibilityRules{AllowedUsers: ids}
		line = "visible only to " + strings.Join(shown, ", ")
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return none, badRequestf("could not write the rule")
	}
	return audienceSpec{rules: patch.Of(string(raw)), summary: line}, nil
}
