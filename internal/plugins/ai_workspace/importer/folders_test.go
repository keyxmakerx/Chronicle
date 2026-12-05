// folders_test.go covers the `folder:` front-matter key: the parse rule, the
// review-time problems and the committer's file / take-out / refuse behavior.

package importer

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

type fakeFolderAccess struct {
	folders map[string]*entities.SidebarNode // lower-cased name, typeID 1 only
	ambig   map[string]bool
	sets    map[string]*string // entity id -> folder id written (nil = taken out)
	// subOf marks sub-categories of typeID 1, which search its folders too,
	// as entities.FolderService.FindFolder does.
	subOf map[int]bool
}

func (f *fakeFolderAccess) FindFolder(_ context.Context, _ string, typeID int, name string) (*entities.SidebarNode, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if f.ambig[n] {
		return nil, apperror.NewBadRequest("more than one folder is called \"" + name + "\" in this category")
	}
	if n, ok := f.folders[n]; ok && (typeID == 1 || f.subOf[typeID]) {
		return n, nil
	}
	return nil, nil
}

func (f *fakeFolderAccess) SetEntityFolder(_ context.Context, _, entityID string, folderID *string) error {
	if f.sets == nil {
		f.sets = map[string]*string{}
	}
	f.sets[entityID] = folderID
	return nil
}

func newFolders() *fakeFolderAccess {
	return &fakeFolderAccess{
		folders: map[string]*entities.SidebarNode{"gods": {ID: "f-gods", Name: "Gods", EntityTypeID: 1}},
		ambig:   map[string]bool{"twin": true},
	}
}

func withFolder(name, folder, action string) ParsedPage {
	p := page(name, "lore", "# "+name+"\nBody.")
	p.FrontMatter.Folder = folder
	p.FrontMatter.Action = action
	return p
}

func TestParse_FolderAndParent(t *testing.T) {
	md := func(extra string) string {
		return "---\nname: Zeus\ntype: lore\n" + extra + "---\n# Zeus\nBody.\n"
	}
	tests := []struct {
		name    string
		extra   string
		wantErr string
	}{
		{"folder alone", "folder: Gods\n", ""},
		{"folder none", "folder: none\n", ""},
		{"both named", "parent: Olympus\nfolder: Gods\n", "can't be used together"},
		{"parent none with a folder", "parent: none\nfolder: Gods\n", ""},
		{"parent with folder none", "parent: Olympus\nfolder: none\n", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pages := Parse(md(tt.extra))
			if len(pages) != 1 {
				t.Fatalf("pages = %d", len(pages))
			}
			got := pages[0]
			if tt.wantErr != "" {
				if got.Status != StatusParseError || !strings.Contains(got.ParseError, tt.wantErr) {
					t.Fatalf("status %q, error %q", got.Status, got.ParseError)
				}
				return
			}
			if got.Status == StatusParseError {
				t.Fatalf("unexpected parse error: %s", got.ParseError)
			}
			for _, w := range got.Warnings {
				if strings.Contains(w, "folder") {
					t.Errorf("folder must be a known key, got warning %q", w)
				}
			}
		})
	}
}

