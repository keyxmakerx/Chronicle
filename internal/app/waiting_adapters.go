package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/email"
	"github.com/keyxmakerx/chronicle/internal/notifyprefs"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/encounters"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/waiting"
	"github.com/keyxmakerx/chronicle/internal/systems"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// The waiting list owns no facts; these adapters read them from the plugins
// that do.

// waitingNeeds reads what the campaign's game system says a sheet needs.
type waitingNeeds struct{ sys enabledSystemResolver }

func (n waitingNeeds) screen(ctx context.Context, campaignID string) *systems.DMScreenDef {
	if n.sys == nil {
		return nil
	}
	s := n.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.Info() == nil {
		return nil
	}
	return s.Info().DMScreen
}

// vital are the fields where a sync leaving 0 behind is a loss.
func (n waitingNeeds) vital(ctx context.Context, campaignID string) map[string]bool {
	d := n.screen(ctx, campaignID)
	out := map[string]bool{}
	for _, x := range append(append([]systems.ReadyNeed{}, d.HeroNeeds()...), d.CreatureNeeds()...) {
		out[x.Field] = true
	}
	return out
}

// lacks is which needs a page doesn't meet. A need the page's type has no
// field for is no need: nobody could fill it in.
func lacks(needs []systems.ReadyNeed, fields map[string]any, has func(key string) bool) []waiting.Need {
	var out []waiting.Need
	for _, n := range needs {
		if v := fields[n.Field]; has(n.Field) && (entities.SheetValueBlank(v) || entities.SheetValueZero(v)) {
			out = append(out, waiting.Need{Key: n.Field, Label: n.Label})
		}
	}
	return out
}

type waitingPages interface {
	entities.LayoutAudience
	GetByID(ctx context.Context, id string) (*entities.Entity, error)
	GetEntityTypeByID(ctx context.Context, id int) (*entities.EntityType, error)
	ListByOwner(ctx context.Context, campaignID, ownerUserID string) ([]entities.Entity, error)
	ListClaimed(ctx context.Context, campaignID string, role int, userID string) ([]entities.Entity, error)
	CheckEntityAccess(ctx context.Context, entityID string, role int, userID string) (*entities.EffectivePermission, error)
}

type waitingMembers interface {
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
}

// waitingHeroes implements waiting.HeroSource.
type waitingHeroes struct {
	needs   waitingNeeds
	pages   waitingPages
	members waitingMembers
}

// typeFields remembers each page type's fields over one read.
type typeFields struct {
	pages waitingPages
	got   map[int]*entities.EntityType
}

func (t *typeFields) of(ctx context.Context, id int) *entities.EntityType {
	if et, ok := t.got[id]; ok {
		return et
	}
	et, err := t.pages.GetEntityTypeByID(ctx, id)
	if err != nil {
		et = nil
	}
	if t.got == nil {
		t.got = map[int]*entities.EntityType{}
	}
	t.got[id] = et
	return et
}

func hasField(et *entities.EntityType) func(string) bool {
	keys := map[string]bool{}
	if et != nil {
		for _, f := range et.Fields {
			keys[f.Key] = true
		}
	}
	return func(k string) bool { return keys[k] }
}

func (a *waitingHeroes) Unready(ctx context.Context, campaignID string, v waiting.Viewer) ([]waiting.Hero, error) {
	needs := a.needs.screen(ctx, campaignID).HeroNeeds()
	if len(needs) == 0 || !v.Director {
		return nil, nil
	}
	list, err := a.pages.ListClaimed(ctx, campaignID, int(campaigns.RoleOwner), v.UserID)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	if members, err := a.members.ListMembers(ctx, campaignID); err == nil {
		for _, m := range members {
			names[m.UserID] = m.DisplayName
		}
	}
	types := &typeFields{pages: a.pages}
	var out []waiting.Hero
	for _, e := range list {
		// Somebody who left plays no hero that has to be ready.
		if e.CampaignID != campaignID || e.OwnerUserID == nil || names[*e.OwnerUserID] == "" {
			continue
		}
		if miss := lacks(needs, e.FieldsData, hasField(types.of(ctx, e.EntityTypeID))); len(miss) > 0 {
			out = append(out, waiting.Hero{ID: e.ID, Name: e.Name, PlayerID: *e.OwnerUserID, PlayerName: names[*e.OwnerUserID], Missing: miss})
		}
	}
	return out, nil
}

