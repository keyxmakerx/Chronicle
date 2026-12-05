package dmscreen

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

// A class table holds an ability in the entry's shape (flavor, action_type,
// power_roll, tier1...), but the hero's sheet, and the Foundry sync behind
// it, read Foundry's: type, category, distanceType, powerRollChars,
// effects. sheetAbility converts one, and only what maps exactly. A part
// that cannot be mapped is left out, because a guessed value would show on
// the sheet as the ability's own rules.

// sheetActionTypes maps the words an entry gives an ability's action type to
// the sheet's `type`.
var sheetActionTypes = map[string]string{
	"main action": "main", "action": "main", "main": "main",
	"maneuver": "maneuver", "free maneuver": "freeManeuver",
	"move": "move", "move action": "move",
	"triggered": "triggered", "triggered action": "triggered",
	"free triggered": "freeTriggered", "free triggered action": "freeTriggered",
	"no action": "none", "none": "none",
}

// sheetCharacteristics are the keys the sheet reads in powerRollChars.
var sheetCharacteristics = map[string]string{
	"might": "might", "agility": "agility", "reason": "reason", "intuition": "intuition", "presence": "presence",
}

var (
	distanceReach  = regexp.MustCompile(`^(melee|ranged)\s+(\d+)$`)
	distanceArea   = regexp.MustCompile(`^(\d+)\s+(burst|aura|cube|wall|line)$`)
	distanceWithin = regexp.MustCompile(`^(\d+)\s+(cube|wall)\s+within\s+(\d+)$`)
	distanceEither = regexp.MustCompile(`^melee\s+(\d+)\s+or\s+ranged\s+(\d+)$`)
	costWithWord   = regexp.MustCompile(`^(\d+)\s+[A-Za-z][A-Za-z ]*$`)
	wholeDigits    = regexp.MustCompile(`^\d+$`)
	powerRollSplit = regexp.MustCompile(`\s*(?:,|\bor\b)\s*`)
	// abilityRefMarkup is a {@category term|shown} cross-reference; the sheet draws
	// plain text, so only the words a reader would see are kept.
	abilityRefMarkup = regexp.MustCompile(`\{@[a-zA-Z]+\s+([^}|]*)(?:\|([^}]*))?\}`)
)

// richText reads a text part for the sheet: the entry's own `<key>_display`
// twin when it has one (the table's flattened form), else the text with its
// reference markup reduced to the words shown.
func richText(a map[string]any, k string) string {
	if v := textPart(a, k+"_display"); v != "" {
		return v
	}
	return plainRefs(textPart(a, k))
}

// plainRefs reduces reference markup to the words a reader would see.
func plainRefs(s string) string {
	return strings.TrimSpace(abilityRefMarkup.ReplaceAllStringFunc(s, func(m string) string {
		sub := abilityRefMarkup.FindStringSubmatch(m)
		if d := strings.TrimSpace(sub[2]); d != "" {
			return d
		}
		return strings.TrimSpace(sub[1])
	}))
}

func textPart(a map[string]any, k string) string {
	s, _ := a[k].(string)
	return strings.TrimSpace(s)
}