func TestClassify_FolderProblems(t *testing.T) {
	lookup := &stubLookup{
		bySlug: map[string]*entities.Entity{"hera": {ID: "ent-hera", Name: "Hera", Slug: "hera", EntityTypeID: 1}},
		types:  []entities.EntityType{{ID: 1, Slug: "lore", Name: "Lore"}},
	}
	tests := []struct {
		name    string
		pages   []ParsedPage
		folders FolderAccess
		pending map[string]bool
		want    string // substring of the problem; "" = no problem
	}{
		{"existing folder", []ParsedPage{withFolder("Zeus", "gods", "")}, newFolders(), nil, ""},
		{"no folder key", []ParsedPage{withFolder("Zeus", "", "")}, newFolders(), nil, ""},
		{"none needs no lookup", []ParsedPage{withFolder("Zeus", "none", "")}, newFolders(), nil, ""},
		{"missing folder", []ParsedPage{withFolder("Zeus", "Titans", "")}, newFolders(), nil, "No folder called"},
		{"folder made in the paste", []ParsedPage{withFolder("Zeus", "Titans", "")}, newFolders(), map[string]bool{"lore|titans": true}, ""},
		{"same name in another category does not count", []ParsedPage{withFolder("Zeus", "Titans", "")}, newFolders(), map[string]bool{"places|titans": true}, "No folder called"},
		{"bare name does not count", []ParsedPage{withFolder("Zeus", "Titans", "")}, newFolders(), map[string]bool{"titans": true}, "No folder called"},
		{"ambiguous folder", []ParsedPage{withFolder("Zeus", "Twin", "")}, newFolders(), nil, "more than one folder"},
		{"folders not wired", []ParsedPage{withFolder("Zeus", "Gods", "")}, nil, nil, "can't be set"},
		{"update checks the page's own category", []ParsedPage{withFolder("Hera", "Gods", ActionUpdate)}, newFolders(), nil, ""},
		{"delete row ignores folder", []ParsedPage{withFolder("Hera", "Nowhere", ActionDelete)}, newFolders(), nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewClassifier(lookup, "camp-1")
			if tt.folders != nil {
				c.WithFolders(tt.folders, tt.pending)
			}
			cls, err := c.ClassifyAll(context.Background(), tt.pages)
			if err != nil {
				t.Fatal(err)
			}
			got := cls[0]
			if tt.want == "" {
				if got.Status == StatusParentProblem {
					t.Fatalf("unexpected problem: %s", got.Reason)
				}
				return
			}
			if got.Status != StatusParentProblem || !strings.Contains(got.Reason, tt.want) {
				t.Fatalf("status %q reason %q, want problem containing %q", got.Status, got.Reason, tt.want)
			}
		})
	}
}

