package encounters

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
)

// AIFights is the `fights` lookup (aiplug): the log of fights that have been
// played, from Foundry and from the Fight tab, so the campaign's AI can read
// how a fight went after it is over. It only reads.
//
// What a reader may see is decided here from who is asking, never by the
// sender of a record: the Director team reads everything; anyone else reads
// what the table saw (see forTable).
type AIFights struct {
	svc  FightRecordService
	zone aiplug.NightZone
}

// NewAIFights builds the lookup over the fight log.
func NewAIFights(svc FightRecordService) *AIFights { return &AIFights{svc: svc} }

// WithNightZone sets how the `night` key finds the table's time zone; without
// it a night is read in UTC.
func (l *AIFights) WithNightZone(z aiplug.NightZone) *AIFights { l.zone = z; return l }

var _ aiplug.Lookup = (*AIFights)(nil)

// Sizes of one answer.
const (
	aiFightsListed = 20
	// aiFightsMatches is how many fights a name or day is looked up among,
	// the newest shown in full and the rest named.
	aiFightsMatches = 10
)

func (*AIFights) LookupInfo() aiplug.LookupInfo {
	return aiplug.LookupInfo{
		What:    "fights",
		Aliases: []string{"fight-log", "combats", "past-fights"},
		Keys:    "`name` (part of a fight's name), `night` (a game night's date, YYYY-MM-DD), `date` (YYYY-MM-DD, UTC)",
		Brief:   "the fights that have been played, from Foundry and the DM Screen's Fight tab. With no keys, the newest 20; with `name`, `night` or `date`, one fight in full, round by round: who was in it, who used what on whom, damage, conditions and who went down. A player's key reads only what the table saw: no hidden creatures, no Malice and no monster Stamina",
		Tool: aiplug.Tool{
			Name: "fights", Title: "Fights", Did: "Looked at past fights",
			Desc:       "The fights that have been played, newest first, from Foundry and the Fight tab. With no arguments, the newest 20: name, day, where it was played, whether it is over, rounds, outcome and who went down. With `name` (part of a fight's name) or `date` (the day it started, YYYY-MM-DD, UTC), one fight in full, written round by round and turn by turn. A fight still running says so at the top. The Director's key reads everything, including hidden creatures, Malice and monsters' Stamina left.",
			PlayerDesc: "The fights that have been played, newest first. With no arguments, the newest 20. With `name` (part of a fight's name) or `date` (the day it started, YYYY-MM-DD, UTC), one fight round by round. You read what the table saw: creatures the table had not met, the Director's Malice and monsters' Stamina left are left out.",
			Args: []aiplug.Arg{
				{Key: "name", Desc: "Part of the fight's name."},
				{Key: "night", Desc: "A game night's date, YYYY-MM-DD: the fights started from noon that day to noon the next, where the table plays. Use this for an evening game, which a UTC day can split."},
				{Key: "date", Desc: "The day the fight started, as YYYY-MM-DD in UTC."},
			},
		},
	}
}

