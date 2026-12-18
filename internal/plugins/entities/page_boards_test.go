package entities

import (
	"context"
	"testing"
)

func TestAutoNoticeBoards(t *testing.T) {
	placed := EntityTypeLayout{Rows: []TemplateRow{{Columns: []TemplateColumn{{Blocks: []TemplateBlock{{Type: BlockNoticeBoards}}}}}}}
	other := EntityTypeLayout{Rows: []TemplateRow{{Columns: []TemplateColumn{{Blocks: []TemplateBlock{{Type: "entry"}}}}}}}
	tests := []struct {
		name   string
		check  bool // whether the quests plugin is wired
		has    bool // whether the page holds boards
		layout EntityTypeLayout
		want   bool
	}{
		{"boards, layout leaves the block out", true, true, other, true},
		{"boards, category has no layout", true, true, EntityTypeLayout{}, true},
		{"boards, layout places the block", true, true, placed, false},
		{"no boards", true, false, other, false},
		{"quests plugin not wired", false, true, other, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &Handler{}
			if tt.check {
				h.SetPageBoardsCheck(func(context.Context, string, string) bool { return tt.has })
			}
			got := h.autoNoticeBoards(context.Background(), "c1", &Entity{ID: "e1"}, &EntityType{Layout: tt.layout})
			if got != tt.want {
				t.Errorf("autoNoticeBoards = %v, want %v", got, tt.want)
			}
		})
	}
}
