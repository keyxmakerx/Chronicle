package sessions

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// AIGameNights is the game nights' part of the AI engine (aiplug): the
// `game-night` block an AI can ask to write and the `game-nights` lookup.
// Matched by name, with `date` telling apart two nights of the same name, or
// picking one date of a series; the block's body is that night's recap, which
// every member can read.
type AIGameNights struct {
	store aiNightStore
	// recapText writes a stored recap as the text a block's body holds; nil
	// answers without recaps.
	recapText func(html *string) (string, error)
}

// NewAIGameNights builds the AI part over the sessions service. members
// lets a new night invite everyone, as the Game nights page does.
// accountZone names a user's account time zone, "" when they set none; nil
// reads only the zone they gave for the campaign. recapText must mark GM-only
// passages, or a recap read and sent back would show them to players.
func NewAIGameNights(svc SessionService, members campaigns.MemberLister, accountZone func(ctx context.Context, userID string) string, recapText func(html *string) (string, error)) *AIGameNights {
	return &AIGameNights{store: serviceNights{svc: svc, members: members, accountZone: accountZone}, recapText: recapText}
}

var (
	_ aiplug.Kind    = (*AIGameNights)(nil)
	_ aiplug.Briefed = (*AIGameNights)(nil)
	_ aiplug.Lookup  = (*AIGameNights)(nil)
)

// aiNightStore is the service as the AI part needs it. It keeps the
// service's own rules (statuses, soft delete, recap sanitizing); the AI part
// only hands it IDs it listed for the same campaign.
type aiNightStore interface {
	List(ctx context.Context, campaignID string) ([]aiNight, error)
	// Create makes the night and invites every member; it sends no email.
	Create(ctx context.Context, campaignID string, a aiplug.Actor, in aiNightInput) (string, error)
	// Update saves the night's details. A move rings the bell of everyone
	// who had answered and asks them to check again, as the owner's own
	// move does; it sends no email.
	Update(ctx context.Context, campaignID, id string, in aiNightInput) error
	// SetRecap and Recap take the date of a series' night, "" for the row's
	// own recap.
	SetRecap(ctx context.Context, id, date string, recapJSON, recapHTML *string) error
	// Recap is the night's stored recap, nil while it has none.
	Recap(ctx context.Context, id, date string) (*string, error)
	// LaterNight reports whether date is a night of the series other than its
	// own date, so it has a recap of its own.
	LaterNight(ctx context.Context, id, date string) (bool, error)
	// WrittenNights are the series' other dates that hold a recap.
	WrittenNights(ctx context.Context, id string) ([]string, error)
	// Delete moves the night to the restorable trash and rings the bell of
	// everyone who had answered; it sends no email.
	Delete(ctx context.Context, campaignID, id string) error
}

// aiNight is a stored game night as the AI sees it.
type aiNight struct {
	ID, Name, Date, Time, Status, Summary string
	// Twin is set when another night has the same name and date, so only the
	// ID tells them apart.
	Twin bool
	// Repeats says how a series repeats, "" for a single night.
	Repeats string
}

// aiNightInput is the night's details; a nil field is left as it is on update.
type aiNightInput struct {
	Name, Date, Time, Status, Summary *string
}

func (*AIGameNights) Name() string  { return "game-night" }
func (*AIGameNights) Label() string { return "Game night" }
func (*AIGameNights) Brief() string {
	return "game nights (play sessions): the real-world date and time, a one-line summary, played or cancelled, and the recap every member reads"
}
func (*AIGameNights) Doc() string {
	return "A game night (a play session), matched by `name`; when two share a name, `date` picks one, and when they share the date too, `id` from the game-nights lookup does. Keys: `date` (the real-world day, YYYY-MM-DD), `time` (24-hour HH:MM), `summary` (one line), `status` (planned, played or cancelled), `rename_to`. The body is the night's recap, which every member of the campaign can read; on update a body replaces the recap and no body keeps it, so read the night with the game-nights lookup first and send its recap back with your changes. A repeating game night has a recap for each of its dates: add `date` with the night's own day to read or write that one, giving no other key; without `date` the body is the recap of the series' first date as listed. A new night invites every member, as the Game nights page does. Moving or removing a night tells everyone who had answered in Chronicle and asks them to check their answer again. No change you ask for sends an email. Removing a night moves it to the trash, where the owner can restore it.\n\n```\n---\nkind: game-night\nname: Session 13\ndate: 2026-10-24\ntime: \"19:30\"\nsummary: The siege of Harrowmere\n---\n```\n\n```\n---\nkind: game-night\naction: update\nname: Session 12\nstatus: played\n---\nThe party broke the siege at dawn and Corvin lost his shield.\n```"
}

