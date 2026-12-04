package app

// decks_card_rules_integration_test.go plays a card that says what it does,
// end to end: the real decks service and its tables, the Homebrew Workshop's
// store and runs, the real entities service for the hero's sheet, and the
// adapters between them. The card's effect is a Workshop rule, so a play is a
// move that sets off a rule, which changes the sheet and can be undone. Skipped
// under -short and without a database.

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"reflect"
	"sort"
	"strconv"
	"sync"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

// Draw Steel's play fields in miniature: a counter bounded by another field, and
// a list of conditions.
const effectsHeroFields = `[
 {"key":"stamina_current","label":"Stamina","type":"number","play":{"edit":"owner","kind":"counter","min":-20,"max_field":"stamina_max"}},
 {"key":"stamina_max","label":"Max stamina","type":"number"},
 {"key":"conditions_json","label":"Conditions","type":"text","play":{"edit":"owner","kind":"conditions","options":["dazed","prone","bleeding"]}}
]`

type effectsWorld struct {
	t        *testing.T
	camp     string
	hero     string
	owner    string
	tam      string
	ents     entities.EntityService
	svc      decks.Service
	hb       homebrew.Service
	rules    *decksCardRules
	dir      decks.Viewer
	player   decks.Viewer
	stranger decks.Viewer
	hbTam    homebrew.Viewer
	hbOther  homebrew.Viewer
	hbDir    homebrew.Viewer
	deck     string
	db       *sql.DB
}

func newDecksEffectsWorld(t *testing.T, sheet string) *effectsWorld {
	t.Helper()
	if testing.Short() {
		t.Skip("DB integration test")
	}
	plugin := func(slug string, fsys fs.FS) dbtest.PluginMigrations {
		sub, err := fs.Sub(fsys, database.PluginMigrationsSubdir)
		if err != nil {
			t.Fatal(err)
		}
		return dbtest.PluginMigrations{Slug: slug, FS: sub}
	}
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_cardrules_", Plugins: []dbtest.PluginMigrations{
		plugin(decks.PluginSlug, decks.MigrationsFS), plugin(homebrew.PluginSlug, homebrew.MigrationsFS)}})
	w := &effectsWorld{t: t, db: db, camp: galleryTestUUID(t), owner: galleryTestUUID(t), tam: galleryTestUUID(t), hero: galleryTestUUID(t)}
	exec := func(q string, args ...any) { t.Helper(); mustGalleryExec(t, db, q, args...) }
	stranger := galleryTestUUID(t)
	for _, u := range []string{w.owner, w.tam, stranger} {
		exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'U', 'x')`, u, u+"@example.test")
	}
	exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Fx', ?, ?)`, w.camp, "c-"+w.camp[:8], w.owner)
	exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural, fields) VALUES (?, 'character', 'Character', 'Characters', ?)`, w.camp, effectsHeroFields)
	exec(`INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'owner'), (?, ?, 'player'), (?, ?, 'player')`,
		w.camp, w.owner, w.camp, w.tam, w.camp, stranger)
	exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, owner_user_id, playable, fields_data, created_at, updated_at)
		VALUES (?, ?, (SELECT id FROM entity_types WHERE campaign_id = ? AND slug = 'character'), 'Tam', ?, false, 'default', ?, ?, true, ?, NOW(), NOW())`,
		w.hero, w.camp, w.camp, "p-"+w.hero[:8], w.owner, w.tam, sheet)

	w.ents = entities.NewEntityService(entities.NewEntityRepository(db), entities.NewEntityTypeRepository(db), entities.NewEntityPermissionRepository(db))
	campSvc := campaigns.NewCampaignService(campaigns.NewCampaignRepository(db), trashUserFinder{}, nil, nil, "http://localhost")

	story := newDecksStory(func(context.Context, string) bool { return true })
	story.spawn = func(f func()) { f() }
	w.rules = &decksCardRules{sheet: w.ents}
	w.svc = decks.NewService(decks.NewRepository(db), &decksHeroAdapter{svc: w.ents}, &decksMemberAdapter{svc: campSvc},
		decks.WithRandom(func(int) int { return 0 }), decks.WithStory(story), decks.WithCardRules(w.rules))
	story.bindDecks(w.svc)

	reg := homebrew.NewRegistry()
	if err := registerDecksHomebrew(reg, story); err != nil {
		t.Fatal(err)
	}
	if err := registerSheetChange(reg, &sheetChange{svc: w.ents}); err != nil {
		t.Fatal(err)
	}
	w.hb = homebrew.NewService(homebrew.NewRepository(db), reg, nil, homebrew.NewRunStore(db),
		homebrew.WithPlayers(&homebrewScopePlayers{entities: w.ents}))
	story.bindHomebrew(w.hb)
	w.rules.bind(w.hb)

	w.dir = decks.Viewer{UserID: w.owner, MemberRole: 3, VisibilityRole: 3, Director: true}
	w.player = decks.Viewer{UserID: w.tam, MemberRole: 1, VisibilityRole: 1}
	w.stranger = decks.Viewer{UserID: stranger, MemberRole: 1, VisibilityRole: 1}
	w.hbDir = homebrew.Viewer{UserID: w.owner, Director: true, VisibilityRole: permissions.RoleOwner}
	w.hbTam = homebrew.Viewer{UserID: w.tam, VisibilityRole: 1}
	w.hbOther = homebrew.Viewer{UserID: stranger, VisibilityRole: 1}

	v, err := w.svc.Create(context.Background(), w.camp, w.dir, decks.CreateDeckInput{Name: "Boons", Kind: decks.KindHero, HolderEntityID: w.hero,
		Settings: &decks.SettingsInput{Arrives: ptrTo("up")}})
	if err != nil {
		t.Fatal(err)
	}
	w.deck = v.(decks.DirectorDeck).ID
	return w
}

