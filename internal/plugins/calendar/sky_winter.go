package calendar

// SkyWinterSpan is one stretch of the year, first and last day included. One
// that ends before it starts runs over the year's end.
type SkyWinterSpan struct {
	StartMonth int `json:"start_month"`
	StartDay   int `json:"start_day"`
	EndMonth   int `json:"end_month"`
	EndDay     int `json:"end_day"`
}

// snowlessClimates are too warm for snow to lie in any season.
var snowlessClimates = map[string]bool{
	"tropical": true, "rainforest": true, "savanna": true, "desert": true, "bayou": true, "ashlands": true,
}

// skyWinter is when the land behind the sky lies under snow: every season
// whose name reads as winter, else the coldest one whatever its name. A
// calendar without seasons, or whose seasons are only wet and dry, has none.
func (c *Calendar) skyWinter(climate string) []SkyWinterSpan {
	if snowlessClimates[climate] {
		return nil
	}
	var out []SkyWinterSpan
	add := func(s *Season) {
		out = append(out, SkyWinterSpan{StartMonth: s.StartMonth, StartDay: s.StartDay, EndMonth: s.EndMonth, EndDay: s.EndDay})
	}
	for i := range c.Seasons {
		if seasonKind(c.Seasons[i].Name) == "winter" {
			add(&c.Seasons[i])
		}
	}
	if len(out) == 0 {
		if s := c.coldestSeason(); s != nil {
			add(s)
		}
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
