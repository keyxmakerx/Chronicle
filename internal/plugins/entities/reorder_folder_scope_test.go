package entities

import (
	"context"
	"testing"
)

// ReorderEntity checks the folder it moves a page into itself, so a caller
// other than the web handler (the bulk move, a future route) cannot point a
// page at another campaign's folder.
func TestReorderEntity_FolderMustBeInCampaign(t *testing.T) {
	str := func(s string) *string { return &s }
	nodes := folderScopeRepo{nodes: map[string]*SidebarNode{
		"mine":   {ID: "mine", CampaignID: "camp-1"},
		"theirs": {ID: "theirs", CampaignID: "camp-2"},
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