// nightStatus maps the words an AI may write onto the stored statuses.
var nightStatus = map[string]string{
	"planned": StatusPlanned, "scheduled": StatusPlanned,
	"played": StatusCompleted, "completed": StatusCompleted, "done": StatusCompleted,
	"cancelled": StatusCancelled, "canceled": StatusCancelled,
}

// nightWords is the plain word for a stored status.
var nightWords = map[string]string{StatusPlanned: "planned", StatusCompleted: "played", StatusCancelled: "cancelled"}

// input reads and checks the night's keys; only written keys are set.
func (k *AIGameNights) input(r aiplug.Record) (aiNightInput, error) {
	var in aiNightInput
	if r.Has("date") {
		d := r.Date("date")
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return in, aiplug.BadRequestf("date: %q is not a day written YYYY-MM-DD", d)
		}
		in.Date = &d
	}
	if r.Has("time") {
		t := r.Str("time")
		if _, err := time.Parse("15:04", t); err != nil {
			return in, aiplug.BadRequestf("time: %q is not a 24-hour time written HH:MM", t)
		}
		in.Time = &t
	}
	if r.Has("status") {
		s, ok := nightStatus[strings.ToLower(r.Str("status"))]
		if !ok {
			return in, aiplug.BadRequestf("status: %q is not planned, played or cancelled", r.Str("status"))
		}
		in.Status = &s
	}
	if r.Has("summary") {
		s := r.Str("summary")
		in.Summary = &s
	}
	if s := r.Str("rename_to"); s != "" {
		in.Name = &s
	}
	return in, nil
}

// find is the stored night the record names, or nil. Two nights of the same
// name need `date` to choose. When `date` is instead a later night of a
// series, that series is returned with the date.
func (k *AIGameNights) find(ctx context.Context, campaignID string, r aiplug.Record) (*aiNight, string, error) {
	list, err := k.store.List(ctx, campaignID)
	if err != nil {
		return nil, "", err
	}
	var hits []aiNight
	for _, n := range list {
		if aiplug.SameName(n.Name, r.Name) && (!r.Has("id") || n.ID == r.Str("id")) {
			hits = append(hits, n)
		}
	}
	if r.Has("date") {
		d := r.Date("date")
		var same, series []aiNight
		for _, n := range hits {
			if n.Date == d {
				same = append(same, n)
			}
		}
		if len(same) == 0 {
			for _, n := range hits {
				ok, err := k.store.LaterNight(ctx, n.ID, d)
				if err != nil {
					return nil, "", err
				}
				if ok {
					series = append(series, n)
				}
			}
			// A row that is played or no longer repeats still holds the
			// dated records the lookup lists, so `date` reaches those too.
			if len(series) == 1 {
				return &series[0], d, nil
			}
		}
		if len(hits) > 1 {
			hits = same
		}
	}
	switch len(hits) {
	case 0:
		return nil, "", nil
	case 1:
		return &hits[0], "", nil
	}
	if r.Has("date") {
		return nil, "", aiplug.BadRequestf("more than one game night is called %s on %s; add the `id:` the game-nights lookup gives each", aiplug.Quote(r.Name), r.Date("date"))
	}
	return nil, "", aiplug.BadRequestf("more than one game night is called %s; add `date:` to pick one", aiplug.Quote(r.Name))
}

// match is the night a change applies to. night is set when only that date of
// a series is meant, which only its recap can be; `date` is then taken out of
// in, so the series does not move. A lone `date` with no body still moves it.
func (k *AIGameNights) match(ctx context.Context, campaignID string, r aiplug.Record, in *aiNightInput) (hit *aiNight, night string, err error) {
	hit, night, err = k.find(ctx, campaignID, r)
	if err != nil || night == "" || r.Action == aiplug.ActionCreate {
		return hit, "", err
	}
	if r.Action == aiplug.ActionDelete {
		return nil, "", aiplug.BadRequestf("removing %s removes every night of the series; leave `date` out if that is meant", aiplug.Quote(r.Name))
	}
	rest := *in
	rest.Date = nil
	if strings.TrimSpace(r.Body) == "" {
		if rest == (aiNightInput{}) {
			return hit, "", nil
		}
	} else if rest == (aiNightInput{}) {
		*in = rest
		return hit, night, nil
	}
	return nil, "", aiplug.BadRequestf("%s is one night of that repeating game night, and only its recap can be written by date; leave the other keys out, or leave `date` out to change the series", night)
}

