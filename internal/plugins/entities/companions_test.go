package entities

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// fakeCompanionStore is an in-memory CompanionStore. Reconcile is the SQL's
// job and is covered by the integration test; here it only records the call.
type fakeCompanionStore struct {
	links       map[string]string // companion -> hero
	linkErr     error
	linksErr    error
	heroesErr   error
	reconciled  []string
	clearedFor  []string
	reconcileFn func(campaignID string) ([]string, error)
}

func newFakeCompanions(links map[string]string) *fakeCompanionStore {
	if links == nil {
		links = map[string]string{}
	}
	return &fakeCompanionStore{links: links}
}

func (f *fakeCompanionStore) Link(_ context.Context, _, companionID, heroID, _ string) error {
	if f.linkErr != nil {
		return f.linkErr
	}
	f.links[companionID] = heroID
	return nil
}

func (f *fakeCompanionStore) Unlink(_ context.Context, companionID string) (bool, error) {
	_, ok := f.links[companionID]
	delete(f.links, companionID)
	return ok, nil
}

func (f *fakeCompanionStore) HeroOf(_ context.Context, companionID string) (string, bool, error) {
	h, ok := f.links[companionID]
	return h, ok, nil
}

func (f *fakeCompanionStore) CompanionIDsOf(_ context.Context, heroID string) ([]string, error) {
	var ids []string
	for c, h := range f.links {
		if h == heroID {
			ids = append(ids, c)
		}
	}
	return ids, nil
}

