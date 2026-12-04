package decks

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// played makes a card with effects, plays it as its owner, and returns the play's
// id and the copy.
func (w *effectsWorld) played(name string, effects ...Effect) (playID, copyID string) {
	w.t.Helper()
	_, copyID = w.cardInHand(name, "h-tam", effects...)
	res, err := w.play(w.tam, copyID)
	w.must(err)
	if res.Effect == nil || res.Effect.ID == "" {
		w.t.Fatalf("the play recorded nothing: %+v", res.Effect)
	}
	return res.Effect.ID, copyID
}

func (w *effectsWorld) undo(v Viewer, playID string) (*UndoResult, error) {
	return w.svc.UndoEffect(bg, camp, playID, v)
}

// Undo moves each number back by what the play moved it, removes only the
// conditions the play added, and returns the copy to the hero's hand face up.
func TestUndoTakesAPlayBack(t *testing.T) {
	for _, who := range []struct {
		name string
		by   func(w *effectsWorld) Viewer
	}{
		{"the hero's owner", func(w *effectsWorld) Viewer { return w.tam }},
		{"a Director", func(w *effectsWorld) Viewer { return w.dir }},
	} {
		t.Run(who.name, func(t *testing.T) {
			w := newEffectsWorld(t)
			// Another copy in Tam's hand keeps the deck open to Tam once this one is played.
			w.cardInHand("Other", "h-tam")
			w.sheet.nums["h-tam"] = map[string]int{"stamina_current": 15, "surges": 1}
			w.sheet.conds["h-tam"] = []string{"dazed"}
			id, cp := w.played("A", num("stamina_current", 9), num("surges", 2), cond("conditions_json", "prone"), cond("conditions_json", "dazed"))
			if w.sheet.nums["h-tam"]["stamina_current"] != 18 {
				t.Fatalf("play did not clamp: %v", w.sheet.nums)
			}
			res, err := w.undo(who.by(w), id)
			w.must(err)
			// Stamina moved 3 (15 to 18, clamped), so it moves back 3, not 9.
			if got := w.sheet.nums["h-tam"]["stamina_current"]; got != 15 {
				t.Errorf("stamina = %d, want 15", got)
			}
			if got := w.sheet.nums["h-tam"]["surges"]; got != 1 {
				t.Errorf("surges = %d, want 1", got)
			}
			if got := w.sheet.conds["h-tam"]; len(got) != 1 || got[0] != "dazed" {
				t.Errorf("conditions = %v, want only the one that was already there", got)
			}
			if !res.CardBack {
				t.Error("the card was where the play left it and should be back")
			}
			c := w.copy(cp)
			if c.Zone != ZoneHand || c.HolderEntityID != "h-tam" || !c.FaceUp || c.Open {
				t.Errorf("copy = %+v, want face up in Tam's hand", c)
			}
			if len(res.Lines) != 3 {
				t.Errorf("lines = %+v, want the three that changed something", res.Lines)
			}
			if last := w.repo.logs[len(w.repo.logs)-1]; last.Action != ActUndo || last.ActorUserID != who.by(w).UserID {
				t.Errorf("log = %+v", last)
			}
		})
	}
}

