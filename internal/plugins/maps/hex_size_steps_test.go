package maps

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The AI reads and writes hex size in the same steps the Hexes tool shows, so
// the two lists and the rule behind them must agree.
func TestHexSizeStepsMatchTheHexesTool(t *testing.T) {
	src, err := os.ReadFile("static/js/map_hexes.js")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`var SIZE_STEPS = \[([0-9, ]+)\];`).FindSubmatch(src)
	if m == nil {
		t.Fatal("SIZE_STEPS not found in map_hexes.js")
	}
	var js []int
	for _, f := range strings.Split(string(m[1]), ",") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			t.Fatal(err)
		}
		js = append(js, n)
	}
	if len(js) != len(HexSizeSteps) {
		t.Fatalf("JS steps %v, Go steps %v", js, HexSizeSteps)
	}
	for i, n := range HexSizeSteps {
		if js[i] != n {
			t.Fatalf("JS steps %v, Go steps %v", js, HexSizeSteps)
		}
		size := HexGridSizeFor(n)
		if size < 10 || size > 300 {
			t.Errorf("step %d gives grid size %d, outside the settings range", n, size)
		}
		if got := HexAcrossFor(size); got != n {
			t.Errorf("step %d stores %d, which reads back as %d", n, size, got)
		}
	}
	if !strings.Contains(string(src), "return Math.round(2000 / (SQRT3 * n));") {
		t.Error("the JS grid size rule is no longer 2000 / (sqrt3 * n)")
	}
}
