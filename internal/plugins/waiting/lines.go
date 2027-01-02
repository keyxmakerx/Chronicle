// lines.go turns what the sources read into the words people see. Everything
// here is pure, so who reads what is table-tested without a database.
package waiting

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// emptiedDays is how long an emptied sheet stays on the list.
const emptiedDays = 14

// quietDays is how long a player has a fix to themselves when no game night is
// planned to hand it on.
const quietDays = 3

func heroKey(id string) string     { return "hero:" + id }
func creatureKey(id string) string { return "creature:" + id }
func emptiedKey(row int64) string  { return "emptied:" + strconv.FormatInt(row, 10) }

func pageURL(campaignID, entityID string) string {
	return "/campaigns/" + campaignID + "/entities/" + entityID
}

// ListURL is the page that shows a campaign's list on its own.
func ListURL(campaignID string) string { return "/campaigns/" + campaignID + "/waiting" }

// daysUntil is how many days off a night is on the reader's own calendar.
func daysUntil(n *Night, now time.Time) (int, bool) {
	if n == nil {
		return 0, false
	}
	d, err := time.Parse("2006-01-02", n.Date)
	if err != nil {
		return 0, false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	return int(d.Sub(today).Hours() / 24), true
}

// gameSoon reports whether the next game is tomorrow or today.
func gameSoon(n *Night, now time.Time) bool {
	days, ok := daysUntil(n, now)
	return ok && days >= 0 && days <= 1
}

// playsWords says when a hero plays next: "Plays tomorrow."
func playsWords(n *Night, now time.Time) string {
	days, ok := daysUntil(n, now)
	switch {
	case !ok || days < 0:
		return ""
	case days == 0:
		return "Plays today."
	case days == 1:
		return "Plays tomorrow."
	}
	d, _ := time.Parse("2006-01-02", n.Date)
	if days < 7 {
		return "Plays on " + d.Format("Monday") + "."
	}
	return "Plays on " + d.Format("January 2") + "."
}

// joinAnd reads a list as "A", "A and B" or "A, B and C".
func joinAnd(ws []string) string {
	if len(ws) < 2 {
		return strings.Join(ws, "")
	}
	return strings.Join(ws[:len(ws)-1], ", ") + " and " + ws[len(ws)-1]
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// labels are the words of ns, cut to max with the rest counted.
func labels(ns []Need, max int) string {
	var ws []string
	for i, n := range ns {
		if i == max-1 && len(ns) > max {
			ws = append(ws, fmt.Sprintf("%d more", len(ns)-i))
			break
		}
		ws = append(ws, n.Label)
	}
	return joinAnd(ws)
}

// isAre is the verb for a list of labels; one label can be plural by itself
// ("skills"), though not every s is ("class").
func isAre(ns []Need) string {
	if w := ns[0].Label; len(ns) == 1 && (!strings.HasSuffix(w, "s") || strings.HasSuffix(w, "ss")) {
		return "is"
	}
	return "are"
}

// markOf changes when the set of missing things does.
func markOf(ns []Need) string {
	ks := make([]string, len(ns))
	for i, n := range ns {
		ks[i] = n.Key
	}
	return clip(strings.Join(ks, ","), 64)
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func sentence(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

// heroLine is a hero a Director can see to. told is when its player was told.
func heroLine(campaignID string, h Hero, n *Night, now time.Time, told *time.Time, self string) Line {
	rest := h.Missing[1:]
	also := ""
	if len(rest) > 0 {
		also = fmt.Sprintf("%s %s missing too.", capital(labels(rest, 3)), isAre(rest))
	}
	who := ""
	l := Line{
		Key: heroKey(h.ID), Title: h.Name + " has no " + h.Missing[0].Label,
		Count: 1, mark: markOf(h.Missing), name: h.Name, url: pageURL(campaignID, h.ID),
	}
	l.Actions = []Action{{Kind: ActLink, Label: "Finish " + h.Name, URL: l.url}}
	if h.PlayerID != "" && h.PlayerID != self && h.PlayerName != "" {
		l.player = h.PlayerID
		ask := "Ask " + h.PlayerName
		if told != nil {
			who = h.PlayerName + " was told " + dayWords(told.In(now.Location()), now) + "."
			ask = "Remind " + h.PlayerName
		}
		l.Actions = append(l.Actions, Action{Kind: ActRemind, Label: ask})
	}
	l.Actions = append(l.Actions, hide)
	l.Why = sentence(playsWords(n, now), also, who)
	return l
}

var hide = Action{Kind: ActHide, Label: "Not now"}

func dayWords(t, now time.Time) string {
	day := func(x time.Time) time.Time { return time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.UTC) }
	switch days := int(day(now).Sub(day(t)).Hours() / 24); {
	case days <= 0:
		return "today"
	case days == 1:
		return "yesterday"
	case days < 7:
		return "on " + t.Format("Monday")
	}
	return "on " + t.Format("January 2")
}

func creatureLine(campaignID string, c Creature) Line {
	u := pageURL(campaignID, c.ID)
	return Line{
		Key: creatureKey(c.ID), Title: c.Name + " has no " + c.Missing[0].Label,
		Why: "It’s in " + c.Encounter + ", which is ready to run.", Count: 1,
		Actions: []Action{{Kind: ActLink, Label: "Add it", URL: u}, hide},
		mark:    markOf(c.Missing), url: u,
	}
}

func emptiedLine(campaignID string, e Emptied, now time.Time) Line {
	u := pageURL(campaignID, e.EntityID)
	at := e.At.In(now.Location())
	return Line{
		Key: emptiedKey(e.RowID), Title: "A sync emptied " + e.Name + "’s sheet",
		Why:   fmt.Sprintf("%s went blank %s at %s.", capital(labels(e.Lost, 3)), dayWords(at, now), at.Format("3:04 PM")),
		Count: 1,
		Actions: []Action{
			{Kind: ActPutBack, Label: "Put them back", URL: fmt.Sprintf("/campaigns/%s/waiting/put-back/%s/%d", campaignID, e.EntityID, e.RowID)},
			{Kind: ActLink, Label: "See what changed", URL: u + "#sheet-history"},
			hide,
		},
		mark: markOf(e.Lost), lost: true, at: e.At, name: e.Name, url: u,
	}
}

func requestLine(r Request) Line {
	return Line{
		Key: "request:" + r.Key, Title: r.Title, Why: r.Why, Count: max(r.Count, 1),
		Actions: []Action{{Kind: ActLink, Label: "Look at it", URL: r.URL}, hide},
		mark:    strconv.Itoa(r.Count), url: r.URL,
	}
}

// heroLineFor is what the hero's own player reads.
func heroLineFor(campaignID string, h Hero, n *Night, now time.Time) HeroLine {
	l := HeroLine{
		HeroID: h.ID, Label: "Finish " + h.Name, URL: pageURL(campaignID, h.ID),
		Why:  fmt.Sprintf("%s %s missing.", capital(labels(h.Missing, 3)), isAre(h.Missing)),
		name: h.Name, mark: markOf(h.Missing),
	}
	l.Title = h.Name + " isn’t ready to play"
	if when := strings.TrimSuffix(strings.TrimPrefix(playsWords(n, now), "Plays "), "."); when != "" {
		l.Title = h.Name + " isn’t ready and plays " + when
	}
	for _, m := range h.Missing {
		l.Lacks = append(l.Lacks, m.Label)
	}
	return l
}

// reachesDirector is the "player first" rule: a hero its player can finish
// waits with the player until the day before the game. With no game planned it
// waits quietDays after the player could first see it.
func reachesDirector(h Hero, n *Night, now time.Time, st State, self string) bool {
	if h.PlayerID == "" || h.PlayerID == self || h.PlayerName == "" {
		return true
	}
	if days, ok := daysUntil(n, now); ok && days >= 0 {
		return days <= 1
	}
	return st.FirstSeen != nil && now.Sub(*st.FirstSeen) >= quietDays*24*time.Hour
}

// hidden reports whether "Not now" still holds: until the line changes, or the
// day before the game comes round.
func hidden(st State, mark string, n *Night, now time.Time) bool {
	if st.HiddenAt == nil || st.HiddenMark != mark {
		return false
	}
	if !gameSoon(n, now) {
		return true
	}
	d, _ := time.Parse("2006-01-02", n.Date)
	eve := time.Date(d.Year(), d.Month(), d.Day()-1, 0, 0, 0, 0, now.Location())
	return !st.HiddenAt.Before(eve)
}

// Key names the line to Hide.
func (l HeroLine) Key() string { return heroKey(l.HeroID) }

// Count is how many things the lines stand for.
func Count(ls []Line) int {
	n := 0
	for _, l := range ls {
		n += max(l.Count, 1)
	}
	return n
}
