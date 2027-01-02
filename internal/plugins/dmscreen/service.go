package dmscreen

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// hiddenLimit keeps the reveal list to what fits on one panel; the full list
// lives on the Characters page.
const hiddenLimit = 8

// Service builds the DM Screen and performs its few actions.
type Service interface {
	Build(ctx context.Context, campaignID string, v Viewer) (*View, error)
	// Party is the screen's party panel on its own, each hero's sheet values
	// first passed through narrow (nil keeps them as stored), so a reader who
	// may not see some fields gets meters, subtitle and conditions built only
	// from the rest. Owner and Co-DM only, like Build.
	Party(ctx context.Context, campaignID string, v Viewer, narrow FieldNarrower) ([]HeroView, error)
	Reveal(ctx context.Context, entityID, campaignID string, v Viewer) (string, error)
	// UndoReveal hides again a character Reveal showed, for the owner and
	// co-DMs, who can hide any page from its visibility control anyway.
	UndoReveal(ctx context.Context, entityID, campaignID string, v Viewer) (string, error)
	SetDowntime(ctx context.Context, campaignID string, v Viewer, open bool) (DowntimeResult, error)

	// StepTime moves the world's date forward by one of the TimeSteps.
	StepTime(ctx context.Context, campaignID string, v Viewer, stepKey string) error

	// TakeRespite rests the party as the game system's respite says, and
	// UndoRespite puts back the numbers it wrote.
	// PreviewRespite says first what it will change.
	PreviewRespite(ctx context.Context, campaignID string, v Viewer) (*RespiteView, error)
	TakeRespite(ctx context.Context, campaignID string, v Viewer, in RespiteInput) (*RespiteResult, error)
	UndoRespite(ctx context.Context, campaignID string, v Viewer, undo []RespiteUndo) (*UndoRespiteResult, error)
	// AwardVictory adds a win to each named party hero, and UndoAward takes
	// it back.
	AwardVictory(ctx context.Context, campaignID string, v Viewer, heroIDs []string) (*RespiteResult, error)
	UndoAward(ctx context.Context, campaignID string, v Viewer, undo []RespiteUndo) (*UndoRespiteResult, error)

	// Note reads the screen's note; SaveNote replaces its text.
	Note(ctx context.Context, campaignID string, v Viewer) (*NotesView, error)
	SaveNote(ctx context.Context, campaignID string, v Viewer, text, version string) (*NotesView, error)

	// StartLevelUp records a level-up night for the heroes in input and
	// returns how many it started; WithdrawLevelUp sets one aside. Both are
	// for the people running the campaign and write only level-up records.
	StartLevelUp(ctx context.Context, campaignID string, v Viewer, in StartLevelUpInput) (int, error)
	WithdrawLevelUp(ctx context.Context, campaignID string, v Viewer, levelUpID string) error

	// The player's level-up story (levelup_story.go). Only the hero's own
	// player may use these; everyone else gets "not found".
	LevelUpStory(ctx context.Context, campaignID string, v Viewer, levelUpID string) (*LevelUpStory, error)
	OpenLevelUp(ctx context.Context, campaignID string, v Viewer, levelUpID string) (LevelUpOpened, error)
	PickLevelUp(ctx context.Context, campaignID string, v Viewer, levelUpID string, in LevelUpPicksInput) (*LevelUpResult, error)
	LaterLevelUp(ctx context.Context, campaignID string, v Viewer, levelUpID string) error
	// StartingGives is what the class table gives outright to a hero made
	// at level, as the keys to set on its fields (levelup_start.go).
	StartingGives(ctx context.Context, campaignID, userID string, fields map[string]any, level int, picks map[string][]string) (map[string]any, error)
	// StartingAsks is what level 1 of the class table asks a new hero to
	// choose, for the hero maker to ask.
	StartingAsks(ctx context.Context, campaignID, userID string, fields map[string]any) []StartAsk
	// PastStart reports whether a sheet without a level holds something only
	// a hero past level 1 has.
	PastStart(ctx context.Context, campaignID, userID string, fields map[string]any) bool

	// The Director's side of a checked level-up (levelup_review.go): Allow
	// writes the stored picks to the hero, Change reopens the story with a
	// note. For the people running the campaign only.
	AllowLevelUp(ctx context.Context, campaignID string, v Viewer, levelUpID string) error
	ChangeLevelUp(ctx context.Context, campaignID string, v Viewer, levelUpID, note string) error
	// MyLevelUps is the viewer's own open level-ups, for a page that opened
	// after one arrived (levelup_arrival.go).
	MyLevelUps(ctx context.Context, campaignID string, v Viewer) ([]LevelUpMineRow, error)
	// LevelUpCard is the away card for a hero, nil when there is none.
	LevelUpCard(ctx context.Context, campaignID string, v Viewer, heroID string) (*LevelUpCardView, error)

	// The Adventures tab: pin an Adventures page, add a loose note, remove
	// either, and list the pages the picker offers.
	PinPage(ctx context.Context, campaignID string, v Viewer, entityID string) error
	AddNote(ctx context.Context, campaignID string, v Viewer, text string) error
	RemoveItem(ctx context.Context, campaignID string, v Viewer, itemID string) error
	PickPages(ctx context.Context, campaignID string, v Viewer, query string) (*PickResult, error)

	// The players' screen (player_service.go), for players and scribes only:
	// the view, and the viewer's own private note.
	BuildPlayer(ctx context.Context, campaignID string, v Viewer) (*PlayerView, error)
	// BuildPlayerCard reads one of the players' live cards alone.
	BuildPlayerCard(ctx context.Context, campaignID string, v Viewer, card string) (*PlayerView, error)
	PlayerNote(ctx context.Context, campaignID string, v Viewer) (*NotesView, error)
	SavePlayerNote(ctx context.Context, campaignID string, v Viewer, text, version string) (*NotesView, error)
}

