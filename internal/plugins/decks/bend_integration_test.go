package decks

// The bend and the fight deal on the real tables: a bend effect stored in
// effects_json, a claimed copy moved and restored with the real conditional
// UPDATE (a pile copy gets a new id, so its restore is a deal by card), and a
// fightDeal setting stored and dealt from.
//
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/decks/ -run BendIntegration

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// anyStory records events of whatever campaign the scratch schema made.
type anyStory struct{ drawn, played []CardEvent }

func (a *anyStory) CardDrawn(_ context.Context, _ string, e CardEvent) { a.drawn = append(a.drawn, e) }
func (a *anyStory) CardPlayed(_ context.Context, _ string, e CardEvent) {
	a.played = append(a.played, e)
}

func (fx *dbFixture) bendService(b RollBender, st Story) Service {
	heroes := fakeHeroes{pages: map[string]Hero{
		fx.hero:  {ID: fx.hero, Name: "One", OwnerUserID: fx.tam},
		fx.hero2: {ID: fx.hero2, Name: "Two"},
	}}
	members := fakeMembers{list: []Member{
		{UserID: fx.owner, Role: 3, Director: true, JoinedAt: longAgo},
		{UserID: fx.tam, Role: 1, JoinedAt: longAgo},
	}}
	return NewService(fx.repo, heroes, members, WithRollBender(b), WithStory(st), WithRandom(firstPick))
}

func TestBendIntegration_StoredEffectPlayAndRestore(t *testing.T) {
	fx := newDBFixture(t)
	b := &fakeBender{}
	svc := fx.bendService(b, &anyStory{})
	dir := fx.director()
	tam := Viewer{UserID: fx.tam, MemberRole: 1, VisibilityRole: 1}
	d := fx.deck(t, "Fate")
	for _, c := range []CreateCardInput{
		{Name: "Used", Effects: EffectList{bendFx(BendEdge)}},
		{Name: "Loops", Fate: FateBack, Effects: EffectList{bendFx(BendReroll)}},
	} {
		if _, err := svc.CreateCard(bg, fx.campaign, d.ID, dir, c); err != nil {
			t.Fatal(err)
		}
	}
	used, loops := fx.cardNamed(t, d.ID, "Used"), fx.cardNamed(t, d.ID, "Loops")
	if !reflect.DeepEqual(used.Effects, []Effect{{Kind: EffectBend, How: BendEdge}}) {
		t.Fatalf("stored effects = %+v", used.Effects)
	}
	var raw string
	fx.scanOne(t, `SELECT effects_json FROM deck_cards WHERE id = ?`, []any{used.ID}, &raw)
	if raw != `[{"kind":"bend","how":"edge"}]` {
		t.Errorf("effects_json = %s", raw)
	}
	copyOf := func(card Card) Copy {
		cs, _ := fx.repo.ListCopies(fx.ctx, fx.campaign, d.ID)
		for _, c := range cs {
			if c.CardID == card.ID {
				return c
			}
		}
		t.Fatalf("no copy of %s", card.Name)
		return Copy{}
	}
	hand := func(c Copy) {
		fx.exec(t, `UPDATE deck_copies SET zone = 'hand', holder_entity_id = ?, face_up = 1, is_open = 0 WHERE id = ?`, fx.hero, c.ID)
	}
	u, l := copyOf(used), copyOf(loops)
	hand(u)
	hand(l)

	// A plain play of a fate card is refused and changes nothing.
	if _, err := svc.Act(bg, fx.campaign, d.ID, u.ID, "play", tam, ActInput{}); code(err) != 409 {
		t.Errorf("plain play: code %d, want 409", code(err))
	}
	// A bend lands: the card is used and the log says played.
	res, err := svc.Bend(bg, fx.campaign, d.ID, u.ID, tam, BendInput{RollID: "roll-1"})
	if err != nil || res.Bend == nil {
		t.Fatalf("bend: %+v %v", res, err)
	}
	if c, _, _ := fx.repo.GetCopy(fx.ctx, fx.campaign, d.ID, u.ID); c.Zone != ZoneUsed || c.HolderEntityID != "" {
		t.Errorf("the spent card = %+v", c)
	}
	// A refused bend of a card that goes back to the pile: it is dealt back to
	// the same hand, face up, from the pile it was returned to.
	b.fn = func(BendRequest) (*BentRoll, error) { return nil, apperror.NewConflict("That roll was already bent.") }
	if _, err := svc.Bend(bg, fx.campaign, d.ID, l.ID, tam, BendInput{RollID: "roll-1", Die: ptr(0)}); code(err) != 409 {
		t.Fatalf("refused bend: code %d (%v), want 409", code(err), err)
	}
	cs, _ := fx.repo.ListCopies(fx.ctx, fx.campaign, d.ID)
	held := 0
	for _, c := range cs {
		if c.CardID == loops.ID && c.Zone == ZoneHand && c.HolderEntityID == fx.hero && c.FaceUp {
			held++
		}
	}
	if held != 1 {
		t.Errorf("%d copies of the refused card are back in the hand, want 1", held)
	}
	// A failure of any other kind restores a used card the same way.
	b.fn = func(BendRequest) (*BentRoll, error) { return nil, errors.New("down") }
	u2 := copyOf(used)
	hand(u2)
	if _, err := svc.Bend(bg, fx.campaign, d.ID, u2.ID, tam, BendInput{RollID: "roll-1"}); code(err) != 500 {
		t.Fatalf("failed bend: code %d, want 500", code(err))
	}
	if c, _, _ := fx.repo.GetCopy(fx.ctx, fx.campaign, d.ID, u2.ID); c.Zone != ZoneHand || !c.FaceUp {
		t.Errorf("the card is in %s", c.Zone)
	}
	// A stranger's bend of that card is a 404.
	if _, err := svc.Bend(bg, fx.campaign, d.ID, u2.ID, Viewer{UserID: "u-other", MemberRole: 1, VisibilityRole: 1}, BendInput{RollID: "r"}); code(err) != 404 {
		t.Errorf("a stranger: code %d, want 404", code(err))
	}
}

