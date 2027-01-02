package app

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

type fakeLevelUpEntities struct {
	e      *entities.Entity
	merged []map[string]any
	source changesource.Source
}

func (f *fakeLevelUpEntities) GetByID(context.Context, string) (*entities.Entity, error) {
	return f.e, nil
}

func (f *fakeLevelUpEntities) MergeFields(ctx context.Context, _ string, patch map[string]any) error {
	f.merged = append(f.merged, patch)
	f.source, _ = changesource.From(ctx)
	return nil
}

func ownedHero(owner string) *entities.Entity {
	return &entities.Entity{ID: "h1", CampaignID: "c1", Name: "Wren", OwnerUserID: &owner, FieldsData: map[string]any{"level": float64(3)}}
}

func TestLevelUpSheetAdapter(t *testing.T) {
	ctx := context.Background()
	t.Run("hero carries the owner and fields", func(t *testing.T) {
		a := levelUpSheetAdapter{entities: &fakeLevelUpEntities{e: ownedHero("p1")}}
		h, err := a.Hero(ctx, "c1", "h1")
		if err != nil || h == nil || h.OwnerUserID != "p1" || h.Name != "Wren" || h.Fields["level"] != float64(3) {
			t.Fatalf("hero = %+v %v", h, err)
		}
	})
	t.Run("another campaign's page is not found", func(t *testing.T) {
		a := levelUpSheetAdapter{entities: &fakeLevelUpEntities{e: ownedHero("p1")}}
		if h, err := a.Hero(ctx, "c2", "h1"); h != nil || err != nil {
			t.Fatalf("hero = %+v %v", h, err)
		}
	})
	t.Run("unclaimed has no owner", func(t *testing.T) {
		e := ownedHero("p1")
		e.OwnerUserID = nil
		a := levelUpSheetAdapter{entities: &fakeLevelUpEntities{e: e}}
		h, _ := a.Hero(ctx, "c1", "h1")
		if h == nil || h.OwnerUserID != "" {
			t.Fatalf("hero = %+v", h)
		}
	})
	t.Run("apply is one merge as the player", func(t *testing.T) {
		f := &fakeLevelUpEntities{e: ownedHero("p1")}
		a := levelUpSheetAdapter{entities: f}
		patch := map[string]any{"level": 4, "might": float64(3)}
		if err := a.Apply(ctx, "c1", "h1", "p1", "p1", patch); err != nil {
			t.Fatal(err)
		}
		if len(f.merged) != 1 || !reflect.DeepEqual(f.merged[0], patch) {
			t.Fatalf("merged = %v", f.merged)
		}
		if f.source.Kind != changesource.KindWeb || f.source.UserID != "p1" {
			t.Errorf("source = %+v", f.source)
		}
	})
	t.Run("a Director's write is checked against the player and recorded as the Director", func(t *testing.T) {
		f := &fakeLevelUpEntities{e: ownedHero("p1")}
		a := levelUpSheetAdapter{entities: f}
		if err := a.Apply(ctx, "c1", "h1", "p1", "dm", map[string]any{"level": 4}); err != nil {
			t.Fatal(err)
		}
		if f.source.Kind != changesource.KindWeb || f.source.UserID != "dm" {
			t.Errorf("source = %+v, want the Director's", f.source)
		}
		// The claim is still the player's: a Director who is not the owner
		// does not pass the check by being the actor.
		f = &fakeLevelUpEntities{e: ownedHero("p1")}
		if err := (levelUpSheetAdapter{entities: f}).Apply(ctx, "c1", "h1", "dm", "dm", map[string]any{"level": 4}); err == nil || len(f.merged) != 0 {
			t.Errorf("a claim checked against the actor passed: err %v merged %v", err, f.merged)
		}
	})
	t.Run("apply refuses a page that is no longer theirs", func(t *testing.T) {
		f := &fakeLevelUpEntities{e: ownedHero("p2")}
		a := levelUpSheetAdapter{entities: f}
		if err := a.Apply(ctx, "c1", "h1", "p1", "p1", map[string]any{"level": 4}); err == nil || len(f.merged) != 0 {
			t.Fatalf("err = %v merged = %v", err, f.merged)
		}
	})
}

type fakeLevelEntries struct {
	entry *systems.SystemEntry
	asked []string
	actor systems.EntryActor
}

func (f *fakeLevelEntries) FindByName(_ context.Context, _, key, name string, actor systems.EntryActor) (*systems.SystemEntry, error) {
	f.asked = append(f.asked, key+"/"+name)
	f.actor = actor
	return f.entry, nil
}

