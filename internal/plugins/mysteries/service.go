package mysteries

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Service owns every rule about mysteries. Everything but ForPlayers and the
// archive refuses anyone who is not a Director, so a mis-wired route cannot
// widen access.
type Service interface {
	// Screen is the DM Screen's card. ok is false when the add-on is off.
	Screen(ctx context.Context, campaignID string, v Viewer) (view *BoardView, ok bool, err error)
	// OnPage is the page block: what this page gives away.
	OnPage(ctx context.Context, campaignID, entityID string, v Viewer) (view *PageView, ok bool, err error)
	// ForPlayers is what the party has worked out, as this reader may see it:
	// a source page is named only when the reader can open it now. ok is false
	// when the add-on is off.
	ForPlayers(ctx context.Context, campaignID string, v Viewer) (groups []KnownGroup, ok bool, err error)

	AddMystery(ctx context.Context, campaignID string, v Viewer, title string) (int64, error)
	SaveMystery(ctx context.Context, campaignID string, v Viewer, id int64, in MysteryInput) error
	RemoveMystery(ctx context.Context, campaignID string, v Viewer, id int64) error

	AddAnswer(ctx context.Context, campaignID string, v Viewer, mysteryID int64, body string) (int64, error)
	SaveAnswer(ctx context.Context, campaignID string, v Viewer, id int64, in AnswerInput) error
	RemoveAnswer(ctx context.Context, campaignID string, v Viewer, id int64) error

	FindPages(ctx context.Context, campaignID string, v Viewer, answerID int64, query string) ([]Page, error)
	AddWay(ctx context.Context, campaignID string, v Viewer, answerID int64, in WayInput) (int64, error)
	SaveWay(ctx context.Context, campaignID string, v Viewer, id int64, in WayInput) error
	RemoveWay(ctx context.Context, campaignID string, v Viewer, id int64) error

	// Find marks an answer found, showing players a line when asked to.
	Find(ctx context.Context, campaignID string, v Viewer, answerID int64, in FoundInput) error
	// Unfind takes the mark back, and the players' line with it.
	Unfind(ctx context.Context, campaignID string, v Viewer, answerID int64) error
	// UndoFind is Unfind for the press just made: it also puts the players'
	// heading back to what it was, for the lines that stay.
	UndoFind(ctx context.Context, campaignID string, v Viewer, answerID int64, in UndoInput) error
	// Tell shows an answer that was found privately to players.
	Tell(ctx context.Context, campaignID string, v Viewer, answerID int64, in FoundInput) error
	Untell(ctx context.Context, campaignID string, v Viewer, answerID int64) error

	// Export and Import carry it all through a campaign copy.
	Export(ctx context.Context, campaignID string) (*Archive, error)
	Import(ctx context.Context, campaignID string, a *Archive, page func(string) (string, bool)) (left []string, err error)
}

type service struct {
	repo    Repository
	pages   Pages
	nights  Nights  // nil without game nights
	rumours Rumours // nil without the rumours plugin
	on      Switch
}

// NewService builds the service. nights and rumours may be nil: no way in then
// reads as already seen, and none can be a rumour.
func NewService(repo Repository, pages Pages, nights Nights, rumours Rumours, on Switch) Service {
	return &service{repo: repo, pages: pages, nights: nights, rumours: rumours, on: on}
}

func internal(err error) error { return apperror.NewInternal(fmt.Errorf("mysteries: %w", err)) }

// done wraps a storage error, or passes nil on.
func done(err error) error {
	if err != nil {
		return internal(err)
	}
	return nil
}

func director(v Viewer) error {
	if !v.Director {
		return notFound()
	}
	return nil
}

func notFound() error { return apperror.NewNotFound("not found") }

func errChanged() error {
	return apperror.NewConflict("this answer was changed somewhere else; reload the page")
}

// line trims a line, folds its breaks into spaces and checks its length. empty
// is what to say when there are no words; "" allows none.
func line(s string, limit int, what, empty string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" && empty != "" {
		return "", apperror.NewValidation(empty)
	}
	if utf8.RuneCountInString(s) > limit {
		return "", apperror.NewValidation(fmt.Sprintf("%s can be at most %d characters", what, limit))
	}
	return s, nil
}

