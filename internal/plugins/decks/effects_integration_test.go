package decks

// The effects SQL (deck_cards.effects_json, deck_effect_plays) is hand-written,
// and the fakes the service tests use prove nothing about it. This runs it on a
// migrated scratch schema; it skips when CHRONICLE_TEST_DB_DSN is unset.
//
//	CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./internal/plugins/decks/ -run EffectIntegration

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// effectsService is the real repository under the real service, with the fake
// character sheet standing in for the entities plugin.
func (fx *dbFixture) effectsService() Service {
	heroes := fakeHeroes{pages: map[string]Hero{
		fx.hero:  {ID: fx.hero, Name: "One", OwnerUserID: fx.tam},
		fx.hero2: {ID: fx.hero2, Name: "Two"},
	}}
	members := fakeMembers{list: []Member{
		{UserID: fx.owner, Role: 3, Director: true, JoinedAt: longAgo},
		{UserID: fx.tam, Role: 1, JoinedAt: longAgo},
	}}
	return NewService(fx.repo, heroes, members, WithHeroSheet(newFakeSheet()), WithEffectPlays(NewEffectPlays(fx.db)), WithRandom(firstPick))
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

// A card's effects survive the column: created, kept when an edit does not
// carry them, cleared by [] and null, replaced by a list, and the label the
// server filled is stored with them.
func TestEffectIntegration_CardEffectsRoundTrip(t *testing.T) {
	fx := newDBFixture(t)
	svc := fx.effectsService()
	dir := fx.director()
	d := fx.deck(t, "Boons")
	want := []Effect{
		{Kind: EffectNumber, Field: "stamina_current", Label: "Current Stamina", By: 5},
		{Kind: EffectCondition, Field: "conditions_json", Label: "Conditions", Value: "dazed"},
	}
	if _, err := svc.CreateCard(bg, fx.campaign, d.ID, dir, CreateCardInput{Name: "Tonic", Effects: EffectList{
		{Kind: EffectNumber, Field: "stamina_current", By: 5}, {Kind: EffectCondition, Field: "conditions_json", Value: "dazed"}}}); err != nil {
		t.Fatal(err)
	}
	card := fx.cardNamed(t, d.ID, "Tonic")
	if !reflect.DeepEqual(card.Effects, want) {
		t.Fatalf("created effects = %+v, want %+v", card.Effects, want)
	}

	steps := []struct {
		name string
		in   UpdateCardInput
		want []Effect
	}{
		{"absent keeps", UpdateCardInput{Words: patch.Of("new words")}, want},
		{"replace", UpdateCardInput{Effects: patch.Of(EffectList{{Kind: EffectNumber, Field: "surges", By: -2}})},
			[]Effect{{Kind: EffectNumber, Field: "surges", Label: "Surges", By: -2}}},
		{"empty clears", UpdateCardInput{Effects: patch.Of(EffectList{})}, nil},
		{"replace again", UpdateCardInput{Effects: patch.Of(EffectList{{Kind: EffectCondition, Field: "conditions_json", Value: "prone"}})},
			[]Effect{{Kind: EffectCondition, Field: "conditions_json", Label: "Conditions", Value: "prone"}}},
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
		// A cleared list is NULL, not the text "null" or "[]".
		var raw *string
		fx.scanOne(t, `SELECT effects_json FROM deck_cards WHERE id = ?`, []any{card.ID}, &raw)
		if len(s.want) == 0 && raw != nil {
			t.Errorf("%s: effects_json = %q, want NULL", s.name, *raw)
		}
	}
}

// Keeping a card in another deck and copying a whole deck both carry the
// stored effects.
func TestEffectIntegration_KeepAndDeckCopyCarryEffects(t *testing.T) {
	fx := newDBFixture(t)
	svc := fx.effectsService()
	dir := fx.director()
	src, dst := fx.deck(t, "Src"), fx.deck(t, "Dst")
	if _, err := svc.CreateCard(bg, fx.campaign, src.ID, dir, CreateCardInput{Name: "Ember", Copies: ptr(1), Effects: EffectList{
		{Kind: EffectNumber, Field: "stamina_current", By: 5}, {Kind: EffectCondition, Field: "conditions_json", Value: "dazed"}}}); err != nil {
		t.Fatal(err)
	}
	card := fx.cardNamed(t, src.ID, "Ember")
	want := card.Effects
	if len(want) != 2 {
		t.Fatalf("source effects = %+v", want)
	}

	copies, _ := fx.repo.ListCopies(fx.ctx, fx.campaign, src.ID)
	fx.exec(t, `UPDATE deck_copies SET zone = 'hand', holder_entity_id = ?, face_up = 1, is_open = 1 WHERE id = ?`, fx.hero, copies[0].ID)
	if _, err := svc.Act(bg, fx.campaign, src.ID, copies[0].ID, "keep", dir, ActInput{TargetDeckID: dst.ID}); err != nil {
		t.Fatalf("keep: %v", err)
	}
	if kept := fx.cardNamed(t, dst.ID, "Ember"); !reflect.DeepEqual(kept.Effects, want) {
		t.Errorf("kept effects = %+v, want %+v", kept.Effects, want)
	}

	// A second keep merges into the existing card and leaves its effects as is.
	if got := fx.cardNamed(t, src.ID, "Ember"); !reflect.DeepEqual(got.Effects, want) {
		t.Errorf("source effects changed by keep: %+v", got.Effects)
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
	if dup := fx.cardNamed(t, copyID, "Ember"); !reflect.DeepEqual(dup.Effects, want) {
		t.Errorf("copied deck effects = %+v, want %+v", dup.Effects, want)
	}
}

// A card on the table carries its effects on its face, read through the join
// that ListTable does.
func TestEffectIntegration_TableFaceCarriesEffects(t *testing.T) {
	fx := newDBFixture(t)
	d := fx.deck(t, "Table")
	c := Card{ID: uuid.NewString(), DeckID: d.ID, CampaignID: fx.campaign, Name: "Flare", Copies: 1,
		Effects: []Effect{{Kind: EffectNumber, Field: "surges", Label: "Surges", By: 1}}}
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

// ---- deck_effect_plays -----------------------------------------------------

func (fx *dbFixture) play(deckID, hero, copyID string) EffectPlay {
	return EffectPlay{ID: uuid.NewString(), CampaignID: fx.campaign, DeckID: deckID, CardID: uuid.NewString(), CardName: "Tonic",
		CopyID: copyID, HeroID: hero, PlayedBy: fx.tam, LeftZone: ZonePlay, LeftHolderEntityID: "",
		Applied: []Applied{
			{Kind: EffectNumber, Field: "stamina_current", Label: "Current Stamina", From: 10, To: 15},
			{Kind: EffectCondition, Field: "conditions_json", Label: "Conditions", Condition: "dazed", Already: true},
		}}
}

// age moves a play's created_at into the past.
func (fx *dbFixture) age(t *testing.T, id string, by time.Duration) {
	t.Helper()
	fx.exec(t, `UPDATE deck_effect_plays SET created_at = NOW() - INTERVAL ? SECOND WHERE id = ?`, int64(by.Seconds()), id)
}

func (fx *dbFixture) playRows(t *testing.T) int {
	t.Helper()
	var n int
	fx.scanOne(t, `SELECT COUNT(*) FROM deck_effect_plays`, nil, &n)
	return n
}

func TestEffectIntegration_PlaysRecordAndGet(t *testing.T) {
	fx := newDBFixture(t)
	plays := NewEffectPlays(fx.db)
	d := fx.deck(t, "D")
	p := fx.play(d.ID, fx.hero, uuid.NewString())
	p.LeftHolderEntityID = fx.hero
	if err := plays.Record(fx.ctx, p); err != nil {
		t.Fatal(err)
	}
	got, ok, err := plays.Get(fx.ctx, fx.campaign, p.ID)
	if err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}
	if !reflect.DeepEqual(got.Applied, p.Applied) || got.CardName != "Tonic" || got.HeroID != fx.hero || got.CopyID != p.CopyID ||
		got.LeftZone != ZonePlay || got.LeftHolderEntityID != fx.hero || got.PlayedBy != fx.tam ||
		got.UndoneAt != nil || got.UndoneBy != "" || got.CreatedAt.IsZero() {
		t.Errorf("got %+v, want %+v", got, p)
	}
	// A play with no holder reads back as "" (NULL), not a fake id.
	q := fx.play(d.ID, fx.hero, uuid.NewString())
	if err := plays.Record(fx.ctx, q); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := plays.Get(fx.ctx, fx.campaign, q.ID); got.LeftHolderEntityID != "" {
		t.Errorf("holder = %q", got.LeftHolderEntityID)
	}
	if _, ok, err := plays.Get(fx.ctx, fx.campaign, uuid.NewString()); ok || err != nil {
		t.Errorf("unknown id: ok=%v err=%v", ok, err)
	}
}

func TestEffectIntegration_PlaysListWindowOrderAndScope(t *testing.T) {
	fx := newDBFixture(t)
	plays := NewEffectPlays(fx.db)
	d := fx.deck(t, "D")
	rec := func(hero string, age time.Duration) EffectPlay {
		p := fx.play(d.ID, hero, uuid.NewString())
		if err := plays.Record(fx.ctx, p); err != nil {
			t.Fatal(err)
		}
		fx.age(t, p.ID, age)
		return p
	}
	oldest := rec(fx.hero, 3*time.Hour)
	newest := rec(fx.hero, time.Minute)
	middle := rec(fx.hero, time.Hour)
	stale := rec(fx.hero, 13*time.Hour)
	undone := rec(fx.hero, 2*time.Minute)
	if ok, err := plays.Claim(fx.ctx, fx.campaign, undone.ID, fx.tam); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	other := rec(fx.hero2, time.Minute)

	got, err := plays.List(fx.ctx, fx.campaign, fx.hero, effectWindow)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range got {
		ids = append(ids, p.ID)
	}
	if want := []string{newest.ID, middle.ID, oldest.ID}; !reflect.DeepEqual(ids, want) {
		t.Errorf("list = %v, want newest first %v (not %s stale, %s undone, %s other hero)", ids, want, stale.ID, undone.ID, other.ID)
	}

	// The same hero id in another campaign sees nothing.
	if got, _ := plays.List(fx.ctx, uuid.NewString(), fx.hero, effectWindow); len(got) != 0 {
		t.Errorf("another campaign listed %d plays", len(got))
	}
	if got, _ := plays.List(fx.ctx, fx.campaign, fx.hero2, effectWindow); len(got) != 1 || got[0].ID != other.ID {
		t.Errorf("hero2 list = %+v", got)
	}
}

func TestEffectIntegration_PlaysClaimOnceAndRelease(t *testing.T) {
	fx := newDBFixture(t)
	plays := NewEffectPlays(fx.db)
	d := fx.deck(t, "D")
	p := fx.play(d.ID, fx.hero, uuid.NewString())
	if err := plays.Record(fx.ctx, p); err != nil {
		t.Fatal(err)
	}
	if ok, err := plays.Claim(fx.ctx, fx.campaign, p.ID, fx.tam); err != nil || !ok {
		t.Fatalf("first claim: %v %v", ok, err)
	}
	if ok, err := plays.Claim(fx.ctx, fx.campaign, p.ID, fx.owner); err != nil || ok {
		t.Fatalf("second claim: ok=%v err=%v, want a lost race", ok, err)
	}
	got, _, _ := plays.Get(fx.ctx, fx.campaign, p.ID)
	if got.UndoneAt == nil || got.UndoneBy != fx.tam {
		t.Errorf("claimed row = %+v", got)
	}
	if err := plays.Release(fx.ctx, fx.campaign, p.ID); err != nil {
		t.Fatal(err)
	}
	got, _, _ = plays.Get(fx.ctx, fx.campaign, p.ID)
	if got.UndoneAt != nil || got.UndoneBy != "" {
		t.Errorf("released row = %+v", got)
	}
	if ok, _ := plays.Claim(fx.ctx, fx.campaign, p.ID, fx.owner); !ok {
		t.Error("a released play could not be claimed again")
	}
	// A claim from another campaign touches nothing.
	q := fx.play(d.ID, fx.hero, uuid.NewString())
	_ = plays.Record(fx.ctx, q)
	if ok, _ := plays.Claim(fx.ctx, uuid.NewString(), q.ID, fx.tam); ok {
		t.Error("claimed a play through another campaign")
	}
}

func TestEffectIntegration_PlaysForCopy(t *testing.T) {
	fx := newDBFixture(t)
	plays := NewEffectPlays(fx.db)
	d := fx.deck(t, "D")
	cp := uuid.NewString()
	older, newer := fx.play(d.ID, fx.hero, cp), fx.play(d.ID, fx.hero, cp)
	for _, p := range []EffectPlay{older, newer} {
		if err := plays.Record(fx.ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	fx.age(t, older.ID, time.Hour)
	// Undone or not: the newest one is found.
	_, _ = plays.Claim(fx.ctx, fx.campaign, newer.ID, fx.tam)
	got, ok, err := plays.ForCopy(fx.ctx, fx.campaign, cp, effectWindow)
	if err != nil || !ok || got.ID != newer.ID {
		t.Fatalf("for copy = %+v ok=%v err=%v, want %s", got, ok, err, newer.ID)
	}
	if _, ok, _ := plays.ForCopy(fx.ctx, uuid.NewString(), cp, effectWindow); ok {
		t.Error("another campaign found the play")
	}
	if _, ok, _ := plays.ForCopy(fx.ctx, fx.campaign, uuid.NewString(), effectWindow); ok {
		t.Error("another copy found the play")
	}
	fx.age(t, newer.ID, 13*time.Hour)
	fx.age(t, older.ID, 14*time.Hour)
	if _, ok, _ := plays.ForCopy(fx.ctx, fx.campaign, cp, effectWindow); ok {
		t.Error("a play outside the window was found")
	}
}

// Recording prunes the same hero's rows past the keep window and no others.
func TestEffectIntegration_RecordPrunesOldPlaysOfThatHeroOnly(t *testing.T) {
	fx := newDBFixture(t)
	plays := NewEffectPlays(fx.db)
	d := fx.deck(t, "D")
	// Every row is recorded first and aged after, since each Record prunes.
	ancient, recent, otherAncient := fx.play(d.ID, fx.hero, uuid.NewString()), fx.play(d.ID, fx.hero, uuid.NewString()), fx.play(d.ID, fx.hero2, uuid.NewString())
	for _, p := range []EffectPlay{ancient, recent, otherAncient} {
		if err := plays.Record(fx.ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	fx.age(t, ancient.ID, effectsKept+time.Hour)
	fx.age(t, recent.ID, effectsKept-time.Hour)
	fx.age(t, otherAncient.ID, effectsKept+time.Hour)
	if _, ok, _ := plays.Get(fx.ctx, fx.campaign, ancient.ID); !ok {
		t.Fatal("nothing prunes until a new play is written")
	}
	if err := plays.Record(fx.ctx, fx.play(d.ID, fx.hero, uuid.NewString())); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := plays.Get(fx.ctx, fx.campaign, ancient.ID); ok {
		t.Error("an old play of the same hero survived")
	}
	if _, ok, _ := plays.Get(fx.ctx, fx.campaign, recent.ID); !ok {
		t.Error("a play inside the window was pruned")
	}
	if _, ok, _ := plays.Get(fx.ctx, fx.campaign, otherAncient.ID); !ok {
		t.Error("another hero's old play was pruned")
	}
}

// Deleting a deck takes its plays with it; plays of another deck stay.
func TestEffectIntegration_DeckDeleteCascadesPlays(t *testing.T) {
	fx := newDBFixture(t)
	plays := NewEffectPlays(fx.db)
	gone, kept := fx.deck(t, "Gone"), fx.deck(t, "Kept")
	for _, d := range []Deck{gone, gone, kept} {
		if err := plays.Record(fx.ctx, fx.play(d.ID, fx.hero, uuid.NewString())); err != nil {
			t.Fatal(err)
		}
	}
	if err := fx.repo.DeleteDeck(fx.ctx, fx.campaign, gone.ID); err != nil {
		t.Fatal(err)
	}
	if n := fx.playRows(t); n != 1 {
		t.Errorf("%d plays left, want 1", n)
	}
}

// The service on the real tables: a play from a hand applies, records, can be
// undone once, and the card goes back to the hand.
func TestEffectIntegration_ServicePlayUndoOnRealTables(t *testing.T) {
	fx := newDBFixture(t)
	svc := fx.effectsService()
	dir := fx.director()
	tam := Viewer{UserID: fx.tam, MemberRole: 1, VisibilityRole: 1}
	d := fx.deck(t, "Boons")
	if _, err := svc.CreateCard(bg, fx.campaign, d.ID, dir, CreateCardInput{Name: "Tonic", Copies: ptr(2),
		Effects: EffectList{{Kind: EffectNumber, Field: "surges", By: 2}}}); err != nil {
		t.Fatal(err)
	}
	copies, _ := fx.repo.ListCopies(fx.ctx, fx.campaign, d.ID)
	fx.exec(t, `UPDATE deck_copies SET zone = 'hand', holder_entity_id = ?, face_up = 1, is_open = 1 WHERE id = ?`, fx.hero, copies[0].ID)
	// A second copy stays in Tam's hand, so the deck is still open to Tam once the first is played.
	fx.exec(t, `UPDATE deck_copies SET zone = 'hand', holder_entity_id = ?, face_up = 1, is_open = 1 WHERE id = ?`, fx.hero, copies[1].ID)
	res, err := svc.Act(bg, fx.campaign, d.ID, copies[0].ID, "play", tam, ActInput{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Effect == nil || res.Effect.ID == "" || res.Effect.Failed != "" {
		t.Fatalf("effect reply = %+v", res.Effect)
	}
	listed, err := svc.EffectPlays(bg, fx.campaign, fx.hero, tam)
	if err != nil || len(listed.Plays) != 1 || listed.Plays[0].ID != res.Effect.ID {
		t.Fatalf("listed = %+v err=%v", listed, err)
	}
	if _, err := svc.EffectPlays(bg, fx.campaign, fx.hero2, tam); code(err) != 404 {
		t.Errorf("a stranger's hero: code %d, want 404", code(err))
	}
	undo, err := svc.UndoEffect(bg, fx.campaign, res.Effect.ID, tam)
	if err != nil {
		t.Fatal(err)
	}
	if !undo.CardBack {
		t.Errorf("undo = %+v, want the card back", undo)
	}
	if c, _, _ := fx.repo.GetCopy(fx.ctx, fx.campaign, d.ID, copies[0].ID); c.Zone != ZoneHand || c.HolderEntityID != fx.hero {
		t.Errorf("copy after undo = %+v", c)
	}
	if _, err := svc.UndoEffect(bg, fx.campaign, res.Effect.ID, tam); code(err) != 409 {
		t.Errorf("second undo: code %d, want 409", code(err))
	}
	if listed, _ := svc.EffectPlays(bg, fx.campaign, fx.hero, tam); len(listed.Plays) != 0 {
		t.Errorf("an undone play is still listed: %+v", listed)
	}
}
