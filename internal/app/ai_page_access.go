package app

// ai_page_access.go lets AI Import set who a page is shown to and who may
// edit it, the way the owner's page permissions editor does. The page block
// stays a plain public/private switch; this kind is the per-person part.

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

func init() {
	// Beside the other per-page settings (layouts, templates).
	addAIKinds(189, func(d *aiDeps) []records.Kind {
		if d.Entities == nil || d.Campaigns == nil {
			return nil
		}
		return []records.Kind{aiPageAccessKind{pages: d.Entities, members: d.Campaigns}}
	})
}

// aiAccessPages is the slice of the entities service the kind uses, which is
// the same one the permissions editor's handler calls.
type aiAccessPages interface {
	GetByNameSlug(ctx context.Context, campaignID, nameSlug string) (*entities.Entity, error)
	GetEntityPermissions(ctx context.Context, entityID string) ([]entities.EntityPermission, error)
	SetEntityPermissions(ctx context.Context, entityID string, input entities.SetPermissionsInput) error
	List(ctx context.Context, campaignID string, typeID int, role int, userID string, opts entities.ListOptions) ([]entities.Entity, int, error)
}

// aiAccessMembers is the campaign's member list the editor's picker uses.
type aiAccessMembers interface {
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
}

// Role levels a role grant carries, as the editor stores them: a grant
// covers everyone at or above its level.
const (
	accessPlayersLevel = "1"
	accessScribesLevel = "2"
)

// aiPageAccessKind writes a page's custom sharing and editors. It is for the
// Director team alone, the same gate as the permissions editor's routes
// (internal/plugins/entities/routes.go: dmTeam, Actor.CanAuthorDmOnly).
type aiPageAccessKind struct {
	pages   aiAccessPages
	members aiAccessMembers
}

var (
	_ aiplug.Kind    = aiPageAccessKind{}
	_ aiplug.Briefed = aiPageAccessKind{}
)

func (aiPageAccessKind) Name() string  { return "page-access" }
func (aiPageAccessKind) Label() string { return "Page access" }
func (aiPageAccessKind) Brief() string {
	return "choose which members a page is shown to and who may edit it (owner or co-DM only)"
}

func (aiPageAccessKind) Doc() string {
	return "Who a page is shown to and who may edit it (owner or co-DM only), matched by `name` = the page's name. Keys, each optional but at least one needed: `shown_to` is `everyone`, `hidden` (Directors only), `none` (drop the page's own sharing and go back to everyone), or a list of members by display name and/or the words `scribes` and `players`, as `shown_to: [Pat, Sam, scribes]`; `editors` is a list of members by display name and/or `scribes`, or `none` to clear it. A key you leave out keeps what the page has. Anyone who may edit a page can also see it, so `hidden` cannot be combined with editors. On a page with the standard sharing, scribes already edit what everyone sees; naming `editors` gives that page its own list, and only those named (and the Directors) may edit. Sharing set by group in the page editor is kept unless the page goes back to standard sharing. Use the page block's `visibility` for a plain public/private switch.\n\n" +
		"```\n---\nkind: page-access\naction: update\nname: The Lastwell Gate\nshown_to: [Pat, Sam]\neditors: [scribes]\n---\n```"
}

// accessSubject is one person or role a grant names, with the words to show.
type accessSubject struct {
	typ   entities.SubjectType
	id    string
	label string
}

// accessAsk is a record's keys, resolved to people.
type accessAsk struct {
	show       string // "", everyone, hidden or list
	viewers    []accessSubject
	editorsSet bool
	editors    []accessSubject
}

const (
	showKeep     = ""
	showEveryone = "everyone"
	showHidden   = "hidden"
	showList     = "list"
)

// accessPeople is who the names in a block can mean, loaded once per call.
type accessPeople struct {
	byName map[string][]campaigns.CampaignMember
	names  map[string]string // user id to display name
	chosen []string          // names that can be picked, for the refusal
}

