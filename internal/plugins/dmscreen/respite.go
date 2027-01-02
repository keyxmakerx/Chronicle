package dmscreen

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// RespiteSource carries out a respite past what the screen computes: the
// writes to each hero's sheet and the downtime projects' rolls.
type RespiteSource interface {
	// WriteHero merges patch into a hero's sheet as a change made by v. It
	// refuses a page outside campaignID.
	WriteHero(ctx context.Context, campaignID, heroID string, v Viewer, patch map[string]any) error
	// Projects counts the projects a respite gives a roll, by hero id; ok is
	// false when the campaign has crafting off.
	Projects(ctx context.Context, campaignID string, v Viewer) (byHero map[string]int, ok bool, err error)
	// LogRespite gives those projects their roll, except those of the heroes
	// in leave, and runs the Homebrew rules a respite sets off. warnings name
	// a part that did not happen.
	LogRespite(ctx context.Context, campaignID string, v Viewer, leave []string) (warnings []string, err error)
}

// maxRespiteNumber bounds a value a respite writes, as the sheet's own
// progression box does.
const maxRespiteNumber = 1_000_000_000

// RespiteView is the party card's respite: what one press will change for
// each hero, the projects that roll and the calendar step, written out
// before anything changes. The Foundry module reads it as JSON, so the field
// tags are a wire contract.
type RespiteView struct {
	Heroes []RespiteHero `json:"heroes"`
	// Projects is how many downtime projects get a roll; HasProjects is
	// false when crafting is off.
	Projects    int  `json:"projects"`
	HasProjects bool `json:"has_projects"`
	// Days is how far the date moves, 0 when the calendar can't be moved.
	Days int `json:"days"`
	// DateLabel is today's date on the calendar that moves.
	DateLabel string `json:"date_label"`
}

// RespiteHero is one hero's line in the preview.
type RespiteHero struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Changes []string `json:"changes"`
	// Projects is how many of this hero's projects get a roll; leaving the
	// hero out leaves them out too.
	Projects int `json:"projects"`
}

// Line is the hero's changes as one line, or what a respite leaves alone.
func (h RespiteHero) Line() string {
	if len(h.Changes) == 0 {
		return "Nothing to refill"
	}
	return strings.Join(h.Changes, " · ")
}

// DaysText is the calendar step in words.
func (r *RespiteView) DaysText() string {
	if r.Days == 1 {
		return "Move the date on a day"
	}
	return fmt.Sprintf("Move the date on %d days", r.Days)
}

// RespiteInput is the Director's press: the heroes left out (away or dead)
// and whether the date moves.
type RespiteInput struct {
	Leave    []string `json:"leave"`
	MoveDate bool     `json:"moveDate"`
}

// RespiteUndo is one hero's numbers before and after, so Undo can put back
// only what nothing else has changed since.
type RespiteUndo struct {
	Hero   string         `json:"hero"`
	Before map[string]int `json:"before"`
	After  map[string]int `json:"after"`
}

// RespiteResult is what one press did.
type RespiteResult struct {
	Rested   []string      `json:"rested"`
	Failed   []string      `json:"failed,omitempty"`
	Projects int           `json:"projects"`
	Moved    bool          `json:"moved"`
	Warnings []string      `json:"warnings,omitempty"`
	Undo     []RespiteUndo `json:"undo"`
	Message  string        `json:"message"`
}

// UndoRespiteResult names the heroes put back and those left as they are
// because their numbers changed after the respite.
type UndoRespiteResult struct {
	Restored []string `json:"restored"`
	Kept     []string `json:"kept,omitempty"`
	Message  string   `json:"message"`
}

// respiteDef is the enabled system's respite, or nil.
func (s *service) respiteDef(ctx context.Context, campaignID string) *systems.RespiteDef {
	if s.src.System == nil {
		return nil
	}
	sys := s.src.System.EnabledSystem(ctx, campaignID)
	if sys == nil {
		return nil
	}
	info := sys.Info()
	if info == nil || info.DMScreen == nil {
		return nil
	}
	return info.DMScreen.Respite
}