const (
	needTitle  = "write the question first"
	needAnswer = "write the answer first"
	needTold   = "write what players will read first"
)

// board reads everything for a Director.
func (s *service) board(ctx context.Context, campaignID string, v Viewer) ([]Mystery, error) {
	if err := director(v); err != nil {
		return nil, err
	}
	ms, err := s.repo.Board(ctx, campaignID)
	if err != nil {
		return nil, internal(err)
	}
	return ms, nil
}

func (s *service) mystery(ctx context.Context, campaignID string, v Viewer, id int64) ([]Mystery, int, error) {
	ms, err := s.board(ctx, campaignID, v)
	if err != nil {
		return nil, 0, err
	}
	for i := range ms {
		if ms[i].ID == id {
			return ms, i, nil
		}
	}
	return nil, 0, notFound()
}

// answer finds an answer with the mystery it belongs to.
func (s *service) answer(ctx context.Context, campaignID string, v Viewer, id int64) (*Mystery, int, error) {
	ms, err := s.board(ctx, campaignID, v)
	if err != nil {
		return nil, 0, err
	}
	for i := range ms {
		for j := range ms[i].Answers {
			if ms[i].Answers[j].ID == id {
				return &ms[i], j, nil
			}
		}
	}
	return nil, 0, notFound()
}

func (s *service) AddMystery(ctx context.Context, campaignID string, v Viewer, title string) (int64, error) {
	ms, err := s.board(ctx, campaignID, v)
	if err != nil {
		return 0, err
	}
	if len(ms) >= MaxMysteries {
		return 0, apperror.NewValidation(fmt.Sprintf("a campaign holds at most %d mysteries", MaxMysteries))
	}
	if title, err = line(title, MaxTitle, "a mystery", needTitle); err != nil {
		return 0, err
	}
	id, err := s.repo.AddMystery(ctx, campaignID, title, "")
	return id, done(err)
}

func (s *service) SaveMystery(ctx context.Context, campaignID string, v Viewer, id int64, in MysteryInput) error {
	ms, i, err := s.mystery(ctx, campaignID, v, id)
	if err != nil {
		return err
	}
	if in.Up {
		if i == 0 {
			return nil
		}
		return done(s.repo.SwapMysteries(ctx, campaignID, id, ms[i-1].ID))
	}
	m := ms[i]
	if in.Title != nil {
		if m.Title, err = line(*in.Title, MaxTitle, "a mystery", "a mystery needs words; remove it instead"); err != nil {
			return err
		}
	}
	if in.Heading != nil {
		if m.Heading, err = line(*in.Heading, MaxTitle, "a heading", ""); err != nil {
			return err
		}
	}
	return done(s.repo.UpdateMystery(ctx, campaignID, m))
}

func (s *service) RemoveMystery(ctx context.Context, campaignID string, v Viewer, id int64) error {
	if err := director(v); err != nil {
		return err
	}
	return done(s.repo.RemoveMystery(ctx, campaignID, id))
}

func (s *service) AddAnswer(ctx context.Context, campaignID string, v Viewer, mysteryID int64, body string) (int64, error) {
	ms, i, err := s.mystery(ctx, campaignID, v, mysteryID)
	if err != nil {
		return 0, err
	}
	if len(ms[i].Answers) >= MaxAnswers {
		return 0, apperror.NewValidation(fmt.Sprintf("a mystery holds at most %d answers", MaxAnswers))
	}
	if body, err = line(body, MaxAnswer, "an answer", needAnswer); err != nil {
		return 0, err
	}
	id, err := s.repo.AddAnswer(ctx, campaignID, mysteryID, body)
	return id, done(err)
}

