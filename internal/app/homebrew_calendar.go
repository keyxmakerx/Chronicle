package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/homebrew"
)

func init() {
	addWorkshopSource("the calendar", func(reg *homebrew.Registry, d workshopDeps) error {
		if !d.Health.IsHealthy(calendar.PluginSlug) {
			return nil
		}
		return registerCalendarHomebrew(reg, d.Party)
	})
}

// Limits on what a calendar rule may hold. They match what the calendar
// itself keeps: a moon or event name, a roll band's name, a short effect.
const (
	partyEffectNameChars = 80
	partyEffectTextChars = 300
	partyEffectTagChars  = 40
	calendarRefChars     = 80
	partyEffectMaxDays   = 3650
)

// Who a party effect falls on, who sees it, and how long it lasts.
const (
	effectWhoParty     = "party"
	effectWhoTag       = "tag"
	effectSeeParty     = "party"
	effectSeeDirector  = "director"
	effectUntilChange  = "until_change"
	effectLastsForDays = "duration"
)

// moonChangedArgs is a moon.changed rule's test: which moon (by name, so a
// recipe still works in another campaign) and, optionally, the state it
// changes to. No state means any change.
type moonChangedArgs struct {
	Moon  string `json:"moon"`
	State string `json:"state,omitempty"`
}

// calendarRollArgs is a calendar.roll rule's test: which recurring event (by
// name) and, optionally, the result's name. No result means any roll.
type calendarRollArgs struct {
	Event  string `json:"event"`
	Result string `json:"result,omitempty"`
}

// partyEffectArgs is what a party.effect action puts on the party: a named
// effect, on everyone or on pages with a tag, seen by the party or only the
// Director, lasting until the thing that caused it changes or for a number
// of days.
type partyEffectArgs struct {
	Name     string `json:"name"`
	Text     string `json:"text,omitempty"`
	Who      string `json:"who"`
	Tag      string `json:"tag,omitempty"`
	See      string `json:"see"`
	Lasts    string `json:"lasts"`
	Duration int    `json:"duration,omitempty"`
}

// registerCalendarHomebrew plugs the calendar into the Homebrew Workshop: a
// rule can start when a moon changes or a recurring event is rolled, and can
// announce a party-wide effect. None of these is tied to a part, so a recipe
// such as "Umbra goes dark: the party feels watched" needs no calendar part.
func registerCalendarHomebrew(reg *homebrew.Registry, tell partyTeller) error {
	regs := []func() error{
		func() error {
			return reg.RegisterEvent(homebrew.EventDef{Name: moonChangedEvent, Label: "A moon changes", Check: checkMoonChanged, Match: moonMatches,
				Fields: []homebrew.Field{{Name: "moon", Label: "Moon", Type: homebrew.FieldText, From: pickFromMoons},
					{Name: "state", Label: "Becomes", Type: homebrew.FieldChoice, Options: moonStateChoices(), Optional: true, Hint: "Empty: any change. Runs once a day at most."}},
				Carries: []homebrew.Carried{{Name: "moon", Label: "Moon"}, {Name: "state", Label: "State"}}})
		},
		func() error {
			return reg.RegisterEvent(homebrew.EventDef{Name: calendarRollEvent, Label: "A calendar event's roll comes up", Check: checkCalendarRoll, Match: calendarRollMatches,
				Fields: []homebrew.Field{{Name: "event", Label: "Event", Type: homebrew.FieldText, From: pickFromCalendarRolls, Hint: "An event on the main calendar that has a roll."},
					{Name: "result", Label: "Comes up as", Type: homebrew.FieldText, From: pickFromRollResults, Of: "event", Optional: true, Hint: "Empty: any result. Runs once a day at most."}},
				Carries: []homebrew.Carried{{Name: "event", Label: "Event"}, {Name: "result", Label: "Result"}}})
		},
		func() error {
			return reg.RegisterAction(homebrew.ActionDef{Name: partyEffectAction, Label: "Announce an effect on the party", Check: checkPartyEffect, Share: sharePartyEffect,
				Says: "{name} is on the party", Fields: partyEffectForm, Run: runPartyEffect(tell)})
		},
	}
	for _, r := range regs {
		if err := r(); err != nil {
			return err
		}
	}
	return nil
}