// card makes a card with these effects and deals its copy to the hero's hand.
func (w *effectsWorld) card(name string, effects ...decks.Effect) (cardID, copyID string) {
	w.t.Helper()
	ctx := context.Background()
	one := 1
	v, err := w.svc.CreateCard(ctx, w.camp, w.deck, w.dir, decks.CreateCardInput{Name: name, Copies: &one, Effects: decks.EffectList(effects)})
	if err != nil {
		w.t.Fatalf("create card: %v", err)
	}
	for _, c := range v.(decks.DirectorDeck).Cards {
		if c.Name == name {
			cardID = c.ID
		}
	}
	res, err := w.svc.DealCard(ctx, w.camp, w.deck, w.dir, decks.DealCardInput{CardID: cardID, To: "hand", HeroID: w.hero})
	if err != nil {
		w.t.Fatalf("deal: %v", err)
	}
	return cardID, res.CopyID
}

func (w *effectsWorld) play(copyID string, by decks.Viewer) {
	w.t.Helper()
	if _, err := w.svc.Act(context.Background(), w.camp, w.deck, copyID, "play", by, decks.ActInput{}); err != nil {
		w.t.Fatalf("play: %v", err)
	}
}

// changes is the hero's recent undoable changes as a viewer reads them.
func (w *effectsWorld) changes(v homebrew.Viewer) (*homebrew.SheetChanges, error) {
	return w.hb.SheetChanges(context.Background(), w.camp, w.hero, v)
}

// sheet is the hero's stored play fields, conditions as a sorted list of names.
func (w *effectsWorld) sheet() (stamina, max float64, conds []string) {
	w.t.Helper()
	e, err := w.ents.GetByID(context.Background(), w.hero)
	if err != nil || e == nil {
		w.t.Fatalf("hero: %v", err)
	}
	num := func(k string) float64 {
		switch x := e.FieldsData[k].(type) {
		case float64:
			return x
		case int:
			return float64(x)
		case int64:
			return float64(x)
		case json.Number:
			f, _ := x.Float64()
			return f
		case string:
			f, _ := strconv.ParseFloat(x, 64)
			return f
		}
		return 0
	}
	if raw, ok := e.FieldsData["conditions_json"].(string); ok && raw != "" {
		var list []string
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			w.t.Fatalf("conditions %q: %v", raw, err)
		}
		conds = list
	}
	sort.Strings(conds)
	return num("stamina_current"), num("stamina_max"), conds
}

func (w *effectsWorld) zoneOf(copyID string) string {
	w.t.Helper()
	v, err := w.svc.Get(context.Background(), w.camp, w.deck, w.dir)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, c := range v.(decks.DirectorDeck).Copies {
		if c.ID == copyID {
			return c.Zone
		}
	}
	w.t.Fatalf("copy %s not found", copyID)
	return ""
}

func codeOf(err error) int {
	if err == nil {
		return 0
	}
	return apperror.SafeCode(err)
}

