package questions

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// Service owns the question rules. Setting up is the Director's alone. A
// player may try, for a hero they claimed, and suggest an angle; anyone
// below the Director is told only about shown questions, and only what their
// party has learned.
type Service interface {
	// ListForPage returns a page's questions as the viewer may see them.
	ListForPage(ctx context.Context, campaignID, entityID string, v Viewer) (*PageList, error)
	// Create adds a question to a page.
	Create(ctx context.Context, campaignID, entityID string, v Viewer, in SaveInput) (*Question, error)
	// Update replaces a question's setup; what play recorded is kept by id.
	Update(ctx context.Context, campaignID, id string, v Viewer, in SaveInput) (*Question, error)
	// Try makes one try with an unused angle for a hero the viewer may use.
	Try(ctx context.Context, campaignID, id string, v Viewer, in TryInput) (*TryResult, error)
	// Suggest leaves a player's own angle waiting for the Director.
	Suggest(ctx context.Context, campaignID, id string, v Viewer, in SuggestInput) (*PlayerQuestion, error)
	// Resolve accepts or declines a waiting suggestion.
	Resolve(ctx context.Context, campaignID, id string, v Viewer, in ResolveInput) (*Question, error)
	// Reveal shows or hides one layer by hand.
	Reveal(ctx context.Context, campaignID, id string, v Viewer, in RevealInput) (*Question, error)
	// Reset puts the question back to nothing learned and every angle unused.
	Reset(ctx context.Context, campaignID, id string, v Viewer, in ResetInput) (*Question, error)
	// Delete removes a question.
	Delete(ctx context.Context, campaignID, id string, v Viewer) error
}

type service struct {
	repo   Repository
	pages  PageDirectory
	cal    Calendar
	heroes Heroes
	sheets Sheets
	rules  Rules
	now    func() time.Time
	roll   func(sides int) int
}

// NewService builds the service. cal may be nil, and a try then carries no
// date.
func NewService(repo Repository, pages PageDirectory, cal Calendar, heroes Heroes, sheets Sheets, rules Rules) Service {
	return &service{repo: repo, pages: pages, cal: cal, heroes: heroes, sheets: sheets, rules: rules,
		now: time.Now, roll: cryptoRoll}
}

func requireDM(v Viewer) error {
	if !v.IsDM() {
		return errForbidden("questions are set up by the DM")
	}
	return nil
}

// access decides the page exists in the campaign and the viewer may see it.
// A hidden page is reported exactly like a missing one.
func (s *service) access(ctx context.Context, campaignID, entityID string, v Viewer) (PageAccess, error) {
	if !validToken(entityID) {
		return PageAccess{}, errNotFound("page")
	}
	a, err := s.pages.Access(ctx, campaignID, entityID, v)
	if err != nil {
		return PageAccess{}, apperrorInternal(err)
	}
	if !a.Exists || !a.CanView {
		return PageAccess{}, errNotFound("page")
	}
	return a, nil
}

func (s *service) editable(ctx context.Context, campaignID, entityID string, v Viewer) error {
	a, err := s.access(ctx, campaignID, entityID, v)
	if err != nil {
		return err
	}
	if !a.CanEdit {
		return errForbidden("you can't edit this page")
	}
	return nil
}

// decode reads a stored document. It passed validation when saved; a row
// that no longer parses is an internal error, never sent half-read.
func decode(r Row) (doc, error) {
	var d doc
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return doc{}, apperrorInternal(err)
	}
	if d.Layers == nil {
		d.Layers = []LayerState{}
	}
	if d.Wrong == nil {
		d.Wrong = []WrongState{}
	}
	if d.Angles == nil {
		d.Angles = []AngleState{}
	}
	if d.Learned == nil {
		d.Learned = []Learned{}
	}
	if d.Tries == nil {
		d.Tries = []Try{}
	}
	if d.Test.Skills == nil {
		d.Test.Skills = []string{}
	}
	return d, nil
}

