package calendar

import (
	"testing"
)

func TestSkyWinter(t *testing.T) {
	months := make([]Month, 12)
	for i := range months {
		months[i] = Month{Name: "M", Days: 30, SortOrder: i}
	}
	s := func(name string, sm, em int) Season {
		return Season{Name: name, StartMonth: sm, StartDay: 1, EndMonth: em, EndDay: 30}
	}
	tests := []struct {
		name    string
		seasons []Season
		climate string
		want    []int // start months
	}{
		{"named winter", []Season{s("Spring", 3, 5), s("Summer", 6, 8), s("Autumn", 9, 11), s("Winter", 12, 2)}, "temperate", []int{12}},
		{"two cold ones", []Season{s("First Frost", 11, 12), s("Deepwinter", 1, 2), s("Summer", 6, 8)}, "highland", []int{11, 1}},
		{"found opposite summer", []Season{s("Summer", 4, 6), s("The Still", 9, 1)}, "highland", []int{9}},
		{"unknown names, near the year's start", []Season{s("Ember", 2, 6), s("Vell", 7, 1)}, "highland", []int{7}},
		{"no winter where that day is spring", []Season{s("Spring", 1, 6), s("Vell", 7, 12)}, "highland", nil},
		{"wet and dry", []Season{s("The Rains", 5, 10), s("Dry season", 11, 4)}, "highland", nil},
		{"no seasons", nil, "highland", nil},
		{"one season", []Season{s("Vell", 1, 12)}, "highland", nil},
		{"never snows", []Season{s("Summer", 6, 8), s("Winter", 12, 2)}, "tropical", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Calendar{CurrentYear: 10, Months: months, Seasons: tt.seasons}
			got := c.skyWinter(tt.climate)
			if len(got) != len(tt.want) {
				t.Fatalf("got %+v, want starts %v", got, tt.want)
			}
			for i, w := range tt.want {
				if got[i].StartMonth != w {
					t.Errorf("span %d starts in month %d, want %d", i, got[i].StartMonth, w)
				}
			}
		})
	}
}
