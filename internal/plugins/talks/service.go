package talks

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

const (
	// lasts is how long a talk stays on players' screens when nobody ends it,
	// so one forgotten at the end of a night isn't there at the next.
	lasts = 12 * time.Hour
	// rollingFor is how long a roll that never finished keeps others out.
	rollingFor = 20 * time.Second
)

// Viewer is who asks, from their membership as the request sees it.
type Viewer struct {
	UserID   string
	Name     string
	Director bool
}

// Live is the talk on players' screens: one per campaign.
type Live struct {
	EntityID string `json:"entityId,omitempty"`
	// ShowHidden is the Director's word that players may see the name and
	// picture of a page they can't open.
	ShowHidden bool            `json:"showHidden,omitempty"`
	At         time.Time       `json:"at"`
	Hands      map[string]bool `json:"hands,omitempty"`
}

// Store keeps the documents, one change at a time for each.
type Store interface {
	Sheet(ctx context.Context, campaignID, entityID, systemID string) (json.RawMessage, error)
	ChangeSheet(ctx context.Context, campaignID, entityID, systemID, userID string, fn func(cur json.RawMessage) (gm, public []byte, err error)) error
	Live(ctx context.Context, campaignID, systemID string) (json.RawMessage, error)
	ChangeLive(ctx context.Context, campaignID, systemID, userID string, fn func(cur json.RawMessage) ([]byte, error)) error
}

// RulesSource gives the campaign's negotiation rules; ok is false when its game
// system has none.
type RulesSource interface {
	Rules(ctx context.Context, campaignID string) (r *Rules, ok bool)
}

// Page is an NPC's page as a talk uses it.
type Page struct {
	ID, Name string
	// Picture is the media id of its picture, or "".
	Picture string
	// Players is true when any player can open the page.
	Players bool
}

// Pages reads pages. Page reports a NotFound error for one that is not a live
// page of the campaign.
type Pages interface {
	Page(ctx context.Context, campaignID, entityID string) (Page, error)
	// MayOpen says whether this viewer can open the page.
	MayOpen(ctx context.Context, campaignID, entityID string, v Viewer) bool
}

// Hero is a player's hero. Owner is the member who rolls for it.
type Hero struct {
	ID, Name, Owner string
	// Directs is true when Owner runs the game too, so they roll at the table.
	Directs bool
}

// HeroStat is a characteristic with the hero's number; Value is nil when the
// sheet has none.
type HeroStat struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value *int   `json:"value"`
}

// HeroSkill is a skill on the hero's sheet. Talking is true for one made for
// talking, which is offered first.
type HeroSkill struct {
	Name    string `json:"name"`
	Talking bool   `json:"talking"`
}

// Heroes reads the campaign's heroes and their sheets.
type Heroes interface {
	List(ctx context.Context, campaignID string) ([]Hero, error)
	// Sheet reads a hero its owner asks about, as that owner may see it.
	Sheet(ctx context.Context, campaignID, ownerID, heroID string) (stats []HeroStat, skills []HeroSkill, err error)
}

// Roller makes the roll on the server, in the roll log, for the owner's hero.
type Roller interface {
	Roll(ctx context.Context, campaignID string, v Viewer, heroID, stat string, bonus int) (Made, error)
}

// Made is a roll as it landed.
type Made struct {
	Dice      []int
	StatLabel string
	StatValue int
	Total     int
	// Natural is the dice alone.
	Natural int
}

// Pauses says whether the table is paused; while it is, no one rolls or raises
// a hand. Optional.
type Pauses interface {
	Paused(ctx context.Context, campaignID string) (bool, error)
}

// Publisher tells open pages to read the talk again. It carries nothing.
type Publisher interface {
	// Changed reaches every member's browser, or the Directors' only.
	Changed(campaignID string, everyone bool)
}

// Deps are what the service is built over. Pauses, Publisher and Roller may be
// nil.
type Deps struct {
	Store     Store
	Rules     RulesSource
	Pages     Pages
	Heroes    Heroes
	Roller    Roller
	Pauses    Pauses
	Publisher Publisher
	Now       func() time.Time
}

