package records

import (
	"context"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// The words `new_pages:` takes.
const (
	newPagesHidden  = "hidden"
	newPagesVisible = "visible"
	newPagesDefault = "default"
)

// NewPagesAPI is a category's "new pages start hidden from players" choice,
// as the category's settings in the Customizer set it.
type NewPagesAPI interface {
	// IsOwner reports whether userID owns the campaign; the category settings
	// route is owner-only.
	IsOwner(ctx context.Context, campaignID, userID string) (bool, error)
	Categories(ctx context.Context, campaignID string) ([]entities.EntityType, error)
	// SetNewPagesHidden stores the choice; nil puts back the built-in default.
	SetNewPagesHidden(ctx context.Context, campaignID string, typeID int, hidden *bool) error
}

// CategoryNewPagesKind lets an AI change whether new pages in a category
// start hidden from players. It changes no existing page.
type CategoryNewPagesKind struct {
	Svc NewPagesAPI
}

func (CategoryNewPagesKind) Name() string  { return "category-new-pages" }
func (CategoryNewPagesKind) Label() string { return "Category new pages" }
func (CategoryNewPagesKind) Brief() string {
	return "set whether new pages in a category start hidden from players (owner only)"
}
func (CategoryNewPagesKind) Doc() string {
	return "Whether a new page in a category starts hidden from players or shown to them, the same choice as New pages in the category's settings. " +
		"Keys: `category`, the category's name, plural name or slug; `new_pages`, one of `hidden`, `visible` or `default` (the built-in choice, which is hidden). " +
		"Pages that already exist keep their visibility, and whoever makes a page can still choose for that page. Only the campaign's owner can change it. The export below says where each category stands.\n\n" +
		"```\n---\nkind: category-new-pages\ncategory: Monsters\nnew_pages: hidden\n---\n```"
}

// Title names the review row after its category.
func (CategoryNewPagesKind) Title(r Record) string {
	if c := strings.TrimSpace(r.Str("category")); c != "" {
		return c
	}
	return "Category new pages"
}

func (k CategoryNewPagesKind) isOwner(ctx context.Context, campaignID string, a Actor) (bool, error) {
	if !a.CanAuthorDmOnly() || a.UserID == "" {
		return false, nil
	}
	return k.Svc.IsOwner(ctx, campaignID, a.UserID)
}

func (k CategoryNewPagesKind) resolve(ctx context.Context, campaignID string, r Record) (entities.EntityType, string, error) {
	name := strings.TrimSpace(r.Str("category"))
	if name == "" {
		name = strings.TrimSpace(r.Name)
	}
	if name == "" {
		return entities.EntityType{}, "", badRequestf("name the category in `category:`")
	}
	want := strings.ToLower(strings.TrimSpace(r.Str("new_pages")))
	if want != newPagesHidden && want != newPagesVisible && want != newPagesDefault {
		return entities.EntityType{}, "", badRequestf("`new_pages:` is `hidden`, `visible` or `default`")
	}
	all, err := k.Svc.Categories(ctx, campaignID)
	if err != nil {
		return entities.EntityType{}, "", err
	}
	var found []entities.EntityType
	for _, t := range all {
		if sameName(t.Name, name) || sameName(t.NamePlural, name) || sameName(t.Slug, name) {
			found = append(found, t)
		}
	}
	switch len(found) {
	case 0:
		return entities.EntityType{}, "", badRequestf("this campaign has no category called %s", quote(name))
	case 1:
		return found[0], want, nil
	}
	// A slug is unique, so naming it settles two categories that share a name.
	for _, t := range found {
		if sameName(t.Slug, name) {
			return t, want, nil
		}
	}
	return entities.EntityType{}, "", badRequestf("more than one category is called %s; name the one wanted by its slug", quote(name))
}

func categoryNewPagesWord(t entities.EntityType) string {
	if t.NewPagesHidden() {
		return newPagesHidden
	}
	return newPagesVisible
}

func (k CategoryNewPagesKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	if r.Action == ActionCreate || r.Action == ActionDelete {
		return Plan{Error: "this changes a category's setting with `action: update`; categories are made and deleted elsewhere"}
	}
	if owner, err := k.isOwner(ctx, campaignID, a); err != nil {
		return Plan{Error: planError(err)}
	} else if !owner {
		return Plan{Error: "only the campaign's owner can change how new pages start"}
	}
	t, want, err := k.resolve(ctx, campaignID, r)
	if err != nil {
		return Plan{Error: planError(err)}
	}
	name := categoryMenuLabel(t)
	switch want {
	case newPagesDefault:
		if t.NewPagesHiddenSetting == nil {
			return Plan{Error: "new pages in " + name + " already follow the built-in choice"}
		}
		return Plan{Summary: "New pages in " + name + " go back to the built-in choice: hidden until the Director shows them"}
	case newPagesHidden:
		if t.NewPagesHidden() {
			return Plan{Error: "new pages in " + name + " already start hidden"}
		}
		return Plan{Summary: "New pages in " + name + " start hidden from players until the Director shows them"}
	}
	if !t.NewPagesHidden() {
		return Plan{Error: "new pages in " + name + " already start visible to players"}
	}
	return Plan{Summary: "New pages in " + name + " start visible to players"}
}

func (k CategoryNewPagesKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	if p := k.Plan(ctx, campaignID, a, r); p.Error != "" {
		return apperror.NewBadRequest(p.Error)
	}
	t, want, err := k.resolve(ctx, campaignID, r)
	if err != nil {
		return err
	}
	var v *bool
	if want != newPagesDefault {
		b := want == newPagesHidden
		v = &b
	}
	return k.Svc.SetNewPagesHidden(ctx, campaignID, t.ID, v)
}

func categoryMenuLabel(t entities.EntityType) string {
	if t.NamePlural != "" {
		return t.NamePlural
	}
	return t.Name
}

// Export says where each category stands, for the owner only.
func (k CategoryNewPagesKind) Export(ctx context.Context, campaignID string, a Actor) (string, error) {
	if owner, err := k.isOwner(ctx, campaignID, a); err != nil || !owner {
		return "", err
	}
	all, err := k.Svc.Categories(ctx, campaignID)
	if err != nil || len(all) == 0 {
		return "", err
	}
	var b strings.Builder
	for _, t := range all {
		b.WriteString("---\nkind: category-new-pages\ncategory: " + quote(categoryMenuLabel(t)) + "\nnew_pages: " + categoryNewPagesWord(t) + "\n---\n\n")
	}
	return b.String(), nil
}

// CampaignDefaultAPI is the campaign's default for new pages, as the
// campaign's settings set it.
type CampaignDefaultAPI interface {
	GetMember(ctx context.Context, campaignID, userID string) (*campaigns.CampaignMember, error)
	GetByID(ctx context.Context, id string) (*campaigns.Campaign, error)
	UpdateDefaultVisibility(ctx context.Context, campaignID, visibility string) error
}

// CampaignDefaultKind lets an AI change whether new pages start hidden from
// players across the campaign. A category's own choice still wins.
type CampaignDefaultKind struct {
	Svc CampaignDefaultAPI
}

func (CampaignDefaultKind) Name() string  { return "campaign-default" }
func (CampaignDefaultKind) Label() string { return "Campaign default" }
func (CampaignDefaultKind) Brief() string {
	return "set whether new pages start hidden from players across the campaign (owner only)"
}
func (CampaignDefaultKind) Doc() string {
	return "Whether a new page starts hidden from players or shown to them, campaign-wide: the same choice as New pages on the campaign's settings. " +
		"Key: `new_pages`, `hidden` or `visible`. It applies to pages made without a category's own choice, such as ones the Foundry sync or an import makes; a category's own choice (see `category-new-pages`) wins in the new page form, and whoever makes a page can still choose for that page. Pages that already exist are not touched. " +
		"Only the campaign's owner can change it. The export below says where it stands.\n\n" +
		"```\n---\nkind: campaign-default\nnew_pages: hidden\n---\n```"
}

func (CampaignDefaultKind) Title(Record) string { return "New pages" }

func (k CampaignDefaultKind) isOwner(ctx context.Context, campaignID string, a Actor) (bool, error) {
	if !a.CanAuthorDmOnly() || a.UserID == "" {
		return false, nil
	}
	m, err := k.Svc.GetMember(ctx, campaignID, a.UserID)
	if err != nil {
		if isNotFoundErr(err) {
			return false, nil
		}
		return false, err
	}
	return m != nil && m.Role >= campaigns.RoleOwner, nil
}

// campaignDefaultHidden reads the stored value the way the settings page
// does: the storage has one flag, so a stored "private" reads as hidden.
func campaignDefaultHidden(c *campaigns.Campaign) bool { return c.ParseSettings().DefaultsToPrivate() }

func (k CampaignDefaultKind) resolve(ctx context.Context, campaignID string, r Record) (hidden bool, camp *campaigns.Campaign, err error) {
	switch strings.ToLower(strings.TrimSpace(r.Str("new_pages"))) {
	case newPagesHidden:
		hidden = true
	case newPagesVisible:
	default:
		return false, nil, badRequestf("`new_pages:` is `hidden` or `visible`")
	}
	camp, err = k.Svc.GetByID(ctx, campaignID)
	if err != nil {
		return false, nil, err
	}
	if camp == nil {
		return false, nil, apperror.NewNotFound("campaign not found")
	}
	return hidden, camp, nil
}

func (k CampaignDefaultKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	if r.Action == ActionCreate || r.Action == ActionDelete {
		return Plan{Error: "this changes the campaign's setting with `action: update`"}
	}
	if owner, err := k.isOwner(ctx, campaignID, a); err != nil {
		return Plan{Error: planError(err)}
	} else if !owner {
		return Plan{Error: "only the campaign's owner can change how new pages start"}
	}
	hidden, camp, err := k.resolve(ctx, campaignID, r)
	if err != nil {
		return Plan{Error: planError(err)}
	}
	if hidden == campaignDefaultHidden(camp) {
		if hidden {
			return Plan{Error: "new pages already start hidden in this campaign"}
		}
		return Plan{Error: "new pages already start visible in this campaign"}
	}
	if hidden {
		return Plan{Summary: "New pages start hidden from players until the Director shows them"}
	}
	return Plan{Summary: "New pages start visible to players", Warnings: []string{"a page made without a category's own choice, such as by the Foundry sync, is then seen by players at once"}}
}

func (k CampaignDefaultKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	if p := k.Plan(ctx, campaignID, a, r); p.Error != "" {
		return apperror.NewBadRequest(p.Error)
	}
	hidden, _, err := k.resolve(ctx, campaignID, r)
	if err != nil {
		return err
	}
	v := ""
	if hidden {
		v = campaigns.DefaultVisibilityDMOnly
	}
	return k.Svc.UpdateDefaultVisibility(ctx, campaignID, v)
}

func (k CampaignDefaultKind) Export(ctx context.Context, campaignID string, a Actor) (string, error) {
	if owner, err := k.isOwner(ctx, campaignID, a); err != nil || !owner {
		return "", err
	}
	camp, err := k.Svc.GetByID(ctx, campaignID)
	if err != nil || camp == nil {
		return "", err
	}
	word := newPagesVisible
	if campaignDefaultHidden(camp) {
		word = newPagesHidden
	}
	return "---\nkind: campaign-default\nnew_pages: " + word + "\n---\n", nil
}
