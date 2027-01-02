package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

func calendarHomebrewService(t *testing.T) homebrew.Service {
	t.Helper()
	reg := homebrew.NewRegistry()
	if err := registerCalendarHomebrew(reg, nil); err != nil {
		t.Fatal(err)
	}
	if err := registerCalendarHomebrew(reg, nil); err == nil {
		t.Error("registering twice succeeded")
	}
	return homebrew.NewService(&memRecipes{stored: map[string]homebrew.Recipe{}}, reg, nil, nil)
}

func TestCalendarHomebrewRules(t *testing.T) {
	svc := calendarHomebrewService(t)
	const effect = `{"name":"Watched","who":"party","see":"party","lasts":"until_change"}`
	rule := func(event, eventArgs, actionArgs string) homebrew.Rule {
		return homebrew.Rule{
			When: homebrew.When{Event: event, Args: json.RawMessage(eventArgs)},
			Then: []homebrew.Do{{Action: "party.effect", Args: json.RawMessage(actionArgs)}},
		}
	}
	moon := func(args string) homebrew.Rule { return rule("moon.changed", args, effect) }
	roll := func(args string) homebrew.Rule { return rule("calendar.roll", args, effect) }
	fx := func(args string) homebrew.Rule { return rule("moon.changed", `{"moon":"Umbra"}`, args) }
	tests := []struct {
		name     string
		rule     homebrew.Rule
		wantWhen string // normalised args; empty means refused
		wantThen string
	}{
		{"moon any change", moon(`{"moon":" Umbra "}`), `{"moon":"Umbra"}`, effect},
		{"moon to a state", moon(`{"moon":"Umbra","state":"Dark"}`), `{"moon":"Umbra","state":"dark"}`, effect},
		{"moon unknown state", moon(`{"moon":"Umbra","state":"gibbous"}`), "", ""},
		{"moon needs a name", moon(`{"state":"full"}`), "", ""},
		{"moon unknown field", moon(`{"moon":"Umbra","phase":0.5}`), "", ""},
		{"moon name with a newline", moon(`{"moon":"Um\nbra"}`), "", ""},

		{"roll any result", roll(`{"event":"Night market"}`), `{"event":"Night market"}`, effect},
		{"roll one result", roll(`{"event":"Night market","result":"Raided"}`), `{"event":"Night market","result":"Raided"}`, effect},
		{"roll needs an event", roll(`{"result":"Raided"}`), "", ""},

		{"effect on a tag for days", fx(`{"name":"Moonsick","text":"Bane on Presence tests","who":"tag","tag":"Remnant","see":"director","lasts":"duration","duration":3}`),
			`{"moon":"Umbra"}`, `{"name":"Moonsick","text":"Bane on Presence tests","who":"tag","tag":"Remnant","see":"director","lasts":"duration","duration":3}`},
		{"party drops a stray tag", fx(`{"name":"W","who":"party","tag":"x","see":"party","lasts":"until_change","duration":4}`),
			`{"moon":"Umbra"}`, `{"name":"W","who":"party","see":"party","lasts":"until_change"}`},
		{"effect needs a name", fx(`{"who":"party","see":"party","lasts":"until_change"}`), "", ""},
		{"tag needs a tag", fx(`{"name":"W","who":"tag","see":"party","lasts":"until_change"}`), "", ""},
		{"unknown who", fx(`{"name":"W","who":"everyone","see":"party","lasts":"until_change"}`), "", ""},
		{"unknown see", fx(`{"name":"W","who":"party","see":"name","lasts":"until_change"}`), "", ""},
		{"duration needs days", fx(`{"name":"W","who":"party","see":"party","lasts":"duration"}`), "", ""},
		{"duration too long", fx(`{"name":"W","who":"party","see":"party","lasts":"duration","duration":3651}`), "", ""},
		{"unknown lasts", fx(`{"name":"W","who":"party","see":"party","lasts":"forever"}`), "", ""},
		{"text too long", fx(`{"name":"W","text":"` + longText(301) + `","who":"party","see":"party","lasts":"until_change"}`), "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := saveDoc(t, svc, homebrew.Doc{Rules: []homebrew.Rule{tt.rule}})
			if tt.wantWhen == "" {
				if hbCode(err) != 422 {
					t.Fatalf("err = %v, want 422", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := r.Doc.Rules[0]
			if string(got.When.Args) != tt.wantWhen {
				t.Errorf("when args = %s, want %s", got.When.Args, tt.wantWhen)
			}
			if string(got.Then[0].Args) != tt.wantThen {
				t.Errorf("then args = %s, want %s", got.Then[0].Args, tt.wantThen)
			}
		})
	}

	t.Run("a calendar event takes no part", func(t *testing.T) {
		r := moon(`{"moon":"Umbra"}`)
		r.When.Part = "need"
		doc := homebrew.Doc{
			Parts: []homebrew.Part{{Key: "need", Kind: "tracker", Label: "Need", See: homebrew.SeeParty}},
			Rules: []homebrew.Rule{r},
		}
		if _, err := saveDoc(t, svc, doc); hbCode(err) != 422 {
			t.Fatalf("err = %v, want 422", err)
		}
	})
}

func longText(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a'
	}
	return string(b)
}

// A moon rule meets its moon in any spelling of the name: a state when it
// names one, and any change when it does not.
func TestMoonMatches(t *testing.T) {
	for _, tt := range []struct {
		name, args, payload string
		want                bool
	}{
		{"the state it names", `{"moon":"Umbra","state":"dark"}`, `{"moon":"umbra","state":"dark"}`, true},
		{"a state passed on the way", `{"moon":"Umbra","state":"full"}`, `{"moon":"Umbra","state":"full"}`, true},
		{"another state", `{"moon":"Umbra","state":"dark"}`, `{"moon":"Umbra","state":"full"}`, false},
		{"another moon", `{"moon":"Umbra"}`, `{"moon":"Selene","state":"full"}`, false},
		{"any change", `{"moon":"Umbra"}`, `{"moon":"Umbra","state":"full"}`, true},
	} {
		if got, err := moonMatches(json.RawMessage(tt.args), json.RawMessage(tt.payload)); err != nil || got != tt.want {
			t.Errorf("%s: %v, %v; want %v", tt.name, got, err, tt.want)
		}
	}
}

func TestCalendarRollMatches(t *testing.T) {
	for _, tt := range []struct {
		args string
		want bool
	}{
		{`{"event":"bloodnight"}`, true}, {`{"event":"Bloodnight","result":"red tide"}`, true},
		{`{"event":"Bloodnight","result":"Thin blood"}`, false}, {`{"event":"Market"}`, false},
	} {
		if got, err := calendarRollMatches(json.RawMessage(tt.args), json.RawMessage(`{"event":"Bloodnight","result":"Red Tide"}`)); err != nil || got != tt.want {
			t.Errorf("%s: %v, %v; want %v", tt.args, got, err, tt.want)
		}
	}
}

// fakePartyTeller records who would be told what.
type fakePartyTeller struct {
	told []string
	n    int
}

func (f *fakePartyTeller) TellParty(_ context.Context, _, tag, message, detail string) (int, error) {
	f.told = append(f.told, tag+"|"+message+"|"+detail)
	return f.n, nil
}

// An effect that doesn't say who is told tells only the Director, and that is
// what the form offers first.
func TestPartyEffectIsTheDirectorsByDefault(t *testing.T) {
	raw, err := checkPartyEffect(context.Background(), "camp", json.RawMessage(`{"name":"Hunted","who":"party","lasts":"until_change"}`))
	var a partyEffectArgs
	if err != nil || json.Unmarshal(raw, &a) != nil || a.See != effectSeeDirector {
		t.Errorf("stored %s, %v", raw, err)
	}
	for _, f := range partyEffectForm {
		if f.Name == "see" && f.Options[0].Value != effectSeeDirector {
			t.Errorf("the form starts at %q", f.Options[0].Value)
		}
	}
}

func TestPartyEffectTellsOnlyWhoItSays(t *testing.T) {
	for _, tt := range []struct {
		name, args string
		n          int
		told, line string
	}{
		{"the party", `{"name":"Watched","text":"Bane on stealth.","who":"party","see":"party","lasts":"until_change"}`, 3,
			"|Watched is on you, until it changes|Bane on stealth.", "Watched is on the party until it changes. Bane on stealth. 3 players were told."},
		{"a tag, for a day", `{"name":"Moonsick","who":"tag","tag":"Remnant","see":"party","lasts":"duration","duration":1}`, 1,
			"Remnant|Moonsick is on you, for a day|", "Moonsick is on heroes tagged Remnant for a day. One player was told."},
		{"nobody to tell", `{"name":"Watched","who":"party","see":"party","lasts":"until_change"}`, 0,
			"|Watched is on you, until it changes|", "Watched is on the party until it changes. No player has a hero it falls on, so nobody was told."},
		{"only the Director", `{"name":"Hunted","who":"party","see":"director","lasts":"duration","duration":3}`, 3,
			"", "Hunted is on the party for 3 days. Only you are told."},
	} {
		f := &fakePartyTeller{n: tt.n}
		line, err := runPartyEffect(f)(context.Background(), "camp", homebrew.Act{Args: json.RawMessage(tt.args)})
		if err != nil || line != tt.line || strings.Join(f.told, ";") != tt.told {
			t.Errorf("%s: line %q told %q err %v", tt.name, line, f.told, err)
		}
	}
}