// DowntimeResult reports a downtime switch: the new state and how many
// waiting requests went through or failed when it opened.
type DowntimeResult struct {
	Open    bool `json:"open"`
	Applied int  `json:"applied"`
	Failed  int  `json:"failed"`
}

type service struct {
	src Sources
}

// NewService returns a Service reading from src.
func NewService(src Sources) Service {
	return &service{src: src}
}

// FieldNarrower returns the sheet values of h a reader may see.
type FieldNarrower func(h Hero) map[string]any

// Party implements Service.
func (s *service) Party(ctx context.Context, campaignID string, v Viewer, narrow FieldNarrower) ([]HeroView, error) {
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("the DM Screen is for the people running this campaign")
	}
	if s.src.Party == nil {
		return nil, nil
	}
	heroes, err := s.src.Party.Heroes(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	var def *systems.DMScreenDef
	if s.src.System != nil {
		if sys := s.src.System.EnabledSystem(ctx, campaignID); sys != nil {
			if info := sys.Info(); info != nil {
				def = info.DMScreen
			}
		}
	}
	return heroViews(def, heroes, nil, narrow), nil
}

// heroViews builds the party panel's rows from each hero's sheet values, as
// narrow leaves them when it is set.
func heroViews(def *systems.DMScreenDef, heroes []Hero, presence map[string]bool, narrow FieldNarrower) []HeroView {
	var meters []systems.DMScreenMeter
	if def != nil {
		meters = def.Party
	}
	var out []HeroView
	for _, h := range heroes {
		fields := h.Fields
		if narrow != nil {
			fields = narrow(h)
		}
		hv := HeroView{
			ID: h.ID, Name: h.Name, PlayerName: h.PlayerName, Portrait: h.Portrait,
			PlayerUserID: h.PlayerUserID, PlayerHere: h.PlayerUserID != "" && presence[h.PlayerUserID],
			Meters: buildMeters(meters, fields),
		}
		hv.Level, _ = fieldText(fields, "level")
		if def != nil {
			hv.Subtitle, _ = fieldText(fields, def.HeroSubtitle)
			hv.Conditions = heroConditions(fields[def.HeroConditions])
		}
		out = append(out, hv)
	}
	return out
}

