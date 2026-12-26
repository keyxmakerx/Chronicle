package tablelimits

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Service owns who may read and set what.
type Service interface {
	// Mine returns the caller's own limits.
	Mine(ctx context.Context, campaignID string, v Viewer) (*Mine, error)
	// Set changes one of the caller's own limits.
	Set(ctx context.Context, campaignID string, v Viewer, in SetInput) (*SetResult, error)
	// Table returns the combined list; Directors only.
	Table(ctx context.Context, campaignID string, v Viewer) (*Listing, error)
	// OnlyPlayer reports whether nobody else could have set the caller's
	// limits, so a list without names still says whose they are.
	OnlyPlayer(ctx context.Context, campaignID string, v Viewer) (bool, error)

	// AskPause tells the Directors that someone asked to pause. It reports
	// whether the caller is the only one who could have.
	AskPause(ctx context.Context, campaignID string, v Viewer) (bool, error)
	// PauseWaiting reports whether a pause is unanswered; Directors only.
	PauseWaiting(ctx context.Context, campaignID string, v Viewer) (bool, error)
	// SettlePause answers it for every Director; Directors only.
	SettlePause(ctx context.Context, campaignID string, v Viewer) error
}

// Publisher tells the Directors' open pages that a pause was asked for or
// answered. It is given no person, so it cannot pass one on.
type Publisher interface {
	PauseChanged(campaignID string)
}

type service struct {
	repo Repository
	pub  Publisher
	now  func() time.Time
	asks *askLimiter
}

// NewService builds the service.
func NewService(repo Repository, pub Publisher) Service {
	return &service{repo: repo, pub: pub, now: time.Now, asks: &askLimiter{seen: map[string][]time.Time{}}}
}

var (
	errNotAMember = apperror.NewForbidden("only members of this campaign have table limits")
	// Not found, so the answer says nothing about what the Directors have.
	errDirectorsOnly = apperror.NewNotFound("not found")
)

// mayHaveOwn: every real member but the owner, who runs the game and would
// only be telling themselves.
func mayHaveOwn(v Viewer) error {
	if !v.Member || v.Owner || v.UserID == "" {
		return errNotAMember
	}
	return nil
}

func directors(v Viewer) error {
	if !v.Member || !v.Director {
		return errDirectorsOnly
	}
	return nil
}

func topicByKey(key string) (Topic, bool) {
	i := slices.IndexFunc(Topics, func(t Topic) bool { return t.Key == key })
	if i < 0 {
		return Topic{}, false
	}
	return Topics[i], true
}

func (s *service) Mine(ctx context.Context, campaignID string, v Viewer) (*Mine, error) {
	if err := mayHaveOwn(v); err != nil {
		return nil, err
	}
	rows, err := s.repo.ListOwn(ctx, campaignID, v.UserID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return mineOf(rows), nil
}

func mineOf(rows []Row) *Mine {
	set := map[string]Level{}
	m := &Mine{}
	for _, r := range rows {
		if r.Own {
			m.Own = append(m.Own, Line{Name: r.Topic, Level: r.Level})
		} else {
			set[r.Topic] = r.Level
		}
	}
	for _, t := range Topics {
		m.Topics = append(m.Topics, Line{Key: t.Key, Name: t.Name, Level: set[t.Key]})
	}
	slices.SortFunc(m.Own, func(a, b Line) int { return byName(a.Name, b.Name) })
	return m
}

func byName(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }

// listing names the rows and sorts them, so the order never follows who set
// what or when. Words that differ only in capitals are one topic at the
// strictest level, spelled the same way whoever is asking. A topic Chronicle
// no longer offers is left out.
func listing(rows []Row) Listing {
	type entry struct {
		name  string
		level Level
	}
	byKey := map[string]entry{}
	for _, r := range rows {
		name := r.Topic
		if !r.Own {
			t, ok := topicByKey(r.Topic)
			if !ok {
				continue
			}
			name = t.Name
		}
		key := strings.ToLower(name)
		e, seen := byKey[key]
		if !seen || name < e.name {
			e.name = name
		}
		e.level = max(e.level, r.Level)
		byKey[key] = e
	}
	out := Listing{No: []string{}, Fade: []string{}}
	for _, e := range byKey {
		switch e.level {
		case No:
			out.No = append(out.No, e.name)
		case Fade:
			out.Fade = append(out.Fade, e.name)
		}
	}
	slices.SortFunc(out.No, byName)
	slices.SortFunc(out.Fade, byName)
	return out
}

// Sees is what these limits add to the Director's list.
func (m *Mine) Sees() Listing {
	var rows []Row
	for _, l := range m.Topics {
		rows = append(rows, Row{Topic: l.Key, Level: l.Level})
	}
	for _, l := range m.Own {
		rows = append(rows, Row{Own: true, Topic: l.Name, Level: l.Level})
	}
	return listing(rows)
}

// cleanTopic makes a member's words one line of visible text. Invisible
// characters are dropped because two topics that look the same would then be
// listed twice.
func cleanTopic(in string) string {
	in = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(in, ""))
	return strings.Join(strings.Fields(in), " ")
}

