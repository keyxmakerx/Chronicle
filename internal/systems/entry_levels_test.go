package systems

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

func lvlAbility(name string) map[string]any {
	return map[string]any{"name": name, "type": "Action", "effect": "Does a thing."}
}

func lvlRow(level float64, gives, asks []any) map[string]any {
	r := map[string]any{"level": level}
	if gives != nil {
		r["gives"] = gives
	}
	if asks != nil {
		r["asks"] = asks
	}
	return r
}

func lvlFeature(name string) map[string]any {
	return map[string]any{"kind": "feature", "name": name, "description": "Text."}
}

func lvlTable(rows ...any) map[string]any { return map[string]any{EntryLevelsKey: rows} }

func TestValidateLevels(t *testing.T) {
	good := lvlTable(lvlRow(1,
		[]any{lvlFeature("Judgment"),
			map[string]any{"kind": "ability", "ability": lvlAbility("Smite")},
			map[string]any{"kind": "increase", "stat": "might", "amount": 1.0}},
		[]any{map[string]any{"kind": "skill", "count": 2.0, "from": []any{"interpersonal", "lore"}},
			map[string]any{"kind": "ability", "count": 1.0, "options": []any{map[string]any{"name": "A", "ability": lvlAbility("A")}}},
			map[string]any{"kind": "feature", "count": 1.0, "options": []any{map[string]any{"name": "F", "description": "d"}}},
			map[string]any{"kind": "perk", "count": 1.0, "from": []any{"crafting"}}}),
		lvlRow(2, nil, []any{map[string]any{"kind": "language", "count": 1.0, "from": []any{"Caelian"}}}))
	manyGives := make([]any, 9)
	for i := range manyGives {
		manyGives[i] = lvlFeature(fmt.Sprint("F", i))
	}
	rows21 := make([]any, 21)
	for i := range rows21 {
		rows21[i] = lvlRow(float64(i+1), []any{lvlFeature("x")}, nil)
	}
	rows20 := rows21[:20]
	skill := func(extra map[string]any) map[string]any {
		a := map[string]any{"kind": "skill", "count": 1.0, "from": []any{"a", "b"}}
		for k, v := range extra {
			a[k] = v
		}
		return a
	}
	one := func(gives, asks []any) map[string]any { return lvlTable(lvlRow(1, gives, asks)) }
	longName := strings.Repeat("n", maxEntryItemName+1)
	longText := strings.Repeat("t", maxEntryItemText+1)
	tests := []struct {
		name string
		p    map[string]any
		ok   bool
	}{
		{"full table", good, true},
		{"not a list", map[string]any{EntryLevelsKey: "x"}, false},
		{"empty", map[string]any{EntryLevelsKey: []any{}}, false},
		{"twenty rows", map[string]any{EntryLevelsKey: rows20}, true},
		{"twenty-one rows", map[string]any{EntryLevelsKey: rows21}, false},
		{"duplicate level", lvlTable(lvlRow(1, []any{lvlFeature("a")}, nil), lvlRow(1, []any{lvlFeature("b")}, nil)), false},
		{"level 0", lvlTable(lvlRow(0, []any{lvlFeature("a")}, nil)), false},
		{"level 21", lvlTable(lvlRow(21, []any{lvlFeature("a")}, nil)), false},
		{"fractional level", lvlTable(lvlRow(1.5, []any{lvlFeature("a")}, nil)), false},
		{"empty row", lvlTable(lvlRow(1, nil, nil)), false},
		{"row extras refused", lvlTable(map[string]any{"level": 1.0, "gives": []any{lvlFeature("a")}, "extras": []any{}}), false},
		{"row unknown key", lvlTable(map[string]any{"level": 1.0, "gives": []any{lvlFeature("a")}, "x": 1.0}), false},
		{"nine gives", one(manyGives, nil), false},
		{"eight gives", one(manyGives[:8], nil), true},
		{"five asks", one(nil, []any{skill(nil), skill(nil), skill(nil), skill(nil), skill(nil)}), false},
		{"unknown give kind", one([]any{map[string]any{"kind": "spell", "name": "x"}}, nil), false},
		{"unknown give key", one([]any{map[string]any{"kind": "feature", "name": "x", "cost": 1.0}}, nil), false},
		{"feature needs name", one([]any{map[string]any{"kind": "feature"}}, nil), false},
		{"feature name too long", one([]any{map[string]any{"kind": "feature", "name": longName}}, nil), false},
		{"feature text too long", one([]any{map[string]any{"kind": "feature", "name": "x", "description": longText}}, nil), false},
		{"ability bad part", one([]any{map[string]any{"kind": "ability", "ability": map[string]any{"name": "x", "bogus": "y"}}}, nil), false},
		{"ability missing", one([]any{map[string]any{"kind": "ability"}}, nil), false},
		{"increase amount 5", one([]any{map[string]any{"kind": "increase", "stat": "might", "amount": 5.0}}, nil), true},
		{"increase amount 6", one([]any{map[string]any{"kind": "increase", "stat": "might", "amount": 6.0}}, nil), false},
		{"increase amount 0", one([]any{map[string]any{"kind": "increase", "stat": "might", "amount": 0.0}}, nil), false},
		{"increase bad stat", one([]any{map[string]any{"kind": "increase", "stat": "my might", "amount": 1.0}}, nil), false},
		{"ask count 0", one(nil, []any{skill(map[string]any{"count": 0.0})}), false},
		{"ask count over list", one(nil, []any{skill(map[string]any{"count": 3.0})}), false},
		{"ask count 11", one(nil, []any{skill(map[string]any{"count": 11.0, "from": words(11, 5)})}), false},
		{"ask from empty", one(nil, []any{skill(map[string]any{"from": []any{}})}), false},
		{"ask from 41", one(nil, []any{skill(map[string]any{"from": words(41, 5)})}), false},
		{"ask from word too long", one(nil, []any{skill(map[string]any{"from": words(2, 201)})}), false},
		{"skill with options", one(nil, []any{skill(map[string]any{"options": []any{}})}), false},
		{"ask unknown kind", one(nil, []any{skill(map[string]any{"kind": "wish"})}), false},
		{"ask unknown key", one(nil, []any{skill(map[string]any{"extra": 1.0})}), false},
		{"feature ask with from", one(nil, []any{map[string]any{"kind": "feature", "count": 1.0, "from": []any{"a"}}}), false},
		{"feature option with ability", one(nil, []any{map[string]any{"kind": "feature", "count": 1.0, "options": []any{map[string]any{"name": "a", "ability": lvlAbility("a")}}}}), false},
		{"ability option without ability", one(nil, []any{map[string]any{"kind": "ability", "count": 1.0, "options": []any{map[string]any{"name": "a"}}}}), false},
		{"option unknown key", one(nil, []any{map[string]any{"kind": "feature", "count": 1.0, "options": []any{map[string]any{"name": "a", "x": 1.0}}}}), false},
		{"id kept", one([]any{map[string]any{"id": "abc123", "kind": "feature", "name": "x"}}, nil), true},
		{"id too short", one([]any{map[string]any{"id": "abc", "kind": "feature", "name": "x"}}, nil), false},
		{"id capitals", one([]any{map[string]any{"id": "ABC123", "kind": "feature", "name": "x"}}, nil), false},
		{"id twice", one([]any{map[string]any{"id": "abc123", "kind": "feature", "name": "x"}, map[string]any{"id": "abc123", "kind": "feature", "name": "y"}}, nil), false},
		{"id twice across rows", lvlTable(
			lvlRow(1, []any{map[string]any{"id": "abc123", "kind": "feature", "name": "x"}}, nil),
			lvlRow(2, nil, []any{skill(map[string]any{"id": "abc123"})})), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateEntryProperties(tt.p); (err == nil) != tt.ok {
				t.Fatalf("ok = %v, err %v", tt.ok, err)
			}
		})
	}
}