func (k aiPageAccessKind) people(ctx context.Context, campaignID string) (*accessPeople, error) {
	list, err := k.members.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewBadRequest("could not read the campaign's members")
	}
	p := &accessPeople{byName: map[string][]campaigns.CampaignMember{}, names: map[string]string{}}
	for _, m := range list {
		if strings.TrimSpace(m.DisplayName) == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(m.DisplayName))
		p.byName[key] = append(p.byName[key], m)
		p.names[m.UserID] = m.DisplayName
		if m.Role < campaigns.RoleOwner {
			p.chosen = append(p.chosen, m.DisplayName)
		}
	}
	sort.Strings(p.chosen)
	return p, nil
}

// pick resolves one list item: a role word, else exactly one member.
func (p *accessPeople) pick(item, key string, allowPlayers bool) (accessSubject, error) {
	word := strings.ToLower(strings.TrimSpace(item))
	switch {
	case word == "scribes":
		return accessSubject{entities.SubjectRole, accessScribesLevel, "scribes"}, nil
	case word == "players" && allowPlayers:
		return accessSubject{entities.SubjectRole, accessPlayersLevel, "players"}, nil
	}
	choose := "no one can be chosen yet"
	if len(p.chosen) > 0 {
		choose = "members who can be chosen: " + strings.Join(p.chosen, ", ")
	}
	hits := p.byName[word]
	switch len(hits) {
	case 0:
		return accessSubject{}, aiplug.BadRequestf("`%s` names %q, who is nobody in this campaign (%s)", key, item, choose)
	case 1:
		if hits[0].Role >= campaigns.RoleOwner {
			return accessSubject{}, aiplug.BadRequestf("%s is the campaign owner and already sees and edits every page", hits[0].DisplayName)
		}
		return accessSubject{entities.SubjectUser, hits[0].UserID, hits[0].DisplayName}, nil
	}
	return accessSubject{}, aiplug.BadRequestf("`%s` names %q, which more than one member answers to (%s)", key, item, choose)
}

// items reads a key as trimmed words; isList says it was written as a list,
// so a member who happens to be called Everyone is chosen with a list.
func accessItems(r aiplug.Record, key string) (items []string, isList bool) {
	_, isList = r.Fields[key].([]any)
	for _, it := range r.List(key) {
		if s := strings.TrimSpace(fmt.Sprint(it)); s != "" {
			items = append(items, s)
		}
	}
	return items, isList
}

func (k aiPageAccessKind) parse(ctx context.Context, campaignID string, r aiplug.Record, p *accessPeople) (accessAsk, error) {
	var ask accessAsk
	if !r.Has("shown_to") && !r.Has("editors") {
		return ask, apperror.NewBadRequest("say what to change: `shown_to`, `editors`, or both")
	}
	if r.Has("shown_to") {
		items, isList := accessItems(r, "shown_to")
		if len(items) == 0 {
			return ask, apperror.NewBadRequest("`shown_to` needs `everyone`, `hidden`, `none` or at least one member's name")
		}
		word := ""
		if len(items) == 1 && !isList {
			word = strings.ToLower(items[0])
		}
		switch word {
		case "everyone", "none":
			ask.show = showEveryone
		case "hidden", "directors", "gm", "gm only":
			ask.show = showHidden
		default:
			ask.show = showList
			seen := map[string]bool{}
			for _, it := range items {
				s, err := p.pick(it, "shown_to", true)
				if err != nil {
					return ask, err
				}
				if !seen[string(s.typ)+s.id] {
					seen[string(s.typ)+s.id] = true
					ask.viewers = append(ask.viewers, s)
				}
			}
		}
	}
	if r.Has("editors") {
		ask.editorsSet = true
		items, isList := accessItems(r, "editors")
		if len(items) == 0 {
			return ask, apperror.NewBadRequest("`editors` needs `none` or at least one member's name or `scribes`")
		}
		if len(items) == 1 && !isList && strings.EqualFold(items[0], "none") {
			return ask, nil
		}
		seen := map[string]bool{}
		for _, it := range items {
			s, err := p.pick(it, "editors", false)
			if err != nil {
				return ask, err
			}
			if !seen[string(s.typ)+s.id] {
				seen[string(s.typ)+s.id] = true
				ask.editors = append(ask.editors, s)
			}
		}
	}
	return ask, nil
}

