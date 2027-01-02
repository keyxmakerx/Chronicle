package worldturn

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// Service owns every rule about the world turn. Everything but NewsForPlayers,
// TimePassed and the archive refuses anyone who is not a Director, so a
// mis-wired route cannot widen access.
type Service interface {
	// Screen is the DM Screen's card. ok is false when the add-on is off.
	Screen(ctx context.Context, campaignID string, v Viewer) (view *ScreenView, ok bool, err error)
	// TimePassed offers a turn. It does nothing when the add-on is off, no
	// faction acts, a turn already waits, or a played night falls on a day
	// that already had its turn.
	TimePassed(ctx context.Context, campaignID, cause string) error

	SaveStep(ctx context.Context, campaignID string, v Viewer, in StepInput) error
	// Keep carries the waiting turn out. missed names the factions whose clock
	// could not be ticked; the rest stands.
	Keep(ctx context.Context, campaignID string, v Viewer, turnID int64, steps []StepInput) (missed []string, err error)
	Drop(ctx context.Context, campaignID string, v Viewer, turnID int64) error
	// Undo takes the last kept turn back: clocks, moves and news. The turn
	// then waits again.
	Undo(ctx context.Context, campaignID string, v Viewer, turnID int64) (missed []string, err error)

	FindPages(ctx context.Context, campaignID, query string, v Viewer) ([]Page, error)
	AddFaction(ctx context.Context, campaignID string, v Viewer, entityID string) error
	SaveFaction(ctx context.Context, campaignID string, v Viewer, entityID string, in FactionInput) error
	RemoveFaction(ctx context.Context, campaignID string, v Viewer, entityID string) error
	AddMove(ctx context.Context, campaignID string, v Viewer, entityID string, in MoveInput) error
	SaveMove(ctx context.Context, campaignID string, v Viewer, id int64, in MoveInput) error
	RemoveMove(ctx context.Context, campaignID string, v Viewer, id int64) error

	AddNews(ctx context.Context, campaignID string, v Viewer, body string) error
	SaveNews(ctx context.Context, campaignID string, v Viewer, id int64, body string) error
	RemoveNews(ctx context.Context, campaignID string, v Viewer, id int64) error

	// NewsForPlayers is the home block's read: the posted lines, newest first,
	// and how many older ones are not in the list. ok is false when the add-on
	// is off.
	NewsForPlayers(ctx context.Context, campaignID string) (list []News, older int, ok bool, err error)

	// Export and Import carry the factions, their moves ahead and the news
	// through a campaign copy.
	Export(ctx context.Context, campaignID string) (*Archive, error)
	Import(ctx context.Context, campaignID string, a *Archive, page func(string) (string, bool)) (left []string, err error)
}

type service struct {
	repo   Repository
	pages  Pages
	clocks Clocks // nil without the trackers plugin
	day    GameDay
	on     Switch
	d6     func() int
}

// NewService builds the service. clocks may be nil: factions then have none.
func NewService(repo Repository, pages Pages, clocks Clocks, day GameDay, on Switch) Service {
	return &service{repo: repo, pages: pages, clocks: clocks, day: day, on: on, d6: rollD6}
}

func rollD6() int {
	n, err := rand.Int(rand.Reader, big.NewInt(6))
	if err != nil {
		return 1 // no randomness: nobody moves by chance
	}
	return int(n.Int64()) + 1
}

func internal(err error) error { return apperror.NewInternal(fmt.Errorf("worldturn: %w", err)) }

func director(v Viewer) error {
	if !v.Director {
		return apperror.NewNotFound("not found")
	}
	return nil
}

// clean trims a line and folds its breaks into spaces, then checks its length.
func clean(s string, limit int, what string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > limit {
		return "", apperror.NewValidation(fmt.Sprintf("%s can be at most %d characters", what, limit))
	}
	return s, nil
}

