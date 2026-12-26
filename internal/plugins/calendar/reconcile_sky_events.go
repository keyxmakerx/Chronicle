package calendar

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// The sky generator used to save an eclipse, a blood moon or a comet as words
// alone, so the day came and the sky did not change. This file finds those
// events by the generator's own sentences and gives them the sky they
// describe.

// GeneratedSkiesKey is the site setting that records the repair has run. Once
// only: an owner who later takes the sky off an event keeps it off.
const GeneratedSkiesKey = "calendar.generated_skies_drawn"

// PlainSkyEvent is a stored event whose payload draws nothing.
type PlainSkyEvent struct {
	ID, CalendarID, Name string
	Description          string // as plain text
	Payload              *string
}

// GeneratedSkyStore is the persistence surface DrawGeneratedSkies needs.
type GeneratedSkyStore interface {
	// EachPlainEvent calls fn for every event with no payload, or with only
	// the year track's generated mark.
	EachPlainEvent(ctx context.Context, fn func(PlainSkyEvent)) error
	GetMoons(ctx context.Context, calendarID string) ([]Moon, error)
	// SetPayload stores payload if the event's is still was, and reports
	// whether it did.
	SetPayload(ctx context.Context, eventID string, was *string, payload string) (bool, error)
}

// SkyOnceStore reads and writes the setting that marks the repair as done.
// Get returns a not-found error for a key never set.
type SkyOnceStore interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
}

// DrawGeneratedSkies gives every stored event that still reads as the sky
// generator wrote it the sky it describes, once per install, and returns how
// many it changed. An event whose words were rewritten, or that already
// carries a payload of its own, is left alone. If one fails the setting stays
// unset and the next boot takes the rest: a repaired event no longer counts
// as plain.
func DrawGeneratedSkies(ctx context.Context, store GeneratedSkyStore, once SkyOnceStore) (int, error) {
	done, err := once.Get(ctx, GeneratedSkiesKey)
	var ae *apperror.AppError
	if err != nil && (!errors.As(err, &ae) || ae.Code != http.StatusNotFound) {
		return 0, fmt.Errorf("calendar.DrawGeneratedSkies: read marker: %w", err)
	}
	if done != "" {
		return 0, nil
	}
	var found []PlainSkyEvent
	if err := store.EachPlainEvent(ctx, func(e PlainSkyEvent) {
		if skyFromWords(e.Description) != nil {
			found = append(found, e)
		}
	}); err != nil {
		return 0, fmt.Errorf("calendar.DrawGeneratedSkies: list events: %w", err)
	}
	moons := map[string][]Moon{}
	total := 0
	var firstErr error
	for _, e := range found {
		ok, err := drawOneSky(ctx, store, e, moons)
		if err != nil {
			slog.Error("calendar: drawing a generated sky event failed; continuing",
				slog.String("event_id", e.ID), slog.Any("error", err))
			if firstErr == nil {
				firstErr = fmt.Errorf("calendar.DrawGeneratedSkies: event %s: %w", e.ID, err)
			}
		}
		if ok {
			total++
		}
	}
	if firstErr != nil {
		return total, firstErr
	}
	if err := once.Set(ctx, GeneratedSkiesKey, "1"); err != nil {
		return total, fmt.Errorf("calendar.DrawGeneratedSkies: write marker: %w", err)
	}
	return total, nil
}

func drawOneSky(ctx context.Context, store GeneratedSkyStore, e PlainSkyEvent, moons map[string][]Moon) (bool, error) {
	ms, ok := moons[e.CalendarID]
	if !ok {
		var err error
		if ms, err = store.GetMoons(ctx, e.CalendarID); err != nil {
			return false, err
		}
		moons[e.CalendarID] = ms
	}
	p := skyFromWords(e.Description).payload(e.Name, ms)
	if p == nil {
		return false, nil
	}
	if e.Payload != nil {
		// The year track's mark moves inside, so its tools still know the
		// event as one they made.
		var mark GeneratedMark
		if json.Unmarshal([]byte(*e.Payload), &mark) == nil && mark.Lane != "" {
			p.Generated = &mark
		}
	}
	if err := p.Validate(); err != nil {
		return false, err
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return false, err
	}
	return store.SetPayload(ctx, e.ID, e.Payload, string(raw))
}

// wordedSky is a sky read back from the generator's sentence: the payload it
// describes, and the moon it is about.
type wordedSky struct {
	sky SkyEventPayload
	// moon is the moon the sentence names. moonsInName means the moons are
	// the ones the event's name lists instead; allMoons, every one that has
	// phases.
	moon                  string
	moonsInName, allMoons bool
}

