// committer.go is the entity-creation orchestrator. It takes the
// parser+classifier output plus the per-row operator decisions from
// the review screen, then creates entity types (for new categories)
// and entities (for each included row).
//
// Per-row autonomy: row N failure does NOT abort N+1..M. Each row's
// outcome lives independently on RowOutcome; the operator sees the
// per-row result in the import_result templ.
//
// SEC-6: every entity body is routed through MarkdownToHTML
// (markdown_html.go) → htmlconv.Convert before being handed to the
// entity service. The AST structural pin in committer_sanitize_test.go
// fails if a future refactor adds a code path that calls
// EntityCreator.UpdateEntry / Create / Update without that funnel.

package importer

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/editordoc"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer/htmlconv"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// _ = fmt.Errorf is referenced explicitly to keep the fmt import
// after future-refactor pruning; the Commit method uses fmt for its
// load-error wrap.
var _ = fmt.Errorf

// EntityCreator is the narrow contract the Committer needs. The
// concrete entities.EntityService implements every method.
type EntityCreator interface {
	CreateEntityType(ctx context.Context, campaignID string, input entities.CreateEntityTypeInput) (*entities.EntityType, error)
	Create(ctx context.Context, campaignID, userID string, input entities.CreateEntityInput) (*entities.Entity, error)
	Update(ctx context.Context, entityID string, input entities.UpdateEntityInput) (*entities.Entity, error)
	UpdateEntry(ctx context.Context, entityID, entryJSON, entryHTML string) error
	Delete(ctx context.Context, entityID string) error
	GetBySlug(ctx context.Context, campaignID, slug string) (*entities.Entity, error)
	GetEntityTypeBySlug(ctx context.Context, campaignID, slug string) (*entities.EntityType, error)
	GetEntityTypes(ctx context.Context, campaignID string) ([]entities.EntityType, error)
	// MergeFields changes only the named sheet fields; a nil value clears one.
	MergeFields(ctx context.Context, entityID string, patch map[string]any) error
	// CheckEntityAccess lets @[Name] links skip pages the viewer cannot see.
	CheckEntityAccess(ctx context.Context, entityID string, role int, userID string) (*entities.EffectivePermission, error)
}

// Committer is the orchestrator. Constructed per request in the
// handler from the campaigns-wired EntityCreator (entities.EntityService).
type Committer struct {
	creator EntityCreator
	// eras writes `era:` blocks; nil refuses them with a plain reason.
	eras EraWriter
	// tags sets a page's `tags:`; nil saves the page without them and says so.
	tags TagWriter
	// folders files pages into sidebar folders; nil refuses `folder:` rows.
	folders FolderAccess
	// layouts sets the layout a page wears; nil refuses `layout:` rows.
	layouts LayoutAccess
}

// SetEraWriter wires pages by era. Optional.
func (c *Committer) SetEraWriter(w EraWriter) { c.eras = w }

// NewCommitter constructs a Committer.
func NewCommitter(c EntityCreator) *Committer {
	return &Committer{creator: c}
}

// RowDecision is the operator's per-row form submission from the
// review screen. One entry per ParsedPage, indexed parallel to
// the original Pages slice.
type RowDecision struct {
	// Include is the row's checkbox state. False → skip.
	Include bool

	// Name is the (possibly edited) entity name. Defaults to
	// ParsedPage.Name when the operator didn't edit the input.
	Name string

	// CategorySpec is the entity-type selection. Either an existing
	// entity-type slug ("character", "location", ...) OR the
	// "new:<proposed_slug>" sentinel produced by the review templ
	// when the operator chose Create-new for a previously-unknown
	// category.
	CategorySpec string

	// Subcategory mirrors ParsedPage.FrontMatter.Subcategory; the
	// review form doesn't currently let the operator edit it so the
	// committer pulls it from the parsed FM. Reserved for future
	// per-row editing.
	Subcategory string

	// Visibility is the row's own choice: "private" | "dm_only" | "public",
	// or "" for none. It maps to IsPrivate at commit
	// time (private / dm_only → private; public → public) and to
	// NOTHING ELSE — Entity.Visibility is a separate default/custom
	// MODE switch this plugin never touches, so dm_only and private are
	// indistinguishable once committed. On a CREATE, "" defers to
	// DefaultVisibility and then CommitInput.CampaignDefaultPrivate (issue
	// #729). On an UPDATE "" leaves the page as it is; the review screen
	// preselects the block's `visibility:` line, so a value here is one the
	// block or the owner stated.
	Visibility string

	// DefaultVisibility is the review screen's default for new pages. It
	// never reaches a page that already exists.
	DefaultVisibility string

	// ConflictMode is "skip" | "rename" | "update". Honored only when
	// the action is "create" (or empty) AND the corresponding entity
	// slug exists in the campaign. Ignored for action=update /
	// action=delete (those actions encode operator intent directly).
	ConflictMode string

	// Action is the operator-confirmed action verb for this row,
	// normally inherited from the AI's front-matter `action:` field
	// but operator-overridable in the review screen. Empty defaults
	// to "create". Values: "create" | "update" | "delete".
	Action string

	// DeleteConfirmed is the per-row confirmation flag for
	// Action=delete rows. The review screen gates Submit on this
	// being true for every Delete row; the committer treats a Delete
	// row without it as StatusFailed (belt-and-suspenders against a
	// client-side bypass of the gate).
	DeleteConfirmed bool

	// ReplaceGMOnlyConfirmed is the per-row "Replace the text anyway" tick.
	// An update over a page that has GM-only parts is skipped without it;
	// commitUpdate re-checks it so a client that never rendered the tick
	// cannot apply the replace.
	ReplaceGMOnlyConfirmed bool

	// SheetFormula is the review screen's JSON of numbers taken from the
	// game system's formulas. Keys the AI wrote were laid over its fields
	// already; here the committer adds the ones the category declares as
	// formula figures, once it knows the category.
	SheetFormula string
}

