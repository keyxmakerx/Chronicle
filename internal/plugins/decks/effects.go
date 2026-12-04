package decks

// effects.go is "cards that say what they do": a card carries up to four
// effects, playing it from a hero's hand applies them to that hero's sheet, and
// the play is recorded so it can be undone once. Decks imports no other plugin:
// the sheet it needs is HeroSheet, declared here and implemented in
// internal/app over the entities service.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
)

// Effect kinds.
const (
	EffectNumber    = "number"
	EffectCondition = "condition"
	// EffectBend is a fate card's one effect: it bends a roll beside the dice
	// (see bend.go) and touches no sheet field.
	EffectBend = "bend"
)

// How a bend bends a roll. The rolls side decides the result; these are only
// the words a card may carry.
const (
	BendEdge   = "edge"
	BendReroll = "reroll"
)

// bendHows is every way a card may bend, in one list so the decoder, the
// checker and their messages agree.
var bendHows = []string{BendEdge, BendReroll}

// bendAloneWords is what a Director is told when a bend is mixed with another
// effect: a fate card does one thing.
const bendAloneWords = "a fate card does one thing, it bends a roll; take its other effects off or make a second card"

// Limits on a card's effects.
const (
	MaxEffects  = 4
	MaxEffectBy = 999
)

// effectWindow is how long a play stays on the sheet's marks and can be
// undone from them.
const effectWindow = 12 * time.Hour

// effectListLimit is how many plays a hero's marks show; one more is read so
// the reply can say the list was cut.
const effectListLimit = 50

// effectsBudget bounds the sheet work after a move has committed. It runs on a
// context cut loose from the request, so a player closing the tab mid-play
// cannot leave a played card with half its effects.
const effectsBudget = 10 * time.Second

// ActUndo is the log line for a card an undo returned to a hero's hand.
const ActUndo = "undone"

// Effect is one thing a card does to the hero it is played for.
type Effect struct {
	Kind string `json:"kind"`
	// Field is a play field of the campaign's character sheet; a bend has none.
	Field string `json:"field,omitempty"`
	// By is the whole amount a number effect moves the field by, never 0.
	By int `json:"by,omitempty"`
	// Value is the condition a condition effect puts on.
	Value string `json:"value,omitempty"`
	// Label is the field's name on the sheet, filled by the server when the
	// effect is saved so a face can say it without asking the sheet. A value
	// sent in a request is ignored.
	Label string `json:"label,omitempty"`
	// How is how a bend bends a roll: "edge" or "reroll".
	How string `json:"how,omitempty"`
}

// EffectList is a card's effects as they arrive in a request. Its decoder
// refuses an unknown kind or key by name, so a typo is never stored as an
// effect that quietly does nothing; the sheet is checked by checkEffects.
type EffectList []Effect