// payload is the sky for a calendar with these moons, or nil when the moon it
// is about is not one of them.
func (w *wordedSky) payload(name string, moons []Moon) *SkyEventPayload {
	p := w.sky
	for _, m := range moons {
		named := w.moon != "" && strings.EqualFold(m.Name, w.moon)
		if named || w.moonsInName && namesWord(name, m.Name) || w.allMoons && m.CycleDays > 0 {
			if len(p.Moons) < maxSkyEventMoons {
				p.Moons = append(p.Moons, m.ID)
			}
		}
	}
	if (w.moon != "" || w.moonsInName) && len(p.Moons) == 0 {
		return nil
	}
	return &p
}

// namesWord reports whether text holds name as whole words.
func namesWord(text, name string) bool {
	if name = strings.TrimSpace(name); name == "" {
		return false
	}
	return regexp.MustCompile(`(?i)(^|[^\pL\pN])` + regexp.QuoteMeta(name) + `($|[^\pL\pN])`).MatchString(text)
}

// The generator's colours for what the sentences call them.
var skyWordColors = map[string]string{"green": "#bff2cf", "white-gold": "#fff1c9", "blue-white": "#d6e8ff"}

var skyWordCompass = map[string]string{
	"north": "N", "north-east": "NE", "east": "E", "south-east": "SE",
	"south": "S", "south-west": "SW", "west": "W", "north-west": "NW",
}