// The calendar's events and the party effect, as recipes name them.
const (
	moonChangedEvent  = "moon.changed"
	calendarRollEvent = "calendar.roll"
	partyEffectAction = "party.effect"
)

// moonChangedPayload is what a moon's change carries.
type moonChangedPayload struct {
	Moon  string `json:"moon"`
	State string `json:"state"`
}

// calendarRollPayload is what a roll that came up carries.
type calendarRollPayload struct {
	Event  string `json:"event"`
	Result string `json:"result"`
}

// moonStateChoices are the moon's states as the inspector offers them.
func moonStateChoices() []homebrew.Choice {
	words := map[string]string{calendar.MoonDark: "Dark (a new moon)"}
	out := make([]homebrew.Choice, 0, len(calendar.MoonStates))
	for _, s := range calendar.MoonStates {
		w := words[s]
		if w == "" {
			w = strings.ToUpper(s[:1]) + s[1:]
		}
		out = append(out, homebrew.Choice{Value: s, Label: w})
	}
	return out
}

// moonMatches meets a moon rule: the moon by name, and the state when the rule
// gives one.
func moonMatches(args, payload json.RawMessage) (bool, error) {
	var a moonChangedArgs
	var p moonChangedPayload
	if err := json.Unmarshal(args, &a); err != nil {
		return false, fmt.Errorf("moon rule: %w", err)
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return false, fmt.Errorf("moon change: %w", err)
	}
	return foldName(a.Moon) == foldName(p.Moon) && (a.State == "" || a.State == p.State), nil
}

// calendarRollMatches meets a calendar roll rule: the event by name, and the
// result when the rule gives one.
func calendarRollMatches(args, payload json.RawMessage) (bool, error) {
	var a calendarRollArgs
	var p calendarRollPayload
	if err := json.Unmarshal(args, &a); err != nil {
		return false, fmt.Errorf("calendar roll rule: %w", err)
	}
	if err := json.Unmarshal(payload, &p); err != nil {
		return false, fmt.Errorf("calendar roll: %w", err)
	}
	return foldName(a.Event) == foldName(p.Event) && (a.Result == "" || foldName(a.Result) == foldName(p.Result)), nil
}

// partyEffectForm is the effect as the inspector asks for it.
var partyEffectForm = []homebrew.Field{
	{Name: "name", Label: "Name of the effect", Type: homebrew.FieldText},
	{Name: "text", Label: "What it does, in a line", Type: homebrew.FieldText, Optional: true},
	{Name: "who", Label: "Falls on", Type: homebrew.FieldChoice, Options: []homebrew.Choice{
		{Value: effectWhoParty, Label: "The whole party"}, {Value: effectWhoTag, Label: "Heroes with a tag"}}},
	{Name: "tag", Label: "The tag", Type: homebrew.FieldText, Show: &homebrew.ShowWhen{Field: "who", In: []string{effectWhoTag}}},
	{Name: "see", Label: "Who is told", Type: homebrew.FieldChoice, Options: []homebrew.Choice{
		{Value: effectSeeDirector, Label: "Only you"}, {Value: effectSeeParty, Label: "Their players and you"}}},
	{Name: "lasts", Label: "Lasts", Type: homebrew.FieldChoice, Options: []homebrew.Choice{
		{Value: effectUntilChange, Label: "Until what caused it changes"}, {Value: effectLastsForDays, Label: "A number of days"}}},
	{Name: "duration", Label: "Days", Type: homebrew.FieldWhole, Show: &homebrew.ShowWhen{Field: "lasts", In: []string{effectLastsForDays}}},
}

// partyTeller tells the players of some heroes something. tag limits it to
// heroes with that tag; "" is every claimed hero. It returns how many people
// were told.
type partyTeller interface {
	TellParty(ctx context.Context, campaignID, tag, message, detail string) (int, error)
}

