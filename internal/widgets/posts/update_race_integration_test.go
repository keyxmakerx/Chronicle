package posts

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
)

// staleRepo answers FindByID with an older copy, as a save that read the post
// just before someone else changed it would hold.
type staleRepo struct {
	PostRepository
	stale Post
}

func (r staleRepo) FindByID(context.Context, string) (*Post, error) {
	p := r.stale
	return &p, nil
}

// TestUpdate_KeepsOthersChanges_Integration pins that saving a post's text
// leaves alone a name and a GM-only switch changed since the post was read.
func TestUpdate_KeepsOthersChanges_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_posts_"})
	defer db.Close()
	ctx := context.Background()
	exec := func(query string, args ...any) int64 {
		t.Helper()
		res, err := db.Exec(query, args...)
		if err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	user, campaign, entity, post := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'Posts Test', 'x')`, user, user+"@example.test")
	exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Posts Test', ?, ?)`, campaign, campaign, user)
	typ := exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?, 'place', 'Place', 'Places')`, campaign)
	exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, created_by, created_at, updated_at) VALUES (?, ?, ?, 'Keep', 'keep', ?, NOW(), NOW())`, entity, campaign, typ, user)

	repo := NewPostRepository(db)
	old := Post{ID: post, EntityID: entity, CampaignID: campaign, Name: "Old name", CreatedBy: user}
	if err := repo.Create(ctx, &old); err != nil {
		t.Fatalf("Create: %v", err)
	}
	name, private := "New name", true
	if _, err := NewPostService(repo).Update(ctx, post, UpdatePostRequest{Name: &name, IsPrivate: &private}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	html := "<p>Words</p>"
	if _, err := NewPostService(staleRepo{repo, old}).Update(ctx, post, UpdatePostRequest{Entry: json.RawMessage(`{"type":"doc"}`), EntryHTML: &html}); err != nil {
		t.Fatalf("save text: %v", err)
	}

	got, err := repo.FindByID(ctx, post)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.Name != name || !got.IsPrivate {
		t.Errorf("name %q, GM-only %v: the text save undid the other change", got.Name, got.IsPrivate)
	}
	if got.EntryHTML == nil || *got.EntryHTML != html {
		t.Errorf("entry_html = %v, want the saved text", got.EntryHTML)
	}
}