// UnmarshalJSON accepts a list of effects, and null or [] for none.
func (l *EffectList) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		*l = nil
		return nil
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(b, &items); err != nil {
		return errInvalid("a card's effects must be a list")
	}
	if len(items) > MaxEffects {
		return errInvalid(fmt.Sprintf("a card can have at most %d effects", MaxEffects))
	}
	out := make(EffectList, 0, len(items))
	for i, item := range items {
		n := i + 1
		var e Effect
		for k := range item {
			switch k {
			case "kind", "field", "by", "value", "label", "how":
			default:
				return errInvalid(fmt.Sprintf("effect %d has an unknown key %q", n, k))
			}
		}
		if err := json.Unmarshal(item["kind"], &e.Kind); err != nil || (e.Kind != EffectNumber && e.Kind != EffectCondition && e.Kind != EffectBend) {
			return errInvalid(fmt.Sprintf(`effect %d needs a "kind" of "number", "condition" or "bend"`, n))
		}
		if e.Kind == EffectBend {
			if err := decodeBend(n, item, &e); err != nil {
				return err
			}
			out = append(out, e)
			continue
		}
		if _, ok := item["how"]; ok {
			return errInvalid(fmt.Sprintf(`effect %d: only a bend has a "how"`, n))
		}
		if err := json.Unmarshal(item["field"], &e.Field); err != nil || e.Field == "" {
			return errInvalid(fmt.Sprintf(`effect %d needs a "field"`, n))
		}
		if _, ok := item["by"]; ok && e.Kind == EffectCondition {
			return errInvalid(fmt.Sprintf(`effect %d: a condition has no "by"`, n))
		}
		if _, ok := item["value"]; ok && e.Kind == EffectNumber {
			return errInvalid(fmt.Sprintf(`effect %d: a number has no "value"`, n))
		}
		if raw, ok := item["by"]; ok {
			var by float64
			if err := json.Unmarshal(raw, &by); err != nil || by != math.Trunc(by) || math.Abs(by) > MaxEffectBy {
				return errInvalid(fmt.Sprintf(`effect %d: "by" must be a whole number between -%d and %d`, n, MaxEffectBy, MaxEffectBy))
			}
			e.By = int(by)
		}
		if raw, ok := item["value"]; ok {
			if err := json.Unmarshal(raw, &e.Value); err != nil {
				return errInvalid(fmt.Sprintf(`effect %d: "value" must be text`, n))
			}
		}
		out = append(out, e)
	}
	if hasBend(out) && len(out) > 1 {
		return errInvalid(bendAloneWords)
	}
	*l = out
	return nil
}

// decodeBend reads a bend's "how". A bend names no sheet field, amount or
// condition, since it touches no sheet.
func decodeBend(n int, item map[string]json.RawMessage, e *Effect) error {
	for _, k := range []string{"field", "by", "value"} {
		if _, ok := item[k]; ok {
			return errInvalid(fmt.Sprintf(`effect %d: a bend has no %q`, n, k))
		}
	}
	if err := json.Unmarshal(item["how"], &e.How); err != nil || !contains(bendHows, e.How) {
		return errInvalid(fmt.Sprintf(`effect %d: a bend's "how" must be "edge" or "reroll"`, n))
	}
	return nil
}

// hasBend is whether any effect is a bend.
func hasBend(e []Effect) bool {
	for _, x := range e {
		if x.Kind == EffectBend {
			return true
		}
	}
	return false
}

// bendOf is a card's bend: its one effect, when that is a bend. A card with
// stored effects that mix a bend with others (written some way that skipped
// the checks) is not a fate card, so it plays as the plain effects it has.
func bendOf(card Card) (Effect, bool) {
	if len(card.Effects) == 1 && card.Effects[0].Kind == EffectBend {
		return card.Effects[0], true
	}
	return Effect{}, false
}

func effectsOrEmpty(e []Effect) []Effect {
	if e == nil {
		return []Effect{}
	}
	return e
}

// encodeEffects is the stored text, "" for none.
func encodeEffects(e []Effect) string {
	if len(e) == 0 {
		return ""
	}
	b, err := json.Marshal(e)
	if err != nil {
		return ""
	}
	return string(b)
}

// decodeEffects reads a stored list. One that no longer parses reads as none:
// the card then does nothing when played, which never moves a number a
// Director did not choose, and listing a deck is never refused over it. The
// save path is strict and cannot write one.
func decodeEffects(stored string) []Effect {
	if stored == "" {
		return nil
	}
	var out []Effect
	if err := json.Unmarshal([]byte(stored), &out); err != nil {
		return nil
	}
	if len(out) > MaxEffects {
		out = out[:MaxEffects]
	}
	return out
}

// PlayField is a field of the character sheet that a card's effect may name.
type PlayField struct {
	Key   string
	Label string
	// Kind is the play block's kind: counter, resource or conditions.
	Kind string
	// Options are the values a conditions field allows.
	Options  []string
	Min, Max *float64
}

// Applied is what one effect did to one hero's sheet, enough to take it back.
type Applied struct {
	Kind  string `json:"kind"`
	Field string `json:"field"`
	Label string `json:"label"`
	// From and To are a number's value before and after the clamp.
	From float64 `json:"from"`
	To   float64 `json:"to"`
	// Condition is what a condition effect put on; Already says it was on
	// before, so an undo leaves it.
	Condition string `json:"condition,omitempty"`
	Already   bool   `json:"already,omitempty"`
}