func (s *service) Set(ctx context.Context, campaignID string, v Viewer, in SetInput) (*SetResult, error) {
	if err := mayHaveOwn(v); err != nil {
		return nil, err
	}
	level, ok := levelNames[in.Level]
	if !ok {
		return nil, apperror.NewValidation("pick Fine, Fade out or Not at all")
	}
	r := Row{Level: level}
	res := &SetResult{}
	switch own := cleanTopic(in.Own); {
	case in.Topic != "" && own == "":
		t, ok := topicByKey(in.Topic)
		if !ok {
			return nil, apperror.NewValidation("that topic is not on the list any more; reload the page")
		}
		r.Topic, res.Key, res.Name = t.Key, t.Key, t.Name
	case in.Topic == "" && own != "":
		if utf8.RuneCountInString(own) > MaxTopic {
			return nil, apperror.NewValidation("keep it under 80 characters")
		}
		// Typing one of the listed topics sets that one.
		if i := slices.IndexFunc(Topics, func(t Topic) bool { return strings.EqualFold(t.Name, own) }); i >= 0 {
			r.Topic, res.Key, res.Name = Topics[i].Key, Topics[i].Key, Topics[i].Name
		} else {
			r.Own, r.Topic, res.Name = true, own, own
		}
	default:
		return nil, apperror.NewValidation("say what the limit is about")
	}
	before, err := s.repo.ListOwn(ctx, campaignID, v.UserID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	if r.Own {
		kept, have := 0, false
		for _, b := range before {
			if b.Own {
				kept++
				if strings.EqualFold(b.Topic, r.Topic) {
					// The same words in other capitals change the limit kept.
					have, r.Topic, res.Name = true, b.Topic, b.Topic
				}
			}
		}
		if level != Fine && !have && kept >= MaxOwn {
			return nil, apperror.NewValidation("you have 30 topics of your own; remove one first")
		}
	}
	if err := s.repo.Set(ctx, campaignID, v.UserID, r); err != nil {
		return nil, apperror.NewInternal(err)
	}
	after, err := s.repo.ListOwn(ctx, campaignID, v.UserID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	res.Sees = listing(after)
	return res, nil
}

func (s *service) Table(ctx context.Context, campaignID string, v Viewer) (*Listing, error) {
	if err := directors(v); err != nil {
		return nil, err
	}
	rows, err := s.repo.Combined(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	l := listing(rows)
	return &l, nil
}

func (s *service) OnlyPlayer(ctx context.Context, campaignID string, v Viewer) (bool, error) {
	if err := mayHaveOwn(v); err != nil {
		return false, err
	}
	return s.alone(ctx, campaignID, v)
}

// alone reports whether no other member could be behind what the caller does
// without a name. A co-DM knows their own limits and never asks for a pause,
// so to a player they are no cover.
func (s *service) alone(ctx context.Context, campaignID string, v Viewer) (bool, error) {
	ids, err := s.repo.OtherMembers(ctx, campaignID)
	if err != nil {
		return false, apperror.NewInternal(err)
	}
	return !slices.ContainsFunc(ids, func(id string) bool {
		return id != v.UserID && (v.Director || !slices.Contains(v.CoDMs, id))
	}), nil
}

func (s *service) AskPause(ctx context.Context, campaignID string, v Viewer) (bool, error) {
	if !v.Member || v.UserID == "" {
		return false, errNotAMember
	}
	if v.Director {
		return false, apperror.NewForbidden("You run this table, so nothing was sent.")
	}
	if !s.asks.allow(campaignID+"/"+v.UserID, s.now()) {
		return false, apperror.NewTooManyRequests("You asked a few times just now. If play doesn’t stop, say “pause” out loud.")
	}
	if err := s.repo.AskPause(ctx, campaignID, s.now()); err != nil {
		return false, apperror.NewInternal(err)
	}
	s.pub.PauseChanged(campaignID)
	only, err := s.alone(ctx, campaignID, v)
	// The ask went out, so a failure here must not read as one that didn't.
	return err == nil && only, nil
}

func (s *service) PauseWaiting(ctx context.Context, campaignID string, v Viewer) (bool, error) {
	if err := directors(v); err != nil {
		return false, err
	}
	yes, err := s.repo.PauseWaiting(ctx, campaignID, s.now().Add(-PauseWindow))
	if err != nil {
		return false, apperror.NewInternal(err)
	}
	return yes, nil
}

func (s *service) SettlePause(ctx context.Context, campaignID string, v Viewer) error {
	if err := directors(v); err != nil {
		return err
	}
	if err := s.repo.SettlePause(ctx, campaignID); err != nil {
		return apperror.NewInternal(err)
	}
	s.pub.PauseChanged(campaignID)
	return nil
}

// askLimiter holds who asked lately in memory only: written down anywhere, it
// would be the record of who asked that this plugin promises not to keep.
type askLimiter struct {
	mu   sync.Mutex
	seen map[string][]time.Time
}

func (l *askLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := now.Add(-askWindow)
	for k, ts := range l.seen {
		ts = slices.DeleteFunc(ts, func(t time.Time) bool { return t.Before(cut) })
		if len(ts) == 0 {
			delete(l.seen, k)
		} else {
			l.seen[k] = ts
		}
	}
	if len(l.seen[key]) >= askBurst {
		return false
	}
	l.seen[key] = append(l.seen[key], now)
	return true
}