// CommitInput bundles the per-request commit payload.
type CommitInput struct {
	OwnerID   string
	Pages     []ParsedPage
	Decisions []RowDecision

	// CampaignDefaultPrivate is the campaign's
	// CampaignSettings.DefaultsToPrivate() value, resolved by the
	// handler before calling Commit. A create row with no per-row/bulk
	// visibility override (RowDecision.Visibility == "") follows this,
	// matching every other entity-creation path
	// (CampaignSettings.ResolveNewEntityPrivacy) instead of the
	// importer's own hardcoded choice (#729).
	CampaignDefaultPrivate bool

	// Viewer is who the page links are resolved for: a name never becomes
	// a link to a page this viewer cannot see.
	Viewer Viewer

	// RollTables is what a page's {roll{Name}} line can name (see
	// PageLinks.SetRollTables); nil leaves every such line as text.
	RollTables map[string]string
}

// RowOutcome is the per-row commit outcome. The result summary
// templ iterates these.
type RowOutcome struct {
	Index    int
	Name     string
	Status   RowStatus
	EntityID string // populated when an entity was created or updated
	Slug     string // resolved final slug (after rename suffix if applied)
	Reason   string // human-readable reason for skip/failed; empty otherwise
	// Before is what Undo needs to take this row back; nil when the row
	// changed nothing that can be put back.
	Before *PageBefore
	// Kept is the same for a record row.
	Kept *KeptRecord
}

// RowStatus enumerates the per-row commit outcomes.
type RowStatus string

const (
	StatusCreated RowStatus = "created"
	StatusRenamed RowStatus = "renamed"
	StatusUpdated RowStatus = "updated"
	StatusDeleted RowStatus = "deleted"
	StatusSkipped RowStatus = "skipped"
	StatusFailed  RowStatus = "failed"
)

// CommitResult is the aggregate returned to the handler. Audit-log
// payload keys mirror these field names verbatim.
type CommitResult struct {
	Rows                 []RowOutcome
	Created              int
	Renamed              int
	Updated              int
	Deleted              int
	Skipped              int
	Failed               int
	NewCategoriesCreated []string // slugs successfully created this batch
	NewCategoriesFailed  []string // slugs that failed to create
}

// Commit runs the orchestration in two phases: (1) create each unique
// "new:<slug>" entity type once, building a slug → ID map (a failed
// category creation marks all rows referencing it as Failed); (2) for
// each included row, sanitize the body via MarkdownToHTML (see the
// SEC-6 funnel pin in committer_sanitize_test.go), convert to
// ProseMirror JSON, then Create/Update via the entity service.
//
// Per-row autonomy: one row's error doesn't abort the rest. The
// returned error is reserved for fatal infrastructure failures;
// per-row failures surface via Status=StatusFailed + Reason.
func (c *Committer) Commit(ctx context.Context, campaignID string, in CommitInput) (CommitResult, error) {
	result := CommitResult{Rows: make([]RowOutcome, len(in.Pages))}

	// Build the existing-types index up-front so per-row work
	// doesn't N+1 the registry. Operator-facing error is friendly;
	// the underlying repo error is preserved via %w for slog.
	types, err := c.creator.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return result, fmt.Errorf("could not load campaign categories — try again in a moment: %w", err)
	}
	typesBySlug := make(map[string]*entities.EntityType, len(types))
	for i := range types {
		typesBySlug[strings.ToLower(types[i].Slug)] = &types[i]
	}

	// Phase 1: category creation.
	newTypeIDs, failedTypes := c.createNewCategories(ctx, campaignID, in.Decisions)
	result.NewCategoriesFailed = failedTypes
	for slug := range newTypeIDs {
		result.NewCategoriesCreated = append(result.NewCategoriesCreated, slug)
	}

	// Phase 2: per-row commits. made maps a page's name slug to the entity
	// this commit created or updated for it, so a later row's `parent:`
	// finds a page from the same paste even when it was saved under a
	// renamed slug.
	made := map[string]string{}
	links := NewPageLinks(ctx, c.creator, campaignID, in.Viewer)
	links.SetRollTables(in.RollTables)
	pasteSlugs := pasteSlugsOf(in)
	var relink []relinkRow
	for i, page := range in.Pages {
		dec := RowDecision{}
		if i < len(in.Decisions) {
			dec = in.Decisions[i]
		}
		result.Rows[i] = c.commitRow(ctx, campaignID, in.OwnerID,
			i, page, dec, typesBySlug, newTypeIDs, failedTypes, in.CampaignDefaultPrivate, made, links, in.Viewer)
		// An era block writes a version, not the page: it must not stand in
		// for the page as a parent or link target, and its body must never
		// be re-written onto the usual page by the relink pass.
		if id := result.Rows[i].EntityID; id != "" && !page.FrontMatter.IsEra() && (result.Rows[i].Status == StatusCreated ||
			result.Rows[i].Status == StatusRenamed || result.Rows[i].Status == StatusUpdated) {
			made[entities.Slugify(page.Name)] = id
			made[entities.Slugify(result.Rows[i].Name)] = id
			links.Add(id, result.Rows[i].Name, page.Name)
			if hasPendingLink(links, pasteSlugs) {
				relink = append(relink, relinkRow{idx: i, id: id, body: page.Body})
			}
		}
		links.missed = map[string]string{}
		switch result.Rows[i].Status {
		case StatusCreated:
			result.Created++
		case StatusRenamed:
			result.Renamed++
		case StatusUpdated:
			result.Updated++
		case StatusDeleted:
			result.Deleted++
		case StatusSkipped:
			result.Skipped++
		case StatusFailed:
			result.Failed++
		}
	}

	c.relinkPending(ctx, relink, links, &result)
	c.settleBefores(ctx, campaignID, &result)
	return result, nil
}