// HeroSheet is the part of a character sheet that effects need. It is owned
// here and implemented in internal/app over the entities service, so decks
// never imports another plugin. Without one no effect can be saved and a play
// applies nothing.
type HeroSheet interface {
	// PlayFields lists the character category's fields a card may name: play
	// blocks of kind counter, resource or conditions that are not the GM's.
	PlayFields(ctx context.Context, campaignID string) ([]PlayField, error)
	// Apply puts the effects on the hero's sheet, all or nothing, numbers
	// clamped to the field's min and max. A hero that is not a character page
	// of this campaign is refused.
	Apply(ctx context.Context, campaignID, heroID string, effects []Effect) ([]Applied, error)
	// Undo takes an earlier Apply back from the sheet as it is now and says
	// what it did.
	Undo(ctx context.Context, campaignID, heroID string, applied []Applied) ([]Applied, error)
}

// WithHeroSheet sets the character sheet effects read and change.
func WithHeroSheet(h HeroSheet) Option { return func(s *service) { s.sheet = h } }

// WithEffectPlays sets where plays of effects are recorded. Without it a play
// applies nothing, since a play that cannot be undone is never made.
func WithEffectPlays(r EffectPlays) Option { return func(s *service) { s.effects = r } }

// EffectPlay is one recorded play of a card with effects.
type EffectPlay struct {
	ID         string
	CampaignID string
	DeckID     string
	CardID     string
	CardName   string
	CopyID     string
	HeroID     string
	Applied    []Applied
	// LeftZone and LeftHolderEntityID are where the play put the copy.
	LeftZone           string
	LeftHolderEntityID string
	PlayedBy           string
	CreatedAt          time.Time
	UndoneAt           *time.Time
	UndoneBy           string
}

// EffectPlays stores plays of effects.
type EffectPlays interface {
	Record(ctx context.Context, p EffectPlay) error
	Get(ctx context.Context, campaignID, id string) (EffectPlay, bool, error)
	// Claim marks a play undone if it is not already; false is a lost race.
	Claim(ctx context.Context, campaignID, id, userID string) (bool, error)
	// Release takes a claim back, for an undo whose sheet change failed.
	Release(ctx context.Context, campaignID, id string) error
	// List is a hero's plays within the last d, newest first, not undone.
	List(ctx context.Context, campaignID, heroID string, within time.Duration) ([]EffectPlay, error)
	// ForCopy is the newest play of a copy within the last d, undone or not.
	ForCopy(ctx context.Context, campaignID, copyID string, within time.Duration) (EffectPlay, bool, error)
}

// EffectLine is one line of what a play did, for the reply and the sheet.
type EffectLine struct {
	Field string `json:"field"`
	Label string `json:"label"`
	// From and To are present on a number line.
	From *float64 `json:"from,omitempty"`
	To   *float64 `json:"to,omitempty"`
	// Condition is present on a condition line; Already says it was on.
	Condition string `json:"condition,omitempty"`
	Already   bool   `json:"already,omitempty"`
}

func linesOf(applied []Applied) []EffectLine {
	out := make([]EffectLine, 0, len(applied))
	for _, a := range applied {
		l := EffectLine{Field: a.Field, Label: a.Label}
		if a.Kind == EffectCondition {
			l.Condition, l.Already = a.Condition, a.Already
		} else {
			from, to := a.From, a.To
			l.From, l.To = &from, &to
		}
		out = append(out, l)
	}
	return out
}

// EffectReply is what a play's reply says about the card's effects. It is
// present only when effects ran. Failed is a plain sentence when they could
// not be applied; the card is still played and nothing is recorded.
type EffectReply struct {
	ID     string       `json:"id,omitempty"`
	Lines  []EffectLine `json:"lines"`
	Failed string       `json:"failed,omitempty"`
}

