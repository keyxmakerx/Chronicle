package history

import (
	"bytes"
	"encoding/json"
)

// audienceDocs are the columns, by table, holding a JSON document whose parts
// each say whether players see them: a quest's steps, a layout's blocks, a
// checklist's items. Like fieldListColumns, the marks have no column of their
// own, so they are merged part by part.
var audienceDocs = map[string][]string{
	"quests":                   {"data"},
	"page_tests":               {"data"},
	"page_questions":           {"data"},
	"page_block_content":       {"data"},
	"entity_types":             {"layout_json", "dashboard_layout"},
	"entity_type_page_layouts": {"doc"},
}

func isAudienceDoc(column string) bool {
	switch column {
	case "data", "doc", "layout_json", "dashboard_layout":
		return true
	}
	return false
}

// docHideKeys hide the part of a document they are set on.
var docHideKeys = []string{"hidden", "dm", "dmOnly", "dm_only", "gm_only"}

// mergeDocMarks is the save point's document with every part that is hidden
// now hidden in it too. Parts are matched by their id, or by their key when
// they are named fields. A document that can't be read keeps today's whole.
// It reports whether anything changed.
func mergeDocMarks(saved, now cell) (cell, bool) {
	if saved.Null || now.Null || len(saved.V) == 0 || len(now.V) == 0 || sameCell(saved, now) {
		return saved, false
	}
	was, ok1 := readDoc(saved.V)
	cur, ok2 := readDoc(now.V)
	if !ok2 {
		return saved, false
	}
	if !ok1 {
		return now, true
	}
	if !hideParts(was, cur) {
		return saved, false
	}
	out, err := json.Marshal(was)
	if err != nil {
		return now, true
	}
	return cell{V: out}, true
}

func readDoc(b []byte) (any, bool) {
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return v, d.Decode(&v) == nil && v != nil
}

// hideParts carries the marks of now onto was, in place.
func hideParts(was, now any) bool {
	changed := false
	switch n := now.(type) {
	case map[string]any:
		w, ok := was.(map[string]any)
		if !ok {
			return false
		}
		for _, k := range docHideKeys {
			if v, _ := n[k].(bool); v && w[k] != true {
				w[k] = true
				changed = true
			}
		}
		if n["shown"] == false && w["shown"] == true {
			w["shown"] = false
			changed = true
		}
		if n["visibility"] == "dm_only" && w["visibility"] != "dm_only" {
			w["visibility"] = "dm_only"
			changed = true
		}
		for k, nv := range n {
			wv, has := w[k]
			if !has || wv == nil {
				// A block with no settings then may be hidden by its settings now.
				if m, isMap := nv.(map[string]any); isMap && m["visibility"] == "dm_only" {
					w[k] = map[string]any{"visibility": "dm_only"}
					changed = true
				}
				continue
			}
			changed = hideParts(wv, nv) || changed
		}
	case []any:
		w, ok := was.([]any)
		if !ok {
			return false
		}
		byID := map[string]any{}
		for _, v := range w {
			if m, isMap := v.(map[string]any); isMap {
				if id := partID(m); id != "" {
					byID[id] = m
				}
			}
		}
		for _, v := range n {
			if m, isMap := v.(map[string]any); isMap {
				if id := partID(m); id != "" && byID[id] != nil {
					changed = hideParts(byID[id], m) || changed
				}
			}
		}
	}
	return changed
}

// partID is what a part in a list is known by: its id, or the key a
// category's named layouts use.
func partID(m map[string]any) string {
	if id, _ := m["id"].(string); id != "" {
		return id
	}
	key, _ := m["key"].(string)
	return key
}

// reachRank orders the values of a "who" or "announced" column from open to
// closed. A value not listed counts as closed.
func reachRank(column string, c cell) int {
	if column == "announced" {
		switch {
		case c.Null:
			return 1 // the event kind's own choice, which may be either
		case string(c.V) == "ahead":
			return 0
		}
		return 2
	}
	switch string(c.V) {
	case "all":
		return 0
	case "scribe", "learned":
		return 1
	}
	return 2
}