// A player plays a card with a number and a condition: the Homebrew rule saved
// for the card runs, the page's fields change and are clamped to the sheet's
// own bound, the run is listed for the hero's player, and one undo puts back
// the number and the added condition only. A second undo is a 409.
func TestCardRulePlayAndUndoOnTheRealSheet(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":17,"stamina_max":20,"conditions_json":"[\"prone\"]"}`)
	cardID, copyID := w.card("Tonic",
		decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 5},
		decks.Effect{Kind: decks.EffectCondition, Field: "conditions_json", Value: "dazed"})

	// The effect is a rule, in a recipe the Workshop shows and a Director owns.
	list, err := w.hb.List(ctx, w.camp, w.hbDir)
	if err != nil || len(list) != 1 || list[0].Name != "Card rules" || list[0].Marker != cardRulesMarker || list[0].Rules != 1 {
		t.Fatalf("recipes = %+v err=%v", list, err)
	}
	rec, _ := w.hb.Get(ctx, w.camp, list[0].ID, w.hbDir)
	if got := rec.Doc.Rules[0]; got.When.Event != "card.played" || got.Timing != homebrew.TimingNow || len(got.Then) != 1 || got.Then[0].Action != sheetChangeAction {
		t.Fatalf("rule = %+v", got)
	}
	// The card's own view reads it back.
	for _, c := range func() []decks.DirectorCard {
		v, _ := w.svc.Get(ctx, w.camp, w.deck, w.dir)
		return v.(decks.DirectorDeck).Cards
	}() {
		if c.ID == cardID && (len(c.Effects) != 2 || c.Effects[0].Label != "Stamina" || c.Effects[0].By != 5) {
			t.Fatalf("director card effects = %+v", c.Effects)
		}
	}

	w.play(copyID, w.player)
	if st, mx, conds := w.sheet(); st != 20 || mx != 20 || !reflect.DeepEqual(conds, []string{"dazed", "prone"}) {
		t.Fatalf("after play: stamina %v (max %v) conditions %v, want 20 clamped to the max and dazed+prone", st, mx, conds)
	}
	if z := w.zoneOf(copyID); z == decks.ZoneHand {
		t.Fatal("copy still in hand after the play")
	}
	// The run records whose move set it off.
	var by string
	if err := w.db.QueryRow(`SELECT created_by FROM homebrew_runs WHERE campaign_id = ? AND status = 'done'`, w.camp).Scan(&by); err != nil || by != w.tam {
		t.Fatalf("run created_by = %q (%v), want the player who played", by, err)
	}

	got, err := w.changes(w.hbTam)
	if err != nil || len(got.Changes) != 1 || !got.Changes[0].CanUndo || got.Changes[0].Source != "card: Tonic" {
		t.Fatalf("the owner's list = %+v err=%v", got, err)
	}
	line := got.Changes[0].Lines[0]
	if line != "Tam's Stamina 17 → 20" {
		t.Errorf("line = %q", line)
	}
	id := got.Changes[0].ID

	// Someone else's player reads no list and cannot undo, and that changes nothing.
	if _, err := w.changes(w.hbOther); codeOf(err) != 404 {
		t.Fatalf("stranger's list: %v, want 404", err)
	}
	if _, err := w.hb.Undo(ctx, w.camp, id, w.hbOther); codeOf(err) != 404 {
		t.Fatalf("stranger undo: %v, want 404", err)
	}
	if st, _, _ := w.sheet(); st != 20 {
		t.Fatalf("stamina %v after a refused undo", st)
	}

	if _, err := w.hb.Undo(ctx, w.camp, id, w.hbTam); err != nil {
		t.Fatal(err)
	}
	// Stamina went 17 to 20 (3 moved), so it returns to 17; the pre-existing
	// condition stays and only the added one comes off.
	if st, _, conds := w.sheet(); st != 17 || !reflect.DeepEqual(conds, []string{"prone"}) {
		t.Errorf("after undo: stamina %v conditions %v, want 17 and prone", st, conds)
	}
	if _, err := w.hb.Undo(ctx, w.camp, id, w.hbTam); codeOf(err) != 409 {
		t.Errorf("second undo: %v, want 409", err)
	}
	if st, _, conds := w.sheet(); st != 17 || !reflect.DeepEqual(conds, []string{"prone"}) {
		t.Errorf("a second undo changed the sheet: %v %v", st, conds)
	}
	if got, _ := w.changes(w.hbTam); len(got.Changes) != 0 {
		t.Errorf("an undone change is still listed: %+v", got.Changes)
	}
}

// Two presses of Undo at the same instant change the sheet once: one wins and
// the other is a 409.
func TestCardRuleUndoRaceChangesTheSheetOnce(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20}`)
	_, copyID := w.card("Tonic", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 5})
	w.play(copyID, w.player)
	got, _ := w.changes(w.hbDir)
	id := got.Changes[0].ID

	var wg sync.WaitGroup
	errs := make([]error, 6)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			v := w.hbTam
			if i%2 == 1 {
				v = w.hbDir
			}
			_, errs[i] = w.hb.Undo(ctx, w.camp, id, v)
		}(i)
	}
	wg.Wait()
	won, lost := 0, 0
	for _, err := range errs {
		switch codeOf(err) {
		case 0:
			won++
		case 409:
			lost++
		default:
			t.Errorf("unexpected: %v", err)
		}
	}
	if won != 1 || lost != len(errs)-1 {
		t.Fatalf("%d won, %d lost; want exactly one winner", won, lost)
	}
	if st, _, _ := w.sheet(); st != 10 {
		t.Errorf("stamina %v after racing undos, want 10 (taken back once)", st)
	}
}