func (f *fakeCompanionStore) CompanionIDsOfHeroes(_ context.Context, heroIDs []string) ([]string, error) {
	if f.heroesErr != nil {
		return nil, f.heroesErr
	}
	var ids []string
	for c, h := range f.links {
		for _, id := range heroIDs {
			if h == id {
				ids = append(ids, c)
			}
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func (f *fakeCompanionStore) Links(context.Context, string) (map[string]string, error) {
	if f.linksErr != nil {
		return nil, f.linksErr
	}
	out := map[string]string{}
	for c, h := range f.links {
		out[c] = h
	}
	return out, nil
}

func (f *fakeCompanionStore) Reconcile(_ context.Context, campaignID string) ([]string, error) {
	f.reconciled = append(f.reconciled, campaignID)
	if f.reconcileFn != nil {
		return f.reconcileFn(campaignID)
	}
	return nil, nil
}

func (f *fakeCompanionStore) ReconcileOne(_ context.Context, companionID string) (bool, error) {
	f.reconciled = append(f.reconciled, companionID)
	return true, nil
}

func (f *fakeCompanionStore) ClearOwner(_ context.Context, companionID string) error {
	f.clearedFor = append(f.clearedFor, companionID)
	return nil
}

var (
	heroKind     = &EntityType{ID: 7, Slug: "drawsteel-character", PresetCategory: strPtr("character")}
	creatureKind = &EntityType{ID: 8, Slug: "creature", PresetCategory: strPtr("creature")}
	dmOnlyKind   = &EntityType{ID: 9, Slug: "adventures", PresetCategory: strPtr(PresetCategoryAdventures)}
)

// The tie rules: which pairs of pages may be tied.
func TestCheckCompanionTie(t *testing.T) {
	hero := &Entity{ID: "h", CampaignID: "c1", EntityTypeID: 7}
	ash := &Entity{ID: "a", CampaignID: "c1", EntityTypeID: 8}
	tests := []struct {
		name                  string
		companion, hero       *Entity
		cType, hType          *EntityType
		heroIsCompanion, hasC bool
		want                  string // "" = allowed, else a part of the refusal
	}{
		{"a creature page to a hero", ash, hero, creatureKind, heroKind, false, false, ""},
		{"not its own companion", hero, hero, creatureKind, heroKind, false, false, "own companion"},
		{"another campaign", &Entity{ID: "a", CampaignID: "c2"}, hero, creatureKind, heroKind, false, false, "same campaign"},
		{"a Director-only page", ash, hero, dmOnlyKind, heroKind, false, false, "Director-only"},
		{"an unknown type reads as refused", ash, hero, nil, heroKind, false, false, "Director-only"},
		{"the hero must be a character page", ash, hero, creatureKind, creatureKind, false, false, "character page"},
		{"a Director-only hero is no character page", ash, hero, creatureKind, dmOnlyKind, false, false, "character page"},
		{"the hero is itself a companion", ash, hero, creatureKind, heroKind, true, false, "cannot have companions"},
		{"the page has companions of its own", ash, hero, creatureKind, heroKind, false, true, "companions of its own"},
		{"a playable page is a hero", &Entity{ID: "a", CampaignID: "c1", Playable: true}, hero, heroKind, heroKind, false, false, "playable hero"},
		{"a place page is no pet", &Entity{ID: "a", CampaignID: "c1"}, hero, &EntityType{ID: 3, Slug: "location"}, heroKind, false, false, "only a creature page"},
		{"a character-type page is no pet", &Entity{ID: "a", CampaignID: "c1"}, hero, heroKind, heroKind, false, false, "only a creature page"},
		{"a game system's monster type is a pet", ash, hero, &EntityType{ID: 5, Slug: "drawsteel-monster"}, heroKind, false, false, ""},
		{"missing page", nil, hero, creatureKind, heroKind, false, false, "not found"},
		{"a page hidden from players", &Entity{ID: "a", CampaignID: "c1", IsPrivate: true}, hero, creatureKind, heroKind, false, false, "show this page to players"},
		{"a page shown only to chosen people", &Entity{ID: "a", CampaignID: "c1", Visibility: VisibilityCustom}, hero, creatureKind, heroKind, false, false, "show this page to players"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := checkCompanionTie(tt.companion, tt.hero, tt.cType, tt.hType, tt.heroIsCompanion, tt.hasC)
			switch {
			case tt.want == "" && got != nil:
				t.Fatalf("refused: %s", got.msg)
			case tt.want != "" && got == nil:
				t.Fatalf("allowed, want a refusal containing %q", tt.want)
			case tt.want != "" && !strings.Contains(got.msg, tt.want):
				t.Fatalf("refusal %q does not contain %q", got.msg, tt.want)
			}
		})
	}
}

// The service wiring of the rules: addon gate, campaign scope, one hero per
// companion (a re-tie moves it), untie clears the owner and leaves playable.
func TestTieCompanion(t *testing.T) {
	owner := "u-dana"
	pages := map[string]*Entity{
		"h":      {ID: "h", CampaignID: "c1", EntityTypeID: 7, OwnerUserID: &owner, Playable: true},
		"h2":     {ID: "h2", CampaignID: "c1", EntityTypeID: 7, Playable: true},
		"ash":    {ID: "ash", CampaignID: "c1", EntityTypeID: 8},
		"other":  {ID: "other", CampaignID: "c2", EntityTypeID: 7},
		"egg":    {ID: "egg", CampaignID: "c1", EntityTypeID: 8, IsPrivate: true},
		"heroic": {ID: "heroic", CampaignID: "c1", EntityTypeID: 8, IsPrivate: true, Playable: true},
	}
	kinds := map[int]*EntityType{7: heroKind, 8: creatureKind}
	// updated records each saved page; a saved page is read back as saved.
	var updated []*Entity
	build := func(store *fakeCompanionStore, addonOn bool) EntityService {
		updated = nil
		saved := map[string]*Entity{}
		repo := &mockEntityRepo{updateFn: func(_ context.Context, e *Entity) error {
			cp := *e
			updated = append(updated, &cp)
			saved[e.ID] = &cp
			return nil
		}, findByIDFn: func(_ context.Context, id string) (*Entity, error) {
			if e, ok := saved[id]; ok {
				cp := *e
				return &cp, nil
			}
			if e, ok := pages[id]; ok {
				cp := *e
				return &cp, nil
			}
			return nil, apperror.NewNotFound("entity not found")
		}}
		types := &mockEntityTypeRepo{findByIDFn: func(_ context.Context, id int) (*EntityType, error) { return kinds[id], nil }}
		svc := newTestService(repo, types)
		svc.SetAddonChecker(&mockAddonChecker{enabled: map[string]bool{AddonPlayerCharacterClaiming: addonOn}})
		if store != nil {
			svc.SetCompanionStore(store)
		}
		return svc
	}
	ctx := context.Background()
	hero := func(id string) *string { return &id }

	t.Run("a hidden page is refused without show", func(t *testing.T) {
		_, err := build(newFakeCompanions(nil), true).TieCompanion(ctx, "c1", "egg", hero("h"), "gm")
		if err == nil || !strings.Contains(err.Error(), "show this page to players") {
			t.Fatalf("want the hidden-page refusal, got %v", err)
		}
	})
	t.Run("show and tie shows the page, then ties it", func(t *testing.T) {
		store := newFakeCompanions(nil)
		tie, err := build(store, true).ShowAndTieCompanion(ctx, "c1", "egg", "h", "gm")
		if err != nil || tie == nil || tie.HeroID != "h" {
			t.Fatalf("tie %+v, %v", tie, err)
		}
		if len(updated) != 1 || updated[0].ID != "egg" || updated[0].IsPrivate {
			t.Fatalf("the page should be shown once before the tie, got %+v", updated)
		}
	})
	t.Run("show and tie changes nothing when another rule refuses", func(t *testing.T) {
		_, err := build(newFakeCompanions(nil), true).ShowAndTieCompanion(ctx, "c1", "heroic", "h", "gm")
		if err == nil || !strings.Contains(err.Error(), "playable hero") {
			t.Fatalf("want the playable refusal, got %v", err)
		}
		if len(updated) != 0 {
			t.Fatalf("a refused tie must not change who sees the page, got %+v", updated)
		}
	})
	t.Run("ties and reconciles the one companion", func(t *testing.T) {
		store := newFakeCompanions(nil)
		tie, err := build(store, true).TieCompanion(ctx, "c1", "ash", hero("h"), "gm")
		if err != nil || tie == nil || tie.HeroID != "h" {
			t.Fatalf("tie %+v, %v", tie, err)
		}
		if store.links["ash"] != "h" || len(store.reconciled) != 1 || store.reconciled[0] != "ash" {
			t.Errorf("links %v reconciled %v", store.links, store.reconciled)
		}
	})
	t.Run("a second tie moves the companion, one hero each", func(t *testing.T) {
		store := newFakeCompanions(map[string]string{"ash": "h"})
		if _, err := build(store, true).TieCompanion(ctx, "c1", "ash", hero("h2"), "gm"); err != nil {
			t.Fatal(err)
		}
		if store.links["ash"] != "h2" || len(store.links) != 1 {
			t.Errorf("links %v", store.links)
		}
	})
	t.Run("a hero may have several companions", func(t *testing.T) {
		pages["mule"] = &Entity{ID: "mule", CampaignID: "c1", EntityTypeID: 8}
		store := newFakeCompanions(map[string]string{"ash": "h"})
		if _, err := build(store, true).TieCompanion(ctx, "c1", "mule", hero("h"), "gm"); err != nil {
			t.Fatal(err)
		}
		if len(store.links) != 2 {
			t.Errorf("links %v", store.links)
		}
	})
	t.Run("a companion cannot be the hero of a tie", func(t *testing.T) {
		store := newFakeCompanions(map[string]string{"ash": "h"})
		_, err := build(store, true).TieCompanion(ctx, "c1", "h2", hero("ash"), "gm")
		assertAppError(t, err, 400)
	})
	t.Run("a hero with companions cannot become one", func(t *testing.T) {
		pages["h3"] = &Entity{ID: "h3", CampaignID: "c1", EntityTypeID: 7}
		store := newFakeCompanions(map[string]string{"ash": "h3"})
		_, err := build(store, true).TieCompanion(ctx, "c1", "h3", hero("h"), "gm")
		assertAppError(t, err, 400)
	})
	t.Run("the hero of another campaign looks missing", func(t *testing.T) {
		_, err := build(newFakeCompanions(nil), true).TieCompanion(ctx, "c1", "ash", hero("other"), "gm")
		assertAppError(t, err, 404)
	})
	t.Run("the companion of another campaign looks missing", func(t *testing.T) {
		_, err := build(newFakeCompanions(nil), true).TieCompanion(ctx, "c1", "other", hero("h"), "gm")
		assertAppError(t, err, 404)
	})
	t.Run("claiming switched off refuses", func(t *testing.T) {
		_, err := build(newFakeCompanions(nil), false).TieCompanion(ctx, "c1", "ash", hero("h"), "gm")
		assertAppError(t, err, 403)
	})
	t.Run("no store, no companions", func(t *testing.T) {
		_, err := build(nil, true).TieCompanion(ctx, "c1", "ash", hero("h"), "gm")
		assertAppError(t, err, 404)
	})
	t.Run("untie removes the tie and clears the owner without touching playable", func(t *testing.T) {
		pages["ash"].OwnerUserID = &owner
		defer func() { pages["ash"].OwnerUserID = nil }()
		store := newFakeCompanions(map[string]string{"ash": "h"})
		if _, err := build(store, true).TieCompanion(ctx, "c1", "ash", nil, "gm"); err != nil {
			t.Fatal(err)
		}
		if len(store.links) != 0 || len(store.clearedFor) != 1 || store.clearedFor[0] != "ash" {
			t.Errorf("links %v cleared %v", store.links, store.clearedFor)
		}
	})
	t.Run("untying a page that is no companion changes nothing", func(t *testing.T) {
		store := newFakeCompanions(nil)
		tie, err := build(store, true).TieCompanion(ctx, "c1", "ash", nil, "gm")
		if err != nil || tie != nil || len(store.clearedFor) != 0 {
			t.Fatalf("tie %v err %v cleared %v", tie, err, store.clearedFor)
		}
	})
}

// A companion is owned but is not a hero: the player's lists leave it out, and
// a failed tie lookup leaves them whole.
func TestListsLeaveCompanionsOut(t *testing.T) {
	me := "u-dana"
	hero := Entity{ID: "h", CampaignID: "c1", OwnerUserID: &me}
	ash := Entity{ID: "ash", CampaignID: "c1", OwnerUserID: &me}
	repo := &mockEntityRepo{
		listByOwnerFn: func(context.Context, string, string) ([]Entity, error) { return []Entity{ash, hero}, nil },
		listClaimedFn: func(context.Context, string, int, string) ([]Entity, error) { return []Entity{ash, hero}, nil },
	}
	ids := func(l []Entity) string {
		var s []string
		for _, e := range l {
			s = append(s, e.ID)
		}
		return strings.Join(s, ",")
	}
	ctx := context.Background()
	for _, tt := range []struct {
		name  string
		store *fakeCompanionStore
		want  string
	}{
		{"no store: unfiltered", nil, "ash,h"},
		{"a tied companion is left out", newFakeCompanions(map[string]string{"ash": "h"}), "h"},
		{"no ties: unfiltered", newFakeCompanions(nil), "ash,h"},
		{"an unreadable tie list leaves the list whole", &fakeCompanionStore{links: map[string]string{}, linksErr: errors.New("db down")}, "ash,h"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestService(repo, &mockEntityTypeRepo{})
			if tt.store != nil {
				svc.SetCompanionStore(tt.store)
			}
			owned, err := svc.ListByOwner(ctx, "c1", me)
			if err != nil || ids(owned) != tt.want {
				t.Errorf("ListByOwner = %q, %v; want %q", ids(owned), err, tt.want)
			}
			claimed, err := svc.ListClaimed(ctx, "c1", 1, me)
			if err != nil || ids(claimed) != tt.want {
				t.Errorf("ListClaimed = %q, %v; want %q", ids(claimed), err, tt.want)
			}
		})
	}
}

// A companion's owner is its hero's: a direct claim, owner change or playable
// mark would be undone by the next reconcile, so each is refused.
func TestCompanionOwnerChangesRefused(t *testing.T) {
	page := &Entity{ID: "ash", CampaignID: "c1", EntityTypeID: 7}
	repo := &mockEntityRepo{findByIDFn: func(context.Context, string) (*Entity, error) { cp := *page; return &cp, nil }}
	types := &mockEntityTypeRepo{findByIDFn: func(context.Context, int) (*EntityType, error) { return heroKind, nil }}
	svc := newTestService(repo, types)
	svc.SetCompanionStore(newFakeCompanions(map[string]string{"ash": "h"}))
	ctx := context.Background()
	user := "u1"

	if _, err := svc.ClaimEntity(ctx, "ash", user); err == nil {
		t.Error("claiming a companion should be refused")
	} else {
		assertAppError(t, err, 409)
	}
	if _, err := svc.AssignOwner(ctx, "ash", &user); err == nil {
		t.Error("assigning a companion an owner should be refused")
	} else {
		assertAppError(t, err, 409)
	}
	if _, err := svc.AssignOwner(ctx, "ash", nil); err == nil {
		t.Error("clearing a companion's owner directly should be refused")
	} else {
		assertAppError(t, err, 409)
	}
	if _, err := svc.SetPlayable(ctx, "c1", "ash", true); err == nil {
		t.Error("marking a companion playable should be refused")
	} else {
		assertAppError(t, err, 409)
	}
}

// Each path that moves a hero's owner reconciles the companions afterwards.
func TestOwnerMovesReconcileCompanions(t *testing.T) {
	hero := &Entity{ID: "h", CampaignID: "c1", EntityTypeID: 7}
	repo := &mockEntityRepo{findByIDFn: func(context.Context, string) (*Entity, error) { cp := *hero; return &cp, nil }}
	types := &mockEntityTypeRepo{findByIDFn: func(context.Context, int) (*EntityType, error) { return heroKind, nil }}
	ctx := context.Background()
	user := "u1"
	for _, tt := range []struct {
		name string
		run  func(EntityService) error
	}{
		{"claim", func(s EntityService) error { _, err := s.ClaimEntity(ctx, "h", user); return err }},
		{"assign", func(s EntityService) error { _, err := s.AssignOwner(ctx, "h", &user); return err }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := newFakeCompanions(nil)
			svc := newTestService(repo, types)
			svc.SetCompanionStore(store)
			if err := tt.run(svc); err != nil {
				t.Fatal(err)
			}
			if len(store.reconciled) != 1 || store.reconciled[0] != "c1" {
				t.Errorf("reconciled %v, want the campaign once", store.reconciled)
			}
		})
	}
}