// Answer reads the log as the Actor and writes it as markdown.
func (l *AIFights) Answer(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (string, string, error) {
	name := strings.TrimSpace(r.Name)
	if name == "" {
		name = r.Str("name")
	}
	var day time.Time
	if r.Has("date") {
		d := r.Date("date")
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			return "Fights", "", aiplug.BadRequestf("date: %q is not a day written YYYY-MM-DD", d)
		}
		day = t
	}
	from, to, isNight, err := aiplug.Night(ctx, campaignID, r, l.zone)
	if err != nil {
		return "Fights", "", err
	}
	if isNight && !day.IsZero() {
		return "Fights", "", aiplug.BadRequestf("give `night` or `date`, not both")
	}
	when := FightFilter{Day: day, From: from, To: to}
	director := a.CanAuthorDmOnly()
	if name == "" && day.IsZero() && !isNight {
		recs, err := l.svc.Find(ctx, campaignID, FightFilter{}, aiFightsListed)
		if err != nil {
			return "Fights", "", err
		}
		return "Fights", writeFightList(recs, director), nil
	}
	recs, err := l.match(ctx, campaignID, name, when, director)
	if err != nil {
		return "Fights", "", err
	}
	chip := "Fights"
	if len(recs) == 0 {
		what := aiplug.Quote(name)
		if name == "" {
			what = r.Date("date")
			if isNight {
				what = "the night of " + r.Date("night")
			}
		}
		return chip, "", aiplug.BadRequestf("no fight matches %s", what)
	}
	rec := recs[0]
	if !director {
		rec = forTable(rec)
	}
	chip += " · " + rec.Name
	var b strings.Builder
	writeFight(&b, rec, director)
	if len(recs) > 1 {
		b.WriteString("\n### Other fights that match\n\n")
		var lines []string
		for _, o := range recs[1:] {
			if !director {
				o = forTable(o)
			}
			lines = append(lines, fmt.Sprintf("- %s, %s", o.Name, fightDay(o.StartedAt)))
		}
		aiplug.WriteLines(&b, lines)
		b.WriteString("\nAsk again with a longer `name`, or `date`, for one of these.\n")
	}
	return chip, b.String(), nil
}

// match finds the fights a name or day asks for. The Director's name is
// matched against the stored one. Anyone else is matched only against the name
// they are shown (forTable), in code, so the search cannot be used to probe
// the Director's fight names.
func (l *AIFights) match(ctx context.Context, campaignID, name string, when FightFilter, director bool) ([]FightRecord, error) {
	if director {
		when.Name = name
		return l.svc.Find(ctx, campaignID, when, aiFightsMatches)
	}
	recs, err := l.svc.Find(ctx, campaignID, when, MaxFightRecords)
	if err != nil {
		return nil, err
	}
	if name == "" {
		if len(recs) > aiFightsMatches {
			recs = recs[:aiFightsMatches]
		}
		return recs, nil
	}
	want := strings.ToLower(name)
	var out []FightRecord
	for _, rec := range recs {
		if strings.Contains(strings.ToLower(forTable(rec).Name), want) {
			out = append(out, rec)
			if len(out) == aiFightsMatches {
				break
			}
		}
	}
	return out, nil
}

// forTable is a record as the table saw it, for anyone but the Director team:
// a hidden combatant is dropped with every event that names it (as who, target
// or turn), Malice is the Director's and goes, and Stamina left is shown only
// for heroes, since a monster's is the Director's to say. The fight's own name
// is the Director's too (it is the encounter's name and may give the plot
// away), so the table is shown the scene it was played in, or "A fight";
// note events are free text from the sender and go as well. The outcome stays:
// the Foundry module writes only "The heroes won" or nothing, and the Fight
// tab writes none. The record passed in is not changed.
func forTable(rec FightRecord) FightRecord {
	hidden := map[string]bool{}
	side := map[string]string{}
	out := rec
	out.Name = rec.Scene
	if out.Name == "" {
		out.Name = "A fight"
	}
	out.Combatants = make([]FightCombatant, 0, len(rec.Combatants))
	for _, c := range rec.Combatants {
		if c.Hidden {
			hidden[c.Key] = true
			continue
		}
		side[c.Key] = c.Side
		out.Combatants = append(out.Combatants, c)
	}
	out.Events = make([]FightEvent, 0, len(rec.Events))
	for _, ev := range rec.Events {
		if ev.Kind == EventMalice || ev.Kind == EventNote || hidden[ev.Who] || hidden[ev.Target] || hidden[ev.Turn] {
			continue
		}
		// Left is the Stamina of whoever took the event: the target, or the
		// actor when there is none. An event naming nobody shows no number.
		subject := ev.Target
		if subject == "" {
			subject = ev.Who
		}
		if side[subject] != SideHeroes {
			ev.Left = nil
		}
		out.Events = append(out.Events, ev)
	}
	return out
}

