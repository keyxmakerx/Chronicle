package entities

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// lineSvc is a reader's view of a few pages: which they may open, and which
// mentioned pages they may know about.
type lineSvc struct {
	EntityService
	layout  EntityTypeLayout
	open    map[string]bool
	openErr error
	asked   int
}

func (s *lineSvc) GetEntityTypeByID(_ context.Context, id int) (*EntityType, error) {
	return &EntityType{ID: id, Layout: s.layout}, nil
}

func (s *lineSvc) CheckEntityAccess(_ context.Context, id string, _ int, _ string) (*EffectivePermission, error) {
	if s.openErr != nil {
		return nil, s.openErr
	}
	return &EffectivePermission{CanView: s.open[id]}, nil
}

func (s *lineSvc) FilterViewableEntityIDs(_ context.Context, _ string, _ []string, _ int, _ string) (map[string]bool, error) {
	s.asked++
	return s.open, s.openErr
}

func (s *lineSvc) HideUnviewableMentions(_ context.Context, _ string, _ int, _ string, texts ...*string) (int, error) {
	for _, t := range texts {
		if t != nil {
			*t = strings.ReplaceAll(*t, "The Pale Admiral", "a hidden page")
		}
	}
	return 1, nil
}

func lineCtx(role campaigns.Role) *campaigns.CampaignContext {
	return &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c"}, MemberRole: role}
}

func entryLayout(visibility string, extra ...TemplateBlock) EntityTypeLayout {
	b := append([]TemplateBlock{{ID: "e", Type: "entry", Config: map[string]any{"visibility": visibility}}}, extra...)
	return EntityTypeLayout{Rows: []TemplateRow{{ID: "r", Columns: []TemplateColumn{{ID: "c", Width: 12, Blocks: b}}}}}
}

// A row quotes a page only as that page would read to the same person.
func TestAddOpenings_QuotesOnlyWhatTheReaderMayRead(t *testing.T) {
	const secretFirst = `<h2>Overview</h2><p><span data-secret="true">She is the killer.</span></p><p>Buys names.</p>`
	const mention = `<p>Serves <a data-mention-id="0b9f7a0e-6a55-4f0c-9d28-1d6e6a1f3c11" href="/x">The Pale Admiral</a>.</p>`
	quiet := DefaultPopupConfig()
	quiet.ShowEntry = false
	tests := []struct {
		name    string
		role    campaigns.Role
		page    Entity
		layout  EntityTypeLayout
		shut    bool
		openErr error
		want    string
	}{
		{name: "a heading is not a first line", role: campaigns.RoleOwner, page: Entity{EntryHTML: strPtr("<h2>Overview</h2><p>Buys names.</p>")}, want: "Buys names."},
		{name: "a player never reads a secret", role: campaigns.RolePlayer, page: Entity{EntryHTML: strPtr(secretFirst)}, want: "Buys names."},
		{name: "nor a hidden page's name", role: campaigns.RolePlayer, page: Entity{EntryHTML: strPtr(mention)}, want: "Serves a hidden page."},
		{name: "the owner reads the name", role: campaigns.RoleOwner, page: Entity{EntryHTML: strPtr(mention)}, want: "Serves The Pale Admiral."},
		{name: "a page that won't open is not quoted", role: campaigns.RolePlayer, page: Entity{EntryHTML: strPtr("<p>Buys names.</p>")}, shut: true},
		{name: "nor one whose check failed", role: campaigns.RolePlayer, page: Entity{EntryHTML: strPtr("<p>Buys names.</p>")}, openErr: errors.New("down")},
		{name: "a page that keeps its text out of its card", role: campaigns.RoleOwner, page: Entity{EntryHTML: strPtr("<p>Buys names.</p>"), PopupConfig: quiet}},
		{name: "text the layout keeps from players", role: campaigns.RolePlayer, layout: entryLayout("dm_only"), page: Entity{EntryHTML: strPtr("<p>Buys names.</p>")}},
		{name: "which the owner still reads", role: campaigns.RoleOwner, layout: entryLayout("dm_only"), page: Entity{EntryHTML: strPtr("<p>Buys names.</p>")}, want: "Buys names."},
		{name: "text also placed for everyone", role: campaigns.RolePlayer, layout: entryLayout("dm_only", TemplateBlock{ID: "e2", Type: "entry"}), page: Entity{EntryHTML: strPtr("<p>Buys names.</p>")}, want: "Buys names."},
		{name: "nothing written", role: campaigns.RoleOwner, page: Entity{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.page.ID, tt.page.CampaignID, tt.page.EntityTypeID = "p", "c", 1
			svc := &lineSvc{layout: tt.layout, open: map[string]bool{"p": !tt.shut}, openErr: tt.openErr}
			pages := []Entity{tt.page}
			NewHandler(svc).addOpenings(context.Background(), lineCtx(tt.role), "u", pages)
			if pages[0].Opening != tt.want {
				t.Errorf("Opening = %q, want %q", pages[0].Opening, tt.want)
			}
		})
	}
}

// A long list asks who may open it once, not once a page.
func TestAddOpenings_AsksOncePerList(t *testing.T) {
	svc := &lineSvc{open: map[string]bool{"a": true, "c": true}}
	var pages []Entity
	for _, id := range []string{"a", "b", "c"} {
		pages = append(pages, Entity{ID: id, CampaignID: "c", EntityTypeID: 1, EntryHTML: strPtr("<p>Buys names.</p>")})
	}
	NewHandler(svc).addOpenings(context.Background(), lineCtx(campaigns.RolePlayer), "u", pages)
	if svc.asked != 1 {
		t.Errorf("asked %d times, want 1", svc.asked)
	}
	if pages[0].Opening == "" || pages[1].Opening != "" || pages[2].Opening == "" {
		t.Errorf("openings = %q, %q, %q; want only the closed page left out", pages[0].Opening, pages[1].Opening, pages[2].Opening)
	}
}

// In a category's own list the category goes without saying; a sub-category
// and a page's own label do not.
func TestEntityRow_SaysWhatDiffers(t *testing.T) {
	home := &EntityType{ID: 1, Name: "Character"}
	tests := []struct {
		name string
		home *EntityType
		page Entity
		want string // "" for no kind at all
	}{
		{"its own category", home, Entity{EntityTypeID: 1, TypeName: "Character"}, ""},
		{"its own category with a label", home, Entity{EntityTypeID: 1, TypeName: "Character", TypeLabel: strPtr("Priest")}, "Priest"},
		{"a sub-category", home, Entity{EntityTypeID: 2, TypeName: "Monster"}, "Monster"},
		{"All pages", nil, Entity{EntityTypeID: 1, TypeName: "Character"}, "Character"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := EntityRow(&tt.page, lineCtx(campaigns.RoleOwner), tt.home).Render(context.Background(), &buf); err != nil {
				t.Fatal(err)
			}
			got := buf.String()
			if tt.want == "" {
				if strings.Contains(got, "el-kind") {
					t.Errorf("the row says a kind: %s", got)
				}
			} else if !strings.Contains(got, `<span class="el-kind">`+tt.want+`</span>`) {
				t.Errorf("want kind %q in %s", tt.want, got)
			}
			if strings.Contains(got, "el-line") {
				t.Error("a page with nothing written shows an empty line")
			}
		})
	}
}