func TestPossessiveAndClaimText(t *testing.T) {
	for name, want := range map[string]string{"Tyne": "Tyne’s", "Silas": "Silas’", "": "’s"} {
		if got := possessive(name); got != want {
			t.Errorf("possessive(%q) = %q, want %q", name, got, want)
		}
	}
	tests := []struct {
		name  string
		info  pageCompanion
		owned bool
		want  string
	}{
		{"not a companion", pageCompanion{}, false, ""},
		{"a companion whose hero the viewer cannot see", pageCompanion{Tied: true}, false, ""},
		{"its player", pageCompanion{Tied: true, HeroName: "Tyne", OwnerName: "Dana"}, true, "Your companion, with Tyne"},
		{"someone else's", pageCompanion{Tied: true, HeroName: "Tyne", OwnerName: "Dana"}, false, "Tyne’s companion · played by Dana"},
		{"nobody plays the hero yet", pageCompanion{Tied: true, HeroName: "Tyne"}, false, "Tyne’s companion"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := companionClaimText(tt.info, tt.owned); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWithCompanionChips(t *testing.T) {
	members := []CastMember{{Entity: Entity{ID: "h1", Name: "Tyne"}}, {Entity: Entity{ID: "h2", Name: "Silas"}}}
	byHero := map[string][]Entity{"h1": {{ID: "a", Name: "Ash"}, {ID: "b", Name: "Bram"}}}
	got := withCompanionChips(members, byHero)
	if len(got[0].Companions) != 2 || got[0].Companions[0].Name != "Ash" || len(got[1].Companions) != 0 {
		t.Fatalf("chips %+v", got)
	}
	if len(members[0].Companions) != 0 {
		t.Error("the input slice must not be changed")
	}
	if got := companionChipText("Tyne", CastCompanion{Name: "Ash"}); got != "Ash, Tyne’s companion" {
		t.Errorf("chip text %q", got)
	}
	if got := withCompanionChips(members, nil); len(got) != 2 || len(got[0].Companions) != 0 {
		t.Errorf("no companions should leave the party alone: %+v", got)
	}
}

// The home's party block words a companion under its hero and does not count
// it among the heroes.
func TestBuildPartyCompanions(t *testing.T) {
	members := []CastMember{{
		Entity:     Entity{ID: "h1", Name: "Tyne"},
		OwnerName:  "Dana",
		Companions: []CastCompanion{{ID: "a1", Name: "Ash"}},
	}}
	v := buildParty("c1", members, nil)
	if len(v.Heroes) != 1 || len(v.Heroes[0].Companions) != 1 {
		t.Fatalf("view %+v", v)
	}
	c := v.Heroes[0].Companions[0]
	if c.Text != "Ash, Tyne’s companion" || c.Href != "/campaigns/c1/entities/a1" {
		t.Errorf("companion %+v", c)
	}
	var buf bytes.Buffer
	if err := partyBlock(v).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Ash, Tyne’s companion") || !strings.Contains(buf.String(), "1 hero") {
		t.Errorf("block should show the chip and count one hero:\n%s", buf.String())
	}
}

// The header: a companion's claim line names its hero, and only the Director
// gets the quiet word that opens the finder.
func TestCompanionHeader(t *testing.T) {
	dana := "u-dana"
	ash := &Entity{ID: "ash", CampaignID: "c1", Name: "Ash", OwnerUserID: &dana}
	et := &EntityType{ID: 8, Slug: "creature", PresetCategory: strPtr("creature")}
	info := pageCompanion{Available: true, Tied: true, HeroID: "h", HeroName: "Tyne", OwnerName: "Dana", CanTie: true}
	render := func(role campaigns.Role, userID string, info pageCompanion) string {
		ctx := withPageCompanion(layouts.SetUserID(context.Background(), userID), info)
		var buf bytes.Buffer
		cc := foldTestCC(role)
		if err := systemPageHeader(cc, ash, et, true, "Dana", "tok", userID).Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		if err := companionSlot(cc).Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}

	t.Run("another player reads whose companion it is", func(t *testing.T) {
		out := render(campaigns.RolePlayer, "u-other", info)
		if !strings.Contains(out, "Tyne’s companion · played by Dana") || strings.Contains(out, "Claim character") {
			t.Errorf("claim line wrong:\n%s", out)
		}
		if strings.Contains(out, "as a pet") || strings.Contains(out, "untie pet") || strings.Contains(out, "data-companion-tools") {
			t.Errorf("a player must not get the Director's word")
		}
	})
	t.Run("its player reads it as theirs", func(t *testing.T) {
		out := render(campaigns.RolePlayer, dana, info)
		if !strings.Contains(out, "Your companion, with Tyne") {
			t.Errorf("owner line wrong:\n%s", out)
		}
	})
	t.Run("a Director gets the menu entry and the slot", func(t *testing.T) {
		out := render(campaigns.RoleScribe, "u-gm", info)
		for _, want := range []string{"Change or untie pet…", `role="menuitem"`, `class="ph-item"`, "/campaigns/c1/entities/ash/companion", `id="companion-slot"`} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
		}
	})
	t.Run("a page that cannot be tied shows no word", func(t *testing.T) {
		no := info
		no.CanTie = false
		if out := render(campaigns.RoleScribe, "u-gm", no); strings.Contains(out, "data-companion-tools") {
			t.Errorf("no word expected:\n%s", out)
		}
	})
	t.Run("an ordinary page is untouched", func(t *testing.T) {
		out := render(campaigns.RolePlayer, "u-other", pageCompanion{})
		if strings.Contains(out, "companion") {
			t.Errorf("an ordinary page should not mention companions:\n%s", out)
		}
	})
}

// The panel names the current tie with Untie, and shows a refusal in place.
func TestCompanionPanel(t *testing.T) {
	ash := &Entity{ID: "ash", Name: "Ash"}
	var buf bytes.Buffer
	if err := companionPanel("c1", "tok", ash, "Tyne", "a playable page cannot be a companion", nil, false).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"Give to a hero as a pet", "Ash is Tyne’s pet", "Untie", "a playable page cannot be a companion", `hx-put="/campaigns/c1/entities/ash/companion-of"`, "X-CSRF-Token"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	buf.Reset()
	if err := companionPanel("c1", "tok", ash, "", "", nil, false).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "Untie") {
		t.Error("an untied page offers no Untie")
	}
}

