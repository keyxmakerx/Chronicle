package app

// decks_bend_integration_test.go plays a fate card on a roll end to end: the
// real decks and rolls services on their real tables, the adapter between them
// and the entities service for who owns the hero. The game system's power roll
// is a fixed Draw Steel stand-in. Skipped under -short and without a database.

import (
	"context"
	"database/sql"
	"io/fs"
	"net/http"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/database/dbtest"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/decks"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
)

type fixedPower struct{}

func (fixedPower) PowerRules(context.Context, string) (rolls.PowerRules, bool) {
	return rolls.PowerRules{Dice: "2d10", Edge: 2, Bane: -2, Characteristics: []string{"Might"}}, true
}

// fixedSheet is the hero's Might on the sheet, for the roll log's check that a
// roll's bonus is the hero's own.
type fixedSheet struct {
	hero  string
	might int
}

func (f *fixedSheet) PowerRollOn(_ context.Context, _, _, _ string, _ bool) (rolls.PowerRollLine, error) {
	n := f.might
	return rolls.PowerRollLine{Declared: true, Dice: "2d10", Hero: "Tam", HeroID: f.hero,
		Characteristics: []rolls.PowerStat{{Key: "might", Label: "Might", Value: &n}}}, nil
}

type bendApp struct {
	sheet      *fixedSheet
	t          *testing.T
	db         *sql.DB
	camp, hero string
	deck       string
	decks      decks.Service
	rolls      rolls.Service
	tam, dir   decks.Viewer
	tamR       rolls.Viewer
	bender     *decksRollBender
	heroes     decks.Heroes
	members    decks.Members
}

func newBendApp(t *testing.T) *bendApp {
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
	db := dbtest.Open(t, dbtest.Options{Prefix: "chronicle_deckbend_", Plugins: []dbtest.PluginMigrations{
		plugin(decks.PluginSlug, decks.MigrationsFS), plugin(rolls.PluginSlug, rolls.MigrationsFS)}})
	w := &bendApp{t: t, db: db, camp: galleryTestUUID(t), hero: galleryTestUUID(t)}
	owner, tam := galleryTestUUID(t), galleryTestUUID(t)
	exec := func(q string, args ...any) { t.Helper(); mustGalleryExec(t, db, q, args...) }
	for _, u := range []string{owner, tam} {
		exec(`INSERT INTO users (id, email, display_name, password_hash) VALUES (?, ?, 'U', 'x')`, u, u+"@example.test")
	}
	exec(`INSERT INTO campaigns (id, name, slug, created_by) VALUES (?, 'Bend', ?, ?)`, w.camp, "c-"+w.camp[:8], owner)
	exec(`INSERT INTO entity_types (campaign_id, slug, name, name_plural, fields) VALUES (?, 'character', 'Character', 'Characters', '[]')`, w.camp)
	exec(`INSERT INTO campaign_members (campaign_id, user_id, role) VALUES (?, ?, 'owner'), (?, ?, 'player')`, w.camp, owner, w.camp, tam)
	exec(`INSERT INTO entities (id, campaign_id, entity_type_id, name, slug, is_private, visibility, created_by, owner_user_id, playable, fields_data, created_at, updated_at)
		VALUES (?, ?, (SELECT id FROM entity_types WHERE campaign_id = ? AND slug = 'character'), 'Tam', ?, false, 'default', ?, ?, true, '{}', NOW(), NOW())`,
		w.hero, w.camp, w.camp, "p-"+w.hero[:8], owner, tam)

	ents := entities.NewEntityService(entities.NewEntityRepository(db), entities.NewEntityTypeRepository(db), entities.NewEntityPermissionRepository(db))
	campSvc := campaigns.NewCampaignService(campaigns.NewCampaignRepository(db), trashUserFinder{}, nil, nil, "http://localhost")
	// The same wiring routes.go does: the roll log is built after the deck
	// service and bound to its bender.
	bender := &decksRollBender{}
	w.heroes, w.members = &decksHeroAdapter{svc: ents}, &decksMemberAdapter{svc: campSvc}
	w.decks = decks.NewService(decks.NewRepository(db), w.heroes, w.members,
		decks.WithRandom(func(int) int { return 0 }), decks.WithRollBender(bender))
	w.rolls = rolls.NewService(rolls.NewRepository(db), nil, nil, &rollsCharacterAdapter{entities: ents})
	w.rolls.(interface{ SetPowerRules(rolls.PowerRulesSource) }).SetPowerRules(fixedPower{})
	w.sheet = &fixedSheet{hero: w.hero, might: 3}
	w.rolls.(interface{ SetHeroPower(rolls.HeroPowerSource) }).SetHeroPower(w.sheet)
	bender.bind(w.rolls)
	w.bender = bender
	w.dir = decks.Viewer{UserID: owner, MemberRole: 3, VisibilityRole: 3, Director: true}
	w.tam = decks.Viewer{UserID: tam, MemberRole: 1, VisibilityRole: 1}
	w.tamR = rolls.Viewer{UserID: tam, Name: "Tam"}

	v, err := w.decks.Create(context.Background(), w.camp, w.dir, decks.CreateDeckInput{Name: "Fate", Kind: decks.KindHero, HolderEntityID: w.hero,
		Settings: &decks.SettingsInput{Arrives: ptrTo("up")}})
	if err != nil {
		t.Fatal(err)
	}
	w.deck = v.(decks.DirectorDeck).ID
	return w
}

