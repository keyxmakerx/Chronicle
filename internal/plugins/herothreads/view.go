package herothreads

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Link is a page the reader can open now.
type Link struct {
	ID   string
	Name string
	Href string
}

// PlayerThread is all a hero's player is ever given about a thread.
type PlayerThread struct {
	ID   int64
	Body string
	// About is nil when there is no page, or this reader can't open it.
	About   *Link
	Settled bool
}

// PlayerView is the block for the hero's own player. It has no field for a
// count, a day, a plan or a followed page, so none can reach them.
type PlayerView struct {
	CampaignID string
	HeroID     string
	Threads    []PlayerThread
}

// DMThread is a thread as a Director reads it.
type DMThread struct {
	PlayerThread
	Follows []Link
	// State says how long it has been, in words that follow a colon.
	State string
	// Quiet marks one worth a nudge.
	Quiet bool
	// Planned is set while the night it was planned for is still ahead.
	Planned bool
	// CanMark offers "It came up".
	CanMark bool
	// Was is the day it last came up before now, for Undo.
	Was string

	nights int
}

// HeroView is a hero's threads for a Director, on its page or the DM Screen.
type HeroView struct {
	CampaignID string
	HeroID     string
	// PlayerName is "" while nobody has claimed the hero.
	PlayerName string
	Claimed    bool
	Threads    []DMThread
	// Next is the night "Plan it" plans for; nil when none is planned.
	Next *PlannedNight
}

func open[T any](list []T, settled func(T) bool, want bool) []T {
	var out []T
	for _, t := range list {
		if settled(t) == want {
			out = append(out, t)
		}
	}
	return out
}

func (v *PlayerView) split(settled bool) []PlayerThread {
	return open(v.Threads, func(t PlayerThread) bool { return t.Settled }, settled)
}

func (v *HeroView) split(settled bool) []DMThread {
	return open(v.Threads, func(t DMThread) bool { return t.Settled }, settled)
}

// Lead is the thread that shows while the hero is folded: the quietest worth a
// nudge, else a planned one, else the one left alone the longest.
func (v *HeroView) Lead() *DMThread {
	rank := func(t DMThread) int {
		switch {
		case t.Quiet:
			return 2
		case t.Planned:
			return 1
		}
		return 0
	}
	list := v.split(false)
	var best *DMThread
	for i := range list {
		t := &list[i]
		if best == nil || rank(*t) > rank(*best) || rank(*t) == rank(*best) && t.nights > best.nights {
			best = t
		}
	}
	return best
}

// dayWords turns a stored date into short words, as in "Fri 9 Oct".
func dayWords(date string) string {
	if t, err := time.Parse(day, date); err == nil {
		return t.Format("Mon 2 Jan")
	}
	return date
}

func sentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// next is the soonest planned night that has not started.
func next(planned []PlannedNight) *PlannedNight {
	for i := range planned {
		if planned[i].Next {
			return &planned[i]
		}
	}
	return nil
}

// record is what the nights say, read once for a whole card.
type record struct {
	today   string
	played  []PlayedNight
	planned []PlannedNight
	seen    map[string]string
}