// The panel's warning on a page players cannot see says how to fix it: the
// Director's team is pointed at the visibility control by its icon, a scribe
// is told to ask the Director.
func TestCompanionHiddenNotice(t *testing.T) {
	ctx := layouts.SetGMTerm(context.Background(), "Director")
	tests := []struct {
		name    string
		state   string
		canShow bool
		want    []string
		not     string
	}{
		{"director, hidden page", VisStateDMOnly, true, []string{"Players can’t see this page yet", "(the lock beside Edit page), choose Everyone"}, "Ask"},
		{"director, hand-picked page", VisStateCustom, true, []string{"(the shield beside Edit page)"}, "Ask"},
		{"scribe", VisStateDMOnly, false, []string{"Ask the Director to show it to everyone first."}, "Open"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := companionHiddenNotice(ctx, tt.state, tt.canShow)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in %q", w, got)
				}
			}
			if strings.Contains(got, tt.not) {
				t.Errorf("unexpected %q in %q", tt.not, got)
			}
		})
	}
}

func TestSentenceCase(t *testing.T) {
	tests := []struct{ in, want string }{
		{"a companion cannot have companions", "A companion cannot have companions."},
		{"Already a sentence.", "Already a sentence."},
		{"  ends with a question?", "Ends with a question?"},
		{"", ""},
		{"élan", "Élan."},
	}
	for _, tt := range tests {
		if got := sentenceCase(tt.in); got != tt.want {
			t.Errorf("sentenceCase(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// With no heroes to list, and after a search with no hit, the finder says so.
func TestCompanionFinderResultsEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := companionFinderResults("c1", "ash", nil, false, false).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "No heroes to pick yet.") {
		t.Errorf("with no heroes the list should say so, got %q", buf.String())
	}
	buf.Reset()
	if err := companionFinderResults("c1", "ash", nil, true, false).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "No hero matches.") {
		t.Errorf("a search with no hit should say so, got %q", buf.String())
	}
}

// On a page players can see, Tie ties at once; on one they cannot, Tie opens
// the hero's row to ask first and never ties.
func TestCompanionFinderResultsHidden(t *testing.T) {
	hits := []rosterHit{{Entity: Entity{ID: "h", Name: "Tyne Ashford"}, Tag: "Played by Dana"}}
	render := func(hidden bool) string {
		var buf bytes.Buffer
		if err := companionFinderResults("c1", "ash", hits, false, hidden).Render(context.Background(), &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	open := render(false)
	for _, want := range []string{"TA", "Tyne Ashford", "Played by Dana", `hx-put="/campaigns/c1/entities/ash/companion-of"`} {
		if !strings.Contains(open, want) {
			t.Errorf("shown page: missing %q in:\n%s", want, open)
		}
	}
	hidden := render(true)
	if !strings.Contains(hidden, `hx-get="/campaigns/c1/entities/ash/companion/ask?hero_id=h"`) {
		t.Errorf("hidden page: Tie should ask first:\n%s", hidden)
	}
	if strings.Contains(hidden, "hx-put") {
		t.Errorf("hidden page: Tie must not tie straight away:\n%s", hidden)
	}
}

// The ask row offers the Director's team one button that shows the page and
// ties it; a scribe is told who can, and gets no such button.
func TestCompanionAskRow(t *testing.T) {
	ctx := layouts.SetGMTerm(context.Background(), "Director")
	pet := &Entity{ID: "ash", Name: "Orrin’s Hatchling"}
	hit := rosterHit{Entity: Entity{ID: "h", Name: "Tyne Ashford"}, Tag: "Played by Dana"}
	render := func(canShow bool) string {
		var buf bytes.Buffer
		if err := companionAskRow("c1", pet, hit, canShow).Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	gm := render(true)
	for _, want := range []string{"Giving it to Tyne shows the page to everyone", "Show to everyone and give", `&#34;show&#34;:&#34;1&#34;`, `hx-get="/campaigns/c1/entities/ash/companion"`, "Cancel"} {
		if !strings.Contains(gm, want) {
			t.Errorf("director: missing %q in:\n%s", want, gm)
		}
	}
	scribe := render(false)
	if !strings.Contains(scribe, "only the Director’s team can show it to everyone") || strings.Contains(scribe, "Show to everyone and give") {
		t.Errorf("scribe: wrong ask:\n%s", scribe)
	}
}

func TestHeroInitials(t *testing.T) {
	for in, want := range map[string]string{"Tyne Ashford": "TA", "Silas": "S", "the old grey mule": "TO", "  ": "", "Élise d’Arc": "ÉD"} {
		if got := heroInitials(in); got != want {
			t.Errorf("heroInitials(%q) = %q, want %q", in, got, want)
		}
	}
}

// A hero's hard delete (direct, or a purge of the Trash) clears each
// companion's owner first; without a store, or with nothing owned, it does
// nothing, and a failure is reported so the delete does not go ahead.
func TestReleaseCompanionsOf(t *testing.T) {
	dana := "u-dana"
	tests := []struct {
		name      string
		store     *fakeCompanionStore
		noStore   bool
		heroes    []string
		wantClear []string
		wantErr   bool
	}{
		{"every companion of the hero is cleared", newFakeCompanions(map[string]string{"ash": "h", "mule": "h", "owl": "h2"}), false, []string{"h"}, []string{"ash", "mule"}, false},
		{"several heroes in one purge", newFakeCompanions(map[string]string{"ash": "h", "owl": "h2"}), false, []string{"h", "h2"}, []string{"ash", "owl"}, false},
		{"a companion nobody owns is left alone", newFakeCompanions(map[string]string{"free": "h"}), false, []string{"h"}, nil, false},
		{"a hero without companions", newFakeCompanions(nil), false, []string{"h"}, nil, false},
		{"no heroes", newFakeCompanions(map[string]string{"ash": "h"}), false, nil, nil, false},
		{"no store", nil, true, []string{"h"}, nil, false},
		{"an unreadable tie list stops the delete", &fakeCompanionStore{links: map[string]string{}, heroesErr: errors.New("db down")}, false, []string{"h"}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owned := map[string]*Entity{
				"ash":  {ID: "ash", CampaignID: "c1", OwnerUserID: &dana},
				"mule": {ID: "mule", CampaignID: "c1", OwnerUserID: &dana},
				"owl":  {ID: "owl", CampaignID: "c1", OwnerUserID: &dana},
				"free": {ID: "free", CampaignID: "c1"},
			}
			repo := &mockEntityRepo{findByIDFn: func(_ context.Context, id string) (*Entity, error) {
				if e, ok := owned[id]; ok {
					cp := *e
					return &cp, nil
				}
				return nil, apperror.NewNotFound("entity not found")
			}}
			svc := newTestService(repo, &mockEntityTypeRepo{}).(*entityService)
			if !tt.noStore {
				svc.SetCompanionStore(tt.store)
			}
			err := svc.releaseCompanionsOf(context.Background(), tt.heroes)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v", err, tt.wantErr)
			}
			if tt.noStore {
				return
			}
			got := append([]string(nil), tt.store.clearedFor...)
			sort.Strings(got)
			if strings.Join(got, ",") != strings.Join(tt.wantClear, ",") {
				t.Errorf("cleared %v, want %v", got, tt.wantClear)
			}
		})
	}
}

// The direct delete path (no page safety) releases the hero's companions
// before the row goes.
func TestDeleteReleasesCompanions(t *testing.T) {
	dana := "u-dana"
	store := newFakeCompanions(map[string]string{"ash": "h"})
	var order []string
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, id string) (*Entity, error) {
			return &Entity{ID: id, CampaignID: "c1", OwnerUserID: &dana}, nil
		},
		deleteFn: func(_ context.Context, id string) error {
			order = append(order, "delete:"+id+" cleared:"+strings.Join(store.clearedFor, ","))
			return nil
		},
	}
	svc := newTestService(repo, &mockEntityTypeRepo{}).(*entityService)
	svc.SetCompanionStore(store)
	if err := svc.Delete(context.Background(), "h"); err != nil {
		t.Fatal(err)
	}
	if len(order) != 1 || order[0] != "delete:h cleared:ash" {
		t.Errorf("order %v, want the companion cleared before the delete", order)
	}
}