// A play is undone once: the second try is a conflict and changes nothing.
func TestUndoHappensOnce(t *testing.T) {
	w := newEffectsWorld(t)
	id, _ := w.played("A", num("surges", 3))
	_, err := w.undo(w.tam, id)
	w.must(err)
	_, err = w.undo(w.dir, id)
	if code(err) != http.StatusConflict {
		t.Fatalf("second undo code = %d (%v), want 409", code(err), err)
	}
	if w.sheet.nums["h-tam"]["surges"] != 0 || w.sheet.undone != 1 {
		t.Errorf("surges %d, sheet undone %d times", w.sheet.nums["h-tam"]["surges"], w.sheet.undone)
	}
	// A play already claimed by a racing undo reads the same.
	id2, _ := w.played("B", num("surges", 1))
	if _, err := w.plays.Claim(bg, camp, id2, "u-dir"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.undo(w.tam, id2); code(err) != http.StatusConflict {
		t.Errorf("a lost race = %d, want 409", code(err))
	}
	if w.sheet.undone != 1 {
		t.Error("a lost race changed the sheet")
	}
}

// Anyone but a Director and the hero's owner is told there is no such play.
func TestUndoIsForTheDirectorAndTheOwnerOnly(t *testing.T) {
	cases := []struct {
		name string
		by   func(w *effectsWorld) Viewer
	}{
		{"another player", func(w *effectsWorld) Viewer { return w.ilse }},
		{"a scribe with no hero", func(w *effectsWorld) Viewer { return w.scribe }},
		{"a former member", func(w *effectsWorld) Viewer { return w.former }},
		{"a visitor", func(w *effectsWorld) Viewer { return w.visitor }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newEffectsWorld(t)
			id, cp := w.played("A", num("surges", 3))
			_, err := w.undo(tc.by(w), id)
			if code(err) != http.StatusNotFound {
				t.Fatalf("code = %d (%v), want 404 as for a thing they may not see", code(err), err)
			}
			if w.sheet.nums["h-tam"]["surges"] != 3 || w.sheet.undone != 0 || w.plays.plays[0].UndoneAt != nil {
				t.Error("a refused undo changed something")
			}
			if w.copy(cp).Zone != ZoneUsed {
				t.Error("a refused undo moved the card")
			}
		})
	}
	t.Run("another campaign's play", func(t *testing.T) {
		w := newEffectsWorld(t)
		id, _ := w.played("A", num("surges", 3))
		if _, err := w.svc.UndoEffect(bg, "camp-2", id, w.dir); code(err) != http.StatusNotFound {
			t.Errorf("code = %d, want 404", code(err))
		}
	})
	t.Run("a made-up id", func(t *testing.T) {
		w := newEffectsWorld(t)
		for _, id := range []string{"nope", "", "../x"} {
			if _, err := w.undo(w.dir, id); code(err) != http.StatusNotFound {
				t.Errorf("id %q: code = %d, want 404", id, code(err))
			}
		}
	})
}

// A card that has moved on stays where it is; the sheet is still put back and
// the reply says the card did not return.
func TestUndoWhenTheCardMovedOn(t *testing.T) {
	cases := []struct {
		name string
		move func(w *effectsWorld, copyID string)
	}{
		{"shuffled back into the pile", func(w *effectsWorld, cp string) {
			_, err := w.svc.Shuffle(bg, camp, w.deck, w.dir)
			w.must(err)
		}},
		{"dealt to another hero", func(w *effectsWorld, cp string) { w.place(cp, ZoneHand, "h-ilse", false) }},
		{"played again in front of a hero", func(w *effectsWorld, cp string) { w.place(cp, ZonePlay, "h-tam", true) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newEffectsWorld(t)
			id, cp := w.played("A", num("surges", 3))
			tc.move(w, cp)
			res, err := w.undo(w.tam, id)
			w.must(err)
			if res.CardBack {
				t.Error("cardBack = true for a card that was not where the play left it")
			}
			if w.sheet.nums["h-tam"]["surges"] != 0 {
				t.Errorf("surges = %d: the effects are undone whatever the card did", w.sheet.nums["h-tam"]["surges"])
			}
		})
	}
	t.Run("a card whose fate sent it to the pile cannot be found again", func(t *testing.T) {
		w := newEffectsWorld(t)
		card, cp := w.cardInHand("Back", "h-tam", num("surges", 3))
		_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, UpdateCardInput{Fate: patchOf(FateBack)})
		w.must(err)
		res, err := w.play(w.tam, cp)
		w.must(err)
		out, err := w.undo(w.tam, res.Effect.ID)
		w.must(err)
		if out.CardBack || w.sheet.nums["h-tam"]["surges"] != 0 {
			t.Errorf("cardBack %v surges %d", out.CardBack, w.sheet.nums["h-tam"]["surges"])
		}
	})
	t.Run("fate play leaves the card in front of the hero and it comes back", func(t *testing.T) {
		w := newEffectsWorld(t)
		card, cp := w.cardInHand("Stay", "h-tam", num("surges", 3))
		_, err := w.svc.UpdateCard(bg, camp, w.deck, card, w.dir, UpdateCardInput{Fate: patchOf(FatePlay)})
		w.must(err)
		res, err := w.play(w.tam, cp)
		w.must(err)
		out, err := w.undo(w.tam, res.Effect.ID)
		w.must(err)
		if !out.CardBack || w.copy(cp).Zone != ZoneHand {
			t.Errorf("cardBack %v zone %s", out.CardBack, w.copy(cp).Zone)
		}
	})
}

// An undo whose sheet change fails gives its claim back, so it can be tried again.
func TestAFailedUndoCanBeTriedAgain(t *testing.T) {
	w := newEffectsWorld(t)
	id, _ := w.played("A", num("surges", 3))
	w.sheet.undoErr = errTest("sheet down")
	if _, err := w.undo(w.tam, id); err == nil {
		t.Fatal("want the failure")
	}
	if w.plays.plays[0].UndoneAt != nil {
		t.Fatal("a failed undo kept its claim")
	}
	if _, err := w.undo(w.tam, id); err != nil {
		t.Fatalf("second try: %v", err)
	}
	if w.sheet.nums["h-tam"]["surges"] != 0 {
		t.Errorf("surges = %d", w.sheet.nums["h-tam"]["surges"])
	}
}

