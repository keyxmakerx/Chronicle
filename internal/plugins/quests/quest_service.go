package quests

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// QuestService owns the quest sheet rules.
type QuestService interface {
	// Get returns the DM view (*DMQuestView) for the DM team and the filtered
	// *PlayerQuestView for everyone else. A page that is missing or hidden
	// from the viewer is NotFound.
	Get(ctx context.Context, campaignID, entityID string, v Viewer) (any, error)
	// Put applies a partial update and returns the DM view. DM team only.
	Put(ctx context.Context, campaignID, entityID string, v Viewer, p QuestPatch) (*DMQuestView, error)
	// ClaimStep records a hand-out step before it is paid. DM team only.
	ClaimStep(ctx context.Context, campaignID, entityID string, v Viewer, step PaidStep) (*StepClaim, error)
	// ReleaseStep takes the record back when the payment was refused.
	ReleaseStep(ctx context.Context, campaignID, entityID string, v Viewer, step PaidStep) (*StepClaim, error)
	// List returns every saved sheet in the campaign whose page v may open,
	// by page name. DM team only: it is how the AI tool reads the quests.
	List(ctx context.Context, campaignID string, v Viewer) ([]QuestEntry, error)
	// Digest reads the viewer's quests for the campaign home: every saved
	// sheet whose page v may open, as v sees it (see QuestDigest).
	Digest(ctx context.Context, campaignID string, v Viewer) (*QuestDigest, error)
	// ChangesSince reads the sheets saved after since that v may see, as the
	// digest does, and sorts them into new quests and finished ones.
	ChangesSince(ctx context.Context, campaignID string, v Viewer, since time.Time) (*QuestChanges, error)
	// SyncDueEvent re-derives the visibility of the page's due-date calendar
	// event after the page's own visibility changed. It touches nothing when
	// the page has no sheet or no due date.
	SyncDueEvent(ctx context.Context, campaignID, entityID string) error
	// RemoveDueEvent deletes the page's due-date calendar event, for a page
	// that was deleted. The sheet itself is left as it is.
	RemoveDueEvent(ctx context.Context, campaignID, entityID string) error
}

type questService struct {
	repo QuestRepository
	gate
	maps MapDirectory
	// cal may be nil: a campaign without a calendar has no due dates.
	cal CalendarDirectory
}

// NewQuestService builds the service. cal may be nil.
func NewQuestService(repo QuestRepository, entities EntityDirectory, maps MapDirectory, cal CalendarDirectory) QuestService {
	return &questService{repo: repo, gate: gate{entities: entities}, maps: maps, cal: cal}
}

// load reads the stored sheet or the defaults for the page.
func (s *questService) load(ctx context.Context, campaignID string, ent EntityInfo) (Quest, int, error) {
	data, version, found, err := s.repo.Get(ctx, campaignID, ent.ID)
	if err != nil {
		return Quest{}, 0, apperrorInternal(err)
	}
	if !found {
		return defaultQuest(ent.Name), 0, nil
	}
	q := defaultQuest(ent.Name)
	if err := json.Unmarshal(data, &q); err != nil {
		return Quest{}, 0, apperrorInternal(err)
	}
	fillDefaults(&q, ent.Name)
	return q, version, nil
}

// fillDefaults keeps a sheet written before a field existed readable, and
// never lets a nil slice reach the wire as null.
func fillDefaults(q *Quest, name string) {
	if q.Notice.Title == "" {
		q.Notice.Title = name
	}
	if q.Notice.Kicker == "" {
		q.Notice.Kicker = defaultKicker
	}
	if q.Notice.Body == nil {
		q.Notice.Body = []string{}
	}
	if q.Status == "" {
		q.Status = StatusNotStarted
	}
	if q.Steps == nil {
		q.Steps = []Step{}
	}
	if q.Rewards == nil {
		q.Rewards = []Reward{}
	}
	if q.Foes == nil {
		q.Foes = []Foe{}
	}
	if q.Links == nil {
		q.Links = []Link{}
	}
	if q.Layout.Notice.W == 0 && q.Layout.Map.W == 0 && q.Layout.Tag.W == 0 {
		q.Layout = defaultLayout()
	}
	if q.Looks.Board == "" {
		q.Looks.Board = LookLit
	}
	if q.Looks.Ledger == "" {
		q.Looks.Ledger = LookLit
	}
}