// The table is not one of the entry's abilities or lists, so it neither
// counts toward their caps nor is counted by them, and it has its own bytes
// budget.
func TestValidateLevels_Budgets(t *testing.T) {
	p := lvlTable(lvlRow(1, []any{map[string]any{"kind": "ability", "ability": lvlAbility("Inside")}}, nil))
	for i := 0; i < maxEntryAbilities; i++ {
		p[fmt.Sprint("ab", i)] = lvlAbility(fmt.Sprint("A", i))
	}
	for i := 0; i < maxEntryLists; i++ {
		p[fmt.Sprint("list", i)] = []any{map[string]any{"name": "x"}}
	}
	if err := ValidateEntryProperties(p); err != nil {
		t.Fatalf("levels counted toward a cap: %v", err)
	}

	// Rest of the entry near its cap plus a table well over it: fine.
	big := lvlTable()
	var rows []any
	for lv := 1; lv <= 10; lv++ {
		var gives []any
		for i := 0; i < 4; i++ {
			gives = append(gives, map[string]any{"kind": "feature", "name": fmt.Sprint("F", lv, i), "description": strings.Repeat("d", 700)})
		}
		rows = append(rows, lvlRow(float64(lv), gives, nil))
	}
	big[EntryLevelsKey] = rows
	for _, k := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o"} {
		big[k] = strings.Repeat("t", maxEntryPropText)
	}
	if err := ValidateEntryProperties(big); err != nil {
		t.Fatalf("table and rest should be budgeted apart: %v", err)
	}

	// A table over its own budget is refused.
	for lv := 1; lv <= 20; lv++ {
		var gives []any
		for i := 0; i < 8; i++ {
			gives = append(gives, map[string]any{"kind": "feature", "name": fmt.Sprint("F", lv, i), "description": strings.Repeat("d", 1000)})
		}
		rows = append(rows, lvlRow(float64(lv+100), gives, nil))
	}
	over := lvlTable(rows[:0]...)
	var all []any
	for lv := 1; lv <= 20; lv++ {
		var gives []any
		for i := 0; i < 8; i++ {
			gives = append(gives, map[string]any{"kind": "feature", "name": fmt.Sprint("F", lv, i), "description": strings.Repeat("d", 1000)})
		}
		all = append(all, lvlRow(float64(lv), gives, nil))
	}
	over[EntryLevelsKey] = all
	if err := ValidateEntryProperties(over); err == nil {
		t.Fatal("an over-budget table was accepted")
	}
}