// fate makes a fate card with that bend and deals it to Tam's hand.
func (w *bendApp) fate(name, how string) (copyID string) {
	w.t.Helper()
	ctx := context.Background()
	v, err := w.decks.CreateCard(ctx, w.camp, w.deck, w.dir, decks.CreateCardInput{Name: name, Copies: ptrTo(1), Effects: decks.EffectList{{Kind: decks.EffectBend, How: how}}})
	if err != nil {
		w.t.Fatal(err)
	}
	var cardID string
	for _, c := range v.(decks.DirectorDeck).Cards {
		if c.Name == name {
			cardID = c.ID
		}
	}
	res, err := w.decks.DealCard(ctx, w.camp, w.deck, w.dir, decks.DealCardInput{CardID: cardID, To: "hand", HeroID: w.hero})
	if err != nil {
		w.t.Fatal(err)
	}
	return res.CopyID
}

func (w *bendApp) roll(formula, label string) string {
	w.t.Helper()
	v, err := w.rolls.Table(context.Background(), w.camp, w.tamR, rolls.TableInput{Formula: formula, Label: label, CharacterID: w.hero})
	if err != nil {
		w.t.Fatal(err)
	}
	return v.ID
}

func (w *bendApp) zone(copyID string) string {
	w.t.Helper()
	var z string
	if err := w.db.QueryRow(`SELECT zone FROM deck_copies WHERE id = ?`, copyID).Scan(&z); err != nil {
		w.t.Fatal(err)
	}
	return z
}

// The whole path: the roll is Tam's, the card is bent onto it by the server,
// the stored roll carries the bend, and a second card cannot bend it again.
func TestFateCardBendsARollEndToEnd(t *testing.T) {
	w := newBendApp(t)
	ctx := context.Background()
	rollID := w.roll("2d10+1", "Might, bane")
	card := w.fate("Second wind", decks.BendEdge)
	res, err := w.decks.Bend(ctx, w.camp, w.deck, card, w.tam, decks.BendInput{RollID: rollID})
	if err != nil {
		t.Fatal(err)
	}
	if res.Bend == nil || res.Bend.Label != "Might, edge" || res.Bend.Formula != "2d10+5" || res.Bend.Note != "Second wind: bane turned into an edge" {
		t.Fatalf("reply = %+v", res.Bend)
	}
	if w.zone(card) != decks.ZoneUsed {
		t.Errorf("the card is in %s, want used", w.zone(card))
	}
	page, err := w.rolls.List(ctx, w.camp, w.tamR, "", 10)
	if err != nil || len(page.Rolls) != 1 {
		t.Fatalf("log = %+v %v", page, err)
	}
	r := page.Rolls[0]
	if r.Label != "Might, edge" || r.Formula != "2d10+5" || r.Bent != res.Bend.Note || *r.Total != res.Bend.Total {
		t.Errorf("stored roll = %+v", r)
	}

	// A second card on the same roll is refused by the roll log, and comes back.
	second := w.fate("Another", decks.BendEdge)
	_, err = w.decks.Bend(ctx, w.camp, w.deck, second, w.tam, decks.BendInput{RollID: rollID})
	var ae *apperror.AppError
	if !asAppError(err, &ae) || ae.Code != http.StatusConflict || ae.Message != "That roll was already bent." {
		t.Fatalf("second bend: %v", err)
	}
	if w.zone(second) != decks.ZoneHand {
		t.Errorf("the refused card is in %s, want the hand", w.zone(second))
	}
}

