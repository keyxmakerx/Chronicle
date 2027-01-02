package sessions

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// TestDB_HeroLines proves the hero's read and write against real rows: one
// stored row seen from both sides, the SQL's own audience and name filtering,
// the night a line goes on, a moved night carrying it, and a deleted page
// leaving the line behind.
func TestDB_HeroLines(t *testing.T) {
	db := newScratchDB(t)
	ctx := context.Background()
	campID, writer := seedCampaign(t, db)
	other := seedUser(t, db, "Bo")
	res, err := db.Exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural) VALUES (?, 'hero', 'Hero', 'Heroes')`, campID)
	if err != nil {
		t.Fatal(err)
	}
	typeID, _ := res.LastInsertId()
	hero := newDBID(t)
	if _, err := db.Exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, created_at, updated_at)
		VALUES (?, ?, ?, 'Orrin Vale', 'orrin', false, 'default', ?, NOW(), NOW())`, hero, campID, typeID, writer); err != nil {
		t.Fatal(err)
	}
	sid := seedSession(t, db, campID, writer, "The Bell")
	if _, err := db.Exec(`UPDATE sessions SET scheduled_date = '2026-10-10' WHERE id = ?`, sid); err != nil {
		t.Fatal(err)
	}
	lines := NewNightLineRepository(db)
	svc := NewNightEntryService(NewSessionRepository(db), NewNightEntryRepository(db), &fakeJournal{}, &fakePageNamer{}, NewSightingRepository(db))
	svc.SetLines(lines, &fakeResolver{}, &fakeOffers{})
	author := permissions.RequestViewer(permissions.RolePlayer, writer)
	player := permissions.RequestViewer(permissions.RolePlayer, other)
	owner := permissions.RequestViewer(permissions.RoleOwner, other)
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)

	for _, l := range []struct{ text, audience, hero string }{
		{"hero party", "party", hero},
		{"hero gm", "gm", hero},
		{"hero me", "me", hero},
		{"Orrin said so", "party", ""},
		{"orrin in small letters", "party", ""},
		{"Orrinsford", "party", ""},
		{"Orrin, quietly", "me", ""},
		{"nothing here", "party", ""},
	} {
		if err := svc.AddHeroLine(ctx, campID, author, now, NightLineInput{Text: l.text, Audience: l.audience, CharacterID: l.hero}); err != nil {
			t.Fatalf("%s: %v", l.text, err)
		}
	}
	read := func(v permissions.Viewer, q HeroQuery) []string {
		t.Helper()
		got, err := svc.ListHeroLines(ctx, campID, v, q)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, l := range got {
			if l.SessionID != sid || l.Date != "2026-10-10" || l.NightName != "The Bell" {
				t.Errorf("night of %q = %s %s %q", l.HTML, l.SessionID, l.Date, l.NightName)
			}
			out = append(out, l.HTML)
		}
		slices.Sort(out)
		return out
	}
	q := HeroQuery{CharacterID: hero, Names: []string{"Orrin Vale", "Orrin"}, Limit: 60}
	for _, c := range []struct {
		who  string
		v    permissions.Viewer
		q    HeroQuery
		want []string
	}{
		{"author", author, q, []string{"Orrin said so", "Orrin, quietly", "hero gm", "hero me", "hero party"}},
		{"other player", player, q, []string{"Orrin said so", "hero party"}},
		{"owner", owner, q, []string{"Orrin said so", "hero gm", "hero party"}},
		{"own only", player, HeroQuery{CharacterID: hero, Names: q.Names, OwnOnly: true, Limit: 60}, []string{"hero party"}},
	} {
		if got := read(c.v, c.q); !slices.Equal(got, c.want) {
			t.Errorf("%s reads %q, want %q", c.who, got, c.want)
		}
	}
	if got := read(author, HeroQuery{CharacterID: hero, Limit: 1}); len(got) != 1 {
		t.Errorf("limit 1 gave %q", got)
	}

	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM session_night_lines`).Scan(&rows); err != nil || rows != 8 {
		t.Errorf("rows = %d, %v; one per line written", rows, err)
	}

	if err := svc.FollowNight(ctx, campID, NightRef{SessionID: sid, Date: "2026-10-10", Name: "The Bell"},
		NightRef{SessionID: sid, Date: "2026-10-11", Name: "The Bell"}); err != nil {
		t.Fatal(err)
	}
	moved, err := lines.ListLines(ctx, sid, "2026-10-11")
	if err != nil || len(moved) != 8 || moved[0].CharacterID != hero {
		t.Fatalf("after the move: %d lines, %v", len(moved), err)
	}

	if _, err := db.Exec(`DELETE FROM entities WHERE id = ?`, hero); err != nil {
		t.Fatal(err)
	}
	left, _ := lines.ListLines(ctx, sid, "2026-10-11")
	if len(left) != 8 || left[0].CharacterID != "" {
		t.Errorf("after deleting the hero: %d lines, hero %q", len(left), left[0].CharacterID)
	}
}