func fightDay(t time.Time) string { return t.UTC().Format("2 Jan 2006") }

func fightTime(t time.Time) string { return t.UTC().Format("2 Jan 2006 15:04") + " UTC" }

func fightOrigin(origin string) string {
	if origin == FightOriginFoundry {
		return "Foundry"
	}
	return "the Fight tab"
}

func fightRounds(n int) string {
	if n == 1 {
		return "1 round"
	}
	return strconv.Itoa(n) + " rounds"
}

// downNames lists the combatants a record says were down.
func downNames(rec FightRecord) []string {
	var out []string
	for _, c := range rec.Combatants {
		if c.Down {
			out = append(out, c.Name)
		}
	}
	return out
}

// writeFightList is the no-argument answer: the newest fights, one line each.
func writeFightList(recs []FightRecord, director bool) string {
	var b strings.Builder
	b.WriteString("## Fights\n\nNewest first. Times are UTC. Ask with `name` or `date` for one fight in full.\n\n")
	if len(recs) == 0 {
		b.WriteString("No fights kept yet.\n")
		return b.String()
	}
	var lines []string
	for _, rec := range recs {
		if !director {
			rec = forTable(rec)
		}
		parts := []string{fightDay(rec.StartedAt), "played in " + fightOrigin(rec.Origin)}
		if rec.Status == FightRunning {
			parts = append(parts, "in progress")
		} else {
			parts = append(parts, "ended")
		}
		parts = append(parts, fightRounds(rec.Rounds))
		if rec.Outcome != "" {
			parts = append(parts, rec.Outcome)
		}
		if down := downNames(rec); len(down) > 0 {
			parts = append(parts, "down: "+strings.Join(down, ", "))
		}
		lines = append(lines, fmt.Sprintf("- **%s**: %s", rec.Name, strings.Join(parts, " · ")))
	}
	aiplug.WriteLines(&b, lines)
	return b.String()
}

// writeFight writes one fight: a header, who was in it, then the events by
// round and turn.
func writeFight(b *strings.Builder, rec FightRecord, director bool) {
	fmt.Fprintf(b, "## Fight · %s\n\n", rec.Name)
	if rec.Status == FightRunning {
		fmt.Fprintf(b, "In progress, as of %s.\n\n", fightTime(rec.UpdatedAt))
	}
	head := []string{"played in " + fightOrigin(rec.Origin)}
	if rec.Scene != "" {
		head = append(head, "scene "+rec.Scene)
	}
	head = append(head, "started "+fightTime(rec.StartedAt))
	if rec.EndedAt != nil && rec.Status == FightEnded {
		head = append(head, "ended "+fightTime(*rec.EndedAt))
	}
	head = append(head, fightRounds(rec.Rounds))
	b.WriteString(strings.Join(head, " · ") + "\n")
	if rec.Outcome != "" {
		fmt.Fprintf(b, "\nOutcome: %s\n", rec.Outcome)
	}

	names := map[string]string{}
	for _, side := range []struct{ key, title string }{{SideHeroes, "Heroes"}, {SideEnemies, "Enemies"}, {SideOthers, "Others"}} {
		var who []string
		for _, c := range rec.Combatants {
			if c.Side != side.key {
				continue
			}
			names[c.Key] = c.Name
			n := c.Name
			var marks []string
			if c.Down {
				marks = append(marks, "down")
			}
			if director && c.Hidden {
				marks = append(marks, "hidden from players")
			}
			if len(marks) > 0 {
				n += " (" + strings.Join(marks, ", ") + ")"
			}
			who = append(who, n)
		}
		if len(who) > 0 {
			fmt.Fprintf(b, "\n%s: %s\n", side.title, strings.Join(who, ", "))
		}
	}
	if len(rec.Events) == 0 {
		b.WriteString("\nNo events were kept for this fight.\n")
		return
	}
	nameOf := func(key string) string {
		if n, ok := names[key]; ok {
			return n
		}
		return key
	}
	b.WriteString("\n")
	var lines []string
	for _, g := range groupFightEvents(rec.Events) {
		head := ""
		switch {
		case g.turn != "":
			head = fmt.Sprintf("Round %d · %s's turn: ", g.round, nameOf(g.turn))
		default:
			head = fmt.Sprintf("Round %d: ", g.round)
		}
		var parts []string
		for _, ev := range g.events {
			if p := eventText(ev, nameOf); p != "" {
				parts = append(parts, p)
			}
		}
		if len(parts) == 0 {
			lines = append(lines, "- "+strings.TrimSuffix(head, ": ")+".")
			continue
		}
		lines = append(lines, "- "+head+strings.Join(parts, "; "))
	}
	aiplug.WriteLines(b, lines)
}

