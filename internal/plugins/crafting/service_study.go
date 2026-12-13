package crafting

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// What a player reads for a find nobody has identified yet.
const unidentified = "Something unidentified"

// kindsOf is an item's material kinds the crafting app knows, and the same
// in words: "bone, hide".
func kindsOf(tags []string) ([]string, string) {
	known := knownTags(tags)
	words := make([]string, len(known))
	for i, t := range known {
		words[i] = tagLabel(t)
	}
	return known, strings.Join(words, ", ")
}

// rolledTest is a test as the server rolled it.
type rolledTest struct {
	Dice  []int
	Sides int
	Terms []Term
	Total int
	Notes []string
}

// rollTest rolls the system's dice and adds stat from the hero's sheet; a
// characteristic the sheet has no number for adds nothing, and says so.
func (s *service) rollTest(ctx context.Context, campaignID string, e *EntityInfo, stat string, rules systems.CraftingRules) rolledTest {
	count, size, ok := systems.ParseDice(rules.Dice)
	if !ok {
		count, size = 2, 10
	}
	t := rolledTest{Sides: size, Notes: []string{}}
	sum := 0
	for i := 0; i < count; i++ {
		d := s.roll(size)
		t.Dice = append(t.Dice, d)
		sum += d
	}
	t.Terms = append(t.Terms, Term{Text: fmt.Sprintf("%dd%d", count, size), N: sum})
	if stat != "" {
		label := statLabel(stat, rules)
		if n := s.sheetStat(ctx, campaignID, e.ID, stat); n != nil {
			t.Terms = append(t.Terms, Term{Text: label + ", from " + e.Name + "’s sheet", N: *n})
		} else {
			t.Notes = append(t.Notes, label+" isn’t a number on "+e.Name+"’s sheet, so it added nothing.")
		}
	}
	for _, term := range t.Terms {
		t.Total += term.N
	}
	return t
}

// usedIn names, for each item, the recipes that use it by name or by one of
// its kinds: of the recipes the hero knows, or every recipe but drafts for
// the Director.
func (s *service) usedIn(ctx context.Context, campaignID string, v Viewer, heroID string, items map[string][]string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(items) == 0 {
		return out, nil
	}
	all, err := s.repo.ListRecipes(ctx, campaignID)
	if err != nil {
		return nil, errInternal(err)
	}
	learned := map[string]bool{}
	if !v.Director && heroID != "" {
		known, err := s.repo.KnownBy(ctx, campaignID, []string{heroID})
		if err != nil {
			return nil, errInternal(err)
		}
		for _, id := range known[heroID] {
			learned[id] = true
		}
	}
	for i := range all {
		r := &all[i]
		if r.Draft || (!v.Director && r.Who == "learned" && !learned[r.ID]) {
			continue
		}
		for item, tags := range items {
			for _, m := range r.Materials {
				if m.ItemID == item || (m.Tag != "" && hasTag(tags, m.Tag)) {
					out[item] = append(out[item], r.Name)
					break
				}
			}
		}
	}
	return out, nil
}

// skillTerm is the term a listed skill adds when the hero's sheet has one,
// and false when none applies or the system gives a skill nothing.
func (s *service) skillTerm(ctx context.Context, campaignID string, e *EntityInfo, listed []string, rules systems.CraftingRules) (Term, bool) {
	bonus := rules.SkillBonus()
	if bonus == 0 || len(listed) == 0 {
		return Term{}, false
	}
	have := s.skills(ctx, campaignID, e.ID)
	for _, k := range listed {
		if have[strings.ToLower(strings.TrimSpace(k))] {
			return Term{Text: k + ", a skill on " + e.Name + "’s sheet", N: bonus}, true
		}
	}
	return Term{}, false
}

