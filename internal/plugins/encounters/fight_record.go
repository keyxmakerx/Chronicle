package encounters

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// A fight record is what is kept of a fight once it is over: who was in it
// and what happened, round by round. Foundry reports its combats here as they
// go; the Fight tab saves one when the DM ends a fight. The log exists so the
// campaign's AI can read past fights; nothing in the app rewinds or edits it.

// Where a record came from.
const (
	FightOriginFoundry   = "foundry"
	FightOriginChronicle = "chronicle"
)

// A record's state. An ended record is never put back to running.
const (
	FightRunning = "running"
	FightEnded   = "ended"
)

// FightOutcomes are the ends the Director picks from when nothing has said
// how a fight ended. The table reads an outcome, so these give nothing away.
var FightOutcomes = []string{"The heroes won", "They got away", "The heroes lost", "Left unfinished"}

// SideOthers is a combatant on neither the heroes' nor the enemies' side.
const SideOthers = "others"

// What an event is.
const (
	EventTurn         = "turn"
	EventAbility      = "ability"
	EventDamage       = "damage"
	EventHeal         = "heal"
	EventCondition    = "condition"
	EventConditionEnd = "condition_end"
	EventDown         = "down"
	EventUp           = "up"
	EventMalice       = "malice"
	EventNote         = "note"
)

// Limits on one record. They bound the stored document and the request body.
const (
	MaxFightCombatants = 200
	MaxFightEvents     = 3000
	MaxFightName       = 120
	MaxFightScene      = 120
	MaxFightOutcome    = 200
	// MaxFightCombName leaves room over a line's name (MaxNameChars) for the
	// " ×N" the Fight tab appends to a creature with several copies.
	MaxFightCombName = 130
	MaxFightLabel    = 120
	MaxFightKey      = 40
	// MaxFightBodyBytes bounds a Foundry report, which is the largest legal
	// record with room to spare.
	MaxFightBodyBytes = 1 << 20
	// MaxFightRecords is how many records a campaign keeps; the oldest by
	// start time go when a new one is added.
	MaxFightRecords = 100
	maxFightRound   = 9999
	maxFightNumber  = 1000000
)

var fightKeyPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,40}$`)

// ValidFightKey reports whether s is a key a sender may name a fight by.
func ValidFightKey(s string) bool { return fightKeyPattern.MatchString(s) }

// FightCombatant is one party to a fight. Hidden marks one the table has not
// seen: it, and everything about it, is left out of what a player reads.
type FightCombatant struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Side   string `json:"side"`
	Hidden bool   `json:"hidden"`
	PageID string `json:"pageId,omitempty"`
	Down   bool   `json:"down"`
}

// FightEvent is one thing that happened. Who, Target and Turn are combatant
// keys, or empty. Amount, Left, Tier and Total are numbers the event had, or
// nil; Left is what Stamina the target had left.
type FightEvent struct {
	Round  int    `json:"round"`
	Turn   string `json:"turn"`
	Kind   string `json:"kind"`
	Who    string `json:"who"`
	Target string `json:"target"`
	Label  string `json:"label"`
	Amount *int   `json:"amount"`
	Left   *int   `json:"left"`
	Tier   *int   `json:"tier"`
	Total  *int   `json:"total"`
}

// FightInput is what a sender reports: the Foundry module's PUT body and,
// built by the Fight tab, an ended Fight tab fight.
type FightInput struct {
	Name        string           `json:"name"`
	EncounterID string           `json:"encounterId"`
	Scene       string           `json:"scene"`
	Status      string           `json:"status"`
	StartedAt   time.Time        `json:"startedAt"`
	EndedAt     *time.Time       `json:"endedAt"`
	Round       int              `json:"round"`
	Outcome     string           `json:"outcome"`
	Combatants  []FightCombatant `json:"combatants"`
	Events      []FightEvent     `json:"events"`
}

// FightRecord is a stored fight.
type FightRecord struct {
	ID          string
	CampaignID  string
	Origin      string
	OriginKey   string
	EncounterID string
	Name        string
	Status      string
	Rounds      int
	StartedAt   time.Time
	EndedAt     *time.Time
	UpdatedAt   time.Time
	Scene       string
	Outcome     string
	Combatants  []FightCombatant
	Events      []FightEvent
}

// fightDoc is the part of a record kept in the data column.
type fightDoc struct {
	Scene      string           `json:"scene,omitempty"`
	Outcome    string           `json:"outcome,omitempty"`
	Combatants []FightCombatant `json:"combatants"`
	Events     []FightEvent     `json:"events"`
}

// FightPut is what a report answered: the record's id and its state, which
// stays "ended" when the report said "running" for a fight already over.
type FightPut struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

func errFightInput(msg string) error { return apperror.NewBadRequest(msg) }

// markupTag matches an HTML-looking tag so text from a sender reads as plain.
var markupTag = regexp.MustCompile(`<[^>]*>`)

// plainFightText turns a sender's text into one trimmed line of plain text:
// tags are cut out and a stray angle bracket dropped, so a label can never
// carry markup into the AI's answer or a page; whitespace runs, including
// line breaks, become one space and other control characters are dropped.
// Text over max is refused rather than cut, so a sender learns its limit.
func plainFightText(field, s string, max int) (string, error) {
	if !utf8.ValidString(s) {
		return "", errFightInput(field + " is not valid text")
	}
	s = markupTag.ReplaceAllString(s, "")
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '<' || r == '>':
			return -1
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > max {
		return "", errFightInput(fmt.Sprintf("%s is too long (at most %d characters)", field, max))
	}
	return s, nil
}

func fightSideOK(s string) bool {
	return s == SideHeroes || s == SideEnemies || s == SideOthers
}

func fightKindOK(k string) bool {
	switch k {
	case EventTurn, EventAbility, EventDamage, EventHeal, EventCondition, EventConditionEnd,
		EventDown, EventUp, EventMalice, EventNote:
		return true
	}
	return false
}

func fightNumber(field string, p *int) error {
	if p != nil && (*p < -maxFightNumber || *p > maxFightNumber) {
		return errFightInput(fmt.Sprintf("%s is out of range", field))
	}
	return nil
}

// DecodeFightInput reads a report body. Unknown fields are ignored so a
// sender may add fields before this side reads them.
func DecodeFightInput(body []byte) (FightInput, error) {
	var in FightInput
	if len(body) == 0 || len(body) > MaxFightBodyBytes {
		return in, errFightInput("request body is missing or too large")
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return in, errFightInput("the fight report is not valid: " + err.Error())
	}
	// Whether a combatant is hidden decides what a player's AI may read, so a
	// report that leaves it out is refused rather than read as "not hidden".
	var wire struct {
		Combatants []struct {
			Hidden *bool `json:"hidden"`
		} `json:"combatants"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return in, errFightInput("the fight report is not valid: " + err.Error())
	}
	for _, c := range wire.Combatants {
		if c.Hidden == nil {
			return in, errFightInput("each combatant must say whether it is hidden")
		}
	}
	return in, nil
}

