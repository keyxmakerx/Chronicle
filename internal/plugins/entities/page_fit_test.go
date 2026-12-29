package entities

import (
	"bytes"
	"context"
	"html"
	"regexp"
	"strings"
	"testing"
	"time"
)

func fitText(parts []fitPart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

func TestFitSentences(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	page := func(label, name string) TiedPage { return TiedPage{Label: label, ID: "id-" + name, Name: name} }
	night := func(date string, away bool) *TiedNight {
		return &TiedNight{ID: "n1", Name: "The empty ship", Date: date, Away: away}
	}
	for _, tc := range []struct {
		name string
		kind fitKind
		ties pageTies
		want string
	}{
		{"nothing", fitPlace, pageTies{}, ""},
		{"the signed example", fitPlace, pageTies{
			Pages: []TiedPage{page("Ruled by", "Tidewright Council")}, Maps: []TiedMap{{ID: "m", Name: "The Lantern Coast"}},
			Quests: []TiedPage{page("", "The Empty Ships"), page("", "Relight Gull Rock")}, Last: night("2026-12-05", false),
		}, "Ruled by Tidewright Council and marked on the Lantern Coast map. Two quests lead here: The Empty Ships and Relight Gull Rock. " +
			"You were last here on 5 December, the night of The empty ship."},
		{"verbs take the page's name", fitPerson, pageTies{
			Pages: []TiedPage{page("Works for", "Tidewright Council"), page("Owns", "The Gilded Eel"), page("Member of", "The Watch")},
		}, "Member of The Watch. Osk works for Tidewright Council and owns The Gilded Eel."},
		{"names that don't fit come after", fitPerson, pageTies{
			Pages: []TiedPage{page("Rival", "Hale"), page("Taught", "Orrin"), page("has member", "Bram"), page("allied with", "Vale")},
		}, "Allied with Vale. Rival: Hale. Taught: Orrin. Members: Bram."},
		{"one label, many pages", fitThing, pageTies{
			Pages: []TiedPage{page("enemies with", "A"), page("Enemies with", "B"), page("enemies with", "C"), page("enemies with", "D"), page("enemies with", "E")},
		}, "Enemies with A, B, C and 2 more."},
		{"four are all named", fitThing, pageTies{
			Pages: []TiedPage{page("kin of", "A"), page("kin of", "B"), page("kin of", "C"), page("kin of", "D")},
		}, "Kin of A, B, C and D."},
		{"inventory words and a map's own word", fitThing, pageTies{
			Pages: []TiedPage{page("In Inventory Of", "Orrin"), page("Sells", "Rope")}, Maps: []TiedMap{{Name: "Harbour Map"}},
			Quests: []TiedPage{page("", "Q")},
		}, "Carried by Orrin and marked on the Harbour Map. One quest leads here: Q."},
		{"the party, last year", fitPerson, pageTies{Last: night("2025-12-05", true)}, "The party last met them on 5 December 2025, the night of The empty ship."},
		{"a hero is there every night", fitHero, pageTies{Last: night("2026-12-05", false)}, ""},
		{"a thing", fitThing, pageTies{Last: night("2026-12-05", false)}, "It last came up on 5 December, the night of The empty ship."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fitText(fitSentences("/campaigns/c", "Osk", tc.kind, tc.ties, now)); got != tc.want {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

// What players can't see is a line of its own, marked, and never in theirs.
func TestFitsInKeepsTheDMsTiesApart(t *testing.T) {
	ties := pageTies{
		Pages:  []TiedPage{{Label: "ruled by", ID: "a", Name: "Open <Hand>"}, {Label: "watched by", ID: "b", Name: "Hidden Eye", DmOnly: true}},
		Quests: []TiedPage{{ID: "q", Name: "Secret quest", DmOnly: true}},
		Maps:   []TiedMap{{ID: "m", Name: "Under", DmOnly: true}},
	}
	open, hidden := splitDmOnly(ties)
	now := time.Now()
	var b bytes.Buffer
	if err := blockFitsIn(fitSentences("/campaigns/c", "Osk", fitPlace, open, now), fitSentences("/campaigns/c", "Osk", fitPlace, hidden, now), true).Render(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	cut := strings.Index(out, "data-dm-only")
	if cut < 0 {
		t.Fatalf("the DM's line is not marked: %s", out)
	}
	for _, name := range []string{"Hidden Eye", "Secret quest", "Under map"} {
		if strings.Contains(out[:cut], name) {
			t.Errorf("%q is in the line players read", name)
		}
		if !strings.Contains(out[cut:], name) {
			t.Errorf("%q is missing from the DM's line", name)
		}
	}
	if !strings.Contains(out, `<a href="/campaigns/c/entities/a">Open &lt;Hand&gt;</a>. `) && !strings.Contains(out, `<a href="/campaigns/c/entities/a">Open &lt;Hand&gt;</a>.`) {
		t.Errorf("the linked name is wrong: %s", out)
	}
	words := html.UnescapeString(regexp.MustCompile(`<[^>]+>`).ReplaceAllString(out[:cut], ""))
	if strings.Contains(words, " .") || strings.Contains(words, " ,") {
		t.Errorf("a space before a stop: %q", words)
	}
}

// With nothing to say a reader gets nothing, and a writer is told how a tie is made.
func TestFitsInWithNothingToSay(t *testing.T) {
	for _, writer := range []bool{false, true} {
		var b bytes.Buffer
		if err := blockFitsIn(nil, nil, writer).Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(b.String()) != ""; got != writer {
			t.Errorf("writer %v: drew %q", writer, b.String())
		}
		if writer && !strings.Contains(b.String(), "data-empty-box") {
			t.Error("the writer's line would show in player view")
		}
	}
}
