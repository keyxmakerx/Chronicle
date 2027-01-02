package trackers

import "testing"

func pullKind(t *testing.T) Kind {
	t.Helper()
	five := 5
	k, err := validateKind(KindInput{Name: "The gate", Shape: ShapePull, Max: &five, Steps: []Step{{Name: "Wardens", Text: "It stays shut."}, {Name: "Smugglers"}}})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestPullKindRules(t *testing.T) {
	sides := []Step{{Name: "A"}, {Name: "B"}}
	n := func(i int) *int { return &i }
	for name, in := range map[string]KindInput{
		"no pulls":   {Name: "x", Shape: ShapePull, Steps: sides},
		"too many":   {Name: "x", Shape: ShapePull, Steps: sides, Max: n(13)},
		"none":       {Name: "x", Shape: ShapePull, Steps: sides, Max: n(0)},
		"one side":   {Name: "x", Shape: ShapePull, Steps: sides[:1], Max: n(5)},
		"three":      {Name: "x", Shape: ShapePull, Steps: append([]Step{{Name: "C"}}, sides...), Max: n(5)},
		"unnamed":    {Name: "x", Shape: ShapePull, Steps: []Step{{Name: "A"}, {Text: "b"}}, Max: n(5)},
		"bad letter": {Name: "x", Shape: ShapePull, Steps: []Step{{Name: "A"}, {Name: "b\x00"}}, Max: n(5)},
	} {
		if _, err := validateKind(in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := CheckShape(Shape{Shape: ShapePull, Max: n(5), Steps: sides}); err == nil {
		t.Error("a recipe part may not hold a tug of war of its own")
	}
}

// It starts even, moves toward either side, and stops where one has won; a
// pull past the win is lost, like a step past any end.
func TestPullLedger(t *testing.T) {
	k := pullKind(t)
	pull := func(n int) Entry { return Entry{Op: OpAdd, Amount: n} }
	for _, tt := range []struct {
		entries []Entry
		want    int
		now     string
	}{
		{nil, 0, "Even: neither side leads"},
		{[]Entry{pull(1), pull(1), pull(1), pull(-1)}, 2, "Smugglers: ahead by 2, 3 more to win"},
		{[]Entry{pull(-9), pull(-1)}, -5, "Wardens: won. It stays shut."},
		{[]Entry{pull(-9), pull(1)}, -4, "Wardens: ahead by 4, 1 more to win"},
		{[]Entry{{Op: OpSet, Amount: 9}}, 5, "Smugglers: won"},
	} {
		v, _ := fold(k, tt.entries)
		if v != tt.want || nowText(k, v) != tt.now {
			t.Errorf("%v: %d %q, want %d %q", tt.entries, v, nowText(k, v), tt.want, tt.now)
		}
	}
}

func TestPullOnTheWorldClocks(t *testing.T) {
	r := ringFor("c", SharedTracker{Shape: ShapePull, Bounded: true, Min: -5, Max: 5, Value: -2, Count: 2})
	if r.Label != "2" || r.Pct != 30 {
		t.Errorf("ring = %s %d%%, want 2 and 30%%", r.Label, r.Pct)
	}
}