// Service is the talk's rules: who may do what, and what each person is told.
type Service struct{ d Deps }

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Service{d: d}
}

func errNoRules() error {
	return apperror.NewNotFound("This campaign's game system has no rules for a talk.")
}
func errNotFound() error { return apperror.NewNotFound("page not found") }
func errStale() error {
	return apperror.NewConflict("Something changed a moment ago, so this wasn't counted. Have a look and try again.")
}

// errAskGone is the answer to a second press, and to a hero who wasn't asked.
func errAskGone() error {
	return apperror.NewConflict("There is no roll waiting for you. It may have been made already, or taken back.")
}

func (s *Service) rules(ctx context.Context, campaignID string) (*Rules, error) {
	r, ok := s.d.Rules.Rules(ctx, campaignID)
	if !ok || r == nil {
		return nil, errNoRules()
	}
	return r, nil
}

// live is the talk that is on, or nil.
func (s *Service) live(ctx context.Context, campaignID string, r *Rules) (*Live, error) {
	raw, err := s.d.Store.Live(ctx, campaignID, r.SystemID)
	if err != nil {
		return nil, err
	}
	return s.liveOf(raw), nil
}

func (s *Service) liveOf(raw json.RawMessage) *Live {
	var l Live
	if len(raw) == 0 || json.Unmarshal(raw, &l) != nil || l.EntityID == "" || s.d.Now().Sub(l.At) > lasts {
		return nil
	}
	return &l
}

func (s *Service) sheet(ctx context.Context, campaignID, entityID string, r *Rules) (Sheet, error) {
	raw, err := s.d.Store.Sheet(ctx, campaignID, entityID, r.SystemID)
	if err != nil {
		return Sheet{}, err
	}
	return readSheet(r, raw), nil
}

// changeSheet edits the NPC's document in one locked step.
func (s *Service) changeSheet(ctx context.Context, campaignID, entityID, userID string, r *Rules, fn func(*Sheet) error) (Sheet, error) {
	var out Sheet
	err := s.d.Store.ChangeSheet(ctx, campaignID, entityID, r.SystemID, userID, func(cur json.RawMessage) ([]byte, []byte, error) {
		sh := readSheet(r, cur)
		sh.Shown = false
		if err := fn(&sh); err != nil {
			return nil, nil, err
		}
		sh.Talk.Rev++
		gm, err := json.Marshal(sh)
		if err != nil {
			return nil, nil, apperror.NewInternal(err)
		}
		pub, err := json.Marshal(sh.public(r))
		if err != nil {
			return nil, nil, apperror.NewInternal(err)
		}
		out = sh
		return gm, pub, nil
	})
	return out, err
}

func (s *Service) changed(campaignID string, everyone bool) {
	if s.d.Publisher != nil {
		s.d.Publisher.Changed(campaignID, everyone)
	}
}

