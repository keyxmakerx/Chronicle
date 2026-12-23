package entities

import (
	"context"
	"fmt"
	"reflect"
	"testing"
)

var beastheartRules = []CompanionFollowRule{{
	HeroClassField: "class",
	HeroClassValue: "Beastheart",
	Copies: []CompanionFollowCopy{
		{HeroField: "stamina_max", CompanionField: "stamina"},
		{HeroField: "stamina_max", CompanionField: "winded", Half: true},
	},
}}

func TestFollowedFields(t *testing.T) {
	own := map[string]any{"stamina": float64(10), "winded": float64(5), "speed": float64(5)}
	tests := []struct {
		name    string
		hero    map[string]any
		rules   []CompanionFollowRule
		want    map[string]any
		changed bool
	}{
		{"matching class follows, winded is half rounded down",
			map[string]any{"class": "Beastheart", "stamina_max": float64(41)}, beastheartRules,
			map[string]any{"stamina": float64(41), "winded": float64(20), "speed": float64(5)}, true},
		{"class compared without case or padding",
			map[string]any{"class": "  beastHEART ", "stamina_max": float64(30)}, beastheartRules,
			map[string]any{"stamina": float64(30), "winded": float64(15), "speed": float64(5)}, true},
		{"other class unchanged", map[string]any{"class": "Fury", "stamina_max": float64(30)}, beastheartRules, own, false},
		{"class field missing", map[string]any{"stamina_max": float64(30)}, beastheartRules, own, false},
		{"class of the wrong type", map[string]any{"class": 7, "stamina_max": float64(30)}, beastheartRules, own, false},
		{"hero number missing is not copied", map[string]any{"class": "Beastheart"}, beastheartRules, own, false},
		{"hero number as text is not copied", map[string]any{"class": "Beastheart", "stamina_max": "lots"}, beastheartRules, own, false},
		{"no rules", map[string]any{"class": "Beastheart", "stamina_max": float64(30)}, nil, own, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := cloneFields(own)
			got, changed := followedFields(own, tt.hero, tt.rules)
			if changed != tt.changed || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v changed=%v, want %v changed=%v", got, changed, tt.want, tt.changed)
			}
			if !reflect.DeepEqual(own, before) {
				t.Errorf("the stored map was modified: %v", own)
			}
		})
	}
}