// sheetAbility returns the ability in the sheet's shape, or nil when it has
// no name. Its rules text (the tiers, the effect, the special) goes in
// `effects` below the power roll, as plain text escaped into a paragraph,
// since the sheet draws effect descriptions as HTML. A tier's block also
// carries which tier it is and its bare words, so the Foundry sync can make
// it a result of the roll instead of text under it.
func sheetAbility(a map[string]any) map[string]any {
	name := textPart(a, "name")
	if name == "" {
		return nil
	}
	out := map[string]any{"name": name}
	if v := textPart(a, "flavor"); v != "" {
		out["story"] = v
	}
	switch strings.TrimSpace(strings.TrimSuffix(strings.ToLower(textPart(a, "type")), " ability")) {
	// The sheet files a free strike under its category, not its type.
	case "free-strike", "free strike", "freestrike":
		out["category"] = "freeStrike"
	case "signature":
		out["category"] = "signature"
	case "heroic":
		out["category"] = "heroic"
	}
	if t, ok := sheetActionTypes[strings.ToLower(textPart(a, "action_type"))]; ok {
		out["type"] = t
	}
	if c, ok := sheetCost(a["cost"]); ok {
		out["cost"] = c
	}
	var words []string
	if list, ok := a["keywords"].([]any); ok {
		for _, w := range list {
			// Foundry's keywords are single lower-case words.
			if s, ok := w.(string); ok && s != "" && !strings.ContainsAny(strings.TrimSpace(s), " \t") {
				words = append(words, strings.ToLower(strings.TrimSpace(s)))
			}
		}
	}
	if len(words) > 0 {
		out["keywords"] = words
	}
	sheetDistance(textPart(a, "distance"), out)
	if v := textPart(a, "target"); v != "" {
		// The Foundry module writes the custom text only under a known
		// target type, and the table's target is free text, so it is "special".
		out["targetType"], out["targetCustom"] = "special", v
	}
	if chars := sheetPowerRoll(textPart(a, "power_roll")); len(chars) > 0 {
		out["powerRollChars"] = chars
	}
	if v := textPart(a, "trigger"); v != "" {
		out["trigger"] = v
	}
	var effects []map[string]any
	add := func(label, text string, tier int) {
		if text == "" {
			return
		}
		shown := text
		if label != "" {
			shown = label + ": " + text
		}
		block := map[string]any{
			"description": "<p>" + html.EscapeString(shown) + "</p>", "before": false, "sort": len(effects) + 1,
		}
		if tier > 0 {
			block["tier"], block["text"] = tier, text
		}
		effects = append(effects, block)
	}
	add("11 or less", richText(a, "tier1"), 1)
	add("12 to 16", richText(a, "tier2"), 2)
	add("17 or more", richText(a, "tier3"), 3)
	add("", richText(a, "effect"), 0)
	add("Special", richText(a, "special"), 0)
	if len(effects) > 0 {
		out["effects"] = effects
	}
	return out
}

// sheetCost reads a cost the sheet can hold: a whole number of 1 or more,
// or text that is one ("5 Wrath"; the resource is the hero's own).
func sheetCost(v any) (int, bool) {
	var n int
	switch c := v.(type) {
	case float64:
		if c != float64(int(c)) {
			return 0, false
		}
		n = int(c)
	case int:
		n = c
	case string:
		s := strings.TrimSpace(c)
		switch {
		case wholeDigits.MatchString(s):
			n, _ = strconv.Atoi(s)
		case costWithWord.MatchString(s):
			n, _ = strconv.Atoi(strings.Fields(s)[0])
		default:
			return 0, false
		}
	default:
		return 0, false
	}
	return n, n >= 1
}

// sheetDistance sets distanceType and distance (and the second range) for
// the shapes the book prints: "Melee 1", "Ranged 10", "3 burst", "Self".
func sheetDistance(s string, out map[string]any) {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "self" {
		out["distanceType"] = "self"
		return
	}
	if m := distanceEither.FindStringSubmatch(low); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		out["distanceType"], out["distance"], out["distanceSecondary"] = "meleeRanged", a, b
		return
	}
	if m := distanceReach.FindStringSubmatch(low); m != nil {
		n, _ := strconv.Atoi(m[2])
		out["distanceType"], out["distance"] = m[1], n
		return
	}
	if m := distanceWithin.FindStringSubmatch(low); m != nil {
		n, _ := strconv.Atoi(m[1])
		w, _ := strconv.Atoi(m[3])
		out["distanceType"], out["distance"], out["distanceSecondary"] = m[2], n, w
		return
	}
	if m := distanceArea.FindStringSubmatch(low); m != nil {
		n, _ := strconv.Atoi(m[1])
		out["distanceType"], out["distance"] = m[2], n
	}
}

// sheetPowerRoll reads "Might or Agility" as characteristic keys. Any word
// that is not a characteristic (a bonus like "+3") leaves the roll out.
func sheetPowerRoll(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, w := range powerRollSplit.Split(strings.ToLower(s), -1) {
		w = strings.TrimSpace(w)
		if w == "" {
			// "A, B, or C" splits into an empty word at ", or".
			continue
		}
		k, ok := sheetCharacteristics[w]
		if !ok {
			return nil
		}
		out = append(out, k)
	}
	return out
}
