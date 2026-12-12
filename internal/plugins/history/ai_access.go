package history

import (
	"context"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// AccessKind is the `history-access` block: it gives a member the History
// page, or takes it back, the way the page's own access form does. Making
// save points, going back and deleting stay out of its reach.
func (a *AI) AccessKind() aiplug.Kind { return accessKind{a} }

type accessKind struct{ a *AI }

var (
	_ aiplug.Kind    = accessKind{}
	_ aiplug.Briefed = accessKind{}
)

func (accessKind) Name() string  { return "history-access" }
func (accessKind) Label() string { return "History access" }
func (accessKind) Brief() string {
	return "history access: let a member open the History page, or take it back; the Director team always has it"
}

func (accessKind) Doc() string {
	return "Lets one member open the History page (the save points), or takes that back, matched by the member's display name in `name`. Keys: `access` (`yes` or `no`), and `for` when it is `yes`: `week`, `month` or `good` (until the Director takes it back). Giving it again to someone who already has it only changes how long. Only on the Director's key. Members of the Director team already have it, and so are not listed. The owner can change it on the History page at any time.\n\n```\n---\nkind: history-access\nname: Pat\naccess: yes\nfor: month\n---\n```\n\n```\n---\nkind: history-access\nname: Lee\naccess: no\n---\n```"
}

// accessUntil is how long a grant lasts, as the page's form words it.
func accessUntil(now time.Time, forWhat string) (until *time.Time, ok bool) {
	switch forWhat {
	case "week":
		t := now.Add(7 * 24 * time.Hour)
		return &t, true
	case "month":
		t := now.AddDate(0, 1, 0)
		return &t, true
	case "good":
		return nil, true
	}
	return nil, false
}

// accessPlan is what a row means once it has been checked: who, and whether
// to give or take away, for how long.
type accessPlan struct {
	member Member
	give   bool
	until  *time.Time
	has    bool // the member already holds a grant
	forKey string
}

func (k accessKind) plan(ctx context.Context, campaignID string, act aiplug.Actor, r aiplug.Record) (accessPlan, aiplug.Plan) {
	fail := func(msg string) (accessPlan, aiplug.Plan) { return accessPlan{}, aiplug.Plan{Error: msg} }
	// The page's Grant and Ungrant need the Director team.
	if !act.CanAuthorDmOnly() {
		return fail("only the Director team can give or take back access to the History page")
	}
	if r.Action != aiplug.ActionCreate && r.Action != aiplug.ActionUpdate {
		return fail("history access is set with `action: create` or `update`; use `access: no` to take it back")
	}
	for key := range r.Fields {
		switch strings.ToLower(key) {
		case "kind", "action", "name", "access", "for", "reason":
		default:
			return fail("history access takes only `name`, `access` and `for`; remove `" + key + "` from the block")
		}
	}
	name := strings.TrimSpace(r.Name)
	if name == "" {
		return fail("history access needs the member's name")
	}
	var give bool
	switch strings.ToLower(r.Str("access")) {
	case "yes", "true", "on":
		give = true
	case "no", "false", "off":
	default:
		return fail("access is yes or no")
	}
	var until *time.Time
	forKey := strings.ToLower(r.Str("for"))
	if give {
		var ok bool
		if until, ok = accessUntil(k.a.svc.now(), forKey); !ok {
			return fail("`for` is week, month or good")
		}
	} else if forKey != "" {
		return fail("`for` goes with `access: yes`; remove it")
	}
	if k.a.members == nil {
		return fail("the members could not be read")
	}
	others, err := k.a.members.OtherMembers(ctx, campaignID)
	if err != nil {
		return fail("the members could not be read")
	}
	var hits []Member
	for _, m := range others {
		if aiplug.SameName(m.Name, name) {
			hits = append(hits, m)
		}
	}
	switch len(hits) {
	case 0:
		return fail("no member called " + aiplug.Quote(name) + " who is not on the Director team")
	case 1:
	default:
		return fail("more than one member is called " + aiplug.Quote(name) + "; change it on the History page")
	}
	grants, err := k.a.svc.repo.Grants(ctx, campaignID)
	if err != nil {
		return fail("could not read who has access")
	}
	has := false
	for _, g := range grants {
		if g.UserID == hits[0].UserID {
			has = true
		}
	}
	return accessPlan{member: hits[0], give: give, until: until, has: has, forKey: forKey}, aiplug.Plan{}
}

func (k accessKind) Plan(ctx context.Context, campaignID string, act aiplug.Actor, r aiplug.Record) aiplug.Plan {
	ap, p := k.plan(ctx, campaignID, act, r)
	if p.Error != "" {
		return p
	}
	who := aiplug.Quote(ap.member.Name)
	length := map[string]string{"week": "for a week", "month": "for a month", "good": "until the Director takes it back"}[ap.forKey]
	switch {
	case ap.give && ap.has:
		return aiplug.Plan{Summary: "changes how long " + who + " can open the History page: " + length}
	case ap.give:
		return aiplug.Plan{Summary: "lets " + who + " open the History page " + length}
	case ap.has:
		return aiplug.Plan{Summary: "takes the History page back from " + who}
	}
	return aiplug.Plan{Summary: who + " has no access to the History page, so nothing changes"}
}

// Apply re-plans, then writes through the same repository calls and activity
// entries as the page's access form.
func (k accessKind) Apply(ctx context.Context, campaignID string, act aiplug.Actor, r aiplug.Record) error {
	ap, p := k.plan(ctx, campaignID, act, r)
	if p.Error != "" {
		return apperror.NewBadRequest(p.Error)
	}
	if ap.give {
		if err := k.a.svc.repo.SetGrant(ctx, campaignID, ap.member.UserID, act.UserID, ap.until); err != nil {
			return err
		}
		k.record(ctx, campaignID, act, actionAccessGiven, map[string]any{"user_id": ap.member.UserID, "for": ap.forKey, "via": "ai"})
		return nil
	}
	if !ap.has {
		return nil
	}
	if err := k.a.svc.repo.RemoveGrant(ctx, campaignID, ap.member.UserID); err != nil {
		return err
	}
	k.record(ctx, campaignID, act, actionAccessTaken, map[string]any{"user_id": ap.member.UserID, "via": "ai"})
	return nil
}

func (k accessKind) record(ctx context.Context, campaignID string, act aiplug.Actor, action string, details map[string]any) {
	if k.a.recorder != nil {
		k.a.recorder.Record(ctx, campaignID, act.UserID, action, details)
	}
}

// Export is empty: who holds access is read on the History page, and a block
// is a change asked for, not a copy to send back.
func (accessKind) Export(context.Context, string, aiplug.Actor) (string, error) { return "", nil }