func classEntry() *systems.SystemEntry {
	return &systems.SystemEntry{Name: "Tempest", Status: systems.EntryStatusAccepted, Properties: map[string]any{"levels": []any{
		map[string]any{"level": float64(3), "gives": []any{map[string]any{"kind": "feature", "name": "Old", "id": "o1"}}},
		map[string]any{"level": float64(4),
			"gives": []any{
				map[string]any{"id": "g1", "kind": "increase", "stat": "might", "amount": float64(1)},
				map[string]any{"id": "g2", "kind": "feature", "name": "Second Wind", "description": "Heal."},
				map[string]any{"id": "g3", "kind": "ability", "ability": map[string]any{"name": "Thunderhead", "distance": "Ranged 10"}},
			},
			"asks": []any{
				map[string]any{"id": "a1", "kind": "skill", "count": float64(1), "from": []any{"Alchemy", "Lore"}},
				map[string]any{"id": "a2", "kind": "ability", "count": float64(1), "options": []any{
					map[string]any{"name": "Eye of the Gale", "ability": map[string]any{"name": "Eye of the Gale"}},
				}},
			}},
	}}}
}

func TestLevelTableAdapterRow(t *testing.T) {
	ctx := context.Background()
	hero := dmscreen.LevelUpHero{ID: "h1", Fields: map[string]any{"class": "Tempest"}}
	f := &fakeLevelEntries{entry: classEntry()}
	a := levelTableAdapter{entries: f}

	row, err := a.Row(ctx, "c1", hero, "p1", 4)
	if err != nil || row == nil {
		t.Fatalf("row = %+v %v", row, err)
	}
	if !reflect.DeepEqual(f.asked, []string{"class/Tempest"}) || f.actor.UserID != "p1" || f.actor.IsDirector {
		t.Errorf("looked up %v as %+v: the class must be found as the player, never a Director", f.asked, f.actor)
	}
	if len(row.Gives) != 3 || row.Gives[0].Kind != "increase" || row.Gives[0].Stat != "might" || row.Gives[0].Amount != 1 {
		t.Errorf("gives = %+v", row.Gives)
	}
	if row.Gives[2].Name != "Thunderhead" || row.Gives[2].Ability["distance"] != "Ranged 10" {
		t.Errorf("ability give = %+v", row.Gives[2])
	}
	if len(row.Asks) != 2 || row.Asks[0].ID != "a1" || !reflect.DeepEqual(row.Asks[0].From, []string{"Alchemy", "Lore"}) || row.Asks[0].Count != 1 {
		t.Errorf("asks = %+v", row.Asks)
	}
	if o := row.Asks[1].Options; len(o) != 1 || o[0].Name != "Eye of the Gale" || o[0].Ability == nil {
		t.Errorf("options = %+v", o)
	}

	tests := []struct {
		name  string
		hero  dmscreen.LevelUpHero
		entry *systems.SystemEntry
		level int
	}{
		{"no row for the level", hero, classEntry(), 9},
		{"class entry hidden from the player", hero, nil, 4},
		{"printed class with no entry", dmscreen.LevelUpHero{Fields: map[string]any{"class": "Nonesuch"}}, nil, 4},
		{"no class on the sheet", dmscreen.LevelUpHero{Fields: map[string]any{}}, classEntry(), 4},
		{"entry without a table", hero, &systems.SystemEntry{Status: systems.EntryStatusAccepted, Properties: map[string]any{}}, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := levelTableAdapter{entries: &fakeLevelEntries{entry: tt.entry}}
			row, err := a.Row(ctx, "c1", tt.hero, "p1", tt.level)
			if err != nil || row != nil {
				t.Errorf("row = %+v %v, want none", row, err)
			}
		})
	}
}

// A player's own draft class is visible to them but must never drive a
// server-side write.
func TestLevelTableAdapterRefusesUnacceptedEntries(t *testing.T) {
	hero := dmscreen.LevelUpHero{ID: "h1", Fields: map[string]any{"class": "Tempest"}}
	for _, status := range []string{systems.EntryStatusDraft, systems.EntryStatusSent, "", "rejected"} {
		t.Run("status "+status, func(t *testing.T) {
			e := classEntry()
			e.Status = status
			a := levelTableAdapter{entries: &fakeLevelEntries{entry: e}}
			row, err := a.Row(context.Background(), "c1", hero, "p1", 4)
			if err != nil || row != nil {
				t.Errorf("row = %+v %v, want none", row, err)
			}
		})
	}
}

