package entities

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// TestPagesLinkingHref_SecretsAndTruncation: a page whose only link sits in an
// inline GM secret is not reported to a viewer who cannot read secrets, and a
// full list says there is more without returning the extra page.
func TestPagesLinkingHref_SecretsAndTruncation(t *testing.T) {
	const href = "/campaigns/c1/systems/drawsteel#library__condition__bleeding"
	link := `<a href="` + href + `">Bleeding</a>`
	html := func(s string) *string { return &s }
	pages := []Entity{
		{ID: "open", Name: "Open", EntryHTML: html(`<p>` + link + `</p>`)},
		{ID: "secret-only", Name: "Secret", EntryHTML: html(`<p><span data-secret="true">` + link + `</span></p>`)},
		{ID: "both", Name: "Both", EntryHTML: html(`<p>` + link + `<span data-secret="true">` + link + `</span></p>`)},
	}
	var gotLimit int
	repo := &mockEntityRepo{pagesLinkingHrefFn: func(_ context.Context, campaignID string, hrefs []string, _ int, _ string, limit int) ([]Entity, error) {
		gotLimit = limit
		if campaignID != "c1" || len(hrefs) != 1 || hrefs[0] != href {
			t.Fatalf("scoped to %q %v", campaignID, hrefs)
		}
		return append([]Entity(nil), pages...), nil
	}}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	ids := func(es []Entity) string {
		var s []string
		for _, e := range es {
			s = append(s, e.ID)
		}
		return strings.Join(s, ",")
	}

	tests := []struct {
		name        string
		role        int
		secrets     bool
		limit       int
		want        string
		wantMore    bool
		wantQueried int
	}{
		{"player, no secrets", int(permissions.RolePlayer), false, 10, "open,both", false, 11},
		{"owner reads secrets", int(permissions.RoleOwner), true, 10, "open,secret-only,both", false, 11},
		{"more than the limit", int(permissions.RoleOwner), true, 2, "open,secret-only", true, 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, more, err := svc.PagesLinkingHref(context.Background(), "c1", []string{href}, tc.role, "u1", tc.secrets, tc.limit)
			if err != nil {
				t.Fatal(err)
			}
			if ids(got) != tc.want || more != tc.wantMore {
				t.Errorf("got %s more=%v, want %s more=%v", ids(got), more, tc.want, tc.wantMore)
			}
			if gotLimit != tc.wantQueried {
				t.Errorf("the query asks for one page past the limit, got %d", gotLimit)
			}
		})
	}
}

// TestPagesLinkingHrefWhere_ScopesTheCampaign pins the campaign term, the
// visibility filter and the literal matching of the href.
func TestPagesLinkingHrefWhere_ScopesTheCampaign(t *testing.T) {
	where, args := pagesLinkingHrefWhere("c1", []string{`/a%b_c#x`, `/d`}, int(permissions.RolePlayer), "u1")
	if !strings.Contains(where, "e.campaign_id = ?") || args[0] != "c1" {
		t.Fatalf("the query must be campaign-scoped: %s %v", where, args)
	}
	if args[1] != `%href="/a\%b\_c#x"%` || args[2] != `%href="/d"%` {
		t.Errorf("hrefs are matched literally, got %v %v", args[1], args[2])
	}
	if !strings.Contains(where, "e.visibility") {
		t.Error("a player's query carries the visibility filter")
	}
}

// TestFindPagesLinkingHref_Integration drives the real query: only pages of
// the campaign that link the target and that the viewer may see, with the
// limit applied.
func TestFindPagesLinkingHref_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	db := newAncestorScratchDB(t)
	ctx := context.Background()
	repo := NewEntityRepository(db)

	ownerID := ancestorDBID(t)
	mustAncestorExec(t, db, `INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, ?, ?)`,
		ownerID, "href-links-"+ownerID+"@example.test", "Href Links Owner", "x")
	campaign := func() (string, int) {
		id := ancestorDBID(t)
		mustAncestorExec(t, db, `INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, ?, ?, ?)`,
			id, "Href Links", "href-links-"+id[:8], ownerID)
		res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?,?,?,?)`,
			id, "place", "Place", "Places")
		if err != nil {
			t.Fatalf("seed entity type: %v", err)
		}
		typeID, _ := res.LastInsertId()
		return id, int(typeID)
	}
	c1, t1 := campaign()
	c2, t2 := campaign()

	const href = "/campaigns/x/systems/drawsteel#library__condition__bleeding"
	const oldHref = "/campaigns/x/systems/drawsteel#library/condition/bleeding"
	body := func(h string) string { return `<p>See <a href="` + h + `">Bleeding</a>.</p>` }
	now := time.Now().UTC()
	page := func(campaignID string, typeID int, name, entryHTML string, private bool) string {
		e := &Entity{
			ID: ancestorDBID(t), CampaignID: campaignID, EntityTypeID: typeID,
			Name: name, Slug: "p-" + ancestorDBID(t)[:8], IsPrivate: private,
			FieldsData: map[string]any{}, CreatedBy: ownerID, CreatedAt: now, UpdatedAt: now,
		}
		if err := repo.Create(ctx, e); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		mustAncestorExec(t, db, `UPDATE entities SET entry_html = ? WHERE id = ?`, entryHTML, e.ID)
		return e.ID
	}
	open := page(c1, t1, "Open page", body(href), false)
	old := page(c1, t1, "Older link form", body(oldHref), false)
	hidden := page(c1, t1, "Director only", body(href), true)
	page(c1, t1, "Prefix only", body(href+"-more"), false)
	page(c2, t2, "Other campaign", body(href), false)
	t.Cleanup(func() {
		mustAncestorExec(t, db, `DELETE FROM entities WHERE campaign_id IN (?, ?)`, c1, c2)
		mustAncestorExec(t, db, `DELETE FROM campaigns WHERE id IN (?, ?)`, c1, c2)
		mustAncestorExec(t, db, `DELETE FROM users WHERE id = ?`, ownerID)
	})

	ids := func(role, limit int) map[string]bool {
		es, err := repo.FindPagesLinkingHref(ctx, c1, []string{href, oldHref}, role, "", limit)
		if err != nil {
			t.Fatalf("FindPagesLinkingHref: %v", err)
		}
		out := map[string]bool{}
		for _, e := range es {
			out[e.ID] = true
		}
		return out
	}
	if got := ids(int(permissions.RolePlayer), 50); len(got) != 2 || !got[open] || !got[old] {
		t.Errorf("a player sees only the open pages of this campaign, got %v", got)
	}
	if got := ids(int(permissions.RoleOwner), 50); len(got) != 3 || !got[hidden] {
		t.Errorf("the owner also sees the Director-only page, and nothing else, got %v", got)
	}
	if got := ids(int(permissions.RoleOwner), 2); len(got) != 2 {
		t.Errorf("the limit bounds the list, got %v", got)
	}
	if es, _ := repo.FindPagesLinkingHref(ctx, c1, nil, int(permissions.RoleOwner), "", 50); len(es) != 0 {
		t.Errorf("no target finds nothing, got %d", len(es))
	}
}