// The Players box and finder list heroes: a companion is owned but is not one,
// and its Assign/Unassign/Mark playable would only be refused.
func TestRosterLeavesCompanionsOut(t *testing.T) {
	dana := "u-dana"
	list := []Entity{{ID: "ash", OwnerUserID: &dana}, {ID: "h", OwnerUserID: &dana}}
	repo := &mockEntityRepo{
		listOnRosterFn: func(context.Context, string, []int, int, string) ([]Entity, error) { return list, nil },
		searchRosterFn: func(context.Context, string, []int, RosterSearch, int, string) ([]Entity, error) { return list, nil },
	}
	ctx := context.Background()
	for _, tt := range []struct {
		name  string
		store *fakeCompanionStore
		want  string
	}{
		{"companion dropped", newFakeCompanions(map[string]string{"ash": "h"}), "h"},
		{"no ties", newFakeCompanions(nil), "ash,h"},
		{"unreadable ties leave the list whole", &fakeCompanionStore{links: map[string]string{}, linksErr: errors.New("down")}, "ash,h"},
		{"no store", nil, "ash,h"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestService(repo, &mockEntityTypeRepo{}).(*entityService)
			if tt.store != nil {
				svc.SetCompanionStore(tt.store)
			}
			ids := func(l []Entity) string {
				var s []string
				for _, e := range l {
					s = append(s, e.ID)
				}
				return strings.Join(s, ",")
			}
			roster, err := svc.ListRoster(ctx, "c1", []int{1}, 3, "gm")
			if err != nil || ids(roster) != tt.want {
				t.Errorf("ListRoster = %q, %v; want %q", ids(roster), err, tt.want)
			}
			found, err := svc.SearchRoster(ctx, "c1", []int{1}, RosterSearch{}, 3, "gm")
			if err != nil || ids(found) != tt.want {
				t.Errorf("SearchRoster = %q, %v; want %q", ids(found), err, tt.want)
			}
		})
	}
}