// The sheet's marks list a hero's plays from the last twelve hours that are not
// undone, for the Director and the hero's owner only.
func TestListingAHeroesPlays(t *testing.T) {
	w := newEffectsWorld(t)
	first, _ := w.played("First", num("surges", 1))
	w.played("Second", cond("conditions_json", "prone"))
	old, _ := w.played("Old", num("surges", 1))
	for i := range w.plays.plays {
		if w.plays.plays[i].ID == old {
			w.plays.plays[i].CreatedAt = time.Now().Add(-13 * time.Hour)
		}
	}
	_, err := w.undo(w.tam, first)
	w.must(err)

	for _, v := range []Viewer{w.tam, w.dir} {
		got, err := w.svc.EffectPlays(bg, camp, "h-tam", v)
		w.must(err)
		if len(got.Plays) != 1 || got.Plays[0].CardName != "Second" || got.Plays[0].ID == "" {
			t.Fatalf("plays for %s = %+v, want only Second", v.UserID, got)
		}
		if len(got.Plays[0].Lines) != 1 || got.Plays[0].Lines[0].Condition != "prone" {
			t.Errorf("lines = %+v", got.Plays[0].Lines)
		}
	}
	for name, v := range map[string]Viewer{"another player": w.ilse, "a scribe": w.scribe, "a former member": w.former, "a visitor": w.visitor} {
		if _, err := w.svc.EffectPlays(bg, camp, "h-tam", v); code(err) != http.StatusNotFound {
			t.Errorf("%s: code = %d, want 404", name, code(err))
		}
	}
	if _, err := w.svc.EffectPlays(bg, camp, "", w.dir); code(err) != http.StatusNotFound {
		t.Errorf("no hero: code = %d, want 404", code(err))
	}
	if got, err := w.svc.EffectPlays(bg, camp, "h-ilse", w.ilse); err != nil || len(got.Plays) != 0 {
		t.Errorf("Ilse's own list = %+v, %v; want empty", got, err)
	}
}

// ---- what a player is sent -----------------------------------------------------

// A face-down copy carries nothing of a card's effects: a player is sent the
// same bytes whether or not the card has any.
func TestTwoWorldsAFaceDownCardSaysNothingOfItsEffects(t *testing.T) {
	run := func(t *testing.T, effects EffectList) map[string]string {
		w := newEffectsWorld(t)
		// knows "kinds" sends no deck-wide list of faces, so every card a player
		// is sent here is a face-down copy; "faces" would send each card's face,
		// effects included, on the Director's say-so.
		deck := w.fixture.deck("Omens", KindHero, &SettingsInput{Knows: ptr("kinds"), OthersSee: ptr("face"), Arrives: ptr("down")})
		c1 := w.card(deck, CreateCardInput{Name: "Down", Words: "DOWNWORDS", Effects: effects})
		c2 := w.card(deck, CreateCardInput{Name: "Shown", Words: "SHOWNWORDS", Effects: effects})
		down, shown := w.copiesOf(c1)[0], w.copiesOf(c2)[0]
		w.place(down, ZoneHand, "h-tam", false)
		w.place(shown, ZoneHand, "h-ilse", false) // face down in another hero's hand too
		out := map[string]string{}
		for name, v := range map[string]Viewer{"tam": w.tam, "ilse": w.ilse, "scribe": w.scribe} {
			if d, err := w.svc.Get(bg, camp, deck, v); err == nil {
				raw, _ := json.Marshal(d)
				out[name+"/deck"] = string(raw)
			}
			list, err := w.svc.List(bg, camp, v)
			w.must(err)
			raw, _ := json.Marshal(list)
			out[name+"/list"] = string(raw)
		}
		for k, v := range out {
			out[k] = strings.ReplaceAll(v, deck, "DECK")
		}
		return out
	}
	with := run(t, EffectList{num("stamina_current", 5), cond("conditions_json", "prone")})
	without := run(t, nil)
	if len(with) == 0 {
		t.Fatal("nothing was compared")
	}
	for k, v := range with {
		if strings.Contains(v, "stamina_current") || strings.Contains(v, "effects") {
			t.Errorf("%s names the effects of a face-down card: %s", k, v)
		}
		if v != without[k] {
			t.Errorf("%s differs when the card has effects:\n with:    %s\n without: %s", k, v, without[k])
		}
	}
}