// UndoResult is the reply to an undo.
type UndoResult struct {
	Lines []EffectLine `json:"lines"`
	// CardBack is true when the copy was still where the play left it and is
	// back in the hero's hand, face up.
	CardBack bool `json:"cardBack"`
}

// EffectPlayView is one play on a hero's sheet marks.
type EffectPlayView struct {
	ID       string       `json:"id"`
	CardName string       `json:"cardName"`
	Lines    []EffectLine `json:"lines"`
	PlayedBy string       `json:"playedBy,omitempty"`
	PlayedAt time.Time    `json:"playedAt"`
	// CanUndo is whether the viewer may take this play back.
	CanUndo bool `json:"canUndo"`
}

// EffectPlaysReply is a hero's marks. Truncated says more plays exist than
// were listed.
type EffectPlaysReply struct {
	Plays     []EffectPlayView `json:"plays"`
	Truncated bool             `json:"truncated"`
}

// EffectFieldView is one thing on the character sheet a card's effect may
// name, as the card editor offers it.
type EffectFieldView struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Kind is counter or resource (a number effect) or conditions.
	Kind string `json:"kind"`
	// Options are the conditions a conditions field allows.
	Options []string `json:"options"`
}

// EffectFieldsView is what the card editor may offer for a card's effects.
// Available is false when no character sheet is wired, so the editor says
// effects cannot be set here instead of offering nothing.
type EffectFieldsView struct {
	Available  bool              `json:"available"`
	Fields     []EffectFieldView `json:"fields"`
	MaxEffects int               `json:"maxEffects"`
}

// EffectFields lists the sheet's play fields a card may name. It is for
// Directors: the editor is theirs, and a sheet's field names are not a
// player's to read through a card.
func (s *service) EffectFields(ctx context.Context, campaignID string, v Viewer) (EffectFieldsView, error) {
	if err := directorOnly(v); err != nil {
		return EffectFieldsView{}, err
	}
	out := EffectFieldsView{Fields: []EffectFieldView{}, MaxEffects: MaxEffects}
	if s.sheet == nil {
		return out, nil
	}
	fields, err := s.sheet.PlayFields(ctx, campaignID)
	if err != nil {
		return EffectFieldsView{}, apperrorInternal(err)
	}
	out.Available = true
	for _, f := range fields {
		opts := f.Options
		if opts == nil {
			opts = []string{}
		}
		out.Fields = append(out.Fields, EffectFieldView{Key: f.Key, Label: f.Label, Kind: f.Kind, Options: opts})
	}
	return out, nil
}