// A condition the hero already had is left on by the undo, and a drop below the
// floor clamps to the sheet's min.
func TestCardRuleUndoLeavesAConditionThatWasAlreadyOn(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":-15,"stamina_max":20,"conditions_json":"[\"dazed\"]"}`)
	_, copyID := w.card("Blow",
		decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: -10},
		decks.Effect{Kind: decks.EffectCondition, Field: "conditions_json", Value: "dazed"})
	w.play(copyID, w.player)
	if st, _, conds := w.sheet(); st != -20 || !reflect.DeepEqual(conds, []string{"dazed"}) {
		t.Fatalf("after play: %v %v, want -20 (the min) and dazed", st, conds)
	}
	got, _ := w.changes(w.hbDir)
	if _, err := w.hb.Undo(ctx, w.camp, got.Changes[0].ID, w.hbDir); err != nil {
		t.Fatal(err)
	}
	if st, _, conds := w.sheet(); st != -15 || !reflect.DeepEqual(conds, []string{"dazed"}) {
		t.Errorf("after undo: %v %v, want -15 and dazed still on", st, conds)
	}
}

// A hero whose sheet cannot take the change still has the card played, the run
// says it did not run, and nothing is left to undo.
func TestCardRuleAFailedChangeIsARecordedFailure(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":5,"stamina_max":20,"conditions_json":"[\"prone\"]"}`)
	_, copyID := w.card("Tonic", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 5})
	// The field leaves the sheet's category after the card was saved.
	mustGalleryExec(t, w.db, `UPDATE entity_types SET fields = ? WHERE campaign_id = ? AND slug = 'character'`,
		`[{"key":"stamina_max","label":"Max stamina","type":"number"}]`, w.camp)
	w.play(copyID, w.player)
	if z := w.zoneOf(copyID); z == decks.ZoneHand {
		t.Error("the card was not played")
	}
	if st, _, _ := w.sheet(); st != 5 {
		t.Errorf("stamina %v, want 5 untouched", st)
	}
	if got, _ := w.changes(w.hbDir); len(got.Changes) != 0 {
		t.Errorf("a failed change is listed as undoable: %+v", got.Changes)
	}
	d, err := w.hb.Drawer(ctx, w.camp, w.hbDir)
	if err != nil || len(d.Recent) != 1 || d.Recent[0].Status != homebrew.RunFailed {
		t.Fatalf("drawer = %+v err=%v, want one failed run", d, err)
	}
}

// A sheet saved by the attributes form holds its numbers as text; a card still
// adds to them, and writes a number.
func TestCardRuleReadsNumbersSavedAsText(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":"12","stamina_max":"20","conditions_json":""}`)
	_, copyID := w.card("Tonic", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 3})
	w.play(copyID, w.player)
	if st, mx, _ := w.sheet(); st != 15 || mx != 20 {
		t.Fatalf("stamina %v (max %v), want 15: a +3 on \"12\" must not write 3", st, mx)
	}
	got, _ := w.changes(w.hbTam)
	if _, err := w.hb.Undo(ctx, w.camp, got.Changes[0].ID, w.hbTam); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := w.sheet(); st != 12 {
		t.Errorf("after undo stamina %v, want 12", st)
	}
}

