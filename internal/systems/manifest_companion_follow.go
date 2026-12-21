package systems

import (
	"encoding/json"
	"log/slog"
	"strings"
)

// Bounds keep a hostile or careless manifest from making every entity read
// walk a long list.
const (
	maxCompanionFollowRules  = 16
	maxCompanionFollowCopies = 16
	maxCompanionFollowKeyLen = 64
)

// CompanionFollowCopy says one companion field takes its served value from a
// field of the hero it is tied to. Half serves the hero's number halved and
// rounded down, for a figure the rules define that way (winded).
type CompanionFollowCopy struct {
	HeroField      string `json:"hero_field"`
	CompanionField string `json:"companion_field"`
	Half           bool   `json:"half,omitempty"`
}

// CompanionFollowRule applies its copies to a companion whose hero's class
// field holds HeroClassValue (compared case-insensitively). Chronicle can't
// know which class makes a companion share its hero's Stamina, so the package
// declares it and core carries no game's names.
type CompanionFollowRule struct {
	HeroClassField string                `json:"hero_class_field"`
	HeroClassValue string                `json:"hero_class_value"`
	Copies         []CompanionFollowCopy `json:"copies"`
}

// ParseCompanionFollowRules reads the manifest's companion_follows_hero value.
// It is tolerant on purpose: this block only adjusts served numbers, so a
// malformed value or entry is dropped (and logged once) rather than failing
// the whole package install the way a broken dm_screen block does.
func ParseCompanionFollowRules(raw json.RawMessage) []CompanionFollowRule {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var in []CompanionFollowRule
	if err := json.Unmarshal(raw, &in); err != nil {
		slog.Warn("companion_follows_hero ignored: not a list of rules", slog.Any("error", err))
		return nil
	}
	var out []CompanionFollowRule
	for _, r := range in {
		if len(out) == maxCompanionFollowRules {
			break
		}
		r.HeroClassField = strings.TrimSpace(r.HeroClassField)
		r.HeroClassValue = strings.TrimSpace(r.HeroClassValue)
		if !followKeyOK(r.HeroClassField) || r.HeroClassValue == "" {
			continue
		}
		var copies []CompanionFollowCopy
		for _, c := range r.Copies {
			if len(copies) == maxCompanionFollowCopies {
				break
			}
			c.HeroField = strings.TrimSpace(c.HeroField)
			c.CompanionField = strings.TrimSpace(c.CompanionField)
			if followKeyOK(c.HeroField) && followKeyOK(c.CompanionField) {
				copies = append(copies, c)
			}
		}
		if len(copies) == 0 {
			continue
		}
		r.Copies = copies
		out = append(out, r)
	}
	return out
}

func followKeyOK(k string) bool {
	return k != "" && len(k) <= maxCompanionFollowKeyLen
}