func nightLine(in aiNightInput, existing *aiNight) string {
	var parts []string
	if in.Date != nil {
		w := "on " + *in.Date
		if in.Time != nil {
			w += " at " + *in.Time
		}
		parts = append(parts, w)
	} else if in.Time != nil {
		parts = append(parts, "at "+*in.Time)
	}
	if in.Status != nil && (existing == nil || existing.Status != *in.Status) {
		parts = append(parts, "marked "+nightWords[*in.Status])
	}
	if in.Summary != nil {
		parts = append(parts, "summary "+aiplug.Quote(*in.Summary))
	}
	if in.Name != nil {
		parts = append(parts, "renamed to "+aiplug.Quote(*in.Name))
	}
	return strings.Join(parts, ", ")
}

// Plan checks a block for the review screen. Game nights are the
// Director's, so only the owner or a co-DM may change them.
func (k *AIGameNights) Plan(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) aiplug.Plan {
	if !a.CanAuthorDmOnly() {
		return aiplug.Plan{Error: "only the owner or a co-DM can change game nights"}
	}
	if r.Name == "" {
		return aiplug.Plan{Error: "a game night needs a name"}
	}
	in, err := k.input(r)
	if err != nil {
		return aiplug.Plan{Error: aiplug.PlanError(err)}
	}
	hit, night, err := k.match(ctx, campaignID, r, &in)
	if err != nil {
		return aiplug.Plan{Error: aiplug.PlanError(err)}
	}
	recap := strings.TrimSpace(r.Body) != ""
	switch r.Action {
	case aiplug.ActionCreate:
		if hit != nil && (in.Date == nil || hit.Date == *in.Date) {
			return aiplug.Plan{Error: "a game night called " + aiplug.Quote(r.Name) + " already exists; use action: update"}
		}
		s := nightLine(in, nil)
		if s == "" {
			s = "no date yet"
		}
		s += "; invites every member"
		if recap {
			s += "; with a recap every member can read"
		}
		return aiplug.Plan{Summary: s}
	case aiplug.ActionUpdate:
		if hit == nil {
			return aiplug.Plan{Error: "no game night called " + aiplug.Quote(r.Name)}
		}
		s := nightLine(in, hit)
		if recap {
			if s != "" {
				s += "; "
			}
			s += "replaces the recap, which every member can read"
			if hit.Repeats != "" || night != "" {
				if on := cmp.Or(night, hit.Date); on != "" {
					s += " (the night of " + on + ")"
				}
			}
		}
		if s == "" {
			return aiplug.Plan{Error: "nothing to change: name a key to change, or write the recap below the front matter"}
		}
		return aiplug.Plan{Summary: s}
	default:
		if hit == nil {
			return aiplug.Plan{Error: "no game night called " + aiplug.Quote(r.Name)}
		}
		return aiplug.Plan{Summary: "moves it to the trash, where the owner can restore it"}
	}
}

// Apply writes an approved block, re-planning it first.
func (k *AIGameNights) Apply(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) error {
	if p := k.Plan(ctx, campaignID, a, r); p.Error != "" {
		return apperror.NewBadRequest(p.Error)
	}
	in, err := k.input(r)
	if err != nil {
		return err
	}
	j, h, err := r.BodyEntry()
	if err != nil {
		return err
	}
	if r.Action == aiplug.ActionCreate {
		name := r.Name
		in.Name = &name
		id, err := k.store.Create(ctx, campaignID, a, in)
		if err != nil || h == nil {
			return err
		}
		return k.store.SetRecap(ctx, id, "", j, h)
	}
	hit, night, err := k.match(ctx, campaignID, r, &in)
	if err != nil {
		return err
	}
	if hit == nil {
		return apperror.NewBadRequest("it changed while you were reviewing; check it again")
	}
	if r.Action == aiplug.ActionDelete {
		return k.store.Delete(ctx, campaignID, hit.ID)
	}
	if in != (aiNightInput{}) {
		if err := k.store.Update(ctx, campaignID, hit.ID, in); err != nil {
			return err
		}
	}
	if h != nil {
		return k.store.SetRecap(ctx, hit.ID, night, j, h)
	}
	return nil
}