func (s *questService) Get(ctx context.Context, campaignID, entityID string, v Viewer) (any, error) {
	ent, err := s.requireViewable(ctx, campaignID, entityID, v)
	if err != nil {
		return nil, err
	}
	q, version, err := s.load(ctx, campaignID, ent)
	if err != nil {
		return nil, err
	}
	if v.IsDM {
		return s.dmView(ctx, campaignID, q, version)
	}
	return s.playerView(ctx, campaignID, q, v)
}

func (s *questService) playerView(ctx context.Context, campaignID string, q Quest, v Viewer) (*PlayerQuestView, error) {
	out := &PlayerQuestView{
		CanEdit:   false,
		Status:    q.Status,
		HandedOut: q.HandedOut,
		Steps:     []PlayerStep{},
		Layout:    q.Layout,
		Looks:     q.Looks,
	}
	if !q.Layout.Notice.Hidden {
		n := q.Notice
		// A hidden reward tag hides the reward line on the notice too.
		if q.Layout.Tag.Hidden {
			n.Reward = ""
		}
		out.Notice = &n
		// The due date belongs to the notice, so it hides with it.
		if q.DueDate != nil {
			if cal := s.viewCalendar(ctx, campaignID); cal != nil {
				out.Due = dueView(cal, *q.DueDate)
			}
		}
	}
	out.ShowTag = q.Notice.Reward != "" && !q.Layout.Tag.Hidden
	for _, st := range q.Steps {
		if st.Shown {
			out.Steps = append(out.Steps, PlayerStep{Text: st.Text, Done: st.Done})
		} else {
			out.HiddenSteps = true
		}
	}
	if q.MapID != "" && !q.Layout.Map.Hidden {
		maps, err := s.maps.Maps(ctx, campaignID, []string{q.MapID})
		if err != nil {
			return nil, apperrorInternal(err)
		}
		seen, err := s.maps.Seen(ctx, campaignID, v)
		if err != nil {
			return nil, apperrorInternal(err)
		}
		if m, ok := maps[q.MapID]; ok && seen(m.ID) {
			out.Map = &MapRef{ID: m.ID, Name: m.Name}
		}
	}
	return out, nil
}

