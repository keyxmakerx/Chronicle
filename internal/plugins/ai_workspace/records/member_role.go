package records

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// MemberAPI is the People page's role menu, narrowed to what an AI row needs.
// The campaigns service satisfies it as it is.
type MemberAPI interface {
	GetMember(ctx context.Context, campaignID, userID string) (*campaigns.CampaignMember, error)
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
	GetByID(ctx context.Context, id string) (*campaigns.Campaign, error)
	SetMemberAccess(ctx context.Context, campaignID, userID, access string) error
}

// MemberRoleKind lets an AI ask to make a member a Player, a Scribe or a
// Co-DM. It is the People page's role menu and nothing more: removing people,
// inviting them and transferring ownership stay on that page.
type MemberRoleKind struct {
	Svc MemberAPI
	// Audit records the change the way the People page does, so a role an
	// AI row changed shows in the campaign's audit log. Nil records nothing.
	Audit func(ctx context.Context, campaignID, userID, action string, details map[string]any)
}

func (MemberRoleKind) Name() string  { return "member" }
func (MemberRoleKind) Label() string { return "Member role" }
func (MemberRoleKind) Brief() string {
	return "change a member's role to Player, Scribe or Co-DM (owner only)"
}
func (MemberRoleKind) Doc() string {
	return "Changes what a member of the campaign may do, the same choice as the role menu on the People page. " +
		"Keys: `name`, the member's display name; `role`, one of `player`, `scribe` or `co-dm`. " +
		"A Scribe can write and edit pages; a Co-DM is a Scribe who also sees and writes what is for the Director only; a Player does neither. " +
		"Only the campaign's owner can change roles, and the owner's own role cannot be changed here. Members are not invited, removed or made owner with this row. " +
		"When two members share a name the row is refused: ask the owner to change it on the People page. The export below lists each member with their role.\n\n" +
		"```\n---\nkind: member\nname: Pat\nrole: scribe\n---\n```"
}

// Title names the review row after the member.
func (MemberRoleKind) Title(r Record) string {
	if n := memberName(r); n != "" {
		return n
	}
	return "Member"
}

func memberName(r Record) string {
	if n := strings.TrimSpace(r.Name); n != "" {
		return n
	}
	return strings.TrimSpace(r.Str("name"))
}

// isOwner checks the stored membership, not just the actor's role: an export
// for what players see carries the owner's id with a player's role, and a
// Co-DM shares the owner's visibility role.
func (k MemberRoleKind) isOwner(ctx context.Context, campaignID string, a Actor) (bool, error) {
	if !a.CanAuthorDmOnly() || a.UserID == "" {
		return false, nil
	}
	m, err := k.Svc.GetMember(ctx, campaignID, a.UserID)
	if err != nil {
		if isNotFoundErr(err) {
			return false, nil // not a member reads as not the owner
		}
		return false, err
	}
	return m != nil && m.Role >= campaigns.RoleOwner, nil
}

// memberRoleWord maps the row's `role:` to the menu's value and its words.
func memberRoleWord(s string) (access, label string, ok bool) {
	switch strings.ToLower(strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.TrimSpace(s))) {
	case "player":
		return campaigns.AccessPlayer, "a Player", true
	case "scribe":
		return campaigns.AccessScribe, "a Scribe", true
	case "codm":
		return campaigns.AccessCoDM, "a Co-DM", true
	}
	return "", "", false
}

// memberTarget is the one member a record names.
type memberTarget struct {
	member  campaigns.CampaignMember
	access  string
	article string
	camp    *campaigns.Campaign
}

