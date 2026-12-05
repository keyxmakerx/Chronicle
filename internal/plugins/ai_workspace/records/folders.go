package records

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// FoldersAPI is the entities folder service as the folder kind needs it,
// adapted in app wiring so this package does not import the plugin. The
// service keeps the rules (same campaign, no loops, what a delete leaves).
type FoldersAPI interface {
	Categories(ctx context.Context, campaignID string) ([]FolderCategory, error)
	// List returns every folder in the campaign, all categories together.
	List(ctx context.Context, campaignID string) ([]FolderRef, error)
	// Create makes a folder; parentID "" is the top level of the category.
	Create(ctx context.Context, campaignID string, categoryID int, name, parentID string) error
	Rename(ctx context.Context, campaignID, id, name string) error
	// Move puts the folder under parentID, or at the top level when nil.
	Move(ctx context.Context, campaignID, id string, parentID *string) error
	Delete(ctx context.Context, campaignID, id string) error
}

// FolderCategory is a category a folder can live in. ParentID is the
// category it is a sub-category of, 0 for none: the sidebar shows a
// sub-category's pages in its parent's tree, so they can sit in the
// parent's folders.
type FolderCategory struct {
	ID                 int
	Name, Plural, Slug string
	ParentID           int
}

// FolderRef is a stored folder. ParentID is set only when the parent is
// another folder.
type FolderRef struct {
	ID, Name, ParentID string
	CategoryID         int
}

// FolderKind makes, renames, moves and removes the sidebar folders inside a
// category, matched by `category` and `name`. A page is filed in a folder
// with `folder:` on the page's own block.
type FolderKind struct {
	Svc FoldersAPI
}

func (FolderKind) Name() string  { return "folder" }
func (FolderKind) Label() string { return "Folder" }
func (FolderKind) Doc() string {
	return "A sidebar folder inside a category (for example \"Gods\" and \"Cosmology\" inside Lore), matched by `category` and `name`, ignoring capitals; two folders in a category never share a name. `what: folders` lists every category's folders and how they nest, empty ones included; check it before renaming, moving or removing one. A page can sit in a folder of another category (a sub-category's pages sit in its parent category's folders): the page index then reads \"Name (in folder Races of Lore)\", and that folder's `category` is Lore. Keys: `category` (the category's name, required), `parent` (another folder of the same category to nest it in; `none` on an update moves it to the top level), `rename_to`. A folder holds no text of its own. To file a page in a folder, write `folder: Gods` on the page's block (the folder's name within the page's own category or, for a page of a sub-category, its parent category: a Races page under Lore can write `folder: Gods`; `folder: none` takes it out). A folder made earlier in the same paste can be used by pages and by later folders, and a page names a folder by the name it will have after this paste. Removing a folder removes only the folder: the pages in it move to the top level of the category and its sub-folders move up one level; no page is deleted.\n\n```\n---\nkind: folder\ncategory: Lore\nname: Gods\n---\n```\n\n```\n---\nkind: folder\ncategory: Lore\nname: Elder Gods\nparent: Gods\n---\n```\n\n```\n---\nkind: folder\naction: update\ncategory: Lore\nname: Cosmology\nrename_to: The Heavens\n---\n```"
}

// pendingFoldersKey carries the folders earlier rows of one paste will make.
type pendingFoldersKey struct{}

// withPendingFolder lets later rows be checked against a folder a row
// before them creates. Review only: at commit that row has already run.
// The set is copied, so a context handed out earlier never changes.
func withPendingFolder(ctx context.Context, key string) context.Context {
	m := map[string]bool{key: true}
	for k := range pendingFolders(ctx) {
		m[k] = true
	}
	return context.WithValue(ctx, pendingFoldersKey{}, m)
}

// Stage notes a folder this row creates, for the rows after it.
func (k FolderKind) Stage(ctx context.Context, campaignID string, _ Actor, r Record) context.Context {
	if r.Action != ActionCreate {
		return ctx
	}
	t, err := k.resolve(ctx, campaignID, r)
	if err != nil {
		return ctx
	}
	return withPendingFolder(ctx, folderKey(t.cat.ID, r.Name))
}

func pendingFolders(ctx context.Context) map[string]bool {
	m, _ := ctx.Value(pendingFoldersKey{}).(map[string]bool)
	return m
}

func folderKey(categoryID int, name string) string {
	return strconv.Itoa(categoryID) + "|" + strings.ToLower(strings.TrimSpace(name))
}

