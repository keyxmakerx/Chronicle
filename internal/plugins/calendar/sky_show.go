package calendar

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// "Show it now": for a while the Director gives everyone another sky. It
// lives only in memory and touches nothing saved: not the weather, not the
// date, not an event. It ends at its time, when someone on the Director's
// side stops it, or soon after the page that started it goes away.
const (
	maxSkyShowMinutes = 120
	// skyShowLease is how long a show outlives the last word from the page
	// that started it. A browser wakes a page in a background tab only about
	// once a minute, so it is well over that.
	skyShowLease = 150 * time.Second
)

// SkyNow is the sky everyone sees while a show runs, in place of the day's own.
type SkyNow struct {
	// Label is the sky's name, for the words beside it.
	Label string `json:"label"`
	// Weather is the weather shown, nil with an Event.
	Weather *SkyNowWeather `json:"weather,omitempty"`
	// Event is the special sky shown (one of SkyEventTypes), and Moons the
	// moons it is about.
	Event string `json:"event,omitempty"`
	Moons []int  `json:"moons,omitempty"`
	// Hour and Minute are the time of day shown; nil is the world's own.
	Hour   *int      `json:"hour,omitempty"`
	Minute int       `json:"minute,omitempty"`
	EndsAt time.Time `json:"ends_at"`
}

// SkyNowWeather is a weather as the sky draws it; the same names as a day's
// reading.
type SkyNowWeather struct {
	PresetID    string       `json:"preset_id"`
	PresetLabel string       `json:"preset_label"`
	Look        *WeatherLook `json:"look,omitempty"`
}

// SkyShowInput is the sky the Director asks for.
type SkyShowInput struct {
	Weather string `json:"weather"`
	Event   string `json:"event"`
	Moons   []int  `json:"moons"`
	Hour    *int   `json:"hour"`
	Minute  int    `json:"minute"`
	Minutes int    `json:"minutes"`
}

// SkyShowChoice is one sky the Director can pick.
type SkyShowChoice struct {
	ID    string       `json:"id"`
	Label string       `json:"label"`
	Look  *WeatherLook `json:"look,omitempty"`
}

// SkyShowChoices is everything "Show it now" can show on one calendar.
type SkyShowChoices struct {
	Own     []SkyShowChoice `json:"own"`
	Weather []SkyShowChoice `json:"weather"`
	Special []SkyShowChoice `json:"special"`
}

// skyShowLabels names the special skies that can be shown, in order of the
// list. An owner's own shape is left out: it has no look without its event.
var skyShowLabels = []SkyShowChoice{
	{ID: MoonNightBlood, Label: "Blood moon"},
	{ID: MoonNightEclipse, Label: "Moon eclipse"},
	{ID: SkyEclipseSolar, Label: "Sun eclipse"},
	{ID: MoonNightHarvest, Label: "Harvest moon"},
	{ID: SkyHuntersMoon, Label: "Hunter's moon"},
	{ID: SkyBlueMoon, Label: "Blue moon"},
	{ID: MoonNightMagic, Label: "Magic night"},
	{ID: MoonNightConjunction, Label: "Moons meet"},
	{ID: SkyComet, Label: "Comet"},
	{ID: SkyMeteorShower, Label: "Shooting stars"},
	{ID: SkyMeteorStorm, Label: "Meteor storm"},
	{ID: SkyStarFall, Label: "Falling star"},
	{ID: SkyAurora, Label: "Northern lights"},
	{ID: SkyArcaneAurora, Label: "Arcane lights"},
	{ID: SkyDarkNight, Label: "Dark night"},
}

// skyMoonsNeeded is how many moons a special sky needs to be about.
func skyMoonsNeeded(event string) int {
	switch event {
	case MoonNightConjunction:
		return 2
	case MoonNightBlood, MoonNightEclipse, SkyEclipseSolar, MoonNightHarvest, SkyHuntersMoon, SkyBlueMoon, MoonNightMagic:
		return 1
	}
	return 0
}

