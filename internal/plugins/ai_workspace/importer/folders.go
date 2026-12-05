package importer

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// FolderAccess is the part of the entities folder service that `folder:` on
// a page needs; entities.FolderService satisfies it.
type FolderAccess interface {
	// FindFolder returns nil when the category has no folder of that name and
	// an error when the name is ambiguous.
	FindFolder(ctx context.Context, campaignID string, entityTypeID int, name string) (*entities.SidebarNode, error)
	SetEntityFolder(ctx context.Context, campaignID, entityID string, folderID *string) error
}

// SetFolders wires `folder:` on page rows. Optional: unwired, a row that
// names a folder is refused rather than saved in the wrong place.
func (c *Committer) SetFolders(f FolderAccess) { c.folders = f }

// folderMove is where a saved page should end up: nothing to do, a folder, or
// out of its folder.
type folderMove struct {
	active bool
	id     *string
}

// resolveFolder finds the page's folder before anything is written, so a
// missing folder refuses the row instead of leaving a half-filed page. A page
// that gains a parent page leaves its folder, since it cannot sit in both.
func (c *Committer) resolveFolder(ctx context.Context, campaignID string, typeID int, page ParsedPage, creating, gainsParent bool) (folderMove, string) {
	fm := page.FrontMatter
	if name, ok := fm.FolderName(); ok {
		if c.folders == nil {
			return folderMove{}, "Folders can't be set here, so this page was left alone."
		}
		quoted := strconv.Quote(name)
		node, err := c.folders.FindFolder(ctx, campaignID, typeID, name)
		if err != nil {
			var ae *apperror.AppError
			if errors.As(err, &ae) && ae.Code == 400 && ae.Message != "" {
				return folderMove{}, "The folder " + quoted + ": " + ae.Message + ". This page was left alone."
			}
			return folderMove{}, "Could not look up the folder " + quoted + ". Try again in a moment."
		}
		if node == nil {
			return folderMove{}, "No folder called " + quoted + " exists in this page's category, so this page was left alone. Make the folder first, or fix the name."
		}
		return folderMove{active: true, id: &node.ID}, ""
	}
	if !creating && c.folders != nil && (fm.LeavesFolder() || gainsParent) {
		return folderMove{active: true}, ""
	}
	return folderMove{}, ""
}

// applyFolder files the saved page. The page itself is already saved, so a
// failure here is reported on a row that still links it.
func (c *Committer) applyFolder(ctx context.Context, campaignID, entityID string, m folderMove) string {
	if !m.active {
		return ""
	}
	if err := c.folders.SetEntityFolder(ctx, campaignID, entityID, m.id); err != nil {
		return "Saved the page, but could not put it in its folder. Move it from the sidebar."
	}
	return ""
}

// checkFolders turns a `folder:` that can't be used into a row problem. A
// folder that a folder block earlier in this paste makes counts as present;
// the committer looks again when the page is saved.
func (c *Classifier) checkFolders(ctx context.Context, pages []ParsedPage, cls []Classification) {
	for i, p := range pages {
		name, ok := p.FrontMatter.FolderName()
		if !ok || p.Status == StatusParseError || cls[i].Status == StatusParseError ||
			cls[i].Status == StatusActionMismatch || p.FrontMatter.Action == ActionDelete || p.FrontMatter.IsEra() {
			continue
		}
		if problem := c.folderProblem(ctx, p, cls[i], name); problem != "" {
			cls[i].Status = StatusParentProblem
			cls[i].Reason = problem
		}
	}
}

func (c *Classifier) folderProblem(ctx context.Context, p ParsedPage, cls Classification, name string) string {
	quoted := strconv.Quote(name)
	if c.folders == nil {
		return "Folders can't be set on this server. Remove the folder line."
	}
	var et *entities.EntityType
	switch {
	case p.FrontMatter.Action == ActionUpdate && cls.ConflictEntity != nil:
		et = c.typeByID(cls.ConflictEntity.EntityTypeID)
	case cls.IsNewCategory:
		return "The category " + strconv.Quote(cls.ProposedTypeSlug) + " is new, so it has no folders yet. Use an existing category, or leave the folder out."
	case cls.ExistingType != nil:
		et = cls.ExistingType
	}
	if et == nil {
		return "" // category is picked at review; the committer checks again
	}
	node, err := c.folders.FindFolder(ctx, c.campaignID, et.ID, name)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == 400 && ae.Message != "" {
			return "The folder " + quoted + ": " + ae.Message + "."
		}
		return ""
	}
	if node != nil {
		return ""
	}
	if c.pendingFor(et, name) {
		return ""
	}
	msg := "No folder called " + quoted + " exists in the " + et.Name + " category or is made in this paste."
	if others := c.foldersElsewhere(ctx, name, et.ID); len(others) > 0 {
		msg += " There is one in " + joinOr(others) + ": under Change the details, pick that category, then answer Yes."
	}
	return msg
}

// pendingFor reports whether this paste makes a folder of that name where
// a page of category et can sit: in et itself or, for a sub-category, in its
// parent, whose folders hold its pages on the sidebar. The folder block may
// spell the category by name, plural or slug.
func (c *Classifier) pendingFor(et *entities.EntityType, name string) bool {
	for _, t := range []*entities.EntityType{et, c.parentType(et)} {
		if t == nil {
			continue
		}
		for _, cat := range []string{t.Name, t.NamePlural, t.Slug} {
			if cat != "" && c.pendingFolders[PendingFolderKey(cat, name)] {
				return true
			}
		}
	}
	return false
}

// parentType is et's parent category, nil for a top-level one.
func (c *Classifier) parentType(et *entities.EntityType) *entities.EntityType {
	if et == nil || et.ParentTypeID == nil {
		return nil
	}
	return c.typeByID(*et.ParentTypeID)
}