func TestCommit_Folder(t *testing.T) {
	types := []entities.EntityType{{ID: 1, Name: "Lore", Slug: "lore", Enabled: true}}
	existing := func() map[string]*entities.Entity {
		return map[string]*entities.Entity{
			"hera": {ID: "ent-hera", Name: "Hera", Slug: "hera", EntityTypeID: 1, CampaignID: "camp-1"},
		}
	}
	tests := []struct {
		name       string
		pages      []ParsedPage
		decisions  []RowDecision
		folders    FolderAccess
		wantStatus RowStatus
		wantReason string
		check      func(t *testing.T, f *fakeCreator, fa *fakeFolderAccess)
	}{
		{
			name:       "create files the page",
			pages:      []ParsedPage{withFolder("Zeus", "GODS", "")},
			decisions:  []RowDecision{decision(true, "Zeus", "lore", "private", "rename")},
			wantStatus: StatusCreated,
			check: func(t *testing.T, _ *fakeCreator, fa *fakeFolderAccess) {
				if got := fa.sets["ent-zeus"]; got == nil || *got != "f-gods" {
					t.Errorf("filed in %v, want f-gods", got)
				}
			},
		},
		{
			name:       "missing folder creates nothing",
			pages:      []ParsedPage{withFolder("Zeus", "Titans", "")},
			decisions:  []RowDecision{decision(true, "Zeus", "lore", "private", "rename")},
			wantStatus: StatusFailed,
			wantReason: `No folder called "Titans"`,
			check: func(t *testing.T, f *fakeCreator, fa *fakeFolderAccess) {
				if len(f.createCalls) != 0 || len(fa.sets) != 0 {
					t.Errorf("creates %d, folder writes %d; want none", len(f.createCalls), len(fa.sets))
				}
			},
		},
		{
			name:       "ambiguous folder creates nothing",
			pages:      []ParsedPage{withFolder("Zeus", "Twin", "")},
			decisions:  []RowDecision{decision(true, "Zeus", "lore", "private", "rename")},
			wantStatus: StatusFailed,
			wantReason: "more than one folder",
			check: func(t *testing.T, f *fakeCreator, _ *fakeFolderAccess) {
				if len(f.createCalls) != 0 {
					t.Error("page must not be created")
				}
			},
		},
		{
			name:       "no folder key writes nothing about folders",
			pages:      []ParsedPage{withFolder("Zeus", "", "")},
			decisions:  []RowDecision{decision(true, "Zeus", "lore", "private", "rename")},
			wantStatus: StatusCreated,
			check: func(t *testing.T, _ *fakeCreator, fa *fakeFolderAccess) {
				if len(fa.sets) != 0 {
					t.Errorf("folder writes = %v", fa.sets)
				}
			},
		},
		{
			name:       "update moves into a folder",
			pages:      []ParsedPage{withFolder("Hera", "Gods", ActionUpdate)},
			decisions:  []RowDecision{decisionWithAction(true, "Hera", "lore", "", "rename", ActionUpdate, false)},
			wantStatus: StatusUpdated,
			check: func(t *testing.T, _ *fakeCreator, fa *fakeFolderAccess) {
				if got := fa.sets["ent-hera"]; got == nil || *got != "f-gods" {
					t.Errorf("filed in %v", got)
				}
			},
		},
		{
			name:       "update with folder none takes the page out",
			pages:      []ParsedPage{withFolder("Hera", "none", ActionUpdate)},
			decisions:  []RowDecision{decisionWithAction(true, "Hera", "lore", "", "rename", ActionUpdate, false)},
			wantStatus: StatusUpdated,
			check: func(t *testing.T, _ *fakeCreator, fa *fakeFolderAccess) {
				got, wrote := fa.sets["ent-hera"]
				if !wrote || got != nil {
					t.Errorf("sets = %v, want an explicit take-out", fa.sets)
				}
			},
		},
		{
			name:       "update without the key keeps the folder",
			pages:      []ParsedPage{withFolder("Hera", "", ActionUpdate)},
			decisions:  []RowDecision{decisionWithAction(true, "Hera", "lore", "", "rename", ActionUpdate, false)},
			wantStatus: StatusUpdated,
			check: func(t *testing.T, _ *fakeCreator, fa *fakeFolderAccess) {
				if len(fa.sets) != 0 {
					t.Errorf("folder writes = %v", fa.sets)
				}
			},
		},
		{
			name:       "no folder service refuses the row",
			pages:      []ParsedPage{withFolder("Zeus", "Gods", "")},
			decisions:  []RowDecision{decision(true, "Zeus", "lore", "private", "rename")},
			folders:    nilFolders,
			wantStatus: StatusFailed,
			wantReason: "Folders can't be set",
			check:      func(t *testing.T, f *fakeCreator, _ *fakeFolderAccess) {},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeCreator{types: types, existing: existing()}
			fa := newFolders()
			c := NewCommitter(f)
			if tt.folders == nil {
				c.SetFolders(fa)
			}
			res, err := c.Commit(context.Background(), "camp-1", CommitInput{
				OwnerID: "u-1", Pages: tt.pages, Decisions: tt.decisions,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := res.Rows[0]; got.Status != tt.wantStatus || !strings.Contains(got.Reason, tt.wantReason) {
				t.Fatalf("status %q (%s), want %q containing %q", got.Status, got.Reason, tt.wantStatus, tt.wantReason)
			}
			tt.check(t, f, fa)
		})
	}
}

// nilFolders stands for "no folder service wired".
var nilFolders FolderAccess = nilFolderAccess{}

type nilFolderAccess struct{}

func (nilFolderAccess) FindFolder(context.Context, string, int, string) (*entities.SidebarNode, error) {
	return nil, nil
}
func (nilFolderAccess) SetEntityFolder(context.Context, string, string, *string) error { return nil }

// A parent given to an update takes the page out of its folder, since a page
// is under a page or in a folder.
func TestCommit_ParentUpdateLeavesFolder(t *testing.T) {
	f := &fakeCreator{
		types: []entities.EntityType{{ID: 1, Name: "Lore", Slug: "lore", Enabled: true}},
		existing: map[string]*entities.Entity{
			"hera":    {ID: "ent-hera", Name: "Hera", Slug: "hera", EntityTypeID: 1, CampaignID: "camp-1"},
			"olympus": {ID: "ent-olympus", Name: "Olympus", Slug: "olympus", EntityTypeID: 1},
		},
	}
	fa := newFolders()
	c := NewCommitter(f)
	c.SetFolders(fa)
	p := withFolder("Hera", "", ActionUpdate)
	p.FrontMatter.Parent = "Olympus"
	res, err := c.Commit(context.Background(), "camp-1", CommitInput{
		OwnerID: "u-1", Pages: []ParsedPage{p},
		Decisions: []RowDecision{decisionWithAction(true, "Hera", "lore", "", "rename", ActionUpdate, false)},
	})
	if err != nil || res.Rows[0].Status != StatusUpdated {
		t.Fatalf("err %v, row %+v", err, res.Rows[0])
	}
	if got, wrote := fa.sets["ent-hera"]; !wrote || got != nil {
		t.Errorf("sets = %v, want a take-out", fa.sets)
	}
}

// A folder named under the wrong category says where the folder is, since
// folders belong to one category and the owner can pick that one instead.
func TestClassify_FolderInAnotherCategory(t *testing.T) {
	lookup := &stubLookup{types: []entities.EntityType{
		{ID: 1, Slug: "lore", Name: "Lore"}, {ID: 2, Slug: "places", Name: "Places"}, {ID: 3, Slug: "races", Name: "Races"},
	}}
	inRaces := func(folder string) ParsedPage {
		p := page("The Khepri", "races", "# The Khepri\nBody.")
		p.FrontMatter.Folder = folder
		return p
	}
	tests := []struct {
		name    string
		folder  string
		pending map[string]bool
		want    string
		notWant string
	}{
		{"folder in another category", "Gods", nil, `No folder called "Gods" exists in the Races category or is made in this paste. There is one in Lore: under Change the details, pick that category, then answer Yes.`, ""},
		{"made in this paste elsewhere", "Titans", map[string]bool{"places|titans": true}, "There is one in Places:", ""},
		{"in two other categories", "Gods", map[string]bool{"places|gods": true}, "There is one in Lore or Places:", ""},
		{"nowhere", "Nowhere", nil, "No folder called", "There is one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewClassifier(lookup, "camp-1").WithFolders(newFolders(), tt.pending)
			cls, err := c.ClassifyAll(context.Background(), []ParsedPage{inRaces(tt.folder)})
			if err != nil {
				t.Fatal(err)
			}
			got := cls[0]
			if got.Status != StatusParentProblem || !strings.Contains(got.Reason, tt.want) {
				t.Fatalf("status %q reason %q, want %q", got.Status, got.Reason, tt.want)
			}
			if tt.notWant != "" && strings.Contains(got.Reason, tt.notWant) {
				t.Errorf("reason %q should not say %q", got.Reason, tt.notWant)
			}
		})
	}
}

