package app

// decks_effects_integration_test.go plays a card that says what it does, end to
// end: the real decks service and its tables, the real entities service for the
// hero's sheet, and the adapter between them. Skipped under -short and without
// a database.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"sort"
	"strconv"
	"sync"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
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
	dir      decks.Viewer
	player   decks.Viewer
	stranger decks.Viewer
	deck     string
	db       *sql.DB
}

func newDecksEffectsWorld(t *testing.T, sheet string) (*effectsWorld, func(q string, args ...any) int) {
	t.Helper()
	if testing.Short() {
		t.Skip("DB integration test")
	}
	sub, err := fs.Sub(decks.MigrationsFS, database.PluginMigrationsSubdir)
	if err != nil {
		t.Fatal(err)
	}
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_deckfx_", Plugins: []dbtest.PluginMigrations{{Slug: decks.PluginSlug, FS: sub}}})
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
	w.svc = decks.NewService(decks.NewRepository(db), &decksHeroAdapter{svc: w.ents}, &decksMemberAdapter{svc: campSvc},
		decks.WithRandom(func(int) int { return 0 }),
		decks.WithHeroSheet(&decksHeroSheet{svc: w.ents}), decks.WithEffectPlays(decks.NewEffectPlays(db)))
	w.dir = decks.Viewer{UserID: w.owner, MemberRole: 3, VisibilityRole: 3, Director: true}
	w.player = decks.Viewer{UserID: w.tam, MemberRole: 1, VisibilityRole: 1}
	w.stranger = decks.Viewer{UserID: stranger, MemberRole: 1, VisibilityRole: 1}

	v, err := w.svc.Create(context.Background(), w.camp, w.dir, decks.CreateDeckInput{Name: "Boons", Kind: decks.KindHero, HolderEntityID: w.hero,
		Settings: &decks.SettingsInput{Arrives: ptrTo("up")}})
	if err != nil {
		t.Fatal(err)
	}
	w.deck = v.(decks.DirectorDeck).ID
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	return w, count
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

// A player plays a card with a number and a condition: the page's fields change
// and are clamped to the sheet's own bound, a play row exists, and one undo
// puts back the numbers and the added condition only, with the card in hand.
func TestDecksEffectsPlayAndUndoOnTheRealSheet(t *testing.T) {
	ctx := context.Background()
	w, count := newDecksEffectsWorld(t, `{"stamina_current":17,"stamina_max":20,"conditions_json":"[\"prone\"]"}`)
	_, copyID := w.card("Tonic",
		decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 5},
		decks.Effect{Kind: decks.EffectCondition, Field: "conditions_json", Value: "dazed"})

	res, err := w.svc.Act(ctx, w.camp, w.deck, copyID, "play", w.player, decks.ActInput{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Effect == nil || res.Effect.Failed != "" || res.Effect.ID == "" || len(res.Effect.Lines) != 2 {
		t.Fatalf("effect reply = %+v", res.Effect)
	}
	if st, mx, conds := w.sheet(); st != 20 || mx != 20 || !reflect.DeepEqual(conds, []string{"dazed", "prone"}) {
		t.Fatalf("after play: stamina %v (max %v) conditions %v, want 20 clamped to the max and dazed+prone", st, mx, conds)
	}
	if l := res.Effect.Lines[0]; l.From == nil || l.To == nil || *l.From != 17 || *l.To != 20 {
		t.Errorf("number line = %+v, want 17 to 20", l)
	}
	if n := count(`SELECT COUNT(*) FROM deck_effect_plays WHERE campaign_id = ? AND hero_id = ? AND undone_at IS NULL`, w.camp, w.hero); n != 1 {
		t.Fatalf("%d play rows, want 1", n)
	}
	if z := w.zoneOf(copyID); z == decks.ZoneHand {
		t.Fatalf("copy still in hand after the play")
	}
	marks, err := w.svc.EffectPlays(ctx, w.camp, w.hero, w.player)
	if err != nil || len(marks.Plays) != 1 || marks.Plays[0].ID != res.Effect.ID {
		t.Fatalf("marks = %+v err=%v", marks, err)
	}

	// Someone else's player cannot undo it, and that changes nothing.
	if _, err := w.svc.UndoEffect(ctx, w.camp, res.Effect.ID, w.stranger); codeOf(err) != 404 {
		t.Fatalf("stranger undo: %v, want 404", err)
	}
	if st, _, _ := w.sheet(); st != 20 {
		t.Fatalf("stamina %v after a refused undo", st)
	}

	undo, err := w.svc.UndoEffect(ctx, w.camp, res.Effect.ID, w.player)
	if err != nil {
		t.Fatal(err)
	}
	if !undo.CardBack {
		t.Errorf("undo = %+v, want the card back", undo)
	}
	// Stamina went 17 to 20 (3 moved), so it returns to 17; the pre-existing
	// condition stays and only the added one comes off.
	if st, _, conds := w.sheet(); st != 17 || !reflect.DeepEqual(conds, []string{"prone"}) {
		t.Errorf("after undo: stamina %v conditions %v, want 17 and prone", st, conds)
	}
	if z := w.zoneOf(copyID); z != decks.ZoneHand {
		t.Errorf("copy zone after undo = %q, want hand", z)
	}
	if _, err := w.svc.UndoEffect(ctx, w.camp, res.Effect.ID, w.player); codeOf(err) != 409 {
		t.Errorf("second undo: %v, want 409", err)
	}
	if st, _, conds := w.sheet(); st != 17 || !reflect.DeepEqual(conds, []string{"prone"}) {
		t.Errorf("a second undo changed the sheet: %v %v", st, conds)
	}
	if n := count(`SELECT COUNT(*) FROM deck_effect_plays WHERE undone_at IS NULL`); n != 0 {
		t.Errorf("%d plays still open", n)
	}
}

// A condition the hero already had is left on by the undo, and a drop below the
// floor clamps to the sheet's min.
func TestDecksEffectsUndoLeavesAConditionThatWasAlreadyOn(t *testing.T) {
	ctx := context.Background()
	w, _ := newDecksEffectsWorld(t, `{"stamina_current":-15,"stamina_max":20,"conditions_json":"[\"dazed\"]"}`)
	_, copyID := w.card("Blow",
		decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: -10},
		decks.Effect{Kind: decks.EffectCondition, Field: "conditions_json", Value: "dazed"})
	res, err := w.svc.Act(ctx, w.camp, w.deck, copyID, "play", w.player, decks.ActInput{})
	if err != nil || res.Effect == nil || res.Effect.Failed != "" {
		t.Fatalf("play: %v %+v", err, res.Effect)
	}
	if st, _, conds := w.sheet(); st != -20 || !reflect.DeepEqual(conds, []string{"dazed"}) {
		t.Fatalf("after play: %v %v, want -20 (the min) and dazed", st, conds)
	}
	if _, err := w.svc.UndoEffect(ctx, w.camp, res.Effect.ID, w.dir); err != nil {
		t.Fatal(err)
	}
	if st, _, conds := w.sheet(); st != -15 || !reflect.DeepEqual(conds, []string{"dazed"}) {
		t.Errorf("after undo: %v %v, want -15 and dazed still on", st, conds)
	}
}

// A hero whose sheet cannot take the effects still has the card played, says
// so, and records nothing.
func TestDecksEffectsAFailedApplyRecordsNothing(t *testing.T) {
	ctx := context.Background()
	w, count := newDecksEffectsWorld(t, `{"stamina_current":5,"stamina_max":20,"conditions_json":"[\"prone\"]"}`)
	_, copyID := w.card("Tonic", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 5})
	// The field leaves the sheet's category after the card was saved.
	mustGalleryExec(t, w.db, `UPDATE entity_types SET fields = ? WHERE campaign_id = ? AND slug = 'character'`,
		`[{"key":"stamina_max","label":"Max stamina","type":"number"}]`, w.camp)
	res, err := w.svc.Act(ctx, w.camp, w.deck, copyID, "play", w.player, decks.ActInput{})
	if err != nil {
		t.Fatalf("a refused sheet must not refuse the play: %v", err)
	}
	if res.Effect == nil || res.Effect.Failed == "" || res.Effect.ID != "" {
		t.Errorf("effect reply = %+v, want a Failed note and no play id", res.Effect)
	}
	if z := w.zoneOf(copyID); z == decks.ZoneHand {
		t.Error("the card was not played")
	}
	if st, _, _ := w.sheet(); st != 5 {
		t.Errorf("stamina %v, want 5 untouched", st)
	}
	if n := count(`SELECT COUNT(*) FROM deck_effect_plays`); n != 0 {
		t.Errorf("%d play rows, want none", n)
	}
}