// A player who can see a companion but not its unclaimed hero is offered no
// claim, on the header pill or the banner.
func TestTiedCompanionOffersNoClaim(t *testing.T) {
	free := &Entity{ID: "ash", CampaignID: "c1", Name: "Ash"}
	et := &EntityType{ID: 7, Slug: "character", PresetCategory: strPtr("character")}
	for _, tt := range []struct {
		name      string
		info      pageCompanion
		wantClaim bool
	}{
		{"an ordinary unclaimed character", pageCompanion{}, true},
		{"a companion whose hero is hidden", pageCompanion{Available: true, Tied: true}, false},
		{"a companion whose hero is visible", pageCompanion{Available: true, Tied: true, HeroName: "Tyne"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := withPageCompanion(layouts.SetUserID(context.Background(), "u-other"), tt.info)
			cc := foldTestCC(campaigns.RolePlayer)
			var header, banner bytes.Buffer
			if err := systemPageHeader(cc, free, et, true, "", "tok", "u-other").Render(ctx, &header); err != nil {
				t.Fatal(err)
			}
			if err := claimBanner(cc, free, et, true, "", "tok").Render(ctx, &banner); err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(header.String(), "Claim character") || strings.Contains(banner.String(), "Claim character"); got != tt.wantClaim {
				t.Errorf("claim offered = %v, want %v", got, tt.wantClaim)
			}
		})
	}
}