// settleBefores takes the fingerprint of every page a row kept a before for,
// after the relink pass, which rewrites a body once more: taken earlier, the
// fingerprint would never match the page Undo finds. A page written by two
// rows keeps the earliest before and the final fingerprint. A page whose
// state cannot be read loses its before, so Undo is never offered on a guess.
func (c *Committer) settleBefores(ctx context.Context, campaignID string, result *CommitResult) {
	seen := map[string]bool{}
	for i := range result.Rows {
		b := result.Rows[i].Before
		if b == nil {
			continue
		}
		if seen[b.EntityID] {
			result.Rows[i].Before = nil
			continue
		}
		seen[b.EntityID] = true
		if b.Action == ActionDelete {
			continue
		}
		e, _ := c.creator.GetBySlug(ctx, campaignID, result.Rows[i].Slug)
		if e == nil || e.ID != b.EntityID {
			result.Rows[i].Before = nil
			continue
		}
		b.AfterHash = PageFingerprint(e)
	}
}

// pasteSlugsOf is the set of pages this commit will save, by name slug.
func pasteSlugsOf(in CommitInput) map[string]bool {
	out := map[string]bool{}
	for i, p := range in.Pages {
		if i >= len(in.Decisions) || !in.Decisions[i].Include || in.Decisions[i].Action == ActionDelete || p.FrontMatter.IsEra() {
			continue
		}
		out[entities.Slugify(p.Name)] = true
		out[entities.Slugify(in.Decisions[i].Name)] = true
	}
	delete(out, "")
	return out
}

// hasPendingLink reports whether the row just saved named a page that is
// still to come in this paste, so its first write left that name as text.
func hasPendingLink(links *PageLinks, pasteSlugs map[string]bool) bool {
	for slug := range links.missed {
		if pasteSlugs[slug] {
			return true
		}
	}
	return false
}

// relinkRow is a saved page whose body named a page not yet saved.
type relinkRow struct {
	idx  int
	id   string
	body string
}

// relinkPending writes the bodies again once every page of the paste exists,
// so two new pages that link each other both get working links. The first
// write already left those names as plain text, so a failure here costs only
// the links. It goes through the same body write as any import, so backlinks
// and version history follow.
func (c *Committer) relinkPending(ctx context.Context, rows []relinkRow, links *PageLinks, result *CommitResult) {
	for _, r := range rows {
		bodyHTML, err := MarkdownToHTML(r.body, WithPageLinks(links), WithGMOnlyPassages())
		if err == nil {
			var bodyJSON string
			if bodyJSON, err = htmlconv.Convert(bodyHTML); err == nil {
				err = c.creator.UpdateEntry(ctx, r.id, bodyJSON, bodyHTML)
			}
		}
		if err != nil {
			result.Rows[r.idx].Reason = "Saved, but the links to other pages in this paste could not be added."
		}
	}
}

// createNewCategories scans the decisions for "new:<slug>" specs and
// creates each unique entity type ONCE per batch (multiple rows can
// reference the same new category). Returns:
//   - created: slug → new EntityType.ID
//   - failed: slugs whose CreateEntityType call returned an error
func (c *Committer) createNewCategories(
	ctx context.Context,
	campaignID string,
	decisions []RowDecision,
) (created map[string]int, failed []string) {
	created = make(map[string]int)
	seen := make(map[string]bool)
	for _, d := range decisions {
		// A change or removal never needs a category of its own.
		if !d.Include || d.Action == ActionUpdate || d.Action == ActionDelete {
			continue
		}
		slug, ok := parseNewCategorySpec(d.CategorySpec)
		if !ok {
			continue
		}
		if seen[slug] {
			continue
		}
		seen[slug] = true

		name, plural := categoryNames(slug)
		input := entities.CreateEntityTypeInput{
			Name:       name,
			NamePlural: plural,
			Icon:       "fa-cube",
			Color:      "#6366f1", // accent fallback; operator can recolor later
		}
		et, err := c.creator.CreateEntityType(ctx, campaignID, input)
		if err != nil {
			failed = append(failed, slug)
			continue
		}
		created[slug] = et.ID
	}
	return created, failed
}

// parseNewCategorySpec returns the slug + true when spec is
// "new:<slug>"; otherwise ("", false).
func parseNewCategorySpec(spec string) (string, bool) {
	if !strings.HasPrefix(spec, "new:") {
		return "", false
	}
	slug := strings.TrimSpace(strings.TrimPrefix(spec, "new:"))
	if slug == "" {
		return "", false
	}
	return strings.ToLower(slug), true
}