var skyWordNumbers = map[string]int{"two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7}

const skyWordsDir = `(high in |low in )?the (north-east|north-west|south-east|south-west|north|south|east|west)`

// skySentences are the generator's sentences and the sky each describes. m is
// the sentence's match. Frozen on purpose: they describe what was written
// before events carried their sky, not what the generator writes now.
var skySentences = []struct {
	re   *regexp.Regexp
	read func(m []string) wordedSky
}{
	{regexp.MustCompile(`^(.+) turns copper-red for an hour (?:around midnight|in the evening|before dawn);`), func(m []string) wordedSky {
		return wordedSky{sky: SkyEventPayload{Type: MoonNightBlood}, moon: m[1]}
	}},
	{regexp.MustCompile(`^A dark bite creeps across (.+) and withdraws over three hours\.`), func(m []string) wordedSky {
		return wordedSky{sky: SkyEventPayload{Type: MoonNightEclipse}, moon: m[1]}
	}},
	{regexp.MustCompile(`^(.+) covers the sun for (\w+) minutes; birds fall quiet`), func(m []string) wordedSky {
		mins := skyWordNumbers[m[2]]
		if mins == 0 {
			mins = 4
		}
		return wordedSky{sky: SkyEventPayload{Type: SkyEclipseSolar, Subtype: "total", DurationMinutes: &mins}, moon: m[1]}
	}},
	{regexp.MustCompile(`^(.+) slides across the sun but is too small to cover it:`), func(m []string) wordedSky {
		mins := 4
		return wordedSky{sky: SkyEventPayload{Type: SkyEclipseSolar, Subtype: "annular", DurationMinutes: &mins}, moon: m[1]}
	}},
	{regexp.MustCompile(`^(.+) covers (most|a bite) of the sun; the light turns thin`), func(m []string) wordedSky {
		mins, mag := 120, 0.7
		if m[2] == "a bite" {
			mag = 0.45
		}
		return wordedSky{sky: SkyEventPayload{Type: SkyEclipseSolar, Subtype: "partial", Magnitude: &mag, DurationMinutes: &mins}, moon: m[1]}
	}},
	{regexp.MustCompile(`^Every moon is full tonight\. There is no real darkness at all`), func([]string) wordedSky {
		return wordedSky{sky: SkyEventPayload{Type: MoonNightConjunction}, allMoons: true}
	}},
	{regexp.MustCompile(`^Both moons are full tonight; the night is nearly as bright as dusk`), func([]string) wordedSky {
		return wordedSky{sky: SkyEventPayload{Type: MoonNightConjunction}, moonsInName: true}
	}},
	{regexp.MustCompile(`^(.+) rises full, huge and orange at dusk, and the harvest goes on`), func(m []string) wordedSky {
		return wordedSky{sky: SkyEventPayload{Type: MoonNightHarvest}, moon: m[1]}
	}},
	{regexp.MustCompile(`^The full (.+) after the harvest moon: light enough to track by`), func(m []string) wordedSky {
		return wordedSky{sky: SkyEventPayload{Type: SkyHuntersMoon}, moon: m[1]}
	}},
	{regexp.MustCompile(`^(.+) is full for the second time in .+\. The almanac-sellers are delighted\.`), func(m []string) wordedSky {
		return wordedSky{sky: SkyEventPayload{Type: SkyBlueMoon}, moon: m[1]}
	}},
	{regexp.MustCompile(`^Every moon is new at once: the darkest night of the season\.`), func([]string) wordedSky {
		return wordedSky{sky: SkyEventPayload{Type: SkyDarkNight}}
	}},
	{regexp.MustCompile(`^(?:The year's best meteor shower: up to (\d+) an hour after midnight|A thin meteor shower, (\d+) or so an hour at best), streaming from ` + skyWordsDir + `\.`), func(m []string) wordedSky {
		return meteors(SkyMeteorShower, m[1]+m[2], m[3], m[4])
	}},
	{regexp.MustCompile(`^Hundreds of shooting stars an hour from ` + skyWordsDir + `, so many the sky seems to be falling\.`), func(m []string) wordedSky {
		return meteors(SkyMeteorStorm, "700", m[1], m[2])
	}},
	{regexp.MustCompile(`^Shooting stars out of ` + skyWordsDir + ` for one night only;`), func(m []string) wordedSky {
		return meteors(SkyMeteorShower, "35", m[1], m[2])
	}},
	{regexp.MustCompile(`^(?:The great comet is back, last seen in -?\d+\. )?A comet low in the (west after sunset|east before dawn), brightest around ([^.]+)\.`), func(m []string) wordedSky {
		strong, tail, dir := 0.6, 33.0, "E"
		if strings.Contains(m[2], "its tail stretches halfway up the sky") {
			strong, tail = 0.95, 52
		}
		if strings.HasPrefix(m[1], "west") {
			dir = "W"
		}
		return wordedSky{sky: SkyEventPayload{Type: SkyComet, Direction: &SkyDirection{Compass: dir, Altitude: "low"}, Intensity: &strong, TailDegrees: &tail}}
	}},
	{regexp.MustCompile(`^(?:Violet and green light ripples overhead|Sheets of violet light hang from the zenith|The sky shimmers violet from rim to rim)\b`), func([]string) wordedSky {
		return northernLights(SkyArcaneAurora, 0.7, "high", "#d8b4ff", "#bff2cf")
	}},
	{regexp.MustCompile(`^(?:A red glow low on the northern horizon|A dull red light along the north|A faint crimson arch over the northern hills)\b`), func([]string) wordedSky {
		return northernLights(SkyAurora, 0.5, "low", "#bff2cf", "#ff9d8a")
	}},
	{regexp.MustCompile(`^(?:Curtains of green and red fill half the sky|Red and green light pours down from overhead|The whole northern sky burns green and crimson|Light crowns the sky overhead and spills|Sheets of crimson and green race from one horizon)\b`), func([]string) wordedSky {
		return northernLights(SkyAurora, 0.9, "high", "#bff2cf", "#ff9d8a")
	}},
	{regexp.MustCompile(`^(?:Green light moves along the northern sky from dusk|Pale green curtains fold and unfold over the northern|A green arch stands over the north and slowly|Faint green bands drift across the north all night|A green glow rises behind the northern ridges|Rays of green light flicker up from the northern)\b`), func([]string) wordedSky {
		return northernLights(SkyAurora, 0.6, "low", "#bff2cf")
	}},
	{regexp.MustCompile(`^(?:A (green|white-gold|blue-white) fireball streaks|A meteor bright as the moon slides|A ball of (green|white-gold|blue-white) fire tears|For a heartbeat .+ is lit like day as a fireball passes)\b`), func(m []string) wordedSky {
		return fireball(SkyShootingStar, m[1]+m[2])
	}},
	{regexp.MustCompile(`^(?:A fireball splits the sky over .+ and comes down beyond the ridge|A (green|white-gold|blue-white) fireball comes down in a barley field|Something falls into the mere by .+ with a hiss|A falling star smashes through a barn roof at|Something comes down in the woods near .+ with a sound like a door)\b`), func(m []string) wordedSky {
		return fireball(SkyStarFall, m[1])
	}},
}

func meteors(kind, rate, height, compass string) wordedSky {
	n, _ := strconv.Atoi(rate)
	n = min(max(n, 1), 2000)
	strong := min(float64(n)/120, 1)
	return wordedSky{sky: SkyEventPayload{Type: kind, RatePerHour: &n, Intensity: &strong, Direction: wordedDirection(height, compass)}}
}

func northernLights(kind string, strong float64, altitude string, colors ...string) wordedSky {
	return wordedSky{sky: SkyEventPayload{Type: kind, Intensity: &strong, Colors: colors, Direction: &SkyDirection{Compass: "N", Altitude: altitude}}}
}

func fireball(kind, color string) wordedSky {
	strong := 0.8
	c := skyWordColors[color]
	if c == "" {
		c = skyWordColors["white-gold"]
	}
	return wordedSky{sky: SkyEventPayload{Type: kind, Color: c, Intensity: &strong}}
}

func wordedDirection(height, compass string) *SkyDirection {
	d := &SkyDirection{Compass: skyWordCompass[compass], Altitude: "mid"}
	switch strings.TrimSpace(height) {
	case "high in":
		d.Altitude = "high"
	case "low in":
		d.Altitude = "low"
	}
	return d
}

// fireballSky finds which way a fireball was seen: "low across the western sky".
var fireballSky = regexp.MustCompile(`\b(low )?(?:across|down|in) the (north-eastern|north-western|south-eastern|south-western|northern|southern|eastern|western) sky\b`)

// skyFromWords reads a generated event's description, or returns nil when it
// is not one of the generator's sentences.
func skyFromWords(text string) *wordedSky {
	text = strings.ReplaceAll(text, "’", "'")
	for _, s := range skySentences {
		m := s.re.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		w := s.read(m)
		if w.sky.Type == SkyShootingStar {
			if d := fireballSky.FindStringSubmatch(text); d != nil {
				w.sky.Direction = wordedDirection(d[1]+"in", strings.TrimSuffix(d[2], "ern"))
			}
		}
		return &w
	}
	return nil
}

var (
	skyHTMLTag  = regexp.MustCompile(`<[^>]*>`)
	skyHTMLGaps = regexp.MustCompile(`\s+`)
)

// eventPlainText is an event's description as plain text, from whichever
// column holds it.
func eventPlainText(plain, rich *string) string {
	s := ""
	if rich != nil && strings.TrimSpace(*rich) != "" {
		s = html.UnescapeString(skyHTMLTag.ReplaceAllString(*rich, " "))
	} else if plain != nil {
		s = *plain
	}
	return strings.TrimSpace(skyHTMLGaps.ReplaceAllString(s, " "))
}

// NewGeneratedSkyStore returns the MariaDB-backed GeneratedSkyStore.
func NewGeneratedSkyStore(db *sql.DB, moons interface {
	GetMoons(ctx context.Context, calendarID string) ([]Moon, error)
}) GeneratedSkyStore {
	return &generatedSkyStore{db: db, moons: moons}
}

type generatedSkyStore struct {
	db    *sql.DB
	moons interface {
		GetMoons(ctx context.Context, calendarID string) ([]Moon, error)
	}
}

func (s *generatedSkyStore) EachPlainEvent(ctx context.Context, fn func(PlainSkyEvent)) error {
	rows, err := s.db.QueryContext(ctx, `SELECT id, calendar_id, name, description, description_html, payload
		 FROM calendar_events
		 WHERE (description IS NOT NULL OR description_html IS NOT NULL)
		   AND (payload IS NULL OR JSON_VALUE(payload, '$.type') = 'generated')`)
	if err != nil {
		return apperror.NewInternal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var e PlainSkyEvent
		var plain, rich *string
		if err := rows.Scan(&e.ID, &e.CalendarID, &e.Name, &plain, &rich, &e.Payload); err != nil {
			return apperror.NewInternal(err)
		}
		e.Description = eventPlainText(plain, rich)
		fn(e)
	}
	if err := rows.Err(); err != nil {
		return apperror.NewInternal(err)
	}
	return nil
}

func (s *generatedSkyStore) GetMoons(ctx context.Context, calendarID string) ([]Moon, error) {
	return s.moons.GetMoons(ctx, calendarID)
}

func (s *generatedSkyStore) SetPayload(ctx context.Context, eventID string, was *string, payload string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE calendar_events SET payload = ? WHERE id = ? AND payload <=> ?`, payload, eventID, was)
	if err != nil {
		return false, apperror.NewInternal(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, apperror.NewInternal(err)
	}
	return n > 0, nil
}
