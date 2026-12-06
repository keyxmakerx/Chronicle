package history

import (
	"encoding/json"
	"testing"
)

// fieldsOf reads a field list back as key -> marks, in order.
func fieldsOf(t *testing.T, raw []byte, overrides bool) ([]string, map[string]map[string]any) {
	t.Helper()
	var defs []map[string]any
	if overrides {
		var obj struct {
			Added []map[string]any `json:"added"`
		}
		if err := json.Unmarshal(raw, &obj); err != nil {
			t.Fatalf("overrides not JSON: %v (%s)", err, raw)
		}
		defs = obj.Added
	} else if err := json.Unmarshal(raw, &defs); err != nil {
		t.Fatalf("fields not JSON: %v (%s)", err, raw)
	}
	var keys []string
	out := map[string]map[string]any{}
	for _, d := range defs {
		k, _ := d["key"].(string)
		keys = append(keys, k)
		out[k] = d
	}
	return keys, out
}

// Going back puts a category's or page's fields back as saved, but a field
// hidden from players now stays hidden: its marks are kept, and a hidden field
// the save point doesn't list comes back with today's definition, since a
// value with no definition is shown.
func TestMergeFieldMarks(t *testing.T) {
	t.Run("category fields", func(t *testing.T) {
		saved := c(`[{"key":"bio","label":"Old label"},{"key":"gm_notes","label":"Notes"},{"key":"diary","label":"Diary"}]`)
		now := c(`[{"key":"bio","label":"Bio"},{"key":"gm_notes","label":"Notes","gm_only":true},` +
			`{"key":"diary","label":"Diary","owner_only":true},{"key":"plot","label":"Plot","gm_only":true}]`)
		got, changed := mergeFieldMarks(saved, now, false)
		if !changed {
			t.Fatal("marks differed, want changed")
		}
		keys, defs := fieldsOf(t, got.V, false)
		if len(keys) != 4 || keys[0] != "bio" || keys[3] != "plot" {
			t.Errorf("keys = %v, want the saved order with plot added", keys)
		}
		if defs["bio"]["label"] != "Old label" {
			t.Errorf("the saved label comes back, got %v", defs["bio"]["label"])
		}
		if defs["gm_notes"]["gm_only"] != true || defs["diary"]["owner_only"] != true || defs["plot"]["gm_only"] != true {
			t.Errorf("today's marks must stay: %s", got.V)
		}
	})
	t.Run("page's added fields keep the rest of the overrides", func(t *testing.T) {
		saved := c(`{"added":[{"key":"secret","label":"Secret"}],"hidden":["age"]}`)
		now := c(`{"added":[{"key":"secret","label":"Secret","gm_only":true}]}`)
		got, changed := mergeFieldMarks(saved, now, true)
		if !changed {
			t.Fatal("want changed")
		}
		_, defs := fieldsOf(t, got.V, true)
		if defs["secret"]["gm_only"] != true {
			t.Errorf("the page's GM-only field must stay hidden: %s", got.V)
		}
		var obj map[string]any
		_ = json.Unmarshal(got.V, &obj)
		if h, _ := obj["hidden"].([]any); len(h) != 1 {
			t.Errorf("the saved hidden list comes back: %s", got.V)
		}
	})
	t.Run("a mark the save point has and today lacks stays", func(t *testing.T) {
		saved := c(`[{"key":"gm_notes","gm_only":true}]`)
		now := c(`[{"key":"gm_notes"}]`)
		got, changed := mergeFieldMarks(saved, now, false)
		if changed || string(got.V) != string(saved.V) {
			t.Errorf("stricter wins: the saved mark stays, got %s changed=%v", got.V, changed)
		}
	})
	t.Run("no marks today leaves the save point as it was", func(t *testing.T) {
		saved := c(`[{"key":"bio","label":"Old"}]`)
		got, changed := mergeFieldMarks(saved, c(`[{"key":"bio","label":"New"}]`), false)
		if changed || string(got.V) != string(saved.V) {
			t.Errorf("got %s changed=%v", got.V, changed)
		}
	})
	t.Run("a save point with no added fields gets today's hidden one", func(t *testing.T) {
		got, changed := mergeFieldMarks(cell{Null: true}, c(`{"added":[{"key":"s","gm_only":true}]}`), true)
		_, defs := fieldsOf(t, got.V, true)
		if !changed || defs["s"]["gm_only"] != true {
			t.Errorf("got %s changed=%v", got.V, changed)
		}
	})
	t.Run("an unreadable save point keeps today's list", func(t *testing.T) {
		now := c(`[{"key":"s","gm_only":true}]`)
		got, changed := mergeFieldMarks(c(`not json`), now, false)
		if !changed || string(got.V) != string(now.V) {
			t.Errorf("got %s changed=%v", got.V, changed)
		}
	})
}

// mergeRow settles a field list column through mergeFieldMarks and lists the
// row for the Director when it changed.
func TestMergeRow_FieldList(t *testing.T) {
	row := []cell{c("7"), c(`[{"key":"gm_notes"}]`)}
	col := map[string]int{"id": 0, "fields": 1}
	if !mergeRow(row, col, []string{"fields"}, []cell{c(`[{"key":"gm_notes","gm_only":true}]`)}) {
		t.Error("a field hidden since must count as a difference")
	}
	_, defs := fieldsOf(t, row[1].V, false)
	if defs["gm_notes"]["gm_only"] != true {
		t.Errorf("the field must stay hidden, got %s", row[1].V)
	}
}

// A countdown hidden from players on a date field stays hidden after going
// back, whether the save point has it unmarked or not at all.
func TestMergeFieldMarks_Countdowns(t *testing.T) {
	saved := c(`[{"key":"died","countdowns":[{"name":"Soul lingers","lengths":[{"days":3}]}]}]`)
	now := c(`[{"key":"died","countdowns":[{"name":"Soul lingers","lengths":[{"days":3}],"gm_only":true},` +
		`{"name":"Curse wakes","lengths":[{"days":9}],"gm_only":true}]}]`)
	got, changed := mergeFieldMarks(saved, now, false)
	if !changed {
		t.Fatal("want changed")
	}
	var defs []struct {
		Countdowns []struct {
			Name   string `json:"name"`
			GMOnly bool   `json:"gm_only"`
		} `json:"countdowns"`
	}
	if err := json.Unmarshal(got.V, &defs); err != nil || len(defs) != 1 {
		t.Fatalf("bad list %s: %v", got.V, err)
	}
	cds := defs[0].Countdowns
	if len(cds) != 2 || cds[0].Name != "Soul lingers" || !cds[0].GMOnly || cds[1].Name != "Curse wakes" || !cds[1].GMOnly {
		t.Errorf("countdowns = %+v, want both hidden, saved one first", cds)
	}
}