// StudySpoil rolls a hero's study of a find that needs one: a player for a
// hero they claimed, a Director for anyone. The study's row is written
// before the dice, so a hero who may not try yet is refused and can't roll
// twice at once. The system's judge reads the dice, the characteristic and
// a listed skill the hero has; any success tells the whole party what the
// item is, and the reward result also names the recipes that use it. A
// miss on a one chance find loses it. A line for a carried item never
// leaves the hero's pack.
func (s *service) StudySpoil(ctx context.Context, campaignID string, lineID int64, v Viewer, in TakeInput) (*StudyResult, error) {
	if err := s.spoilsReady(); err != nil {
		return nil, err
	}
	e, err := s.hero(ctx, campaignID, in.CharacterID, v)
	if err != nil {
		return nil, err
	}
	l, ok, err := s.projects.Spoils.GetLine(ctx, campaignID, lineID)
	if err != nil {
		return nil, errInternal(err)
	}
	if !ok || l.Status == SpoilCleared || l.Status == SpoilLost {
		return nil, errNotFound("those spoils are gone")
	}
	if l.Status != SpoilWaiting {
		return nil, errConflictMsg("someone took that first")
	}
	if !l.Study {
		return nil, errInvalid("that needs no study: take it as it is")
	}
	if l.Mode == DropCarried && l.CarriedBy != e.ID {
		return nil, errInvalid("that is in another hero’s pack: only they can study it")
	}
	item, err := s.dir.Entity(ctx, campaignID, l.ItemID)
	if err != nil {
		return nil, errInternal(err)
	}
	if item == nil || !item.IsItem {
		return nil, errNotFound("those spoils are gone")
	}
	known, err := s.projects.Spoils.KnownItems(ctx, campaignID, []string{l.ItemID})
	if err != nil {
		return nil, errInternal(err)
	}
	if _, ok := known[l.ItemID]; ok {
		return nil, errConflictMsg("someone already identified it")
	}
	id, ok, err := s.projects.Spoils.StartStudy(ctx, campaignID, Study{ItemID: l.ItemID, LineID: l.ID, CharacterID: e.ID, CreatedBy: v.UserID, Retry: l.StudyRetry})
	if err != nil {
		return nil, errInternal(err)
	}
	if !ok {
		return nil, errConflictMsg(e.Name + " tries again " + retryWords(l.StudyRetry))
	}
	res, err := s.rollStudy(ctx, campaignID, id, l, item, e, v)
	if err != nil {
		// An unfinished row would keep this hero from trying again and
		// nobody could see it to clear it. The caller's context may be the
		// reason this failed, so the cleanup gets its own.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if derr := s.projects.Spoils.DeleteUnfinishedStudy(cctx, campaignID, id); derr != nil {
			slog.Warn("crafting: an unfinished study could not be removed", slog.String("campaign_id", campaignID), slog.Int64("study", id), slog.Any("error", derr))
		}
		return nil, err
	}
	return res, nil
}

// rollStudy is the part of a study after its row is written: the dice, the
// judge, what the party learns and the row's outcome.
func (s *service) rollStudy(ctx context.Context, campaignID string, id int64, l SpoilLine, item *EntityInfo, e *EntityInfo, v Viewer) (*StudyResult, error) {
	rules, _ := s.systemRules(ctx, campaignID)
	t := s.rollTest(ctx, campaignID, e, l.StudyStat, rules)
	natural := t.Terms[0].N
	if term, ok := s.skillTerm(ctx, campaignID, e, l.StudySkills, rules); ok {
		t.Terms = append(t.Terms, term)
		t.Total += term.N
	}
	outcome, tier := rules.JudgeTest(l.StudyDifficulty, t.Total, natural)
	says := l.StudySays[outcome]
	shown, shownLabel := outcome, systems.TestOutcomeLabel(outcome)
	if !v.Director && outcome == systems.TestFailCost {
		// A player is never told a failure had a consequence.
		shown, shownLabel = systems.TestFail, systems.TestOutcomeLabel(systems.TestFail)
	}
	res := &StudyResult{Hero: e.Name, Dice: t.Dice, Sides: t.Sides, Terms: t.Terms, Total: t.Total, Player: !v.Director,
		Tiers: TierLabels(rules.Tiers), Outcome: shown, Label: shownLabel, Says: says, Mode: l.Mode, Retry: l.StudyRetry, Notes: t.Notes}
	if v.Director {
		res.Tier = &tier
	}
	legacy := StudyMiss
	if systems.TestSucceeds(outcome) {
		legacy = StudyKnown
		recipes := outcome == systems.TestSuccessReward
		if err := s.projects.Spoils.MarkKnown(ctx, campaignID, KnownItem{ItemID: l.ItemID, CharacterID: e.ID, Recipes: recipes, LearnedBy: v.UserID}); err != nil {
			return nil, errInternal(err)
		}
		tags, err := s.repo.ListTags(ctx, campaignID)
		if err != nil {
			return nil, errInternal(err)
		}
		res.Known, res.Item = true, item.Name
		_, res.Kinds = kindsOf(tags[l.ItemID])
		if recipes {
			uses, err := s.usedIn(ctx, campaignID, v, e.ID, map[string][]string{l.ItemID: tags[l.ItemID]})
			if err != nil {
				return nil, err
			}
			res.UsedIn = uses[l.ItemID]
		}
		if l.Mode == DropCarried {
			// The item stays where it is; its study line is done.
			if _, err := s.projects.Spoils.ClearLine(ctx, campaignID, l.ID); err != nil {
				return nil, errInternal(err)
			}
		}
	} else if l.Once && l.Mode != DropCarried {
		lost, err := s.projects.Spoils.LoseLine(ctx, campaignID, l.ID, e.ID, v.UserID, t.Total, s.now())
		if err != nil {
			return nil, errInternal(err)
		}
		// The Director may have handed it out between the read and now;
		// then this was an ordinary miss.
		if lost {
			legacy, res.Lost = StudyLost, true
		}
	}
	if err := s.projects.Spoils.FinishStudy(ctx, campaignID, id, legacy, t.Total, outcome, says); err != nil {
		return nil, errInternal(err)
	}
	return res, nil
}