type fakeHolder struct {
	d        entities.LeaseDecision
	err      error
	side     string
	user     string
	director bool
	takeover bool
	released bool
}

func (f *fakeHolder) Hold(_ context.Context, _ *entities.Entity, side, userID string, director, takeover bool) (entities.LeaseDecision, error) {
	f.side, f.user, f.director, f.takeover = side, userID, director, takeover
	return f.d, f.err
}

func (f *fakeHolder) Release(_ context.Context, _ *entities.Entity, userID string, director bool) (bool, error) {
	f.released, f.user, f.director = true, userID, director
	return true, f.err
}

func TestLevelUpPlayerHoldVerdicts(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name     string
		d        entities.LeaseDecision
		wantSide string
		wantOK   bool
		wantCode int
	}{
		{"granted", entities.LeaseDecision{Verdict: entities.LeaseGranted}, "", true, 0},
		{"renewed", entities.LeaseDecision{Verdict: entities.LeaseRenewed}, "", true, 0},
		{"held by Foundry", entities.LeaseDecision{Verdict: entities.LeaseHeld, Lease: entities.LevelUpLease{Side: entities.LeaseFoundry}}, "foundry", false, 0},
		{"held by another window", entities.LeaseDecision{Verdict: entities.LeaseHeld, Lease: entities.LevelUpLease{Side: entities.LeaseChronicle}}, "chronicle", false, 0},
		{"held, side unknown after a lost race", entities.LeaseDecision{Verdict: entities.LeaseHeld}, "", false, 0},
		{"refused is an error, not held", entities.LeaseDecision{Verdict: entities.LeaseRefused}, "", false, 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &fakeHolder{d: tt.d}
			a := levelUpPlayerHold{entities: &fakeLevelUpEntities{e: ownedHero("p1")}, holds: h}
			side, got, err := a.Hold(ctx, "c1", "h1", "p1")
			ok := got != dmscreen.HoldDenied
			if tt.wantCode != 0 {
				if apperror.SafeCode(err) != tt.wantCode {
					t.Fatalf("err = %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if side != tt.wantSide || ok != tt.wantOK {
				t.Errorf("got %q %v, want %q %v", side, ok, tt.wantSide, tt.wantOK)
			}
			// Always the player on the Chronicle side, never a Director, never a takeover.
			if h.side != entities.LeaseChronicle || h.user != "p1" || h.director || h.takeover {
				t.Errorf("asked as side %q user %q director %v takeover %v", h.side, h.user, h.director, h.takeover)
			}
		})
	}
	t.Run("granted and renewed are told apart", func(t *testing.T) {
		for v, want := range map[entities.LeaseVerdict]dmscreen.HoldResult{
			entities.LeaseGranted: dmscreen.HoldGranted, entities.LeaseRenewed: dmscreen.HoldRenewed,
		} {
			a := levelUpPlayerHold{entities: &fakeLevelUpEntities{e: ownedHero("p1")}, holds: &fakeHolder{d: entities.LeaseDecision{Verdict: v}}}
			if _, got, err := a.Hold(ctx, "c1", "h1", "p1"); err != nil || got != want {
				t.Errorf("verdict %v: got %v %v, want %v", v, got, err, want)
			}
		}
	})
	t.Run("a store failure is passed on", func(t *testing.T) {
		a := levelUpPlayerHold{entities: &fakeLevelUpEntities{e: ownedHero("p1")}, holds: &fakeHolder{err: errors.New("db down")}}
		if _, got, err := a.Hold(ctx, "c1", "h1", "p1"); err == nil || got != dmscreen.HoldDenied {
			t.Errorf("got %v err %v", got, err)
		}
	})
	t.Run("another campaign's hero is not found", func(t *testing.T) {
		h := &fakeHolder{d: entities.LeaseDecision{Verdict: entities.LeaseGranted}}
		a := levelUpPlayerHold{entities: &fakeLevelUpEntities{e: ownedHero("p1")}, holds: h}
		if _, _, err := a.Hold(ctx, "c2", "h1", "p1"); apperror.SafeCode(err) != 404 || h.user != "" {
			t.Errorf("err = %v, user asked %q", err, h.user)
		}
	})
	t.Run("release is as the player, not a Director", func(t *testing.T) {
		h := &fakeHolder{}
		a := levelUpPlayerHold{entities: &fakeLevelUpEntities{e: ownedHero("p1")}, holds: h}
		if err := a.Release(ctx, "c1", "h1", "p1"); err != nil || !h.released || h.user != "p1" || h.director {
			t.Errorf("err %v released %v user %q director %v", err, h.released, h.user, h.director)
		}
	})
}