// Build assembles the screen. A failing source is logged and its section
// left out, so one broken plugin never blanks the whole screen.
func (s *service) Build(ctx context.Context, campaignID string, v Viewer) (*View, error) {
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("the DM Screen is for the people running this campaign")
	}
	view := &View{CampaignID: campaignID}
	warn := func(section string, err error) {
		slog.Warn("dm screen: section unavailable", slog.String("section", section), slog.String("campaign_id", campaignID), slog.Any("error", err))
	}

	if s.src.Downtime != nil {
		open, pending, ok, err := s.src.Downtime.Downtime(ctx, campaignID, v)
		if err != nil {
			warn("downtime", err)
		} else if ok {
			view.Downtime = &DowntimeView{Open: open, CanToggle: v.IsOwner(), Pending: pending}
		}
	}
	if s.src.Requests != nil {
		reqs, ok, err := s.src.Requests.WaitingRequests(ctx, campaignID, v)
		if err != nil {
			warn("requests", err)
		} else if ok {
			view.Requests = trimRequests(reqs)
		}
	}
	if s.src.World != nil {
		w, err := s.src.World.World(ctx, campaignID, v)
		if err != nil {
			warn("world", err)
		}
		if w != nil {
			// Same rule as Set today on the calendar page: the owner and
			// DM-granted co-DMs only.
			w.CanStep = w.CanStep && v.IsOwner()
		}
		view.World = w
	}
	if s.src.Nights != nil {
		n, err := s.src.Nights.NextNight(ctx, campaignID, v)
		if err != nil {
			warn("nights", err)
		}
		view.Night = n
	}
	if s.src.Foundry != nil {
		last, connected := s.src.Foundry.FoundryPresence(campaignID)
		view.Foundry = FoundryView{Connected: connected, NeverSeen: last == nil && !connected, LastSeen: last}
	}

	// The DM note is for the owner and co-DMs only; a scribe never gets the tab.
	if s.src.Notes != nil && v.IsOwner() {
		nv, err := s.notesView(ctx, campaignID, v, view.Night)
		if err != nil {
			warn("notes", err)
		} else {
			view.Notes = nv
		}
	}

	var presence map[string]bool
	if s.src.Presence != nil {
		players, err := s.src.Presence.Players(ctx, campaignID)
		if err != nil {
			warn("presence", err)
		}
		view.Presence = buildPresence(players)
		presence = map[string]bool{}
		for _, p := range players {
			presence[p.UserID] = p.Here
		}
	}

	var def *systems.DMScreenDef
	var sys systems.System
	if s.src.System != nil {
		if sys = s.src.System.EnabledSystem(ctx, campaignID); sys != nil {
			if info := sys.Info(); info != nil {
				view.SystemName = info.Name
				def = info.DMScreen
			}
		}
	}

	if s.src.Party != nil {
		heroes, err := s.src.Party.Heroes(ctx, campaignID, v)
		if err != nil {
			warn("party", err)
		}
		view.PartyFilled = def != nil && len(def.Party) > 0
		view.Party = heroViews(def, heroes, presence, nil)
		view.LevelUp = s.levelUpView(ctx, campaignID, v, view.Party, warn)
		if def != nil {
			view.Respite = s.respiteView(ctx, campaignID, v, def.Respite, heroes, view.World, warn)
		}
		s.markTook(ctx, campaignID, view.Party, warn)
		if s.src.HeroStories != nil && v.IsOwner() {
			stories, err := s.src.HeroStories.HeroStories(ctx, campaignID, v)
			if err != nil {
				warn("hero stories", err)
			}
			for i := range view.Party {
				view.Party[i].Story = stories[view.Party[i].ID]
			}
		}
	}
	view.LevelUpPicks = s.waitingLevelUps(ctx, campaignID, view.Party, warn)

	if s.src.Hidden != nil {
		hidden, more, err := s.src.Hidden.HiddenCharacters(ctx, campaignID, v, hiddenLimit)
		if err != nil {
			warn("hidden", err)
		}
		view.HiddenMore = more
		for _, h := range hidden {
			view.Hidden = append(view.Hidden, HiddenView{ID: h.ID, Name: h.Name, TypeName: h.TypeName})
		}
	}

	if s.src.Homebrew != nil && v.IsOwner() {
		view.Homebrew = s.src.Homebrew.DrawerMount(campaignID, v.Layouts)
	}

	if s.src.Decks != nil && v.IsOwner() {
		body, summary, ok, err := s.src.Decks.DecksSection(ctx, campaignID, v)
		if err != nil {
			warn("decks", err)
		} else if ok {
			view.Decks, view.DecksSummary = body, summary
		}
	}

	if s.src.WorldTurn != nil && v.IsOwner() {
		body, summary, waiting, ok, err := s.src.WorldTurn.WorldTurnSection(ctx, campaignID, v)
		if err != nil {
			warn("world turn", err)
		} else if ok {
			view.WorldTurn, view.WorldTurnSummary, view.WorldTurnWaiting = body, summary, waiting
		}
	}

	if s.src.Benches != nil && v.IsOwner() {
		body, summary, ok, err := s.src.Benches.BenchesSection(ctx, campaignID, v)
		if err != nil {
			warn("benches", err)
		} else if ok {
			view.Benches, view.BenchesSummary = body, summary
		}
	}

	if s.src.Mysteries != nil && v.IsOwner() {
		body, summary, ok, err := s.src.Mysteries.MysteriesSection(ctx, campaignID, v)
		if err != nil {
			warn("mysteries", err)
		} else if ok {
			view.Mysteries, view.MysteriesSummary = body, summary
		}
	}

	if s.src.Board != nil && s.src.Adventures != nil {
		adv, err := s.adventures(ctx, campaignID, v)
		if err != nil {
			warn("adventures", err)
		} else {
			view.Adventures = adv
		}
	}

	// A package whose data failed to load has no provider; the Rules tab is
	// then simply left out.
	if sys != nil && def != nil && def.Conditions != nil {
		if dp := sys.DataProvider(); dp != nil {
			items, err := dp.List(def.Conditions.Category)
			if err != nil {
				warn("conditions", err)
			}
			view.Conditions = pickConditions(items, def.Conditions)
		}
	}
	if s.src.Fight != nil && v.IsOwner() {
		names := make([]string, 0, len(view.Conditions))
		for _, c := range view.Conditions {
			names = append(names, c.Name)
		}
		view.Fight = s.src.Fight.FightMount(campaignID, names)
		if n, err := s.src.Fight.ReadyCount(ctx, campaignID, v); err != nil {
			warn("fight", err)
		} else {
			view.FightReady, view.FightCounted = n, true
		}
	}
	return view, nil
}

