package systems

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func addedManifest(t *testing.T, prefer, field string) *SystemManifest {
	t.Helper()
	var m SystemManifest
	raw := `{"id":"x","foundry_item_prefer":` + prefer + `,"entity_presets":[{"slug":"x-character","category":"character","fields":[` + field + `]}]}`
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	m.sanitizeAddedItems()
	return &m
}

const addedList = `{"key":"spells","label":"Spells","type":"string","foundry_collection":"items","foundry_item_type":["spell"],"foundry_writable":true`

// The module learns how an added item starts, and which edition's to take,
// only from what this endpoint sends.
func TestAddedItems_ReachTheModule(t *testing.T) {
	m := addedManifest(t, `{"system.source.rules":"2024"}`,
		addedList+`,"foundry_item_added":{"system.prepared":{"value":1,"when":"system.level"},"system.on":{"value":false}}}`)
	if len(m.EntryFieldWarnings) != 0 {
		t.Fatalf("warnings: %v", m.EntryFieldWarnings)
	}
	b, err := json.Marshal(m.CharacterFieldsForAPI())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"foundry_item_prefer":{"system.source.rules":"2024"}`,
		`"foundry_item_added":{"system.on":{"value":false},"system.prepared":{"value":1,"when":"system.level"}}`,
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("response lacks %s:\n%s", want, b)
		}
	}
}

func TestAddedItems_BadDeclarationsDropped(t *testing.T) {
	m := addedManifest(t, `{"name":"x","system.constructor.a":"x","system.a":{"b":1},"system.ok":"y"}`,
		addedList+`,"foundry_item_added":{"name":{"value":1},"system.a":{"value":[1]},"system.b":{"value":1,"when":"flags.x"},"system.c":{"value":2}}}`)
	if want := map[string]any{"system.ok": "y"}; !reflect.DeepEqual(m.FoundryItemPrefer, want) {
		t.Errorf("prefer = %v, want %v", m.FoundryItemPrefer, want)
	}
	if got := m.EntityPresets[0].Fields[0].FoundryItemAdded; len(got) != 1 || got["system.c"].Value != float64(2) {
		t.Errorf("added = %v, want only system.c", got)
	}
	if len(m.EntryFieldWarnings) != 6 {
		t.Errorf("warnings = %v, want 6", m.EntryFieldWarnings)
	}
}

func TestAddedItems_OnlyOnWrittenLists(t *testing.T) {
	const added = `"foundry_item_added":{"system.a":{"value":1}}}`
	for name, field := range map[string]string{
		"not written": strings.Replace(addedList, `,"foundry_writable":true`, "", 1) + "," + added,
		"single":      addedList + `,"foundry_item_single":true,` + added,
		"GM-only":     addedList + `,"gm_only":true,` + added,
		"no items":    `{"key":"hp","type":"number","foundry_path":"system.hp","foundry_writable":true,` + added,
	} {
		m := addedManifest(t, `null`, field)
		if m.EntityPresets[0].Fields[0].FoundryItemAdded != nil || len(m.EntryFieldWarnings) != 1 {
			t.Errorf("%s: kept %v, warnings %v", name, m.EntityPresets[0].Fields[0].FoundryItemAdded, m.EntryFieldWarnings)
		}
	}
}
