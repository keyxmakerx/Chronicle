package decks

// A fate card's bend is stored in deck_cards.effects_json by hand-written SQL,
// and the fakes the service tests use prove nothing about it. This runs it on a
// migrated scratch schema; it skips when CHRONICLE_TEST_DB_DSN is unset. A
// number or a condition is not stored here at all (it is a Homebrew rule), which
// the last test pins on the real column.
//
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/decks/ -run EffectIntegration

import (
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// effectsService is the real repository under the real service, with the fake
// card rules standing in for the Workshop.
func (fx *dbFixture) effectsService() (Service, *fakeRules) {
	heroes := fakeHeroes{pages: map[string]Hero{
		fx.hero:  {ID: fx.hero, Name: "One", OwnerUserID: fx.tam},
		fx.hero2: {ID: fx.hero2, Name: "Two"},
	}}
	members := fakeMembers{list: []Member{
		{UserID: fx.owner, Role: 3, Director: true, JoinedAt: longAgo},
		{UserID: fx.tam, Role: 1, JoinedAt: longAgo},
	}}
	rules := newFakeRules()
	return NewService(fx.repo, heroes, members, WithCardRules(rules), WithRandom(firstPick)), rules
}

func (fx *dbFixture) scanOne(t *testing.T, q string, args []any, dest any) {
	t.Helper()
	if err := fx.db.QueryRow(q, args...).Scan(dest); err != nil {
		t.Fatalf("query %q: %v", q, err)
	}
}

func (fx *dbFixture) director() Viewer {
	return Viewer{UserID: fx.owner, MemberRole: 3, VisibilityRole: 3, Director: true}
}

// storedCard reads a card back through the repository.
func (fx *dbFixture) storedCard(t *testing.T, deckID, cardID string) Card {
	t.Helper()
	cards, err := fx.repo.ListCards(fx.ctx, fx.campaign, deckID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cards {
		if c.ID == cardID {
			return c
		}
	}
	t.Fatalf("card %s not found in deck", cardID)
	return Card{}
}

func (fx *dbFixture) cardNamed(t *testing.T, deckID, name string) Card {
	t.Helper()
	cards, err := fx.repo.ListCards(fx.ctx, fx.campaign, deckID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cards {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no card named %q", name)
	return Card{}
}

// A bend survives the column: created, kept when an edit does not carry it,
// replaced, and cleared by [] and null to NULL.
func TestEffectIntegration_BendRoundTrip(t *testing.T) {
	fx := newDBFixture(t)
	svc, _ := fx.effectsService()
	dir := fx.director()
	d := fx.deck(t, "Fate")
	want := []Effect{{Kind: EffectBend, How: BendEdge}}
	if _, err := svc.CreateCard(bg, fx.campaign, d.ID, dir, CreateCardInput{Name: "Luck", Effects: EffectList{{Kind: EffectBend, How: BendEdge}}}); err != nil {
		t.Fatal(err)
	}
	card := fx.cardNamed(t, d.ID, "Luck")
	if !reflect.DeepEqual(card.Effects, want) {
		t.Fatalf("created effects = %+v, want %+v", card.Effects, want)
	}
	steps := []struct {
		name string
		in   UpdateCardInput
		want []Effect
	}{
		{"absent keeps", UpdateCardInput{Words: patch.Of("new words")}, want},
		{"replace", UpdateCardInput{Effects: patch.Of(EffectList{{Kind: EffectBend, How: BendReroll}})}, []Effect{{Kind: EffectBend, How: BendReroll}}},
		{"empty clears", UpdateCardInput{Effects: patch.Of(EffectList{})}, nil},
		{"replace again", UpdateCardInput{Effects: patch.Of(EffectList{{Kind: EffectBend, How: BendEdge}})}, want},
		{"null clears", UpdateCardInput{Effects: patch.Null[EffectList]()}, nil},
	}
	for _, s := range steps {
		if _, err := svc.UpdateCard(bg, fx.campaign, d.ID, card.ID, dir, s.in); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		got := fx.storedCard(t, d.ID, card.ID)
		if !reflect.DeepEqual(got.Effects, s.want) {
			t.Errorf("%s: effects = %+v, want %+v", s.name, got.Effects, s.want)
		}
		var raw *string
		fx.scanOne(t, `SELECT effects_json FROM deck_cards WHERE id = ?`, []any{card.ID}, &raw)
		if len(s.want) == 0 && raw != nil {
			t.Errorf("%s: effects_json = %q, want NULL", s.name, *raw)
		}
	}
}

// A sheet effect never reaches the column: the card is stored with NULL and the
// rule holds the effect. Keeping the card in another deck and copying a deck
// carry the bend as stored and the rule through the seam.
func TestEffectIntegration_SheetEffectsStayOutOfTheColumnAndFollowKeepAndCopy(t *testing.T) {
	fx := newDBFixture(t)
	svc, rules := fx.effectsService()
	dir := fx.director()
	src, dst := fx.deck(t, "Src"), fx.deck(t, "Dst")
	if _, err := svc.CreateCard(bg, fx.campaign, src.ID, dir, CreateCardInput{Name: "Ember", Copies: ptr(1), Effects: EffectList{
		{Kind: EffectNumber, Field: "stamina_current", By: 5}, {Kind: EffectCondition, Field: "conditions_json", Value: "dazed"}}}); err != nil {
		t.Fatal(err)
	}
	card := fx.cardNamed(t, src.ID, "Ember")
	var raw *string
	fx.scanOne(t, `SELECT effects_json FROM deck_cards WHERE id = ?`, []any{card.ID}, &raw)
	if raw != nil || len(card.Effects) != 0 {
		t.Fatalf("a sheet effect was stored in the column: %v %+v", raw, card.Effects)
	}
	if len(rules.rules[card.ID].Effects) != 2 {
		t.Fatalf("rule = %+v", rules.rules[card.ID])
	}

	copies, _ := fx.repo.ListCopies(fx.ctx, fx.campaign, src.ID)
	fx.exec(t, `UPDATE deck_copies SET zone = 'hand', holder_entity_id = ?, face_up = 1, is_open = 1 WHERE id = ?`, fx.hero, copies[0].ID)
	if _, err := svc.Act(bg, fx.campaign, src.ID, copies[0].ID, "keep", dir, ActInput{TargetDeckID: dst.ID}); err != nil {
		t.Fatalf("keep: %v", err)
	}
	kept := fx.cardNamed(t, dst.ID, "Ember")
	if len(rules.rules[kept.ID].Effects) != 2 || rules.rules[kept.ID].Deck != "Dst" {
		t.Errorf("kept card rule = %+v", rules.rules[kept.ID])
	}

	_, rep, err := svc.CreateFrom(bg, fx.campaign, dir, CreateFromInput{Name: "Copy", Kind: KindEvent, DeckID: src.ID})
	if err != nil {
		t.Fatalf("create_from: %v", err)
	}
	if rep.Made != 1 {
		t.Fatalf("report = %+v", rep)
	}
	var copyID string
	fx.scanOne(t, `SELECT id FROM decks WHERE campaign_id = ? AND name = 'Copy'`, []any{fx.campaign}, &copyID)
	dup := fx.cardNamed(t, copyID, "Ember")
	if len(rules.rules[dup.ID].Effects) != 2 || rules.rules[dup.ID].Deck != "Copy" {
		t.Errorf("copied deck rule = %+v", rules.rules[dup.ID])
	}
}

// A card on the table carries its bend on its face, read through the join
// that ListTable does.
func TestEffectIntegration_TableFaceCarriesTheBend(t *testing.T) {
	fx := newDBFixture(t)
	d := fx.deck(t, "Table")
	c := Card{ID: uuid.NewString(), DeckID: d.ID, CampaignID: fx.campaign, Name: "Flare", Copies: 1,
		Effects: []Effect{{Kind: EffectBend, How: BendEdge}}}
	if err := fx.repo.CreateCard(fx.ctx, c); err != nil {
		t.Fatal(err)
	}
	copies, _ := fx.repo.ListCopies(fx.ctx, fx.campaign, d.ID)
	fx.exec(t, `UPDATE deck_copies SET zone = 'play', holder_entity_id = NULL, face_up = 1 WHERE id = ?`, copies[0].ID)
	rows, err := fx.repo.ListTable(fx.ctx, fx.campaign)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || !reflect.DeepEqual(rows[0].Face.Effects, c.Effects) {
		t.Errorf("table rows = %+v", rows)
	}
}