// Reveal makes a hidden character visible to players and returns its name.
func (s *service) Reveal(ctx context.Context, entityID, campaignID string, v Viewer) (string, error) {
	if !v.IsOwner() {
		return "", apperror.NewForbidden("only the people running this campaign can reveal characters")
	}
	if s.src.Hidden == nil {
		return "", apperror.NewNotFound("revealing is not available")
	}
	if entityID == "" {
		return "", apperror.NewBadRequest("entity ID is required")
	}
	return s.src.Hidden.Reveal(ctx, entityID, campaignID)
}

func (s *service) UndoReveal(ctx context.Context, entityID, campaignID string, v Viewer) (string, error) {
	if !v.IsOwner() {
		return "", apperror.NewForbidden("only the campaign owner or a co-DM can hide a character again")
	}
	if s.src.Hidden == nil {
		return "", apperror.NewNotFound("revealing is not available")
	}
	if entityID == "" {
		return "", apperror.NewBadRequest("entity ID is required")
	}
	return s.src.Hidden.Hide(ctx, entityID, campaignID)
}

// SetDowntime switches downtime from the screen. Only the owner (or a
// DM-granted co-DM) may, the same rule the Stashes page follows.
func (s *service) SetDowntime(ctx context.Context, campaignID string, v Viewer, open bool) (DowntimeResult, error) {
	if !v.IsOwner() {
		return DowntimeResult{}, apperror.NewForbidden("only the campaign owner can switch downtime")
	}
	if s.src.Downtime == nil {
		return DowntimeResult{}, apperror.NewNotFound("downtime is not available")
	}
	applied, failed, err := s.src.Downtime.SetDowntime(ctx, campaignID, v, open)
	if err != nil {
		return DowntimeResult{}, err
	}
	return DowntimeResult{Open: open, Applied: applied, Failed: failed}, nil
}