// runPartyEffect announces the effect. Chronicle tells the players and keeps
// the line for the Director; what the effect does to a roll or a sheet is the
// table's to apply, so nothing on a sheet changes here.
func runPartyEffect(tell partyTeller) func(context.Context, string, homebrew.Act) (string, error) {
	return func(ctx context.Context, campaignID string, act homebrew.Act) (string, error) {
		var a partyEffectArgs
		if err := json.Unmarshal(act.Args, &a); err != nil {
			return "", apperror.NewValidation("the effect's settings could not be read")
		}
		lasts := "until it changes"
		if a.Lasts == effectLastsForDays {
			lasts = fmt.Sprintf("for %d days", a.Duration)
			if a.Duration == 1 {
				lasts = "for a day"
			}
		}
		on := "the party"
		if a.Who == effectWhoTag {
			on = "heroes tagged " + a.Tag
		}
		line := fmt.Sprintf("%s is on %s %s.", a.Name, on, lasts)
		if a.Text != "" {
			line += " " + a.Text
		}
		if a.See != effectSeeParty || tell == nil {
			return line + " Only you are told.", nil
		}
		msg := fmt.Sprintf("%s is on you, %s", a.Name, lasts)
		n, err := tell.TellParty(ctx, campaignID, a.Tag, msg, a.Text)
		if err != nil {
			return "", err
		}
		switch n {
		case 0:
			return line + " No player has a hero it falls on, so nobody was told.", nil
		case 1:
			return line + " One player was told.", nil
		}
		return fmt.Sprintf("%s %d players were told.", line, n), nil
	}
}

func checkMoonChanged(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
	var a moonChangedArgs
	if err := strictJSON(raw, &a); err != nil {
		return nil, err
	}
	var err error
	if a.Moon, err = calendarText("the moon", a.Moon, calendarRefChars, true); err != nil {
		return nil, err
	}
	a.State = strings.ToLower(strings.TrimSpace(a.State))
	if a.State != "" && !calendar.ValidMoonState(a.State) {
		return nil, apperror.NewValidation("the moon's state must be one of " + strings.Join(calendar.MoonStates, ", "))
	}
	return json.Marshal(a)
}

func checkCalendarRoll(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
	var a calendarRollArgs
	if err := strictJSON(raw, &a); err != nil {
		return nil, err
	}
	var err error
	if a.Event, err = calendarText("the event", a.Event, calendarRefChars, true); err != nil {
		return nil, err
	}
	if a.Result, err = calendarText("the result", a.Result, calendarRefChars, false); err != nil {
		return nil, err
	}
	return json.Marshal(a)
}

func checkPartyEffect(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
	var a partyEffectArgs
	if err := strictJSON(raw, &a); err != nil {
		return nil, err
	}
	var err error
	if a.Name, err = calendarText("the effect's name", a.Name, partyEffectNameChars, true); err != nil {
		return nil, err
	}
	if a.Text, err = calendarText("what the effect does", a.Text, partyEffectTextChars, false); err != nil {
		return nil, err
	}
	switch a.Who {
	case effectWhoParty:
		a.Tag = ""
	case effectWhoTag:
		if a.Tag, err = calendarText("the tag", a.Tag, partyEffectTagChars, true); err != nil {
			return nil, err
		}
	default:
		return nil, apperror.NewValidation("who it falls on must be party or tag")
	}
	if a.See == "" {
		// Players are told only when the Director says so.
		a.See = effectSeeDirector
	}
	if a.See != effectSeeParty && a.See != effectSeeDirector {
		return nil, apperror.NewValidation("who sees it must be party or director")
	}
	switch a.Lasts {
	case effectUntilChange:
		a.Duration = 0
	case effectLastsForDays:
		if a.Duration < 1 || a.Duration > partyEffectMaxDays {
			return nil, apperror.NewValidation(fmt.Sprintf("the effect lasts from 1 to %d days", partyEffectMaxDays))
		}
	default:
		return nil, apperror.NewValidation("how long it lasts must be until_change or duration")
	}
	return json.Marshal(a)
}

// calendarText trims a name or line and checks it is single-line text within
// max characters, so a recipe only ever holds text safe to show as-is.
func calendarText(field, s string, max int, required bool) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		if required {
			return "", apperror.NewValidation(field + " is required")
		}
		return "", nil
	}
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return "", apperror.NewValidation(fmt.Sprintf("%s is too long (at most %d characters)", field, max))
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", apperror.NewValidation(field + " contains a character that is not allowed")
		}
	}
	return s, nil
}