// Needs is a fingerprint of the package's list.
func (a *waitingHeroes) Needs(ctx context.Context, campaignID string) string {
	needs := a.needs.screen(ctx, campaignID).HeroNeeds()
	if len(needs) == 0 {
		return ""
	}
	h := sha256.New()
	for _, n := range needs {
		_, _ = fmt.Fprintln(h, n.Field)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Mine reads only the heroes userID owns, and of those only what the page
// itself shows that player.
func (a *waitingHeroes) Mine(ctx context.Context, campaignID, userID string) ([]waiting.Hero, error) {
	needs := a.needs.screen(ctx, campaignID).HeroNeeds()
	if len(needs) == 0 || userID == "" {
		return nil, nil
	}
	list, err := a.pages.ListByOwner(ctx, campaignID, userID)
	if err != nil {
		return nil, err
	}
	types := &typeFields{pages: a.pages}
	var out []waiting.Hero
	for i := range list {
		e := &list[i]
		et := types.of(ctx, e.EntityTypeID)
		if e.CampaignID != campaignID || !e.IsOwnedBy(userID) {
			continue
		}
		// A hero that could not be read isn't one that was fixed.
		if et == nil {
			return nil, fmt.Errorf("page type %d of hero %s not read", e.EntityTypeID, e.ID)
		}
		declared := hasField(et)
		if len(lacks(needs, e.FieldsData, declared)) == 0 {
			continue
		}
		ep, err := a.pages.CheckEntityAccess(ctx, e.ID, int(campaigns.RolePlayer), userID)
		if err != nil {
			return nil, err
		}
		if ep == nil || !ep.CanView {
			continue
		}
		kept := map[string]bool{}
		for _, f := range entities.KeptPartsOf(ctx, a.pages, e).FieldRules(e, et.Fields, userID) {
			if f.GMOnly {
				kept[f.Key] = true
			}
		}
		if miss := lacks(needs, e.FieldsData, func(k string) bool { return declared(k) && !kept[k] }); len(miss) > 0 {
			out = append(out, waiting.Hero{ID: e.ID, Name: e.Name, PlayerID: userID, Missing: miss})
		}
	}
	return out, nil
}

// waitingFights is a campaign's fights marked Ready and what their creature
// pages hold.
type waitingFights interface {
	Search(ctx context.Context, campaignID, q string, limit int, v encounters.Viewer) ([]encounters.Summary, int, error)
	Get(ctx context.Context, campaignID, id string, v encounters.Viewer) (*encounters.Encounter, error)
}

// waitingFightsMax bounds the Ready fights one look reads; the list puts Ready
// ones first.
const waitingFightsMax = 10

// waitingCreatures implements waiting.CreatureSource.
type waitingCreatures struct {
	needs waitingNeeds
	pages waitingPages

	// The encounters plugin mounts after this one; until then, and while it is
	// degraded, no creature is on the list.
	mu     sync.RWMutex
	fights waitingFights
}

func (a *waitingCreatures) attach(f waitingFights) {
	a.mu.Lock()
	a.fights = f
	a.mu.Unlock()
}

func (a *waitingCreatures) Unready(ctx context.Context, campaignID string, v waiting.Viewer) ([]waiting.Creature, error) {
	a.mu.RLock()
	fights := a.fights
	a.mu.RUnlock()
	needs := a.needs.screen(ctx, campaignID).CreatureNeeds()
	if len(needs) == 0 || fights == nil || !v.Director {
		return nil, nil
	}
	ev := encounters.Viewer{UserID: v.UserID, VisibilityRole: int(campaigns.RoleOwner)}
	list, _, err := fights.Search(ctx, campaignID, "", waitingFightsMax, ev)
	if err != nil {
		return nil, err
	}
	types := &typeFields{pages: a.pages}
	seen := map[string]bool{}
	var out []waiting.Creature
	for _, s := range list {
		if !s.Ready {
			continue
		}
		enc, err := fights.Get(ctx, campaignID, s.ID, ev)
		if err != nil {
			continue
		}
		for _, c := range enc.Creatures {
			if c.EntityID == "" || seen[c.EntityID] {
				continue
			}
			seen[c.EntityID] = true
			e, err := a.pages.GetByID(ctx, c.EntityID)
			if err != nil || e == nil || e.CampaignID != campaignID {
				continue
			}
			if miss := lacks(needs, e.FieldsData, hasField(types.of(ctx, e.EntityTypeID))); len(miss) > 0 {
				out = append(out, waiting.Creature{ID: e.ID, Name: e.Name, Encounter: enc.Name, Missing: miss})
			}
		}
	}
	return out, nil
}

// waitingSheets implements waiting.EmptiedSource and waiting.PutBacker over
// the sheet history.
type waitingSheets struct {
	needs   waitingNeeds
	pages   waitingPages
	history *entities.SheetHistoryService
}

func (a *waitingSheets) Emptied(ctx context.Context, campaignID string, since time.Time) ([]waiting.Emptied, error) {
	needs := a.needs.screen(ctx, campaignID)
	list, err := a.history.Emptied(ctx, campaignID, since, a.needs.vital(ctx, campaignID), a.pages.GetByID)
	if err != nil {
		return nil, err
	}
	types := &typeFields{pages: a.pages}
	out := make([]waiting.Emptied, 0, len(list))
	for _, s := range list {
		label := waitingLabels(needs, types.of(ctx, s.Entity.EntityTypeID))
		e := waiting.Emptied{EntityID: s.Entity.ID, Name: s.Entity.Name, RowID: s.RowID, At: s.At}
		for _, c := range vitalFirst(s.Lost, a.needs.vital(ctx, campaignID)) {
			e.Lost = append(e.Lost, waiting.Need{Key: c.Key, Label: label(c.Key)})
		}
		out = append(out, e)
	}
	return out, nil
}

func vitalFirst(in []entities.SheetFieldChange, vital map[string]bool) []entities.SheetFieldChange {
	var first, rest []entities.SheetFieldChange
	for _, c := range in {
		if vital[c.Key] {
			first = append(first, c)
		} else {
			rest = append(rest, c)
		}
	}
	return append(first, rest...)
}

// waitingLabels words a field as the game system's needs do, else as the
// page type does, else from its key.
func waitingLabels(d *systems.DMScreenDef, et *entities.EntityType) func(string) string {
	words := map[string]string{}
	if et != nil {
		for _, f := range et.Fields {
			words[f.Key] = f.Label
		}
	}
	for _, n := range append(append([]systems.ReadyNeed{}, d.CreatureNeeds()...), d.HeroNeeds()...) {
		words[n.Field] = n.Label
	}
	return func(k string) string {
		if w := strings.TrimSpace(words[k]); w != "" {
			return w
		}
		return strings.ReplaceAll(k, "_", " ")
	}
}

func (a *waitingSheets) page(ctx context.Context, campaignID, entityID string) (*entities.Entity, error) {
	e, err := a.pages.GetByID(ctx, entityID)
	if err != nil {
		return nil, err
	}
	if e == nil || e.CampaignID != campaignID {
		return nil, apperror.NewNotFound("page not found")
	}
	return e, nil
}

// Preview implements waiting.PutBacker.
func (a *waitingSheets) Preview(ctx context.Context, campaignID, entityID string, rowID int64) (*waiting.PutBack, error) {
	e, err := a.page(ctx, campaignID, entityID)
	if err != nil {
		return nil, err
	}
	vital := a.needs.vital(ctx, campaignID)
	lost, err := a.history.LostIn(ctx, e, rowID, vital)
	if err != nil {
		return nil, err
	}
	if len(lost) == 0 {
		return nil, apperror.NewConflict("nothing is left to put back")
	}
	label := waitingLabels(a.needs.screen(ctx, campaignID), (&typeFields{pages: a.pages}).of(ctx, e.EntityTypeID))
	out := &waiting.PutBack{Name: e.Name}
	for _, c := range vitalFirst(lost, vital) {
		text := entities.SheetValueText(c.Old)
		if r := []rune(text); len(r) > 120 {
			text = string(r[:119]) + "…"
		}
		out.Values = append(out.Values, waiting.PutBackValue{Label: label(c.Key), Value: text})
	}
	return out, nil
}

// PutBack implements waiting.PutBacker.
func (a *waitingSheets) PutBack(ctx context.Context, campaignID, entityID string, rowID int64, userID string) error {
	e, err := a.page(ctx, campaignID, entityID)
	if err != nil {
		return err
	}
	_, err = a.history.PutBackLost(ctx, e, rowID, a.needs.vital(ctx, campaignID), userID)
	return err
}

// waitingRequests implements waiting.RequestSource from the campaign home's
// "Needs you" rows, so the two never disagree about what waits.
type waitingRequests struct {
	needs func(ctx context.Context, campaignID, ownerID string) ([]campaigns.NeedsYouItem, error)
}

func (a waitingRequests) Requests(ctx context.Context, campaignID, ownerID string) ([]waiting.Request, error) {
	rows, err := a.needs(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	var out []waiting.Request
	for _, r := range rows {
		one := r.Count == 1
		pick := func(single, many string) string {
			if one {
				return single
			}
			return many
		}
		w := waiting.Request{Key: r.ID, URL: r.URL, Count: r.Count, Why: r.Rest + "."}
		switch r.ID {
		case "foundry":
			w.Title, w.Why = "Foundry stopped answering", r.Rest+". Changes don’t reach either side until it’s back."
		case "ai":
			w.Title, w.Why = pick("Your AI asks for a change", "Your AI asks for changes"), r.Rest+". Nothing changes until you say yes."
		case "entries":
			w.Title = pick("A player’s own entry waits for you", "Players’ own entries wait for you")
		case "buying":
			w.Title = pick("A player wants to buy or move something", "Players want to buy or move things")
		case "sheets":
			w.Title = pick("A sheet changed in Foundry", "Sheets changed in Foundry")
		case "asks":
			w.Title = pick("A player asked you something", "Players asked you things")
		default:
			// News, such as pages players changed, is not a job.
			continue
		}
		out = append(out, w)
	}
	return out, nil
}

// waitingNights implements waiting.NightSource.
type waitingNights struct{ nights sessions.NightRecords }

// waitingNightOver is how long after its start a night is still the next one.
const waitingNightOver = 6 * time.Hour

func (a waitingNights) Next(ctx context.Context, campaignID string, now time.Time) (*waiting.Night, error) {
	list, err := a.nights.PlannedNights(ctx, campaignID, now)
	if err != nil {
		return nil, err
	}
	var next *sessions.PlannedNight
	for i := range list {
		if list[i].At.After(now.Add(-waitingNightOver)) && (next == nil || list[i].At.Before(next.At)) {
			next = &list[i]
		}
	}
	if next == nil {
		return nil, nil
	}
	return &waiting.Night{Key: next.SessionID + ":" + next.Date, Date: next.Date}, nil
}

// waitingPeople implements waiting.PeopleSource and waiting.Reader, and hears
// about field writes so a loss is noticed without reading every campaign.
type waitingPeople struct {
	campaigns campaigns.CampaignService
	users     interface {
		GetUser(ctx context.Context, userID string) (*auth.User, error)
	}

	mu     sync.Mutex
	synced map[string]time.Time
}

// FieldsChanged implements entities.FieldChangeObserver.
func (a *waitingPeople) FieldsChanged(ctx context.Context, e *entities.Entity, _, _ map[string]any) error {
	if src, _ := changesource.From(ctx); src.Kind != changesource.KindFoundry {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.synced == nil {
		a.synced = map[string]time.Time{}
	}
	a.synced[e.CampaignID] = time.Now()
	return nil
}

func (a *waitingPeople) SyncedSince(_ context.Context, since time.Time) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for id, at := range a.synced {
		if at.Before(since) {
			delete(a.synced, id)
			continue
		}
		out = append(out, id)
	}
	return out, nil
}

func (a *waitingPeople) Campaigns(ctx context.Context) ([]string, error) {
	var out []string
	for page := 1; ; page++ {
		list, total, err := a.campaigns.ListAll(ctx, campaigns.ListOptions{Page: page, PerPage: 100})
		if err != nil {
			return nil, err
		}
		for _, c := range list {
			if c.ArchivedAt == nil {
				out = append(out, c.ID)
			}
		}
		if len(list) == 0 || page*100 >= total {
			return out, nil
		}
	}
}

// Zone implements waiting.Reader.
func (a *waitingPeople) Zone(ctx context.Context, userID string) *time.Location {
	u, err := a.users.GetUser(ctx, userID)
	if err != nil || u == nil || u.Timezone == nil || *u.Timezone == "" {
		return time.UTC
	}
	return timeutil.LoadLocation(*u.Timezone)
}

func (a *waitingPeople) People(ctx context.Context, campaignID string) ([]waiting.Person, error) {
	members, err := a.campaigns.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]waiting.Person, 0, len(members))
	for _, m := range members {
		v, err := a.viewer(ctx, campaignID, m.UserID, m.Role)
		if err != nil {
			return nil, err
		}
		out = append(out, waiting.Person{UserID: m.UserID, Name: m.DisplayName, Director: v.Director, Owner: v.Owner, Zone: a.Zone(ctx, m.UserID)})
	}
	return out, nil
}

func (a *waitingPeople) viewer(ctx context.Context, campaignID, userID string, role campaigns.Role) (waiting.Viewer, error) {
	v := waiting.Viewer{UserID: userID, Owner: role >= campaigns.RoleOwner}
	v.Director = v.Owner
	if !v.Owner {
		granted, err := a.campaigns.IsUserDmGranted(ctx, campaignID, userID)
		if err != nil {
			return waiting.Viewer{}, err
		}
		v.Director = granted
	}
	return v, nil
}

// Memberships implements waiting.Reader.
func (a *waitingPeople) Memberships(ctx context.Context, userID string, limit int) ([]waiting.Membership, error) {
	list, _, err := a.campaigns.List(ctx, userID, campaigns.ListOptions{Page: 1, PerPage: limit})
	if err != nil {
		return nil, err
	}
	var out []waiting.Membership
	for _, c := range list {
		if c.ArchivedAt != nil {
			continue
		}
		m, err := a.campaigns.GetMember(ctx, c.ID, userID)
		if err != nil || m == nil {
			continue
		}
		v, err := a.viewer(ctx, c.ID, userID, m.Role)
		if err != nil {
			continue
		}
		out = append(out, waiting.Membership{CampaignID: c.ID, Name: c.Name, Viewer: v})
	}
	return out, nil
}

// waitingBell is the sessions service's bell.
type waitingBell interface {
	NotifyUsersWithAction(ctx context.Context, userIDs []string, campaignID, ntype, message, detail, action, link string) error
}

// waitingMailer sends mail when the site has it set up.
type waitingMailer interface {
	IsConfigured(ctx context.Context) bool
	SendHTMLMail(ctx context.Context, to []string, subject, plainBody, htmlBody string) error
}

// waitingRinger implements waiting.Ringer: the bell, and an email to whoever
// asked for one.
type waitingRinger struct {
	bell      waitingBell
	mail      waitingMailer
	campaigns interface {
		GetByID(ctx context.Context, id string) (*campaigns.Campaign, error)
		GetMember(ctx context.Context, campaignID, userID string) (*campaigns.CampaignMember, error)
	}
	prefs interface {
		AllowedRecipients(ctx context.Context, ids []string, category string, ch notifyprefs.Channel) []string
		GetUser(ctx context.Context, userID string) (*auth.User, error)
	}
	baseURL string
}

func (r *waitingRinger) Ring(ctx context.Context, in waiting.Ring) error {
	err := r.bell.NotifyUsersWithAction(ctx, []string{in.UserID}, in.CampaignID, in.Type, in.Title, in.Detail, in.Action, in.URL)
	// The email must not wait for the bell, nor fail it: a message that went
	// out once would be sent again by a retry.
	if mailErr := r.email(ctx, in); mailErr != nil {
		slog.Warn("waiting: email not sent", slog.String("user_id", in.UserID), slog.Any("error", mailErr))
	}
	return err
}

func (r *waitingRinger) email(ctx context.Context, in waiting.Ring) error {
	cat := notifyprefs.CategoryForBellType(in.Type)
	if cat == "" || r.mail == nil || !r.mail.IsConfigured(ctx) ||
		len(r.prefs.AllowedRecipients(ctx, []string{in.UserID}, cat, notifyprefs.Email)) == 0 {
		return nil
	}
	m, err := r.campaigns.GetMember(ctx, in.CampaignID, in.UserID)
	if err != nil || m == nil || m.IsGuest {
		return err
	}
	u, err := r.prefs.GetUser(ctx, in.UserID)
	if err != nil {
		return err
	}
	if u == nil || strings.TrimSpace(u.Email) == "" {
		return nil
	}
	c, err := r.campaigns.GetByID(ctx, in.CampaignID)
	if err != nil {
		return err
	}
	if c == nil {
		return errors.New("campaign not found")
	}
	title := in.Mail
	if title == "" {
		title = in.Title
	}
	// An inbox is read over shoulders and forwarded: the name and the link,
	// and never in.Detail, which says what is missing.
	msg := email.Message{
		Campaign: c.Name, Accent: c.ParseSettings().AccentColor, Title: title,
		Answers:  []email.Answer{{Label: in.Action, URL: r.baseURL + in.URL}},
		Why:      "You get this because \"" + notifyprefs.LabelOf(cat) + "\" is on for email.",
		PrefsURL: r.baseURL + "/account#notifications",
	}
	plain, html, err := email.Render(campaigns.EmailLayoutOf(c), msg)
	if err != nil {
		return err
	}
	return r.mail.SendHTMLMail(ctx, []string{u.Email}, title+" · "+c.Name, plain, html)
}

// waitingStrip is the player's banner: their own hero that isn't ready.
func waitingStrip(svc waiting.Service, folk *waitingPeople) func(ctx context.Context, userID string) *sessions.Callout {
	return func(ctx context.Context, userID string) *sessions.Callout {
		s, err := svc.Strip(ctx, userID, time.Now().In(folk.Zone(ctx, userID)))
		if err != nil {
			slog.Warn("waiting: banner unavailable", slog.Any("error", err))
		}
		if err != nil || s == nil {
			return nil
		}
		return &sessions.Callout{
			Message: s.Title + ". " + s.Why, Link: s.URL, Action: s.Label,
			DismissURL: waiting.ListURL(s.CampaignID) + "/hide", DismissKey: s.Key(),
		}
	}
}

// waitingSyncAPI serves the Director's list to the Foundry module. The list is
// the one the web bell reads; who asks is worked out from their membership,
// not taken from the key.
type waitingSyncAPI struct {
	svc    waiting.Service
	folk   *waitingPeople
	putter waiting.PutBacker
}

func (a *waitingSyncAPI) who(ctx context.Context, campaignID, userID string) (waiting.Viewer, time.Time, error) {
	m, err := a.folk.campaigns.GetMember(ctx, campaignID, userID)
	if err != nil {
		return waiting.Viewer{}, time.Time{}, err
	}
	v, err := a.folk.viewer(ctx, campaignID, userID, m.Role)
	if err == nil && !v.Director {
		err = apperror.NewForbidden("this list is for the people running this campaign")
	}
	return v, time.Now().In(a.folk.Zone(ctx, userID)), err
}

// Lines implements syncapi.WaitingProvider.
func (a *waitingSyncAPI) Lines(ctx context.Context, campaignID, userID string) (any, error) {
	v, now, err := a.who(ctx, campaignID, userID)
	if err != nil {
		return nil, err
	}
	lines, err := a.svc.Director(ctx, campaignID, v, now)
	if err != nil {
		return nil, err
	}
	return map[string]any{"lines": lines, "total": waiting.Count(lines)}, nil
}

func (a *waitingSyncAPI) Hide(ctx context.Context, campaignID, userID, key string) error {
	v, now, err := a.who(ctx, campaignID, userID)
	if err != nil {
		return err
	}
	return a.svc.Hide(ctx, campaignID, v, key, now)
}

func (a *waitingSyncAPI) Remind(ctx context.Context, campaignID, userID, key string) error {
	v, now, err := a.who(ctx, campaignID, userID)
	if err != nil {
		return err
	}
	return a.svc.Remind(ctx, campaignID, v, key, now)
}

func (a *waitingSyncAPI) mayPutBack(ctx context.Context, campaignID, userID string) error {
	if a.putter == nil {
		return apperror.NewNotFound("nothing to put back")
	}
	_, _, err := a.who(ctx, campaignID, userID)
	return err
}

func (a *waitingSyncAPI) PutBackPreview(ctx context.Context, campaignID, userID, entityID string, row int64) (any, error) {
	if err := a.mayPutBack(ctx, campaignID, userID); err != nil {
		return nil, err
	}
	return a.putter.Preview(ctx, campaignID, entityID, row)
}

func (a *waitingSyncAPI) PutBack(ctx context.Context, campaignID, userID, entityID string, row int64) error {
	if err := a.mayPutBack(ctx, campaignID, userID); err != nil {
		return err
	}
	return a.putter.PutBack(ctx, campaignID, entityID, row, userID)
}