// accessCurrent is what the page has now.
type accessCurrent struct {
	Custom  bool
	Private bool
	Grants  []entities.EntityPermission
}

func currentAccess(e *entities.Entity, grants []entities.EntityPermission) accessCurrent {
	return accessCurrent{Custom: e.Visibility == entities.VisibilityCustom, Private: e.IsPrivate, Grants: grants}
}

// accessOutcome is the settings to write and the notes for the review.
type accessOutcome struct {
	Input    entities.SetPermissionsInput
	NoOp     bool
	Warnings []string
}

// resolveAccess merges the ask into what the page has. Keys left out keep
// their grants; the result is the whole set the service replaces.
func resolveAccess(cur accessCurrent, ask accessAsk) (accessOutcome, error) {
	var view, edit, group []entities.PermissionGrant
	if cur.Custom {
		for _, g := range cur.Grants {
			grant := entities.PermissionGrant{SubjectType: g.SubjectType, SubjectID: g.SubjectID, Permission: g.Permission}
			switch {
			case g.SubjectType == entities.SubjectGroup:
				group = append(group, grant)
			case g.SubjectType != entities.SubjectRole && g.SubjectType != entities.SubjectUser:
				// A subject the service refuses to write back.
			case g.Permission == entities.PermEdit:
				edit = append(edit, grant)
			default:
				view = append(view, grant)
			}
		}
	}
	grantOf := func(s accessSubject, p entities.Permission) entities.PermissionGrant {
		return entities.PermissionGrant{SubjectType: s.typ, SubjectID: s.id, Permission: p}
	}
	if ask.show == showList {
		view = nil
		for _, s := range ask.viewers {
			view = append(view, grantOf(s, entities.PermView))
		}
	}
	if ask.editorsSet {
		edit = nil
		for _, s := range ask.editors {
			edit = append(edit, grantOf(s, entities.PermEdit))
		}
	}

	var out accessOutcome
	standard := func(private bool) {
		out.Input = entities.SetPermissionsInput{Visibility: entities.VisibilityDefault, IsPrivate: private}
		if len(group) > 0 {
			out.Warnings = append(out.Warnings, "sharing by group set in the page editor is removed when a page goes back to standard sharing")
		}
	}
	custom := func() {
		// An editor can see the page, so a view grant for the same subject
		// says nothing more.
		editing := map[string]bool{}
		for _, g := range edit {
			editing[string(g.SubjectType)+g.SubjectID] = true
		}
		var all []entities.PermissionGrant
		for _, g := range view {
			if !editing[string(g.SubjectType)+g.SubjectID] {
				all = append(all, g)
			}
		}
		all = append(all, edit...)
		all = append(all, group...)
		out.Input = entities.SetPermissionsInput{Visibility: entities.VisibilityCustom, Permissions: all}
	}

	switch ask.show {
	case showHidden:
		if len(edit) > 0 {
			return out, apperror.NewBadRequest("a page cannot be `hidden` and have editors, since an editor can see it: name them in `shown_to`, or set `editors: none`")
		}
		standard(true)
	case showEveryone:
		if len(edit) == 0 {
			standard(false)
			break
		}
		view = []entities.PermissionGrant{{SubjectType: entities.SubjectRole, SubjectID: accessPlayersLevel, Permission: entities.PermView}}
		custom()
	case showList:
		custom()
	default:
		switch {
		case cur.Custom:
			custom()
		case len(edit) == 0:
			out.NoOp = true
			out.Warnings = append(out.Warnings, "this page has standard sharing and no editor list, so there is nothing to clear")
		case cur.Private:
			return out, apperror.NewBadRequest("this page is hidden, and an editor can see it: say who it is shown to with `shown_to` as well")
		default:
			view = []entities.PermissionGrant{{SubjectType: entities.SubjectRole, SubjectID: accessPlayersLevel, Permission: entities.PermView}}
			custom()
		}
	}
	return out, nil
}