// Export lists every game night in the block's own format, so an AI can
// update or remove one by name. Recaps are left out: the export's Sessions
// section already carries them.
func (k *AIGameNights) Export(ctx context.Context, campaignID string, a aiplug.Actor) (string, error) {
	if !a.CanAuthorDmOnly() {
		return "", nil
	}
	list, err := k.store.List(ctx, campaignID)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, n := range list {
		b.WriteString("---\nkind: game-night\nname: " + aiplug.Quote(n.Name) + "\n")
		if n.Twin {
			b.WriteString("id: " + n.ID + "\n")
		}
		if n.Date != "" {
			b.WriteString("date: " + n.Date + "\n")
		}
		if n.Time != "" {
			b.WriteString("time: " + aiplug.Quote(n.Time) + "\n")
		}
		if w := nightWords[n.Status]; w != "" {
			b.WriteString("status: " + w + "\n")
		}
		if n.Summary != "" {
			b.WriteString("summary: " + aiplug.Quote(n.Summary) + "\n")
		}
		b.WriteString("---\n\n")
	}
	return b.String(), nil
}

// LookupInfo describes `what: game-nights` and its tool.
func (*AIGameNights) LookupInfo() aiplug.LookupInfo {
	return aiplug.LookupInfo{
		What: "game-nights", Aliases: []string{"game-night"}, Keys: "`night` (a game night's name, optional, to read its recap), `date` (with `night`, when two share a name), `id` (when they share the date too)",
		Brief: "the campaign's game nights: name, date, time, status, summary and how a series repeats, and with `night` that night's recap (owner and co-DM only)",
		Tool: aiplug.Tool{
			Name: "game_nights", Title: "Game nights", Did: "Listed the game nights",
			Desc: "The campaign's game nights: name, date, time, status, summary and how a series repeats. With `night` (a game night's name), that night with its recap in full, as a game-night block's body holds it.",
			Args: []aiplug.Arg{{Key: "night", Desc: "A game night's name, to read its recap; leave out for every night"},
				{Key: "date", Desc: "With `night`, the day it is on (YYYY-MM-DD), when two nights share a name"},
				{Key: "id", Desc: "With `night`, the id the list gives, when two nights share a name and a date"}},
		},
	}
}

// line is one night in the list and at the head of its own answer.
func (n aiNight) line() string {
	line := "- " + n.Name
	var parts []string
	if when := strings.TrimSpace(n.Date + " " + n.Time); when != "" {
		parts = append(parts, when)
	}
	if w := nightWords[n.Status]; w != "" {
		parts = append(parts, w)
	}
	if n.Repeats != "" {
		parts = append(parts, n.Repeats)
	}
	if n.Twin {
		parts = append(parts, "id "+n.ID)
	}
	if len(parts) > 0 {
		line += ": " + strings.Join(parts, ", ")
	}
	if s := strings.TrimSpace(n.Summary); s != "" {
		line += ". " + aiplug.OneLine(s, 140)
	}
	return line
}

// oneNight is one night with its recap.
func (k *AIGameNights) oneNight(ctx context.Context, campaignID string, r aiplug.Record) (string, string, error) {
	hit, night, err := k.find(ctx, campaignID, r)
	if err != nil {
		return "Game nights", "", err
	}
	if hit == nil {
		return "Game nights", "", aiplug.BadRequestf("no game night called %s", aiplug.Quote(r.Name))
	}
	var b strings.Builder
	b.WriteString("## Game night\n\n" + hit.line() + "\n\n")
	heading := "### Recap"
	// Not only series: a row that stopped repeating keeps its dated recaps.
	others, err := k.store.WrittenNights(ctx, hit.ID)
	if err != nil {
		return "Game nights", "", err
	}
	if len(others) > 0 {
		b.WriteString("Other dates of this series with a recap: " + strings.Join(others, ", ") + ". Add `date` to read one.\n\n")
	}
	if hit.Repeats != "" || night != "" || len(others) > 0 {
		if on := cmp.Or(night, hit.Date); on != "" {
			heading += ", " + on
		}
	}
	b.WriteString(heading + "\n\n")
	text := ""
	if k.recapText != nil {
		html, err := k.store.Recap(ctx, hit.ID, night)
		if err != nil {
			return "Game nights", "", err
		}
		if text, err = k.recapText(html); err != nil {
			return "Game nights", "", err
		}
	}
	if text = strings.TrimSpace(text); text == "" {
		text = "None written yet."
	} else if strings.Contains(text, "{gm{") {
		// Only a page's body takes the markers back.
		b.WriteString("This recap has GM-only passages, between {gm{ and }gm}. A game-night block can't write them, and a body without them would remove them, so ask the owner to change this recap by hand.\n\n")
	}
	b.WriteString(text + "\n")
	return "Game night · " + hit.Name, b.String(), nil
}