// A sheet saved by the attributes form holds its numbers as text; a card still
// adds to them, and writes a number.
func TestDecksEffectsReadNumbersSavedAsText(t *testing.T) {
	ctx := context.Background()
	w, _ := newDecksEffectsWorld(t, `{"stamina_current":"12","stamina_max":"20","conditions_json":""}`)
	_, copyID := w.card("Tonic", decks.Effect{Kind: decks.EffectNumber, Field: "stamina_current", By: 3})
	res, err := w.svc.Act(ctx, w.camp, w.deck, copyID, "play", w.player, decks.ActInput{})
	if err != nil || res.Effect == nil || res.Effect.Failed != "" {
		t.Fatalf("play: %v %+v", err, res.Effect)
	}
	if st, mx, _ := w.sheet(); st != 15 || mx != 20 {
		t.Fatalf("stamina %v (max %v), want 15: a +3 on \"12\" must not write 3", st, mx)
	}
	if _, err := w.svc.UndoEffect(ctx, w.camp, res.Effect.ID, w.player); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := w.sheet(); st != 12 {
		t.Errorf("after undo stamina %v, want 12", st)
	}
}

// Two cards played on one hero at the same moment both land, and both undo.
func TestDecksEffectsConcurrentPlaysDoNotLoseAnUpdate(t *testing.T) {
	ctx := context.Background()
	w, _ := newDecksEffectsWorld(t, `{"stamina_current":10,"stamina_max":20}`)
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
	ids := make([]string, 2)
	runBoth(func(i int) error {
		res, err := w.svc.Act(ctx, w.camp, w.deck, []string{a, b}[i], "play", w.player, decks.ActInput{})
		if err == nil && (res.Effect == nil || res.Effect.Failed != "") {
			err = errors.New("effects did not apply")
		}
		if err == nil {
			ids[i] = res.Effect.ID
		}
		return err
	})
	if st, _, _ := w.sheet(); st != 5 {
		t.Fatalf("after both plays stamina %v, want 5 (10 - 3 - 2)", st)
	}
	runBoth(func(i int) error {
		_, err := w.svc.UndoEffect(ctx, w.camp, ids[i], w.player)
		return err
	})
	if st, _, _ := w.sheet(); st != 10 {
		t.Errorf("after both undos stamina %v, want 10", st)
	}
}