// A stored table the validator does not understand passes only unchanged.
func TestValidateLevels_Carried(t *testing.T) {
	odd := lvlTable(map[string]any{"level": 1.0, "gives": []any{map[string]any{"kind": "spell", "name": "x"}}})
	if err := ValidateEntryProperties(odd); err == nil {
		t.Fatal("a new entry may not carry")
	}
	if err := ValidateEntryPropertiesOnto(odd, odd); err != nil {
		t.Fatalf("unchanged carried table refused: %v", err)
	}
	changed := lvlTable(map[string]any{"level": 2.0, "gives": []any{map[string]any{"kind": "spell", "name": "x"}}})
	if err := ValidateEntryPropertiesOnto(changed, odd); err == nil {
		t.Fatal("a changed table passed the carried rule")
	}
}

func TestFillLevelIDs(t *testing.T) {
	mk := func() map[string]any {
		return lvlTable(
			lvlRow(1, []any{lvlFeature("Judgment"), map[string]any{"kind": "increase", "stat": "might", "amount": 1.0}},
				[]any{map[string]any{"kind": "skill", "count": 1.0, "from": []any{"a"}}}),
			lvlRow(2, []any{lvlFeature("Judgment")}, nil))
	}
	ids := func(p map[string]any) []string {
		var out []string
		for _, r := range p[EntryLevelsKey].([]any) {
			row := r.(map[string]any)
			for _, sec := range []string{"gives", "asks"} {
				l, _ := row[sec].([]any)
				for _, it := range l {
					out = append(out, it.(map[string]any)["id"].(string))
				}
			}
		}
		return out
	}
	first := mk()
	fillLevelIDs(first, nil)
	got := ids(first)
	if len(got) != 4 {
		t.Fatalf("ids = %v", got)
	}
	seen := map[string]bool{}
	for _, id := range got {
		if !levelIDPattern.MatchString(id) || seen[id] {
			t.Fatalf("bad or repeated id %q in %v", id, got)
		}
		seen[id] = true
	}
	// A replace with no ids (an AI rewrite) takes the stored ids back, by
	// level, kind and name.
	again := mk()
	fillLevelIDs(again, first)
	if fmt.Sprint(ids(again)) != fmt.Sprint(got) {
		t.Errorf("ids moved: %v vs %v", ids(again), got)
	}
	// A renamed feature gets a new id; the rest keep theirs.
	renamed := mk()
	renamed[EntryLevelsKey].([]any)[0].(map[string]any)["gives"].([]any)[0].(map[string]any)["name"] = "Verdict"
	fillLevelIDs(renamed, first)
	r := ids(renamed)
	if r[0] == got[0] || r[1] != got[1] || r[2] != got[2] || r[3] != got[3] {
		t.Errorf("renamed ids = %v, stored %v", r, got)
	}
	// An id the writer supplied is never replaced, and no id repeats.
	given := lvlTable(lvlRow(1, []any{map[string]any{"id": "mine01", "kind": "feature", "name": "Judgment"}, lvlFeature("Judgment")}, nil))
	fillLevelIDs(given, first)
	g := ids(given)
	if g[0] != "mine01" || g[1] == "mine01" || g[1] == g[0] {
		t.Errorf("given ids = %v", g)
	}
	// Not a table: nothing happens, nothing panics.
	fillLevelIDs(map[string]any{"x": 1.0}, nil)
	fillLevelIDs(map[string]any{EntryLevelsKey: "junk"}, nil)
}

