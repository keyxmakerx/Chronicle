package homebrew

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// OnlyIfAction is the name of the "Only if…" step.
const OnlyIfAction = "only-if"

// maxIsChars bounds the value an "Only if…" step compares with.
const maxIsChars = 80

// OnlyIf is the generic test step: it reads one value the rule's When
// carried (a card's kind, a roll's total) and, when it is not what the rule
// asks for, skips the rest of the rule. It belongs to no owner, so any When
// that declares what it Carries can be tested; the app registers it beside
// every other owner's actions.
func OnlyIf() ActionDef {
	return ActionDef{
		Name: OnlyIfAction, Label: "Only if…",
		Fields: []Field{
			{Name: "test", Label: "The value", Type: FieldChoice, From: FromCarried},
			{Name: "is", Label: "Is", Type: FieldText, Hint: `For a number, write 15, "15 or more" or "3 or less".`},
		},
		Says:  "only if {test} is {is}",
		Check: checkOnlyIf,
		Needs: needOnlyIf,
		Gate:  gateOnlyIf,
	}
}

// onlyIfArgs is the step's args: which carried value and what it must be.
type onlyIfArgs struct {
	Test string `json:"test"`
	Is   string `json:"is"`
}

func checkOnlyIf(_ context.Context, _ string, raw json.RawMessage) (json.RawMessage, error) {
	var a onlyIfArgs
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return nil, errInvalid("the test takes the name of a value and what it must be")
	}
	a.Test = strings.TrimSpace(a.Test)
	if !fieldNameRe.MatchString(a.Test) {
		return nil, errInvalid("name the value to test, one word such as kind or number")
	}
	is, err := cleanText("what it must be", strings.Join(strings.Fields(a.Is), " "), maxIsChars)
	if err != nil {
		return nil, err
	}
	if is == "" {
		return nil, errInvalid("say what the value must be")
	}
	if c, ok := parseCompare(is); ok {
		is = c.words()
	}
	return json.Marshal(onlyIfArgs{Test: a.Test, Is: is})
}

// needOnlyIf holds the test to what the rule's When carries: the value must
// be one it declares, and a number is compared as one.
func needOnlyIf(raw json.RawMessage, carries []Carried) error {
	var a onlyIfArgs
	if err := json.Unmarshal(raw, &a); err != nil {
		return errInvalid("the test can't be read")
	}
	testable := false
	for _, c := range carries {
		testable = testable || !c.Id
	}
	if !testable {
		return errInvalid("this When carries nothing to test, so an Only if can't follow it")
	}
	names := make([]string, 0, len(carries))
	for _, c := range carries {
		if c.Id {
			continue
		}
		names = append(names, c.Name)
		if c.Name != a.Test {
			continue
		}
		if c.Number {
			if _, ok := parseCompare(a.Is); !ok {
				return errInvalid(fmt.Sprintf(`%s is a number: write it as 15, "15 or more" or "3 or less"`, a.Test))
			}
		}
		return nil
	}
	return errInvalid(fmt.Sprintf("this When doesn't carry %q; it carries %s", a.Test, strings.Join(names, ", ")))
}

// compare is a number test: equal to, at least, or at most.
type compare struct {
	n  int
	op string // "=", ">=" or "<="
}

var compareRe = regexp.MustCompile(`^(-?\d{1,9})(?: or (more|less))?$`)

// parseCompare reads "15", "15 or more" or "3 or less", without regard to
// case.
func parseCompare(s string) (compare, bool) {
	m := compareRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m == nil {
		return compare{}, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return compare{}, false
	}
	switch m[2] {
	case "more":
		return compare{n, ">="}, true
	case "less":
		return compare{n, "<="}, true
	}
	return compare{n, "="}, true
}

// words is the test as it is stored and shown.
func (c compare) words() string {
	switch c.op {
	case ">=":
		return fmt.Sprintf("%d or more", c.n)
	case "<=":
		return fmt.Sprintf("%d or less", c.n)
	}
	return strconv.Itoa(c.n)
}

func (c compare) holds(n float64) bool {
	switch c.op {
	case ">=":
		return n >= float64(c.n)
	case "<=":
		return n <= float64(c.n)
	}
	return n == float64(c.n)
}

// gateOnlyIf reads the carried value from the payload and compares it. A
// name compares without regard to case and spacing; a number with a numeric
// test compares as a number. A payload that lacks the value is an error, not
// a failed test, so a rule that was saved against an event that no longer
// carries it says so instead of silently never running.
func gateOnlyIf(args, payload json.RawMessage) (bool, string, error) {
	var a onlyIfArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return false, "", errInvalid("the test can't be read")
	}
	var carried map[string]json.RawMessage
	if len(payload) == 0 || json.Unmarshal(payload, &carried) != nil {
		return false, "", errInvalid("this rule carried nothing to test")
	}
	raw, ok := carried[a.Test]
	if !ok {
		return false, "", errInvalid(fmt.Sprintf("this rule didn't carry %q to test", a.Test))
	}
	// A value the event carries as null (a card number on a dice roll) is
	// absent this time: the test is not met, quietly.
	if string(raw) == "null" {
		return false, notMet(a, "nothing"), nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		if foldedEqual(text, a.Is) {
			return true, "", nil
		}
		return false, notMet(a, text), nil
	}
	var n float64
	if json.Unmarshal(raw, &n) != nil {
		return false, "", errInvalid(fmt.Sprintf("%q is not something a test can read", a.Test))
	}
	shown := strconv.FormatFloat(n, 'f', -1, 64)
	if c, ok := parseCompare(a.Is); ok {
		if c.holds(n) {
			return true, "", nil
		}
		return false, notMet(a, shown), nil
	}
	if foldedEqual(shown, a.Is) {
		return true, "", nil
	}
	return false, notMet(a, shown), nil
}

func foldedEqual(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// notMet is the line a failed test records, in the Director's own words.
func notMet(a onlyIfArgs, got string) string {
	return fmt.Sprintf("Only if %s is %s: it was %s, so the rest of this rule was skipped.", a.Test, a.Is, clip(got, 60))
}