// checkEffects validates a card's effects against the character sheet and
// returns them normalized, with each field's label filled in. Every writer of
// a card's effects calls it. Its messages are for a Director.
func (s *service) checkEffects(ctx context.Context, campaignID string, in []Effect) ([]Effect, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if len(in) > MaxEffects {
		return nil, errInvalid(fmt.Sprintf("a card can have at most %d effects", MaxEffects))
	}
	// A bend needs no sheet, so it saves even where none is wired.
	if hasBend(in) {
		if len(in) > 1 {
			return nil, errInvalid(bendAloneWords)
		}
		if !contains(bendHows, in[0].How) {
			return nil, errInvalid(`a bend's "how" must be "edge" or "reroll"`)
		}
		return []Effect{{Kind: EffectBend, How: in[0].How}}, nil
	}
	if s.sheet == nil {
		return nil, errInvalid("effects can't be saved on a card here: the character sheet isn't available")
	}
	fields, err := s.sheet.PlayFields(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	byKey := make(map[string]PlayField, len(fields))
	for _, f := range fields {
		byKey[f.Key] = f
	}
	out := make([]Effect, 0, len(in))
	seen := map[string]bool{}
	for i, e := range in {
		n := i + 1
		f, ok := byKey[e.Field]
		if !ok {
			return nil, errInvalid(fmt.Sprintf("effect %d: %q is not a field of the character sheet that a card can change", n, e.Field))
		}
		clean := Effect{Kind: e.Kind, Field: f.Key, Label: f.Label}
		switch e.Kind {
		case EffectNumber:
			if f.Kind != "counter" && f.Kind != "resource" {
				return nil, errInvalid(fmt.Sprintf("effect %d: %s is not a number a card can move", n, f.Label))
			}
			if e.By == 0 || e.By < -MaxEffectBy || e.By > MaxEffectBy {
				return nil, errInvalid(fmt.Sprintf("effect %d: the amount must be a whole number from -%d to %d, not 0", n, MaxEffectBy, MaxEffectBy))
			}
			clean.By = e.By
		case EffectCondition:
			if f.Kind != "conditions" {
				return nil, errInvalid(fmt.Sprintf("effect %d: %s is not a list of conditions", n, f.Label))
			}
			if !contains(f.Options, e.Value) {
				return nil, errInvalid(fmt.Sprintf("effect %d: %q is not one of the conditions %s allows", n, e.Value, f.Label))
			}
			clean.Value = e.Value
		default:
			return nil, errInvalid(fmt.Sprintf(`effect %d needs a "kind" of "number", "condition" or "bend"`, n))
		}
		// The same number twice or the same condition twice would unwind in
		// an order the clamps could make differ from the play.
		key := clean.Kind + "\x00" + clean.Field + "\x00" + clean.Value
		if clean.Kind == EffectNumber {
			key = clean.Kind + "\x00" + clean.Field
		}
		if seen[key] {
			return nil, errInvalid(fmt.Sprintf("effect %d repeats an earlier one; combine them", n))
		}
		seen[key] = true
		out = append(out, clean)
	}
	return out, nil
}

// effectsStash carries the reply of an apply made on the Director's behalf by
// the call Asks makes back into this service, so the outer reply can return it.
type effectsStash struct {
	mu    sync.Mutex
	reply *EffectReply
}

type effectsStashKey struct{}

func withEffectsStash(ctx context.Context) (context.Context, *effectsStash) {
	st := &effectsStash{}
	return context.WithValue(ctx, effectsStashKey{}, st), st
}

func stashEffects(ctx context.Context, r *EffectReply) {
	if st, ok := ctx.Value(effectsStashKey{}).(*effectsStash); ok && r != nil {
		st.mu.Lock()
		st.reply = r
		st.mu.Unlock()
	}
}

func (st *effectsStash) get() *EffectReply {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.reply
}

// afterCommit is the context for work that must finish once a move has
// committed: the request's values (the viewer's change source) without its
// cancellation, and a deadline of its own. The change source says the write is
// the player's own play, so their change feed records it.
func afterCommit(ctx context.Context, by Viewer, card string) (context.Context, context.CancelFunc) {
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), effectsBudget)
	actx = changesource.With(actx, changesource.Source{Kind: changesource.KindWeb, UserID: by.UserID, Label: "card: " + card})
	return actx, cancel
}