// nightForNote finds the night the note is kept with. A failing night source
// only costs the label its night name.
func (s *service) nightForNote(ctx context.Context, campaignID string, v Viewer) *NightView {
	if s.src.Nights == nil {
		return nil
	}
	n, err := s.src.Nights.NextNight(ctx, campaignID, v)
	if err != nil {
		return nil
	}
	return n
}

func (s *service) notesView(ctx context.Context, campaignID string, v Viewer, night *NightView) (*NotesView, error) {
	label, _ := noteNames(night)
	nv := &NotesView{Label: label}
	n, err := s.src.Notes.Find(ctx, campaignID, nightKey(night), v)
	if err != nil {
		return nil, err
	}
	if n != nil {
		nv.NoteID = n.ID
		nv.Link = fmt.Sprintf("/campaigns/%s/journal/%s", campaignID, n.ID)
		nv.Version = BodyVersion(n.Entry)
		switch {
		case n.Legacy != "":
			nv.Text, nv.ReadOnly = n.Legacy, true
		case !isPlainProse(n.Entry):
			nv.Text, nv.ReadOnly = plainFromProse(n.Entry), true
		default:
			nv.Text = plainFromProse(n.Entry)
		}
	}
	return nv, nil
}

// nightKey is the key a night's note is kept under; no night means the
// campaign's standing note.
func nightKey(n *NightView) string {
	if n == nil {
		return ""
	}
	return n.Key
}

// Note reads the screen's note for the GM side.
func (s *service) Note(ctx context.Context, campaignID string, v Viewer) (*NotesView, error) {
	// The note holds GM-only text, so the gate is the same one the notes
	// widget uses for GM-shared notes.
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("the DM notes are for the campaign owner and co-DMs")
	}
	if s.src.Notes == nil {
		return nil, apperror.NewNotFound("notes are not available")
	}
	return s.notesView(ctx, campaignID, v, s.nightForNote(ctx, campaignID, v))
}

// SaveNote stores text as plain paragraphs in the screen's note for the next
// game night (the standing note with no night), creating it on first save with
// the night's title. It refuses a note holding formatting and a note that
// changed since version was read.
func (s *service) SaveNote(ctx context.Context, campaignID string, v Viewer, text, version string) (*NotesView, error) {
	// The note holds GM-only text, so the gate is the same one the notes
	// widget uses for GM-shared notes.
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("the DM notes are for the campaign owner and co-DMs")
	}
	if s.src.Notes == nil {
		return nil, apperror.NewNotFound("notes are not available")
	}
	if utf8.RuneCountInString(text) > maxNoteChars {
		return nil, apperror.NewBadRequest("the note is too long for the DM Screen; open it in the Journal")
	}
	night := s.nightForNote(ctx, campaignID, v)
	cur, err := s.src.Notes.Find(ctx, campaignID, nightKey(night), v)
	if err != nil {
		return nil, err
	}
	if cur != nil && (cur.Legacy != "" || !isPlainProse(cur.Entry)) {
		return nil, apperror.NewValidation("this note has formatting, so edit it in the Journal")
	}
	label, title := noteNames(night)
	entry, entryHTML := proseFromPlain(text)
	n, err := s.src.Notes.Save(ctx, campaignID, nightKey(night), v, title, entry, entryHTML, version)
	if err != nil {
		return nil, err
	}
	return &NotesView{
		Label: label, Text: plainFromProse(n.Entry), NoteID: n.ID, Version: BodyVersion(n.Entry),
		Link: fmt.Sprintf("/campaigns/%s/journal/%s", campaignID, n.ID),
	}, nil
}