// Answer lists the game nights, or reads the one `night` names. They are Director content, as the block
// is, so a player's view gets a refusal.
func (k *AIGameNights) Answer(ctx context.Context, campaignID string, a aiplug.Actor, r aiplug.Record) (string, string, error) {
	chip := "Game nights"
	if !a.CanAuthorDmOnly() {
		return chip, "", aiplug.BadRequestf("game nights are left out in Safe privacy; choose Permitted to include them")
	}
	if want := strings.TrimSpace(r.Str("night")); want != "" {
		r.Name = want
	}
	if r.Name != "" {
		return k.oneNight(ctx, campaignID, r)
	}
	list, err := k.store.List(ctx, campaignID)
	if err != nil {
		return chip, "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "## Game nights (%d)\n\n", len(list))
	var lines []string
	for _, n := range list {
		lines = append(lines, n.line())
	}
	if len(lines) == 0 {
		b.WriteString("None yet.\n")
	}
	aiplug.WriteLinesPiece(&b, lines, aiplug.PieceOf(r))
	return fmt.Sprintf("Game nights · %d", len(list)), b.String(), nil
}

// Pieced says Answer cuts its own list by `piece`, so the engine does not.
func (k *AIGameNights) Pieced() {}

// serviceNights is aiNightStore over the sessions service.
type serviceNights struct {
	svc         SessionService
	members     campaigns.MemberLister
	accountZone func(ctx context.Context, userID string) string
}

// zoneFor is the zone a time the AI wrote is meant in: the reviewer's own,
// as on the Game nights page. nil when they set none, which reads as the
// time typed rather than a guess. Without a zone the reminders and the
// countdown take the time as UTC and come hours off.
func (g serviceNights) zoneFor(ctx context.Context, campaignID, userID string) *string {
	if zones, err := g.svc.CampaignMemberZones(ctx, campaignID); err == nil && timeutil.IsValidLocation(zones[userID]) {
		z := zones[userID]
		return &z
	}
	if g.accountZone != nil {
		if z := g.accountZone(ctx, userID); timeutil.IsValidLocation(z) {
			return &z
		}
	}
	return nil
}

func (g serviceNights) List(ctx context.Context, campaignID string) ([]aiNight, error) {
	list, err := g.svc.ListSessions(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]aiNight, 0, len(list))
	for _, s := range list {
		n := aiNight{ID: s.ID, Name: s.Name, Status: s.Status, Repeats: repeatWords(s)}
		if s.ScheduledDate != nil {
			n.Date = *s.ScheduledDate
		}
		if s.ScheduledTime != nil {
			n.Time = *s.ScheduledTime
		}
		if s.Summary != nil {
			n.Summary = *s.Summary
		}
		out = append(out, n)
	}
	markTwins(out)
	return out, nil
}

// markTwins marks the nights that share both name and date with another.
func markTwins(list []aiNight) {
	for i := range list {
		for j := range list[:i] {
			if aiplug.SameName(list[i].Name, list[j].Name) && list[i].Date == list[j].Date {
				list[i].Twin, list[j].Twin = true, true
			}
		}
	}
}

func (g serviceNights) Recap(ctx context.Context, id, date string) (*string, error) {
	s, err := g.svc.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}
	night, err := g.svc.ResolveNight(ctx, s, date)
	if err != nil {
		return nil, err
	}
	return night.RecapHTML, nil
}

func (g serviceNights) LaterNight(ctx context.Context, id, date string) (bool, error) {
	s, err := g.svc.GetSession(ctx, id)
	if err != nil {
		return false, err
	}
	night, err := g.svc.ResolveNight(ctx, s, date)
	if apperror.SafeCode(err) == http.StatusBadRequest {
		return false, nil
	}
	return err == nil && night.Slot != "", err
}

func (g serviceNights) WrittenNights(ctx context.Context, id string) ([]string, error) {
	s, err := g.svc.GetSession(ctx, id)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range s.NightRecaps {
		if recapWritten(n.Recap, n.RecapHTML) {
			out = append(out, n.Date)
		}
	}
	return out, nil
}