func (s *service) SaveAnswer(ctx context.Context, campaignID string, v Viewer, id int64, in AnswerInput) error {
	m, j, err := s.answer(ctx, campaignID, v, id)
	if err != nil {
		return err
	}
	a := m.Answers[j]
	if in.Up {
		if j == 0 {
			return nil
		}
		return done(s.repo.SwapAnswers(ctx, campaignID, id, m.Answers[j-1].ID))
	}
	if in.Told != nil {
		if a.Told == "" {
			return errChanged()
		}
		told, err := line(*in.Told, MaxTold, "what players read", "players need words here; hide the answer from them instead")
		if err != nil {
			return err
		}
		if err := s.repo.Reword(ctx, campaignID, id, told); err != nil {
			return done(err)
		}
	}
	if in.Body == nil {
		return nil
	}
	body, err := line(*in.Body, MaxAnswer, "an answer", "an answer needs words; remove it instead")
	if err != nil {
		return err
	}
	return done(s.repo.UpdateAnswer(ctx, campaignID, id, body))
}

func (s *service) RemoveAnswer(ctx context.Context, campaignID string, v Viewer, id int64) error {
	if err := director(v); err != nil {
		return err
	}
	return done(s.repo.RemoveAnswer(ctx, campaignID, id))
}

func (s *service) FindPages(ctx context.Context, campaignID string, v Viewer, answerID int64, query string) ([]Page, error) {
	m, j, err := s.answer(ctx, campaignID, v, answerID)
	if err != nil {
		return nil, err
	}
	list, err := s.pages.Find(ctx, campaignID, strings.TrimSpace(query), v)
	if err != nil {
		return nil, internal(err)
	}
	out := []Page{}
	for _, p := range list {
		if wayOn(m.Answers[j].Ways, p.ID) == nil {
			out = append(out, p)
		}
	}
	return out, nil
}

func wayOn(ways []Way, entityID string) *Way {
	for i := range ways {
		if ways[i].EntityID == entityID {
			return &ways[i]
		}
	}
	return nil
}

func (s *service) AddWay(ctx context.Context, campaignID string, v Viewer, answerID int64, in WayInput) (int64, error) {
	m, j, err := s.answer(ctx, campaignID, v, answerID)
	if err != nil {
		return 0, err
	}
	if len(m.Answers[j].Ways) >= MaxWays {
		return 0, apperror.NewValidation(fmt.Sprintf("an answer holds at most %d ways in", MaxWays))
	}
	names, err := s.pages.Names(ctx, campaignID, []string{in.Page})
	if err != nil {
		return 0, internal(err)
	}
	if _, ok := names[in.Page]; !ok {
		return 0, apperror.NewNotFound("page not found")
	}
	w := Way{AnswerID: answerID, EntityID: in.Page}
	if err := s.applyWay(ctx, campaignID, v, &w, in); err != nil {
		return 0, err
	}
	id, err := s.repo.AddWay(ctx, campaignID, w)
	if errors.Is(err, errDuplicate) {
		return 0, apperror.NewConflict("that page already gives this answer away")
	}
	return id, done(err)
}

func (s *service) applyWay(ctx context.Context, campaignID string, v Viewer, w *Way, in WayInput) (err error) {
	if in.Hint != nil {
		if w.Hint, err = line(*in.Hint, MaxHint, "what gives it away", ""); err != nil {
			return err
		}
	}
	if in.Rumour != nil {
		if *in.Rumour != "" {
			list, err := s.rumoursOn(ctx, campaignID, w.EntityID, v)
			if err != nil {
				return internal(err)
			}
			if quoteOf(list, *in.Rumour) == "" {
				return apperror.NewValidation("that rumour is not on this page any more")
			}
		}
		w.RumourID = *in.Rumour
	}
	return nil
}

func (s *service) rumoursOn(ctx context.Context, campaignID, entityID string, v Viewer) ([]Rumour, error) {
	if s.rumours == nil {
		return nil, nil
	}
	return s.rumours.On(ctx, campaignID, entityID, v)
}

func quoteOf(list []Rumour, id string) string {
	for _, r := range list {
		if r.ID == id {
			return r.Quote
		}
	}
	return ""
}

