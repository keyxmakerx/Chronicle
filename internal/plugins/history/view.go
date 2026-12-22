package history

import (
	"fmt"
	"strings"
	"time"
)

// savePointLine is the small line under a save point's name: what made it,
// when, and how long it stays.
func savePointLine(sp *SavePoint, loc *time.Location) string {
	at := sp.CreatedAt.In(loc).Format("15:04")
	switch sp.Kind {
	case KindGameNight:
		return fmt.Sprintf("Automatic save point · %s · the newest %d are kept", at, gameNightKept)
	case KindBeforeGoingBack:
		return fmt.Sprintf("Made by Chronicle before going back · %s · the newest %d are kept", at, beforeKept)
	}
	who := sp.CreatedByName
	if who == "" {
		who = "someone who has left"
	}
	return "Save point · made by " + who + " · " + at + " · kept for good"
}

// savePointMark is the row's mark: a star for the ones people made, a clock
// for the automatic ones.
func savePointMark(sp *SavePoint) string {
	if sp.Kind == KindYours {
		return "★"
	}
	return "◷"
}

// areaMark is the monochrome mark beside a change, by what it touched.
func areaMark(area string) string {
	switch area {
	case "page":
		return "¶"
	case "sheet":
		return "♙"
	case "dates":
		return "◷"
	case "people":
		return "☺"
	}
	return "·"
}

// areaWords names an area in the "what going back undoes" line.
var areaWords = []struct{ key, one, many string }{
	{"sheet", "sheet change", "sheet changes"},
	{"page", "page change", "page changes"},
	{"dates", "calendar change", "calendar changes"},
	{"people", "change to people", "changes to people"},
	{"other", "other change", "other changes"},
}

// sinceLine splits what going back undoes by area, in a fixed order so the
// line reads the same each time.
func sinceLine(s SinceCount) string {
	var parts []string
	for _, a := range areaWords {
		n := s.ByArea[a.key]
		if n == 0 {
			continue
		}
		w := a.many
		if n == 1 {
			w = a.one
		}
		parts = append(parts, fmt.Sprintf("%d %s", n, w))
	}
	return strings.Join(parts, " · ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// rewindLine says how a time the campaign went back ended.
func rewindLine(r *Rewind, loc *time.Location) string {
	who := r.StartedByName
	if who == "" {
		who = "Someone"
	}
	at := r.StartedAt.In(loc).Format("15:04")
	switch r.Status {
	case RewindRunning:
		return who + " is taking the campaign back · started " + at
	case RewindFailed:
		return who + " tried to go back at " + at + ". It did not finish, and nothing changed."
	}
	return who + " went back · " + at
}

// tabs are the history list's filters, in order, with their words.
var tabs = []struct{ key, word string }{
	{"", "Everything"}, {"pages", "Pages"}, {"sheets", "Sheets"}, {"dates", "Calendar"},
}

func tabURL(campaignID, key string) string {
	if key == "" {
		return historyURL(campaignID)
	}
	return historyURL(campaignID) + "?show=" + key
}

func pointURL(campaignID, filter, id string) string {
	u := historyURL(campaignID) + "?point=" + id
	if filter != "" {
		u += "&show=" + filter
	}
	return u
}

// reviewWords names the kind of row in the list to check after going back.
var reviewWords = map[string]string{
	"entities": "page", "entity_relations": "relation", "entity_posts": "post",
	"tags": "tag", "map_markers": "map pin", "map_tokens": "map token",
	"map_drawings": "map drawing", "map_layers": "map layer", "timeline_events": "timeline event",
	"design_shares": "shared design", "page_files": "page file",
}

// reviewLine is one row to check: its name and kind, or the kind alone.
func reviewLine(it ReviewItem) string {
	kind := reviewWords[it.Table]
	if kind == "" {
		kind = strings.ReplaceAll(it.Table, "_", " ")
	}
	if it.Name == "" {
		return "A " + kind
	}
	return it.Name + " (" + kind + ")"
}