// foldersElsewhere names the other categories that have a folder of this name,
// or make one in this paste. Folders belong to one category, so an AI that
// names the right folder under the wrong category is a common slip; naming
// where the folder is lets the owner fix the row instead of guessing.
func (c *Classifier) foldersElsewhere(ctx context.Context, name string, skipTypeID int) []string {
	var out []string
	for i := range c.cachedTypes {
		et := &c.cachedTypes[i]
		if et.ID == skipTypeID {
			continue
		}
		found := false
		for _, cat := range []string{et.Name, et.NamePlural, et.Slug} {
			if cat != "" && c.pendingFolders[PendingFolderKey(cat, name)] {
				found = true
			}
		}
		if !found {
			// Any error only loses the hint.
			found, _ = c.hasFolder(ctx, et.ID, name)
		}
		// A sub-category's lookup also sees its parent's folders, so it is
		// named only when the parent isn't: the folder is the parent's.
		if found && (et.ParentTypeID == nil || *et.ParentTypeID == skipTypeID || !c.foundIn(ctx, *et.ParentTypeID, name)) {
			out = append(out, et.Name)
		}
	}
	return out
}

// foundIn reports whether category typeID has a folder of this name, made
// already or in this paste; an error counts as not found and only loses a hint.
func (c *Classifier) foundIn(ctx context.Context, typeID int, name string) bool {
	if et := c.typeByID(typeID); et != nil {
		for _, cat := range []string{et.Name, et.NamePlural, et.Slug} {
			if cat != "" && c.pendingFolders[PendingFolderKey(cat, name)] {
				return true
			}
		}
	}
	found, _ := c.hasFolder(ctx, typeID, name)
	return found
}

// joinOr lists names as "A", "A or B", or "A, B or C".
func joinOr(names []string) string {
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// PendingFolderKey keys a folder this paste makes by category and name, both
// lower-cased, so two categories may each have a folder of one name.
func PendingFolderKey(category, name string) string {
	return strings.ToLower(strings.TrimSpace(category)) + "|" + strings.ToLower(strings.TrimSpace(name))
}

// WithFolders lets the classifier check `folder:` names. pending holds the
// PendingFolderKey of each folder this paste makes, which exists by commit time.
func (c *Classifier) WithFolders(f FolderAccess, pending map[string]bool) *Classifier {
	c.folders, c.pendingFolders = f, pending
	return c
}

// FolderSlip is a new page whose `folder:` its category can't give it.
type FolderSlip struct {
	Block    int    // the page's block, counted from 1
	Page     string // the page's name
	Folder   string
	Category string // the category as written
	// NewCategory: the category doesn't exist yet, so it has no folders.
	NewCategory bool
	// Elsewhere names the categories that have a folder of this name.
	Elsewhere []string
}

// NewPageFolderSlips finds the new pages whose folder isn't in their category
// and isn't made in this paste, so a connected AI hears it when it asks and
// can fix its own request. It looks up categories and folders only, never
// pages: folders carry no visibility, while a page lookup would tell an AI
// that sees what players see whether a hidden page exists. Updates are left
// to the review, which knows the page's category.
func (c *Classifier) NewPageFolderSlips(ctx context.Context, pages []ParsedPage) ([]FolderSlip, error) {
	if c.folders == nil {
		return nil, nil
	}
	if err := c.ensureTypes(ctx); err != nil {
		return nil, err
	}
	var out []FolderSlip
	for _, p := range pages {
		fm := p.FrontMatter
		name, ok := fm.FolderName()
		if !ok || p.Status == StatusParseError || fm.IsEra() || (fm.Action != "" && fm.Action != ActionCreate) {
			continue
		}
		cat := strings.TrimSpace(fm.Type)
		if cat == "" {
			continue // the owner picks the category at review
		}
		slip := FolderSlip{Block: p.SourceIndex + 1, Page: p.Name, Folder: name, Category: cat}
		et, known := c.typesBySlug[strings.ToLower(cat)]
		if known {
			// A failed lookup is left to the review, which looks again.
			if found, err := c.hasFolder(ctx, et.ID, name); found || err != nil {
				continue
			}
			if c.pendingFor(et, name) {
				continue
			}
			slip.Category = et.Name
			slip.Elsewhere = c.foldersElsewhere(ctx, name, et.ID)
		} else {
			slip.NewCategory = true
			slip.Elsewhere = c.foldersElsewhere(ctx, name, 0)
		}
		out = append(out, slip)
		// The AI is told only the first few, so the rest aren't looked up.
		if len(out) > maxFolderSlips {
			break
		}
	}
	return out, nil
}

// maxFolderSlips is how many slips NewPageFolderSlips finds before it stops:
// one more than the AI is shown, so it still hears there are more.
const maxFolderSlips = 5

// hasFolder reports whether the category has a folder of this name; an
// ambiguous name is still a folder there. Answers are kept for the
// classifier's life, so a request naming one folder many times, or one
// folder under many categories, looks each up once.
func (c *Classifier) hasFolder(ctx context.Context, typeID int, name string) (bool, error) {
	key := strconv.Itoa(typeID) + "|" + strings.ToLower(strings.TrimSpace(name))
	if found, ok := c.folderSeen[key]; ok {
		return found, nil
	}
	node, err := c.folders.FindFolder(ctx, c.campaignID, typeID, name)
	var ae *apperror.AppError
	found := node != nil || (errors.As(err, &ae) && ae.Code == 400)
	if err != nil && !found {
		return false, err
	}
	if c.folderSeen == nil {
		c.folderSeen = map[string]bool{}
	}
	c.folderSeen[key] = found
	return found, nil
}
