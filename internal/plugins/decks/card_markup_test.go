package decks

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The card markup the Foundry module draws (static/js/deck_card_markup.js)
// must be CardView's. This writes CardView's output for a spread of looks and
// faces, and the lookup tables, to one fixture that
// test/js/deck_card_markup.test.mjs replays against the JS. Run with
// DECKS_WRITE_MARKUP_FIXTURE=1 after a deliberate change to the card
// components, then make the JS match until the node test passes.
var markupFixture = filepath.Join("..", "..", "..", "test", "js", "fixtures", "deck_card_markup.json")

type markupState struct {
	Up           bool   `json:"up"`
	Face         *Face  `json:"face,omitempty"`
	Picture      string `json:"picture,omitempty"`
	DeferPicture bool   `json:"deferPicture,omitempty"`
}

type markupOpts struct {
	Size     string `json:"size"`
	Turnable bool   `json:"turnable,omitempty"`
	DeckName string `json:"deckName,omitempty"`
	Position string `json:"position,omitempty"`
	FaceSrc  string `json:"faceSrc,omitempty"`
	Foot     string `json:"foot,omitempty"`
}

type markupCase struct {
	look  Look
	Look  int         `json:"look"` // an index into the fixture's looks
	State markupState `json:"state"`
	Opts  markupOpts  `json:"opts"`
	HTML  string      `json:"html"`
}

type markupTable struct {
	M map[string]string `json:"m"`
	L []string          `json:"l"`
}

type markupFixtureFile struct {
	Tables map[string]any `json:"tables"`
	Looks  []Look         `json:"looks"`
	Cases  []markupCase   `json:"cases"`
}

// pathData is left out of each case's markup: the tables carry every path once.
var pathData = regexp.MustCompile(` d="[^"]*"`)

func markupTables() map[string]any {
	return map[string]any{
		"shape": markupTable{shapeClass, shapeValues}, "border": markupTable{borderClass, borderValues}, "turn": markupTable{turnClass, turnValues},
		"window": markupTable{windowClass, windowValues}, "name": markupTable{nameClass, nameValues}, "lettering": markupTable{letteringClass, letteringValues},
		"corner": markupTable{cornerClass, cornerValues}, "marker": markupTable{markerClass, markerValues}, "finish": markupTable{finishClass, finishValues},
		"pattern": markupTable{patternClass, patternValues}, "palette": paletteClass, "sign": kindSignPath, "rune": runeSignPath, "emblem": emblemPath, "fittings": fittingsFor,
	}
}