type skyShow struct {
	id, campaignID string
	now            SkyNow
	lease          time.Time
	timer          *time.Timer
}

// skyShows holds the one show each calendar may have. Chronicle runs as one
// process, and a restart ending a show is harmless, so memory is enough.
type skyShows struct {
	mu    sync.Mutex
	on    map[string]*skyShow
	clock func() time.Time
}

func newSkyShows() *skyShows { return &skyShows{on: map[string]*skyShow{}, clock: time.Now} }

// over reports whether the show has run its time or lost its page.
func (sh *skyShow) over(t time.Time) bool { return !t.Before(sh.now.EndsAt) || !t.Before(sh.lease) }

// next is when over can first be true.
func (sh *skyShow) next(t time.Time) time.Duration {
	end := sh.now.EndsAt
	if sh.lease.Before(end) {
		end = sh.lease
	}
	return end.Sub(t)
}

func (m *skyShows) get(calendarID string) *SkyNow {
	m.mu.Lock()
	defer m.mu.Unlock()
	sh := m.on[calendarID]
	if sh == nil || sh.over(m.clock()) {
		return nil
	}
	now := sh.now
	return &now
}

// start puts a show on, in place of any other; ended runs when it is over on
// its own.
func (m *skyShows) start(calendarID, campaignID string, now SkyNow, ended func()) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if was := m.on[calendarID]; was != nil {
		was.timer.Stop()
	}
	t := m.clock()
	sh := &skyShow{id: generateID(), campaignID: campaignID, now: now, lease: t.Add(skyShowLease)}
	m.on[calendarID] = sh
	sh.timer = time.AfterFunc(sh.next(t), func() {
		if m.expire(calendarID, sh) {
			ended()
		}
	})
	return sh.id
}

// expire takes sh off when it is over, or waits for the time it has left.
func (m *skyShows) expire(calendarID string, sh *skyShow) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.on[calendarID] != sh {
		return false
	}
	if t := m.clock(); !sh.over(t) {
		sh.timer.Reset(sh.next(t))
		return false
	}
	delete(m.on, calendarID)
	return true
}

// keep is the page that started the show saying it is still open.
func (m *skyShows) keep(calendarID, id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	sh, t := m.on[calendarID], m.clock()
	if sh == nil || sh.id != id || sh.over(t) {
		return false
	}
	sh.lease = t.Add(skyShowLease)
	return true
}

// stop takes the calendar's show off. With an id only that show: a page that
// closes late must not end the one that took its place.
func (m *skyShows) stop(calendarID, id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	sh := m.on[calendarID]
	if sh == nil || (id != "" && sh.id != id) {
		return false
	}
	sh.timer.Stop()
	delete(m.on, calendarID)
	return true
}

// SkyShowChoices lists the skies the Director can show on a calendar.
func (s *calendarService) SkyShowChoices(ctx context.Context, calendarID, campaignID string) (*SkyShowChoices, error) {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return nil, err
	}
	out := &SkyShowChoices{Own: []SkyShowChoice{}, Special: skyShowLabels}
	if s.weatherRepo != nil {
		got, err := s.weatherRepo.GetSettings(ctx, cal.ID)
		if err != nil {
			return nil, apperror.NewInternal(err)
		}
		if got != nil {
			for _, k := range keepValidWeatherKinds(got.Kinds) {
				out.Own = append(out.Own, SkyShowChoice{ID: k.ID, Label: k.Name, Look: k.skyLook()})
			}
		}
	}
	for _, p := range weatherPresets {
		out.Weather = append(out.Weather, SkyShowChoice{ID: p.ID, Label: p.Label})
	}
	sort.Slice(out.Weather, func(i, j int) bool { return out.Weather[i].Label < out.Weather[j].Label })
	return out, nil
}