func TestBendIntegration_FightDealOnRealTables(t *testing.T) {
	fx := newDBFixture(t)
	st := &anyStory{}
	svc := fx.bendService(&fakeBender{}, st)
	dir := fx.director()
	s := defaultSettings(KindEvent)
	s.FightDeal = 2
	d := Deck{ID: "deck-fight", CampaignID: fx.campaign, Name: "Fate", Kind: KindEvent, Settings: s, Look: defaultLook()}
	if err := fx.repo.CreateDeck(fx.ctx, d); err != nil {
		t.Fatal(err)
	}
	stored, _, _ := fx.repo.GetDeck(fx.ctx, fx.campaign, d.ID)
	if stored.Settings.FightDeal != 2 {
		t.Fatalf("stored fightDeal = %d", stored.Settings.FightDeal)
	}
	fx.card(t, d, "Fate card", 3)
	n, err := svc.DealForFight(bg, fx.campaign, []string{fx.hero, fx.hero2}, dir)
	if err != nil {
		t.Fatal(err)
	}
	// Three copies, two heroes wanting two each: three are dealt, no error.
	if n != 3 {
		t.Errorf("dealt %d, want 3", n)
	}
	z := fx.zones(t, d)
	if z.Hand != 3 || z.Pile != 0 || z.Shown != 0 {
		t.Errorf("zones = %+v", z)
	}
	if len(st.drawn) != 3 {
		t.Errorf("card.drawn fired %d times, want 3", len(st.drawn))
	}
	if n, err := svc.DealForFight(bg, fx.campaign, []string{fx.hero, fx.hero2}, dir); err != nil || n != 0 {
		t.Errorf("a second deal: %d %v", n, err)
	}
}