// Who a date is read as. Everyone's date is a visitor's, so it is empty unless
// every reader of the news may read the calendar it comes from.
var (
	asDirector = Viewer{Role: permissions.RoleOwner, Director: true}
	asEveryone = Viewer{Role: permissions.RolePlayer}
)

func (s *service) today(ctx context.Context, campaignID string, v Viewer) string {
	if s.day == nil {
		return ""
	}
	label, err := s.day.Today(ctx, campaignID, v)
	if err != nil {
		// An undated turn is better than none.
		slog.Warn("worldturn: the date could not be read", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return ""
	}
	return label
}

func (s *service) names(ctx context.Context, campaignID string, fs []Faction) (map[string]string, error) {
	ids := make([]string, 0, len(fs))
	for _, f := range fs {
		ids = append(ids, f.EntityID)
	}
	if len(ids) == 0 {
		return map[string]string{}, nil
	}
	return s.pages.Names(ctx, campaignID, ids)
}

func byFaction(ms []Move) map[string][]Move {
	out := map[string][]Move{}
	for _, m := range ms {
		out[m.EntityID] = append(out[m.EntityID], m)
	}
	return out
}

func sortByName(fs []Faction, names map[string]string) {
	sort.SliceStable(fs, func(i, j int) bool {
		return strings.ToLower(names[fs[i].EntityID]) < strings.ToLower(names[fs[j].EntityID])
	})
}

func (s *service) TimePassed(ctx context.Context, campaignID, cause string) error {
	on, err := s.on.On(ctx, campaignID)
	if err != nil || !on {
		return err
	}
	today := s.today(ctx, campaignID, asDirector)
	if cause == CauseNight && today != "" {
		last, err := s.repo.Latest(ctx, campaignID)
		if err != nil {
			return internal(err)
		}
		if last != nil && last.GameLabel == today {
			return nil
		}
	}
	fs, err := s.repo.Factions(ctx, campaignID)
	if err != nil {
		return internal(err)
	}
	names, err := s.names(ctx, campaignID, fs)
	if err != nil {
		return internal(err)
	}
	if clear, err := s.clearStranded(ctx, campaignID, names); err != nil || !clear {
		return err
	}
	ms, err := s.repo.Moves(ctx, campaignID)
	if err != nil {
		return internal(err)
	}
	ahead := byFaction(ms)
	sortByName(fs, names)
	t := Turn{Cause: cause, GameLabel: today, NewsLabel: s.today(ctx, campaignID, asEveryone)}
	for _, f := range fs {
		if _, live := names[f.EntityID]; !live || f.Pace == PaceWait {
			continue
		}
		st := Step{EntityID: f.EntityID, Moves: true}
		if f.Pace == PaceRoll {
			st.Rolled = s.d6()
			st.Moves = st.Rolled >= RollNeed
		}
		if next := ahead[f.EntityID]; len(next) > 0 {
			st.MoveID, st.Body, st.News = next[0].ID, next[0].Body, next[0].News
		}
		// With neither a move nor a clock there is nothing to keep until the
		// Director writes something.
		st.Keep = st.Body != "" || f.TrackerRef != ""
		t.Steps = append(t.Steps, st)
	}
	if len(t.Steps) == 0 {
		return nil
	}
	if err := s.repo.OpenTurn(ctx, campaignID, t); err != nil && !errors.Is(err, errDuplicate) {
		return internal(err)
	}
	return nil
}

// clearStranded reports whether a new turn may open. A waiting turn whose
// factions have all left shows nothing on the card, so it is dropped here
// rather than blocking every later one.
func (s *service) clearStranded(ctx context.Context, campaignID string, live map[string]string) (bool, error) {
	t, err := s.repo.Waiting(ctx, campaignID)
	if err != nil {
		return false, internal(err)
	}
	if t == nil {
		return true, nil
	}
	for _, st := range t.Steps {
		if _, ok := live[st.EntityID]; ok {
			return false, nil
		}
	}
	if err := s.repo.Drop(ctx, campaignID, t.ID, ""); err != nil && !errors.Is(err, errGone) {
		return false, internal(err)
	}
	return true, nil
}

// applyStep sets what the Director changed on a step.
func applyStep(s *Step, in StepInput) error {
	var err error
	if in.Move {
		s.Moves, s.Keep = true, true
	}
	if in.Keep != nil {
		s.Keep = *in.Keep
	}
	if in.Body != nil {
		if s.Body, err = clean(*in.Body, MaxMove, "a move"); err != nil {
			return err
		}
	}
	if in.News != nil {
		if s.News, err = clean(*in.News, MaxNews, "a line of news"); err != nil {
			return err
		}
	}
	return nil
}

// changedElsewhere reports whether a step holds something the card neither knew
// of nor sends. What it sends may differ from what it knew: that is its own
// change, saved or about to be.
func changedElsewhere(stored, sent Step, was StepWas) bool {
	return (stored.Keep != was.Keep && stored.Keep != sent.Keep) ||
		(stored.Body != was.Body && stored.Body != sent.Body) ||
		(stored.News != was.News && stored.News != sent.News)
}

func errTurnChanged() error {
	return apperror.NewConflict("this turn was already settled; reload the screen")
}

func (s *service) waiting(ctx context.Context, campaignID string) (*Turn, error) {
	t, err := s.repo.Waiting(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	if t == nil {
		return nil, errTurnChanged()
	}
	return t, nil
}

func (s *service) SaveStep(ctx context.Context, campaignID string, v Viewer, in StepInput) error {
	if err := director(v); err != nil {
		return err
	}
	t, err := s.waiting(ctx, campaignID)
	if err != nil {
		return err
	}
	for _, st := range t.Steps {
		if st.ID != in.ID {
			continue
		}
		if err := applyStep(&st, in); err != nil {
			return err
		}
		if err := s.repo.SaveStep(ctx, campaignID, st); errors.Is(err, errGone) {
			return errTurnChanged()
		} else if err != nil {
			return internal(err)
		}
		return nil
	}
	return errTurnChanged()
}

func (s *service) Keep(ctx context.Context, campaignID string, v Viewer, turnID int64, steps []StepInput) ([]string, error) {
	if err := director(v); err != nil {
		return nil, err
	}
	t, err := s.waiting(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if t.ID != turnID {
		return nil, errTurnChanged()
	}
	set := map[int64]StepInput{}
	for _, in := range steps {
		set[in.ID] = in
	}
	for i := range t.Steps {
		if in, ok := set[t.Steps[i].ID]; ok {
			was := t.Steps[i]
			if err := applyStep(&t.Steps[i], in); err != nil {
				return nil, err
			}
			if in.Was != nil && changedElsewhere(was, t.Steps[i], *in.Was) {
				return nil, apperror.NewConflict("This turn was changed on another screen, so nothing was kept yet. It now shows the newest words.")
			}
		}
	}
	fs, err := s.repo.Factions(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	names, err := s.names(ctx, campaignID, fs)
	if err != nil {
		return nil, internal(err)
	}
	refs := map[string]string{}
	for _, f := range fs {
		refs[f.EntityID] = f.TrackerRef
	}
	// The card leaves out a faction whose page is in the trash, so its move
	// must not be made, nor its news told, by a press that never showed it.
	for i := range t.Steps {
		if names[t.Steps[i].EntityID] == "" {
			t.Steps[i].Keep = false
		}
	}
	if err := s.repo.Keep(ctx, campaignID, *t, v.UserID); errors.Is(err, errGone) {
		return nil, errTurnChanged()
	} else if err != nil {
		return nil, internal(err)
	}
	// The clocks belong to another plugin, so they tick after the turn is
	// settled: a second press then finds it closed and cannot tick twice.
	var missed []string
	for _, st := range t.Steps {
		if !st.Moves || !st.Keep || refs[st.EntityID] == "" || names[st.EntityID] == "" {
			continue
		}
		if err := s.tick(ctx, campaignID, v, st, refs[st.EntityID]); err != nil {
			slog.Warn("worldturn: a clock could not be ticked", slog.String("entity_id", st.EntityID), slog.Any("error", err))
			missed = append(missed, names[st.EntityID])
		}
	}
	return missed, nil
}

func (s *service) tick(ctx context.Context, campaignID string, v Viewer, st Step, ref string) error {
	c, err := s.clock(ctx, campaignID, st.EntityID, ref, v)
	// A clock taken off its page or already full has nothing to tick; the
	// card says so before the Director keeps the step.
	if err != nil || c == nil || c.Full() {
		return err
	}
	note := st.Body
	if note == "" {
		note = "World turn"
	}
	entry, err := s.clocks.Tick(ctx, campaignID, st.EntityID, c.Ref, note, v)
	if err != nil {
		return err
	}
	return s.repo.SetEntry(ctx, campaignID, st.ID, entry)
}

func (s *service) clock(ctx context.Context, campaignID, entityID, ref string, v Viewer) (*Clock, error) {
	if ref == "" || s.clocks == nil {
		return nil, nil
	}
	list, err := s.clocks.On(ctx, campaignID, entityID, v)
	if err != nil {
		return nil, err
	}
	return pick(list, ref), nil
}

func pick(list []Clock, ref string) *Clock {
	if ref == "" {
		return nil
	}
	for i := range list {
		if list[i].Ref == ref || list[i].Was == ref {
			return &list[i]
		}
	}
	return nil
}

func (s *service) Drop(ctx context.Context, campaignID string, v Viewer, turnID int64) error {
	if err := director(v); err != nil {
		return err
	}
	if err := s.repo.Drop(ctx, campaignID, turnID, v.UserID); errors.Is(err, errGone) {
		return errTurnChanged()
	} else if err != nil {
		return internal(err)
	}
	return nil
}

func (s *service) Undo(ctx context.Context, campaignID string, v Viewer, turnID int64) ([]string, error) {
	if err := director(v); err != nil {
		return nil, err
	}
	t, err := s.repo.Latest(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	// Only the last turn: an older one's clocks have moved on since.
	if t == nil || t.ID != turnID || t.Status != statusKept {
		return nil, apperror.NewConflict("only the last turn can be undone")
	}
	if err := s.repo.Reopen(ctx, campaignID, turnID); errors.Is(err, errGone) || errors.Is(err, errDuplicate) {
		return nil, errTurnChanged()
	} else if err != nil {
		return nil, internal(err)
	}
	names, err := s.pages.Names(ctx, campaignID, stepPages(t.Steps))
	if err != nil {
		names = map[string]string{}
	}
	var missed []string
	for _, st := range t.Steps {
		if st.EntryID == 0 {
			continue
		}
		err := errors.New("no trackers")
		if s.clocks != nil {
			err = s.clocks.Untick(ctx, campaignID, st.EntryID, v)
		}
		if err == nil || apperror.SafeCode(err) == 404 {
			// A clock since deleted has nothing to put back.
			err = s.repo.SetEntry(ctx, campaignID, st.ID, 0)
		}
		if err != nil {
			slog.Warn("worldturn: a clock could not be put back", slog.String("entity_id", st.EntityID), slog.Any("error", err))
			missed = append(missed, names[st.EntityID])
		}
	}
	return missed, nil
}

func stepPages(steps []Step) []string {
	out := make([]string, 0, len(steps))
	for _, st := range steps {
		out = append(out, st.EntityID)
	}
	return out
}

func (s *service) FindPages(ctx context.Context, campaignID, query string, v Viewer) ([]Page, error) {
	if err := director(v); err != nil {
		return nil, err
	}
	list, err := s.pages.Find(ctx, campaignID, strings.TrimSpace(query), v)
	if err != nil {
		return nil, internal(err)
	}
	fs, err := s.repo.Factions(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	in := map[string]bool{}
	for _, f := range fs {
		in[f.EntityID] = true
	}
	out := []Page{}
	for _, p := range list {
		if !in[p.ID] {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *service) AddFaction(ctx context.Context, campaignID string, v Viewer, entityID string) error {
	if err := director(v); err != nil {
		return err
	}
	names, err := s.pages.Names(ctx, campaignID, []string{entityID})
	if err != nil {
		return internal(err)
	}
	if _, ok := names[entityID]; !ok {
		return apperror.NewNotFound("page not found")
	}
	fs, err := s.repo.Factions(ctx, campaignID)
	if err != nil {
		return internal(err)
	}
	if len(fs) >= MaxFactions {
		return apperror.NewValidation(fmt.Sprintf("a world turn holds at most %d factions", MaxFactions))
	}
	f := Faction{EntityID: entityID, Pace: PaceAlways}
	// A page with a single clock can only mean that one.
	if s.clocks != nil {
		if list, err := s.clocks.On(ctx, campaignID, entityID, v); err == nil && len(list) == 1 {
			f.TrackerRef = list[0].Ref
		}
	}
	if err := s.repo.AddFaction(ctx, campaignID, f); err != nil && !errors.Is(err, errDuplicate) {
		return internal(err)
	}
	return nil
}

func (s *service) faction(ctx context.Context, campaignID, entityID string) (Faction, error) {
	fs, err := s.repo.Factions(ctx, campaignID)
	if err != nil {
		return Faction{}, internal(err)
	}
	for _, f := range fs {
		if f.EntityID == entityID {
			return f, nil
		}
	}
	return Faction{}, apperror.NewNotFound("faction not found")
}

func (s *service) SaveFaction(ctx context.Context, campaignID string, v Viewer, entityID string, in FactionInput) error {
	if err := director(v); err != nil {
		return err
	}
	f, err := s.faction(ctx, campaignID, entityID)
	if err != nil {
		return err
	}
	if in.Wants != nil {
		if f.Wants, err = clean(*in.Wants, MaxWants, "what they want"); err != nil {
			return err
		}
	}
	if in.Pace != nil {
		switch *in.Pace {
		case PaceAlways, PaceRoll, PaceWait:
			f.Pace = *in.Pace
		default:
			return apperror.NewValidation("unknown way of moving")
		}
	}
	if in.Clock != nil {
		if *in.Clock != "" {
			c, err := s.clock(ctx, campaignID, entityID, *in.Clock, v)
			if err != nil {
				return internal(err)
			}
			if c == nil {
				return apperror.NewValidation("that clock is not on this page any more")
			}
		}
		f.TrackerRef = *in.Clock
	}
	if err := s.repo.UpdateFaction(ctx, campaignID, f); err != nil {
		return internal(err)
	}
	return nil
}

func (s *service) RemoveFaction(ctx context.Context, campaignID string, v Viewer, entityID string) error {
	if err := director(v); err != nil {
		return err
	}
	if err := s.repo.RemoveFaction(ctx, campaignID, entityID); err != nil {
		return internal(err)
	}
	return nil
}

func applyMove(m *Move, in MoveInput) (err error) {
	if in.Body != nil {
		if m.Body, err = clean(*in.Body, MaxMove, "a move"); err != nil {
			return err
		}
	}
	if in.News != nil {
		m.News, err = clean(*in.News, MaxNews, "a line of news")
	}
	return err
}

func (s *service) AddMove(ctx context.Context, campaignID string, v Viewer, entityID string, in MoveInput) error {
	if err := director(v); err != nil {
		return err
	}
	if _, err := s.faction(ctx, campaignID, entityID); err != nil {
		return err
	}
	ms, err := s.repo.Moves(ctx, campaignID)
	if err != nil {
		return internal(err)
	}
	if len(byFaction(ms)[entityID]) >= MaxMoves {
		return apperror.NewValidation(fmt.Sprintf("a faction can plan at most %d moves", MaxMoves))
	}
	m := Move{EntityID: entityID}
	if err := applyMove(&m, in); err != nil {
		return err
	}
	if m.Body == "" {
		return apperror.NewValidation("write what they do first")
	}
	if _, err := s.repo.AddMove(ctx, campaignID, m); err != nil {
		return internal(err)
	}
	return nil
}

func (s *service) SaveMove(ctx context.Context, campaignID string, v Viewer, id int64, in MoveInput) error {
	if err := director(v); err != nil {
		return err
	}
	ms, err := s.repo.Moves(ctx, campaignID)
	if err != nil {
		return internal(err)
	}
	for i, m := range ms {
		if m.ID != id {
			continue
		}
		if in.Up {
			if i == 0 || ms[i-1].EntityID != m.EntityID {
				return nil
			}
			if err := s.repo.SwapMoves(ctx, campaignID, m.ID, ms[i-1].ID); err != nil {
				return internal(err)
			}
			return nil
		}
		if err := applyMove(&m, in); err != nil {
			return err
		}
		if m.Body == "" {
			return apperror.NewValidation("a move needs words; remove it instead")
		}
		if err := s.repo.UpdateMove(ctx, campaignID, m); err != nil {
			return internal(err)
		}
		return nil
	}
	return apperror.NewNotFound("move not found")
}

func (s *service) RemoveMove(ctx context.Context, campaignID string, v Viewer, id int64) error {
	if err := director(v); err != nil {
		return err
	}
	if err := s.repo.RemoveMove(ctx, campaignID, id); err != nil {
		return internal(err)
	}
	return nil
}

func newsLine(body string) (string, error) {
	body, err := clean(body, MaxNews, "a line of news")
	if err == nil && body == "" {
		err = apperror.NewValidation("write the news first")
	}
	return body, err
}

func (s *service) AddNews(ctx context.Context, campaignID string, v Viewer, body string) error {
	if err := director(v); err != nil {
		return err
	}
	body, err := newsLine(body)
	if err != nil {
		return err
	}
	if err := s.repo.AddNews(ctx, campaignID, News{Body: body, GameLabel: s.today(ctx, campaignID, asEveryone)}); err != nil {
		return internal(err)
	}
	return nil
}

func (s *service) SaveNews(ctx context.Context, campaignID string, v Viewer, id int64, body string) error {
	if err := director(v); err != nil {
		return err
	}
	body, err := newsLine(body)
	if err != nil {
		return err
	}
	if err := s.repo.UpdateNews(ctx, campaignID, id, body); err != nil {
		return internal(err)
	}
	return nil
}

func (s *service) RemoveNews(ctx context.Context, campaignID string, v Viewer, id int64) error {
	if err := director(v); err != nil {
		return err
	}
	if err := s.repo.RemoveNews(ctx, campaignID, id); err != nil {
		return internal(err)
	}
	return nil
}

func (s *service) news(ctx context.Context, campaignID string) ([]News, int, error) {
	list, err := s.repo.News(ctx, campaignID, newsShown)
	if err != nil {
		return nil, 0, internal(err)
	}
	if len(list) < newsShown {
		return list, 0, nil
	}
	n, err := s.repo.CountNews(ctx, campaignID)
	if err != nil {
		return nil, 0, internal(err)
	}
	return list, n - len(list), nil
}

func (s *service) NewsForPlayers(ctx context.Context, campaignID string) ([]News, int, bool, error) {
	on, err := s.on.On(ctx, campaignID)
	if err != nil || !on {
		return nil, 0, false, err
	}
	list, older, err := s.news(ctx, campaignID)
	if err != nil {
		return nil, 0, false, err
	}
	// A line can outlive the calendar its date came from, or arrive with a
	// copy, so the dates are asked about again at every read.
	if len(list) > 0 && s.today(ctx, campaignID, asEveryone) == "" {
		for i := range list {
			list[i].GameLabel = ""
		}
	}
	return list, older, true, nil
}