// accessLabel is how a grant's subject reads in a summary.
func accessLabel(g entities.PermissionGrant, p *accessPeople) string {
	switch g.SubjectType {
	case entities.SubjectUser:
		if n := p.names[g.SubjectID]; n != "" {
			return n
		}
		return "a former member"
	case entities.SubjectGroup:
		return "a group"
	}
	switch g.SubjectID {
	case accessPlayersLevel:
		return "everyone"
	case accessScribesLevel:
		return "scribes"
	}
	n, _ := strconv.Atoi(g.SubjectID)
	return fmt.Sprintf("members of role %d and above", n)
}

func joinWords(w []string) string {
	switch len(w) {
	case 0:
		return ""
	case 1:
		return w[0]
	}
	return strings.Join(w[:len(w)-1], ", ") + " and " + w[len(w)-1]
}

// accessSummary is the one plain line of the result, like "Shown to Pat and
// Sam; scribes can edit".
func accessSummary(in entities.SetPermissionsInput, p *accessPeople) string {
	if in.Visibility == entities.VisibilityDefault {
		if in.IsPrivate {
			return "Hidden: only the Directors see it"
		}
		return "Shown to everyone, with standard editing"
	}
	var shown, edits []string
	for _, g := range in.Permissions {
		if g.Permission == entities.PermEdit {
			edits = append(edits, accessLabel(g, p))
		} else {
			shown = append(shown, accessLabel(g, p))
		}
	}
	// Editors see the page too; name them as viewers only when they are not
	// already counted as seeing it through everyone.
	everyone := false
	for _, s := range shown {
		if s == "everyone" {
			everyone = true
		}
	}
	if !everyone {
		shown = append(shown, edits...)
	}
	line := "Shown to only the Directors"
	if everyone {
		line = "Shown to everyone"
	} else if len(shown) > 0 {
		line = "Shown to " + joinWords(shown)
	}
	switch {
	case len(edits) == 1 && edits[0] == "scribes":
		line += "; scribes can edit"
	case len(edits) == 1:
		line += "; " + edits[0] + " can edit"
	case len(edits) > 1:
		line += "; " + joinWords(edits) + " can edit"
	default:
		line += "; only the Directors can edit"
	}
	return line
}

// page finds the named page in this campaign.
func (k aiPageAccessKind) page(ctx context.Context, campaignID, name string) *entities.Entity {
	e, err := k.pages.GetByNameSlug(ctx, campaignID, entities.Slugify(name))
	if err != nil || e == nil || e.CampaignID != campaignID {
		return nil
	}
	return e
}

