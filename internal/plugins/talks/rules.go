// Package talks runs a conversation with an NPC as a scene: the players see
// the NPC, the Director runs the game system's negotiation, and a hero's roll
// is made on the server.
//
// Every number comes from the campaign's game system (Rules). This package
// holds how a talk goes, never what an argument is worth.
package talks

import (
	"regexp"
	"slices"
	"strings"
)

// Delta is what an argument does to the two meters.
type Delta struct {
	Interest int `json:"interest"`
	Patience int `json:"patience"`
}

// Attitude is where an NPC can start, with its meters.
type Attitude struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Text     string `json:"text"`
	Interest int    `json:"interest"`
	Patience int    `json:"patience"`
}

// Motivation is one thing an NPC can care about (Cares) or be offended by
// (Offends), in the system's words.
type Motivation struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Cares   string `json:"cares"`
	Offends string `json:"offends"`
}

// Offer is the NPC's answer at one interest.
type Offer struct {
	Answer string `json:"answer"`
	Text   string `json:"text"`
}

// Stat is a characteristic a hero can argue with.
type Stat struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Rules is a game system's negotiation.
type Rules struct {
	SystemID    string
	Attitudes   []Attitude
	Motivations []Motivation
	Offers      map[int]Offer
	Min, Max    int
	// Appeal, Plain and Read are the three rows of a test: an argument about a
	// motivation, one about nothing the NPC cares about, and an attempt to
	// work out what they want.
	Appeal, Plain, Read [3]Delta
	// Reused, Pitfall and Lie need no roll.
	Reused, Pitfall, Lie Delta
	// Natural are the dice totals that leave patience at NaturalPatience on a
	// Plain argument. RepeatTier is the row the same Plain argument gets the
	// second time, 0 when the system has no such rule.
	Natural         []int
	NaturalPatience int
	RepeatTier      int
	// Language is the patience gained when this many heroes speak the NPC's
	// language, most heroes first.
	Language []LanguageBonus
	// Stats, Tiers, Critical and Skill are the system's own test.
	Stats    []Stat
	Tiers    [2]int
	Critical []int
	Skill    int
	// Words explain a term, by its slug, in the system's words.
	Words map[string]string
}

// LanguageBonus is one step of the language rule.
type LanguageBonus struct {
	Speakers int `json:"speakers"`
	Patience int `json:"patience"`
}

// Entry is one entry of a system's negotiation data.
type Entry struct {
	Slug, Name, Summary, Description string
	Properties                       map[string]any
}

// Test is a system's dice test, as a talk uses it.
type Test struct {
	Stats    []Stat
	Tiers    []int
	Critical []int
	Skill    int
}

// Entry slugs a system's negotiation data must use. They are the wire
// contract with the package; docs in .ai.md.
const (
	slugAppeal   = "argument-appeal-to-motivation"
	slugPlain    = "argument-no-motivation"
	slugReused   = "argument-motivation-reused"
	slugPitfall  = "argument-pitfall-used"
	slugLie      = "argument-caught-in-lie"
	slugRead     = "uncovering-motivations"
	slugLanguage = "language-and-patience"
)

// wordSlugs are the entries whose text the Director's screen explains with.
var wordSlugs = []string{"interest", "patience", "motivations", "pitfalls", slugAppeal, slugPlain, slugReused, slugPitfall, slugLie, slugRead, slugLanguage}

