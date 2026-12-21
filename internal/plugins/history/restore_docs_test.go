package history

import "testing"

func TestMergeDocMarks(t *testing.T) {
	for _, tt := range []struct{ name, saved, now, want string }{
		{"a quest step hidden since stays hidden", `{"steps":[{"id":"a","shown":true,"text":"old"},{"id":"b","shown":true}]}`,
			`{"steps":[{"id":"b","shown":true},{"id":"a","shown":false,"text":"new"}]}`,
			`{"steps":[{"id":"a","shown":false,"text":"old"},{"id":"b","shown":true}]}`},
		{"a step shown since goes back to hidden", `{"steps":[{"id":"a","shown":false}]}`, `{"steps":[{"id":"a","shown":true}]}`,
			`{"steps":[{"id":"a","shown":false}]}`},
		{"a named part", `{"layout":{"map":{"hidden":false,"x":1.50}}}`, `{"layout":{"map":{"hidden":true,"x":2}}}`,
			`{"layout":{"map":{"hidden":true,"x":1.50}}}`},
		{"a block hidden by settings it did not have", `{"rows":[{"id":"r","blocks":[{"id":"b","type":"t"}]}]}`,
			`{"rows":[{"id":"r","blocks":[{"id":"b","type":"t","config":{"visibility":"dm_only"}}]}]}`,
			`{"rows":[{"id":"r","blocks":[{"id":"b","type":"t","config":{"visibility":"dm_only"}}]}]}`},
		{"unreadable then", `{bad`, `{"a":1}`, `{"a":1}`},
	} {
		got, _ := mergeDocMarks(c(tt.saved), c(tt.now))
		if !sameJSON(got.V, []byte(tt.want)) {
			t.Errorf("%s: got %s, want %s", tt.name, got.V, tt.want)
		}
	}
}

func TestMergeRow_ReachAndFog(t *testing.T) {
	cols := []string{"who", "announced", "fog_enabled", "explored"}
	col := map[string]int{"who": 0, "announced": 1, "fog_enabled": 2, "explored": 3}
	open, closed := []cell{c("all"), c("ahead"), c("0"), c("1")}, []cell{c("dm"), c("on_day"), c("1"), c("0")}
	for _, tt := range [][2][]cell{{open, closed}, {closed, open}} {
		row := append([]cell{}, tt[0]...)
		if !mergeRow(row, col, cols, tt[1]) {
			t.Error("the change was not reported")
		}
		for i := range row {
			if !sameCell(row[i], closed[i]) {
				t.Errorf("%s = %s, want the stricter %s", cols[i], row[i].V, closed[i].V)
			}
		}
	}
}