// A sub-category's pages sit in its parent's folders on the sidebar, so a
// Races page under Lore may name a Lore folder, existing or made in the
// same paste, without being told to change its category.
func TestClassify_FolderInParentCategory(t *testing.T) {
	lore := 1
	lookup := &stubLookup{types: []entities.EntityType{
		{ID: 1, Slug: "lore", Name: "Lore"}, {ID: 2, Slug: "places", Name: "Places"},
		{ID: 3, Slug: "races", Name: "Race", NamePlural: "Races", ParentTypeID: &lore},
	}}
	inRaces := func(folder string) ParsedPage {
		p := page("The Khepri", "races", "# The Khepri\nBody.")
		p.FrontMatter.Folder = folder
		return p
	}
	tests := []struct {
		name    string
		folder  string
		pending map[string]bool
		want    string // substring of the problem; "" = no problem
	}{
		{"parent's folder", "Gods", nil, ""},
		{"parent's folder made in this paste", "Peoples", map[string]bool{"lore|peoples": true}, ""},
		{"parent's folder made in this paste, by plural", "Peoples", map[string]bool{"races|peoples": true}, ""},
		{"an unrelated category's folder still does not count", "Peoples", map[string]bool{"places|peoples": true}, "There is one in Places:"},
		{"nowhere", "Nowhere", nil, "No folder called"},
	}
	t.Run("a Places page is pointed at Lore only, not at its sub-category", func(t *testing.T) {
		folders := newFolders()
		folders.subOf = map[int]bool{3: true}
		p := page("Harbour", "places", "# Harbour\nBody.")
		p.FrontMatter.Folder = "Gods"
		cls, err := NewClassifier(lookup, "camp-1").WithFolders(folders, nil).ClassifyAll(context.Background(), []ParsedPage{p})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(cls[0].Reason, "There is one in Lore:") {
			t.Fatalf("reason %q, want it to name Lore alone", cls[0].Reason)
		}
	})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folders := newFolders()
			folders.subOf = map[int]bool{3: true}
			c := NewClassifier(lookup, "camp-1").WithFolders(folders, tt.pending)
			cls, err := c.ClassifyAll(context.Background(), []ParsedPage{inRaces(tt.folder)})
			if err != nil {
				t.Fatal(err)
			}
			got := cls[0]
			if tt.want == "" {
				if got.Status == StatusParentProblem {
					t.Fatalf("unexpected problem: %s", got.Reason)
				}
			} else if got.Status != StatusParentProblem || !strings.Contains(got.Reason, tt.want) {
				t.Fatalf("status %q reason %q, want problem containing %q", got.Status, got.Reason, tt.want)
			}
			slips, err := c.NewPageFolderSlips(context.Background(), []ParsedPage{inRaces(tt.folder)})
			if err != nil {
				t.Fatal(err)
			}
			if (len(slips) == 0) != (tt.want == "") {
				t.Errorf("slips = %+v, want a slip: %v", slips, tt.want != "")
			}
		})
	}
}

