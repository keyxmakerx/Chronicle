package app

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/armory"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/widgets/notes"
)

// The DM Screen owns no data; these adapters let it read the plugins it
// summarises without importing them.

// dmDowntimeAdapter reads the armory's downtime switch and pending moves.
type dmDowntimeAdapter struct {
	stash  armory.StashService
	addons addons.AddonService
}

func (a *dmDowntimeAdapter) Downtime(ctx context.Context, campaignID string, v dmscreen.Viewer) (bool, int, bool, error) {
	on, err := a.addons.IsEnabledForCampaign(ctx, campaignID, armory.AddonSlug)
	if err != nil || !on {
		return false, 0, false, err
	}
	open, err := a.stash.IsDowntimeOpen(ctx, campaignID)
	if err != nil {
		return false, 0, false, err
	}
	// A failed request count must not take the switch away with it.
	page, err := a.stash.StashesPage(ctx, campaignID, armory.Actor{UserID: v.UserID, Role: v.Role})
	if err != nil {
		slog.Warn("dm screen: counting pending stash requests", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return open, 0, true, nil
	}
	return open, page.WaitingCount(), true, nil
}

// SetDowntime switches downtime through the armory, which checks the owner
// rule itself. A campaign without the armory has no downtime to switch.
func (a *dmDowntimeAdapter) SetDowntime(ctx context.Context, campaignID string, v dmscreen.Viewer, open bool) (int, int, error) {
	on, err := a.addons.IsEnabledForCampaign(ctx, campaignID, armory.AddonSlug)
	if err != nil {
		return 0, 0, err
	}
	if !on {
		return 0, 0, apperror.NewNotFound("downtime is not available")
	}
	res, err := a.stash.SetDowntime(ctx, campaignID, armory.Actor{UserID: v.UserID, Role: v.Role}, open)
	if err != nil {
		return 0, 0, err
	}
	return res.Applied, res.Failed, nil
}

// dmRequestsAdapter lists the stash moves and ask-to-buy requests waiting on
// the owner. The armory only builds that list for Owner visibility, so anyone
// else gets an empty one.
type dmRequestsAdapter struct {
	stash  armory.StashService
	addons addons.AddonService
}

func (a *dmRequestsAdapter) WaitingRequests(ctx context.Context, campaignID string, v dmscreen.Viewer) ([]dmscreen.Request, bool, error) {
	on, err := a.addons.IsEnabledForCampaign(ctx, campaignID, armory.AddonSlug)
	if err != nil || !on {
		return nil, false, err
	}
	page, err := a.stash.StashesPage(ctx, campaignID, armory.Actor{UserID: v.UserID, Role: v.Role})
	if err != nil {
		return nil, false, err
	}
	out := make([]dmscreen.Request, 0, page.WaitingCount())
	for _, l := range page.Pending {
		out = append(out, dmscreen.Request{
			Kind: dmscreen.RequestMove, ID: l.ID, CreatedAt: l.CreatedAt,
			Text: l.RequesterName + ": " + armory.MoveRequestText(l),
		})
	}
	for _, p := range page.PendingPurchases {
		out = append(out, dmscreen.Request{
			Kind: dmscreen.RequestPurchase, ID: p.ID, CreatedAt: p.CreatedAt,
			Text: p.RequesterName + ": " + armory.PurchaseRequestSentence(p),
		})
	}
	return out, true, nil
}

// dmNotesNamespace seeds the screen notes' ids; any fixed UUID would do.
var dmNotesNamespace = uuid.MustParse("6f0c2d1e-5a43-4c7b-9d28-3b1e7a90c4d5")

// dmNoteID is a screen note's id. Deriving it from the campaign (and the game
// night, when there is one) lets the screen find its note again without a
// table of its own, and two DMs saving at once collide on the primary key
// rather than making two notes. An empty nightKey is the campaign's standing
// note.
func dmNoteID(campaignID, nightKey string) string {
	name := campaignID
	if nightKey != "" {
		name += "\x00" + nightKey
	}
	return uuid.NewSHA1(dmNotesNamespace, []byte(name)).String()
}

// dmMemberLister is the one campaigns call the notes adapter needs, kept
// narrow so tests need no full campaign service.
type dmMemberLister interface {
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
}

// dmNotesAdapter keeps the DM Screen's notes as ordinary notes shared with
// the GM side (owner and co-DMs), so they also show in the Journal.
//
// The note's id is derivable, so anyone who can write a note could squat on
// it before the screen does. The screen therefore only trusts a note owned by
// the campaign owner, and always creates it in the owner's name, however
// first-saving DM is.
type dmNotesAdapter struct {
	notes   notes.NoteService
	members dmMemberLister
}

// errDMNoteSquatted is the refusal when something other than the campaign
// owner's note sits at the screen's id.
var errDMNoteSquatted = apperror.NewValidation("another note already uses the DM Screen's place for this night; ask the campaign owner to remove it in Notes")

func (a *dmNotesAdapter) ownerID(ctx context.Context, campaignID string) (string, error) {
	members, err := a.members.ListMembers(ctx, campaignID)
	if err != nil {
		return "", err
	}
	for _, m := range members {
		if m.Role == campaigns.RoleOwner {
			return m.UserID, nil
		}
	}
	return "", apperror.NewNotFound("campaign owner not found")
}

// lookup returns the note at the derived id and whether it is the owner's.
// A note that is not is reported as present-but-foreign so Save can refuse to
// write over it while Find shows it as absent.
func (a *dmNotesAdapter) lookup(ctx context.Context, campaignID, nightKey string) (n *notes.Note, ownerID string, foreign bool, err error) {
	n, err = a.notes.GetByID(ctx, dmNoteID(campaignID, nightKey))
	if err != nil {
		if isNotFound(err) {
			return nil, "", false, nil
		}
		return nil, "", false, err
	}
	if ownerID, err = a.ownerID(ctx, campaignID); err != nil {
		return nil, "", false, err
	}
	return n, ownerID, n.CampaignID != campaignID || n.UserID != ownerID, nil
}

// kept reports whether the screen's own note exists under nightKey.
func (a *dmNotesAdapter) kept(ctx context.Context, campaignID, nightKey string) bool {
	n, _, foreign, err := a.lookup(ctx, campaignID, nightKey)
	return err == nil && n != nil && !foreign
}

func (a *dmNotesAdapter) Find(ctx context.Context, campaignID, nightKey string, v dmscreen.Viewer) (*dmscreen.ScreenNote, error) {
	n, _, foreign, err := a.lookup(ctx, campaignID, nightKey)
	if err != nil || n == nil || foreign {
		return nil, err
	}
	// Same predicate the notes routes apply before showing a note.
	if !n.CanView(permissions.RequestViewer(v.Role, v.UserID), campaignID) {
		return nil, apperror.NewForbidden("the DM Screen note is not shared with you")
	}
	return toScreenNote(n), nil
}

func (a *dmNotesAdapter) Save(ctx context.Context, campaignID, nightKey string, v dmscreen.Viewer, title, entry, entryHTML, version string) (*dmscreen.ScreenNote, error) {
	viewer := permissions.RequestViewer(v.Role, v.UserID)
	id := dmNoteID(campaignID, nightKey)
	_, _, foreign, err := a.lookup(ctx, campaignID, nightKey)
	if err != nil {
		return nil, err
	}
	if foreign {
		return nil, errDMNoteSquatted
	}
	existing, err := a.Find(ctx, campaignID, nightKey, v)
	if err != nil {
		return nil, err
	}
	// A tab that saw no note (version "") may only create it; one that saw a
	// note may only replace that same body.
	verify := existing != nil
	if existing == nil && version != "" {
		return nil, dmscreen.ErrNoteChanged
	}
	if existing == nil {
		ownerID, err := a.ownerID(ctx, campaignID)
		if err != nil {
			return nil, err
		}
		// Created in the owner's name even when a co-DM saves first, so the
		// note is never owned by whoever happened to type first. The title is
		// set here and never changed by later saves.
		_, cerr := a.notes.Create(ctx, campaignID, permissions.RequestViewer(permissions.RoleOwner, ownerID), notes.CreateNoteRequest{
			ID: id, Title: title, Visibility: notes.VisibilityGM,
		})
		if cerr != nil {
			// A second DM created it a moment ago (duplicate key): write into
			// theirs. Anything else is a real failure.
			if existing, err = a.Find(ctx, campaignID, nightKey, v); err != nil || existing == nil {
				return nil, cerr
			}
			// The other DM's body is not what this tab loaded (nothing), so
			// the version check applies and reports the conflict.
			verify = true
		}
	}
	cur, err := a.notes.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	// Checked against the freshest read, right before the write. A version of
	// "" is the tab having seen no note: it matches only a note that does not
	// exist yet, or one this call just created.
	loaded := ""
	if cur.Entry != nil {
		loaded = *cur.Entry
	}
	if verify && version != dmscreen.BodyVersion(loaded) {
		return nil, dmscreen.ErrNoteChanged
	}
	// Owner-only fields are always stripped: a co-DM is not the note's owner,
	// and the owner's own save never changes sharing either.
	req := notes.UpdateNoteRequest{Entry: &entry, EntryHTML: &entryHTML}
	req.StripOwnerOnly()
	n, err := a.notes.Update(ctx, cur.ID, viewer, req)
	if err != nil {
		return nil, err
	}
	return toScreenNote(n), nil
}

func toScreenNote(n *notes.Note) *dmscreen.ScreenNote {
	out := &dmscreen.ScreenNote{ID: n.ID, Title: n.Title}
	if n.Entry != nil {
		out.Entry = *n.Entry
	}
	if out.Entry == "" && len(n.Content) > 0 {
		out.Legacy = legacyNoteText(n.Content)
		if out.Legacy == "" {
			out.Legacy = "(no text)"
		}
	}
	return out
}

// legacyNoteText flattens an old block-style note to lines of text.
func legacyNoteText(blocks []notes.Block) string {
	var lines []string
	for _, b := range blocks {
		if b.Value != "" {
			lines = append(lines, b.Value)
		}
		for _, it := range b.Items {
			lines = append(lines, it.Text)
		}
	}
	return strings.Join(lines, "\n")
}

// dmWorldAdapter reads the campaign's primary calendar (the default, else the
// first) for its date and today's weather, so a campaign whose only calendar
// was never marked default still shows it.
type dmWorldAdapter struct {
	svc calendar.CalendarService
}

func (a *dmWorldAdapter) World(ctx context.Context, campaignID string, v dmscreen.Viewer) (*dmscreen.WorldView, error) {
	pv := permissions.RequestViewer(v.Role, v.UserID)
	cal, err := a.svc.GetPrimaryCalendarForViewer(ctx, campaignID, pv)
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	w := &dmscreen.WorldView{CalendarID: cal.ID, DateLabel: cal.FullDateLabel(), TimeLabel: cal.FormatCurrentTime(), CanStep: !cal.UsesRealTime()}
	days, err := calendar.PartyDays(ctx, a.svc, cal.ID, campaignID, cal.CurrentYear, cal.CurrentMonth, pv)
	if err != nil {
		return w, err
	}
	for _, d := range days {
		if d.Day == cal.CurrentDay {
			w.Weather = weatherLine(d)
			break
		}
	}
	return w, nil
}

// Advance steps the same calendar World shows forward; the calendar service refuses a
// real-time calendar and checks the new date against the calendar's months.
func (a *dmWorldAdapter) Advance(ctx context.Context, campaignID string, v dmscreen.Viewer, hours, days int) error {
	cal, err := a.svc.GetPrimaryCalendarForViewer(ctx, campaignID, permissions.RequestViewer(v.Role, v.UserID))
	if err != nil {
		return err
	}
	return a.svc.AdvanceCurrent(ctx, cal.ID, campaignID, hours, days)
}

// weatherLine renders a day's weather as "Light rain, 11°C, wind W".
func weatherLine(d calendar.DayWeather) string {
	var parts []string
	if d.PresetLabel != nil && *d.PresetLabel != "" {
		parts = append(parts, *d.PresetLabel)
	}
	if d.TemperatureCelsius != nil {
		parts = append(parts, fmt.Sprintf("%.0f°C", *d.TemperatureCelsius))
	}
	if d.Wind != nil && d.Wind.Direction != nil && *d.Wind.Direction != "" {
		parts = append(parts, "wind "+*d.Wind.Direction)
	}
	if len(parts) == 0 && d.Description != nil {
		return *d.Description
	}
	return strings.Join(parts, ", ")
}

// dmNightAdapter finds the next game night in the coming two months (the
// longest window the sessions service lists at once).
type dmNightAdapter struct {
	svc     sessions.SessionService
	members campaigns.CampaignService
	// kept reports whether a note is kept under a night's key.
	kept func(ctx context.Context, campaignID, nightKey string) bool
}

func (a *dmNightAdapter) NextNight(ctx context.Context, campaignID string, _ dmscreen.Viewer) (*dmscreen.NightView, error) {
	list, err := a.members.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	members := make([]sessions.NightMember, 0, len(list))
	for _, m := range list {
		members = append(members, sessions.NightMember{UserID: m.UserID, Name: m.DisplayName})
	}
	// Same "played only once its date has ended everywhere" rule as the
	// sessions plugin, so a night in progress still counts as next.
	todayT := time.Now().UTC().Add(-14 * time.Hour)
	today := todayT.Format("2006-01-02")
	nights, err := a.svc.ListGameNights(ctx, campaignID, today, todayT.AddDate(0, 0, 60).Format("2006-01-02"), today, members)
	if err != nil {
		return nil, err
	}
	for _, n := range nights {
		if n.Past {
			continue
		}
		return &dmscreen.NightView{
			Key:  a.noteKey(ctx, campaignID, n),
			Name: n.Name, When: nightWhen(n.Date, n.Time),
			Going: n.Tally.Going, Maybe: n.Tally.Maybe, Cant: n.Tally.Cant, NoAnswer: n.Tally.NoAnswer,
		}, nil
	}
	return nil, nil
}

// noteKey is where a night's note is kept. Marking a repeating night played
// gives the nights after it a new session id, so a note written for one of them
// before that is still under the played row's id, and stays there.
func (a *dmNightAdapter) noteKey(ctx context.Context, campaignID string, n sessions.GameNight) string {
	key := nightNoteKey(n)
	if !n.Recurring || a.kept == nil || a.kept(ctx, campaignID, key) {
		return key
	}
	before, err := a.svc.SeriesBefore(ctx, campaignID, n.SessionID)
	if err != nil {
		return key
	}
	for _, id := range before {
		if was := id + ":" + n.Date; a.kept(ctx, campaignID, was) {
			return was
		}
	}
	return key
}

// nightNoteKey names a night for keeping a note with it: its session id, plus
// the date when the session repeats, because each occurrence of a repeating
// session is its own night. A one-off night keeps its note if it is moved.
func nightNoteKey(n sessions.GameNight) string {
	if n.Recurring {
		return n.SessionID + ":" + n.Date
	}
	return n.SessionID
}

// nightWhen renders "Fri 9 Oct, 19:30" from the stored date and time.
func nightWhen(date, clock string) string {
	when := date
	if t, err := time.Parse("2006-01-02", date); err == nil {
		when = t.Format("Mon 2 Jan")
	}
	if clock != "" {
		when += ", " + clock
	}
	return when
}

// dmPartyAdapter lists claimed characters with their players' names.
type dmPartyAdapter struct {
	entities  entities.EntityService
	campaigns campaigns.CampaignService
}

func (a *dmPartyAdapter) Heroes(ctx context.Context, campaignID string, v dmscreen.Viewer) ([]dmscreen.Hero, error) {
	claimed, err := a.entities.ListClaimed(ctx, campaignID, v.Role, v.UserID)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	if members, err := a.campaigns.ListMembers(ctx, campaignID); err == nil {
		for _, m := range members {
			names[m.UserID] = m.DisplayName
		}
	}
	pages := make([]*entities.Entity, len(claimed))
	for i := range claimed {
		pages[i] = &claimed[i]
	}
	kept := entities.KeptPartsOf(ctx, a.entities, pages...)
	out := make([]dmscreen.Hero, 0, len(claimed))
	for _, e := range claimed {
		h := dmscreen.Hero{ID: e.ID, TypeID: e.EntityTypeID, Name: e.Name, Fields: e.FieldsData, Portrait: heroPortrait(ctx, e.ImagePath)}
		if e.FieldOverrides != nil {
			for _, f := range e.FieldOverrides.Added {
				if f.GMOnly || f.OwnerOnly {
					h.PageRestricted = append(h.PageRestricted, f.Key)
				}
			}
		}
		if kept.Fields(&e) {
			for key := range e.FieldsData {
				h.PageRestricted = append(h.PageRestricted, key)
			}
		}
		if e.OwnerUserID != nil {
			h.PlayerName = names[*e.OwnerUserID]
			h.PlayerUserID = *e.OwnerUserID
		}
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// dmHiddenAdapter lists hidden NPCs and creatures and reveals them.
type dmHiddenAdapter struct {
	entities entities.EntityService
	lists    entities.CharacterListReader
}

// HiddenCharacters asks for hidden entities only, newest first, and takes one
// more than limit per type: that spare row is how it knows the panel cannot
// show them all, without counting every hidden entity in the campaign.
func (a *dmHiddenAdapter) HiddenCharacters(ctx context.Context, campaignID string, v dmscreen.Viewer, limit int) ([]dmscreen.Hidden, bool, error) {
	npcTypes, err := a.revealTypes(ctx, campaignID)
	if err != nil {
		return nil, false, err
	}
	// A parent type's listing includes its sub-types, so the same entity can
	// come back once per type in the family.
	seen := map[string]bool{}
	var hidden []entities.Entity
	for _, typeID := range npcTypes {
		list, _, err := a.entities.List(ctx, campaignID, typeID, v.Role, v.UserID, entities.ListOptions{Page: 1, PerPage: limit + 1, Sort: "updated", PrivateOnly: true})
		if err != nil {
			return nil, false, err
		}
		for _, e := range list {
			if e.IsPrivate && !seen[e.ID] {
				seen[e.ID] = true
				hidden = append(hidden, e)
			}
		}
	}
	sort.Slice(hidden, func(i, j int) bool { return hidden[i].UpdatedAt.After(hidden[j].UpdatedAt) })
	more := len(hidden) > limit
	if more {
		hidden = hidden[:limit]
	}
	out := make([]dmscreen.Hidden, 0, len(hidden))
	for _, e := range hidden {
		out = append(out, dmscreen.Hidden{ID: e.ID, Name: e.Name, TypeName: e.TypeName})
	}
	return out, more, nil
}

// revealTypes is the NPC list plus the creature types (a hidden monster is
// revealed mid-fight as often as an NPC), sub-types included.
func (a *dmHiddenAdapter) revealTypes(ctx context.Context, campaignID string) ([]int, error) {
	npcs, err := a.lists.NPCTypeIDs(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	types, err := a.entities.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return unionIDs(npcs, entities.CreatureTypeIDs(types)), nil
}

// Reveal only ever un-hides, and only the NPC and creature types the panel
// lists: setting the flag (never toggling it) keeps a double-click from
// hiding the entity again.
func (a *dmHiddenAdapter) Reveal(ctx context.Context, entityID, campaignID string) (string, error) {
	e, err := a.entities.GetByID(ctx, entityID)
	if err != nil {
		return "", err
	}
	if e.CampaignID != campaignID {
		return "", apperror.NewNotFound("entity not found")
	}
	npcTypes, err := a.revealTypes(ctx, campaignID)
	if err != nil {
		return "", err
	}
	if !slices.Contains(npcTypes, e.EntityTypeID) {
		return "", apperror.NewNotFound("entity not found")
	}
	if !e.HiddenFromPlayers() {
		return e.Name, nil
	}
	if err := a.entities.SetPrivateInCampaign(ctx, entityID, campaignID, false); err != nil {
		return "", err
	}
	return e.Name, nil
}

// Hide is Reveal's undo: it only ever hides, and only the types Reveal
// covers, in this campaign.
func (a *dmHiddenAdapter) Hide(ctx context.Context, entityID, campaignID string) (string, error) {
	e, err := a.entities.GetByID(ctx, entityID)
	if err != nil {
		return "", err
	}
	if e.CampaignID != campaignID {
		return "", apperror.NewNotFound("entity not found")
	}
	types, err := a.revealTypes(ctx, campaignID)
	if err != nil {
		return "", err
	}
	if !slices.Contains(types, e.EntityTypeID) {
		return "", apperror.NewNotFound("entity not found")
	}
	if e.HiddenFromPlayers() {
		return e.Name, nil
	}
	if err := a.entities.SetPrivateInCampaign(ctx, entityID, campaignID, true); err != nil {
		return "", err
	}
	return e.Name, nil
}

// dmAdventuresAdapter reads Adventures pages for the DM Screen's tab. Every
// page goes through the entities plugin's own viewer filter first, so the tab
// can never name a page the viewer could not open; the category check on top
// keeps a pin from becoming a way to surface other kinds of page.
type dmAdventuresAdapter struct {
	entities entities.EntityService
}

// adventureTypes returns the campaign's Adventures categories by id.
func (a *dmAdventuresAdapter) adventureTypes(ctx context.Context, campaignID string) (map[int]entities.EntityType, error) {
	found, err := a.entities.GetEntityTypesByPresetCategory(ctx, campaignID, entities.PresetCategoryAdventures)
	if err != nil {
		return nil, err
	}
	out := make(map[int]entities.EntityType, len(found))
	for _, t := range found {
		out[t.ID] = t
	}
	return out, nil
}

func (a *dmAdventuresAdapter) Pages(ctx context.Context, campaignID string, ids []string, v dmscreen.Viewer) (map[string]dmscreen.AdventurePage, error) {
	out := map[string]dmscreen.AdventurePage{}
	if len(ids) == 0 {
		return out, nil
	}
	types, err := a.adventureTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if len(types) == 0 {
		return out, nil
	}
	viewable, err := a.entities.FilterViewableEntityIDs(ctx, campaignID, ids, v.Role, v.UserID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if !viewable[id] {
			continue
		}
		e, err := a.entities.GetByID(ctx, id)
		if err != nil {
			// Trashed or removed between the two reads: absent, not an error.
			if apperror.SafeCode(err) == 404 {
				continue
			}
			return nil, err
		}
		if e.CampaignID != campaignID {
			continue
		}
		if _, ok := types[e.EntityTypeID]; !ok {
			continue
		}
		out[id] = adventurePage(e)
	}
	return out, nil
}

// adventureSearchPage is the page size when Search walks every adventure; it
// is the entities listing's largest accepted page.
const adventureSearchPage = 100

func (a *dmAdventuresAdapter) Search(ctx context.Context, campaignID, query string, v dmscreen.Viewer, limit int) ([]dmscreen.AdventurePage, bool, error) {
	types, err := a.adventureTypes(ctx, campaignID)
	if err != nil {
		return nil, false, err
	}
	if len(types) == 0 {
		return nil, false, nil
	}
	seen := map[string]bool{}
	var pages []dmscreen.AdventurePage
	for typeID := range types {
		// Walk every page of the type when there is no limit, so a chooser
		// that must show all adventures is never cut at one page.
		perPage := limit
		if limit <= 0 {
			perPage = adventureSearchPage
		}
		for page := 1; ; page++ {
			opts := entities.ListOptions{Page: page, PerPage: perPage, Sort: "updated"}
			var list []entities.Entity
			var total int
			// Search wants two characters; a shorter query lists everything
			// instead of failing, since the picker searches as you type.
			if len(strings.TrimSpace(query)) >= 2 {
				list, total, err = a.entities.Search(ctx, campaignID, query, typeID, v.Role, v.UserID, opts)
			} else {
				list, total, err = a.entities.List(ctx, campaignID, typeID, v.Role, v.UserID, opts)
			}
			if err != nil {
				return nil, true, err
			}
			for i := range list {
				if seen[list[i].ID] || list[i].CampaignID != campaignID {
					continue
				}
				if _, ok := types[list[i].EntityTypeID]; !ok {
					continue
				}
				seen[list[i].ID] = true
				pages = append(pages, adventurePage(&list[i]))
			}
			if limit > 0 || len(list) < perPage || page*perPage >= total {
				break
			}
		}
	}
	if limit > 0 && len(pages) > limit {
		pages = pages[:limit]
	}
	return pages, true, nil
}

func (a *dmAdventuresAdapter) CategoryID(ctx context.Context, campaignID string) (int, error) {
	types, err := a.adventureTypes(ctx, campaignID)
	if err != nil {
		return 0, err
	}
	id := 0
	for k := range types {
		if id == 0 || k < id {
			id = k
		}
	}
	return id, nil
}

// adventurePage shapes an Adventures entity for the tab: the sessions and
// status fields make the subtitle, whichever of them the DM filled in.
func adventurePage(e *entities.Entity) dmscreen.AdventurePage {
	var bits []string
	for _, key := range []string{"sessions", "status"} {
		if v, ok := e.FieldsData[key].(string); ok && strings.TrimSpace(v) != "" {
			bits = append(bits, strings.TrimSpace(v))
		}
	}
	return dmscreen.AdventurePage{ID: e.ID, Name: e.Name, TypeName: e.TypeName, Subtitle: strings.Join(bits, " · ")}
}

// foundryReportMaxAge is how old the GM's Foundry players report may be and
// still count: the GM's client re-sends the list as people come and go, so a
// stale list says nothing about who is online now.
const foundryReportMaxAge = 5 * time.Minute

// pageSeenWindow is how long a loaded campaign page counts as "has Chronicle
// open" when no socket is up.
const pageSeenWindow = 5 * time.Minute

// dmBrowserHub is the slice of the websocket hub the presence adapter reads.
type dmBrowserHub interface {
	BrowserUserIDs(campaignID string) []string
	RecentBrowserUsers(campaignID string, within time.Duration) []string
	FoundryPresence(campaignID string) (*time.Time, bool)
}

// dmPresenceAdapter says which of a campaign's players are here. A player is
// here when their browser has a live socket to Chronicle, or loaded a campaign
// page in the last few minutes (sockets alone miss ordinary pages, which open
// none), or when the GM's Foundry client reports them online (and is itself
// connected and fresh).
type dmPresenceAdapter struct {
	members campaigns.CampaignService
	hub     dmBrowserHub
	foundry syncapi.FoundryPlayerRepository
	now     func() time.Time
}

func (a *dmPresenceAdapter) Players(ctx context.Context, campaignID string) ([]dmscreen.PlayerPresence, error) {
	members, err := a.members.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	var reports []syncapi.FoundryPlayer
	_, foundryUp := a.hub.FoundryPresence(campaignID)
	if a.foundry != nil && foundryUp {
		// A failed read only loses the Foundry signal; browser presence stands.
		if reports, err = a.foundry.List(ctx, campaignID); err != nil {
			slog.Warn("dm screen: reading foundry players", slog.String("campaign_id", campaignID), slog.Any("error", err))
			reports = nil
		}
	}
	browser := append(a.hub.BrowserUserIDs(campaignID), a.hub.RecentBrowserUsers(campaignID, pageSeenWindow)...)
	here := hereUsers(browser, reports, foundryUp, a.clock())

	var out []dmscreen.PlayerPresence
	for _, m := range members {
		// A Scribe plays a character like any player; the owner runs the game.
		if m.Role == campaigns.RoleOwner {
			continue
		}
		// A DM grant makes a member a co-DM, who runs the game.
		if granted, err := a.members.IsUserDmGranted(ctx, campaignID, m.UserID); err == nil && granted {
			continue
		}
		out = append(out, dmscreen.PlayerPresence{UserID: m.UserID, Name: m.DisplayName, Here: here[m.UserID]})
	}
	return out, nil
}

func (a *dmPresenceAdapter) clock() time.Time {
	if a.now != nil {
		return a.now()
	}
	return time.Now()
}

// hereUsers merges the two signals: a member is here when either says so.
func hereUsers(browser []string, reports []syncapi.FoundryPlayer, foundryUp bool, now time.Time) map[string]bool {
	inChronicle, inFoundry := presenceSignals(browser, reports, foundryUp, now)
	for id := range inFoundry {
		inChronicle[id] = true
	}
	return inChronicle
}

// presenceSignals keeps the two signals apart, for screens that say which one
// a member is in (the Cut scenes Show sheet). A Foundry row counts only when
// the GM's client is connected now, the row is linked to a member, it says
// online, and the report is recent enough to trust.
func presenceSignals(browser []string, reports []syncapi.FoundryPlayer, foundryUp bool, now time.Time) (inChronicle, inFoundry map[string]bool) {
	inChronicle, inFoundry = map[string]bool{}, map[string]bool{}
	for _, id := range browser {
		inChronicle[id] = true
	}
	if !foundryUp {
		return inChronicle, inFoundry
	}
	for _, p := range reports {
		if p.MemberUserID == "" || !p.Online || now.Sub(p.ReportedAt) > foundryReportMaxAge {
			continue
		}
		inFoundry[p.MemberUserID] = true
	}
	return inChronicle, inFoundry
}

// dmScreenSyncAPIAdapter hands the DM Screen to the sync API for the Foundry
// module, which reads the same View the site panel draws.
type dmScreenSyncAPIAdapter struct {
	svc   dmscreen.Service
	hands *dmscreen.Hands
}

func (a *dmScreenSyncAPIAdapter) Hands(ctx context.Context, campaignID, userID string, role int) (any, error) {
	list, err := a.hands.List(ctx, campaignID, dmscreen.Viewer{UserID: userID, Role: role})
	if err != nil {
		return nil, err
	}
	return map[string]any{"hands": list}, nil
}

func (a *dmScreenSyncAPIAdapter) SetHand(ctx context.Context, campaignID, userID string, role int, playerID string, up, goAhead bool) error {
	return a.hands.Set(ctx, campaignID, dmscreen.Viewer{UserID: userID, Role: role}, playerID, up, goAhead)
}

func (a *dmScreenSyncAPIAdapter) Screen(ctx context.Context, campaignID, userID string, role int) (any, error) {
	return a.svc.Build(ctx, campaignID, dmscreen.Viewer{UserID: userID, Role: role})
}

func (a *dmScreenSyncAPIAdapter) Reveal(ctx context.Context, entityID, campaignID, userID string, role int) (string, error) {
	return a.svc.Reveal(ctx, entityID, campaignID, dmscreen.Viewer{UserID: userID, Role: role})
}

func (a *dmScreenSyncAPIAdapter) SetDowntime(ctx context.Context, campaignID, userID string, role int, open bool) (any, error) {
	return a.svc.SetDowntime(ctx, campaignID, dmscreen.Viewer{UserID: userID, Role: role}, open)
}

func (a *dmScreenSyncAPIAdapter) Respite(ctx context.Context, campaignID, userID string, role int) (any, error) {
	return a.svc.PreviewRespite(ctx, campaignID, dmscreen.Viewer{UserID: userID, Role: role})
}

func (a *dmScreenSyncAPIAdapter) TakeRespite(ctx context.Context, campaignID, userID string, role int, in syncapi.DMScreenRespite) (any, error) {
	return a.svc.TakeRespite(ctx, campaignID, dmscreen.Viewer{UserID: userID, Role: role}, dmscreen.RespiteInput(in))
}

func (a *dmScreenSyncAPIAdapter) UndoRespite(ctx context.Context, campaignID, userID string, role int, undo []syncapi.DMScreenRespiteUndo) (any, error) {
	list := make([]dmscreen.RespiteUndo, 0, len(undo))
	for _, u := range undo {
		list = append(list, dmscreen.RespiteUndo(u))
	}
	return a.svc.UndoRespite(ctx, campaignID, dmscreen.Viewer{UserID: userID, Role: role}, list)
}