// Two cards played on one hero at the same moment both land, and both undo.
func TestCardRuleConcurrentPlaysDoNotLoseAnUpdate(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20}`)
	_, a := w.card("Cut", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: -3})
	_, b := w.card("Nick", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: -2})

	runBoth := func(f func(i int) error) {
		t.Helper()
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Add(1)
			go func(i int) { defer wg.Done(); errs[i] = f(i) }(i)
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	runBoth(func(i int) error {
		_, err := w.svc.Act(ctx, w.camp, w.deck, []string{a, b}[i], "play", w.player, decks.ActInput{})
		return err
	})
	if st, _, _ := w.sheet(); st != 5 {
		t.Fatalf("after both plays stamina %v, want 5 (10 - 3 - 2)", st)
	}
	got, _ := w.changes(w.hbTam)
	if len(got.Changes) != 2 {
		t.Fatalf("changes = %+v", got.Changes)
	}
	runBoth(func(i int) error {
		_, err := w.hb.Undo(ctx, w.camp, got.Changes[i].ID, w.hbTam)
		return err
	})
	if st, _, _ := w.sheet(); st != 10 {
		t.Errorf("after both undos stamina %v, want 10", st)
	}
}

// Cards saved at the same moment each keep their rule, in one recipe.
func TestCardRulesTwoCardsSavedAtOnceKeepBothRules(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20}`)
	names := []string{"One", "Two", "Three", "Four"}
	var wg sync.WaitGroup
	errs := make([]error, len(names))
	for i, n := range names {
		wg.Add(1)
		go func(i int, n string) {
			defer wg.Done()
			one := 1
			_, errs[i] = w.svc.CreateCard(ctx, w.camp, w.deck, w.dir, decks.CreateCardInput{Name: n, Copies: &one,
				Effects: decks.EffectList{{Kind: decks.EffectNumber, Field: "stamina_current", By: i + 1}}})
		}(i, n)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	list, _ := w.hb.List(ctx, w.camp, w.hbDir)
	if len(list) != 1 || list[0].Rules != len(names) {
		t.Fatalf("recipes = %+v, want one recipe with %d rules", list, len(names))
	}
	v, _ := w.svc.Get(ctx, w.camp, w.deck, w.dir)
	for _, c := range v.(decks.DirectorDeck).Cards {
		if len(c.Effects) != 1 {
			t.Errorf("card %s reads %+v", c.Name, c.Effects)
		}
	}
}

