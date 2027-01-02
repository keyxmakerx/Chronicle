package calendar

// SkySeasonSpan is one stretch of the year the land looks different in, first
// and last day included. One that ends before it starts runs over the year's
// end.
type SkySeasonSpan struct {
	// Season is autumn or winter.
	Season     string `json:"season"`
	StartMonth int    `json:"start_month"`
	StartDay   int    `json:"start_day"`
	EndMonth   int    `json:"end_month"`
	EndDay     int    `json:"end_day"`
}

// evergreenClimates are warm the whole year: no leaves turn and no snow lies.
var evergreenClimates = map[string]bool{
	"tropical": true, "rainforest": true, "savanna": true, "desert": true, "mediterranean": true, "bayou": true, "ashlands": true,
}

// skySeasons is when the land behind the sky wears its autumn and its winter.
// Winter is every season whose name reads as one, else the coldest whatever
// its name; autumn is every season named so, else the unnamed one just before
// winter. A calendar without seasons, or with only wet and dry ones, has
// neither: the land keeps its one look.
func (c *Calendar) skySeasons(climate string) []SkySeasonSpan {
	if evergreenClimates[climate] {
		return nil
	}
	var out []SkySeasonSpan
	add := func(season string, s *Season) {
		out = append(out, SkySeasonSpan{Season: season, StartMonth: s.StartMonth, StartDay: s.StartDay, EndMonth: s.EndMonth, EndDay: s.EndDay})
	}
	var winters []*Season
	autumn := false
	for i := range c.Seasons {
		switch s := &c.Seasons[i]; seasonKind(s.Name) {
		case "winter":
			winters = append(winters, s)
		case "autumn":
			autumn = true
			add("autumn", s)
		}
	}
	if len(winters) == 0 {
		if s := c.coldestSeason(); s != nil {
			winters = append(winters, s)
		}
	}
	for _, w := range winters {
		for i := range c.Seasons {
			s := &c.Seasons[i]
			if autumn || seasonKind(s.Name) != "" {
				continue
			}
			next, ok := c.AddDays(DayDate{Year: c.CurrentYear, Month: s.EndMonth, Day: s.EndDay}, 1)
			if ok && next.Month == w.StartMonth && next.Day == w.StartDay {
				add("autumn", s)
			}
		}
		add("winter", w)
	}
	return out
}

// coldestSeason is the season lying over the year's coldest day: half a year
// from the middle of summer when one is named, else near the year's start, as
// the weather engine has it. Nil when that day falls in no season, in one
// whose name says it is something else, or when there is only one season.
func (c *Calendar) coldestSeason() *Season {
	length := c.YearLengthForYear(c.CurrentYear)
	if len(c.Seasons) < 2 || length <= 0 {
		return nil
	}
	first := c.absDayIndex(c.CurrentYear, 1, 1)
	cold := length / 25
	for i := range c.Seasons {
		s := &c.Seasons[i]
		if seasonKind(s.Name) != "summer" {
			continue
		}
		from, to := c.absDayIndex(c.CurrentYear, s.StartMonth, s.StartDay)-first, c.absDayIndex(c.CurrentYear, s.EndMonth, s.EndDay)-first
		if to < from {
			to += length
		}
		cold = ((from+to)/2 + length/2) % length
		break
	}
	for i := range c.Seasons {
		s := &c.Seasons[i]
		from, to := c.absDayIndex(c.CurrentYear, s.StartMonth, s.StartDay)-first, c.absDayIndex(c.CurrentYear, s.EndMonth, s.EndDay)-first
		if in := cold >= from && cold <= to; in || (to < from && (cold >= from || cold <= to)) {
			if seasonKind(s.Name) != "" {
				return nil
			}
			return s
		}
	}
	return nil
}
