package entities

import (
	"bytes"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// A page's tags are drawn exactly once: under the title when the layout
// places no Tags block, where the layout puts them when it does, and never
// on a layout without a title to hang them from.
func TestPageTagsFollowTitle(t *testing.T) {
	reg := NewBlockRegistry()
	RegisterCoreBlocks(reg)
	SetGlobalBlockRegistry(reg)
	t.Cleanup(func() { SetGlobalBlockRegistry(nil) })
	col := func(blocks ...TemplateBlock) EntityTypeLayout {
		return EntityTypeLayout{Rows: []TemplateRow{{ID: "r", Columns: []TemplateColumn{{ID: "c", Width: 12, Blocks: blocks}}}}}
	}
	title := TemplateBlock{ID: "t", Type: "title"}
	entry := TemplateBlock{ID: "e", Type: "entry"}
	tags := TemplateBlock{ID: "g", Type: "tags"}
	hiddenTitle := TemplateBlock{ID: "t", Type: "title", Config: map[string]any{"visibility": "dm_only"}}
	tests := []struct {
		name   string
		layout EntityTypeLayout
		role   campaigns.Role
		want   int
		under  bool // the picker comes right after the title
	}{
		{"layout without tags", col(title, entry), campaigns.RoleOwner, 1, true},
		{"layout placing tags lower", col(title, entry, tags), campaigns.RoleOwner, 1, false},
		{"layout without a title", col(entry), campaigns.RoleOwner, 0, false},
		{"two titles, one picker", col(title, TemplateBlock{ID: "t2", Type: "title"}, entry), campaigns.RoleOwner, 1, true},
		{"title hidden from players: owner", col(hiddenTitle, entry), campaigns.RoleOwner, 1, true},
		{"title hidden from players: player", col(hiddenTitle, entry), campaigns.RolePlayer, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ent := &Entity{ID: "e1", CampaignID: "c1", Name: "Wren"}
			et := &EntityType{ID: 1, Slug: "npc", Layout: tt.layout}
			var buf bytes.Buffer
			c := withFullPage(entityPageBody(foldTestCC(tt.role), ent, et, nil, nil, false, false, false, "", "tok", "u-o"))
			if err := c.Render(annalsCtx("u-o"), &buf); err != nil {
				t.Fatal(err)
			}
			html := buf.String()
			if got := strings.Count(html, `data-widget="tag-picker"`); got != tt.want {
				t.Fatalf("tag pickers = %d, want %d", got, tt.want)
			}
			if tt.want == 0 {
				return
			}
			if !strings.Contains(html, `data-entity-tags-endpoint="/campaigns/c1/entities/e1/tags"`) {
				t.Errorf("picker does not point at this page's tags")
			}
			if tt.role == campaigns.RoleOwner && !strings.Contains(html, `data-editable="true"`) {
				t.Errorf("the owner's picker must be editable")
			}
			picker, editor := strings.Index(html, `data-widget="tag-picker"`), strings.Index(html, `data-widget="editor"`)
			if editor < 0 {
				t.Fatal("entry block missing")
			}
			if (picker < editor) != tt.under {
				t.Errorf("picker before entry = %v, want %v", picker < editor, tt.under)
			}
		})
	}
}

func TestTagsAfterBlock(t *testing.T) {
	if tagsAfterBlock(nil) != "" {
		t.Error("no category, no layout: nothing to add to")
	}
	inTabs := EntityTypeLayout{Rows: []TemplateRow{{Columns: []TemplateColumn{{Blocks: []TemplateBlock{
		{ID: "x", Type: "tabs", Config: map[string]any{"tabs": []any{map[string]any{"blocks": []any{map[string]any{"id": "g", "type": "tags"}}}}}},
	}}}}}}
	inTabs.Rows[0].Columns[0].Blocks = append([]TemplateBlock{{ID: "t", Type: "title"}}, inTabs.Rows[0].Columns[0].Blocks...)
	if tagsAfterBlock(&EntityType{Layout: inTabs}) != "" {
		t.Error("tags placed inside a container must not be drawn a second time")
	}
}
