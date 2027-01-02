package entities

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// Search neither finds nor quotes a page by text its layout keeps for the
// Director, and still finds it by name.
func TestKeptText_Search_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := openTestDB(t)
	ctx := context.Background()
	repo, types := NewEntityRepository(db), NewEntityTypeRepository(db)
	svc := NewEntityService(repo, types, nil)

	ownerID, campaignID := testUUID(t), testUUID(t)
	mustExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
		ownerID, "kept-text-"+ownerID+"@example.test", "Kept Text Test", "x")
	mustExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`,
		campaignID, "Kept Text Test", "kept-text-"+campaignID[:8], ownerID)
	t.Cleanup(func() {
		mustExec(t, db, `DELETE FROM campaigns WHERE id = ?`, campaignID)
		mustExec(t, db, `DELETE FROM users WHERE id = ?`, ownerID)
	})
	now := time.Now().UTC()
	html := `<p>The Duskharrow meet with ox carts, see <a data-mention-id="` + testUUID(t) + `" href="/x">x</a>.</p>`
	add := func(name, blocks string) string {
		layout, err := json.Marshal(keptLayout(t, blocks))
		if err != nil {
			t.Fatal(err)
		}
		res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural, layout_json) VALUES (?,?,?,?,?)`,
			campaignID, "kept-"+strings.ToLower(name), name, name, string(layout))
		if err != nil {
			t.Fatalf("seed entity type: %v", err)
		}
		typeID, _ := res.LastInsertId()
		e := &Entity{ID: testUUID(t), CampaignID: campaignID, EntityTypeID: int(typeID), Name: name + " page", Slug: "kept-" + strings.ToLower(name),
			EntryHTML: &html, FieldsData: map[string]any{}, CreatedBy: ownerID, CreatedAt: now, UpdatedAt: now}
		if err := repo.Create(ctx, e); err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	open, kept := add("Open", entryForAll), add("Kept", entryInDMArea)

	for _, r := range []struct {
		name string
		role int
		sees bool
	}{
		{"owner or co-DM", permissions.RoleOwner, true},
		{"scribe", permissions.RoleScribe, false},
		{"player", permissions.RolePlayer, false},
		{"visitor", permissions.RoleNone, false},
	} {
		t.Run(r.name, func(t *testing.T) {
			// A word long enough for the text index, and one that is not.
			for _, q := range []string{"duskharrow", "ox"} {
				for _, scope := range []string{"", SearchScopeMention} {
					opts := DefaultListOptions()
					opts.SearchScope = scope
					found, total, err := svc.Search(ctx, campaignID, q, 0, r.role, "", opts)
					if err != nil {
						t.Fatal(err)
					}
					got := map[string]bool{}
					for _, e := range found {
						got[e.ID] = true
					}
					if !got[open] || got[kept] != r.sees || total != len(found) {
						t.Errorf("%q/%q found %v of %d; open page wanted, kept page = %v", q, scope, got, total, r.sees)
					}
				}
			}
			// Asked for by id, as if a search had found it.
			if q := svc.SearchSnippets(ctx, campaignID, "duskharrow", []string{open, kept}, r.role, ""); len(q[open]) == 0 || (len(q[kept]) > 0) != r.sees {
				t.Errorf("quotes %v; kept page quoted should be %v", q, r.sees)
			}
			if found, _, err := svc.Search(ctx, campaignID, "kept", 0, r.role, "", DefaultListOptions()); err != nil || len(found) != 1 {
				t.Errorf("by name: %d pages, %v; want the kept page", len(found), err)
			}
		})
	}
}