// commitRow is the per-row orchestrator. Returns a populated
// RowOutcome regardless of success/failure (per-row autonomy).
//
// LOAD-BEARING: committer_sanitize_test.go's AST pin asserts every
// function in this file calling EntityCreator.UpdateEntry / Create /
// Update also calls MarkdownToHTML first (goldmark + sanitize.HTML),
// then htmlconv.Convert to ProseMirror JSON, before handing off to
// the entity service. Any new call site must follow the same funnel
// or the pin fails.
func (c *Committer) commitRow(
	ctx context.Context,
	campaignID, ownerID string,
	idx int,
	page ParsedPage,
	dec RowDecision,
	typesBySlug map[string]*entities.EntityType,
	newTypeIDs map[string]int,
	failedNewTypes []string,
	campaignDefaultPrivate bool,
	made map[string]string,
	links *PageLinks,
	viewer Viewer,
) RowOutcome {
	out := RowOutcome{Index: idx, Name: dec.Name}
	if out.Name == "" {
		out.Name = page.Name
	}

	// Skip: not included OR parse error.
	if !dec.Include {
		out.Status = StatusSkipped
		out.Reason = "Excluded by operator"
		return out
	}
	if page.Status == StatusParseError {
		out.Status = StatusSkipped
		out.Reason = "Parse error: " + page.ParseError
		return out
	}

	// An era block writes one era's version of a page, whatever its action.
	if page.FrontMatter.IsEra() {
		return c.commitEra(ctx, campaignID, ownerID, idx, page, dec, made, links, viewer)
	}

	// Action dispatch; empty Action defaults to "create".
	switch dec.Action {
	case ActionDelete:
		return c.commitDelete(ctx, campaignID, page, dec, idx)
	case ActionUpdate:
		return c.commitUpdateExplicit(ctx, campaignID, page, dec, typesBySlug, newTypeIDs, failedNewTypes, idx, made, links)
	}
	// Fall-through: ActionCreate (or empty).

	// Resolve entity type.
	typeID, ok := resolveTypeID(dec.CategorySpec, typesBySlug, newTypeIDs)
	if !ok {
		// Did this row reference a category that we tried (and
		// failed) to create?
		if slug, isNew := parseNewCategorySpec(dec.CategorySpec); isNew {
			for _, f := range failedNewTypes {
				if f == slug {
					out.Status = StatusFailed
					out.Reason = "Couldn't create category " + strconv.Quote(slug)
					return out
				}
			}
		}
		out.Status = StatusFailed
		out.Reason = "No entity type selected (pick a category from the dropdown)"
		return out
	}

	// SEC-6 mirror — every entity-creation path funnels through
	// MarkdownToHTML first. Per-row errors are operator-friendly;
	// the underlying library error stays in slog (handler-side).
	bodyHTML, err := MarkdownToHTML(page.Body, WithPageLinks(links), WithGMOnlyPassages())
	if err != nil {
		out.Status = StatusFailed
		out.Reason = markdownFailReason(err)
		return out
	}
	bodyJSON, err := htmlconv.Convert(bodyHTML)
	if err != nil {
		out.Status = StatusFailed
		out.Reason = "Could not convert the page's body to the editor format. Try simpler markdown."
		return out
	}

	// Map visibility → IsPrivate (CreateEntityInput's only visibility flag).
	// "" (no per-row/bulk override) follows the campaign default, same as
	// every other creation path's ResolveNewEntityPrivacy merge (#729) —
	// this importer must not hardcode a choice the operator never made.
	visibility := dec.Visibility
	if visibility == "" {
		visibility = dec.DefaultVisibility
	}
	var isPrivate bool
	switch visibility {
	case "private", "dm_only":
		isPrivate = true
	case "public":
		isPrivate = false
	default:
		isPrivate = campaignDefaultPrivate
	}

	// Resolve final name + conflict outcome.
	finalName := out.Name
	var existing *entities.Entity
	if e, _ := c.creator.GetBySlug(ctx, campaignID, entities.Slugify(finalName)); e != nil {
		existing = e
	}

	if existing != nil {
		switch dec.ConflictMode {
		case "skip":
			out.Status = StatusSkipped
			out.Reason = "Skipped: name conflicts with " + strconv.Quote(existing.Name)
			return out
		case "update":
			parent, _, reason := c.resolveParent(ctx, campaignID, page, made)
			if reason != "" {
				out.Status = StatusFailed
				out.Reason = reason
				return out
			}
			// The body was converted before the page was found; the page's
			// own rollers may be kept by id only now.
			if keptRollers(existing) != nil {
				if bodyHTML, err = MarkdownToHTML(page.Body, WithPageLinks(links), WithGMOnlyPassages(), WithKeptRollers(existing)); err == nil {
					bodyJSON, err = htmlconv.Convert(bodyHTML)
				}
				if err != nil {
					out.Status = StatusFailed
					out.Reason = "Could not convert the page's body to the editor format. Try simpler markdown."
					return out
				}
			}
			return c.commitUpdate(ctx, existing, page, dec, typeID, bodyJSON, bodyHTML, parent, idx, links)
		default: // "rename" (default mode)
			finalName = c.suffixUntilFree(ctx, campaignID, finalName)
		}
	}

	// The sheet fields are checked before anything is written, against the
	// category this row creates the page in; a skip or an update into an
	// existing page never reaches here.
	fields, reason := c.sheetFields(ctx, campaignID, typeID, page, dec.SheetFormula, links)
	if reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	_, parentID, reason := c.resolveParent(ctx, campaignID, page, made)
	if reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	folder, reason := c.resolveFolder(ctx, campaignID, typeID, page, true, false)
	if reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	layoutKey, reason := c.resolveLayout(ctx, campaignID, typeID, page)
	if reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}

	// Create. Operator-facing errors stay friendly — the technical
	// detail is captured by the handler's slog before this Reason is
	// rendered.
	ent, err := c.creator.Create(ctx, campaignID, ownerID, entities.CreateEntityInput{
		Name:         finalName,
		EntityTypeID: typeID,
		TypeLabel:    dec.Subcategory,
		IsPrivate:    isPrivate,
		// Only a visibility the page or the reviewer stated is a decision;
		// without one the category's setting for new pages applies, with the
		// campaign default behind it.
		PrivacyChosen: visibility != "",
		ParentID:      parentID,
		FieldsData:    withoutCleared(fields),
	})
	if err != nil {
		out.Status = StatusFailed
		out.Reason = "Could not save this page. Try again in a moment."
		if why := refusal(err); why != "" {
			out.Reason = "Not saved: " + why + "."
		}
		if parentID != "" {
			out.Reason = parentReason(err, out.Reason)
		}
		return out
	}
	if err := c.creator.UpdateEntry(ctx, ent.ID, bodyJSON, bodyHTML); err != nil {
		out.Status = StatusFailed
		out.Reason = "Saved the page, but could not write its body. Open the page to retry from the editor."
		out.EntityID = ent.ID
		out.Slug = ent.Slug
		return out
	}
	out.EntityID = ent.ID
	out.Slug = ent.Slug
	out.Name = finalName
	if reason := c.applyFolder(ctx, campaignID, ent.ID, folder); reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	if reason := c.applyTags(ctx, campaignID, ent.ID, page.FrontMatter.Tags, false); reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	if reason := c.applyLayout(ctx, campaignID, typeID, ent, layoutKey); reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	out.Before = &PageBefore{Action: ActionCreate, EntityID: ent.ID, Name: finalName}
	if finalName != dec.Name && finalName != page.Name {
		out.Status = StatusRenamed
		out.Reason = "Original name conflicted; saved as " + strconv.Quote(finalName)
	} else {
		out.Status = StatusCreated
	}
	return out
}