func markupCases(t *testing.T) []markupCase {
	kinds := []KindDef{{Key: "k1", Name: "Ember", Colour: "rose", Sign: "ember"}, {Key: "k2", Name: "Tide & <Sea>", Colour: "", Sign: "drop"}}
	looks := []Look{}
	for _, s := range DeckStyles() {
		l := s.Look()
		l.Kinds = kinds
		looks = append(looks, l)
	}
	for _, r := range ReadyDecks() {
		looks = append(looks, r.Look())
	}
	// Every value of every list, one at a time, on the plain style.
	plain, _ := StyleByKey("plain")
	vary := func(set func(*Look, string), list []string) {
		for _, v := range list {
			l := plain.Look()
			l.Kinds = kinds
			set(&l, v)
			looks = append(looks, l)
		}
	}
	vary(func(l *Look, v string) { l.Shape = v }, shapeValues)
	vary(func(l *Look, v string) { l.Border = v }, borderValues)
	vary(func(l *Look, v string) { l.Window = v }, windowValues)
	vary(func(l *Look, v string) { l.Lettering = v }, letteringValues)
	vary(func(l *Look, v string) { l.Corner = v }, cornerValues)
	vary(func(l *Look, v string) { l.Marker = v }, markerValues)
	vary(func(l *Look, v string) { l.Finish = v }, finishValues)
	vary(func(l *Look, v string) { l.Back.Pattern = v }, patternValues)
	vary(func(l *Look, v string) { l.Back.Sign = v }, backSignValues)
	vary(func(l *Look, v string) { l.Name = v }, nameValues)
	// The compact card lays its kind, corner and words out on its own.
	vary(func(l *Look, v string) { l.Shape, l.Marker = "standard", v }, markerValues)
	vary(func(l *Look, v string) { l.Shape, l.Corner = "small", v }, cornerValues)
	vary(func(l *Look, v string) { l.Shape, l.Border = "standard", v }, borderValues)
	small := plain.Look()
	small.Shape, small.Finish, small.Kinds = "small", "foil", kinds
	looks = append(looks, small, Look{}, Look{Shape: "nonsense", Border: "x", Back: Back{Words: `Fate's "own"`}})

	faces := []markupState{
		{Up: true, Face: &Face{Name: "Kindle", KindKey: "k1", Words: "Beginnings & <ends>.", Corner: "3", Rare: true, When: "When you rest"}},
		{Up: true, Face: &Face{Name: `The "Hollow" Bell`, KindKey: "k2", Corner: "XIV"}},
		{Up: true, Face: &Face{Name: "Plain", Corner: " 11 ", Words: "Only words."}, Picture: "/media/a.png"},
		{Up: true, Face: &Face{Name: "Later", KindKey: "gone", Corner: "7"}, Picture: "/media/b.png", DeferPicture: true},
	}
	var cases []markupCase
	add := func(l Look, st markupState, o markupOpts) {
		var s CardState
		if st.Up {
			if st.DeferPicture {
				s = FaceUpDeferred(*st.Face, st.Picture)
			} else {
				s = FaceUp(*st.Face, st.Picture)
			}
		} else {
			s = FaceDown()
		}
		var b bytes.Buffer
		if err := CardView(l, s, CardOpts{Size: CardSize(o.Size), Turnable: o.Turnable, DeckName: o.DeckName, Position: o.Position, FaceSrc: o.FaceSrc, Foot: o.Foot}).Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		cases = append(cases, markupCase{look: l, State: st, Opts: o, HTML: pathData.ReplaceAllString(b.String(), ` d=""`)})
	}
	sizes := []string{"row", "hand", "open"}
	named := len(DeckStyles()) + len(ReadyDecks())
	for i, l := range looks {
		if i < named {
			for _, size := range sizes {
				add(l, faces[i%len(faces)], markupOpts{Size: size, Foot: "Goes back to the pile"})
			}
		} else {
			add(l, faces[i%2*(1+i/2%(len(faces)-1))], markupOpts{Size: sizes[i%len(sizes)], Foot: "Goes back to the pile"})
		}
		if i < named || i%2 == 0 {
			add(l, markupState{}, markupOpts{Size: sizes[(i+1)%len(sizes)]})
		}
	}
	for _, st := range faces {
		add(looks[0], st, markupOpts{Size: "open"})
		add(looks[8], st, markupOpts{Size: "hand"})
	}
	// Every rune a card can wear, with a kind, without one, and one that isn't
	// a rune.
	for i, r := range append([]string{"nonsense"}, runeValues...) {
		f := Face{Name: "Rune", Sign: r}
		if i%2 == 0 {
			f.KindKey = "k1"
		}
		add(looks[0], markupState{Up: true, Face: &f}, markupOpts{Size: "hand"})
	}
	// Corner text against each corner style, at the edges of pips and roman.
	for _, style := range []string{"pips", "roman", "suit"} {
		l := plain.Look()
		l.Corner = style
		for _, text := range []string{"1", "10", "11", "3999", "4000", "007", "1.5", "Ace"} {
			add(l, markupState{Up: true, Face: &Face{Name: "Corner", Corner: text}}, markupOpts{Size: "hand"})
		}
	}
	add(looks[0], markupState{}, markupOpts{Size: "open", Turnable: true, DeckName: "Omens & <Co>", Position: "2 of 5", FaceSrc: "/x?copy=1&a=2"})
	add(looks[3], markupState{}, markupOpts{Size: "weird", DeckName: "Fate"})
	return cases
}

func TestCardMarkupFixture(t *testing.T) {
	got := markupFixtureFile{Tables: markupTables(), Cases: markupCases(t)}
	seen := map[string]int{}
	for i := range got.Cases {
		key, _ := json.Marshal(got.Cases[i].look)
		n, ok := seen[string(key)]
		if !ok {
			n = len(got.Looks)
			seen[string(key)] = n
			got.Looks = append(got.Looks, got.Cases[i].look)
		}
		got.Cases[i].Look = n
	}
	// One case a line, so a change shows as a readable diff.
	var buf bytes.Buffer
	tables, err := json.Marshal(got.Tables)
	if err != nil {
		t.Fatal(err)
	}
	buf.WriteString("{\"tables\":")
	buf.Write(tables)
	looks, err := json.Marshal(got.Looks)
	if err != nil {
		t.Fatal(err)
	}
	buf.WriteString(",\n\"looks\":")
	buf.Write(looks)
	buf.WriteString(",\n\"cases\":[\n")
	for i, c := range got.Cases {
		line, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if i > 0 {
			buf.WriteString(",\n")
		}
		buf.Write(line)
	}
	buf.WriteString("\n]}\n")
	b := buf.Bytes()
	if os.Getenv("DECKS_WRITE_MARKUP_FIXTURE") == "1" {
		if err := os.WriteFile(markupFixture, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(markupFixture)
	if err != nil {
		t.Fatalf("read %s: %v (run with DECKS_WRITE_MARKUP_FIXTURE=1)", markupFixture, err)
	}
	if !bytes.Equal(want, b) {
		t.Fatalf("%s is stale: the card components changed. Run with DECKS_WRITE_MARKUP_FIXTURE=1, then make static/js/deck_card_markup.js pass test/js/deck_card_markup.test.mjs", markupFixture)
	}
}