func TestCleanLevelTexts(t *testing.T) {
	dirty := `<img src="x" onerror="alert(1)">hi`
	p := lvlTable(lvlRow(1,
		[]any{map[string]any{"kind": "feature", "name": "x", "description": dirty},
			map[string]any{"kind": "ability", "ability": map[string]any{"name": "a", "effect": dirty}}},
		[]any{map[string]any{"kind": "feature", "count": 1.0, "options": []any{map[string]any{"name": "o", "description": dirty}}}}))
	if !cleanLevelTexts(p) {
		t.Fatal("expected a change")
	}
	if s := fmt.Sprint(p); strings.Contains(s, "onerror") {
		t.Errorf("markup kept: %s", s)
	}
	clean := lvlTable(lvlRow(1, []any{map[string]any{"kind": "feature", "name": "x", "description": "It's <b>fine</b>"}}, nil))
	if cleanLevelTexts(clean) {
		t.Error("clean text was rewritten")
	}
}

// Through the service: ids are filled on create and survive a rewrite that
// leaves them out; a GM-only span in a nested text never reaches a player.
func TestLevels_ThroughService(t *testing.T) {
	svc, _ := newEntrySvc(entryTestManifest())
	ctx := context.Background()
	secret := `<p>Open. <span data-secret="true">DIRSECRET</span></p>`
	table := func() map[string]any {
		return lvlTable(lvlRow(1, []any{
			map[string]any{"kind": "feature", "name": "Judgment", "description": secret},
			map[string]any{"kind": "ability", "ability": map[string]any{"name": "Smite", "effect": secret}}},
			[]any{map[string]any{"kind": "feature", "count": 1.0, "options": []any{map[string]any{"name": "O", "description": secret}}}}))
	}
	e, err := svc.Create(ctx, "c1", dirActor, CreateSystemEntryInput{FieldKey: "ancestry", Name: "Paladin", Properties: table()})
	if err != nil {
		t.Fatal(err)
	}
	stored := e.Properties[EntryLevelsKey].([]any)[0].(map[string]any)["gives"].([]any)[0].(map[string]any)["id"]
	if id, _ := stored.(string); !levelIDPattern.MatchString(id) {
		t.Fatalf("no id filled: %v", stored)
	}
	pl, _ := svc.List(ctx, "c1", "ancestry", playerActor)
	if len(pl) != 1 || strings.Contains(fmt.Sprint(pl[0].Properties), "DIRSECRET") || !strings.Contains(fmt.Sprint(pl[0].Properties), "Open.") {
		t.Errorf("player view: %v", pl[0].Properties)
	}
	dl, _ := svc.List(ctx, "c1", "ancestry", dirActor)
	if !strings.Contains(fmt.Sprint(dl[0].Properties), "DIRSECRET") {
		t.Error("director lost the GM-only part")
	}
}

