package calendar

import (
	"fmt"
	"strings"
	"testing"
)

func TestSkySeasons(t *testing.T) {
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
		want    string // each span as its season and first month
	}{
		{"named winter", []Season{s("Spring", 3, 5), s("Summer", 6, 8), s("Autumn", 9, 11), s("Winter", 12, 2)}, "temperate", "autumn 9, winter 12"},
		{"two cold ones", []Season{s("First Frost", 11, 12), s("Deepwinter", 1, 2), s("Summer", 6, 8)}, "highland", "winter 11, winter 1"},
		{"found opposite summer", []Season{s("Summer", 4, 6), s("The Still", 9, 1)}, "highland", "winter 9"},
		{"unknown names, near the year's start", []Season{s("Ember", 2, 6), s("Vell", 7, 1)}, "highland", "autumn 2, winter 7"},
		{"no winter where that day is spring", []Season{s("Spring", 1, 6), s("Vell", 7, 12)}, "highland", ""},
		{"wet and dry", []Season{s("The Rains", 5, 10), s("Dry season", 11, 4)}, "highland", ""},
		{"no seasons", nil, "highland", ""},
		{"one season", []Season{s("Vell", 1, 12)}, "highland", ""},
		{"no autumn in a season with a name of its own", []Season{s("Summer", 4, 9), s("Winter", 10, 3)}, "highland", "winter 10"},
		{"warm all year", []Season{s("Summer", 6, 8), s("Winter", 12, 2)}, "tropical", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Calendar{CurrentYear: 10, Months: months, Seasons: tt.seasons}
			var got []string
			for _, sp := range c.skySeasons(tt.climate) {
				got = append(got, fmt.Sprintf("%s %d", sp.Season, sp.StartMonth))
			}
			if strings.Join(got, ", ") != tt.want {
				t.Fatalf("got %v, want %s", got, tt.want)
			}
		})
	}
}
