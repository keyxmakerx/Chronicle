package herothreads

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

const day = "2006-01-02"

// Service owns every rule about hero threads. Anyone who is neither a Director
// nor the hero's own player gets the same "not found" as for a thread that
// does not exist, so a mis-wired route cannot widen access.
type Service interface {
	// Party gives the DM Screen each hero's threads, for the heroes that have
	// some. ok is false when the add-on is off.
	Party(ctx context.Context, campaignID string, v Viewer) (heroes map[string]*HeroView, ok bool, err error)
	// OnPage is the block on a hero's page. Exactly one of the two views is
	// set; ok is false when this reader gets nothing.
	OnPage(ctx context.Context, campaignID, heroID string, v Viewer) (mine *PlayerView, dm *HeroView, ok bool, err error)
	// FindPages lists pages by name for a thread of this hero.
	FindPages(ctx context.Context, campaignID, heroID, query string, v Viewer) ([]Page, error)

	// The hero's player and the Directors.
	Add(ctx context.Context, campaignID, heroID string, v Viewer, in ThreadInput) (int64, error)
	Save(ctx context.Context, campaignID string, v Viewer, id int64, in ThreadInput) error
	Settle(ctx context.Context, campaignID string, v Viewer, id int64, settled bool) error
	Remove(ctx context.Context, campaignID string, v Viewer, id int64) error

	// The Directors alone.
	Plan(ctx context.Context, campaignID string, v Viewer, id int64, in PlanInput) error
	// CameUp says it came up today.
	CameUp(ctx context.Context, campaignID string, v Viewer, id int64) error
	// UndoCameUp puts back the day it had before, "" for none.
	UndoCameUp(ctx context.Context, campaignID string, v Viewer, id int64, was string) error
	Follow(ctx context.Context, campaignID string, v Viewer, id int64, page string) error
	Unfollow(ctx context.Context, campaignID string, v Viewer, id int64, page string) error

	// Export and Import carry the threads through a campaign copy.
	Export(ctx context.Context, campaignID string) (*Archive, error)
	Import(ctx context.Context, campaignID string, a *Archive, page func(string) (string, bool)) (left []string, err error)
}

type service struct {
	repo   Repository
	pages  Pages
	nights Nights // nil without game nights
	on     Switch
	now    func() time.Time
}

// NewService builds the service. Without nights nothing ever goes quiet and
// nothing can be planned.
func NewService(repo Repository, pages Pages, nights Nights, on Switch) Service {
	return &service{repo: repo, pages: pages, nights: nights, on: on, now: time.Now}
}

func (s *service) today() string { return s.now().UTC().Format(day) }

func internal(err error) error { return apperror.NewInternal(fmt.Errorf("hero threads: %w", err)) }

// done wraps a storage error, or passes nil on.
func done(err error) error {
	if err != nil {
		return internal(err)
	}
	return nil
}

func notFound() error { return apperror.NewNotFound("not found") }

func isNotFound(err error) bool {
	var ae *apperror.AppError
	return errors.As(err, &ae) && ae.Code == http.StatusNotFound
}

func words(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", apperror.NewValidation("write the thread first")
	}
	if utf8.RuneCountInString(s) > MaxBody {
		return "", apperror.NewValidation(fmt.Sprintf("a thread can be at most %d characters", MaxBody))
	}
	return s, nil
}

// hero finds the hero for someone who may use its threads: a Director, or the
// player it belongs to now, who must also be able to open its page.
func (s *service) hero(ctx context.Context, campaignID, heroID string, v Viewer) (Hero, error) {
	h, ok, err := s.pages.Hero(ctx, campaignID, heroID)
	if err != nil {
		return h, internal(err)
	}
	if !ok {
		return h, notFound()
	}
	if v.Director {
		return h, nil
	}
	if v.UserID == "" || h.PlayerID != v.UserID {
		return h, notFound()
	}
	open, err := s.pages.Openable(ctx, campaignID, []string{heroID}, v)
	if err != nil {
		return h, internal(err)
	}
	if _, may := open[heroID]; !may {
		return h, notFound()
	}
	return h, nil
}

// thread finds a thread for someone who may change its words.
func (s *service) thread(ctx context.Context, campaignID string, v Viewer, id int64) (*Thread, error) {
	t, err := s.repo.Get(ctx, campaignID, id)
	if err != nil {
		return nil, internal(err)
	}
	if t == nil {
		return nil, notFound()
	}
	if _, err := s.hero(ctx, campaignID, t.HeroID, v); err != nil {
		return nil, err
	}
	return t, nil
}

// directors finds a thread for a Director.
func (s *service) directors(ctx context.Context, campaignID string, v Viewer, id int64) (*Thread, error) {
	if !v.Director {
		return nil, notFound()
	}
	return s.thread(ctx, campaignID, v, id)
}

// openable refuses a page this reader can't open, in the same words as one
// that isn't there.
func (s *service) openable(ctx context.Context, campaignID, page string, v Viewer) error {
	open, err := s.pages.Openable(ctx, campaignID, []string{page}, v)
	if err != nil {
		return internal(err)
	}
	if _, ok := open[page]; !ok {
		return apperror.NewValidation("that page isn't there any more; pick another")
	}
	return nil
}