func (k MemberRoleKind) resolve(ctx context.Context, campaignID string, r Record) (memberTarget, error) {
	var t memberTarget
	name := memberName(r)
	if name == "" {
		return t, badRequestf("name the member in `name:`")
	}
	access, label, ok := memberRoleWord(r.Str("role"))
	if !ok {
		return t, badRequestf("`role:` is `player`, `scribe` or `co-dm`")
	}
	members, err := k.Svc.ListMembers(ctx, campaignID)
	if err != nil {
		return t, err
	}
	var found []campaigns.CampaignMember
	for _, m := range members {
		if sameName(m.DisplayName, name) {
			found = append(found, m)
		}
	}
	switch len(found) {
	case 0:
		return t, badRequestf("no member of this campaign is called %s", quote(name))
	case 1:
	default:
		return t, badRequestf("more than one member is called %s; ask the owner to tell them apart on the People page", quote(name))
	}
	if found[0].Role >= campaigns.RoleOwner {
		return t, badRequestf("%s owns the campaign; the owner's role can't be changed", found[0].DisplayName)
	}
	camp, err := k.Svc.GetByID(ctx, campaignID)
	if err != nil {
		return t, err
	}
	if camp == nil {
		return t, apperror.NewNotFound("campaign not found")
	}
	return memberTarget{member: found[0], access: access, article: label, camp: camp}, nil
}

func (k MemberRoleKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	if r.Action == ActionCreate || r.Action == ActionDelete {
		return Plan{Error: "a member's role is changed with `action: update`; people are invited and removed on the People page"}
	}
	if owner, err := k.isOwner(ctx, campaignID, a); err != nil {
		return Plan{Error: planError(err)}
	} else if !owner {
		return Plan{Error: "only the campaign's owner can change a member's role"}
	}
	t, err := k.resolve(ctx, campaignID, r)
	if err != nil {
		return Plan{Error: planError(err)}
	}
	if campaigns.MemberAccess(t.camp, t.member) == t.access {
		return Plan{Error: t.member.DisplayName + " is already " + t.article}
	}
	p := Plan{Summary: t.member.DisplayName + " becomes " + t.article}
	if t.access == campaigns.AccessCoDM {
		p.Warnings = append(p.Warnings, "a Co-DM sees and writes everything meant for the Director only")
	}
	if note := campaigns.MemberAccessNote(t.camp, t.member, "DM"); note != "" {
		p.Warnings = append(p.Warnings, t.member.DisplayName+": "+strings.ToLower(note[:1])+note[1:])
	}
	return p
}

func (k MemberRoleKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	if p := k.Plan(ctx, campaignID, a, r); p.Error != "" {
		return apperror.NewBadRequest(p.Error)
	}
	t, err := k.resolve(ctx, campaignID, r)
	if err != nil {
		return err
	}
	if err := k.Svc.SetMemberAccess(ctx, campaignID, t.member.UserID, t.access); err != nil {
		return err
	}
	if k.Audit != nil {
		k.Audit(ctx, campaignID, a.UserID, "member.role_changed", map[string]any{
			"target_user_id": t.member.UserID,
			"new_role":       t.access,
		})
	}
	return nil
}

// Export lists each member and their role, for the owner only: who holds
// which role is the owner's business, not something a player's AI should see.
func (k MemberRoleKind) Export(ctx context.Context, campaignID string, a Actor) (string, error) {
	if owner, err := k.isOwner(ctx, campaignID, a); err != nil || !owner {
		return "", err
	}
	members, err := k.Svc.ListMembers(ctx, campaignID)
	if err != nil || len(members) == 0 {
		return "", err
	}
	camp, err := k.Svc.GetByID(ctx, campaignID)
	if err != nil || camp == nil {
		return "", err
	}
	var b strings.Builder
	for _, m := range members {
		if m.Role >= campaigns.RoleOwner {
			continue // the owner's role is not the AI's to change
		}
		role := "player"
		switch campaigns.MemberAccess(camp, m) {
		case campaigns.AccessScribe:
			role = "scribe"
		case campaigns.AccessCoDM:
			role = "co-dm"
		}
		b.WriteString("---\nkind: member\nname: " + quote(m.DisplayName) + "\nrole: " + role + "\n---\n\n")
	}
	return b.String(), nil
}

// isNotFoundErr is a missing membership, which reads as "not the owner".
func isNotFoundErr(err error) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code == http.StatusNotFound
}