func (s *Service) paused(ctx context.Context, campaignID string) bool {
	if s.d.Pauses == nil {
		return false
	}
	on, err := s.d.Pauses.Paused(ctx, campaignID)
	if err != nil {
		slog.Warn("talks: cannot tell whether the table is paused", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return false
	}
	return on
}

func errPaused() error {
	return apperror.NewConflict("The table is paused. This waits until the Director carries on.")
}

func (s *Service) hero(ctx context.Context, campaignID, heroID string) (Hero, error) {
	heroes, err := s.d.Heroes.List(ctx, campaignID)
	if err != nil {
		return Hero{}, err
	}
	for _, h := range heroes {
		if h.ID == heroID {
			return h, nil
		}
	}
	return Hero{}, apperror.NewValidation("Pick the hero who is speaking.")
}

// Start puts the NPC on players' screens. A page players can't open needs
// showHidden, the Director's word that its name and picture may be seen.
func (s *Service) Start(ctx context.Context, campaignID, entityID string, v Viewer, showHidden bool) (*DirectorView, error) {
	r, p, err := s.directorPage(ctx, campaignID, entityID, v)
	if err != nil {
		return nil, err
	}
	if !p.Players && !showHidden {
		return nil, apperror.NewConflict("Players can't open this page. Say first that they may see its name and picture.")
	}
	was, err := s.live(ctx, campaignID, r)
	if err != nil {
		return nil, err
	}
	if was != nil && was.EntityID != entityID {
		s.dropAsk(ctx, campaignID, was.EntityID, v.UserID, r)
	}
	err = s.d.Store.ChangeLive(ctx, campaignID, r.SystemID, v.UserID, func(json.RawMessage) ([]byte, error) {
		return json.Marshal(Live{EntityID: entityID, ShowHidden: showHidden, At: s.d.Now().UTC()})
	})
	if err != nil {
		return nil, err
	}
	s.changed(campaignID, true)
	return s.Director(ctx, campaignID, entityID, v)
}

// End takes the talk off players' screens. The NPC keeps their numbers.
func (s *Service) End(ctx context.Context, campaignID string, v Viewer) error {
	if !v.Director {
		return errNotFound()
	}
	r, err := s.rules(ctx, campaignID)
	if err != nil {
		return err
	}
	var was *Live
	err = s.d.Store.ChangeLive(ctx, campaignID, r.SystemID, v.UserID, func(cur json.RawMessage) ([]byte, error) {
		was = s.liveOf(cur)
		return []byte("{}"), nil
	})
	if err != nil {
		return err
	}
	if was != nil {
		s.dropAsk(ctx, campaignID, was.EntityID, v.UserID, r)
	}
	s.changed(campaignID, true)
	return nil
}

// dropAsk forgets a roll nobody can make any more. A page deleted meanwhile has
// none to forget.
func (s *Service) dropAsk(ctx context.Context, campaignID, entityID, userID string, r *Rules) {
	if sh, err := s.sheet(ctx, campaignID, entityID, r); err != nil || sh.Talk.Ask == nil {
		return
	}
	if _, err := s.changeSheet(ctx, campaignID, entityID, userID, r, func(sh *Sheet) error { sh.Talk.Ask = nil; return nil }); err != nil {
		slog.Warn("talks: a waiting roll was not taken back", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// Act is one thing the Director does. Rev is the Rev of the view it was done
// from.
type Act struct {
	Rev  int    `json:"rev"`
	Do   string `json:"do"`
	Hero string `json:"hero"`
	Pick string `json:"pick"`
	// Tier is the row a roll at the table landed on.
	Tier    int    `json:"tier"`
	Natural bool   `json:"natural"`
	Same    bool   `json:"same"`
	Great   bool   `json:"great"`
	As      string `json:"as"`
	Number  int    `json:"number"`
	Known   bool   `json:"known"`
}

// Do makes one change for the Director and returns what they now see.
func (s *Service) Do(ctx context.Context, campaignID, entityID string, v Viewer, a Act) (*DirectorView, error) {
	r, _, err := s.directorPage(ctx, campaignID, entityID, v)
	if err != nil {
		return nil, err
	}
	var hero Hero
	if a.Do == "argue" || a.Do == "ask" {
		if hero, err = s.hero(ctx, campaignID, a.Hero); err != nil {
			return nil, err
		}
	}
	if a.Do == "ask" {
		if err := s.mayAsk(ctx, campaignID, entityID, r, hero); err != nil {
			return nil, err
		}
	}
	now := s.d.Now()
	_, err = s.changeSheet(ctx, campaignID, entityID, v.UserID, r, func(sh *Sheet) error {
		if sh.Talk.Rev != a.Rev {
			return errStale()
		}
		// Whatever the Director does next, the roll they were waiting for is
		// about a talk that has moved on.
		sh.Talk.Ask = nil
		switch a.Do {
		case "argue":
			return sh.argue(r, argument{hero: hero.ID, heroName: hero.Name, pick: a.Pick, tier: a.Tier, natural: a.Natural, same: a.Same, great: a.Great}, now)
		case "ask":
			return sh.ask(hero, a.Pick)
		case "unask":
			return nil
		case "lie":
			return sh.lie(r, now)
		case "undo":
			return sh.undo(r)
		case "tell":
			return sh.tell(a.Pick, a.Known)
		case "set":
			return sh.set(r, a.Pick, a.As)
		case "attitude":
			if sh.begun() {
				return apperror.NewConflict("The talk has begun. Start over to change how they feel about the heroes.")
			}
			sh.start(r, a.Pick, sh.Speakers)
			return nil
		case "over":
			sh.start(r, sh.Attitude, sh.Speakers)
			sh.Found = Found{Motivations: []string{}, Pitfalls: []string{}}
			return nil
		case "speakers":
			return sh.speak(r, a.Number, now)
		case "interest", "patience":
			return sh.byHand(r, a.Do, a.Number, now)
		}
		return apperror.NewValidation("That isn't something a talk can do.")
	})
	if err != nil {
		return nil, err
	}
	if a.Do == "argue" || a.Do == "ask" {
		s.lowerHand(ctx, campaignID, v.UserID, r, hero.ID)
	}
	// What moves an NPC is the Director's until they tell it, and so is that
	// it was changed.
	s.changed(campaignID, a.Do != "set")
	return s.Director(ctx, campaignID, entityID, v)
}

func (s *Service) mayAsk(ctx context.Context, campaignID, entityID string, r *Rules, h Hero) error {
	l, err := s.live(ctx, campaignID, r)
	if err != nil {
		return err
	}
	if l == nil || l.EntityID != entityID {
		return apperror.NewConflict("Start the talk first, so the roll has a screen to land on. Or tap the row a roll at the table landed on.")
	}
	if h.Owner == "" || h.Directs {
		return apperror.NewConflict("No player rolls for " + h.Name + ". Roll at the table and tap the row it landed on.")
	}
	return nil
}

func (sh *Sheet) ask(h Hero, pick string) error {
	kind, ok := sh.kindOf(pick)
	switch {
	case sh.Over:
		return apperror.NewConflict("The talk has already ended.")
	case !ok || !needsRoll(kind):
		return apperror.NewValidation("This needs no roll.")
	case kind == kindRead && sh.Talk.Read:
		return apperror.NewConflict("They have to make an argument before anyone can try to read them again.")
	}
	sh.Talk.Ask = &Ask{ID: uuid.NewString(), Hero: h.ID, HeroName: clip(h.Name, nameMax), Owner: h.Owner, Pick: pick}
	return nil
}

func (s *Service) lowerHand(ctx context.Context, campaignID, userID string, r *Rules, heroID string) {
	if l, err := s.live(ctx, campaignID, r); err != nil || l == nil || !l.Hands[heroID] {
		return
	}
	if err := s.setHand(ctx, campaignID, userID, r, heroID, false); err != nil {
		slog.Warn("talks: a hand stayed up", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

func (s *Service) setHand(ctx context.Context, campaignID, userID string, r *Rules, heroID string, up bool) error {
	return s.d.Store.ChangeLive(ctx, campaignID, r.SystemID, userID, func(cur json.RawMessage) ([]byte, error) {
		l := s.liveOf(cur)
		if l == nil {
			return nil, apperror.NewConflict("The talk is over.")
		}
		if l.Hands == nil {
			l.Hands = map[string]bool{}
		}
		if up {
			l.Hands[heroID] = true
		} else {
			delete(l.Hands, heroID)
		}
		return json.Marshal(l)
	})
}

// Hand raises or lowers a hero's hand, for the player who owns the hero.
func (s *Service) Hand(ctx context.Context, campaignID string, v Viewer, heroID string, up bool) (*PlayerView, error) {
	r, err := s.rules(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if up && s.paused(ctx, campaignID) {
		return nil, errPaused()
	}
	h, err := s.hero(ctx, campaignID, heroID)
	if err != nil || v.UserID == "" || h.Owner != v.UserID {
		return nil, apperror.NewForbidden("You can only raise a hand for your own hero.")
	}
	if err := s.setHand(ctx, campaignID, v.UserID, r, heroID, up); err != nil {
		return nil, err
	}
	s.changed(campaignID, false)
	return s.Player(ctx, campaignID, v)
}

// RollInput is what a player may say about their roll: which ask it answers,
// how the hero argues, and a skill that fits. Never a number.
type RollInput struct {
	Ask   string `json:"ask"`
	Stat  string `json:"stat"`
	Skill string `json:"skill"`
}

// Roll answers the ask with one roll for the hero. The ask is claimed before
// the dice are thrown and spent after, so a second press finds nothing to roll
// for.
func (s *Service) Roll(ctx context.Context, campaignID string, v Viewer, in RollInput) (*RollView, error) {
	r, err := s.rules(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	l, err := s.live(ctx, campaignID, r)
	if err != nil {
		return nil, err
	}
	if l == nil || v.UserID == "" || in.Ask == "" {
		return nil, errAskGone()
	}
	if s.paused(ctx, campaignID) {
		return nil, errPaused()
	}
	sh, err := s.sheet(ctx, campaignID, l.EntityID, r)
	if err != nil {
		return nil, err
	}
	ask := sh.Talk.Ask
	if ask == nil || ask.ID != in.Ask || ask.Owner != v.UserID {
		return nil, errAskGone()
	}
	// The hero may have changed hands since the ask.
	if h, err := s.hero(ctx, campaignID, ask.Hero); err != nil || h.Owner != v.UserID {
		return nil, errAskGone()
	}
	if s.d.Roller == nil {
		return nil, apperror.NewConflict("Rolling isn't available in this campaign right now.")
	}
	if !slices.ContainsFunc(r.Stats, func(x Stat) bool { return x.Key == in.Stat }) {
		return nil, apperror.NewValidation("Pick how your hero argues.")
	}
	bonus, skill := 0, ""
	if in.Skill != "" {
		_, skills, err := s.d.Heroes.Sheet(ctx, campaignID, v.UserID, ask.Hero)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(skills, func(x HeroSkill) bool { return strings.EqualFold(x.Name, in.Skill) })
		if i < 0 {
			return nil, apperror.NewValidation("That skill isn't on your hero's sheet.")
		}
		bonus, skill = r.Skill, skills[i].Name
	}
	claim := uuid.NewString()
	mine := func(sh *Sheet) error {
		if a := sh.Talk.Ask; a == nil || a.ID != in.Ask || a.Owner != v.UserID {
			return errAskGone()
		}
		return nil
	}
	now := s.d.Now().UTC()
	if _, err := s.changeSheet(ctx, campaignID, l.EntityID, v.UserID, r, func(sh *Sheet) error {
		if err := mine(sh); err != nil {
			return err
		}
		if t := sh.Talk.Ask.Rolling; t != nil && now.Sub(*t) < rollingFor {
			return errAskGone()
		}
		sh.Talk.Ask.Rolling, sh.Talk.Ask.Claim = &now, claim
		sh.Talk.Rev-- // holding the dice changes nothing a Director's screen shows
		return nil
	}); err != nil {
		return nil, err
	}
	made, err := s.d.Roller.Roll(ctx, campaignID, v, ask.Hero, in.Stat, bonus)
	if err != nil {
		s.release(ctx, campaignID, l.EntityID, v.UserID, r, claim)
		return nil, err
	}
	var turn Turn
	after, err := s.changeSheet(ctx, campaignID, l.EntityID, v.UserID, r, func(sh *Sheet) error {
		if err := mine(sh); err != nil {
			return err
		}
		if sh.Talk.Ask.Claim != claim {
			return errAskGone()
		}
		a := *sh.Talk.Ask
		sh.Talk.Ask = nil
		err := sh.argue(r, argument{hero: a.Hero, heroName: a.HeroName, pick: a.Pick, tier: r.tierOf(made.Total, made.Natural),
			natural: slices.Contains(r.Natural, made.Natural),
			roll:    &Roll{Dice: made.Dice, Stat: made.StatLabel, StatValue: made.StatValue, Skill: clip(skill, nameMax), SkillValue: bonus, Total: made.Total}}, now)
		if err != nil {
			return err
		}
		turn = sh.Talk.Turns[len(sh.Talk.Turns)-1]
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.changed(campaignID, true)
	talk, err := s.playerView(ctx, campaignID, v, r, l, after)
	if err != nil {
		return nil, err
	}
	return &RollView{Roll: *turn.Roll, Row: turn.Tier, Words: wordsFor(r, short(talk.Name), turn), Talk: *talk}, nil
}

// release lets the ask be rolled again after a roll that failed.
func (s *Service) release(ctx context.Context, campaignID, entityID, userID string, r *Rules, claim string) {
	_, err := s.changeSheet(ctx, campaignID, entityID, userID, r, func(sh *Sheet) error {
		if a := sh.Talk.Ask; a == nil || a.Claim != claim {
			return errAskGone()
		}
		sh.Talk.Ask.Rolling, sh.Talk.Ask.Claim = nil, ""
		sh.Talk.Rev--
		return nil
	})
	if err != nil && apperror.SafeCode(err) >= 500 {
		slog.Warn("talks: a failed roll still holds its ask", slog.String("campaign_id", campaignID), slog.Any("error", fmt.Errorf("release: %w", err)))
	}
}

// directorPage is the gate on everything the Director does: a non-Director
// learns only that there is nothing here.
func (s *Service) directorPage(ctx context.Context, campaignID, entityID string, v Viewer) (*Rules, Page, error) {
	if !v.Director {
		return nil, Page{}, errNotFound()
	}
	r, err := s.rules(ctx, campaignID)
	if err != nil {
		return nil, Page{}, err
	}
	p, err := s.d.Pages.Page(ctx, campaignID, entityID)
	return r, p, err
}

// Picture is the media id of the NPC's picture while their talk is on. It is
// the one way a player gets the picture of a page they can't open.
func (s *Service) Picture(ctx context.Context, campaignID string) (string, error) {
	r, err := s.rules(ctx, campaignID)
	if err != nil {
		return "", err
	}
	l, err := s.live(ctx, campaignID, r)
	if err != nil {
		return "", err
	}
	if l == nil {
		return "", errNotFound()
	}
	p, ok := s.shown(ctx, campaignID, l)
	if !ok || p.Picture == "" {
		return "", errNotFound()
	}
	return p.Picture, nil
}

// DirectorPicture is the media id of the NPC's picture, for a Director, whether
// or not a talk is on.
func (s *Service) DirectorPicture(ctx context.Context, campaignID, entityID string, v Viewer) (string, error) {
	_, p, err := s.directorPage(ctx, campaignID, entityID, v)
	if err != nil {
		return "", err
	}
	if p.Picture == "" {
		return "", errNotFound()
	}
	return p.Picture, nil
}

// shown is the talk's page, and false when it is gone or was hidden after the
// talk began without the Director's word.
func (s *Service) shown(ctx context.Context, campaignID string, l *Live) (Page, bool) {
	p, err := s.d.Pages.Page(ctx, campaignID, l.EntityID)
	if err != nil {
		return Page{}, false
	}
	return p, p.Players || l.ShowHidden
}

// LiveEntity is the page of the talk that is on, or "", for a Director.
func (s *Service) LiveEntity(ctx context.Context, campaignID string, v Viewer) (string, error) {
	r, ok := s.d.Rules.Rules(ctx, campaignID)
	if !ok || r == nil || !v.Director {
		return "", nil
	}
	l, err := s.live(ctx, campaignID, r)
	if err != nil || l == nil {
		return "", err
	}
	if _, err := s.d.Pages.Page(ctx, campaignID, l.EntityID); err != nil {
		return "", nil
	}
	return l.EntityID, nil
}