// A roll that is not a power roll, or is not this hero's, is refused with the
// roll log's sentence and the card stays in hand.
func TestFateCardRefusedByTheRollLogComesBack(t *testing.T) {
	w := newBendApp(t)
	ctx := context.Background()
	card := w.fate("Again", decks.BendReroll)
	d20 := w.roll("d20", "Perception")
	_, err := w.decks.Bend(ctx, w.camp, w.deck, card, w.tam, decks.BendInput{RollID: d20, Die: ptrTo(0)})
	var ae *apperror.AppError
	if !asAppError(err, &ae) || ae.Code != http.StatusConflict {
		t.Fatalf("err = %v, want a 409 from the roll log", err)
	}
	if w.zone(card) != decks.ZoneHand {
		t.Errorf("the card is in %s", w.zone(card))
	}
	// A roll that does not exist is a 404 and the card is back too.
	if _, err := w.decks.Bend(ctx, w.camp, w.deck, card, w.tam, decks.BendInput{RollID: "no-such-roll", Die: ptrTo(0)}); !asAppError(err, &ae) || ae.Code != http.StatusNotFound {
		t.Errorf("a missing roll: %v", err)
	}
	if w.zone(card) != decks.ZoneHand {
		t.Errorf("the card is in %s", w.zone(card))
	}
	// A reroll of a power roll lands, keeping the better die.
	w.sheet.might = 0
	power := w.roll("2d10", "Might")
	res, err := w.decks.Bend(ctx, w.camp, w.deck, card, w.tam, decks.BendInput{RollID: power, Die: ptrTo(1)})
	if err != nil || res.Bend == nil || len(res.Bend.Dice) != 2 || res.Bend.Dice[1].Value < res.Bend.OldDice[1].Value {
		t.Fatalf("reroll: %+v %v", res, err)
	}
}

// While the roll log is unavailable the bender refuses plainly, and the card
// played on it is put back.
func TestFateCardWithNoRollLogComesBack(t *testing.T) {
	w := newBendApp(t)
	card := w.fate("Edge", decks.BendEdge)
	w.bender.bind(nil)
	_, err := w.decks.Bend(context.Background(), w.camp, w.deck, card, w.tam, decks.BendInput{RollID: "r"})
	var ae *apperror.AppError
	if !asAppError(err, &ae) || ae.Code != http.StatusConflict || !strings.Contains(ae.Message, "isn't available") {
		t.Fatalf("err = %v, want a plain 409", err)
	}
	if w.zone(card) != decks.ZoneHand {
		t.Errorf("the card is in %s", w.zone(card))
	}
}

// A roll whose bonus the hero's sheet does not hold is refused by the roll log,
// plainly, and the card comes back.
func TestFateCardRefusedForAForgedBonus(t *testing.T) {
	w := newBendApp(t)
	card := w.fate("Second wind", decks.BendEdge)
	forged := w.roll("2d10+9", "Might, bane") // the sheet's Might is 3, so 1 was owed
	_, err := w.decks.Bend(context.Background(), w.camp, w.deck, card, w.tam, decks.BendInput{RollID: forged})
	var ae *apperror.AppError
	if !asAppError(err, &ae) || ae.Code != http.StatusConflict || !strings.Contains(ae.Message, "doesn't match the hero's sheet") {
		t.Fatalf("err = %v, want the sheet refusal", err)
	}
	if w.zone(card) != decks.ZoneHand {
		t.Errorf("the card is in %s", w.zone(card))
	}
}

// lossyBender does the bend and then loses the reply, as a timeout after the
// commit would.
type lossyBender struct{ decks.RollBender }

func (l lossyBender) Bend(ctx context.Context, campaignID string, req decks.BendRequest) (*decks.BentRoll, error) {
	if _, err := l.RollBender.Bend(ctx, campaignID, req); err != nil {
		return nil, err
	}
	return nil, context.DeadlineExceeded
}

// When the reply is lost after the roll was written, the roll names the copy
// that bent it, so the card stays spent and the reply is the bent roll; a
// different copy never counts as the bender.
func TestFateCardKeepsASpentCardWhenTheReplyIsLost(t *testing.T) {
	w := newBendApp(t)
	ctx := context.Background()
	rollID := w.roll("2d10+1", "Might, bane")
	card := w.fate("Second wind", decks.BendEdge)
	other := w.fate("Another", decks.BendEdge)

	lossy := &decksRollBender{}
	lossy.bind(w.rolls)
	svc := decks.NewService(decks.NewRepository(w.db), w.heroes, w.members,
		decks.WithRandom(func(int) int { return 0 }), decks.WithRollBender(lossyBender{lossy}))
	res, err := svc.Bend(ctx, w.camp, w.deck, card, w.tam, decks.BendInput{RollID: rollID})
	if err != nil || res.Bend == nil {
		t.Fatalf("res %+v err %v, want the bend that landed", res, err)
	}
	if res.Bend.Label != "Might, edge" || res.Bend.OldLabel != "Might, bane" || res.Bend.How != decks.BendEdge || res.Bend.Note == "" {
		t.Errorf("reply = %+v", res.Bend)
	}
	if w.zone(card) != decks.ZoneUsed {
		t.Errorf("the card is in %s, want used", w.zone(card))
	}
	// Another card on the same roll fails for real, and is not told it bent it.
	if _, err := svc.Bend(ctx, w.camp, w.deck, other, w.tam, decks.BendInput{RollID: rollID}); err == nil {
		t.Fatal("a second card was let through")
	}
	if w.zone(other) != decks.ZoneHand {
		t.Errorf("the other card is in %s, want the hand", w.zone(other))
	}
}