// pageBlindLookup fails the test on any page lookup: the slips a connected AI
// hears must not tell it whether a page exists.
type pageBlindLookup struct {
	*stubLookup
	t *testing.T
}

func (l pageBlindLookup) GetBySlug(context.Context, string, string) (*entities.Entity, error) {
	l.t.Fatal("NewPageFolderSlips looked up a page")
	return nil, nil
}

// The slips name only new pages whose folder their category can't give them,
// and say where a folder of that name is.
func TestNewPageFolderSlips(t *testing.T) {
	lookup := pageBlindLookup{&stubLookup{types: []entities.EntityType{
		{ID: 1, Slug: "lore", Name: "Lore"}, {ID: 2, Slug: "places", Name: "Places"}, {ID: 3, Slug: "races", Name: "Races", NamePlural: "Races"},
	}}, t}
	in := func(cat, folder, action string) ParsedPage {
		p := page("The Khepri", cat, "# The Khepri\nBody.")
		p.FrontMatter.Folder, p.FrontMatter.Action = folder, action
		p.SourceIndex = 2
		return p
	}
	tests := []struct {
		name    string
		page    ParsedPage
		pending map[string]bool
		want    []FolderSlip
	}{
		{"folder in another category", in("races", "Gods", ""), nil,
			[]FolderSlip{{Block: 3, Page: "The Khepri", Folder: "Gods", Category: "Races", Elsewhere: []string{"Lore"}}}},
		{"folder nowhere", in("races", "Nowhere", ActionCreate), nil,
			[]FolderSlip{{Block: 3, Page: "The Khepri", Folder: "Nowhere", Category: "Races"}}},
		{"new category", in("gods", "Gods", ""), nil,
			[]FolderSlip{{Block: 3, Page: "The Khepri", Folder: "Gods", Category: "gods", NewCategory: true, Elsewhere: []string{"Lore"}}}},
		{"folder in its category", in("lore", "Gods", ""), nil, nil},
		{"made in this paste", in("races", "Titans", ""), map[string]bool{"races|titans": true}, nil},
		{"ambiguous is left to the review", in("lore", "Twin", ""), nil, nil},
		{"update is left to the review", in("races", "Gods", ActionUpdate), nil, nil},
		{"no folder", in("races", "", ""), nil, nil},
		{"folder none", in("races", "none", ""), nil, nil},
		{"no category", in("", "Gods", ""), nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := NewClassifier(lookup, "camp-1").WithFolders(newFolders(), tt.pending)
			got, err := c.NewPageFolderSlips(context.Background(), []ParsedPage{tt.page})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

// countingFolders counts lookups, to show each folder is looked up once.
type countingFolders struct {
	*fakeFolderAccess
	n int
}

func (f *countingFolders) FindFolder(ctx context.Context, campaignID string, typeID int, name string) (*entities.SidebarNode, error) {
	f.n++
	return f.fakeFolderAccess.FindFolder(ctx, campaignID, typeID, name)
}

// Many pages naming the same missing folder look it up once per category,
// and the search stops once the AI has more slips than it is shown.
func TestNewPageFolderSlips_LooksUpOnce(t *testing.T) {
	lookup := pageBlindLookup{&stubLookup{types: []entities.EntityType{
		{ID: 1, Slug: "lore", Name: "Lore"}, {ID: 2, Slug: "places", Name: "Places"}, {ID: 3, Slug: "races", Name: "Races"},
	}}, t}
	var pages []ParsedPage
	for i := 0; i < 50; i++ {
		p := page("P"+strconv.Itoa(i), "races", "# P\nBody.")
		p.FrontMatter.Folder = "Gods"
		pages = append(pages, p)
	}
	f := &countingFolders{fakeFolderAccess: newFolders()}
	slips, err := NewClassifier(lookup, "camp-1").WithFolders(f, nil).NewPageFolderSlips(context.Background(), pages)
	if err != nil {
		t.Fatal(err)
	}
	if len(slips) != maxFolderSlips+1 {
		t.Errorf("got %d slips, want %d", len(slips), maxFolderSlips+1)
	}
	if f.n != 3 {
		t.Errorf("looked up %d times, want 3 (Races, then Lore and Places once each)", f.n)
	}
}