// effectsRan applies a played card's effects to the hero it left the hand of,
// once the move has committed, and records the play. It returns nil when there
// is nothing to do: no effects, no hero (the party's hand has none), or no
// sheet or store wired. It never fails the move: a refusal or a panic is a
// reply that says so, and nothing is recorded.
func (s *service) effectsRan(ctx context.Context, campaignID string, d Deck, card Card, c Copy, left Place, by Viewer) (reply *EffectReply) {
	if len(card.Effects) == 0 || hasBend(card.Effects) || c.HolderEntityID == "" || s.sheet == nil || s.effects == nil {
		return nil
	}
	failed := func(why string) *EffectReply {
		return &EffectReply{Lines: []EffectLine{}, Failed: "The card was played, but its effects were not applied: " + why}
	}
	defer func() {
		if p := recover(); p != nil {
			slog.Error("decks: applying a card's effects panicked", slog.Any("panic", p), slog.String("campaign_id", campaignID))
			reply = failed("something went wrong. Change the sheet by hand.")
		}
		stashEffects(ctx, reply)
	}()
	actx, cancel := afterCommit(ctx, by, card.Name)
	defer cancel()
	applied, err := s.sheet.Apply(actx, campaignID, c.HolderEntityID, card.Effects)
	if err != nil {
		slog.Warn("decks: a card's effects were not applied", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return failed(sheetRefusal(err))
	}
	p := EffectPlay{ID: uuid.NewString(), CampaignID: campaignID, DeckID: d.ID, CardID: card.ID, CardName: card.Name,
		CopyID: c.ID, HeroID: c.HolderEntityID, Applied: applied, LeftZone: left.Zone, LeftHolderEntityID: left.HolderEntityID,
		PlayedBy: by.UserID}
	if err := s.effects.Record(actx, p); err != nil {
		slog.Warn("decks: a play of effects was not recorded; taking it back", slog.String("campaign_id", campaignID), slog.Any("error", err))
		// An applied play with nothing to undo it by is worse than none.
		if _, uerr := s.sheet.Undo(actx, campaignID, c.HolderEntityID, applied); uerr != nil {
			slog.Error("decks: effects applied but neither recorded nor taken back", slog.String("campaign_id", campaignID), slog.Any("error", uerr))
			return failed("the sheet changed but the change could not be remembered. Check the sheet.")
		}
		return failed("it could not be remembered, so the sheet was left as it was.")
	}
	return &EffectReply{ID: p.ID, Lines: linesOf(applied)}
}

// sheetRefusal is the sentence a sheet's refusal gives the Director: the
// sheet's own plain words when it sent some, else a general one.
func sheetRefusal(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) && ae.Code < 500 && ae.Message != "" {
		return ae.Message
	}
	return "the hero's sheet did not take them. Change it by hand."
}

// effectsOfAnswer finds the play a Director's Yes just made through Asks when
// the call back did not leave its reply in the stash, by the copy it played
// within a minute. A copy that returned to the pile has a new id and is not
// found, which only drops the reply's note.
func (s *service) effectsOfAnswer(ctx context.Context, campaignID, copyID string) *EffectReply {
	if s.effects == nil {
		return nil
	}
	p, ok, err := s.effects.ForCopy(ctx, campaignID, copyID, time.Minute)
	if err != nil || !ok {
		return nil
	}
	return &EffectReply{ID: p.ID, Lines: linesOf(p.Applied)}
}

// mayHandleEffects is who may undo or list a hero's plays: a Director or the
// hero's claimed owner. Anyone else is told there is nothing, as for a deck
// they may not see.
func (r *request) mayHandleEffects(heroID string) (bool, error) {
	if r.v.Director {
		return true, nil
	}
	if !r.member() {
		return false, nil
	}
	return r.owns(heroID)
}

// mayUndo is who may take one play back: a Director any, the hero's claimed
// owner only a play they made themselves, so a player cannot reverse what the
// Director dealt out.
func (r *request) mayUndo(p EffectPlay) (bool, error) {
	if r.v.Director {
		return true, nil
	}
	if r.v.UserID == "" || p.PlayedBy != r.v.UserID {
		return false, nil
	}
	return r.mayHandleEffects(p.HeroID)
}