// StartSkyShow gives everyone watching the calendar's sky the asked one for a
// while, and returns the show's id for the page to keep it going with.
func (s *calendarService) StartSkyShow(ctx context.Context, calendarID, campaignID string, in SkyShowInput) (string, *SkyNow, error) {
	cal, err := s.calendarInCampaign(ctx, calendarID, campaignID)
	if err != nil {
		return "", nil, err
	}
	if in.Minutes < 1 || in.Minutes > maxSkyShowMinutes {
		return "", nil, apperror.NewBadRequest("a sky can be shown for 1 to 120 minutes")
	}
	if in.Hour != nil && (*in.Hour < 0 || *in.Hour >= cal.HoursPerDay || in.Minute < 0 || in.Minute >= cal.MinutesPerHour) {
		return "", nil, apperror.NewBadRequest("that is not a time of this calendar's day")
	}
	now := SkyNow{Hour: in.Hour, EndsAt: s.skyShows.clock().Add(time.Duration(in.Minutes) * time.Minute).UTC()}
	if in.Hour != nil {
		now.Minute = in.Minute
	}
	switch {
	case (in.Weather == "") == (in.Event == ""):
		return "", nil, apperror.NewBadRequest("choose one weather or one special sky")
	case in.Event != "":
		if err := s.showEvent(ctx, cal, in, &now); err != nil {
			return "", nil, err
		}
	default:
		label, ok := weatherPresetLabel(in.Weather)
		w := &SkyNowWeather{PresetID: in.Weather, PresetLabel: label}
		if !ok {
			own, err := s.SkyShowChoices(ctx, calendarID, campaignID)
			if err != nil {
				return "", nil, err
			}
			for _, k := range own.Own {
				if k.ID == in.Weather {
					w.PresetLabel, w.Look, ok = k.Label, k.Look, true
				}
			}
		}
		if !ok {
			return "", nil, apperror.NewBadRequest("choose one of the listed weathers")
		}
		now.Weather, now.Label = w, w.PresetLabel
	}
	id := s.skyShows.start(cal.ID, campaignID, now, func() { s.publish(PubSkyShown, campaignID, cal.ID, nil) })
	s.publish(PubSkyShown, campaignID, cal.ID, nil)
	return id, &now, nil
}

// showEvent fills in a special sky. Its moons must be ones every viewer has:
// a hidden moon would leave the players' sky empty and tell them it exists.
func (s *calendarService) showEvent(ctx context.Context, cal *Calendar, in SkyShowInput, now *SkyNow) error {
	for _, c := range skyShowLabels {
		if c.ID == in.Event {
			now.Event, now.Label = c.ID, c.Label
		}
	}
	if now.Event == "" {
		return apperror.NewBadRequest("choose one of the listed skies")
	}
	need := skyMoonsNeeded(now.Event)
	if need == 0 {
		return nil
	}
	moons, err := s.calRepo.GetMoons(ctx, cal.ID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	seen := map[int]bool{}
	for _, id := range in.Moons {
		for i := range moons {
			if moons[i].ID == id && !moons[i].HiddenFromPlayers && !seen[id] {
				seen[id] = true
				now.Moons = append(now.Moons, id)
			}
		}
	}
	if len(now.Moons) < need {
		return apperror.NewBadRequest("that sky needs a moon your players can see")
	}
	return nil
}

// KeepSkyShow tells the show its page is still open; not found once it is over.
func (s *calendarService) KeepSkyShow(ctx context.Context, calendarID, campaignID, id string) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	if !s.skyShows.keep(calendarID, id) {
		return apperror.NewNotFound("that sky is no longer showing")
	}
	return nil
}

// StopSkyShow gives everyone the day's own sky back. id limits it to one show;
// empty stops whatever is showing.
func (s *calendarService) StopSkyShow(ctx context.Context, calendarID, campaignID, id string) error {
	if _, err := s.calendarInCampaign(ctx, calendarID, campaignID); err != nil {
		return err
	}
	if s.skyShows.stop(calendarID, id) {
		s.publish(PubSkyShown, campaignID, calendarID, nil)
	}
	return nil
}