// commitUpdate handles the Update conflict mode + the action=update
// path: load the existing entity by slug, run Update with the new
// metadata, then UpdateEntry with the new body. Body must already be
// sanitized by the caller — committer_sanitize_test.go's AST pin
// exempts this function on that basis.
func (c *Committer) commitUpdate(
	ctx context.Context,
	existing *entities.Entity,
	page ParsedPage,
	dec RowDecision,
	typeID int,
	bodyJSON, bodyHTML string,
	parent patch.Field[string],
	idx int,
	links *PageLinks,
) RowOutcome {
	out := RowOutcome{Index: idx, Name: existing.Name, Slug: existing.Slug, EntityID: existing.ID}
	// Taken before any write: the page's own history can fold this save into
	// the owner's last edit, so it cannot be trusted to hold the before.
	was := PageBefore{Action: ActionUpdate, EntityID: existing.ID, Name: existing.Name,
		Entry: copyString(existing.Entry), EntryHTML: copyString(existing.EntryHTML)}

	// The AI's copy of a page carries its GM-only passages back only when
	// its export wrote them, and never its pictures or diagrams, so a
	// whole-text replace could delete them or publish the AI's copy.
	// Measured here, from the entity as it is now, so both update paths and
	// a stale review screen get the same answer. Checked before any write,
	// including the settings update below.
	// An update with no text changes only what its front matter names (a
	// field, a folder, tags): writing its empty body would wipe the page.
	keepText := strings.TrimSpace(page.Body) == ""
	if gm := GMOnlyPartsAfter(existing, bodyHTML); !keepText && gm.Any() && !dec.ReplaceGMOnlyConfirmed {
		out.Status = StatusSkipped
		out.Reason = gm.SkipReason()
		return out
	}
	if existing.EntryHTML != nil {
		if kept := editordoc.KeepSecretBlock(*existing.EntryHTML, bodyHTML); kept != bodyHTML {
			if doc, err := htmlconv.Convert(kept); err == nil {
				bodyJSON, bodyHTML = doc, kept
			}
		}
	}
	// An update never changes the category, so its fields are checked
	// against the page's own, before any write.
	fields, reason := c.sheetFields(ctx, existing.CampaignID, existing.EntityTypeID, page, dec.SheetFormula, links)
	if reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}

	folder, reason := c.resolveFolder(ctx, existing.CampaignID, existing.EntityTypeID, page, false, parent.Present() && !parent.IsNull())
	if reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	layoutKey, reason := c.resolveLayout(ctx, existing.CampaignID, existing.EntityTypeID, page)
	if reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}

	// ParentID, IsPrivate, TypeLabel and FieldsData are absent unless
	// explicitly set, meaning "preserve": an update must not flatten
	// an existing page out of the hierarchy or reset its state. The
	// review row's Visibility dropdown starts on the block's
	// `visibility:` line, or on "leave as it is" without one, so a
	// dropdown left alone is not consent: the page changes only when the
	// block or the owner says so. The markdown here is pasted back from
	// an external AI tool that read campaign text a player may have
	// written; re-deciding privacy from that text is how a hidden page
	// gets published by an unrelated commit.
	var isPrivateField *bool
	switch dec.Visibility {
	case "private", "dm_only", "public":
		isPrivate := dec.Visibility != "public"
		isPrivateField = &isPrivate
	}

	// TypeLabel: absent preserves, present-but-empty CLEARS. patch.Of("") is
	// the clear, so a page whose front matter omits `subcategory:` used to
	// erase the descriptor off the entity it was updating.
	typeLabel := patch.Absent[string]()
	if dec.Subcategory != "" {
		typeLabel = patch.Of(dec.Subcategory)
	}

	// rename_to is the only way an update changes the name. A name another
	// page already has would give two pages one name, so it is refused.
	name := existing.Name
	if to := page.FrontMatter.NewName(); to != "" && to != existing.Name {
		if other, _ := c.creator.GetBySlug(ctx, existing.CampaignID, entities.Slugify(to)); other != nil && other.ID != existing.ID {
			out.Status = StatusFailed
			out.Reason = "Not renamed: another page is already called " + strconv.Quote(other.Name) + ". The page is unchanged."
			return out
		}
		name = to
	}

	updated, err := c.creator.Update(ctx, existing.ID, entities.UpdateEntityInput{
		Name:      patch.Of(name),
		TypeLabel: typeLabel,
		IsPrivate: isPrivateField,
		// The review shows the page as hidden, so it is hidden from the people
		// it was shared with as well.
		HideShared: true,
		// Absent keeps the page where it is; the service validates a
		// present parent (same campaign, no cycle).
		ParentID: parent,
		// FieldsData is ABSENT (nil), never an empty map: the service
		// replaces all fields on any non-nil map. The named fields are
		// merged below instead, so the others keep their values.
	})
	if err != nil {
		out.Status = StatusFailed
		out.Reason = parentReason(err, "Could not update the existing page's settings. The original page is unchanged.")
		return out
	}
	if !keepText {
		if err := c.creator.UpdateEntry(ctx, existing.ID, bodyJSON, bodyHTML); err != nil {
			out.Status = StatusFailed
			out.Reason = "Updated the page's settings, but could not write the new body."
			return out
		}
	}
	if len(fields) > 0 {
		if err := c.creator.MergeFields(ctx, existing.ID, fields); err != nil {
			out.Status = StatusFailed
			out.Reason = "Updated the page, but could not write its sheet fields. Open the page to set them."
			if why := refusal(err); why != "" {
				out.Reason = "Updated the page, but not its sheet fields: " + why + "."
			}
			return out
		}
	}
	if reason := c.applyFolder(ctx, existing.CampaignID, existing.ID, folder); reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	if reason := c.applyTags(ctx, existing.CampaignID, existing.ID, page.FrontMatter.Tags, true); reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	if reason := c.applyLayout(ctx, existing.CampaignID, existing.EntityTypeID, existing, layoutKey); reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	out.Status = StatusUpdated
	if name != existing.Name {
		out.Name = name
		if updated != nil {
			out.Slug = updated.Slug
		}
		out.Reason = "Renamed from " + strconv.Quote(existing.Name)
	}
	// Only the title and text are kept (what the page's history holds), so a
	// block that also changed sheet fields, tags, folder, parent, layout or
	// visibility offers no Undo rather than a half one.
	if (!keepText || name != existing.Name) && isPrivateField == nil && changesOnlyText(page) {
		out.Before = &was
	}
	return out
}