// A companion the player can't read is left off the party chip, even their
// own: a page hidden after its tie stays hidden from its player too.
func TestCompanionsOfHeroesHidesUnreadable(t *testing.T) {
	dana := "u-dana"
	pages := map[string]*Entity{
		"ash":  {ID: "ash", CampaignID: "c1", Name: "Ash", OwnerUserID: &dana},
		"wisp": {ID: "wisp", CampaignID: "c1", Name: "Wisp", OwnerUserID: &dana},
	}
	repo := &mockEntityRepo{
		findByIDFn: func(_ context.Context, id string) (*Entity, error) {
			if e, ok := pages[id]; ok {
				cp := *e
				return &cp, nil
			}
			return nil, apperror.NewNotFound("entity not found")
		},
		filterViewableFn: func(ids []string) (map[string]bool, error) {
			out := map[string]bool{}
			for _, id := range ids {
				out[id] = id != "wisp"
			}
			return out, nil
		},
	}
	svc := newTestService(repo, &mockEntityTypeRepo{})
	svc.SetCompanionStore(newFakeCompanions(map[string]string{"ash": "h", "wisp": "h"}))
	got, err := svc.CompanionsOfHeroes(context.Background(), "c1", []string{"h"}, 1, dana)
	if err != nil {
		t.Fatal(err)
	}
	if len(got["h"]) != 1 || got["h"][0].ID != "ash" {
		t.Fatalf("got %+v, want only Ash", got["h"])
	}
}

