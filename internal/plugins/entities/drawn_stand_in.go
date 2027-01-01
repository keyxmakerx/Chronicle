package entities

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// standInFigures names each drawn stand-in (static/img/standins/<id>.svg,
// drawn by tools/standin_art.mjs) as the page says it.
var standInFigures = map[string]string{
	"townsfolk": "Townsfolk", "guard": "Guard", "soldier": "Soldier",
	"merchant": "Merchant", "priest": "Priest", "clerk": "Clerk",
	"keeper": "Tavern keeper", "veteran": "Veteran", "driver": "Driver",
	"noble": "Noble", "animal": "Animal", "beast": "Beast", "undead": "Undead",
	"elemental": "Elemental", "construct": "Construct", "fey": "Fey",
	"devil": "Devil", "insect": "Insect", "goblin": "Goblin",
	"monstrous": "Monstrous",
}

// keywordFigures maps Draw Steel creature keywords to the figure that draws
// them. Keywords without a figure of their own borrow the nearest one; people
// keywords (humanoid, dwarf, elf, orc) are left to the page's words.
var keywordFigures = map[string]string{
	"animal": "animal", "beast": "beast", "undead": "undead", "revenant": "undead",
	"accursed": "undead", "elemental": "elemental", "planar": "elemental",
	"construct": "construct", "fey": "fey", "plant": "fey", "devil": "devil",
	"infernal": "devil", "abyssal": "devil", "insect": "insect",
	"goblin": "goblin", "monstrous": "monstrous", "dragon": "beast",
	"giant": "monstrous", "shapechanger": "monstrous",
}

// wordFigures are words in a page's name or tags that say what it is, tried
// in this order so "town guard" is a guard, not townsfolk. Words that are
// common surnames (Smith, Cook, Carter, King) are left out, and creature
// figures are only for creature pages, so a person named Wolf stays a person.
var wordFigures = []struct {
	figure, words string
	creatureOnly  bool
}{
	{"veteran", "veteran|captain|sergeant|mercenary|sellsword|knight", false},
	{"guard", "guard|guards|watch|watchman|sentry|warden|constable|jailer", false},
	{"soldier", "soldier|soldiers|warrior|legionary|militia|archer|trooper", false},
	{"priest", "priest|priestess|cleric|monk|nun|acolyte|abbot|oracle|shaman|druid", false},
	{"clerk", "clerk|scribe|scholar|sage|librarian|wizard|mage|sorcerer|archivist|alchemist", false},
	{"keeper", "innkeeper|barkeep|bartender|tavern|brewer|publican", false},
	{"merchant", "merchant|trader|shopkeeper|peddler|blacksmith|vendor|banker|jeweler", false},
	{"noble", "noble|lord|duke|duchess|baron|baroness|countess|queen|prince|princess|emperor|empress", false},
	{"driver", "driver|coachman|teamster|sailor|boatman|ferryman|courier", false},
	{"undead", "skeleton|zombie|ghoul|ghost|wraith|lich|vampire|mummy|revenant", true},
	{"devil", "devil|demon|fiend|imp", true},
	{"insect", "spider|beetle|ant|wasp|scorpion|centipede", true},
	{"goblin", "goblin|kobold|hobgoblin|bugbear", true},
	{"construct", "golem|automaton|construct|clockwork", true},
	{"elemental", "elemental|salamander", true},
	{"fey", "fey|fairy|faerie|pixie|sprite|dryad|hag", true},
	{"animal", "wolf|dog|hound|bear|boar|horse|rat|cat|bird|hawk|crow|snake|deer|fox", true},
	{"beast", "beast|drake|dragon|wyvern|griffon|owlbear|basilisk", true},
}

var wordFigureRes = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(wordFigures))
	for i, w := range wordFigures {
		out[i] = regexp.MustCompile(`\b(` + w.words + `)\b`)
	}
	return out
}()

// drawnStandInFigure picks the drawn stand-in for a page with no picture and
// no tag picture: a creature's keyword first, then words in its name and
// tags, then Townsfolk for people and Monstrous for creatures. Only NPCs and
// creatures get one: a player's hero is theirs to picture, and places or
// items have no figure that fits. fields and pageTags are what this reader
// may see, so a hidden keyword or tag never shows through the figure. Empty
// when the page gets none.
func drawnStandInFigure(e *Entity, t *EntityType, fields map[string]any, pageTags []EntityTagInfo) string {
	if e == nil || t == nil {
		return ""
	}
	creature := isCreatureType(*t)
	if !creature && (!isNPCShapedType(*t) || e.Playable || e.OwnerUserID != nil) {
		return ""
	}
	if creature {
		for _, k := range splitKeywords(fields["keywords"]) {
			if f, ok := keywordFigures[k]; ok {
				return f
			}
		}
	}
	words := []string{strings.ToLower(e.Name)}
	if e.TypeLabel != nil {
		words = append(words, strings.ToLower(*e.TypeLabel))
	}
	for _, tag := range pageTags {
		words = append(words, strings.ToLower(tag.Name))
	}
	text := strings.Join(words, " ")
	for i, re := range wordFigureRes {
		if wordFigures[i].creatureOnly && !creature {
			continue
		}
		if re.MatchString(text) {
			return wordFigures[i].figure
		}
	}
	if creature {
		return "monstrous"
	}
	return "townsfolk"
}

// isNPCShapedType reports whether a type holds people: the character family's
// own types, never the player-character type.
func isNPCShapedType(t EntityType) bool {
	if isPCType(t) || isCreatureType(t) {
		return false
	}
	if t.PresetCategory != nil && *t.PresetCategory == "character" {
		return true
	}
	return t.Slug == "character" || t.Slug == "npc" || strings.HasSuffix(t.Slug, "-character")
}

// splitKeywords reads a keywords field, written as "Animal, Beast" or as a
// list, into lower-case keywords.
func splitKeywords(v any) []string {
	var parts []string
	switch k := v.(type) {
	case string:
		parts = strings.Split(k, ",")
	case []any:
		for _, p := range k {
			parts = append(parts, fmt.Sprint(p))
		}
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// standInSrc is where a stand-in's picture is served: the tag's media, the
// drawn figure's static file, or the game system's picture.
func standInSrc(ctx context.Context, s *StandIn) string {
	if s.Hero != nil {
		return s.Hero.URL
	}
	if s.Figure != "" {
		return layouts.AssetURL(s.FigurePath())
	}
	return layouts.MediaURL(ctx, s.ImagePath)
}

// standInSmallSrc is the same picture for a small place, where a hero's has a
// closer still.
func standInSmallSrc(ctx context.Context, s *StandIn) string {
	if s.Hero != nil {
		return s.Hero.Small
	}
	return standInSrc(ctx, s)
}

// FigurePath is the drawn figure's static file, or "" when a tag's picture
// stands in instead.
func (s *StandIn) FigurePath() string {
	if s.Figure == "" {
		return ""
	}
	return "/static/img/standins/" + s.Figure + ".svg"
}

// standInLabel is the small mark on a stand-in, for whoever may change it.
func standInLabel(s *StandIn) string {
	if s.Hero != nil {
		return "Stand-in picture"
	}
	if s.Figure != "" {
		return "Stand-in: " + standInFigures[s.Figure]
	}
	return "From the tag " + s.Tag
}