func TestFollowsHeroFields(t *testing.T) {
	base := map[string]any{"class": "Beastheart", "stamina_max": float64(30), "name_note": "a"}
	tests := []struct {
		name string
		now  map[string]any
		want bool
	}{
		{"copied field changed", map[string]any{"class": "Beastheart", "stamina_max": float64(35), "name_note": "a"}, true},
		{"class changed", map[string]any{"class": "Fury", "stamina_max": float64(30), "name_note": "a"}, true},
		{"unrelated field changed", map[string]any{"class": "Beastheart", "stamina_max": float64(30), "name_note": "b"}, false},
		{"nothing changed", cloneFields(base), false},
		{"copied field cleared", map[string]any{"class": "Beastheart", "name_note": "a"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := followsHeroFields(base, tt.now, beastheartRules); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

type staticFollowRules map[string][]CompanionFollowRule

func (s staticFollowRules) CompanionFollowRules(_ context.Context, campaignID string) []CompanionFollowRule {
	return s[campaignID]
}

// heroFieldsStub is the inner service of the reader tests: it serves fixed
// pages and counts how many hero reads the reader made.
type heroFieldsStub struct {
	EntityService
	pages  map[string]Entity
	heroes map[string]map[string]any // companion id -> its hero's stored fields
	reads  [][]string
}

func (s *heroFieldsStub) GetByID(_ context.Context, id string) (*Entity, error) {
	e := s.pages[id]
	return &e, nil
}

func (s *heroFieldsStub) List(context.Context, string, int, int, string, ListOptions) ([]Entity, int, error) {
	var out []Entity
	for _, id := range []string{"hawk", "wolf", "tavern"} {
		if e, ok := s.pages[id]; ok {
			out = append(out, e)
		}
	}
	return out, len(out), nil
}

func (s *heroFieldsStub) CompanionHeroFields(_ context.Context, ids []string) (map[string]map[string]any, error) {
	s.reads = append(s.reads, ids)
	out := map[string]map[string]any{}
	for _, id := range ids {
		if h, ok := s.heroes[id]; ok {
			out[id] = h
		}
	}
	return out, nil
}

func newFollowStub() *heroFieldsStub {
	return &heroFieldsStub{
		pages: map[string]Entity{
			"hawk":   {ID: "hawk", CampaignID: "c1", FieldsData: map[string]any{"stamina": float64(10)}},
			"wolf":   {ID: "wolf", CampaignID: "c1", FieldsData: map[string]any{"stamina": float64(10)}},
			"tavern": {ID: "tavern", CampaignID: "c1", FieldsData: map[string]any{"stamina": float64(10)}},
		},
		heroes: map[string]map[string]any{
			"hawk": {"class": "Beastheart", "stamina_max": float64(40)},
			"wolf": {"class": "Fury", "stamina_max": float64(60)},
		},
	}
}

func TestCompanionFollowReader(t *testing.T) {
	ctx := context.Background()
	stamina := func(e Entity) any { return e.FieldsData["stamina"] }

	t.Run("a Beastheart's companion follows on a single read", func(t *testing.T) {
		stub := newFollowStub()
		r := NewCompanionFollowReader(stub, staticFollowRules{"c1": beastheartRules})
		e, err := r.GetByID(ctx, "hawk")
		if err != nil || stamina(*e) != float64(40) {
			t.Fatalf("got %v, %v; want stamina 40", e, err)
		}
		if stamina(stub.pages["hawk"]) != float64(10) {
			t.Error("the inner page was modified")
		}
	})
	t.Run("other class, no hero and a campaign without rules are unchanged", func(t *testing.T) {
		stub := newFollowStub()
		r := NewCompanionFollowReader(stub, staticFollowRules{"c1": beastheartRules})
		for _, id := range []string{"wolf", "tavern"} {
			if e, _ := r.GetByID(ctx, id); stamina(*e) != float64(10) {
				t.Errorf("%s was changed to %v", id, stamina(*e))
			}
		}
		stub = newFollowStub()
		r = NewCompanionFollowReader(stub, staticFollowRules{})
		if e, _ := r.GetByID(ctx, "hawk"); stamina(*e) != float64(10) {
			t.Errorf("no rules, but served %v", stamina(*e))
		}
		if len(stub.reads) != 0 {
			t.Errorf("a campaign without rules read heroes %d times", len(stub.reads))
		}
	})
	t.Run("a list is served with one hero read", func(t *testing.T) {
		stub := newFollowStub()
		r := NewCompanionFollowReader(stub, staticFollowRules{"c1": beastheartRules})
		list, total, err := r.List(ctx, "c1", 0, 3, "u", ListOptions{})
		if err != nil || total != 3 || len(list) != 3 {
			t.Fatalf("got %d pages, total %d, err %v", len(list), total, err)
		}
		got := []any{stamina(list[0]), stamina(list[1]), stamina(list[2])}
		if !reflect.DeepEqual(got, []any{float64(40), float64(10), float64(10)}) {
			t.Errorf("served staminas = %v", got)
		}
		if len(stub.reads) != 1 {
			t.Errorf("hero reads = %d, want 1 for the whole list", len(stub.reads))
		}
	})
}

// followStore adds the hero-fields read the entity service asks its store for.
type followStore struct {
	*fakeCompanionStore
	heroes map[string]map[string]any
}

func (f *followStore) HeroFieldsOf(_ context.Context, ids []string) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	for _, id := range ids {
		if h, ok := f.heroes[f.links[id]]; ok {
			out[id] = h
		}
	}
	return out, nil
}

// A hero's write that moves a followed number announces each of its
// companions, so the change feed makes Foundry re-read them; one that moves
// nothing followed announces none.
func TestHeroWriteAnnouncesCompanions(t *testing.T) {
	tests := []struct {
		name       string
		patch      map[string]any
		rules      map[string][]CompanionFollowRule
		wantEvents []string
		wantServed any // the companion's stamina in the announced payload
	}{
		{"stamina max changed", map[string]any{"stamina_max": float64(50)}, map[string][]CompanionFollowRule{"c1": beastheartRules}, []string{"hero", "hawk", "wolf"}, float64(50)},
		{"class changed", map[string]any{"class": "Fury"}, map[string][]CompanionFollowRule{"c1": beastheartRules}, []string{"hero", "hawk", "wolf"}, float64(10)},
		{"unrelated field", map[string]any{"notes": "x"}, map[string][]CompanionFollowRule{"c1": beastheartRules}, []string{"hero"}, nil},
		{"campaign without rules", map[string]any{"stamina_max": float64(50)}, nil, []string{"hero"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hero := &Entity{ID: "hero", CampaignID: "c1", FieldsData: map[string]any{"class": "Beastheart", "stamina_max": float64(30)}}
			pages := map[string]*Entity{
				"hero": hero,
				"hawk": {ID: "hawk", CampaignID: "c1", FieldsData: map[string]any{"stamina": float64(10)}},
				"wolf": {ID: "wolf", CampaignID: "c1", FieldsData: map[string]any{"stamina": float64(10)}},
			}
			repo := &mockEntityRepo{findByIDFn: func(_ context.Context, id string) (*Entity, error) {
				e := *pages[id]
				return &e, nil
			}}
			svc := NewEntityService(repo, &mockEntityTypeRepo{}, &mockPermissionRepo{})
			pub := &capturingEntityEventPublisher{}
			svc.SetEventPublisher(pub)
			newHero := MergeFieldPatch(hero.FieldsData, tt.patch)
			store := &followStore{
				fakeCompanionStore: newFakeCompanions(map[string]string{"hawk": "hero", "wolf": "hero"}),
				heroes:             map[string]map[string]any{"hero": newHero},
			}
			svc.SetCompanionStore(store)
			svc.SetCompanionFollow(staticFollowRules(tt.rules))

			if err := svc.MergeFields(context.Background(), "hero", tt.patch); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range pub.events {
				if e.eventType != "updated" {
					t.Errorf("event %q, want updated", e.eventType)
				}
				got = append(got, e.entityID)
			}
			if len(got) != len(tt.wantEvents) || got[0] != "hero" {
				t.Fatalf("announced %v, want %v", got, tt.wantEvents)
			}
			if tt.wantServed != nil {
				for _, e := range pub.events[1:] {
					if e.entity.FieldsData["stamina"] != tt.wantServed {
						t.Errorf("%s announced stamina %v, want %v", e.entityID, e.entity.FieldsData["stamina"], tt.wantServed)
					}
				}
			}
		})
	}
}

// Tying and untying change what a companion is served even when its owner
// did not move, so each is announced.
func TestTieAndUntieAnnounceCompanion(t *testing.T) {
	// The tie rules need addons, types and owners wired; the announcement is
	// the part under test, so call it the way TieCompanion does.
	hero := &Entity{ID: "hero", CampaignID: "c1", FieldsData: map[string]any{"class": "Beastheart", "stamina_max": float64(30)}}
	hawk := &Entity{ID: "hawk", CampaignID: "c1", FieldsData: map[string]any{"stamina": float64(10)}}
	repo := &mockEntityRepo{findByIDFn: func(_ context.Context, id string) (*Entity, error) {
		e := *hawk
		if id == "hero" {
			e = *hero
		}
		return &e, nil
	}}
	svc := NewEntityService(repo, &mockEntityTypeRepo{}, &mockPermissionRepo{}).(*entityService)
	pub := &capturingEntityEventPublisher{}
	svc.SetEventPublisher(pub)
	store := &followStore{fakeCompanionStore: newFakeCompanions(map[string]string{"hawk": "hero"}),
		heroes: map[string]map[string]any{"hero": hero.FieldsData}}
	svc.SetCompanionStore(store)
	svc.SetCompanionFollow(staticFollowRules{"c1": beastheartRules})

	svc.announceFollowed(context.Background(), "hawk")
	if len(pub.events) != 1 || pub.events[0].entity.FieldsData["stamina"] != float64(30) {
		t.Fatalf("tied: %+v, want one event serving 30", pub.events)
	}
	delete(store.links, "hawk")
	svc.announceFollowed(context.Background(), "hawk")
	if len(pub.events) != 2 || pub.events[1].entity.FieldsData["stamina"] != float64(10) {
		t.Fatalf("untied: %+v, want a second event serving the stored 10", pub.events)
	}
}

// countingHeroStore counts HeroFieldsOf calls, the query behind every served
// read, and the ids each one carried.
type countingHeroStore struct {
	*followStore
	calls [][]string
}

func (c *countingHeroStore) HeroFieldsOf(ctx context.Context, ids []string) (map[string]map[string]any, error) {
	c.calls = append(c.calls, ids)
	return c.followStore.HeroFieldsOf(ctx, ids)
}

// A list of N pages costs one hero query whatever N is, and none at all when
// the campaign's system declares no rule.
func TestListReadIssuesOneHeroQuery(t *testing.T) {
	ctx := context.Background()
	for _, tt := range []struct {
		name      string
		n         int
		rules     map[string][]CompanionFollowRule
		wantCalls int
	}{
		{"one companion", 1, map[string][]CompanionFollowRule{"c1": beastheartRules}, 1},
		{"many companions", 40, map[string][]CompanionFollowRule{"c1": beastheartRules}, 1},
		{"no rule applies", 40, nil, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var page []Entity
			links := map[string]string{}
			for i := 0; i < tt.n; i++ {
				id := fmt.Sprintf("comp-%d", i)
				page = append(page, Entity{ID: id, CampaignID: "c1", FieldsData: map[string]any{"stamina": float64(10)}})
				links[id] = "hero"
			}
			repo := &mockEntityRepo{listByCampaignFn: func(context.Context, string, []int, int, string, ListOptions) ([]Entity, int, error) {
				return page, len(page), nil
			}}
			svc := NewEntityService(repo, &mockEntityTypeRepo{}, &mockPermissionRepo{})
			store := &countingHeroStore{followStore: &followStore{
				fakeCompanionStore: newFakeCompanions(links),
				heroes:             map[string]map[string]any{"hero": {"class": "Beastheart", "stamina_max": float64(41)}},
			}}
			svc.SetCompanionStore(store)
			r := NewCompanionFollowReader(svc, staticFollowRules(tt.rules))

			list, _, err := r.List(ctx, "c1", 0, 3, "u", ListOptions{})
			if err != nil || len(list) != tt.n {
				t.Fatalf("got %d pages, err %v", len(list), err)
			}
			if len(store.calls) != tt.wantCalls {
				t.Fatalf("HeroFieldsOf called %d times, want %d", len(store.calls), tt.wantCalls)
			}
			if tt.wantCalls == 1 {
				if len(store.calls[0]) != tt.n {
					t.Errorf("the one query carried %d ids, want %d", len(store.calls[0]), tt.n)
				}
				if list[tt.n-1].FieldsData["stamina"] != float64(41) {
					t.Errorf("last page served %v, want 41", list[tt.n-1].FieldsData["stamina"])
				}
			}
		})
	}
}

// TestDropFollowedFields pins that DropFollowedFields never changes the patch
// it is given and leaves a write through when the hero cannot be read as a match.
func TestDropFollowedFields(t *testing.T) {
	ctx := context.Background()
	stub := newFollowStub()
	r := NewCompanionFollowReader(stub, staticFollowRules{"c1": beastheartRules}).(FollowedFieldDropper)
	patch := map[string]any{"stamina": float64(99), "winded": float64(3), "speed": float64(6)}
	got, err := r.DropFollowedFields(ctx, "hawk", patch)
	if err != nil || !reflect.DeepEqual(got, map[string]any{"speed": float64(6)}) {
		t.Errorf("tied Beastheart: got %v, %v", got, err)
	}
	if len(patch) != 3 {
		t.Error("the caller's patch was modified")
	}
	for _, id := range []string{"wolf", "tavern"} {
		if got, _ := r.DropFollowedFields(ctx, id, patch); len(got) != 3 {
			t.Errorf("%s: got %v, want the patch untouched", id, got)
		}
	}
}