// A tied companion keeps its type's game-system panels (its stat block),
// though its hero's player owns it; a claimed hero still gets none.
func TestPanelsClaimed(t *testing.T) {
	owner := "u1"
	cases := []struct {
		name      string
		entity    *Entity
		companion pageCompanion
		want      bool
	}{
		{"a monster no one holds", &Entity{ID: "m"}, pageCompanion{}, false},
		{"a claimed hero", &Entity{ID: "h", OwnerUserID: &owner}, pageCompanion{}, true},
		{"a playable hero", &Entity{ID: "h", Playable: true}, pageCompanion{}, true},
		{"a tied companion", &Entity{ID: "w", OwnerUserID: &owner}, pageCompanion{Available: true, Tied: true, HeroID: "h"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := panelsClaimed(tc.entity, tc.companion); got != tc.want {
				t.Fatalf("panelsClaimed = %v, want %v", got, tc.want)
			}
		})
	}
}

// Which pages offer the pet word: creature pages nothing else claims, and any
// page that already is a pet.
func TestCanOfferPet(t *testing.T) {
	owner := "u1"
	place := &EntityType{ID: 3, Slug: "location"}
	tests := []struct {
		name   string
		entity *Entity
		et     *EntityType
		tied   bool
		want   bool
	}{
		{"a creature page", &Entity{ID: "a"}, creatureKind, false, true},
		{"a game system's monster page", &Entity{ID: "a"}, &EntityType{Slug: "drawsteel-monster"}, false, true},
		{"a place page", &Entity{ID: "a"}, place, false, false},
		{"an item page", &Entity{ID: "a"}, &EntityType{Slug: "item"}, false, false},
		{"a character page", &Entity{ID: "a"}, heroKind, false, false},
		{"a Director-only page", &Entity{ID: "a"}, dmOnlyKind, false, false},
		{"a playable creature page", &Entity{ID: "a", Playable: true}, creatureKind, false, false},
		{"a claimed creature page", &Entity{ID: "a", OwnerUserID: &owner}, creatureKind, false, false},
		{"already a pet on any type", &Entity{ID: "a"}, place, true, true},
		{"no type", &Entity{ID: "a"}, nil, false, false},
		{"no page", nil, creatureKind, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := canOfferPet(tt.entity, tt.et, tt.tied); got != tt.want {
				t.Fatalf("canOfferPet = %v, want %v", got, tt.want)
			}
		})
	}
}
