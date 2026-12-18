package entities

import "strings"

// showsTokenMaker reports whether a page's picture offers "Make token": the
// page has a picture to start from and takes a token (takesToken). Whether
// the viewer may edit is the caller's check.
func showsTokenMaker(entityType *EntityType, entity *Entity) bool {
	if entity == nil || entity.ImagePath == nil || *entity.ImagePath == "" {
		return false
	}
	return takesToken(entityType, entity)
}

// takesToken reports whether a page keeps a map token: its type or the page
// itself declares the token field, or it is a character or creature page of
// any type, so an NPC made on a plain category gets a token too. The token
// keys live in fields_data where the hover card and the Foundry module read
// them whether or not a field is declared. A Director who hid the token field
// on the page has said no.
func takesToken(entityType *EntityType, entity *Entity) bool {
	var typeFields []FieldDefinition
	if entityType != nil {
		typeFields = entityType.Fields
	}
	var overrides *FieldOverrides
	if entity != nil {
		overrides = entity.FieldOverrides
	}
	for _, fd := range MergeFields(typeFields, overrides) {
		if fd.Key == TokenFieldKey {
			return true
		}
	}
	if overrides != nil {
		for _, k := range overrides.Hidden {
			if k == TokenFieldKey {
				return false
			}
		}
	}
	return isTokenCategory(entityType)
}

// isTokenCategory reports whether a category's pages are characters or
// creatures: one a player may claim, a system's character or creature preset,
// or a category named for characters, NPCs or creatures. A DM-only NPC
// category counts, as its pages stand on the map too.
func isTokenCategory(et *EntityType) bool {
	if et == nil {
		return false
	}
	if isClaimableType(et) {
		return true
	}
	if et.PresetCategory != nil && (*et.PresetCategory == "character" || *et.PresetCategory == "creature") {
		return true
	}
	slug := strings.ToLower(et.Slug)
	for _, w := range []string{"character", "npc", "creature", "monster"} {
		if slug == w || slug == w+"s" || strings.HasSuffix(slug, "-"+w) || strings.HasSuffix(slug, "-"+w+"s") {
			return true
		}
	}
	return false
}

// heroStageSubtitle is the line under the name on the Hero stage's card: the
// page's type, so a director dressing a creature sees which kind it is.
func heroStageSubtitle(entityType *EntityType) string {
	if entityType == nil {
		return ""
	}
	return entityType.Name
}

// isHeroCategory reports whether a category's pages are player heroes: one a
// player may claim, or a system's character preset. The Hero stage then shows
// only the effect looks the campaign offers players, as Foundry draws a
// hero's own pick only when it is offered.
func isHeroCategory(et *EntityType) bool {
	if et == nil {
		return false
	}
	return isClaimableType(et) || (et.PresetCategory != nil && *et.PresetCategory == "character")
}

// declaresField reports whether a field list has the key.
func declaresField(defs []FieldDefinition, key string) bool {
	for _, d := range defs {
		if d.Key == key {
			return true
		}
	}
	return false
}

// hasToken reports whether a page has a map token of its own. Without one
// Foundry draws the page's picture or the generic token, so the page says so
// where the Editor opens.
func hasToken(entity *Entity) bool {
	if entity == nil || entity.FieldsData == nil {
		return false
	}
	v, _ := entity.FieldsData[TokenFieldKey].(string)
	return strings.TrimSpace(v) != ""
}

// TakesToken is takesToken for callers outside this package, such as the AI
// kind that makes a token, so every reader agrees on which pages have one.
func TakesToken(entityType *EntityType, entity *Entity) bool {
	return takesToken(entityType, entity)
}