// choices are the game system's offerings for a test.
func (s *service) choices(ctx context.Context, campaignID string) (RuleChoices, systems.CraftingRules) {
	rules, _ := s.rules.CraftingRules(ctx, campaignID)
	c := RuleChoices{Dice: rules.Dice, Skill: rules.SkillBonus(), Characteristics: []Stat{}, Difficulties: []Difficulty{}}
	for _, st := range rules.Characteristics {
		c.Characteristics = append(c.Characteristics, Stat{Key: st.Key, Label: st.Label})
	}
	if rules.Tests != nil {
		for _, d := range rules.Tests.Difficulties {
			c.Difficulties = append(c.Difficulties, Difficulty{Key: d.Key, Label: d.Label})
		}
	}
	return c, rules
}

// present is a question for the DM: everything.
func present(r Row, d doc) Question {
	return Question{ID: r.ID, Name: r.Name, Shown: r.Shown, Test: d.Test, Layers: d.Layers, Wrong: d.Wrong,
		Angles: d.Angles, Learned: d.Learned, Tries: d.Tries, Version: r.Version}
}

// presentToPlayer is a shown question for anyone below the DM. It copies
// field by field: what was learned (layers and wrong answers alike, with no
// field to tell them apart), whether a layer is still hidden, the unused
// angles and the viewer's own waiting suggestions.
func presentToPlayer(r Row, d doc, c RuleChoices, v Viewer) PlayerQuestion {
	text := map[string]string{}
	for _, l := range d.Layers {
		text[l.ID] = l.Text
	}
	for _, w := range d.Wrong {
		text[w.ID] = w.Text
	}
	q := PlayerQuestion{ID: r.ID, Name: r.Name, Learned: []LearnedLine{}, Angles: []PlayerAngle{}, Mine: []PlayerAngle{},
		Version: r.Version, Roll: RollLine{Dice: c.Dice, Skills: append([]string{}, d.Test.Skills...)}}
	if len(d.Test.Skills) > 0 {
		q.Roll.Skill = c.Skill
	}
	for _, st := range c.Characteristics {
		if st.Key == d.Test.Characteristic {
			q.Roll.Characteristic = st.Label
		}
	}
	for _, l := range d.Learned {
		if t, ok := text[l.Ref]; ok {
			q.Learned = append(q.Learned, LearnedLine{ID: l.ID, Text: t, Hero: l.Hero, Date: l.DateLabel})
		}
	}
	for _, l := range d.Layers {
		if !l.Revealed {
			q.More = true
		}
	}
	for _, a := range d.Angles {
		switch {
		case a.Pending && v.UserID != "" && a.By == v.UserID:
			q.Mine = append(q.Mine, PlayerAngle{ID: a.ID, Text: a.Text, Note: a.Note})
		case !a.Pending && a.Used == "":
			q.Angles = append(q.Angles, PlayerAngle{ID: a.ID, Text: a.Text, Note: a.Note})
		}
	}
	return q
}

func (s *service) heroChoices(ctx context.Context, campaignID string, v Viewer) ([]HeroChoice, error) {
	list, err := s.heroes.Heroes(ctx, campaignID, v)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	out := make([]HeroChoice, 0, len(list))
	for _, h := range list {
		out = append(out, HeroChoice{ID: h.ID, Name: h.Name})
	}
	return out, nil
}

