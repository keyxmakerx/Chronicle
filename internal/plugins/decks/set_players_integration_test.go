package decks

// Saving the chosen players against a real database: a count the Director left
// alone keeps the draws spent since the page was opened. Skips without
// CHRONICLE_TEST_DB_DSN.

import (
	"testing"
	"time"
)

func TestIntegration_SetPlayersKeepsSpentDraws(t *testing.T) {
	fx := newDBFixture(t)
	d := fx.deck(t, "Boons")
	num := func(n int) *int { return &n }
	at := time.Now().UTC().Truncate(time.Second)
	version := 1
	save := func(p Player) *int {
		t.Helper()
		p.GrantedAt = at
		ok, err := fx.repo.SetPlayers(fx.ctx, fx.campaign, d.ID, []Player{p}, version)
		if err != nil || !ok {
			t.Fatalf("set players: %v %v", ok, err)
		}
		version++
		got, _, err := fx.repo.GetDeck(fx.ctx, fx.campaign, d.ID)
		if err != nil || len(got.Players) != 1 {
			t.Fatalf("players: %+v %v", got.Players, err)
		}
		return got.Players[0].DrawsLeft
	}
	save(Player{UserID: fx.tam, DrawsLeft: num(3), KeepDraws: true}) // new: nothing stored to keep
	fx.exec(t, `UPDATE deck_players SET draws_left = 1 WHERE deck_id = ?`, d.ID)

	if got := save(Player{UserID: fx.tam, DrawsLeft: num(3), KeepDraws: true}); got == nil || *got != 1 {
		t.Errorf("an untouched number gave draws back: %v", got)
	}
	if got := save(Player{UserID: fx.tam, DrawsLeft: num(5)}); got == nil || *got != 5 {
		t.Errorf("a changed number was not stored: %v", got)
	}
	if got := save(Player{UserID: fx.tam}); got != nil {
		t.Errorf("no limit was not stored: %v", *got)
	}
}