// wholeField reads a sheet value as a whole number from 0.
func wholeField(fields map[string]any, key string) (int, bool) {
	n, ok := signedField(fields, key)
	if n < 0 {
		return 0, false
	}
	return n, ok
}

// signedField reads a sheet value as a whole number that may be below 0, as
// a dying hero's Stamina is.
func signedField(fields map[string]any, key string) (int, bool) {
	t, ok := fieldText(fields, key)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || f < -maxRespiteNumber || f > maxRespiteNumber || f != float64(int(f)) {
		return 0, false
	}
	return int(f), true
}

// heroRespite works out one hero's respite from the sheet as it is now:
// the patch to write, the numbers before it, and the preview's words. A
// value that is unset or unreadable is left alone, never guessed.
func heroRespite(def *systems.RespiteDef, fields map[string]any) (patch map[string]any, before, after map[string]int, words []string) {
	patch, before, after = map[string]any{}, map[string]int{}, map[string]int{}
	for _, r := range def.Refill {
		cur, ok1 := signedField(fields, r.Current)
		top, ok2 := wholeField(fields, r.Max)
		if !ok1 || !ok2 {
			continue
		}
		if cur >= top {
			words = append(words, r.Label+" full")
			continue
		}
		patch[r.Current], before[r.Current], after[r.Current] = top, cur, top
		words = append(words, fmt.Sprintf("%s %d→%d", r.Label, cur, top))
	}
	if b := def.Bank; b != nil {
		from, ok1 := wholeField(fields, b.From)
		into, ok2 := wholeField(fields, b.Into)
		if !ok2 {
			into, ok2 = 0, !hasValue(fields, b.Into)
		}
		if ok1 && ok2 && from > 0 && into+from <= maxRespiteNumber {
			patch[b.From], before[b.From], after[b.From] = 0, from, 0
			patch[b.Into], before[b.Into], after[b.Into] = into+from, into, into+from
			words = append(words, fmt.Sprintf("%d %s → %s %d", from, b.FromLabel, b.IntoLabel, into+from))
		}
	}
	return patch, before, after, words
}

// hasValue reports whether the sheet holds anything under key, so an unset
// XP counts from 0 while an unreadable one is left alone.
func hasValue(fields map[string]any, key string) bool {
	v, ok := fields[key]
	if !ok || v == nil {
		return false
	}
	if s, isStr := v.(string); isStr {
		return strings.TrimSpace(s) != ""
	}
	return true
}

// respiteView builds the party card's preview. It returns nil when the
// system declares no respite or there is no party.
func (s *service) respiteView(ctx context.Context, campaignID string, v Viewer, def *systems.RespiteDef, heroes []Hero, world *WorldView, warn func(string, error)) *RespiteView {
	if def == nil || len(heroes) == 0 || !v.IsOwner() || s.src.Respite == nil {
		return nil
	}
	rv := &RespiteView{}
	byHero, ok, err := s.src.Respite.Projects(ctx, campaignID, v)
	if err != nil {
		warn("respite projects", err)
	} else {
		rv.Projects, rv.HasProjects = projectsRolling(byHero, nil), ok
	}
	for _, h := range heroes {
		_, _, _, words := heroRespite(def, h.Fields)
		rv.Heroes = append(rv.Heroes, RespiteHero{ID: h.ID, Name: h.Name, Changes: words, Projects: byHero[h.ID]})
	}
	if def.Days > 0 && world != nil && world.CanStep {
		rv.Days, rv.DateLabel = def.Days, world.DateLabel
	}
	return rv
}

// projectsRolling adds up the projects that get a roll when the heroes in
// leave don't rest.
func projectsRolling(byHero map[string]int, leave map[string]bool) int {
	n := 0
	for id, k := range byHero {
		if !leave[id] {
			n += k
		}
	}
	return n
}