// folderTarget is what a record's keys point at, resolved against the campaign.
type folderTarget struct {
	cat     FolderCategory
	cats    []FolderCategory
	all     []FolderRef // every folder in the campaign
	folders []FolderRef // this category's folders
	hit     *FolderRef  // the named folder, nil when it doesn't exist
	parent  *FolderRef  // the `parent` folder, nil when absent or "none"
	lift    bool        // `parent: none`
	newName string      // rename_to
}

// resolve reads the keys and finds the category, folder and parent. Names
// match ignoring case; one that matches two is refused.
func (k FolderKind) resolve(ctx context.Context, campaignID string, r Record) (folderTarget, error) {
	var t folderTarget
	catName := r.Str("category")
	if catName == "" {
		return t, badRequestf("a folder needs `category:`, the name of the category it lives in")
	}
	cats, err := k.Svc.Categories(ctx, campaignID)
	if err != nil {
		return t, err
	}
	var found []FolderCategory
	for _, c := range cats {
		if sameName(c.Name, catName) || sameName(c.Plural, catName) || sameName(c.Slug, catName) {
			found = append(found, c)
		}
	}
	switch len(found) {
	case 0:
		return t, badRequestf("no category called %s", quote(catName))
	case 1:
		t.cat = found[0]
	default:
		return t, badRequestf("more than one category is called %s", quote(catName))
	}
	all, err := k.Svc.List(ctx, campaignID)
	if err != nil {
		return t, err
	}
	t.cats, t.all = cats, all
	for _, f := range all {
		if f.CategoryID == t.cat.ID {
			t.folders = append(t.folders, f)
		}
	}
	if t.hit, err = pick(t.folders, r.Name); err != nil {
		return t, err
	}
	if p := r.Str("parent"); p != "" {
		if strings.EqualFold(p, "none") {
			t.lift = true
		} else if t.parent, err = pick(t.folders, p); err != nil {
			return t, err
		} else if t.parent == nil && !pendingFolders(ctx)[folderKey(t.cat.ID, p)] {
			return t, badRequestf("%s", t.missing(p, " to nest it in"))
		}
	}
	t.newName = r.Str("rename_to")
	return t, nil
}

// maxNamedFolders caps the folder names a refusal lists.
const maxNamedFolders = 30

// missing is the refusal for a folder name the category does not have. It
// names the folders the category does have, and any other category holding
// a folder of that name: a page can sit in another category's folder (a
// sub-category's pages sit in its parent category's folders, and a page
// moved to another category keeps its folder), and the page index then
// shows that folder beside a page of this category.
func (t folderTarget) missing(name, tail string) string {
	msg := "no folder called " + quote(name) + " in " + t.cat.Name + tail
	var names []string
	for _, f := range t.folders {
		names = append(names, quote(f.Name))
	}
	switch {
	case len(names) == 0:
		msg += "; " + t.cat.Name + " has no folders"
	case len(names) > maxNamedFolders:
		msg += fmt.Sprintf("; its folders are %s and %d more", strings.Join(names[:maxNamedFolders], ", "), len(names)-maxNamedFolders)
	default:
		msg += "; its folders are " + strings.Join(names, ", ")
	}
	catName := map[int]string{}
	for _, c := range t.cats {
		catName[c.ID] = c.Name
	}
	var elsewhere []string
	seen := map[int]bool{}
	for _, f := range t.all {
		if f.CategoryID == t.cat.ID || seen[f.CategoryID] || !sameName(f.Name, name) {
			continue
		}
		if n := catName[f.CategoryID]; n != "" {
			seen[f.CategoryID] = true
			elsewhere = append(elsewhere, n)
		}
	}
	if len(elsewhere) > 0 {
		msg += ". A folder called " + quote(name) + " is in " + strings.Join(elsewhere, " and ") +
			"; give that category as `category:`"
	}
	return msg
}

// pick is the one folder with the name, nil for none, an error for several.
func pick(folders []FolderRef, name string) (*FolderRef, error) {
	var hit *FolderRef
	for i := range folders {
		if !sameName(folders[i].Name, name) {
			continue
		}
		if hit != nil {
			return nil, badRequestf("more than one folder is called %s in this category", quote(name))
		}
		hit = &folders[i]
	}
	return hit, nil
}