// With a deck that tells players nothing of its faces, a face-down copy's bytes
// hold no word of the effects anywhere a player reads.
func TestAFaceDownCopyHoldsNoEffectWords(t *testing.T) {
	w := newEffectsWorld(t)
	deck := w.fixture.deck("Omens", KindHero, &SettingsInput{Knows: ptr("nothing"), OthersSee: ptr("face"), Arrives: ptr("down")})
	card := w.card(deck, CreateCardInput{Name: "Down", Words: "DOWNWORDS", Effects: EffectList{num("stamina_current", 5), cond("conditions_json", "prone")}})
	cp := w.copiesOf(card)[0]
	w.place(cp, ZoneHand, "h-tam", false)
	for name, v := range map[string]Viewer{"owner": w.tam, "other": w.ilse, "scribe": w.scribe} {
		d, err := w.svc.Get(bg, camp, deck, v)
		if err != nil {
			continue
		}
		raw, _ := json.Marshal(d)
		for _, leak := range []string{"stamina_current", "Current Stamina", "prone", "effects", "conditions_json"} {
			if strings.Contains(string(raw), leak) {
				t.Errorf("%s is sent %q beside a face-down copy: %s", name, leak, raw)
			}
		}
	}
}

// A face-up copy arrives with its effects, as part of its face, for the holder
// and, where the deck lets others read the card, for others.
func TestAFaceUpCopyArrivesWithItsEffects(t *testing.T) {
	w := newEffectsWorld(t)
	deck := w.fixture.deck("Omens", KindHero, &SettingsInput{Knows: ptr("nothing"), OthersSee: ptr("face"), Arrives: ptr("up")})
	card := w.card(deck, CreateCardInput{Name: "Up", Words: "UPWORDS", Effects: EffectList{num("stamina_current", 5), cond("conditions_json", "prone")}})
	cp := w.copiesOf(card)[0]
	w.place(cp, ZoneHand, "h-tam", true)
	w.choose(deck, PlayerInput{UserID: "u-ilse"})
	d, err := w.svc.Get(bg, camp, deck, w.tam)
	w.must(err)
	var face *Face
	for _, h := range d.(PlayerDeck).Hands {
		for _, c := range h.Hand {
			if c.ID == cp {
				face = c.Face
			}
		}
	}
	if face == nil || len(face.Effects) != 2 || face.Effects[0].Label != "Current Stamina" || face.Effects[0].By != 5 || face.Effects[1].Value != "prone" {
		t.Fatalf("face = %+v, want its two effects", face)
	}
	raw, _ := json.Marshal(face)
	if !strings.Contains(string(raw), `"effects":[{"kind":"number","field":"stamina_current","by":5,"label":"Current Stamina"}`) {
		t.Errorf("face JSON = %s", raw)
	}
	// Once the holder has shown it to the table another player reads it too.
	_, err = w.svc.Act(bg, camp, deck, cp, "show", w.tam, ActInput{})
	w.must(err)
	od, err := w.svc.Get(bg, camp, deck, w.ilse)
	w.must(err)
	raw, _ = json.Marshal(od)
	if !strings.Contains(string(raw), "stamina_current") {
		t.Errorf("an opened card's face reached another player without its effects: %s", raw)
	}
}

// A player may take back only a play they made; a Director's play on their hero
// is the Director's to reverse. It reads as a 404, like a stranger's undo.
func TestAnOwnerCannotUndoADirectorsPlay(t *testing.T) {
	w := newEffectsWorld(t)
	_, cp := w.cardInHand("A", "h-tam", num("surges", 3))
	res, err := w.play(w.dir, cp)
	w.must(err)
	if _, err := w.undo(w.tam, res.Effect.ID); code(err) != http.StatusNotFound {
		t.Fatalf("code = %d (%v), want 404", code(err), err)
	}
	if w.sheet.nums["h-tam"]["surges"] != 3 || w.sheet.undone != 0 || w.plays.plays[0].UndoneAt != nil {
		t.Error("a refused undo changed something")
	}
	list, err := w.svc.EffectPlays(bg, camp, "h-tam", w.tam)
	w.must(err)
	if len(list.Plays) != 1 || list.Plays[0].CanUndo {
		t.Errorf("plays = %+v, want the Director's play listed and not undoable by Tam", list.Plays)
	}
	if _, err := w.undo(w.dir, res.Effect.ID); err != nil {
		t.Fatalf("a Director may undo any play: %v", err)
	}
	// Their own play they may.
	mine, _ := w.played("Mine", num("surges", 1))
	if _, err := w.undo(w.tam, mine); err != nil {
		t.Errorf("the owner's own play: %v", err)
	}
	list, _ = w.svc.EffectPlays(bg, camp, "h-tam", w.tam)
	if len(list.Plays) != 0 {
		t.Errorf("plays = %+v, want none left", list.Plays)
	}
}

