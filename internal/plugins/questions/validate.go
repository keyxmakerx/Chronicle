package questions

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limits. They bound the stored document and so a request body; the widget
// keeps to the same numbers as a courtesy.
const (
	MaxNameChars = 160
	MaxLineChars = 300
	MaxAngle     = 120
	MaxNote      = 60
	MaxSkillChar = 40
	MaxSkills    = 6
	MaxLayers    = 12
	MaxWrong     = 6
	MaxAngles    = 12
	MaxIDChars   = 64
	// MaxPerPage keeps one page's block a list a DM can scan.
	MaxPerPage = 10
	// MaxPending bounds the suggestions one player can leave waiting.
	MaxPending = 3
	// MaxTries bounds the kept record of tries until the Director resets.
	MaxTries = 60
	// MaxBodyBytes is well above the largest legal question and low enough
	// that a junk body is refused.
	MaxBodyBytes = 32 << 10
)

// validToken reports whether s is a short safe id: letters, digits, _ and -,
// so an id can never carry markup or path characters.
func validToken(s string) bool {
	if s == "" || len(s) > MaxIDChars {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

// cleanLine checks one line of plain text, trimmed, so stored text is always
// safe to show with textContent and to log.
func cleanLine(field, s string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		return "", errInvalid(field + " is not valid text")
	}
	if utf8.RuneCountInString(s) > max {
		return "", errInvalid(fmt.Sprintf("%s is too long (at most %d characters)", field, max))
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", errInvalid(field + " contains a character that is not allowed")
		}
	}
	return s, nil
}

// needLine is cleanLine for text that must not be empty.
func needLine(field, s string, max int) (string, error) {
	s, err := cleanLine(field, s, max)
	if err != nil {
		return "", err
	}
	if s == "" {
		return "", errInvalid("write something for the " + field)
	}
	return s, nil
}

// uniqueIDs checks every id is a safe token and none repeats.
func uniqueIDs(what string, ids []string) error {
	seen := map[string]bool{}
	for _, id := range ids {
		if !validToken(id) || seen[id] {
			return errInvalid("a " + what + " has a bad id")
		}
		seen[id] = true
	}
	return nil
}

// validateSetup checks a save body against the system's choices and returns
// its cleaned name, test and lines. Characteristics and difficulties must be
// ones the system offers; a system with no difficulties takes none.
func validateSetup(in SaveInput, c RuleChoices) (name string, t Test, layers, wrong []Line, angles []Angle, err error) {
	if name, err = needLine("question", in.Name, MaxNameChars); err != nil {
		return
	}
	if t, err = validateTest(in.Test, c); err != nil {
		return
	}
	if len(in.Layers) > MaxLayers {
		err = errInvalid(fmt.Sprintf("a question has at most %d layers", MaxLayers))
		return
	}
	if len(in.Wrong) > MaxWrong {
		err = errInvalid(fmt.Sprintf("a question has at most %d wrong answers", MaxWrong))
		return
	}
	if len(in.Angles) > MaxAngles {
		err = errInvalid(fmt.Sprintf("a question has at most %d angles", MaxAngles))
		return
	}
	if layers, err = lines("layer", in.Layers); err != nil {
		return
	}
	if wrong, err = lines("wrong answer", in.Wrong); err != nil {
		return
	}
	// Ids are unique across layers and wrong answers, so a revealed line is
	// never mistaken for the other kind.
	all := make([]string, 0, len(layers)+len(wrong))
	for _, l := range layers {
		all = append(all, l.ID)
	}
	for _, l := range wrong {
		all = append(all, l.ID)
	}
	if err = uniqueIDs("layer or wrong answer", all); err != nil {
		return
	}
	ids := make([]string, 0, len(in.Angles))
	for _, a := range in.Angles {
		ids = append(ids, a.ID)
		var text, note string
		if text, err = needLine("angle", a.Text, MaxAngle); err != nil {
			return
		}
		if note, err = cleanLine("angle's note", a.Note, MaxNote); err != nil {
			return
		}
		angles = append(angles, Angle{ID: a.ID, Text: text, Note: note})
	}
	err = uniqueIDs("angle", ids)
	return
}

func lines(what string, in []Line) ([]Line, error) {
	out := make([]Line, 0, len(in))
	for _, l := range in {
		text, err := needLine(what, l.Text, MaxLineChars)
		if err != nil {
			return nil, err
		}
		out = append(out, Line{ID: l.ID, Text: text})
	}
	return out, nil
}

func validateTest(t Test, c RuleChoices) (Test, error) {
	out := Test{Skills: []string{}}
	if t.Characteristic != "" {
		ok := false
		for _, s := range c.Characteristics {
			ok = ok || s.Key == t.Characteristic
		}
		if !ok {
			return Test{}, errInvalid("that characteristic is not one the game system offers")
		}
		out.Characteristic = t.Characteristic
	}
	if t.Difficulty != "" {
		ok := false
		for _, d := range c.Difficulties {
			ok = ok || d.Key == t.Difficulty
		}
		if !ok {
			return Test{}, errInvalid("that difficulty is not one the game system offers")
		}
		out.Difficulty = t.Difficulty
	}
	if len(t.Skills) > MaxSkills {
		return Test{}, errInvalid(fmt.Sprintf("a test names at most %d skills", MaxSkills))
	}
	seen := map[string]bool{}
	for _, s := range t.Skills {
		s, err := cleanLine("skill", s, MaxSkillChar)
		if err != nil {
			return Test{}, err
		}
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out.Skills = append(out.Skills, s)
	}
	return out, nil
}

// carry builds the stored document for a changed setup, keeping what play
// has recorded for every id that survives: revealed layers, handed-out wrong
// answers, used angles and the player's pending suggestions. A learned line
// whose layer or answer was removed goes with it.
func carry(prev doc, t Test, layers, wrong []Line, angles []Angle) doc {
	next := doc{Test: t, Layers: []LayerState{}, Wrong: []WrongState{}, Angles: []AngleState{}, Learned: []Learned{}, Tries: prev.Tries}
	if next.Tries == nil {
		next.Tries = []Try{}
	}
	revealed := map[string]bool{}
	for _, l := range prev.Layers {
		revealed[l.ID] = l.Revealed
	}
	handed := map[string]WrongState{}
	for _, w := range prev.Wrong {
		handed[w.ID] = w
	}
	for _, l := range layers {
		next.Layers = append(next.Layers, LayerState{Line: l, Revealed: revealed[l.ID]})
	}
	for _, l := range wrong {
		w := handed[l.ID]
		next.Wrong = append(next.Wrong, WrongState{Line: l, Handed: w.Handed, Hero: w.Hero})
	}
	old := map[string]AngleState{}
	for _, a := range prev.Angles {
		old[a.ID] = a
	}
	for _, a := range angles {
		o := old[a.ID]
		next.Angles = append(next.Angles, AngleState{Angle: a, Used: o.Used, Pending: o.Pending, By: o.By, Name: o.Name})
	}
	// Pending suggestions are the players' to make and the Director's to
	// answer, never part of a setup save.
	have := map[string]bool{}
	for _, a := range next.Angles {
		have[a.ID] = true
	}
	for _, a := range prev.Angles {
		if a.Pending && !have[a.ID] {
			next.Angles = append(next.Angles, a)
		}
	}
	live := map[string]bool{}
	for _, l := range next.Layers {
		live[l.ID] = l.Revealed
	}
	for _, w := range next.Wrong {
		live[w.ID] = w.Handed
	}
	for _, l := range prev.Learned {
		if live[l.Ref] {
			next.Learned = append(next.Learned, l)
		}
	}
	return next
}