// BuildRules reads a system's negotiation entries and its dice test. It
// reports false when a needed entry is missing: a talk is then not offered,
// rather than run on numbers nobody published.
func BuildRules(systemID string, entries []Entry, test Test) (*Rules, bool) {
	r := &Rules{SystemID: systemID, Offers: map[int]Offer{}, Words: map[string]string{}, Critical: test.Critical, Skill: test.Skill}
	if len(test.Tiers) != 2 {
		return nil, false
	}
	r.Tiers = [2]int{test.Tiers[0], test.Tiers[1]}
	have := map[string]bool{}
	for _, e := range entries {
		p := e.Properties
		kind, _ := p["kind"].(string)
		if slices.Contains(wordSlugs, e.Slug) {
			r.Words[e.Slug] = opening(e.Description)
		}
		switch {
		case kind == "attitude":
			r.Attitudes = append(r.Attitudes, Attitude{Slug: strings.TrimPrefix(e.Slug, "attitude-"), Name: e.Name,
				Text: opening(e.Description), Interest: num(p["interest"]), Patience: num(p["patience"])})
		case kind == "motivation":
			r.Motivations = append(r.Motivations, Motivation{Slug: strings.TrimPrefix(e.Slug, "motivation-"), Name: e.Name,
				Cares: opening(e.Description), Offends: about(e.Description, "pitfall")})
		case kind == "offer":
			answer, _ := p["response"].(string)
			r.Offers[num(p["interest"])] = Offer{Answer: answer, Text: opening(e.Description)}
		case e.Slug == "interest":
			r.Min, r.Max = num(p["minimum"]), num(p["maximum"])
		case e.Slug == slugAppeal:
			r.Appeal, have[e.Slug] = tiers(p)
			r.Stats = statsNamed(p, test.Stats)
		case e.Slug == slugPlain:
			r.Plain, have[e.Slug] = tiers(p)
			if n, ok := p["natural"].(map[string]any); ok {
				r.NaturalPatience = num(n["patience"])
				for _, v := range list(n["rolls"]) {
					r.Natural = append(r.Natural, num(v))
				}
			}
			r.RepeatTier = min(max(num(p["repeat_tier"]), 0), 3)
		case e.Slug == slugRead:
			r.Read, have[e.Slug] = tiers(p)
		case e.Slug == slugReused:
			r.Reused, have[e.Slug] = delta(p), true
		case e.Slug == slugPitfall:
			r.Pitfall, have[e.Slug] = delta(p), true
		case e.Slug == slugLie:
			r.Lie, have[e.Slug] = delta(p), true
		case e.Slug == slugLanguage:
			for _, v := range list(p["patience_bonus"]) {
				if m, ok := v.(map[string]any); ok && num(m["speakers"]) > 0 {
					r.Language = append(r.Language, LanguageBonus{Speakers: num(m["speakers"]), Patience: num(m["patience"])})
				}
			}
			slices.SortFunc(r.Language, func(a, b LanguageBonus) int { return b.Speakers - a.Speakers })
		}
	}
	for _, s := range []string{slugAppeal, slugPlain, slugReused, slugPitfall, slugLie, slugRead} {
		if !have[s] {
			return nil, false
		}
	}
	if len(r.Attitudes) == 0 || len(r.Motivations) == 0 || len(r.Stats) == 0 || r.Max <= r.Min || r.Max > maxMeter {
		return nil, false
	}
	for i := r.Min; i <= r.Max; i++ {
		if r.Offers[i].Answer == "" {
			return nil, false
		}
	}
	return r, true
}

// maxMeter bounds a meter a screen can draw.
const maxMeter = 12

// statsNamed keeps the characteristics the test's own line names ("Power Roll
// + Reason, Intuition, or Presence"), in that line's order.
func statsNamed(p map[string]any, all []Stat) []Stat {
	line, _ := p["roll"].(string)
	line = strings.ToLower(line)
	var out []Stat
	for _, s := range all {
		if s.Label != "" && strings.Contains(line, strings.ToLower(s.Label)) {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b Stat) int {
		return strings.Index(line, strings.ToLower(a.Label)) - strings.Index(line, strings.ToLower(b.Label))
	})
	return out
}

func tiers(p map[string]any) (out [3]Delta, ok bool) {
	t, _ := p["tiers"].(map[string]any)
	for i, k := range []string{"t1", "t2", "t3"} {
		m, is := t[k].(map[string]any)
		if !is {
			return out, false
		}
		out[i] = delta(m)
	}
	return out, true
}

func delta(p map[string]any) Delta {
	return Delta{Interest: num(p["interest"]), Patience: num(p["patience"])}
}

func num(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

func list(v any) []any { l, _ := v.([]any); return l }

// maxWords bounds one explanation, in runes.
const maxWords = 340

var sentenceRe = regexp.MustCompile(`[^.!?]+[.!?]+["”’)]*(\s|$)`)

// opening is a text's first paragraph, cut after the last whole sentence that
// fits, and before any sentence that leads into a table.
func opening(text string) string {
	para, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return sentences(para)
}

// about is the opening of the first paragraph that mentions word.
func about(text, word string) string {
	for _, para := range strings.Split(text, "\n") {
		if strings.Contains(strings.ToLower(para), word) {
			return sentences(para)
		}
	}
	return ""
}

func sentences(para string) string {
	para = strings.Join(strings.Fields(para), " ")
	parts := sentenceRe.FindAllString(para, -1)
	if len(parts) == 0 {
		return clip(para, maxWords)
	}
	out := ""
	for _, s := range parts {
		if strings.HasSuffix(strings.TrimSpace(s), ":") || out != "" && len([]rune(out+s)) > maxWords {
			break
		}
		out += s
	}
	return strings.TrimSpace(clip(out, maxWords))
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return s
}

func (r *Rules) motivation(slug string) (Motivation, bool) {
	for _, m := range r.Motivations {
		if m.Slug == slug {
			return m, true
		}
	}
	return Motivation{}, false
}

func (r *Rules) attitude(slug string) Attitude {
	first := r.Attitudes[0]
	for _, a := range r.Attitudes {
		if a.Slug == slug {
			return a
		}
		if a.Slug == "neutral" {
			first = a
		}
	}
	return first
}

func (r *Rules) clamp(n int) int { return min(max(n, r.Min), r.Max) }

func (r *Rules) languageBonus(speakers int) int {
	for _, l := range r.Language {
		if speakers >= l.Speakers {
			return l.Patience
		}
	}
	return 0
}

// tierOf is the row (1 to 3) a roll lands on; a critical is always the top.
func (r *Rules) tierOf(total, natural int) int {
	switch {
	case slices.Contains(r.Critical, natural) || total > r.Tiers[1]:
		return 3
	case total > r.Tiers[0]:
		return 2
	}
	return 1
}