// StepTime moves the date forward by the chip's amount. Only the owner and
// DM-granted co-DMs may, as for Set today; the step must be one of TimeSteps.
func (s *service) StepTime(ctx context.Context, campaignID string, v Viewer, stepKey string) error {
	if !v.IsOwner() {
		return apperror.NewForbidden("only the campaign owner can move the date")
	}
	step, ok := stepByKey(stepKey)
	if !ok {
		return apperror.NewBadRequest("unknown time step")
	}
	if s.src.World == nil {
		return apperror.NewNotFound("the calendar is not available")
	}
	if err := s.src.World.Advance(ctx, campaignID, v, step.Hours, step.Days); err != nil {
		return err
	}
	if step.Days > 0 {
		s.dayPassed(ctx, campaignID)
	}
	return nil
}

// dayPassed offers a world turn once the date has moved. A turn that can't be
// offered must not fail the step: pressing again would move the date twice.
func (s *service) dayPassed(ctx context.Context, campaignID string) {
	if s.src.WorldTurn == nil {
		return
	}
	if err := s.src.WorldTurn.DayPassed(ctx, campaignID); err != nil {
		slog.Warn("dm screen: world turn not offered", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// buildMeters reads each declared meter from a hero's sheet fields. A meter
// whose current field is empty on this hero is skipped, so a class without
// a heroic resource simply shows one line fewer.
func buildMeters(defs []systems.DMScreenMeter, fields map[string]any) []MeterView {
	var out []MeterView
	for _, d := range defs {
		cur, ok := fieldText(fields, d.Current)
		if !ok {
			continue
		}
		label := d.Label
		if d.LabelField != "" {
			if l, ok := fieldText(fields, d.LabelField); ok {
				label = l
			}
		}
		if label == "" {
			continue
		}
		m := MeterView{Label: label, Current: cur}
		if d.Max != "" {
			if mx, ok := fieldText(fields, d.Max); ok {
				m.Max = mx
				cf, cerr := strconv.ParseFloat(cur, 64)
				mf, merr := strconv.ParseFloat(mx, 64)
				if cerr == nil && merr == nil && mf > 0 {
					m.HasMax = true
					ratio := math.Max(0, math.Min(1, cf/mf))
					m.Percent = int(math.Round(ratio * 100))
					left := cf / mf
					if d.CountsUp {
						left = 1 - left
					}
					m.Low = d.WarnBelow > 0 && left < d.WarnBelow
				}
			}
		}
		out = append(out, m)
	}
	return out
}

// fieldText renders a sheet field as display text. Sheet values arrive as
// strings or JSON numbers; anything else (lists, objects) isn't a meter.
func fieldText(fields map[string]any, key string) (string, bool) {
	raw, ok := fields[key]
	if !ok || raw == nil {
		return "", false
	}
	switch v := raw.(type) {
	case string:
		v = strings.TrimSpace(v)
		return v, v != ""
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case int:
		return strconv.Itoa(v), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case bool:
		return "", false
	default:
		return "", false
	}
}

// maxHeroConditions bounds what one sheet field can put on the screen.
const maxHeroConditions = 12

// heroConditions reads the conditions a hero has from a sheet field that may
// hold a list, a JSON-encoded list, or a comma-separated string, with each
// entry a name or a {"name": …} object (the shape Foundry statuses sync as).
// Status ids like "frightened" or "dazed-1" come back as readable names.
func heroConditions(raw any) []string {
	var items []any
	switch v := raw.(type) {
	case []any:
		items = v
	case string:
		v = strings.TrimSpace(v)
		if v == "" {
			return nil
		}
		if strings.HasPrefix(v, "[") {
			if err := json.Unmarshal([]byte(v), &items); err != nil {
				return nil
			}
		} else {
			for _, part := range strings.Split(v, ",") {
				items = append(items, part)
			}
		}
	default:
		return nil
	}
	var out []string
	for _, it := range items {
		var name string
		switch c := it.(type) {
		case string:
			name = c
		case map[string]any:
			name, _ = c["name"].(string)
		}
		if name = humanizeID(name); name != "" {
			out = append(out, name)
		}
		if len(out) == maxHeroConditions {
			break
		}
	}
	return out
}

// humanizeID turns a status id ("taunted", "dazed_2") into a label.
func humanizeID(id string) string {
	id = strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(id))
	if id == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(id)
	return string(unicode.ToUpper(r)) + id[size:]
}

// refMarkup matches a system's inline cross-reference, {@category term} or
// {@category term|shown text}, which would otherwise print verbatim.
var refMarkup = regexp.MustCompile(`\{@[a-z]+ ([^}|]+)(?:\|([^}]+))?\}`)

// htmlTag matches tags in reference text that may carry HTML; the panel shows
// plain text, so tags are dropped rather than printed escaped.
var htmlTag = regexp.MustCompile(`<[^>]*>`)

// flattenMarkup replaces cross-references with the text they display and
// drops HTML tags.
func flattenMarkup(s string) string {
	s = htmlTag.ReplaceAllString(s, "")
	return refMarkup.ReplaceAllStringFunc(s, func(m string) string {
		parts := refMarkup.FindStringSubmatch(m)
		if parts[2] != "" {
			return parts[2]
		}
		return parts[1]
	})
}

// ConditionNames is the names of the conditions the screen lists, for a
// tool outside the screen that offers the same ones.
func ConditionNames(items []systems.ReferenceItem, c *systems.DMScreenConditions) []string {
	if c == nil {
		return nil
	}
	views := pickConditions(items, c)
	out := make([]string, 0, len(views))
	for _, v := range views {
		out = append(out, v.Name)
	}
	return out
}

// pickConditions keeps the entries the system marks as conditions, plus the
// ones it names in Also, sorted by name, with the rule text from the entry's
// description or summary.
func pickConditions(items []systems.ReferenceItem, c *systems.DMScreenConditions) []ConditionView {
	also := make(map[string]bool, len(c.Also))
	for _, slug := range c.Also {
		also[slug] = true
	}
	var out []ConditionView
	for _, it := range items {
		named := also[it.ID] || (it.Slug != "" && also[it.Slug])
		if !named && c.Property != "" && fmt.Sprint(it.Properties[c.Property]) != c.Value {
			continue
		}
		text := it.Description
		if text == "" {
			text = it.Summary
		}
		out = append(out, ConditionView{Name: it.Name, Text: flattenMarkup(text)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// requestsShown is how many waiting requests the panel answers in place; the
// rest are counted and left to the Stashes page.
const requestsShown = 5

// trimRequests keeps the oldest requestsShown, oldest first, and counts the
// rest. It returns nil when nothing waits so the block is left out.
func trimRequests(reqs []Request) *RequestsView {
	if len(reqs) == 0 {
		return nil
	}
	sorted := append([]Request(nil), reqs...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].CreatedAt.Before(sorted[j].CreatedAt) })
	rv := &RequestsView{}
	for i, r := range sorted {
		if i == requestsShown {
			rv.More = len(sorted) - requestsShown
			break
		}
		rv.Items = append(rv.Items, RequestView(r))
	}
	return rv
}

// buildPresence counts players who are here. It returns nil for no players so
// the strip omits the count instead of reading "0 of 0".
func buildPresence(players []PlayerPresence) *PresenceView {
	if len(players) == 0 {
		return nil
	}
	pv := &PresenceView{Total: len(players)}
	for _, p := range players {
		name := p.Name
		if name == "" {
			name = "A player"
		}
		if p.Here {
			pv.Here++
			pv.HereNames = append(pv.HereNames, name)
		} else {
			pv.AwayNames = append(pv.AwayNames, name)
		}
	}
	sort.Strings(pv.HereNames)
	sort.Strings(pv.AwayNames)
	return pv
}