// PreviewRespite is the party card's preview on its own, for the Foundry
// module's respite. Not found means the system or the party has none to take.
func (s *service) PreviewRespite(ctx context.Context, campaignID string, v Viewer) (*RespiteView, error) {
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("only the people running this campaign can call a respite")
	}
	def := s.respiteDef(ctx, campaignID)
	if def == nil || s.src.Respite == nil || s.src.Party == nil {
		return nil, apperror.NewNotFound("this game system has no respite")
	}
	heroes, err := s.src.Party.Heroes(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	warn := func(section string, err error) {
		slog.Warn("dm screen: respite preview is missing a part", slog.String("section", section), slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
	var world *WorldView
	if s.src.World != nil {
		if world, err = s.src.World.World(ctx, campaignID, v); err != nil {
			warn("world", err)
		}
	}
	rv := s.respiteView(ctx, campaignID, v, def, heroes, world, warn)
	if rv == nil {
		return nil, apperror.NewNotFound("there is no hero in the party to rest")
	}
	return rv, nil
}

// TakeRespite rests the party: each hero not left out gets the system's
// refills and bank, worked out again here from the sheet as it is now, so
// the press can't write numbers the preview showed before something
// changed. Then the projects roll and the date moves. One hero's failed
// write never stops the rest.
func (s *service) TakeRespite(ctx context.Context, campaignID string, v Viewer, in RespiteInput) (*RespiteResult, error) {
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("only the people running this campaign can call a respite")
	}
	def := s.respiteDef(ctx, campaignID)
	if def == nil || s.src.Respite == nil || s.src.Party == nil {
		return nil, apperror.NewNotFound("this game system has no respite")
	}
	heroes, err := s.src.Party.Heroes(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	leave := map[string]bool{}
	for _, id := range in.Leave {
		leave[id] = true
	}
	resting := 0
	for _, h := range heroes {
		if !leave[h.ID] {
			resting++
		}
	}
	// With every hero left out nothing rests, so the projects don't roll
	// and the date stays: those parts have no Undo.
	if resting == 0 {
		return nil, apperror.NewBadRequest("Tick at least one hero to take the respite.")
	}
	out := &RespiteResult{Rested: []string{}, Undo: []RespiteUndo{}}
	for _, h := range heroes {
		if leave[h.ID] {
			continue
		}
		patch, before, after, _ := heroRespite(def, h.Fields)
		if len(patch) > 0 {
			if err := s.src.Respite.WriteHero(ctx, campaignID, h.ID, v, patch); err != nil {
				slog.Warn("dm screen: respite write failed", slog.String("campaign_id", campaignID), slog.String("entity_id", h.ID), slog.Any("error", err))
				out.Failed = append(out.Failed, h.Name)
				continue
			}
			out.Undo = append(out.Undo, RespiteUndo{Hero: h.ID, Before: before, After: after})
		}
		out.Rested = append(out.Rested, h.Name)
	}
	if byHero, ok, err := s.src.Respite.Projects(ctx, campaignID, v); err != nil {
		slog.Warn("dm screen: respite could not count projects", slog.String("campaign_id", campaignID), slog.Any("error", err))
	} else if ok {
		out.Projects = projectsRolling(byHero, leave)
	}
	warns, err := s.src.Respite.LogRespite(ctx, campaignID, v, in.Leave)
	if err != nil {
		slog.Warn("dm screen: respite projects failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
		out.Warnings = append(out.Warnings, "The projects didn’t get their roll; log the respite in Crafting.")
		out.Projects = 0
	}
	out.Warnings = append(out.Warnings, warns...)
	if in.MoveDate && def.Days > 0 && s.src.World != nil {
		if err := s.src.World.Advance(ctx, campaignID, v, 0, def.Days); err != nil {
			slog.Warn("dm screen: respite date step failed", slog.String("campaign_id", campaignID), slog.Any("error", err))
			out.Warnings = append(out.Warnings, "The date didn’t move; step it on the calendar.")
		} else {
			out.Moved = true
			s.dayPassed(ctx, campaignID)
		}
	}
	out.Message = respiteMessage(out)
	return out, nil
}

// respiteMessage is the toast after a respite.
func respiteMessage(r *RespiteResult) string {
	msg := "The party took a respite."
	switch len(r.Rested) {
	case 0:
		msg = "No hero took the respite."
	case 1:
		msg = r.Rested[0] + " took a respite."
	}
	if len(r.Failed) > 0 {
		msg += " Not saved for " + strings.Join(r.Failed, ", ") + "; try them on their sheets."
	}
	for _, w := range r.Warnings {
		msg += " " + w
	}
	return msg
}

// maxRespiteUndo bounds one Undo, well past any party or any fight's heroes.
const maxRespiteUndo = 60

// UndoRespite puts back the numbers a respite wrote. The projects' rolls
// and the date stay as they are.
func (s *service) UndoRespite(ctx context.Context, campaignID string, v Viewer, undo []RespiteUndo) (*UndoRespiteResult, error) {
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("only the people running this campaign can undo a respite")
	}
	def := s.respiteDef(ctx, campaignID)
	if def == nil || s.src.Respite == nil || s.src.Party == nil {
		return nil, apperror.NewNotFound("this game system has no respite")
	}
	refills := map[string]bool{}
	for _, r := range def.Refill {
		refills[r.Current] = true
	}
	return s.undoWrites(ctx, campaignID, v, undo, respiteGroups(def), refills)
}

// undoWrites puts back numbers written to heroes' sheets, a group of keys
// at a time: the bank's two numbers moved together, so they go back
// together or not at all, or Undo could lose or double the banked amount.
// Only the groups' keys are touched, only for heroes in the party, and a
// group with a number someone changed since is kept whole, so Undo never
// wipes a later edit. Only a key in signed may go back to below 0.
func (s *service) undoWrites(ctx context.Context, campaignID string, v Viewer, undo []RespiteUndo, groups [][]string, signed map[string]bool) (*UndoRespiteResult, error) {
	if len(undo) > maxRespiteUndo {
		return nil, apperror.NewBadRequest("too many heroes in one undo")
	}
	heroes, err := s.src.Party.Heroes(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	byID := map[string]Hero{}
	for _, h := range heroes {
		byID[h.ID] = h
	}
	out := &UndoRespiteResult{Restored: []string{}}
	for _, u := range undo {
		h, ok := byID[u.Hero]
		if !ok {
			continue
		}
		patch := map[string]any{}
		changed := false
		for _, g := range groups {
			back, written, still := map[string]any{}, false, true
			for _, k := range g {
				was, ok1 := u.Before[k]
				now, ok2 := u.After[k]
				if !ok1 || !ok2 {
					still = false
					continue
				}
				written = true
				cur, ok := wholeField(h.Fields, k)
				if !ok || cur != now || was < 0 && !signed[k] || was < -maxRespiteNumber || was > maxRespiteNumber {
					still = false
				}
				back[k] = was
			}
			switch {
			case !written:
			case !still:
				changed = true
			default:
				for k, was := range back {
					patch[k] = was
				}
			}
		}
		if len(patch) == 0 {
			if changed {
				out.Kept = append(out.Kept, h.Name)
			}
			continue
		}
		if err := s.src.Respite.WriteHero(ctx, campaignID, h.ID, v, patch); err != nil {
			slog.Warn("dm screen: undo failed", slog.String("campaign_id", campaignID), slog.String("entity_id", h.ID), slog.Any("error", err))
			out.Kept = append(out.Kept, h.Name)
			continue
		}
		out.Restored = append(out.Restored, h.Name)
		if changed {
			out.Kept = append(out.Kept, h.Name)
		}
	}
	out.Message = "Put the heroes’ numbers back."
	if len(out.Restored) == 0 {
		out.Message = "Nothing to put back."
	}
	if len(out.Kept) > 0 {
		out.Message += " Kept what changed since for " + strings.Join(out.Kept, ", ") + "."
	}
	return out, nil
}

// awardDef is the enabled system's award, or nil.
func (s *service) awardDef(ctx context.Context, campaignID string) *systems.AwardDef {
	if s.src.System == nil {
		return nil
	}
	sys := s.src.System.EnabledSystem(ctx, campaignID)
	if sys == nil || sys.Info() == nil || sys.Info().DMScreen == nil {
		return nil
	}
	return sys.Info().DMScreen.Award
}

// maxAwardHeroes bounds one award; its Undo takes as many.
const maxAwardHeroes = maxRespiteUndo

// AwardVictory adds one to the system's award number (Victories) on each
// named hero who is in the party. A hero whose number is unreadable is left
// alone; one never set starts from 0.
func (s *service) AwardVictory(ctx context.Context, campaignID string, v Viewer, heroIDs []string) (*RespiteResult, error) {
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("only the people running this campaign can award a victory")
	}
	if len(heroIDs) > maxAwardHeroes {
		return nil, apperror.NewBadRequest("too many heroes in one award")
	}
	def := s.awardDef(ctx, campaignID)
	if def == nil || s.src.Respite == nil || s.src.Party == nil {
		return nil, apperror.NewNotFound("this game system has no award")
	}
	heroes, err := s.src.Party.Heroes(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range heroIDs {
		want[id] = true
	}
	out := &RespiteResult{Rested: []string{}, Undo: []RespiteUndo{}}
	for _, h := range heroes {
		if !want[h.ID] {
			continue
		}
		cur, ok := wholeField(h.Fields, def.Field)
		if !ok && hasValue(h.Fields, def.Field) || cur >= maxRespiteNumber {
			out.Failed = append(out.Failed, h.Name)
			continue
		}
		if err := s.src.Respite.WriteHero(ctx, campaignID, h.ID, v, map[string]any{def.Field: cur + 1}); err != nil {
			slog.Warn("dm screen: award write failed", slog.String("campaign_id", campaignID), slog.String("entity_id", h.ID), slog.Any("error", err))
			out.Failed = append(out.Failed, h.Name)
			continue
		}
		out.Rested = append(out.Rested, h.Name)
		out.Undo = append(out.Undo, RespiteUndo{Hero: h.ID, Before: map[string]int{def.Field: cur}, After: map[string]int{def.Field: cur + 1}})
	}
	switch len(out.Rested) {
	case 0:
		out.Message = "No hero in the party was in this fight."
	case 1:
		out.Message = out.Rested[0] + " won a victory."
	default:
		out.Message = strings.Join(out.Rested, ", ") + " each won a victory."
	}
	if len(out.Failed) > 0 {
		out.Message += " Not saved for " + strings.Join(out.Failed, ", ") + "; set it on their sheets."
	}
	return out, nil
}

// UndoAward takes back an award: only the award's number is touched.
func (s *service) UndoAward(ctx context.Context, campaignID string, v Viewer, undo []RespiteUndo) (*UndoRespiteResult, error) {
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("only the people running this campaign can undo an award")
	}
	def := s.awardDef(ctx, campaignID)
	if def == nil || s.src.Respite == nil || s.src.Party == nil {
		return nil, apperror.NewNotFound("this game system has no award")
	}
	return s.undoWrites(ctx, campaignID, v, undo, [][]string{{def.Field}}, nil)
}

// respiteGroups is the sheet keys the respite writes, grouped as they
// change together: each refill alone, the bank's two numbers as one.
func respiteGroups(def *systems.RespiteDef) [][]string {
	var groups [][]string
	for _, r := range def.Refill {
		groups = append(groups, []string{r.Current})
	}
	if def.Bank != nil {
		groups = append(groups, []string{def.Bank.From, def.Bank.Into})
	}
	return groups
}