// The Workshop owns the rule: a Director who edits it there sees the card say
// the new thing; renaming the card or its deck keeps the rule's labels true;
// clearing the effects removes the rule; deleting the card forgets it.
func TestCardRuleFollowsTheWorkshopAndTheCard(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20}`)
	cardID, _ := w.card("Tonic", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 5})
	effects := func() []decks.Effect {
		v, _ := w.svc.Get(ctx, w.camp, w.deck, w.dir)
		for _, c := range v.(decks.DirectorDeck).Cards {
			if c.ID == cardID {
				return c.Effects
			}
		}
		t.Fatal("card gone")
		return nil
	}
	recipe := func() *homebrew.Recipe {
		list, _ := w.hb.List(ctx, w.camp, w.hbDir)
		if len(list) == 0 {
			return nil
		}
		r, _ := w.hb.Get(ctx, w.camp, list[0].ID, w.hbDir)
		return r
	}

	// A Director edits the amount in the Workshop, renames the recipe and adds a
	// step of their own to the card's rule.
	r := recipe()
	doc := r.Doc
	doc.Rules[0].Then[0].Args = json.RawMessage(`{"field":"stamina_current","by":9}`)
	doc.Rules[0].Then = append(doc.Rules[0].Then, homebrew.Do{Action: sheetChangeAction, Args: json.RawMessage(`{"field":"conditions_json","condition":"prone"}`)})
	if _, err := w.hb.Update(ctx, w.camp, r.ID, w.hbDir, homebrew.RecipeInput{Name: "House cards", Doc: doc, Version: r.Version}); err != nil {
		t.Fatal(err)
	}
	if got := effects(); len(got) != 2 || got[0].By != 9 || got[1].Value != "prone" {
		t.Fatalf("effects after a Workshop edit = %+v", got)
	}
	// The renamed recipe is still found by its marker, not its name.
	if r := recipe(); r.Name != "House cards" || r.Doc.Marker != cardRulesMarker {
		t.Fatalf("recipe = %q marker %q", r.Name, r.Doc.Marker)
	}
	// A save from the editor writes the rule again and the recipe's name stays.
	if _, err := w.svc.UpdateCard(ctx, w.camp, w.deck, cardID, w.dir, decks.UpdateCardInput{Effects: patchOfEffects(decks.EffectList{
		{Kind: decks.EffectNumber, Field: "stamina_current", By: 4}})}); err != nil {
		t.Fatal(err)
	}
	if got := effects(); len(got) != 1 || got[0].By != 4 {
		t.Fatalf("effects after an editor save = %+v", got)
	}

	// Renaming the card reaches the rule's labels; the match is by id.
	if _, err := w.svc.UpdateCard(ctx, w.camp, w.deck, cardID, w.dir, decks.UpdateCardInput{Name: patchOfString("Elixir")}); err != nil {
		t.Fatal(err)
	}
	var args struct{ Deck, Card, CardID string }
	_ = json.Unmarshal(recipe().Doc.Rules[0].When.Args, &args)
	if args.Card != "Elixir" || args.CardID != cardID {
		t.Fatalf("rule args = %+v", args)
	}
	v, _ := w.svc.Get(ctx, w.camp, w.deck, w.dir)
	if _, err := w.svc.Update(ctx, w.camp, w.deck, w.dir, decks.UpdateDeckInput{Name: patchOfString("Potions"), Version: patchOfInt(v.(decks.DirectorDeck).Version)}); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(recipe().Doc.Rules[0].When.Args, &args)
	if args.Deck != "Potions" {
		t.Fatalf("rule args = %+v", args)
	}

	// Clearing the effects removes the rule; the recipe stays.
	if _, err := w.svc.UpdateCard(ctx, w.camp, w.deck, cardID, w.dir, decks.UpdateCardInput{Effects: patchOfEffects(decks.EffectList{})}); err != nil {
		t.Fatal(err)
	}
	if r := recipe(); r == nil || len(r.Doc.Rules) != 0 || len(effects()) != 0 {
		t.Fatalf("recipe after clearing = %+v", r)
	}
	// And deleting a card with a rule forgets the rule.
	if _, err := w.svc.UpdateCard(ctx, w.camp, w.deck, cardID, w.dir, decks.UpdateCardInput{Effects: patchOfEffects(decks.EffectList{
		{Kind: decks.EffectNumber, Field: "stamina_current", By: 1}})}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.DeleteCard(ctx, w.camp, w.deck, cardID, w.dir); err != nil {
		t.Fatal(err)
	}
	if r := recipe(); len(r.Doc.Rules) != 0 {
		t.Fatalf("the rule of a deleted card is left: %+v", r.Doc.Rules)
	}
}

// Any rule can change the hero's sheet, not only a card's: one a Director wrote
// on a respite-like event with a scope, run by a Director, is credited to its
// recipe and undone the same way.
func TestAnyRuleCanChangeTheSheetAndWithNoHeroItSaysSo(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20}`)
	r, err := w.hb.Create(ctx, w.camp, w.hbDir, homebrew.RecipeInput{Name: "Boon", Doc: homebrew.Doc{Rules: []homebrew.Rule{{
		When: homebrew.When{Event: "card.drawn", Args: json.RawMessage(`{}`)}, Timing: homebrew.TimingNow,
		Then: []homebrew.Do{{Action: sheetChangeAction, Args: json.RawMessage(`{"field":"Stamina","by":2}`)}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	// The label was stored as the field's key.
	if got := string(r.Doc.Rules[0].Then[0].Args); got != `{"field":"stamina_current","by":2}` {
		t.Fatalf("stored args = %s", got)
	}
	payload := json.RawMessage(`{"deckId":"d","deck":"D","cardId":"c","card":"Hidden"}`)
	if err := w.hb.Fire(ctx, w.camp, w.hbDir, homebrew.Fired{Event: "card.drawn", Scope: w.hero, Payload: payload}); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := w.sheet(); st != 12 {
		t.Fatalf("stamina %v, want 12", st)
	}
	got, _ := w.changes(w.hbDir)
	if len(got.Changes) != 1 || got.Changes[0].Source != "Homebrew: Boon" {
		t.Fatalf("changes = %+v: a drawn card's name must not be the source", got.Changes)
	}
	// No hero in scope: a plain refusal and a failed run.
	if err := w.hb.Fire(ctx, w.camp, w.hbDir, homebrew.Fired{Event: "card.drawn", Payload: payload}); err != nil {
		t.Fatal(err)
	}
	d, _ := w.hb.Drawer(ctx, w.camp, w.hbDir)
	// Both runs can share a created_at second, so their order is not fixed:
	// look for the failed one rather than assume it is first.
	var failed *homebrew.RunView
	for i := range d.Recent {
		if d.Recent[i].Status == homebrew.RunFailed {
			failed = &d.Recent[i]
		}
	}
	if len(d.Recent) != 2 || failed == nil || failed.Lines[len(failed.Lines)-1] != "Change the hero's sheet did not run: There is no hero to change." {
		t.Fatalf("recent = %+v", d.Recent)
	}
	if st, _, _ := w.sheet(); st != 12 {
		t.Errorf("a rule with no hero changed a sheet: %v", st)
	}
}

func patchOfEffects(v decks.EffectList) patch.Field[decks.EffectList] { return patch.Of(v) }
func patchOfString(v string) patch.Field[string]                      { return patch.Of(v) }
func patchOfInt(v int) patch.Field[int]                               { return patch.Of(v) }

// removeConditionsField takes the conditions field off the sheet's category,
// so any effect that names it can no longer apply or be saved.
func (w *effectsWorld) removeConditionsField() {
	w.t.Helper()
	mustGalleryExec(w.t, w.db, `UPDATE entity_types SET fields = ? WHERE campaign_id = ? AND slug = 'character'`,
		`[{"key":"stamina_current","label":"Stamina","type":"number","play":{"edit":"owner","kind":"counter","min":-20,"max_field":"stamina_max"}},
		  {"key":"stamina_max","label":"Max stamina","type":"number"}]`, w.camp)
}

// A card with several effects is one step, so a second effect that cannot apply
// leaves the first off the sheet too, and the run has nothing half-done.
func TestACardWithSeveralEffectsAppliesAllOrNothing(t *testing.T) {
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20,"conditions_json":""}`)
	_, copyID := w.card("Tonic",
		decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 5},
		decks.Effect{Kind: decks.EffectCondition, Field: "conditions_json", Value: "dazed"})
	w.removeConditionsField()
	w.play(copyID, w.player)
	if st, _, conds := w.sheet(); st != 10 || len(conds) != 0 {
		t.Fatalf("stamina %v conditions %v: the first effect must not land when the second cannot", st, conds)
	}
	d, err := w.hb.Drawer(context.Background(), w.camp, w.hbDir)
	if err != nil || len(d.Recent) != 1 || d.Recent[0].Status != homebrew.RunFailed || d.Recent[0].CanUndo {
		t.Fatalf("drawer = %+v err=%v, want one failed run with nothing to undo", d, err)
	}
}

// A rule written by hand can still mix steps; one that fails after a sheet step
// changed the sheet is listed for a Director, who can take it back.
func TestAFailedHandWrittenRuleCanBeUndoneByADirector(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20,"conditions_json":""}`)
	cardID, copyID := w.card("Plain")
	args, _ := json.Marshal(cardNameArgs{Deck: "Boons", Card: "Plain", CardID: cardID})
	if _, err := w.hb.Create(ctx, w.camp, w.hbDir, homebrew.RecipeInput{Name: "By hand", Doc: homebrew.Doc{Rules: []homebrew.Rule{{
		When: homebrew.When{Event: cardPlayedEvent, Args: args}, Timing: homebrew.TimingNow,
		Then: []homebrew.Do{
			{Action: sheetChangeAction, Args: json.RawMessage(`{"field":"stamina_current","by":5}`)},
			{Action: sheetChangeAction, Args: json.RawMessage(`{"field":"conditions_json","condition":"dazed"}`)}}}}}}); err != nil {
		t.Fatal(err)
	}
	w.removeConditionsField()
	w.play(copyID, w.player)
	if st, _, _ := w.sheet(); st != 15 {
		t.Fatalf("stamina %v, want 15: the first step ran", st)
	}
	list, err := w.changes(w.hbDir)
	if err != nil || len(list.Changes) != 1 || !list.Changes[0].CanUndo {
		t.Fatalf("a Director's list = %+v err=%v", list, err)
	}
	if mine, _ := w.changes(w.hbTam); len(mine.Changes) != 0 {
		t.Errorf("the player is shown a half-done run: %+v", mine.Changes)
	}
	if _, err := w.hb.Undo(ctx, w.camp, list.Changes[0].ID, w.hbTam); codeOf(err) != 404 {
		t.Fatalf("the player's undo: %v, want 404", err)
	}
	if _, err := w.hb.Undo(ctx, w.camp, list.Changes[0].ID, w.hbDir); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := w.sheet(); st != 10 {
		t.Errorf("stamina %v after the undo, want 10", st)
	}
}

// A card rule the sheet no longer supports must not block saving another card:
// it is moved to an off recipe a Director can fix, and the save goes through.
func TestAStaleCardRuleDoesNotBlockSavingAnotherCard(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20,"conditions_json":""}`)
	staleID, _ := w.card("Daze", decks.Effect{Kind: decks.EffectCondition, Field: "conditions_json", Value: "dazed"})
	okID, _ := w.card("Tonic", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 1})
	w.removeConditionsField()

	if _, err := w.svc.UpdateCard(ctx, w.camp, w.deck, okID, w.dir, decks.UpdateCardInput{Effects: patchOfEffects(decks.EffectList{
		{Kind: decks.EffectNumber, Field: "stamina_current", By: 3}})}); err != nil {
		t.Fatalf("saving a card with a stale rule beside it: %v", err)
	}
	list, _ := w.hb.List(ctx, w.camp, w.hbDir)
	var shared, aside *homebrew.RecipeSummary
	for i := range list {
		switch list[i].Marker {
		case cardRulesMarker:
			shared = &list[i]
		case cardRulesAsideMarker:
			aside = &list[i]
		}
	}
	if shared == nil || shared.Rules != 1 || aside == nil || aside.Rules != 1 || !aside.Off || aside.Name != cardRulesAsideName {
		t.Fatalf("recipes = %+v: the stale rule must move to an off recipe and the other stay", list)
	}
	v, _ := w.svc.Get(ctx, w.camp, w.deck, w.dir)
	for _, c := range v.(decks.DirectorDeck).Cards {
		switch c.ID {
		case okID:
			if len(c.Effects) != 1 || c.Effects[0].By != 3 {
				t.Errorf("the saved card reads %+v", c.Effects)
			}
		case staleID:
			if len(c.Effects) != 0 {
				t.Errorf("the set-aside card still reads %+v", c.Effects)
			}
		}
	}
	// The card being saved is never set aside: its own bad effect is refused.
	if _, err := w.svc.UpdateCard(ctx, w.camp, w.deck, staleID, w.dir, decks.UpdateCardInput{Effects: patchOfEffects(decks.EffectList{
		{Kind: decks.EffectCondition, Field: "conditions_json", Value: "dazed"}})}); codeOf(err) != 422 {
		t.Fatalf("saving the stale effect again: %v, want 422", err)
	}
}

// Deleting a card also goes through, with a stale rule in the recipe.
func TestDeletingACardWorksBesideAStaleRule(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20,"conditions_json":""}`)
	w.card("Daze", decks.Effect{Kind: decks.EffectCondition, Field: "conditions_json", Value: "dazed"})
	goneID, _ := w.card("Tonic", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 1})
	w.removeConditionsField()
	if _, err := w.svc.DeleteCard(ctx, w.camp, w.deck, goneID, w.dir); err != nil {
		t.Fatal(err)
	}
	list, _ := w.hb.List(ctx, w.camp, w.hbDir)
	for _, r := range list {
		if r.Marker == cardRulesMarker && r.Rules != 0 {
			t.Fatalf("the shared recipe still holds %d rules", r.Rules)
		}
	}
}

// The Card rules recipe is the Director's: when a player's keep is what first
// writes a card's rule, the recipe does not take that player as its creator.
func TestCardRulesRecipeIsNotCreatedByAPlayer(t *testing.T) {
	ctx := context.Background()
	w := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20,"conditions_json":""}`)
	cardID, _ := w.card("Tonic")
	player := decks.Viewer{UserID: w.tam}
	err := w.rules.SetEffects(ctx, w.camp, player, decks.Deck{ID: w.deck}, decks.Card{ID: cardID, Name: "Tonic"},
		[]decks.Effect{{Kind: decks.EffectNumber, Field: "stamina_current", By: 2}})
	if err != nil {
		t.Fatalf("SetEffects: %v", err)
	}
	var by string
	if err := w.db.QueryRowContext(ctx, `SELECT COALESCE(created_by, '') FROM homebrew_recipes WHERE campaign_id = ? AND name = ?`, w.camp, cardRulesName).Scan(&by); err != nil {
		t.Fatalf("read the recipe: %v", err)
	}
	if by != "" {
		t.Errorf("created_by = %q, want none", by)
	}
}