type fakeSkillSystem struct{ sys systems.System }

func (f fakeSkillSystem) EnabledSystem(context.Context, string) systems.System { return f.sys }

type skillProvider struct {
	systems.DataProvider
	items []systems.ReferenceItem
	perks []systems.ReferenceItem
	err   error
}

func (p skillProvider) List(cat string) ([]systems.ReferenceItem, error) {
	if cat == "perks" {
		return p.perks, nil
	}
	if cat != "skills" {
		return nil, nil
	}
	return p.items, p.err
}

type skillSystem struct {
	p systems.DataProvider
	m *systems.SystemManifest
}

func (s skillSystem) Info() *systems.SystemManifest            { return s.m }
func (s skillSystem) DataProvider() systems.DataProvider       { return s.p }
func (s skillSystem) TooltipRenderer() systems.TooltipRenderer { return nil }

func TestLevelUpSkillsFromTheSystem(t *testing.T) {
	items := []systems.ReferenceItem{{ID: "pickLock", Slug: "pickLock"}, {Slug: "handleAnimals"}}
	a := levelUpSkills{sys: fakeSkillSystem{sys: skillSystem{p: skillProvider{items: items}}}}
	if got := a.SkillIDs(context.Background(), "c1"); !reflect.DeepEqual(got, []string{"pickLock", "handleAnimals"}) {
		t.Errorf("ids = %v", got)
	}
	bad := levelUpSkills{sys: fakeSkillSystem{sys: skillSystem{p: skillProvider{err: errors.New("x")}}}}
	if got := bad.SkillIDs(context.Background(), "c1"); got != nil {
		t.Errorf("a failed read must give no ids, got %v", got)
	}
}

// A perk is found only in the list the system's levels hint names.
func TestLevelUpPerkFromTheSystem(t *testing.T) {
	perks := []systems.ReferenceItem{{Slug: "arcane-trick", Name: "Arcane Trick", Description: "Sparks."}}
	listed := &systems.SystemManifest{ID: "s", EntityPresets: []systems.EntityPresetDef{{Slug: "s-character", Fields: []systems.FieldDef{
		{Key: "class", Type: "string", Creator: &systems.CreatorDef{Levels: &systems.CreatorLevelsDef{Max: 10, Lists: map[string]string{"perk": "perks"}}}},
	}}}}
	a := levelUpSkills{sys: fakeSkillSystem{sys: skillSystem{p: skillProvider{perks: perks}, m: listed}}}
	for _, w := range []string{"arcane trick", "Arcane-Trick", " ARCANE TRICK "} {
		if n, d, ok := a.Perk(context.Background(), "c1", w); !ok || n != "Arcane Trick" || d != "Sparks." {
			t.Errorf("Perk(%q) = %q, %q, %v", w, n, d, ok)
		}
	}
	if _, _, ok := a.Perk(context.Background(), "c1", "Night Owl"); ok {
		t.Error("a word the system lacks was found")
	}
	unlisted := levelUpSkills{sys: fakeSkillSystem{sys: skillSystem{p: skillProvider{perks: perks}}}}
	if _, _, ok := unlisted.Perk(context.Background(), "c1", "Arcane Trick"); ok {
		t.Error("a system that names no perk list must not be searched")
	}
	secret := *listed
	secret.Categories = []systems.CategoryDef{{Slug: "perks", Director: true}}
	hidden := levelUpSkills{sys: fakeSkillSystem{sys: skillSystem{p: skillProvider{perks: perks}, m: &secret}}}
	if _, _, ok := hidden.Perk(context.Background(), "c1", "Arcane Trick"); ok {
		t.Error("a list only Directors may read was searched for a player's sheet")
	}
	if _, _, ok := (levelUpSkills{}).Perk(context.Background(), "c1", "Arcane Trick"); ok {
		t.Error("no system")
	}
}

func TestLevelUpSkillsWithoutASystem(t *testing.T) {
	if ids := (levelUpSkills{}).SkillIDs(context.Background(), "c1"); ids != nil {
		t.Errorf("ids = %v", ids)
	}
	if ids := (levelUpSkills{sys: fakeSkillSystem{}}).SkillIDs(context.Background(), "c1"); ids != nil {
		t.Errorf("ids = %v", ids)
	}
}