// commitUpdateExplicit handles action=update — the AI explicitly
// requested an update via front-matter. The target must exist; the
// classifier already filters ActionMismatch rows, but this re-checks
// defensively against a concurrent delete. Sanitizes via
// MarkdownToHTML before delegating to commitUpdate, satisfying the
// SEC-6 funnel pin in committer_sanitize_test.go.
func (c *Committer) commitUpdateExplicit(
	ctx context.Context,
	campaignID string,
	page ParsedPage,
	dec RowDecision,
	typesBySlug map[string]*entities.EntityType,
	newTypeIDs map[string]int,
	failedNewTypes []string,
	idx int,
	made map[string]string,
	links *PageLinks,
) RowOutcome {
	out := RowOutcome{Index: idx, Name: dec.Name}
	if out.Name == "" {
		out.Name = page.Name
	}

	// Find the target. Classifier already validated this for the
	// AI-suggested action=update path; the re-check handles the
	// (rare) case of concurrent deletion between classify + commit.
	existing, _ := c.creator.GetBySlug(ctx, campaignID, entities.Slugify(out.Name))
	if existing == nil {
		out.Status = StatusFailed
		out.Reason = "Cannot update: no existing entity named " + strconv.Quote(out.Name) + " in this campaign."
		return out
	}

	// Type resolution — operator may have changed the category on a
	// per-row override; falls back to existing type if empty.
	typeID, ok := resolveTypeID(dec.CategorySpec, typesBySlug, newTypeIDs)
	if !ok {
		if slug, isNew := parseNewCategorySpec(dec.CategorySpec); isNew {
			for _, f := range failedNewTypes {
				if f == slug {
					out.Status = StatusFailed
					out.Reason = "Couldn't create category " + strconv.Quote(slug)
					return out
				}
			}
		}
		// For action=update the operator may legitimately leave
		// CategorySpec empty (no change to type); preserve existing.
		typeID = 0
	}

	// SEC-6 funnel — sanitize body markdown BEFORE handing to
	// commitUpdate. The pin verifies this funnel exists in every
	// non-exempt function calling creator.Update / UpdateEntry.
	bodyHTML, err := MarkdownToHTML(page.Body, WithPageLinks(links), WithGMOnlyPassages(), WithKeptRollers(existing))
	if err != nil {
		out.Status = StatusFailed
		out.Reason = markdownFailReason(err)
		return out
	}
	bodyJSON, err := htmlconv.Convert(bodyHTML)
	if err != nil {
		out.Status = StatusFailed
		out.Reason = "Could not convert the page's body to the editor format. Try simpler markdown."
		return out
	}

	parent, _, reason := c.resolveParent(ctx, campaignID, page, made)
	if reason != "" {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	return c.commitUpdate(ctx, existing, page, dec, typeID, bodyJSON, bodyHTML, parent, idx, links)
}

// commitEra writes (or, for action=delete, removes) one era's version of the
// page the block names, leaving the usual page's name, type, visibility,
// parent and tags alone. The era is re-resolved here rather than trusted from
// the review. A non-empty body is converted through MarkdownToHTML and
// htmlconv like every other body, so the SEC-6 pin covers this path; an
// empty body leaves the version's text as it was.
func (c *Committer) commitEra(
	ctx context.Context,
	campaignID, ownerID string,
	idx int,
	page ParsedPage,
	dec RowDecision,
	made map[string]string,
	links *PageLinks,
	viewer Viewer,
) RowOutcome {
	out := RowOutcome{Index: idx, Name: dec.Name}
	if out.Name == "" {
		out.Name = page.Name
	}
	fail := func(reason string) RowOutcome {
		out.Status = StatusFailed
		out.Reason = reason
		return out
	}
	eraName := page.FrontMatter.EraName()
	if c.eras == nil {
		return fail(eraUnavailableReason)
	}
	eras, err := c.eras.Eras(ctx, campaignID, viewer)
	if err != nil {
		return fail(eraLookupFailReason)
	}
	era, ok := FindEra(eras, eraName)
	if !ok {
		return fail(eraNotFoundReason(eraName, eras))
	}

	// The page: one this commit saved earlier (it may sit under a renamed
	// slug), else the campaign's page of that name.
	entityID := made[entities.Slugify(out.Name)]
	if entityID == "" {
		entityID = made[entities.Slugify(page.Name)]
	}
	if entityID == "" {
		if e, _ := c.creator.GetBySlug(ctx, campaignID, entities.Slugify(out.Name)); e != nil {
			entityID = e.ID
		}
	}
	if entityID == "" {
		return fail(eraNoPageReason(eraName, out.Name))
	}
	out.EntityID = entityID
	out.Slug = entities.Slugify(out.Name)

	if dec.Action == ActionDelete {
		if !dec.DeleteConfirmed {
			return fail("Delete not confirmed — operator must check the per-row confirmation in the review screen.")
		}
		if err := c.eras.DeleteVersion(ctx, campaignID, entityID, era.ID); err != nil {
			return fail("Could not remove the " + strconv.Quote(era.Name) + " version. Try again in a moment.")
		}
		out.Status = StatusUpdated
		out.Reason = "Removed the " + era.Name + " version"
		return out
	}

	write := EraVersionWrite{KnownAs: strings.TrimSpace(page.FrontMatter.KnownAs)}
	if strings.TrimSpace(page.Body) != "" {
		bodyHTML, err := MarkdownToHTML(page.Body, WithPageLinks(links), WithGMOnlyPassages())
		if err != nil {
			return fail(markdownFailReason(err))
		}
		bodyJSON, err := htmlconv.Convert(bodyHTML)
		if err != nil {
			return fail("Could not convert the page's body to the editor format. Try simpler markdown.")
		}
		write.EntryJSON, write.EntryHTML = bodyJSON, bodyHTML
	}
	if err := c.eras.WriteVersion(ctx, campaignID, entityID, era.ID, ownerID, write); err != nil {
		return fail(eraWriteReason(err, era.Name))
	}
	out.Status = StatusUpdated
	out.Reason = "Wrote the " + era.Name + " version"
	return out
}

// eraWriteReason shows the calendar's plain refusal (a name that is too
// long) and otherwise keeps the generic wording, so no raw error reaches the
// review screen.
func eraWriteReason(err error, era string) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) && ae.Code == 400 && ae.Message != "" {
		return "Could not write the " + era + " version: " + ae.Message + "."
	}
	return "Could not write the " + era + " version. Try again in a moment."
}