func (s *service) SaveWay(ctx context.Context, campaignID string, v Viewer, id int64, in WayInput) error {
	ms, err := s.board(ctx, campaignID, v)
	if err != nil {
		return err
	}
	for _, m := range ms {
		for _, a := range m.Answers {
			for _, w := range a.Ways {
				if w.ID != id {
					continue
				}
				if err := s.applyWay(ctx, campaignID, v, &w, in); err != nil {
					return err
				}
				return done(s.repo.UpdateWay(ctx, campaignID, w))
			}
		}
	}
	return notFound()
}

func (s *service) RemoveWay(ctx context.Context, campaignID string, v Viewer, id int64) error {
	if err := director(v); err != nil {
		return err
	}
	return done(s.repo.RemoveWay(ctx, campaignID, id))
}

// words checks the line and heading of an answer about to be shown.
func (in FoundInput) words() (told, heading string, err error) {
	if told, err = line(in.Line, MaxTold, "what players read", needTold); err != nil {
		return "", "", err
	}
	heading, err = line(in.Heading, MaxTitle, "a heading", "")
	return told, heading, err
}

func (s *service) Find(ctx context.Context, campaignID string, v Viewer, answerID int64, in FoundInput) error {
	m, j, err := s.answer(ctx, campaignID, v, answerID)
	if err != nil {
		return err
	}
	a := m.Answers[j]
	if in.Page != "" && wayOn(a.Ways, in.Page) == nil {
		return apperror.NewValidation("that page is not one of its ways in any more")
	}
	a.FoundPage, a.FoundAt, a.Told = in.Page, nil, ""
	heading := ""
	if in.Show {
		if a.Told, heading, err = in.words(); err != nil {
			return err
		}
	}
	if err := s.repo.Find(ctx, campaignID, a, heading); errors.Is(err, errGone) {
		return errChanged()
	} else if err != nil {
		return internal(err)
	}
	return nil
}

func (s *service) Unfind(ctx context.Context, campaignID string, v Viewer, answerID int64) error {
	if err := director(v); err != nil {
		return err
	}
	return done(s.repo.Unfind(ctx, campaignID, answerID, nil))
}

func (s *service) UndoFind(ctx context.Context, campaignID string, v Viewer, answerID int64, in UndoInput) error {
	if err := director(v); err != nil {
		return err
	}
	if in.Heading != nil {
		was, err := line(*in.Heading, MaxTitle, "a heading", "")
		if err != nil {
			return err
		}
		in.Heading = &was
	}
	return done(s.repo.Unfind(ctx, campaignID, answerID, in.Heading))
}

func (s *service) Tell(ctx context.Context, campaignID string, v Viewer, answerID int64, in FoundInput) error {
	m, j, err := s.answer(ctx, campaignID, v, answerID)
	if err != nil {
		return err
	}
	a := m.Answers[j]
	var heading string
	if a.Told, heading, err = in.words(); err != nil {
		return err
	}
	if err := s.repo.Tell(ctx, campaignID, a, heading); errors.Is(err, errGone) {
		return errChanged()
	} else if err != nil {
		return internal(err)
	}
	return nil
}

func (s *service) Untell(ctx context.Context, campaignID string, v Viewer, answerID int64) error {
	if err := director(v); err != nil {
		return err
	}
	return done(s.repo.Untell(ctx, campaignID, answerID))
}

func (s *service) ForPlayers(ctx context.Context, campaignID string, v Viewer) ([]KnownGroup, bool, error) {
	on, err := s.on.On(ctx, campaignID)
	if err != nil || !on {
		return nil, false, err
	}
	told, err := s.repo.Told(ctx, campaignID)
	if err != nil {
		return nil, false, internal(err)
	}
	var ids []string
	for _, t := range told {
		if t.PageID != "" {
			ids = append(ids, t.PageID)
		}
	}
	open := map[string]string{}
	if len(ids) > 0 {
		if open, err = s.pages.Openable(ctx, campaignID, ids, v); err != nil {
			// The lines are players' to read either way; only the source goes.
			slog.Warn("mysteries: source pages could not be checked", slog.String("campaign_id", campaignID), slog.Any("error", err))
			open = nil
		}
	}
	return knownGroups(campaignID, told, open), true, nil
}