func (s *questService) dmView(ctx context.Context, campaignID string, q Quest, version int) (*DMQuestView, error) {
	var entIDs, mapIDs []string
	for _, r := range q.Rewards {
		if r.EntityID != "" {
			entIDs = append(entIDs, r.EntityID)
		}
	}
	for _, f := range q.Foes {
		if f.EntityID != "" {
			entIDs = append(entIDs, f.EntityID)
		}
	}
	for _, l := range q.Links {
		if l.Kind == "map" {
			mapIDs = append(mapIDs, l.RefID)
		} else {
			entIDs = append(entIDs, l.RefID)
		}
	}
	if q.MapID != "" {
		mapIDs = append(mapIDs, q.MapID)
	}
	ents, err := s.entities.Entities(ctx, campaignID, entIDs)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	maps, err := s.maps.Maps(ctx, campaignID, mapIDs)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	mapsOn, err := s.maps.Enabled(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	out := &DMQuestView{
		MapsOn:  mapsOn,
		CanEdit: true, Version: version, Notice: q.Notice, Status: q.Status,
		HandedOut: q.HandedOut, Steps: q.Steps, MapID: q.MapID,
		MapName: maps[q.MapID].Name, Layout: q.Layout, Looks: q.Looks,
		Rewards: make([]RewardView, 0, len(q.Rewards)),
		Foes:    make([]FoeView, 0, len(q.Foes)),
		Links:   make([]LinkView, 0, len(q.Links)),
		Paid:    append([]PaidStep{}, q.Paid...),
	}
	if cal := s.viewCalendar(ctx, campaignID); cal != nil {
		out.Calendar = calendarView(cal)
		if q.DueDate != nil {
			out.Due = dueView(cal, *q.DueDate)
		}
	}
	for _, r := range q.Rewards {
		out.Rewards = append(out.Rewards, RewardView{Reward: r, Name: ents[r.EntityID].Name})
	}
	for _, f := range q.Foes {
		out.Foes = append(out.Foes, FoeView{Foe: f, Name: ents[f.EntityID].Name})
	}
	for _, l := range q.Links {
		name := ents[l.RefID].Name
		if l.Kind == "map" {
			name = maps[l.RefID].Name
		}
		out.Links = append(out.Links, LinkView{Link: l, Name: name})
	}
	return out, nil
}

func (s *questService) Put(ctx context.Context, campaignID, entityID string, v Viewer, p QuestPatch) (*DMQuestView, error) {
	if !v.IsDM {
		return nil, errForbidden("only the campaign owner or a member with DM access may do this")
	}
	ent, err := s.requireViewable(ctx, campaignID, entityID, v)
	if err != nil {
		return nil, err
	}
	want, ok := p.Version.Get()
	if !ok || want < 0 {
		return nil, errInvalid("version is required")
	}
	q, version, err := s.load(ctx, campaignID, ent)
	if err != nil {
		return nil, err
	}
	if want != version {
		return nil, apperror.NewConflict("this quest was changed by someone else; reload and try again")
	}
	prevTitle, prevHidden := q.Notice.Title, q.Layout.Notice.Hidden
	if err := s.merge(ctx, campaignID, &q, p); err != nil {
		return nil, err
	}
	plan, err := s.planDue(ctx, campaignID, ent, v, &q, p, prevTitle, prevHidden)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(q)
	if err != nil {
		s.undoDue(ctx, campaignID, plan)
		return nil, apperrorInternal(err)
	}
	saved, err := s.repo.Save(ctx, campaignID, entityID, data, version, v.UserID)
	if err != nil {
		s.undoDue(ctx, campaignID, plan)
		return nil, apperrorInternal(err)
	}
	if !saved {
		s.undoDue(ctx, campaignID, plan)
		return nil, apperror.NewConflict("this quest was changed by someone else; reload and try again")
	}
	s.finishDue(ctx, campaignID, plan)
	return s.dmView(ctx, campaignID, q, version+1)
}

func (s *questService) List(ctx context.Context, campaignID string, v Viewer) ([]QuestEntry, error) {
	if !v.IsDM {
		return nil, errForbidden("only the campaign owner or a member with DM access may do this")
	}
	docs, err := s.repo.ListAll(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	ids := make([]string, 0, len(docs))
	for id := range docs {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return []QuestEntry{}, nil
	}
	infos, ok, err := s.viewable(ctx, campaignID, v, ids)
	if err != nil {
		return nil, err
	}
	out := make([]QuestEntry, 0, len(ids))
	for _, id := range ids {
		if !ok[id] {
			continue
		}
		q := defaultQuest(infos[id].Name)
		if err := json.Unmarshal(docs[id], &q); err != nil {
			continue // a damaged sheet is left for its own page to report
		}
		fillDefaults(&q, infos[id].Name)
		out = append(out, QuestEntry{EntityID: id, Name: infos[id].Name, Notice: q.Notice, Status: q.Status, Steps: q.Steps})
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name); a != b {
			return a < b
		}
		return out[i].EntityID < out[j].EntityID
	})
	return out, nil
}