// check is the rules both Plan and Apply hold the row to; it returns what to
// write. The page's state is read fresh each time, so Apply never trusts the
// review's.
func (k aiPageAccessKind) check(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (accessOutcome, *accessPeople, *entities.Entity, error) {
	if !a.CanAuthorDmOnly() {
		return accessOutcome{}, nil, nil, apperror.NewBadRequest("only the campaign owner or a co-DM may change who a page is shown to")
	}
	if r.Action == aiplug.ActionDelete {
		return accessOutcome{}, nil, nil, apperror.NewBadRequest("page access is not deleted; set `shown_to: none` and `editors: none` to return a page to standard sharing")
	}
	if r.Name == "" {
		return accessOutcome{}, nil, nil, apperror.NewBadRequest("page access needs `name`: the page's name")
	}
	people, err := k.people(ctx, campaignID)
	if err != nil {
		return accessOutcome{}, nil, nil, err
	}
	ask, err := k.parse(ctx, campaignID, r, people)
	if err != nil {
		return accessOutcome{}, nil, nil, err
	}
	page := k.page(ctx, campaignID, r.Name)
	cur := accessCurrent{}
	if page != nil {
		grants, err := k.pages.GetEntityPermissions(ctx, page.ID)
		if err != nil {
			return accessOutcome{}, nil, nil, apperror.NewBadRequest("could not read who " + page.Name + " is shown to")
		}
		cur = currentAccess(page, grants)
	} else if !r.Made[entities.Slugify(r.Name)] {
		return accessOutcome{}, nil, nil, aiplug.BadRequestf("there is no page named %q", r.Name)
	}
	out, err := resolveAccess(cur, ask)
	return out, people, page, err
}

func (k aiPageAccessKind) Plan(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) aiplug.Plan {
	out, people, _, err := k.check(ctx, campaignID, a, r)
	if err != nil {
		return aiplug.Plan{Error: aiplug.PlanError(err)}
	}
	if out.NoOp {
		return aiplug.Plan{Summary: "No change to " + r.Name, Warnings: out.Warnings}
	}
	return aiplug.Plan{Summary: accessSummary(out.Input, people), Warnings: out.Warnings}
}

func (k aiPageAccessKind) Apply(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) error {
	out, _, page, err := k.check(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	if out.NoOp {
		return nil
	}
	if page == nil {
		return aiplug.BadRequestf("there is no page named %q", r.Name)
	}
	return k.pages.SetEntityPermissions(ctx, page.ID, out.Input)
}

// Export lists the pages with their own sharing or editors, so an AI can
// change them by name. Pages on standard sharing are the page export's.
func (k aiPageAccessKind) Export(ctx context.Context, campaignID string, a aiplug.Actor) (string, error) {
	if !a.CanAuthorDmOnly() {
		return "", nil
	}
	people, err := k.people(ctx, campaignID)
	if err != nil {
		return "", err
	}
	// The owner's role sees every page; a co-DM's visibility role is the same.
	role := a.Role
	if role < permissions.RoleOwner {
		role = permissions.RoleOwner
	}
	var b strings.Builder
	for page := 1; ; page++ {
		list, total, err := k.pages.List(ctx, campaignID, 0, role, a.UserID, entities.ListOptions{Page: page, PerPage: 100})
		if err != nil {
			return "", err
		}
		for _, e := range list {
			if e.Visibility != entities.VisibilityCustom {
				continue
			}
			grants, err := k.pages.GetEntityPermissions(ctx, e.ID)
			if err != nil {
				return "", err
			}
			b.WriteString(accessBlock(e.Name, grants, people))
		}
		if len(list) == 0 || page*100 >= total {
			break
		}
	}
	return b.String(), nil
}

// accessBlock writes one page's grants as a block the kind reads back.
func accessBlock(name string, grants []entities.EntityPermission, p *accessPeople) string {
	var shown, edits []string
	for _, g := range grants {
		if g.SubjectType == entities.SubjectGroup {
			continue
		}
		pg := entities.PermissionGrant{SubjectType: g.SubjectType, SubjectID: g.SubjectID}
		if g.SubjectType == entities.SubjectUser && p.names[g.SubjectID] == "" {
			continue
		}
		label := accessLabel(pg, p)
		if g.SubjectType == entities.SubjectRole && g.SubjectID == accessPlayersLevel {
			label = "players"
		}
		if g.SubjectType == entities.SubjectRole && g.SubjectID != accessPlayersLevel && g.SubjectID != accessScribesLevel {
			continue
		}
		if g.Permission == entities.PermEdit {
			if g.SubjectType == entities.SubjectRole && g.SubjectID == accessPlayersLevel {
				continue // `editors` cannot name players
			}
			edits = append(edits, label)
		} else {
			shown = append(shown, label)
		}
	}
	quoteAll := func(w []string) string {
		q := make([]string, len(w))
		for i, s := range w {
			q[i] = aiplug.Quote(s)
		}
		return "[" + strings.Join(q, ", ") + "]"
	}
	var b strings.Builder
	b.WriteString("---\nkind: page-access\naction: update\nname: " + aiplug.Quote(name) + "\n")
	switch {
	case len(shown) > 0:
		b.WriteString("shown_to: " + quoteAll(shown) + "\n")
	case len(edits) == 0:
		b.WriteString("shown_to: hidden\n")
	}
	if len(edits) > 0 {
		b.WriteString("editors: " + quoteAll(edits) + "\n")
	}
	b.WriteString("---\n\n")
	return b.String()
}