// commitDelete handles action=delete: load the existing entity by
// slug, verify the DeleteConfirmed gate (belt-and-suspenders against
// a client-side bypass of the review-screen confirmation checkbox),
// and call entities.EntityService.Delete. No body sanitization is
// needed since Delete isn't in the SEC-6 pin's mutators map.
//
// Hard- vs soft-delete is delegated to the entities plugin.
func (c *Committer) commitDelete(
	ctx context.Context,
	campaignID string,
	page ParsedPage,
	dec RowDecision,
	idx int,
) RowOutcome {
	out := RowOutcome{Index: idx, Name: dec.Name}
	if out.Name == "" {
		out.Name = page.Name
	}

	if !dec.DeleteConfirmed {
		out.Status = StatusFailed
		out.Reason = "Delete not confirmed — operator must check the per-row confirmation in the review screen."
		return out
	}

	existing, _ := c.creator.GetBySlug(ctx, campaignID, entities.Slugify(out.Name))
	if existing == nil {
		out.Status = StatusFailed
		out.Reason = "Cannot delete: no existing entity named " + strconv.Quote(out.Name) + " in this campaign."
		return out
	}
	out.EntityID = existing.ID
	out.Slug = existing.Slug

	if err := c.creator.Delete(ctx, existing.ID); err != nil {
		out.Status = StatusFailed
		out.Reason = "Could not delete the page. Try again in a moment."
		return out
	}
	out.Status = StatusDeleted
	out.Before = &PageBefore{Action: ActionDelete, EntityID: existing.ID, Name: existing.Name}
	return out
}

// resolveParent turns the row's `parent:` into a patch for updates and an
// id for creates. Absent stays absent so an update never moves a page
// unasked; "none" is the explicit lift to the top level. A name is looked
// up among pages this commit already saved before the campaign, because
// the same-paste page may sit under a renamed slug. The entities service
// still owns the real checks (same campaign, no cycle) when the id is used.
func (c *Committer) resolveParent(ctx context.Context, campaignID string, page ParsedPage, made map[string]string) (patch.Field[string], string, string) {
	if page.FrontMatter.LiftsParent() {
		return patch.Null[string](), "", ""
	}
	key, ok := page.FrontMatter.ParentKey()
	if !ok {
		return patch.Absent[string](), "", ""
	}
	if key == "" || key == entities.Slugify(page.Name) {
		return patch.Absent[string](), "", "A page cannot be its own parent, and the parent needs a usable name."
	}
	if id, ok := made[key]; ok {
		return patch.Of(id), id, ""
	}
	if e, _ := c.creator.GetBySlug(ctx, campaignID, key); e != nil {
		return patch.Of(e.ID), e.ID, ""
	}
	return patch.Absent[string](), "", "The parent " + strconv.Quote(strings.TrimSpace(page.FrontMatter.Parent)) +
		" was not found or not saved, so this page was left alone. Include the parent above it, or fix the name."
}