// The Director's Allow takes the hold as a Director, on the Chronicle side,
// and still never takes over from a window that has it.
func TestLevelUpDirectorHold(t *testing.T) {
	ctx := context.Background()
	h := &fakeHolder{d: entities.LeaseDecision{Verdict: entities.LeaseGranted}}
	a := levelUpPlayerHold{entities: &fakeLevelUpEntities{e: ownedHero("p1")}, holds: h, director: true}
	if _, got, err := a.Hold(ctx, "c1", "h1", "dm"); err != nil || got != dmscreen.HoldGranted {
		t.Fatalf("hold: %v %v", got, err)
	}
	if h.side != entities.LeaseChronicle || h.user != "dm" || !h.director || h.takeover {
		t.Errorf("asked as side %q user %q director %v takeover %v", h.side, h.user, h.director, h.takeover)
	}
	// Release is always the caller's own: a Director's Allow must not end a
	// hold that is someone else's.
	if err := a.Release(ctx, "c1", "h1", "dm"); err != nil || !h.released || h.director {
		t.Errorf("release: %v released %v director %v", err, h.released, h.director)
	}
	h = &fakeHolder{d: entities.LeaseDecision{Verdict: entities.LeaseHeld, Lease: entities.LevelUpLease{Side: entities.LeaseFoundry}}}
	a.holds = h
	if side, got, err := a.Hold(ctx, "c1", "h1", "dm"); err != nil || got != dmscreen.HoldDenied || side != "foundry" {
		t.Errorf("a Foundry hold: %q %v %v", side, got, err)
	}
}

type startSvc struct {
	got   int
	picks map[string][]string
}

func (s *startSvc) StartingGives(_ context.Context, _, _ string, _ map[string]any, level int, picks map[string][]string) (map[string]any, error) {
	s.got, s.picks = level, picks
	return map[string]any{"might": float64(3)}, nil
}

func (s *startSvc) PastStart(_ context.Context, _, _ string, _ map[string]any) bool { return true }

func (s *startSvc) StartingAsks(_ context.Context, _, _ string, _ map[string]any) []dmscreen.StartAsk {
	return []dmscreen.StartAsk{{ID: "p", Kind: "perk", Verb: "Take a perk", Count: 1, Options: []dmscreen.StartOption{{Name: "Night Owl", Description: "Dim light.", Ability: map[string]any{"tier1": "x"}}}}}
}

// The hero creator is wired before the level tables' service exists.
func TestLazyHeroStart(t *testing.T) {
	l := &lazyHeroStart{}
	fields := map[string]any{"class": "X"}
	if got, err := l.StartingGives(context.Background(), "c1", "u1", fields, 1, nil); got != nil || err != nil {
		t.Errorf("before the service exists: %v %v", got, err)
	}
	if _, err := l.StartingGives(context.Background(), "c1", "u1", fields, 1, map[string][]string{"p": {"x"}}); err == nil {
		t.Error("picks before the service exists were accepted")
	}
	if got := l.StartingAsks(context.Background(), "c1", "u1", fields); got != nil {
		t.Errorf("asks before the service exists: %v", got)
	}
	svc := &startSvc{}
	l.svc = svc
	picks := map[string][]string{"p": {"Night Owl"}}
	if got, err := l.StartingGives(context.Background(), "c1", "u1", fields, 2, picks); err != nil || got["might"] != float64(3) || svc.got != 2 || !reflect.DeepEqual(svc.picks, picks) {
		t.Errorf("got %v (%v) at level %d with %v", got, err, svc.got, svc.picks)
	}
	want := []entities.HeroLevelAsk{{ID: "p", Kind: "perk", Verb: "Take a perk", Count: 1, Options: []entities.HeroLevelOption{{Name: "Night Owl", Description: "Dim light.", Ability: map[string]any{"tier1": "x"}}}}}
	if got := l.StartingAsks(context.Background(), "c1", "u1", fields); !reflect.DeepEqual(got, want) {
		t.Errorf("asks = %+v", got)
	}
}

func TestPickWords(t *testing.T) {
	tests := []struct {
		name string
		in   any
		want []string
	}{
		{"one pick", "Exorcist", []string{"Exorcist"}},
		{"two domains", "Life, War", []string{"Life", "War"}},
		{"empty", "  ", nil},
		{"not text", 3, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pickWords(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("pickWords(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