// retryWords says when a hero who missed may study again.
func retryWords(retry string) string {
	if retry == RetrySay {
		return "when the Director says something has changed"
	}
	return "after the next respite"
}

// AllowRetry lets a hero who missed a study try it again: it clears the
// wait on that line, whichever way the line says they may try again.
func (s *service) AllowRetry(ctx context.Context, campaignID string, lineID int64, v Viewer, in TakeInput) error {
	if err := directorOnly(v); err != nil {
		return err
	}
	if err := s.spoilsReady(); err != nil {
		return err
	}
	e, err := s.hero(ctx, campaignID, in.CharacterID, v)
	if err != nil {
		return err
	}
	l, ok, err := s.projects.Spoils.GetLine(ctx, campaignID, lineID)
	if err != nil {
		return errInternal(err)
	}
	if !ok || l.Status != SpoilWaiting || !l.Study {
		return errNotFound("those spoils are gone")
	}
	n, err := s.projects.Spoils.AllowRetry(ctx, campaignID, l, e.ID)
	if err != nil {
		return errInternal(err)
	}
	if n == 0 {
		return errInvalid(e.Name + " has no miss waiting on that")
	}
	return nil
}

// RevealSpoil names a waiting find's item to the whole party without a
// roll, as a study that landed would.
func (s *service) RevealSpoil(ctx context.Context, campaignID string, lineID int64, v Viewer) error {
	if err := directorOnly(v); err != nil {
		return err
	}
	if err := s.spoilsReady(); err != nil {
		return err
	}
	l, ok, err := s.projects.Spoils.GetLine(ctx, campaignID, lineID)
	if err != nil {
		return errInternal(err)
	}
	if !ok || l.Status != SpoilWaiting {
		return errNotFound("those spoils are gone")
	}
	if !l.Study {
		return errInvalid("that needs no study, so there is nothing to reveal")
	}
	known, err := s.projects.Spoils.KnownItems(ctx, campaignID, []string{l.ItemID})
	if err != nil {
		return errInternal(err)
	}
	if _, ok := known[l.ItemID]; ok {
		return nil
	}
	if err := s.projects.Spoils.MarkKnown(ctx, campaignID, KnownItem{ItemID: l.ItemID, LearnedBy: v.UserID}); err != nil {
		return errInternal(err)
	}
	if err := s.projects.Spoils.LogStudy(ctx, campaignID, Study{ItemID: l.ItemID, LineID: l.ID, Outcome: StudyRevealed, CreatedBy: v.UserID}); err != nil {
		return errInternal(err)
	}
	if l.Mode == DropCarried {
		if _, err := s.projects.Spoils.ClearLine(ctx, campaignID, l.ID); err != nil {
			return errInternal(err)
		}
	}
	return nil
}

// studyText is a study or reveal for the Director's Taken lately: how it
// went in the judge's words, and the line the player read for it.
func studyText(st Study, hero, item string) string {
	rolled := ""
	if st.Rolled != nil {
		rolled = fmt.Sprintf(" (rolled %d)", *st.Rolled)
	}
	said := ""
	// The plain results say nothing the row doesn't; a cost is worth saying.
	if st.Result == systems.TestFailCost || st.Result == systems.TestSuccessCost {
		said = ", the test " + systems.TestOutcomeLabel(st.Result)
	}
	if st.Says != "" {
		said += ". They read: “" + st.Says + "”"
	}
	switch st.Outcome {
	case StudyRevealed:
		return item + " was revealed to the party"
	case StudyKnown:
		return fmt.Sprintf("%s studied %s%s: the party knows it now%s", hero, item, rolled, said)
	case StudyLost:
		return fmt.Sprintf("%s studied %s%s: lost, its one chance%s", hero, item, rolled, said)
	}
	return fmt.Sprintf("%s studied %s%s: not yet%s", hero, item, rolled, said)
}