// parentReason shows the entities service's plain refusal (circular
// parent, wrong campaign) instead of a generic failure; anything else
// keeps the fallback so no raw error reaches the review screen.
func parentReason(err error, fallback string) string {
	if why := refusal(err); why != "" {
		return "Could not set the parent: " + why + "."
	}
	return fallback
}

// refusal is the entities service's own words for turning a page down, which
// trying again won't change; "" for any other error.
func refusal(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) && ae.Code == 400 {
		return ae.Message
	}
	return ""
}

// suffixUntilFree appends "(Imported)" then "-2", "-3", ... to the
// name until a slug-free variant emerges. Mirrors entities.Clone's
// "(Copy)" pattern; bounded at 100 attempts (effectively impossible
// to hit; matches the entity service's own dedup loop cap).
func (c *Committer) suffixUntilFree(ctx context.Context, campaignID, baseName string) string {
	candidate := baseName + " (Imported)"
	for i := 0; i < 100; i++ {
		slug := entities.Slugify(candidate)
		existing, _ := c.creator.GetBySlug(ctx, campaignID, slug)
		if existing == nil {
			return candidate
		}
		candidate = baseName + " (Imported " + intToStr(i+2) + ")"
	}
	// Pathological — fall back to a guaranteed-unique suffix.
	return baseName + " (Imported " + strconv.Quote(baseName) + ")"
}

// resolveTypeID looks up the entity-type ID for a category spec.
// Handles three cases: existing slug ("character"), newly-created
// slug from the per-batch map ("new:warrior" → real ID), and
// the failed-creation case (caller's job to disambiguate via
// failedNewTypes).
func resolveTypeID(
	spec string,
	typesBySlug map[string]*entities.EntityType,
	newTypeIDs map[string]int,
) (int, bool) {
	spec = strings.TrimSpace(strings.ToLower(spec))
	if spec == "" {
		return 0, false
	}
	if newSlug, isNew := parseNewCategorySpec(spec); isNew {
		if id, ok := newTypeIDs[newSlug]; ok {
			return id, true
		}
		return 0, false
	}
	if et, ok := typesBySlug[spec]; ok {
		return et.ID, true
	}
	return 0, false
}

// cases_title is a lowercase-first-letter capitalize helper, standing
// in for the deprecated strings.Title. Input is always a lowercase
// ASCII entity-type slug, so no unicode handling is needed.
func cases_title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// categoryNames turns a new category's slug into its singular and plural
// names. AIs write the type either way ("race" or "races"), so a slug that
// already reads as a plural is not pluralized again.
func categoryNames(slug string) (name, plural string) {
	t := cases_title(slug)
	switch {
	case strings.HasSuffix(t, "ies") && len(t) > 3:
		return t[:len(t)-3] + "y", t
	case strings.HasSuffix(t, "sses"), strings.HasSuffix(t, "xes"),
		strings.HasSuffix(t, "ches"), strings.HasSuffix(t, "shes"):
		return t[:len(t)-2], t
	case strings.HasSuffix(t, "s") && !strings.HasSuffix(t, "ss") && len(t) > 1:
		return t[:len(t)-1], t
	case strings.HasSuffix(t, "y") && len(t) > 1 && !strings.ContainsRune("aeiou", rune(t[len(t)-2])):
		return t, t[:len(t)-1] + "ies"
	case strings.HasSuffix(t, "s"), strings.HasSuffix(t, "x"),
		strings.HasSuffix(t, "ch"), strings.HasSuffix(t, "sh"):
		return t, t + "es"
	}
	return t, t + "s"
}

// intToStr stringifies a small int without importing strconv from
// the inner per-row loop — the outer commitRow does.
func intToStr(n int) string {
	return strconv.Itoa(n)
}

// sheetFields checks a page's `fields:` against the sheet of the category
// with typeID. "" reason means they fit (or there are none).
func (c *Committer) sheetFields(ctx context.Context, campaignID string, typeID int, page ParsedPage, formula string, links *PageLinks) (map[string]any, string) {
	if len(page.FrontMatter.Fields) == 0 {
		return nil, ""
	}
	types, err := c.creator.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, "Could not read this category's sheet fields. Nothing was saved; try again in a moment."
	}
	for _, t := range types {
		if t.ID != typeID {
			continue
		}
		checked, problems := CheckFields(t.Fields, UseDeclaredFormula(t.Fields, page.FrontMatter.Fields, formula), climatesOf(c.creator))
		if len(problems) == 0 {
			problems = LinkFields(t.Fields, checked, links)
		}
		if len(problems) > 0 {
			return nil, "Not saved. These sheet fields don't fit the " + t.Name + " category: " + strings.Join(problems, " ")
		}
		return checked, ""
	}
	return nil, "Not saved. This page's category has no sheet fields to set."
}

// withoutCleared drops the nulls a new page has no use for: there is
// nothing to clear yet. Never nil, so a new page always gets a sheet.
func withoutCleared(fields map[string]any) map[string]any {
	out := make(map[string]any, len(fields))
	for k, v := range fields {
		if v != nil {
			out[k] = v
		}
	}
	return out
}