func (s *service) record(ctx context.Context, campaignID string, threads []Thread) (*record, error) {
	r := &record{today: s.today()}
	if s.nights == nil {
		return r, nil
	}
	var ids []string
	for _, t := range threads {
		ids = append(ids, t.pages()...)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	var err error
	if r.played, err = s.nights.Played(ctx, campaignID); err != nil {
		return nil, internal(err)
	}
	if r.planned, err = s.nights.Planned(ctx, campaignID, s.now()); err != nil {
		return nil, internal(err)
	}
	if len(ids) > 0 {
		if r.seen, err = s.nights.LastSeen(ctx, campaignID, ids); err != nil {
			return nil, internal(err)
		}
	}
	return r, nil
}

// pages are the ones that count as the thread coming up.
func (t Thread) pages() []string {
	if t.AboutID == "" {
		return t.Follows
	}
	return append([]string{t.AboutID}, t.Follows...)
}

// plannedFor finds the night a thread is planned for among those still
// planned, so a cancelled, deleted or played one ends the plan. A one-off night
// that moved is followed. A repeating one is looked up by its day as well,
// because marking a night played gives the later ones another session.
func (r *record) plannedFor(t Thread) string {
	if t.PlanDate == "" {
		return ""
	}
	for _, n := range r.planned {
		if n.SessionID == t.PlanSession && (n.OneOff || n.Date == t.PlanDate) {
			return n.Date
		}
	}
	for _, n := range r.planned {
		if !n.OneOff && n.Date == t.PlanDate {
			return n.Date
		}
	}
	return ""
}

// lastUp is the day a thread last came up: a Director's word for it, or a
// record of the party seeing a page it follows. "" when it never has.
func (r *record) lastUp(t Thread) string {
	last := t.CameUpOn
	for _, id := range t.pages() {
		// Seen before the thread was written says nothing about the thread.
		if d := r.seen[id]; d > last && d >= t.WrittenOn {
			last = d
		}
	}
	return last
}

// judge fills in how a thread stands. Only played nights the hero's player
// didn't miss count, from the day after it last came up, or was written.
func (r *record) judge(t Thread, playerID string, out *DMThread) {
	last := r.lastUp(t)
	from := max(last, t.WrittenOn)
	latest := ""
	for _, n := range r.played {
		latest = max(latest, n.Date)
		if n.Date > from && !n.Missed[playerID] {
			out.nights++
		}
	}
	out.Was = t.CameUpOn
	plan := r.plannedFor(t)
	switch {
	case plan != "" && last < plan:
		out.Planned = true
		out.State = "planned for " + dayWords(plan)
		out.CanMark = plan <= r.today
		return
	case out.nights == 1:
		out.State = "quiet for 1 night"
	case out.nights > 1:
		out.State = fmt.Sprintf("quiet for %d nights", out.nights)
	case last == "":
		out.State = "not come up yet"
	case last >= latest:
		out.State = "came up last game"
	default:
		out.State = "came up on " + dayWords(last)
	}
	out.Quiet = out.nights >= QuietAfter
	out.CanMark = out.nights > 0 || last == ""
}

func href(campaignID, id string) string { return "/campaigns/" + campaignID + "/entities/" + id }

// links names the pages this reader can open, dropping the rest.
func links(campaignID string, ids []string, names map[string]string) []Link {
	var out []Link
	for _, id := range ids {
		if n, ok := names[id]; ok {
			out = append(out, Link{ID: id, Name: n, Href: href(campaignID, id)})
		}
	}
	return out
}

func playerThread(campaignID string, t Thread, names map[string]string) PlayerThread {
	p := PlayerThread{ID: t.ID, Body: t.Body, Settled: t.Settled}
	if l := links(campaignID, []string{t.AboutID}, names); len(l) > 0 {
		p.About = &l[0]
	}
	return p
}

// names reads the page names this reader may see for these threads. all adds
// the Directors' followed pages.
func (s *service) names(ctx context.Context, campaignID string, threads []Thread, v Viewer, all bool) (map[string]string, error) {
	var ids []string
	for _, t := range threads {
		if t.AboutID != "" {
			ids = append(ids, t.AboutID)
		}
		if all {
			ids = append(ids, t.Follows...)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	out, err := s.pages.Openable(ctx, campaignID, ids, v)
	if err != nil {
		return nil, internal(err)
	}
	return out, nil
}

func (s *service) Party(ctx context.Context, campaignID string, v Viewer) (map[string]*HeroView, bool, error) {
	if !v.Director {
		return nil, false, notFound()
	}
	on, err := s.on.On(ctx, campaignID)
	if err != nil {
		return nil, false, internal(err)
	}
	if !on {
		return nil, false, nil
	}
	threads, err := s.repo.All(ctx, campaignID)
	if err != nil {
		return nil, false, internal(err)
	}
	by := map[string][]Thread{}
	for _, t := range threads {
		if !t.Settled {
			by[t.HeroID] = append(by[t.HeroID], t)
		}
	}
	out := map[string]*HeroView{}
	if len(by) == 0 {
		return out, true, nil
	}
	rec, err := s.record(ctx, campaignID, threads)
	if err != nil {
		return nil, false, err
	}
	names, err := s.names(ctx, campaignID, threads, v, true)
	if err != nil {
		return nil, false, err
	}
	for id, list := range by {
		h, ok, err := s.pages.Hero(ctx, campaignID, id)
		if err != nil {
			return nil, false, internal(err)
		}
		if ok {
			out[id] = heroView(campaignID, h, list, rec, names)
		}
	}
	return out, true, nil
}

func heroView(campaignID string, h Hero, threads []Thread, rec *record, names map[string]string) *HeroView {
	v := &HeroView{CampaignID: campaignID, HeroID: h.ID, PlayerName: h.PlayerName, Claimed: h.PlayerID != "", Next: next(rec.planned)}
	for _, t := range threads {
		d := DMThread{PlayerThread: playerThread(campaignID, t, names), Follows: links(campaignID, t.Follows, names)}
		if !t.Settled {
			rec.judge(t, h.PlayerID, &d)
		}
		v.Threads = append(v.Threads, d)
	}
	return v
}

func (s *service) OnPage(ctx context.Context, campaignID, heroID string, v Viewer) (*PlayerView, *HeroView, bool, error) {
	on, err := s.on.On(ctx, campaignID)
	if err != nil {
		return nil, nil, false, internal(err)
	}
	if !on {
		return nil, nil, false, nil
	}
	h, err := s.hero(ctx, campaignID, heroID, v)
	if err != nil {
		if isNotFound(err) {
			return nil, nil, false, nil
		}
		return nil, nil, false, err
	}
	threads, err := s.repo.ForHero(ctx, campaignID, heroID)
	if err != nil {
		return nil, nil, false, internal(err)
	}
	names, err := s.names(ctx, campaignID, threads, v, v.Director)
	if err != nil {
		return nil, nil, false, err
	}
	if !v.Director {
		mine := &PlayerView{CampaignID: campaignID, HeroID: heroID}
		for _, t := range threads {
			mine.Threads = append(mine.Threads, playerThread(campaignID, t, names))
		}
		return mine, nil, true, nil
	}
	// The block sits on a whole category, so a page that is nobody's hero
	// stays clear of it.
	if h.PlayerID == "" && !h.Playable && len(threads) == 0 {
		return nil, nil, false, nil
	}
	rec, err := s.record(ctx, campaignID, threads)
	if err != nil {
		return nil, nil, false, err
	}
	return nil, heroView(campaignID, h, threads, rec, names), true, nil
}