// validateFight checks a report and returns it cleaned: text plain, numbers in
// range, and an event naming a key no combatant has is dropped: it cannot be
// tied to anyone, so it could not be hidden with them from the table.
func validateFight(in FightInput) (FightInput, error) {
	var err error
	out := in
	if out.Name, err = plainFightText("name", in.Name, MaxFightName); err != nil {
		return out, err
	}
	if out.Name == "" {
		return out, errFightInput("give the fight a name")
	}
	if out.Scene, err = plainFightText("scene", in.Scene, MaxFightScene); err != nil {
		return out, err
	}
	if out.Outcome, err = plainFightText("outcome", in.Outcome, MaxFightOutcome); err != nil {
		return out, err
	}
	out.EncounterID = strings.TrimSpace(in.EncounterID)
	if out.EncounterID != "" && !validToken(out.EncounterID) {
		return out, errFightInput("the encounter id is not valid")
	}
	if len(out.EncounterID) > 36 {
		return out, errFightInput("the encounter id is not valid")
	}
	if in.Status != FightRunning && in.Status != FightEnded {
		return out, errFightInput("status must be running or ended")
	}
	if in.StartedAt.IsZero() {
		return out, errFightInput("startedAt is required")
	}
	out.StartedAt = in.StartedAt.UTC()
	if in.EndedAt != nil {
		t := in.EndedAt.UTC()
		out.EndedAt = &t
	}
	if in.Round < 0 || in.Round > maxFightRound {
		return out, errFightInput(fmt.Sprintf("round must be between 0 and %d", maxFightRound))
	}
	if len(in.Combatants) > MaxFightCombatants {
		return out, errFightInput(fmt.Sprintf("a fight holds at most %d combatants", MaxFightCombatants))
	}
	if len(in.Events) > MaxFightEvents {
		return out, errFightInput(fmt.Sprintf("a fight holds at most %d events", MaxFightEvents))
	}
	keys := make(map[string]bool, len(in.Combatants))
	out.Combatants = make([]FightCombatant, 0, len(in.Combatants))
	for _, c := range in.Combatants {
		if !fightKeyPattern.MatchString(c.Key) {
			return out, errFightInput("a combatant's key must be letters and digits, 1 to 40 characters")
		}
		if keys[c.Key] {
			return out, errFightInput("two combatants share a key")
		}
		keys[c.Key] = true
		if !fightSideOK(c.Side) {
			return out, errFightInput("a combatant's side must be heroes, enemies or others")
		}
		if c.Name, err = plainFightText("a combatant's name", c.Name, MaxFightCombName); err != nil {
			return out, err
		}
		if c.PageID != "" && !validToken(c.PageID) {
			return out, errFightInput("a combatant's page id is not valid")
		}
		out.Combatants = append(out.Combatants, c)
	}
	known := func(k string) (bool, error) {
		if k == "" || keys[k] {
			return true, nil
		}
		if !fightKeyPattern.MatchString(k) {
			return false, errFightInput("an event names a combatant by a key that is not valid")
		}
		return false, nil
	}
	out.Events = make([]FightEvent, 0, len(in.Events))
	for _, ev := range in.Events {
		if !fightKindOK(ev.Kind) {
			return out, errFightInput("an event has a kind this log does not know")
		}
		if ev.Round < 0 || ev.Round > maxFightRound {
			return out, errFightInput(fmt.Sprintf("an event's round must be between 0 and %d", maxFightRound))
		}
		if ev.Tier != nil && (*ev.Tier < 1 || *ev.Tier > 3) {
			return out, errFightInput("an event's tier must be 1, 2 or 3")
		}
		for name, p := range map[string]*int{"amount": ev.Amount, "left": ev.Left, "total": ev.Total} {
			if err := fightNumber("an event's "+name, p); err != nil {
				return out, err
			}
		}
		if ev.Label, err = plainFightText("an event's label", ev.Label, MaxFightLabel); err != nil {
			return out, err
		}
		keep := true
		for _, k := range []string{ev.Who, ev.Target, ev.Turn} {
			ok, err := known(k)
			if err != nil {
				return out, err
			}
			keep = keep && ok
		}
		if keep {
			out.Events = append(out.Events, ev)
		}
	}
	return out, nil
}