// The card comes back only to a viewer the deck is still open to; the sheet is
// put back either way.
func TestTheCardStaysWhenTheDeckIsNoLongerOpenToThePlayer(t *testing.T) {
	w := newEffectsWorld(t)
	// Tam's only copy: once played it is in the used pile, and Tam holds nothing
	// of this deck.
	id, cp := w.played("A", num("surges", 3))
	res, err := w.undo(w.tam, id)
	w.must(err)
	if res.CardBack || w.copy(cp).Zone != ZoneUsed {
		t.Errorf("cardBack %v zone %s, want the card left where it was", res.CardBack, w.copy(cp).Zone)
	}
	if w.sheet.nums["h-tam"]["surges"] != 0 {
		t.Errorf("surges = %d, want the sheet put back", w.sheet.nums["h-tam"]["surges"])
	}
	// A Director sees every deck, so the card returns for them.
	id2, cp2 := w.played("B", num("surges", 3))
	res, err = w.undo(w.dir, id2)
	w.must(err)
	if !res.CardBack || w.copy(cp2).Zone != ZoneHand {
		t.Errorf("a Director's undo: cardBack %v zone %s", res.CardBack, w.copy(cp2).Zone)
	}
}

// A sheet's own refusal keeps its status; only an unknown failure is a 500.
func TestAnUndoThePageRefusesKeepsItsStatus(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"a conflict", apperror.NewConflict("The hero's page is in the Trash"), http.StatusConflict},
		{"a plain error", errTest("boom"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newEffectsWorld(t)
			id, _ := w.played("A", num("surges", 3))
			w.sheet.undoErr = tc.err
			if _, err := w.undo(w.tam, id); code(err) != tc.want {
				t.Errorf("code = %d (%v), want %d", code(err), err, tc.want)
			}
			if w.plays.plays[0].UndoneAt != nil {
				t.Error("the claim was kept")
			}
		})
	}
}

// A hero with more plays than the marks hold is told the list was cut.
func TestTheMarksSayWhenTheyAreCut(t *testing.T) {
	w := newEffectsWorld(t)
	for i := 0; i <= effectListLimit; i++ {
		w.plays.plays = append(w.plays.plays, EffectPlay{ID: "p" + string(rune('A'+i%26)) + string(rune('a'+i/26)), CampaignID: camp,
			HeroID: "h-tam", PlayedBy: "u-tam", CardName: "X", CreatedAt: time.Now()})
	}
	got, err := w.svc.EffectPlays(bg, camp, "h-tam", w.tam)
	w.must(err)
	if len(got.Plays) != effectListLimit || !got.Truncated {
		t.Errorf("%d plays, truncated %v; want %d and true", len(got.Plays), got.Truncated, effectListLimit)
	}
	w2 := newEffectsWorld(t)
	w2.played("A", num("surges", 1))
	if got, _ := w2.svc.EffectPlays(bg, camp, "h-tam", w2.tam); got.Truncated || len(got.Plays) != 1 {
		t.Errorf("a short list = %+v", got)
	}
}

// The editor's blanks come from the sheet itself and only a Director may read
// them; the options come back as a list even for a number field.
func TestTheEditorIsOfferedTheSheetsPlayFields(t *testing.T) {
	w := newEffectsWorld(t)
	got, err := w.svc.EffectFields(bg, camp, w.dir)
	w.must(err)
	if !got.Available || got.MaxEffects != MaxEffects || len(got.Fields) != len(w.sheet.fields) {
		t.Fatalf("fields = %+v", got)
	}
	for _, f := range got.Fields {
		if f.Options == nil {
			t.Errorf("%s has nil options, want a list", f.Key)
		}
	}
	last := got.Fields[len(got.Fields)-1]
	if last.Kind != "conditions" || len(last.Options) != 3 {
		t.Errorf("conditions field = %+v", last)
	}
	for _, v := range []Viewer{w.tam} {
		if _, err := w.svc.EffectFields(bg, camp, v); code(err) != http.StatusNotFound {
			t.Errorf("a player read the fields: %v", err)
		}
	}
}

func TestTheEditorSaysSoWhenThereIsNoSheet(t *testing.T) {
	w := newEffectsWorld(t)
	w.svc.(*service).sheet = nil
	got, err := w.svc.EffectFields(bg, camp, w.dir)
	w.must(err)
	if got.Available || len(got.Fields) != 0 {
		t.Errorf("fields = %+v", got)
	}
}