// Digest returns the open quests v may see, most pressing first, and how many
// quests v may see in all. The page gate decides first, as for the sheet
// itself, so a private page, a DM-only category's page or a trashed one is
// never counted; below the DM team a quest whose notice the DM hid is
// skipped too, since the notice is all a player is shown of it.
func (s *questService) Digest(ctx context.Context, campaignID string, v Viewer) (*QuestDigest, error) {
	sheets, err := s.repo.ListAllStamped(ctx, campaignID)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	out := &QuestDigest{Open: []DigestQuest{}}
	if len(sheets) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(sheets))
	for id := range sheets {
		ids = append(ids, id)
	}
	infos, ok, err := s.viewable(ctx, campaignID, v, ids)
	if err != nil {
		return nil, err
	}
	var cal QuestCalendar
	calRead := false
	slugs := map[string]int{}
	for id, sheet := range sheets {
		if !ok[id] {
			continue
		}
		q := defaultQuest(infos[id].Name)
		if err := json.Unmarshal(sheet.Data, &q); err != nil {
			continue // a damaged sheet is left for its own page to report
		}
		fillDefaults(&q, infos[id].Name)
		if q.Layout.Notice.Hidden && !v.IsDM {
			continue
		}
		out.Total++
		if infos[id].TypeSlug != "" {
			slugs[infos[id].TypeSlug]++
		}
		if q.Status != StatusNotStarted && q.Status != StatusActive {
			continue
		}
		dq := DigestQuest{EntityID: id, Title: q.Notice.Title, Status: q.Status, Saved: sheet.UpdatedAt}
		if q.DueDate != nil {
			if !calRead {
				calRead, cal = true, s.viewCalendar(ctx, campaignID)
			}
			if cal != nil {
				n := cal.DaysFromToday(*q.DueDate)
				dq.DaysLeft = &n
			}
		}
		out.Open = append(out.Open, dq)
	}
	// The category link is the one most of the visible quests live in.
	for slug, n := range slugs {
		if n > slugs[out.TypeSlug] || n == slugs[out.TypeSlug] && (out.TypeSlug == "" || slug < out.TypeSlug) {
			out.TypeSlug = slug
		}
	}
	sort.Slice(out.Open, func(i, j int) bool {
		a, b := out.Open[i], out.Open[j]
		switch {
		case a.DaysLeft != nil && b.DaysLeft != nil && *a.DaysLeft != *b.DaysLeft:
			return *a.DaysLeft < *b.DaysLeft
		case (a.DaysLeft != nil) != (b.DaysLeft != nil):
			return a.DaysLeft != nil
		case !a.Saved.Equal(b.Saved):
			return a.Saved.After(b.Saved)
		}
		return a.EntityID < b.EntityID
	})
	return out, nil
}

// ChangesSince returns the quests v may see that changed after since. The
// time bound is in the read, then the same page gate as Digest decides what
// the viewer may see, and below the DM team a notice the DM hid is skipped, so
// a hidden quest adds to no list. A quest is new when its sheet is still at
// its first version (it has not been saved since it was made); it is finished
// when it was last saved as done or failed. The sheet records no moment of
// finishing, so a finished quest edited again after the finish shows again.
func (s *questService) ChangesSince(ctx context.Context, campaignID string, v Viewer, since time.Time) (*QuestChanges, error) {
	sheets, err := s.repo.ListStampedSince(ctx, campaignID, since)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	out := &QuestChanges{}
	if len(sheets) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(sheets))
	for id := range sheets {
		ids = append(ids, id)
	}
	infos, ok, err := s.viewable(ctx, campaignID, v, ids)
	if err != nil {
		return nil, err
	}
	slugs := map[string]int{}
	for id, sheet := range sheets {
		if !ok[id] {
			continue
		}
		q := defaultQuest(infos[id].Name)
		if err := json.Unmarshal(sheet.Data, &q); err != nil {
			continue
		}
		fillDefaults(&q, infos[id].Name)
		if q.Layout.Notice.Hidden && !v.IsDM {
			continue
		}
		if infos[id].TypeSlug != "" {
			slugs[infos[id].TypeSlug]++
		}
		c := QuestChange{EntityID: id, Title: q.Notice.Title, Saved: sheet.UpdatedAt}
		switch {
		case q.Status == StatusDone || q.Status == StatusFailed:
			out.Finished = append(out.Finished, c)
		case sheet.Version <= 1:
			out.New = append(out.New, c)
		}
	}
	for slug, n := range slugs {
		if n > slugs[out.TypeSlug] || n == slugs[out.TypeSlug] && (out.TypeSlug == "" || slug < out.TypeSlug) {
			out.TypeSlug = slug
		}
	}
	for _, list := range [][]QuestChange{out.New, out.Finished} {
		sort.Slice(list, func(i, j int) bool {
			if !list[i].Saved.Equal(list[j].Saved) {
				return list[i].Saved.After(list[j].Saved)
			}
			return list[i].EntityID < list[j].EntityID
		})
	}
	return out, nil
}

