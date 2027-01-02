package entities

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// aiSheetPages finds the one page by its name, then answers as the peek stub.
type aiSheetPages struct{ *stubSvcForPeek }

func (s aiSheetPages) GetByNameSlug(_ context.Context, _, slug string) (*Entity, error) {
	if slug != Slugify(s.entity.Name) {
		return nil, nil
	}
	e := *s.entity
	return &e, nil
}

// TestAISheetHistory pins the AI's read to the page's own rule (ReaderFor):
// the Director team always, a Scribe or the hero's player only with access,
// never a GM-only value or a key the page no longer has, and never through
// the owner's what-players-see key.
func TestAISheetHistory(t *testing.T) {
	et := &EntityType{ID: 7, Name: "Character", Fields: []FieldDefinition{
		{Key: "recoveries", Label: "Recoveries"},
		{Key: "secret", Label: "Weakness", GMOnly: true},
	}}
	owner := "player1"
	ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, Name: "Tyne", OwnerUserID: &owner,
		FieldsData: map[string]any{"recoveries": float64(7), "secret": "fire"}}
	roles := map[string]campaigns.Role{"player1": campaigns.RolePlayer, "player2": campaigns.RolePlayer, "s1": campaigns.RoleScribe}
	role := func(_ context.Context, _, userID string) (campaigns.Role, error) { return roles[userID], nil }
	players := []SheetHistoryAccess{{Audience: SheetAudiencePlayers}}
	scribes := []SheetHistoryAccess{{Audience: SheetAudienceScribes}}
	cases := []struct {
		name       string
		a          aiplug.Actor
		access     []SheetHistoryAccess
		canView    bool
		page       string
		err        string
		wantSecret bool
	}{
		{name: "the Director sees every value", a: aiplug.Actor{UserID: "dm", Role: 3}, canView: true, wantSecret: true},
		{name: "a player's own key on their hero, opened", a: aiplug.Actor{UserID: owner, Role: 1, ReadsOwnNotes: true}, access: players, canView: true},
		{name: "a player's own key, not opened", a: aiplug.Actor{UserID: owner, Role: 1, ReadsOwnNotes: true}, canView: true, err: "not open to this key"},
		{name: "another player's hero", a: aiplug.Actor{UserID: "player2", Role: 1, ReadsOwnNotes: true}, access: players, canView: true, err: "not open to this key"},
		{name: "a Scribe's own key, opened to Scribes", a: aiplug.Actor{UserID: "s1", Role: 1, ReadsOwnNotes: true}, access: scribes, canView: true},
		{name: "the owner's what-players-see key", a: aiplug.Actor{UserID: "dm", Role: 1}, access: append(players, scribes...), canView: true, err: "not open to this key"},
		{name: "a page the key cannot see reads as none", a: aiplug.Actor{UserID: "dm", Role: 3}, canView: false, err: `no page called "Tyne"`},
		{name: "a page that is not there", a: aiplug.Actor{UserID: "dm", Role: 3}, canView: true, page: "Nobody", err: `no page called "Nobody"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &memSheetHistory{access: tc.access}
			store.rows = []SheetHistoryEntry{{ID: 1, EntityID: "e1", CampaignID: "c1", SourceKind: changesource.KindAI, UserName: "Key", Changes: []SheetFieldChange{
				{Key: "recoveries", Old: float64(8), New: float64(7)},
				{Key: "secret", Old: "ice", New: "fire"},
				{Key: "retired_weakness", Old: "old", New: "new"},
			}}}
			pages := aiSheetPages{&stubSvcForPeek{entity: ent, etype: et, canView: tc.canView}}
			l := NewAISheetHistory(pages, NewSheetHistoryService(store, &recordingWriter{}), role)
			page := tc.page
			if page == "" {
				page = "Tyne"
			}
			_, text, err := l.Answer(context.Background(), "c1", tc.a, aiplug.Record{Fields: map[string]any{"page": page}})
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("err = %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(text, "Recoveries (`recoveries`) 8 → 7") || !strings.Contains(text, "Key, with AI") {
				t.Errorf("answer lacks the change:\n%s", text)
			}
			if got := strings.Contains(text, "secret"); got != tc.wantSecret {
				t.Errorf("GM-only value shown=%v, want %v:\n%s", got, tc.wantSecret, text)
			}
			if got := strings.Contains(text, "retired_weakness"); got != tc.wantSecret {
				t.Errorf("a key the page no longer has shown=%v, want %v", got, tc.wantSecret)
			}
		})
	}
}

// aiHiddenCompanionPages is a hidden page tied as a companion.
type aiHiddenCompanionPages struct{ aiSheetPages }

func (aiHiddenCompanionPages) CompanionHero(context.Context, string) (string, bool, error) {
	return "hero", true, nil
}

// aiUntiedPages is the same page, tied to no hero.
type aiUntiedPages struct{ aiSheetPages }

func (aiUntiedPages) CompanionHero(context.Context, string) (string, bool, error) {
	return "", false, nil
}

// A companion hidden from players after its tie gives its hero's player no
// sheet history through ownership, even with the players' audience open.
func TestAISheetHistory_HiddenCompanion(t *testing.T) {
	owner := "player1"
	et := &EntityType{ID: 7, Fields: []FieldDefinition{{Key: "hp", Label: "HP"}}}
	ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, Name: "Grey Wolf", OwnerUserID: &owner, IsPrivate: true}
	store := &memSheetHistory{access: []SheetHistoryAccess{{Audience: SheetAudiencePlayers}}}
	store.rows = []SheetHistoryEntry{{ID: 1, EntityID: "e1", CampaignID: "c1", Changes: []SheetFieldChange{{Key: "hp", Old: float64(3), New: float64(2)}}}}
	role := func(context.Context, string, string) (campaigns.Role, error) { return campaigns.RolePlayer, nil }
	key := aiplug.Actor{UserID: owner, Role: 1, ReadsOwnNotes: true}
	rec := aiplug.Record{Fields: map[string]any{"page": "Grey Wolf"}}

	hidden := aiHiddenCompanionPages{aiSheetPages{&stubSvcForPeek{entity: ent, etype: et, canView: true}}}
	if _, _, err := NewAISheetHistory(hidden, NewSheetHistoryService(store, &recordingWriter{}), role).Answer(context.Background(), "c1", key, rec); err == nil {
		t.Fatal("a hidden companion's sheet history reached its hero's player")
	}
	// The same page, not a companion, is the player's own hero page as before.
	plain := aiUntiedPages{aiSheetPages{&stubSvcForPeek{entity: ent, etype: et, canView: true}}}
	if _, _, err := NewAISheetHistory(plain, NewSheetHistoryService(store, &recordingWriter{}), role).Answer(context.Background(), "c1", key, rec); err != nil {
		t.Fatalf("a hidden page the player owns, not a companion: %v", err)
	}
}

// TestAISheetHistory_Older walks a flooded history back to its first change,
// each one listed once.
func TestAISheetHistory_Older(t *testing.T) {
	et := &EntityType{ID: 7, Fields: []FieldDefinition{{Key: "hp", Label: "HP"}}}
	ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, Name: "Tyne"}
	store := &memSheetHistory{}
	const kept = 250
	for i := 1; i <= kept; i++ {
		store.rows = append(store.rows, SheetHistoryEntry{ID: int64(i), EntityID: "e1", CampaignID: "c1",
			Changes: []SheetFieldChange{{Key: "hp", Old: fmt.Sprintf("o%d", i), New: fmt.Sprintf("n%d.", i)}}})
	}
	l := NewAISheetHistory(aiSheetPages{&stubSvcForPeek{entity: ent, etype: et, canView: true}}, NewSheetHistoryService(store, &recordingWriter{}), nil)
	dm := aiplug.Actor{UserID: "dm", Role: 3}
	fields := map[string]any{"page": "Tyne"}
	seen := map[string]int{}
	next := regexp.MustCompile("`older: (\\d+)`")
	row := regexp.MustCompile(`n\d+\.`)
	for range kept {
		_, text, err := l.Answer(context.Background(), "c1", dm, aiplug.Record{Fields: fields})
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range row.FindAllString(text, -1) {
			seen[v]++
		}
		m := next.FindStringSubmatch(text)
		if m == nil {
			break
		}
		fields["older"] = m[1]
	}
	if len(seen) != kept {
		t.Errorf("read %d of %d changes", len(seen), kept)
	}
	for v, n := range seen {
		if n != 1 {
			t.Errorf("%s listed %d times", v, n)
		}
	}
	fields["older"] = "last week"
	if _, _, err := l.Answer(context.Background(), "c1", dm, aiplug.Record{Fields: fields}); err == nil {
		t.Error("a bad `older` was taken")
	}
}
