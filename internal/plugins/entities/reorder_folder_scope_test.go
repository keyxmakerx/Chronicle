package entities

import (
	"context"
	"testing"
)

// TestReorderEntity_FolderMustBeInCampaign pins that ReorderEntity itself
// checks the folder it moves a page into, so a caller
// other than the web handler (the bulk move, a future route) cannot point a
// page at another campaign's folder.
func TestReorderEntity_FolderMustBeInCampaign(t *testing.T) {
	str := func(s string) *string { return &s }
	nodes := folderScopeRepo{nodes: map[string]*SidebarNode{
		"mine":   {ID: "mine", CampaignID: "camp-1", EntityTypeID: 5},
		"theirs": {ID: "theirs", CampaignID: "camp-2", EntityTypeID: 5},
	}}
	tests := []struct {
		name     string
		node     *string
		repo     SidebarNodeRepository
		wantOK   bool
		wantMove bool
	}{
		{"no folder", nil, nodes, true, true},
		{"own campaign's folder", str("mine"), nodes, true, true},
		{"another campaign's folder", str("theirs"), nodes, false, false},
		{"unknown folder", str("nope"), nodes, false, false},
		{"folder id with no folder store", str("mine"), nil, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var captured [][]string
			repo := newResequenceRepo(5, []string{"a-id", "b-id"}, &captured, nil)
			svc := newTestService(repo, &mockEntityTypeRepo{})
			if tt.repo != nil {
				svc.SetSidebarNodeRepo(tt.repo)
			}
			err := svc.ReorderEntity(context.Background(), "camp-1", "b-id", nil, tt.node, 0)
			if (err == nil) != tt.wantOK {
				t.Fatalf("error = %v, want ok=%v", err, tt.wantOK)
			}
			if moved := len(captured) > 0; moved != tt.wantMove {
				t.Fatalf("moved = %v, want %v", moved, tt.wantMove)
			}
		})
	}
}

// TestReorderEntity_FolderMustHoldCategory pins that ReorderEntity files a
// page only in a folder its own sidebar tree draws: a
// folder of its category, or of its parent category when it is a
// sub-category. SetEntityFolder applies the same rule.
func TestReorderEntity_FolderMustHoldCategory(t *testing.T) {
	str := func(s string) *string { return &s }
	parent := 3
	nodes := folderScopeRepo{nodes: map[string]*SidebarNode{
		"same":   {ID: "same", CampaignID: "camp-1", EntityTypeID: 5},
		"parent": {ID: "parent", CampaignID: "camp-1", EntityTypeID: 3},
		"other":  {ID: "other", CampaignID: "camp-1", EntityTypeID: 9},
	}}
	tests := []struct {
		name      string
		node      string
		subOf     *int
		wantMoved bool
	}{
		{"its own category's folder", "same", nil, true},
		{"another category's folder", "other", nil, false},
		{"a sub-category page in its parent's folder", "parent", &parent, true},
		{"a top-level category page in another category's folder", "parent", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var captured [][]string
			repo := newResequenceRepo(5, []string{"a-id", "b-id"}, &captured, nil)
			types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) {
				return &EntityType{ID: id, CampaignID: "camp-1", ParentTypeID: tt.subOf}, nil
			}}
			svc := newTestService(repo, types)
			svc.SetSidebarNodeRepo(nodes)
			err := svc.ReorderEntity(context.Background(), "camp-1", "b-id", nil, str(tt.node), 0)
			if moved := err == nil && len(captured) > 0; moved != tt.wantMoved {
				t.Fatalf("moved = %v (err %v), want %v", moved, err, tt.wantMoved)
			}
		})
	}
}