func TestLevels_UpdateKeepsIDs(t *testing.T) {
	svc, _ := newEntrySvc(entryTestManifest())
	ctx := context.Background()
	mk := func() map[string]any {
		return lvlTable(lvlRow(1, []any{lvlFeature("Judgment")}, nil))
	}
	e, err := svc.Create(ctx, "c1", dirActor, CreateSystemEntryInput{FieldKey: "ancestry", Name: "Paladin", Properties: mk()})
	if err != nil {
		t.Fatal(err)
	}
	id := func(p map[string]any) any {
		return p[EntryLevelsKey].([]any)[0].(map[string]any)["gives"].([]any)[0].(map[string]any)["id"]
	}
	was := id(e.Properties)
	up, err := svc.Update(ctx, "c1", dirActor, e.ID, UpdateSystemEntryInput{Properties: patch.Of(mk())})
	if err != nil {
		t.Fatal(err)
	}
	if got := id(up.Properties); got != was {
		t.Errorf("id changed on a replace: %v -> %v", was, got)
	}
}

// An increase must name a number the sheet holds: an unknown stat is refused
// on create and on a changed table, while a stored table saved unchanged
// still rides along.
func TestLevels_IncreaseNamesASheetNumber(t *testing.T) {
	m := entryTestManifest()
	m.EntityPresets[0].Fields = append(m.EntityPresets[0].Fields, FieldDef{Key: "stamina_max", Label: "Max Stamina", Type: "number"})
	svc, repo := newEntrySvc(m)
	ctx := context.Background()
	raise := func(stat string, amount float64) map[string]any {
		return lvlTable(lvlRow(2, []any{map[string]any{"kind": "increase", "stat": stat, "amount": amount}}, nil))
	}
	for _, stat := range []string{"stamina", "level", "ancestry"} {
		_, err := svc.Create(ctx, "c1", dirActor, CreateSystemEntryInput{FieldKey: "ancestry", Name: "Bad " + stat, Properties: raise(stat, 1)})
		if err == nil || !strings.Contains(err.Error(), "Max Stamina") {
			t.Errorf("create with stat %q: err = %v, want a refusal naming the sheet's numbers", stat, err)
		}
	}
	e, err := svc.Create(ctx, "c1", dirActor, CreateSystemEntryInput{FieldKey: "ancestry", Name: "Paladin", Properties: raise("stamina_max", 3)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, "c1", dirActor, e.ID, UpdateSystemEntryInput{Properties: patch.Of(raise("stamina", 3))}); err == nil {
		t.Error("an update to an unknown stat was accepted")
	}
	// A table stored before the check keeps saving while it is left alone.
	old := raise("stamina", 3)
	fillLevelIDs(old, nil)
	repo.rows[0].Properties = old
	if _, err := svc.Update(ctx, "c1", dirActor, e.ID, UpdateSystemEntryInput{Summary: patch.Of("Holy."), Properties: patch.Of(copyProps(old))}); err != nil {
		t.Errorf("an unchanged stored table was refused: %v", err)
	}
}

// A sheet with no number to offer leaves the stat typed, so nothing is refused.
func TestLevels_IncreaseUncheckedWithoutSheetNumbers(t *testing.T) {
	svc, _ := newEntrySvc(entryTestManifest())
	table := lvlTable(lvlRow(2, []any{map[string]any{"kind": "increase", "stat": "stamina", "amount": 1.0}}, nil))
	if _, err := svc.Create(context.Background(), "c1", dirActor, CreateSystemEntryInput{FieldKey: "ancestry", Name: "Paladin", Properties: table}); err != nil {
		t.Errorf("refused with no numbers to pick from: %v", err)
	}
	if err := svc.CheckLevelStats(context.Background(), "c1", "ancestry", table, nil); err != nil {
		t.Errorf("CheckLevelStats = %v", err)
	}
}

func TestLevelsGuide(t *testing.T) {
	g := LevelsGuide()
	for _, want := range []string{EntryLevelsKey, "gives", "asks", "feature", "ability", "increase", "skill", "language", "perk", "options", "from", "count"} {
		if !strings.Contains(g, want) {
			t.Errorf("guide lacks %q", want)
		}
	}
}

// The rules page reads a campaign entry's details generically; a level table
// is neither a list of named items nor words, so it is left out rather than
// drawn as garbage.
func TestLevels_RulesPageSkipsTable(t *testing.T) {
	props := map[string]any{"size": "M", EntryLevelsKey: []any{lvlRow(1, []any{lvlFeature("Judgment")}, nil)}}
	for _, d := range buildTable(nil, props, true, "x-") {
		if s := fmt.Sprintf("%+v", d); strings.Contains(s, "map[") || strings.Contains(s, "Judgment") {
			t.Errorf("table drawn: %s", s)
		}
	}
}