func (k FolderKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	if !a.CanAuthorDmOnly() {
		return Plan{Error: "only the owner or a co-DM can change folders"}
	}
	if r.Name == "" {
		return Plan{Error: "a folder needs a name"}
	}
	t, err := k.resolve(ctx, campaignID, r)
	if err != nil {
		return Plan{Error: planError(err)}
	}
	where := " in " + t.cat.Name
	switch r.Action {
	case ActionCreate:
		if t.hit != nil || pendingFolders(ctx)[folderKey(t.cat.ID, r.Name)] {
			return Plan{Error: "a folder called " + quote(r.Name) + " already exists in " + t.cat.Name + "; use action: update"}
		}
		if t.lift || t.newName != "" {
			return Plan{Error: "a new folder has nothing to rename or lift; leave out `rename_to` and `parent: none`"}
		}
		if p := r.Str("parent"); p != "" {
			where = " under " + quote(p) + where
		}
		return Plan{Summary: "makes the folder " + quote(r.Name) + where}
	case ActionUpdate:
		if t.hit == nil {
			return Plan{Error: t.missing(r.Name, "")}
		}
		var parts []string
		if t.newName != "" {
			if o, err := pick(t.folders, t.newName); err != nil || (o != nil && o.ID != t.hit.ID) {
				return Plan{Error: "a folder called " + quote(t.newName) + " already exists in " + t.cat.Name}
			}
			parts = append(parts, "renames it to "+quote(t.newName))
		}
		switch {
		case t.lift:
			parts = append(parts, "moves it to the top level of "+t.cat.Name)
		case t.parent != nil:
			if t.parent.ID == t.hit.ID {
				return Plan{Error: "a folder cannot go inside itself"}
			}
			parts = append(parts, "moves it into "+quote(t.parent.Name))
		case r.Str("parent") != "":
			parts = append(parts, "moves it into "+quote(r.Str("parent")))
		}
		if len(parts) == 0 {
			return Plan{Error: "nothing to change: give `rename_to:` or `parent:`"}
		}
		return Plan{Summary: strings.Join(parts, " and ")}
	default:
		if t.hit == nil {
			return Plan{Error: t.missing(r.Name, "")}
		}
		return Plan{Summary: "removes only the folder " + quote(r.Name) + ": its pages move to the top level of " +
			t.cat.Name + " and its sub-folders move up one level; no page is deleted"}
	}
}

func (k FolderKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	if p := k.Plan(ctx, campaignID, a, r); p.Error != "" {
		return apperror.NewBadRequest(p.Error)
	}
	t, err := k.resolve(ctx, campaignID, r)
	if err != nil {
		return err
	}
	switch r.Action {
	case ActionCreate:
		parent := ""
		if t.parent != nil {
			parent = t.parent.ID
		}
		return k.Svc.Create(ctx, campaignID, t.cat.ID, r.Name, parent)
	case ActionDelete:
		return k.Svc.Delete(ctx, campaignID, t.hit.ID)
	}
	if t.lift || t.parent != nil {
		var p *string
		if t.parent != nil {
			p = &t.parent.ID
		}
		if err := k.Svc.Move(ctx, campaignID, t.hit.ID, p); err != nil {
			return err
		}
	}
	if t.newName != "" {
		return k.Svc.Rename(ctx, campaignID, t.hit.ID, t.newName)
	}
	return nil
}

// Export lists every folder, parents before the folders inside them, in this
// kind's own format so an AI can rename, move or remove one by name.
func (k FolderKind) Export(ctx context.Context, campaignID string, a Actor) (string, error) {
	if !a.CanAuthorDmOnly() {
		return "", nil
	}
	cats, err := k.Svc.Categories(ctx, campaignID)
	if err != nil {
		return "", err
	}
	all, err := k.Svc.List(ctx, campaignID)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, c := range cats {
		var in []FolderRef
		byID := map[string]FolderRef{}
		for _, f := range all {
			if f.CategoryID == c.ID {
				in = append(in, f)
				byID[f.ID] = f
			}
		}
		// A folder is written after its parent. The depth bound stops a
		// stored loop from repeating forever.
		written := map[string]bool{}
		var write func(f FolderRef, depth int)
		write = func(f FolderRef, depth int) {
			if written[f.ID] {
				return
			}
			if p, ok := byID[f.ParentID]; ok && depth < 50 {
				write(p, depth+1)
			}
			written[f.ID] = true
			b.WriteString("---\nkind: folder\ncategory: " + quote(c.Name) + "\nname: " + quote(f.Name) + "\n")
			if p, ok := byID[f.ParentID]; ok {
				b.WriteString("parent: " + quote(p.Name) + "\n")
			}
			b.WriteString("---\n\n")
		}
		for _, f := range in {
			write(f, 0)
		}
	}
	return b.String(), nil
}