func (s *service) FindPages(ctx context.Context, campaignID, heroID, query string, v Viewer) ([]Page, error) {
	if _, err := s.hero(ctx, campaignID, heroID, v); err != nil {
		return nil, err
	}
	list, err := s.pages.Find(ctx, campaignID, strings.TrimSpace(query), v)
	if err != nil {
		return nil, internal(err)
	}
	out := make([]Page, 0, len(list))
	for _, p := range list {
		if p.ID != heroID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (s *service) Add(ctx context.Context, campaignID, heroID string, v Viewer, in ThreadInput) (int64, error) {
	return s.add(ctx, campaignID, heroID, v, in, s.today())
}

func (s *service) add(ctx context.Context, campaignID, heroID string, v Viewer, in ThreadInput, written string) (int64, error) {
	if _, err := s.hero(ctx, campaignID, heroID, v); err != nil {
		return 0, err
	}
	have, err := s.repo.ForHero(ctx, campaignID, heroID)
	if err != nil {
		return 0, internal(err)
	}
	if len(have) >= MaxThreads {
		return 0, apperror.NewValidation(fmt.Sprintf("a hero holds at most %d threads; remove a settled one first", MaxThreads))
	}
	t := Thread{HeroID: heroID, WrittenOn: written}
	if in.Body == nil {
		in.Body = &t.Body
	}
	if err := s.fill(ctx, campaignID, v, &t, in); err != nil {
		return 0, err
	}
	id, err := s.repo.Add(ctx, campaignID, t)
	return id, done(err)
}

// fill checks the parts of in that were sent and puts them in t.
func (s *service) fill(ctx context.Context, campaignID string, v Viewer, t *Thread, in ThreadInput) (err error) {
	if in.Body != nil {
		if t.Body, err = words(*in.Body); err != nil {
			return err
		}
	}
	if in.About != nil {
		if *in.About != "" {
			if err := s.openable(ctx, campaignID, *in.About, v); err != nil {
				return err
			}
		}
		t.AboutID = *in.About
	}
	return nil
}

func (s *service) Save(ctx context.Context, campaignID string, v Viewer, id int64, in ThreadInput) error {
	t, err := s.thread(ctx, campaignID, v, id)
	if err != nil {
		return err
	}
	if err := s.fill(ctx, campaignID, v, t, in); err != nil {
		return err
	}
	return done(s.repo.SaveWords(ctx, campaignID, *t))
}

func (s *service) Settle(ctx context.Context, campaignID string, v Viewer, id int64, settled bool) error {
	t, err := s.thread(ctx, campaignID, v, id)
	if err != nil {
		return err
	}
	t.Settled = settled
	return done(s.repo.SaveWords(ctx, campaignID, *t))
}

func (s *service) Remove(ctx context.Context, campaignID string, v Viewer, id int64) error {
	if _, err := s.thread(ctx, campaignID, v, id); err != nil {
		return err
	}
	return done(s.repo.Remove(ctx, campaignID, id))
}

func (s *service) Plan(ctx context.Context, campaignID string, v Viewer, id int64, in PlanInput) error {
	if _, err := s.directors(ctx, campaignID, v, id); err != nil {
		return err
	}
	if in.Session != "" || in.Date != "" {
		if s.nights == nil {
			return apperror.NewValidation("no game night is planned")
		}
		planned, err := s.nights.Planned(ctx, campaignID, s.now())
		if err != nil {
			return internal(err)
		}
		if n := next(planned); n == nil || n.SessionID != in.Session || n.Date != in.Date {
			return apperror.NewConflict("the next game night has changed; look again before planning it")
		}
	}
	return done(s.repo.SetPlan(ctx, campaignID, id, in.Session, in.Date))
}

func (s *service) CameUp(ctx context.Context, campaignID string, v Viewer, id int64) error {
	if _, err := s.directors(ctx, campaignID, v, id); err != nil {
		return err
	}
	return done(s.repo.SetCameUp(ctx, campaignID, id, s.today()))
}

func (s *service) UndoCameUp(ctx context.Context, campaignID string, v Viewer, id int64, was string) error {
	if _, err := s.directors(ctx, campaignID, v, id); err != nil {
		return err
	}
	if _, err := time.Parse(day, was); was != "" && (err != nil || was > s.today()) {
		return apperror.NewValidation("that is not a day it can have come up")
	}
	return done(s.repo.SetCameUp(ctx, campaignID, id, was))
}

func (s *service) Follow(ctx context.Context, campaignID string, v Viewer, id int64, page string) error {
	t, err := s.directors(ctx, campaignID, v, id)
	if err != nil {
		return err
	}
	if len(t.Follows) >= MaxFollows {
		return apperror.NewValidation(fmt.Sprintf("a thread follows at most %d more pages", MaxFollows))
	}
	if page == t.AboutID {
		return apperror.NewValidation("the thread is already about that page")
	}
	if err := s.openable(ctx, campaignID, page, v); err != nil {
		return err
	}
	return done(s.repo.Follow(ctx, campaignID, id, page))
}

func (s *service) Unfollow(ctx context.Context, campaignID string, v Viewer, id int64, page string) error {
	if _, err := s.directors(ctx, campaignID, v, id); err != nil {
		return err
	}
	return done(s.repo.Unfollow(ctx, campaignID, id, page))
}