// eventGroup is the run of events in one round on one combatant's turn.
type eventGroup struct {
	round  int
	turn   string
	events []FightEvent
}

// groupFightEvents cuts the events, in the order kept, into runs of one round
// and one turn. A turn event names whose turn begins when the sender left
// the turn field empty.
func groupFightEvents(events []FightEvent) []eventGroup {
	var out []eventGroup
	for _, ev := range events {
		turn := ev.Turn
		if turn == "" && ev.Kind == EventTurn {
			turn = ev.Who
		}
		if n := len(out); n == 0 || out[n-1].round != ev.Round || out[n-1].turn != turn {
			out = append(out, eventGroup{round: ev.Round, turn: turn})
		}
		out[len(out)-1].events = append(out[len(out)-1].events, ev)
	}
	return out
}

// eventText is one event as a clause; "" for an event that only opens a turn.
func eventText(ev FightEvent, nameOf func(string) string) string {
	who, target := "", ""
	if ev.Who != "" {
		who = nameOf(ev.Who)
	}
	if ev.Target != "" {
		target = nameOf(ev.Target)
	}
	// The one the event happened to: the target, or the actor when none.
	subject := target
	if subject == "" {
		subject = who
	}
	num := func(p *int) string { return strconv.Itoa(*p) }
	var s string
	switch ev.Kind {
	case EventTurn:
		return ""
	case EventAbility:
		s = who
		if s == "" {
			s = "Someone"
		}
		s += " used " + labelOr(ev.Label, "an ability")
		if target != "" {
			s += " on " + target
		}
		var bits []string
		if ev.Tier != nil {
			bits = append(bits, "tier "+num(ev.Tier))
		}
		if ev.Total != nil {
			bits = append(bits, num(ev.Total))
		}
		if len(bits) > 0 {
			s += " (" + strings.Join(bits, ", ") + ")"
		}
		return s
	case EventDamage:
		s = labelOr(subject, "Someone") + " took "
		if ev.Amount != nil {
			s += num(ev.Amount)
		} else {
			s += "damage"
		}
		if ev.Label != "" {
			s += " " + ev.Label
		}
	case EventHeal:
		s = labelOr(subject, "Someone") + " healed "
		if ev.Amount != nil {
			s += num(ev.Amount)
		}
		s = strings.TrimSuffix(s, " ")
	case EventCondition:
		s = labelOr(subject, "Someone") + " is " + labelOr(ev.Label, "affected")
		return s
	case EventConditionEnd:
		return labelOr(subject, "Someone") + " is no longer " + labelOr(ev.Label, "affected")
	case EventDown:
		return labelOr(subject, "Someone") + " went down"
	case EventUp:
		return labelOr(subject, "Someone") + " got back up"
	case EventMalice:
		s = "Malice"
		if ev.Label != "" {
			s += ": " + ev.Label
		}
		if ev.Amount != nil {
			s += " (" + num(ev.Amount) + ")"
		}
		return s
	default:
		return labelOr(ev.Label, "")
	}
	if ev.Left != nil {
		s += ", " + num(ev.Left) + " left"
	}
	return s
}

func labelOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