func (s *service) ListForPage(ctx context.Context, campaignID, entityID string, v Viewer) (*PageList, error) {
	a, err := s.access(ctx, campaignID, entityID, v)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListForPage(ctx, campaignID, entityID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	c, _ := s.choices(ctx, campaignID)
	out := &PageList{CanEdit: v.IsDM() && a.CanEdit, Heroes: []HeroChoice{}}
	for _, r := range rows {
		if !v.IsDM() && !r.Shown {
			continue
		}
		d, err := decode(r)
		if err != nil {
			return nil, err
		}
		if v.IsDM() {
			out.Questions = append(out.Questions, present(r, d))
		} else {
			out.Player = append(out.Player, presentToPlayer(r, d, c, v))
		}
	}
	if v.IsDM() {
		out.Rules = &c
	}
	if len(out.Questions) > 0 || len(out.Player) > 0 {
		if out.Heroes, err = s.heroChoices(ctx, campaignID, v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// load reads a question the DM may change: the DM, and its page editable.
func (s *service) load(ctx context.Context, campaignID, id string, v Viewer) (Row, doc, error) {
	if err := requireDM(v); err != nil {
		return Row{}, doc{}, err
	}
	r, d, a, err := s.fetch(ctx, campaignID, id, v)
	if err != nil {
		return Row{}, doc{}, err
	}
	if !a.CanEdit {
		return Row{}, doc{}, errForbidden("you can't edit this page")
	}
	return r, d, nil
}

// fetch reads a question and its page standing for any viewer. A question
// the viewer may not see is reported as missing.
func (s *service) fetch(ctx context.Context, campaignID, id string, v Viewer) (Row, doc, PageAccess, error) {
	if !validToken(id) {
		return Row{}, doc{}, PageAccess{}, errNotFound("question")
	}
	r, found, err := s.repo.Get(ctx, campaignID, id)
	if err != nil {
		return Row{}, doc{}, PageAccess{}, apperrorInternal(err)
	}
	if !found {
		return Row{}, doc{}, PageAccess{}, errNotFound("question")
	}
	a, err := s.pages.Access(ctx, campaignID, r.EntityID, v)
	if err != nil {
		return Row{}, doc{}, PageAccess{}, apperrorInternal(err)
	}
	if !a.Exists || !a.CanView || (!v.IsDM() && !r.Shown) {
		return Row{}, doc{}, PageAccess{}, errNotFound("question")
	}
	d, err := decode(r)
	if err != nil {
		return Row{}, doc{}, PageAccess{}, err
	}
	return r, d, a, nil
}

// save writes d over r if r's version is still the stored one, and returns
// the saved row.
func (s *service) save(ctx context.Context, r Row, name string, shown bool, d doc, v Viewer) (Row, doc, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return Row{}, doc{}, apperrorInternal(err)
	}
	ok, err := s.repo.Update(ctx, r.CampaignID, r.ID, name, shown, raw, r.Version, v.UserID)
	if err != nil {
		return Row{}, doc{}, apperrorInternal(err)
	}
	if !ok {
		return Row{}, doc{}, errConflict()
	}
	saved, found, err := s.repo.Get(ctx, r.CampaignID, r.ID)
	if err != nil {
		return Row{}, doc{}, apperrorInternal(err)
	}
	if !found {
		return Row{}, doc{}, errNotFound("question")
	}
	nd, err := decode(saved)
	return saved, nd, err
}

func (s *service) saveDM(ctx context.Context, r Row, d doc, v Viewer) (*Question, error) {
	saved, nd, err := s.save(ctx, r, r.Name, r.Shown, d, v)
	if err != nil {
		return nil, err
	}
	q := present(saved, nd)
	return &q, nil
}

func checkVersion(want *int, r Row) error {
	if want == nil {
		return errInvalid("version is required")
	}
	if *want != r.Version {
		return errConflict()
	}
	return nil
}

func (s *service) Create(ctx context.Context, campaignID, entityID string, v Viewer, in SaveInput) (*Question, error) {
	if err := requireDM(v); err != nil {
		return nil, err
	}
	if err := s.editable(ctx, campaignID, entityID, v); err != nil {
		return nil, err
	}
	c, _ := s.choices(ctx, campaignID)
	name, t, layers, wrong, angles, err := validateSetup(in, c)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.ListForPage(ctx, campaignID, entityID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if len(existing) >= MaxPerPage {
		return nil, errInvalid("this page already has the most questions it can hold; put new ones on another page")
	}
	raw, err := json.Marshal(carry(doc{}, t, layers, wrong, angles))
	if err != nil {
		return nil, apperrorInternal(err)
	}
	r := Row{ID: uuid.NewString(), CampaignID: campaignID, EntityID: entityID, Name: name, Shown: in.Shown, Data: raw}
	if err := s.repo.Create(ctx, r, v.UserID); err != nil {
		return nil, apperrorInternal(err)
	}
	saved, found, err := s.repo.Get(ctx, campaignID, r.ID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	if !found {
		return nil, errNotFound("question")
	}
	d, err := decode(saved)
	if err != nil {
		return nil, err
	}
	q := present(saved, d)
	return &q, nil
}

func (s *service) Update(ctx context.Context, campaignID, id string, v Viewer, in SaveInput) (*Question, error) {
	r, prev, err := s.load(ctx, campaignID, id, v)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(in.Version, r); err != nil {
		return nil, err
	}
	c, _ := s.choices(ctx, campaignID)
	name, t, layers, wrong, angles, err := validateSetup(in, c)
	if err != nil {
		return nil, err
	}
	saved, nd, err := s.save(ctx, r, name, in.Shown, carry(prev, t, layers, wrong, angles), v)
	if err != nil {
		return nil, err
	}
	q := present(saved, nd)
	return &q, nil
}

// today is the calendar's current date label; a calendar that cannot be read
// must not stop a try, so it is logged and the try is kept without a date.
func (s *service) today(ctx context.Context, campaignID string) string {
	if s.cal == nil {
		return ""
	}
	label, ok, err := s.cal.Today(ctx, campaignID)
	if err != nil {
		slog.Warn("questions: cannot read the calendar for a try",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return ""
	}
	if !ok {
		return ""
	}
	return label
}

// reveal marks the next n unrevealed layers, in order, as learned.
func reveal(d *doc, n int, hero Hero, label string, tryID string) []string {
	var got []string
	for i := range d.Layers {
		if n == 0 {
			break
		}
		if d.Layers[i].Revealed {
			continue
		}
		d.Layers[i].Revealed = true
		l := Learned{ID: uuid.NewString(), Kind: KindLayer, Ref: d.Layers[i].ID, Hero: hero.Name, HeroID: hero.ID, DateLabel: label, Try: tryID}
		d.Learned = append(d.Learned, l)
		got = append(got, l.ID)
		n--
	}
	return got
}

// handOut gives the next wrong answer not yet given; none left learns nothing.
func handOut(d *doc, hero Hero, label string, tryID string) []string {
	for i := range d.Wrong {
		if d.Wrong[i].Handed {
			continue
		}
		d.Wrong[i].Handed, d.Wrong[i].Hero = true, hero.Name
		l := Learned{ID: uuid.NewString(), Kind: KindWrong, Ref: d.Wrong[i].ID, Hero: hero.Name, HeroID: hero.ID, DateLabel: label, Try: tryID}
		d.Learned = append(d.Learned, l)
		return []string{l.ID}
	}
	return nil
}

func (s *service) Try(ctx context.Context, campaignID, id string, v Viewer, in TryInput) (*TryResult, error) {
	r, d, a, err := s.fetch(ctx, campaignID, id, v)
	if err != nil {
		return nil, err
	}
	if v.IsDM() && !a.CanEdit {
		return nil, errForbidden("you can't edit this page")
	}
	if err := checkVersion(in.Version, r); err != nil {
		return nil, err
	}
	// A player rolls only for a hero they claimed; the Director for any.
	hero, ok, err := s.pickHero(ctx, campaignID, v, in.Hero)
	if err != nil {
		return nil, err
	}
	if !ok {
		if v.IsDM() {
			return nil, errInvalid("pick one of the campaign's heroes")
		}
		return nil, errForbidden("you can only try for a hero you have claimed")
	}
	ai := -1
	for i, an := range d.Angles {
		if an.ID == in.Angle && !an.Pending {
			ai = i
		}
	}
	if ai < 0 {
		return nil, errInvalid("pick one of the angles")
	}
	if d.Angles[ai].Used != "" {
		return nil, errInvalid("that angle has already been tried; look for a new one")
	}
	if len(d.Tries) >= MaxTries {
		return nil, errInvalid("this question has the most tries it can keep; the Director can start it again")
	}

	c, rules := s.choices(ctx, campaignID)
	rolled, natural, err := s.rollFor(ctx, campaignID, d.Test, c, rules, hero)
	if err != nil {
		return nil, err
	}
	outcome, _ := rules.JudgeTest(d.Test.Difficulty, rolled.Total, natural)

	tryID := uuid.NewString()
	label := s.today(ctx, campaignID)
	t := Try{ID: tryID, HeroID: hero.ID, Hero: hero.Name, Angle: d.Angles[ai].Text, Dice: rolled.Dice,
		Stat: rolled.Stat, Skill: rolled.Skill, Total: rolled.Total, Result: outcome, Label: systems.TestOutcomeLabel(outcome),
		DateLabel: label, At: s.now().UTC(), Learned: []string{}}
	switch outcome {
	case systems.TestFailCost, systems.TestFail:
		t.Learned = append(t.Learned, handOut(&d, hero, label, tryID)...)
	case systems.TestSuccessCost:
		t.Learned = append(t.Learned, reveal(&d, 1, hero, label, tryID)...)
	case systems.TestSuccess:
		t.Learned = append(t.Learned, reveal(&d, 2, hero, label, tryID)...)
	case systems.TestSuccessReward:
		t.Reward = true
		t.Learned = append(t.Learned, reveal(&d, 2, hero, label, tryID)...)
	}
	d.Angles[ai].Used = tryID
	d.Tries = append(d.Tries, t)

	saved, nd, err := s.save(ctx, r, r.Name, r.Shown, d, v)
	if err != nil {
		return nil, err
	}
	res := &TryResult{Rolled: rolled}
	if v.IsDM() {
		q := present(saved, nd)
		res.Question, res.Result, res.Label = &q, t.Result, t.Label
	} else {
		// The sum would hint at the result, so a player is told the dice.
		res.Rolled = Rolled{Dice: rolled.Dice}
		p := presentToPlayer(saved, nd, c, v)
		res.Player = &p
	}
	return res, nil
}

func (s *service) pickHero(ctx context.Context, campaignID string, v Viewer, id string) (Hero, bool, error) {
	list, err := s.heroes.Heroes(ctx, campaignID, v)
	if err != nil {
		return Hero{}, false, apperrorInternal(err)
	}
	for _, h := range list {
		if id != "" && h.ID == id {
			return h, true, nil
		}
	}
	return Hero{}, false, nil
}

// rollFor rolls the system's dice and adds the characteristic read from the
// hero's sheet and the skill bonus when the sheet lists a skill the question
// names. natural is the dice alone, which the judge reads for a critical.
func (s *service) rollFor(ctx context.Context, campaignID string, t Test, c RuleChoices, rules systems.CraftingRules, hero Hero) (Rolled, int, error) {
	count, size, ok := systems.ParseDice(rules.Dice)
	if !ok {
		count, size = 2, 10
	}
	out := Rolled{Dice: make([]int, 0, count)}
	natural := 0
	for i := 0; i < count; i++ {
		d := s.roll(size)
		out.Dice = append(out.Dice, d)
		natural += d
	}
	if t.Characteristic != "" {
		label := ""
		for _, st := range c.Characteristics {
			if st.Key == t.Characteristic {
				label = st.Label
			}
		}
		// A characteristic the system no longer offers adds nothing.
		if label != "" {
			n, ok, err := s.sheets.Stat(ctx, campaignID, hero.ID, t.Characteristic)
			if err != nil {
				return Rolled{}, 0, apperrorInternal(err)
			}
			if !ok {
				return Rolled{}, 0, errInvalid(hero.Name + "'s sheet has no " + label + " yet, so the roll can't be made")
			}
			out.Stat = n
		}
	}
	if len(t.Skills) > 0 {
		have, _, err := s.sheets.Skills(ctx, campaignID, hero.ID)
		if err != nil {
			return Rolled{}, 0, apperrorInternal(err)
		}
		if skillMatches(t.Skills, have) {
			out.Skill = rules.SkillBonus()
		}
	}
	out.Total = natural + out.Stat + out.Skill
	return out, natural, nil
}

// skillMatches is true when the sheet lists any skill the question names,
// ignoring case.
func skillMatches(want, have []string) bool {
	for _, w := range want {
		for _, h := range have {
			if strings.EqualFold(strings.TrimSpace(w), strings.TrimSpace(h)) {
				return true
			}
		}
	}
	return false
}

func (s *service) Suggest(ctx context.Context, campaignID, id string, v Viewer, in SuggestInput) (*PlayerQuestion, error) {
	if v.IsDM() {
		return nil, errForbidden("the DM adds angles when setting the question up")
	}
	r, d, _, err := s.fetch(ctx, campaignID, id, v)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(in.Version, r); err != nil {
		return nil, err
	}
	if v.UserID == "" {
		return nil, errForbidden("sign in to suggest an angle")
	}
	text, err := needLine("angle", in.Text, MaxAngle)
	if err != nil {
		return nil, err
	}
	note, err := cleanLine("angle's note", in.Note, MaxNote)
	if err != nil {
		return nil, err
	}
	mine := 0
	for _, a := range d.Angles {
		if a.Pending && a.By == v.UserID {
			mine++
		}
	}
	if mine >= MaxPending {
		return nil, errInvalid("you already have suggestions waiting for the Director")
	}
	if len(d.Angles) >= MaxAngles {
		return nil, errInvalid("this question has the most angles it can hold")
	}
	name := ""
	if hs, err := s.heroChoices(ctx, campaignID, v); err == nil && len(hs) > 0 {
		name = hs[0].Name
	}
	d.Angles = append(d.Angles, AngleState{Angle: Angle{ID: uuid.NewString(), Text: text, Note: note}, Pending: true, By: v.UserID, Name: name})
	saved, nd, err := s.save(ctx, r, r.Name, r.Shown, d, v)
	if err != nil {
		return nil, err
	}
	c, _ := s.choices(ctx, campaignID)
	p := presentToPlayer(saved, nd, c, v)
	return &p, nil
}

func (s *service) Resolve(ctx context.Context, campaignID, id string, v Viewer, in ResolveInput) (*Question, error) {
	r, d, err := s.load(ctx, campaignID, id, v)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(in.Version, r); err != nil {
		return nil, err
	}
	for i, a := range d.Angles {
		if a.ID != in.Angle || !a.Pending {
			continue
		}
		if in.Accept {
			d.Angles[i].Pending = false
		} else {
			d.Angles = append(d.Angles[:i], d.Angles[i+1:]...)
		}
		return s.saveDM(ctx, r, d, v)
	}
	return nil, errInvalid("that suggestion is no longer waiting")
}

func (s *service) Reveal(ctx context.Context, campaignID, id string, v Viewer, in RevealInput) (*Question, error) {
	r, d, err := s.load(ctx, campaignID, id, v)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(in.Version, r); err != nil {
		return nil, err
	}
	for i := range d.Layers {
		if d.Layers[i].ID != in.Layer {
			continue
		}
		if d.Layers[i].Revealed == in.Revealed {
			return s.saveDM(ctx, r, d, v)
		}
		d.Layers[i].Revealed = in.Revealed
		if in.Revealed {
			d.Learned = append(d.Learned, Learned{ID: uuid.NewString(), Kind: KindLayer, Ref: in.Layer, DateLabel: s.today(ctx, campaignID)})
		} else {
			keep := d.Learned[:0:0]
			for _, l := range d.Learned {
				if l.Ref != in.Layer {
					keep = append(keep, l)
				}
			}
			d.Learned = keep
		}
		return s.saveDM(ctx, r, d, v)
	}
	return nil, errInvalid("that is not one of this question's layers")
}

func (s *service) Reset(ctx context.Context, campaignID, id string, v Viewer, in ResetInput) (*Question, error) {
	r, d, err := s.load(ctx, campaignID, id, v)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(in.Version, r); err != nil {
		return nil, err
	}
	for i := range d.Layers {
		d.Layers[i].Revealed = false
	}
	for i := range d.Wrong {
		d.Wrong[i].Handed, d.Wrong[i].Hero = false, ""
	}
	for i := range d.Angles {
		d.Angles[i].Used = ""
	}
	d.Learned, d.Tries = []Learned{}, []Try{}
	return s.saveDM(ctx, r, d, v)
}

func (s *service) Delete(ctx context.Context, campaignID, id string, v Viewer) error {
	r, _, err := s.load(ctx, campaignID, id, v)
	if err != nil {
		return err
	}
	if _, err := s.repo.Delete(ctx, campaignID, r.ID); err != nil {
		return apperrorInternal(err)
	}
	return nil
}