// repeatWords says how a series repeats and when it ends.
func repeatWords(s Session) string {
	out := strings.ToLower(s.RecurrenceLabel())
	if out == "" {
		return ""
	}
	out = "repeats " + out
	if s.RecurrenceEndDate != nil && *s.RecurrenceEndDate != "" {
		out += " until " + *s.RecurrenceEndDate
	}
	return out
}

// Create invites every member, as the Game nights page does when a night is
// made there. It sends no RSVP email: an AI's change never mails people.
func (g serviceNights) Create(ctx context.Context, campaignID string, a aiplug.Actor, in aiNightInput) (string, error) {
	var name string
	if in.Name != nil {
		name = *in.Name
	}
	var zone *string
	if strPtrVal(in.Time) != "" {
		zone = g.zoneFor(ctx, campaignID, a.UserID)
	}
	// Asked before the night is made, so a refusal leaves no half-made one.
	if in.Status != nil && *in.Status == StatusCompleted && notYetPlayed(&Session{ScheduledDate: in.Date, ScheduledTZ: zone}, time.Now()) {
		return "", apperror.NewConflict(nightStillAheadMessage)
	}
	s, err := g.svc.CreateSession(ctx, campaignID, CreateSessionInput{
		Name: name, Summary: in.Summary, ScheduledDate: in.Date, ScheduledTime: in.Time, ScheduledTZ: zone, CreatedBy: a.UserID,
	})
	if err != nil {
		return "", err
	}
	if in.Status != nil && *in.Status != StatusPlanned {
		if _, err := g.svc.UpdateSession(ctx, s.ID, UpdateSessionInput{Status: patch.Of(*in.Status)}); err != nil {
			return s.ID, err
		}
	}
	if g.members != nil {
		if members, err := g.members.ListMembers(ctx, campaignID); err == nil {
			ids := make([]string, 0, len(members))
			for _, m := range members {
				ids = append(ids, m.UserID)
			}
			_ = g.svc.InviteAll(ctx, s.ID, ids)
		}
	}
	return s.ID, nil
}

func (g serviceNights) Update(ctx context.Context, campaignID, id string, in aiNightInput) error {
	_, responded, err := g.svc.MoveSession(ctx, id, UpdateSessionInput{
		Name:          setIfGiven(in.Name),
		Summary:       setIfGiven(in.Summary),
		ScheduledDate: setIfGiven(in.Date),
		ScheduledTime: setIfGiven(in.Time),
		Status:        setIfGiven(in.Status),
	})
	if err != nil || len(responded) == 0 {
		return err
	}
	name := ""
	if s, gErr := g.svc.GetSession(ctx, id); gErr == nil && s != nil {
		name = s.Name
	}
	g.ring(ctx, responded, campaignID, NotifSessionMoved, "\""+name+"\" was moved. Please check your answer.",
		"/campaigns/"+campaignID+"/sessions/"+id)
	return nil
}

// ring tells the people who had answered, as the Game nights page does. The
// change is already saved, so a failed bell is logged, never returned.
func (g serviceNights) ring(ctx context.Context, userIDs []string, campaignID, ntype, msg, link string) {
	if err := g.svc.NotifyUsers(ctx, userIDs, campaignID, ntype, msg, link); err != nil {
		slog.Error("notifying members of a game night the AI changed", slog.String("error", err.Error()))
	}
}

// setIfGiven leaves a key the AI did not write as it is; patch.FromPtr would
// clear it instead.
func setIfGiven(p *string) patch.Field[string] {
	if p == nil {
		return patch.Absent[string]()
	}
	return patch.Of(*p)
}

func (g serviceNights) SetRecap(ctx context.Context, id, date string, recapJSON, recapHTML *string) error {
	return g.svc.UpdateNightRecap(ctx, id, date, recapJSON, recapHTML)
}

func (g serviceNights) Delete(ctx context.Context, campaignID, id string) error {
	name := ""
	if s, err := g.svc.GetSession(ctx, id); err == nil && s != nil {
		name = s.Name
	}
	responded, err := g.svc.DeleteSession(ctx, id)
	if err != nil || len(responded) == 0 {
		return err
	}
	g.ring(ctx, responded, campaignID, NotifSessionCancelled, "\""+name+"\" was cancelled.", "/campaigns/"+campaignID+"/game-nights")
	return nil
}