// UndoEffect takes one play of a card's effects back, once. The undone mark is
// claimed first with a conditional update, so two undoes cannot both change
// the sheet; the sheet is then changed, and the claim is released if that
// fails. The copy goes back to the hero's hand, face up, only if it is still
// exactly where the play left it and the deck is still open to the viewer.
// An undo does not tell the story again, and the card back in hand can be
// played again, which fires card.played again.
func (s *service) UndoEffect(ctx context.Context, campaignID, playID string, v Viewer) (*UndoResult, error) {
	if s.sheet == nil || s.effects == nil || !validToken(playID) {
		return nil, errNotFound("play")
	}
	r := s.newRequest(ctx, campaignID, v)
	p, found, err := s.effects.Get(ctx, campaignID, playID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !found {
		return nil, errNotFound("play")
	}
	// Someone else's play is hidden like a stranger's: a 404, not a refusal.
	may, err := r.mayUndo(p)
	if err != nil {
		return nil, err
	}
	if !may {
		return nil, errNotFound("play")
	}
	if p.UndoneAt != nil {
		return nil, conflict("that play was already undone")
	}
	actx, cancel := afterCommit(ctx, v, p.CardName)
	defer cancel()
	won, err := s.effects.Claim(actx, campaignID, p.ID, v.UserID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !won {
		return nil, conflict("that play was already undone")
	}
	reversed, err := s.sheet.Undo(actx, campaignID, p.HeroID, p.Applied)
	if err != nil {
		if rerr := s.effects.Release(actx, campaignID, p.ID); rerr != nil {
			slog.Error("decks: an undo failed and its claim could not be released", slog.String("campaign_id", campaignID), slog.Any("error", rerr))
		}
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			return nil, err
		}
		return nil, apperrorInternal(err)
	}
	return &UndoResult{Lines: linesOf(reversed), CardBack: s.cardBack(actx, r, p)}, nil
}

// cardBack returns the copy to its hero's hand when it is still where the play
// left it and the deck is one the viewer may see, and says whether it did. A
// card whose fate sent it to the pile has a new id and cannot be found, so it
// stays where it is. A failure here never undoes the undo: the sheet is
// already changed back.
func (s *service) cardBack(ctx context.Context, r *request, p EffectPlay) bool {
	if p.LeftZone == "" || p.LeftZone == ZonePile {
		return false
	}
	d, err := r.deck(p.DeckID)
	if err != nil {
		return false
	}
	campaignID, v := r.cid, r.v
	here := Place{Zone: p.LeftZone, HolderEntityID: p.LeftHolderEntityID, FaceUp: true}
	to := Place{Zone: ZoneHand, HolderEntityID: p.HeroID, FaceUp: true}
	m := Move{CampaignID: campaignID, DeckID: d.ID, CopyID: p.CopyID, From: here, To: to, Asked: AskedClear,
		Log: LogLine{Action: ActUndo, ActorUserID: v.UserID, HolderEntityID: p.HeroID}}
	if err := s.repo.Move(ctx, m); err != nil {
		if !errors.Is(err, errLostClaim) {
			slog.Warn("decks: an undone play's card was not returned", slog.String("campaign_id", campaignID), slog.Any("error", err))
		}
		return false
	}
	s.announce(ctx, campaignID, moveNote{Deck: d, Move: m, Action: ActUndo, Card: p.CardName})
	s.poked(campaignID)
	return true
}

// EffectPlays lists a hero's plays from the last twelve hours that are not
// undone, newest first, for the Director and the hero's owner. Each says
// whether the viewer may undo it; the list is cut at effectListLimit and says so.
func (s *service) EffectPlays(ctx context.Context, campaignID, heroID string, v Viewer) (*EffectPlaysReply, error) {
	if s.effects == nil || !validToken(heroID) {
		return nil, errNotFound("hero")
	}
	r := s.newRequest(ctx, campaignID, v)
	may, err := r.mayHandleEffects(heroID)
	if err != nil {
		return nil, err
	}
	if !may {
		return nil, errNotFound("hero")
	}
	plays, err := s.effects.List(ctx, campaignID, heroID, effectWindow)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	out := &EffectPlaysReply{Plays: []EffectPlayView{}}
	if len(plays) > effectListLimit {
		plays, out.Truncated = plays[:effectListLimit], true
	}
	names := map[string]string{}
	if len(plays) > 0 && s.people != nil {
		if list, err := s.people.Members(ctx, campaignID); err == nil {
			for _, m := range list {
				names[m.UserID] = m.Name
			}
		}
	}
	for _, p := range plays {
		canUndo, err := r.mayUndo(p)
		if err != nil {
			return nil, err
		}
		out.Plays = append(out.Plays, EffectPlayView{ID: p.ID, CardName: p.CardName, Lines: linesOf(p.Applied),
			PlayedBy: names[p.PlayedBy], PlayedAt: p.CreatedAt, CanUndo: canUndo})
	}
	return out, nil
}