// merge applies the patch over the stored sheet and validates what changed.
// Only the references the patch carries are checked against the campaign, so
// a stale link elsewhere on the sheet cannot block an unrelated save.
func (s *questService) merge(ctx context.Context, campaignID string, q *Quest, p QuestPatch) error {
	hadEnt, hadMap := storedRefs(*q)
	if p.Notice.Present() {
		if n, ok := p.Notice.Get(); ok {
			nn, err := normalizeNotice(n)
			if err != nil {
				return err
			}
			if nn.Kicker == "" {
				nn.Kicker = defaultKicker
			}
			q.Notice = nn
		}
	}
	if st, ok := p.Status.Get(); ok {
		if !validStatus(st) {
			return errInvalid("status must be not_started, active, done or failed")
		}
		q.Status = st
	}
	q.HandedOut = p.HandedOut.Val(q.HandedOut)
	var err error
	if v, ok := p.Steps.Get(); ok {
		if q.Steps, err = normalizeSteps(v); err != nil {
			return err
		}
	}
	var entIDs, mapIDs []string
	if v, ok := p.Rewards.Get(); ok {
		if q.Rewards, err = normalizeRewards(v); err != nil {
			return err
		}
		for _, r := range q.Rewards {
			if r.EntityID != "" {
				entIDs = append(entIDs, r.EntityID)
			}
		}
	}
	if v, ok := p.Foes.Get(); ok {
		if q.Foes, err = normalizeFoes(v); err != nil {
			return err
		}
		for _, f := range q.Foes {
			if f.EntityID != "" {
				entIDs = append(entIDs, f.EntityID)
			}
		}
	}
	if v, ok := p.Links.Get(); ok {
		if q.Links, err = normalizeLinks(v); err != nil {
			return err
		}
		for _, l := range q.Links {
			if l.Kind == "map" {
				mapIDs = append(mapIDs, l.RefID)
			} else {
				entIDs = append(entIDs, l.RefID)
			}
		}
	}
	if p.MapID.Present() {
		id, _ := p.MapID.Get() // explicit null leaves "" = no map
		if id != "" && !idPattern.MatchString(id) {
			return errInvalid("map id is not valid")
		}
		q.MapID = id
		if id != "" {
			mapIDs = append(mapIDs, id)
		}
	}
	if lp, ok := p.Layout.Get(); ok {
		if lp.Notice != nil {
			q.Layout.Notice = clampRect(*lp.Notice)
		}
		if lp.Map != nil {
			q.Layout.Map = clampRect(*lp.Map)
		}
		if lp.Tag != nil {
			q.Layout.Tag = clampRect(*lp.Tag)
		}
	}
	if lk, ok := p.Looks.Get(); ok {
		if b, ok := lk.Board.Get(); ok {
			if !validLook(b) {
				return errInvalid("board look is not valid")
			}
			q.Looks.Board = b
		}
		if l, ok := lk.Ledger.Get(); ok {
			if !validLook(l) {
				return errInvalid("ledger look is not valid")
			}
			q.Looks.Ledger = l
		}
	}
	// Only ids new to the sheet are checked: a stored one was checked when it
	// was added, and a page or map deleted since must not block every later
	// edit of the list that still names it.
	return s.checkRefs(ctx, campaignID, newIDs(entIDs, hadEnt), newIDs(mapIDs, hadMap))
}

// storedRefs collects the page and map ids a sheet already points at.
func storedRefs(q Quest) (ents, maps map[string]bool) {
	ents, maps = map[string]bool{}, map[string]bool{}
	for _, r := range q.Rewards {
		ents[r.EntityID] = true
	}
	for _, f := range q.Foes {
		ents[f.EntityID] = true
	}
	for _, l := range q.Links {
		if l.Kind == "map" {
			maps[l.RefID] = true
		} else {
			ents[l.RefID] = true
		}
	}
	maps[q.MapID] = true
	return ents, maps
}

func newIDs(ids []string, had map[string]bool) []string {
	var out []string
	for _, id := range ids {
		if !had[id] {
			out = append(out, id)
		}
	}
	return out
}

// checkRefs refuses ids that are not pages / maps of this campaign, so a
// sheet can never point across campaigns.
func (s *questService) checkRefs(ctx context.Context, campaignID string, entIDs, mapIDs []string) error {
	if len(entIDs) > 0 {
		found, err := s.entities.Entities(ctx, campaignID, entIDs)
		if err != nil {
			return apperrorInternal(err)
		}
		for _, id := range entIDs {
			if _, ok := found[id]; !ok {
				return errInvalid("a linked page is not in this campaign")
			}
		}
	}
	if len(mapIDs) > 0 {
		found, err := s.maps.Maps(ctx, campaignID, mapIDs)
		if err != nil {
			return apperrorInternal(err)
		}
		for _, id := range mapIDs {
			if _, ok := found[id]; !ok {
				return errInvalid("a linked map is not in this campaign")
			}
		}
	}
	return nil
}
