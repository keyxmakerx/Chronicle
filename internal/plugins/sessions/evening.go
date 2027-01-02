package sessions

import (
	"context"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// The evening is a game night as the Director ends it: what happened, in
// order, with a question on anything Chronicle doesn't know the end of. It is
// the Director team's alone. Ending a night marks it played; the answers are
// kept with the fight or test they are about, and what was left out is kept
// for whoever writes the recap.

// What a moment of the evening is.
const (
	MomentFight = "fight"
	MomentTest  = "test"
	MomentLines = "lines"
)

const (
	// eveningSpan is how much of the clock one night may hold.
	eveningSpan = 24 * time.Hour
	// maxEveningMoments bounds the evening, and so what may be left out.
	maxEveningMoments = 200
	// NotPlayed is the end every test on the evening offers.
	NotPlayed = "Not played"
	// MaxForNextTime and MaxWhere are the longest line for next time and
	// place the party stopped, in characters. Foundry's night picture shows
	// both and has the same limits.
	MaxForNextTime = 240
	MaxWhere       = 100
)

// EveningMoment is one thing that happened on the night.
type EveningMoment struct {
	// Key names the moment within its night, as "kind:id".
	Key  string     `json:"key"`
	Kind string     `json:"kind"`
	Name string     `json:"name"`
	At   time.Time  `json:"at"`
	To   *time.Time `json:"to,omitempty"`
	// Choices are the ends the Director may pick; none for a moment with
	// nothing to ask. Answer is the one picked, "" while it is open.
	Choices []string `json:"choices,omitempty"`
	Answer  string   `json:"answer,omitempty"`
	// Count is how many things a moment stands for, for players' lines.
	Count int `json:"count,omitempty"`
	// LeftOut keeps the moment out of the recap's draft.
	LeftOut bool `json:"leftOut,omitempty"`
}

// open reports whether the moment still has a question.
func (m EveningMoment) open() bool { return len(m.Choices) > 0 && m.Answer == "" }

// Evening is one night, for the Director.
type Evening struct {
	SessionID string          `json:"sessionId"`
	Date      string          `json:"date"`
	Name      string          `json:"name"`
	EndedAt   *time.Time      `json:"endedAt,omitempty"`
	Moments   []EveningMoment `json:"moments"`
	// Open is how many moments still have a question.
	Open int `json:"open"`
	// Rolls is how many dice rolls the log holds for the night.
	Rolls int `json:"rolls"`
	// Number is which of the campaign's nights this is, counted by date.
	Number int `json:"number"`
	// Where is where the party stopped, and ForNextTime the Director's line
	// for next time.
	Where       string `json:"where"`
	ForNextTime string `json:"forNextTime"`
}

// EveningSource reads the night out of the apps that keep it. Implemented in
// internal/app, so this plugin imports none of them.
type EveningSource interface {
	// Moments lists what happened from from up to to, in any order, and how
	// many rolls were made. Fights and tests are left to the source; this
	// plugin adds its own.
	Moments(ctx context.Context, campaignID string, v permissions.Viewer, from, to time.Time) (moments []EveningMoment, rolls int, err error)
	// Answer keeps how one of its moments ended; "" takes the answer back.
	Answer(ctx context.Context, campaignID string, v permissions.Viewer, key, answer string) error
}

// recapLines are sentences for the recap from what the Director kept: each
// fight and test with the end it was given, then where the party stopped.
// Players' lines stand in the margin themselves. The line for next time is the
// Director's own, and a test that was not played never happened.
func (e *Evening) recapLines() []string {
	var out []string
	for _, m := range e.Moments {
		if m.LeftOut || m.Kind == MomentLines || m.Answer == NotPlayed || strings.TrimSpace(m.Name) == "" {
			continue
		}
		line := sentence(m.Name)
		if m.Answer != "" {
			line += " " + sentence(m.Answer)
		}
		out = append(out, line)
	}
	if e.Where != "" {
		where := e.Where
		if rest, ok := strings.CutPrefix(where, "The "); ok {
			where = "the " + rest
		}
		out = append(out, sentence("The party stopped at "+where))
	}
	return out
}

// sentence ends words with a full stop unless they end themselves.
func sentence(words string) string {
	words = strings.TrimSpace(words)
	if strings.HasSuffix(words, ".") || strings.HasSuffix(words, "!") || strings.HasSuffix(words, "?") || strings.HasSuffix(words, "…") {
		return words
	}
	return words + "."
}

// eveningNotes is what the night's own row keeps.
type eveningNotes struct {
	// LeftOut are the keys of the moments kept out of the recap.
	LeftOut []string `json:"leftOut,omitempty"`
	// NotPlayed are the tests the Director says never happened. The test
	// itself has no such result to keep.
	NotPlayed   []string `json:"notPlayed,omitempty"`
	Where       string   `json:"where,omitempty"`
	ForNextTime string   `json:"forNextTime,omitempty"`
}

// EveningInput is a partial change: an absent field is kept.
type EveningInput struct {
	LeftOut     patch.Field[[]string] `json:"leftOut"`
	Where       patch.Field[string]   `json:"where"`
	ForNextTime patch.Field[string]   `json:"forNextTime"`
}

// EveningService reads and ends a night.
type EveningService struct {
	nights NightEntryService
	svc    SessionService
	lines  NightLineRepository
	repo   EveningRepository
	source EveningSource
	now    func() time.Time
}

// NewEveningService builds the service. nights finds which night is tonight.
func NewEveningService(nights NightEntryService, svc SessionService, lines NightLineRepository, repo EveningRepository, source EveningSource) *EveningService {
	return &EveningService{nights: nights, svc: svc, lines: lines, repo: repo, source: source, now: time.Now}
}

var errEveningDirector = apperror.NewForbidden("only the Director and co-Directors can end a game night")

func isDirector(v permissions.Viewer) bool { return v.Role() >= permissions.RoleOwner }

// Tonight is the night under way, or the next one today, and nil when there
// is none.
func (s *EveningService) Tonight(ctx context.Context, campaignID string, v permissions.Viewer) (*Evening, error) {
	if !isDirector(v) {
		return nil, errEveningDirector
	}
	n, err := s.nights.TonightLog(ctx, campaignID, v, s.now())
	if err != nil || n == nil {
		return nil, err
	}
	sess, err := s.svc.GetSession(ctx, n.SessionID)
	if err != nil {
		return nil, err
	}
	return s.Read(ctx, sess, n.Date, v)
}

// eveningWindow is the span of the clock one night is read over: from noon
// where the table plays, or two hours before a start earlier than that.
func eveningWindow(sess *Session, date string) (from, to time.Time, ok bool) {
	day, ok := nightStart(date, "12:00", strPtrVal(sess.ScheduledTZ))
	if !ok {
		return from, to, false
	}
	from = day
	if hhmm := strPtrVal(sess.ScheduledTime); hhmm != "" {
		if start, ok := nightStart(date, hhmm, strPtrVal(sess.ScheduledTZ)); ok && start.Add(-offerBefore).Before(from) {
			from = start.Add(-offerBefore)
		}
	}
	return from.UTC(), from.Add(eveningSpan).UTC(), true
}

// Read is one night of sess. The caller has checked sess is the campaign's.
func (s *EveningService) Read(ctx context.Context, sess *Session, date string, v permissions.Viewer) (*Evening, error) {
	if !isDirector(v) {
		return nil, errEveningDirector
	}
	if !slices.Contains(occurrenceDates(*sess, date, date), date) {
		return nil, refusedNight(sess, date)
	}
	from, to, ok := eveningWindow(sess, date)
	if !ok {
		return nil, apperror.NewBadRequest(notANightMessage)
	}
	row, err := s.repo.Get(ctx, sess.ID, date)
	if err != nil {
		return nil, err
	}
	moments, rolls, err := s.source.Moments(ctx, sess.CampaignID, v, from, to)
	if err != nil {
		return nil, err
	}
	if m, err := s.partyLines(ctx, sess.ID, date); err != nil {
		return nil, err
	} else if m != nil {
		moments = append(moments, *m)
	}
	sort.SliceStable(moments, func(i, j int) bool { return moments[i].At.Before(moments[j].At) })
	if len(moments) > maxEveningMoments {
		moments = moments[:maxEveningMoments]
	}
	ev := &Evening{SessionID: sess.ID, Date: date, Name: sess.Name, EndedAt: row.EndedAt, Moments: moments,
		Rolls: rolls, Where: row.Notes.Where, ForNextTime: row.Notes.ForNextTime}
	if ev.Number, err = s.numberOf(ctx, sess, date); err != nil {
		return nil, err
	}
	if ev.Moments == nil {
		ev.Moments = []EveningMoment{}
	}
	for i := range ev.Moments {
		m := &ev.Moments[i]
		m.LeftOut = slices.Contains(row.Notes.LeftOut, m.Key)
		if m.Kind == MomentTest {
			m.Choices = append(slices.Clone(m.Choices), NotPlayed)
			if m.Answer == "" && slices.Contains(row.Notes.NotPlayed, m.Key) {
				m.Answer = NotPlayed
			}
		}
		if m.open() {
			ev.Open++
		}
	}
	return ev, nil
}

// numberOf counts the campaign's nights up to this one, a series' dates each
// as their own and a cancelled night not at all.
func (s *EveningService) numberOf(ctx context.Context, sess *Session, date string) (int, error) {
	list, err := s.svc.ListSessions(ctx, sess.CampaignID)
	if err != nil {
		return 0, err
	}
	n := 1
	for _, o := range list {
		if o.Status == StatusCancelled {
			continue
		}
		for _, d := range occurrenceDates(o, "0000-01-01", date) {
			if d < date || (o.ID != sess.ID && o.Name < sess.Name) {
				n++
			}
		}
	}
	return n, nil
}

// partyLines is the night's shared lines as one moment, at the first of them,
// or nil. A line marked Just me is its writer's, so it is not even counted.
func (s *EveningService) partyLines(ctx context.Context, sessionID, date string) (*EveningMoment, error) {
	rows, err := s.lines.ListLines(ctx, sessionID, date)
	if err != nil {
		return nil, err
	}
	var m *EveningMoment
	for _, r := range rows {
		if r.Audience != AudienceParty {
			continue
		}
		if m == nil {
			m = &EveningMoment{Key: MomentLines + ":" + date, Kind: MomentLines, At: r.CreatedAt}
		}
		m.Count++
	}
	return m, nil
}

// Answer keeps how one of the night's moments ended. Only a moment of this
// night, and only one of the ends it offers.
func (s *EveningService) Answer(ctx context.Context, sess *Session, date string, v permissions.Viewer, key, answer string) (*Evening, error) {
	ev, err := s.Read(ctx, sess, date, v)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(ev.Moments, func(m EveningMoment) bool { return m.Key == key })
	if i < 0 {
		return nil, apperror.NewNotFound("that moment is no longer part of this game night")
	}
	if answer != "" && !slices.Contains(ev.Moments[i].Choices, answer) {
		return nil, apperror.NewBadRequest("that is not one of the ways it can end")
	}
	was := ev.Moments[i].Answer
	if answer == was {
		return ev, nil
	}
	notPlayed := func(on bool) error {
		return s.repo.Change(ctx, sess.ID, date, func(r *EveningRow) {
			r.Notes.NotPlayed = slices.DeleteFunc(r.Notes.NotPlayed, func(k string) bool { return k == key })
			if on {
				r.Notes.NotPlayed = append(r.Notes.NotPlayed, key)
			}
		})
	}
	if was == NotPlayed {
		if err := notPlayed(false); err != nil {
			return nil, err
		}
	}
	kept := answer
	if answer == NotPlayed {
		kept = ""
		if err := notPlayed(true); err != nil {
			return nil, err
		}
	}
	if was != NotPlayed || kept != "" {
		if err := s.source.Answer(ctx, sess.CampaignID, v, key, kept); err != nil {
			return nil, err
		}
	}
	return s.Read(ctx, sess, date, v)
}

// Save keeps what is left out and the line for next time.
func (s *EveningService) Save(ctx context.Context, sess *Session, date string, v permissions.Viewer, in EveningInput) (*Evening, error) {
	if _, err := s.Read(ctx, sess, date, v); err != nil {
		return nil, err
	}
	apply, err := in.change()
	if err != nil {
		return nil, err
	}
	if err := s.repo.Change(ctx, sess.ID, date, func(r *EveningRow) { apply(&r.Notes) }); err != nil {
		return nil, err
	}
	return s.Read(ctx, sess, date, v)
}

// change checks the input and returns what it does to the stored notes.
func (in EveningInput) change() (func(*eveningNotes), error) {
	left, _ := in.LeftOut.Get()
	if len(left) > maxEveningMoments {
		return nil, apperror.NewBadRequest("too many moments left out")
	}
	for _, k := range left {
		if len(k) > 80 {
			return nil, apperror.NewBadRequest("unknown moment")
		}
	}
	oneLine := func(f patch.Field[string], most int, what string) (string, error) {
		v, _ := f.Get()
		v = strings.Join(strings.Fields(v), " ")
		if !utf8.ValidString(v) || utf8.RuneCountInString(v) > most {
			return "", apperror.NewBadRequest(what + " is too long")
		}
		return v, nil
	}
	next, err := oneLine(in.ForNextTime, MaxForNextTime, "the line for next time")
	if err != nil {
		return nil, err
	}
	where, err := oneLine(in.Where, MaxWhere, "where the party is")
	if err != nil {
		return nil, err
	}
	return func(n *eveningNotes) {
		if in.LeftOut.Present() {
			n.LeftOut = left
		}
		if in.Where.Present() {
			n.Where = where
		}
		if in.ForNextTime.Present() {
			n.ForNextTime = next
		}
	}, nil
}

// EveningEnded is what ending a night did.
type EveningEnded struct {
	Evening *Evening `json:"evening"`
	// Already is true when the night had been ended before this press.
	Already bool `json:"already"`
	// Next is the series' next night, when ending this one made it. Its
	// members are told by the caller, which knows the campaign.
	Next *Session `json:"-"`
}

// End ends the night: it is marked played, once. Foundry and Chronicle both
// offer the button, so a second press, even at the same moment, changes
// nothing and says so. A later date of a series whose own row is still on an
// earlier one has no status of its own to change; only its evening is ended.
func (s *EveningService) End(ctx context.Context, sess *Session, date string, v permissions.Viewer) (*EveningEnded, error) {
	if _, err := s.Read(ctx, sess, date, v); err != nil {
		return nil, err
	}
	if notYetPlayed(&Session{ScheduledDate: &date, ScheduledTZ: sess.ScheduledTZ}, s.now()) {
		return nil, apperror.NewConflict(nightStillAheadMessage)
	}
	if !nightIsOn(sess) {
		return nil, apperror.NewConflict("this game night was called off")
	}
	out := &EveningEnded{}
	if sess.Status == StatusPlanned && strPtrVal(sess.ScheduledDate) == date {
		// The session's own update reads the row again under its lock, so of
		// two presses at once only one makes the series' next night.
		next, _, err := s.svc.MoveSession(ctx, sess.ID, UpdateSessionInput{Status: patch.Of(StatusCompleted)})
		if err != nil {
			return nil, err
		}
		out.Next = next
	}
	now := s.now().UTC()
	if err := s.repo.Change(ctx, sess.ID, date, func(r *EveningRow) {
		if out.Already = r.EndedAt != nil; !out.Already {
			r.EndedAt = &now
		}
	}); err != nil {
		return nil, err
	}
	fresh, err := s.svc.GetSession(ctx, sess.ID)
	if err != nil {
		slog.Warn("sessions: reading the night just ended", slog.String("session_id", sess.ID), slog.Any("error", err))
		fresh = sess
	}
	out.Evening, err = s.Read(ctx, fresh, date, v)
	return out, err
}

// KeepPlaying opens an ended evening again. The night stays marked played:
// setting it back to planned would put it on the calendar twice, beside the
// next night its series has already made.
func (s *EveningService) KeepPlaying(ctx context.Context, sess *Session, date string, v permissions.Viewer) (*Evening, error) {
	if _, err := s.Read(ctx, sess, date, v); err != nil {
		return nil, err
	}
	if err := s.repo.Change(ctx, sess.ID, date, func(r *EveningRow) { r.EndedAt = nil }); err != nil {
		return nil, err
	}
	return s.Read(ctx, sess, date, v)
}
