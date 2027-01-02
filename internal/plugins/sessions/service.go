package sessions

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/nightlink"
	"github.com/keyxmakerx/chronicle/internal/notifyprefs"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// EntityCampaignChecker verifies that an entity belongs to a given campaign.
// Used to prevent cross-campaign entity linking (IDOR prevention).
type EntityCampaignChecker interface {
	EntityBelongsToCampaign(ctx context.Context, entityID, campaignID string) (bool, error)
}

// EntityVisibilityFilter resolves which of a set of entity IDs a viewer
// (role + userID) may see, applying the entities plugin's own visibility
// policy (default is_private, custom per-subject grants, tag grants).
// Wraps entities.EntityService.FilterViewableEntityIDs — the SAME method the
// relations widget uses to hide private-entity targets — so the sessions
// plugin never imports the entities repository (rule 8) while still deferring
// to a single real policy. Keeps a session's linked-entity list from naming a
// private entity to a viewer who could not otherwise see it (ADR-055 rule 3).
type EntityVisibilityFilter interface {
	FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)
}

// SessionService defines the business logic contract for sessions.
type SessionService interface {
	CreateSession(ctx context.Context, campaignID string, input CreateSessionInput) (*Session, error)
	// MoveOccurrence moves one night of a repeating game night to a one-off
	// night on another day (see occurrence_skips.go).
	MoveOccurrence(ctx context.Context, campaignID, sessionID string, in MoveOccurrenceInput) (*Session, error)
	GetSession(ctx context.Context, id string) (*Session, error)
	// GetSessionIncludingDeleted is GetSession for a soft-deleted session —
	// used only to confirm which campaign a session to be RESTORED belongs
	// to (IDOR scoping) before restoring it; GetSession itself must keep
	// answering not-found for a soft-deleted session everywhere else.
	GetSessionIncludingDeleted(ctx context.Context, id string) (*Session, error)
	ListSessions(ctx context.Context, campaignID string) ([]Session, error)
	// SeriesBefore names the played rows a repeating night's row continues,
	// newest first. What was kept with a coming night before the last one was
	// marked played is under one of them.
	SeriesBefore(ctx context.Context, campaignID, sessionID string) ([]string, error)
	// ListLinkedEventIDs, ListDismissedEventIDs and DismissEvent back the
	// Game nights strip of calendar Session events: which events already have
	// a night (in the Trash too), and which were set aside with "Not this one".
	ListLinkedEventIDs(ctx context.Context, campaignID string) ([]string, error)
	ListDismissedEventIDs(ctx context.Context, campaignID string) ([]string, error)
	DismissEvent(ctx context.Context, campaignID, eventID, userID string) error
	// RestoreEvent puts a dismissed event back on the strip. Idempotent.
	RestoreEvent(ctx context.Context, campaignID, eventID string) error
	// ListPlannedSessions returns only planned (upcoming) sessions for a campaign.
	ListPlannedSessions(ctx context.Context, campaignID string) ([]Session, error)
	ListSessionsForDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error)
	// ListPlannedSessionsInWorldDateRange returns planned sessions whose
	// in-world date on calendarID ( = any calendar) falls in [from, to]
	// inclusive, soonest first, capped at limit (<=0: no cap). Lets the calendar name the sessions an anchor
	// move would re-date. Only identity, name and in-world date are filled.
	ListPlannedSessionsInWorldDateRange(ctx context.Context, campaignID, calendarID string, from, to WorldDate, limit int) ([]Session, error)
	// ListCampaignIDsWithUnstampedWorldDates and StampWorldDateCalendar back
	// ReconcileWorldDateCalendars: campaigns holding a session with an
	// in-world date but no calendar, and the stamp for one campaign.
	ListCampaignIDsWithUnstampedWorldDates(ctx context.Context) ([]string, error)
	StampWorldDateCalendar(ctx context.Context, campaignID, calendarID string) (int64, error)
	// RemapMonthPositions moves the in-world month of the sessions dated on
	// calendarID (old 1-based position -> new) when a calendar structure
	// edit reorders its months, so game nights follow their month. Returns
	// how many sessions changed.
	RemapMonthPositions(ctx context.Context, campaignID, calendarID string, remap map[int]int) (int, error)
	// UpdateSession validates and updates a session. If a recurring session is
	// completed, auto-generates the next occurrence and returns it. Returns nil
	// if no new session was created.
	UpdateSession(ctx context.Context, id string, input UpdateSessionInput) (*Session, error)
	// MoveSession is UpdateSession's entrypoint for the PUT session route: same
	// partial update, plus — when the stored schedule actually changed on a
	// session that already has RSVP responses — those responses are flagged
	// "needs to check again" (never cleared) and the affected user ids are
	// returned so the handler can notify them.
	MoveSession(ctx context.Context, id string, input UpdateSessionInput) (*Session, []string, error)
	// DeleteSession soft-deletes (never hard-deletes — a co-Director/Owner can
	// restore). Returns the user ids who had already RESPONDED, to notify.
	DeleteSession(ctx context.Context, id string) ([]string, error)
	// RestoreSession undoes a soft delete, returning the restored session and
	// the same "who had responded" list DeleteSession returned, for a
	// symmetrical re-notify.
	// changed is false when the session was not deleted (a restore that lost
	// a race), in which case nothing should be announced.
	RestoreSession(ctx context.Context, id string) (sess *Session, responded []string, changed bool, err error)
	// RestoreAndAnnounce restores a deleted session of this campaign and
	// tells everyone who had answered that it is back on. A session of
	// another campaign, or one not deleted, is not found.
	RestoreAndAnnounce(ctx context.Context, campaignID, id string) (*Session, error)
	// NightChangeAudience says who hears by email that the night changed:
	// those who answered Going or Maybe to it or, for a repeating series, to
	// a night still to come, with the night to name. Nil when every night is
	// already over. The session may be deleted.
	NightChangeAudience(ctx context.Context, s *Session) (*NightAudience, error)
	// ListTrashedSessions lists the campaign's deleted sessions for the Trash.
	ListTrashedSessions(ctx context.Context, campaignID string) ([]TrashedSession, error)
	// PurgeTrashedSessions removes for good sessions deleted before cutoff.
	PurgeTrashedSessions(ctx context.Context, cutoff time.Time) (int, error)
	UpdateSessionRecap(ctx context.Context, id string, recap, recapHTML *string) error
	// ResolveNight, UpdateNightRecap and RestoreNightRecap read and write the
	// recap of one date of a game night; see night_recaps.go.
	ResolveNight(ctx context.Context, session *Session, date string) (NightRecap, error)
	UpdateNightRecap(ctx context.Context, id, date string, recap, recapHTML *string) error
	// SaveRecap is UpdateNightRecap that refuses to replace a newer version.
	SaveRecap(ctx context.Context, id, date string, recap, recapHTML *string, base *int64) (RecapSaved, error)
	RestoreNightRecap(ctx context.Context, id, date string, recap, recapHTML *string) error
	// LastNightToWriteUp is the latest one-off night of the past week that
	// has no recap, for home's "Last night: write it up"; nil when none.
	LastNightToWriteUp(ctx context.Context, campaignID, today string) (*Session, error)
	// UnwrittenNights lists past nights with no recap, oldest first; see
	// unwritten_nights.go.
	UnwrittenNights(ctx context.Context, campaignID string, written map[string]bool, from, today string) ([]UnwrittenNight, error)
	// LastGameNight is the latest planned night dated before today, recap or
	// not, for the campaign home's "At a glance"; nil when there is none.
	LastGameNight(ctx context.Context, campaignID, today string) (*Session, error)
	SearchSessions(ctx context.Context, campaignID, query string) ([]map[string]string, error)

	// Attendees / RSVP.
	InviteAll(ctx context.Context, sessionID string, userIDs []string) error
	// InviteAllWithStatus is InviteAll generalized to any status — used to
	// carry a proposal's winning-option yes-voters in as "carried_yes" rather
	// than plain "invited" (see ConfirmProposalWinner).
	InviteAllWithStatus(ctx context.Context, sessionID string, userIDs []string, status string) error
	UpdateRSVP(ctx context.Context, sessionID, userID, status string) error
	// UpdateRSVPDetailed is UpdateRSVP extended for game nights: an optional
	// occurrenceDate routes a RECURRING session's answer to its own night
	// (session_occurrence_rsvps) instead of the whole-series row, defaulting
	// to the next upcoming night when omitted; note is a patch.Field so
	// "clear my note" (explicit null) is distinguishable from "don't touch
	// it" (absent) at this boundary.
	UpdateRSVPDetailed(ctx context.Context, sessionID, userID, status string, occurrenceDate *string, note patch.Field[string]) error
	// RespondRSVP is a member answering a session they can see: it refuses a
	// session that no longer AcceptsRSVP, then records the answer through
	// UpdateRSVPDetailed when a note or night is given, else UpdateRSVP. The
	// two underlying calls stay unguarded because an import restores the
	// attendance of nights that are already over.
	RespondRSVP(ctx context.Context, session *Session, userID, status string, occurrenceDate *string, note patch.Field[string]) error
	// NotifySessionScheduled tells every member but the scheduler that a new
	// night is on the calendar and asks if they're coming.
	NotifySessionScheduled(ctx context.Context, session *Session, schedulerID, schedulerName string, memberIDs []string) error
	// SetExcludedFromCount is the Director's own "leave myself out of the
	// tally" switch. Only the session's organizer or the
	// campaign owner may call it, and only ever on their OWN userID —
	// isCampaignOwner is the handler's campaign-role check, passed in because
	// this service never imports the campaigns package.
	SetExcludedFromCount(ctx context.Context, sessionID, userID string, isCampaignOwner, excluded bool, occurrenceDate *string) error
	ListAttendees(ctx context.Context, sessionID string) ([]Attendee, error)
	// ListOccurrenceAttendees is ListAttendees' per-occurrence twin for a
	// recurring session's one specific night.
	ListOccurrenceAttendees(ctx context.Context, sessionID, occurrenceDate string) ([]OccurrenceRSVP, error)
	// ListGameNights lists every planned night in [from, to] with each
	// member's answer, for the calendar's day card.
	ListGameNights(ctx context.Context, campaignID, from, to, today string, members []NightMember) ([]GameNight, error)
	// ListCalendarNights is ListGameNights plus the nights marked played,
	// for the calendar grid.
	ListCalendarNights(ctx context.Context, campaignID, from, to, today string, members []NightMember) ([]GameNight, error)
	// NextGameNight is the soonest planned night not yet started, without a
	// roster, for the header's countdown; nil when none is scheduled.
	NextGameNight(ctx context.Context, campaignID string, now time.Time) (*NextNight, error)

	// "Suggest another time". It validates before it consumes the token; see
	// the method's doc comment.
	ValidateAndRecordSuggestion(ctx context.Context, tokenStr, suggestedDate string, suggestedTime, note *string) (*RescheduleSuggestion, error)

	// Calendar feed: a private, replaceable per-member feed link,
	// campaign-wide-enabled by default.
	GetOrCreateFeedToken(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error)
	ReplaceFeedToken(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error)
	IsCalendarFeedEnabled(ctx context.Context, campaignID string) (bool, error)
	SetCalendarFeedEnabled(ctx context.Context, campaignID string, enabled bool) error
	// ResolveFeedToken validates a feed token (checking the campaign-wide
	// switch) and returns its campaignID/userID, WITHOUT touching any
	// session data. The caller MUST re-check that userID is still a
	// campaign member before calling ListFeedSessions — this token has no
	// expiry, unlike a session RSVP token.
	ResolveFeedToken(ctx context.Context, tokenStr string) (campaignID, userID string, err error)
	// ListFeedSessions returns campaignID's upcoming sessions for the ICS
	// feed. Call only after ResolveFeedToken succeeds and membership is
	// re-checked — see ResolveFeedToken's doc comment.
	ListFeedSessions(ctx context.Context, campaignID string) ([]Session, error)
	BuildFeedICS(sessions []Session) string

	// RSVP tokens for email-based responses. Redeem is split into a read-only
	// validate (GET confirm page) + a state-changing apply (POST) so a mail
	// prefetcher's GET never records an RSVP.
	CreateRSVPTokens(ctx context.Context, sessionID, userID, night string) (RSVPTokens, error)
	// NightToAsk is the game night an invite email should name.
	NightToAsk(ctx context.Context, session *Session) *Session
	ValidateRSVPToken(ctx context.Context, tokenStr string) (*RSVPToken, error)
	ApplyRSVPToken(ctx context.Context, tokenStr string) (*RSVPToken, error)

	// Entity linking. campaignID is used to verify the entity belongs to the
	// same campaign as the session, preventing cross-campaign IDOR attacks.
	LinkEntity(ctx context.Context, sessionID, entityID, role, campaignID string) error
	UnlinkEntity(ctx context.Context, sessionID, entityID string) error
	ListSessionEntities(ctx context.Context, sessionID string) ([]SessionEntity, error)
	// FilterEntitiesForViewer removes session-linked entities a given viewer
	// may not see. The owner and Co-DMs (role >= 3) see the list unchanged; a
	// Scribe, Player or anonymous viewer is narrowed via
	// EntityVisibilityFilter. Hidden content is ABSENT from the returned
	// slice, never a placeholder or a count (ADR-055 rule 3). Fails CLOSED
	// (returns nothing) if no filter is wired, rather than risk showing a
	// name it cannot check.
	FilterEntitiesForViewer(ctx context.Context, campaignID string, ents []SessionEntity, role int, userID string) ([]SessionEntity, error)

	// Availability scheduler. See availability_service.go.
	GetMyAvailability(ctx context.Context, campaignID, userID string) (*MyAvailabilityResponse, error)
	SaveMyAvailability(ctx context.Context, campaignID, userID string, req SaveAvailabilityRequest) error
	ConfirmMyAvailabilityZone(ctx context.Context, campaignID, userID string, req ConfirmZoneRequest) error
	ListMyExceptions(ctx context.Context, campaignID, userID string) ([]AvailabilityException, error)
	AddMyException(ctx context.Context, campaignID, userID string, req AddExceptionRequest) error
	ReplaceMyDayExceptions(ctx context.Context, campaignID, userID string, req ReplaceDayExceptionsRequest) error
	// AddMyAvailableWindows records temporary offered availability for specific
	// dates, composing each day so the offer never erases the member's usual
	// hours.
	AddMyAvailableWindows(ctx context.Context, campaignID, userID, tz string, windows []AvailabilityWindowDTO) error
	DeleteMyException(ctx context.Context, campaignID, userID, exceptionID string) error
	// CampaignMemberZones returns the zone each member set on the availability
	// page (member_availability.tz), keyed by user id. Absent = not set there.
	CampaignMemberZones(ctx context.Context, campaignID string) (map[string]string, error)
	BuildOverlay(ctx context.Context, campaignID string, members []overlayMemberInput, weekStart, viewerTZ string, includeDetail bool) (*WeekOverlay, error)
	// AvailabilityAnswerStatuses / NudgeUnansweredAvailability are the
	// answered-or-not pair: zero availability rows always means "unavailable",
	// so these two distinguish a member who never opened the page from one who
	// is genuinely never free, and let the Director ask the silent ones. The
	// ask goes out only on an explicit press.
	AvailabilityAnswerStatuses(ctx context.Context, campaignID string, members []overlayMemberInput) ([]AvailabilityAnswerStatus, error)
	NudgeUnansweredAvailability(ctx context.Context, campaignID, link string, members []overlayMemberInput) (*NudgeResult, error)
	// The Director's further asks and a member's away dates; see
	// availability_asks.go.
	PingMemberAvailability(ctx context.Context, campaignID, askerID, askerName, targetID, link string, members []overlayMemberInput) (*NudgeResult, error)
	AskAllToConfirm(ctx context.Context, campaignID, askerID, askerName, link string, members []overlayMemberInput) (*NudgeResult, []string, error)
	LastConfirmAsk(ctx context.Context, campaignID string) (time.Time, error)
	// RemindNight asks one player, or everyone who hasn't answered, to say
	// whether they're coming to one night; see night_reminders.go.
	RemindNight(ctx context.Context, campaignID, sessionID, date, askerID, askerName, targetID, today string, members []NightMember) (*NightReminder, error)
	// ListCampaignIDsUsingGameNights is every campaign with game-night data,
	// for the addon reconciler.
	ListCampaignIDsUsingGameNights(ctx context.Context) ([]string, error)
	ConfirmMyAvailability(ctx context.Context, campaignID, userID string) error
	MarkMeAway(ctx context.Context, campaignID, userID string, req AwayRequest) error
	ClearMeAway(ctx context.Context, campaignID, userID string, req AwayRequest) error

	// Slot proposals + responses. See proposals_service.go.
	CreateProposal(ctx context.Context, campaignID, createdBy string, req CreateProposalRequest) (*SlotProposal, error)
	GetProposalView(ctx context.Context, campaignID, proposalID, viewerID, viewerTZ string, includeDetail bool) (*ProposalView, error)
	ListProposalSummaries(ctx context.Context, campaignID, viewerID string) ([]ProposalSummary, error)
	ListOpenProposalViews(ctx context.Context, campaignID, viewerID, viewerTZ string) ([]ProposalView, error)
	RespondToOption(ctx context.Context, campaignID, proposalID, optionID, userID, response string) error
	CreateProposalTokens(ctx context.Context, optionID, userID string) (map[string]string, error)
	// Emailed-token redeem is split into a read-only validate (used by the GET
	// confirm page) and a state-changing apply (POST only), so a mail prefetcher's
	// GET never records a response; validate also enforces the proposal is
	// still open.
	ValidateProposalToken(ctx context.Context, tokenStr string) (*ProposalTokenContext, error)
	ApplyProposalToken(ctx context.Context, tokenStr string) (*ProposalTokenContext, error)
	// ConfirmProposalWinner (Scribe+ or co-Director) marks the winning option, closes the
	// proposal, and creates a planned session from the winning UTC instant.
	// Also returns the user ids who voted "yes" on the WINNING option — see
	// its own doc comment for why the handler, not this method, decides
	// every attendee's starting status.
	ConfirmProposalWinner(ctx context.Context, campaignID, proposalID, optionID, confirmedBy, confirmerTZ string) (*Session, []string, error)

	// Scheduler-scoped notifications. Writes are driven by the handler (which
	// enumerates members / resolves names); the service owns the
	// payload/link/message construction. See notifications_service.go.
	NotifyProposalCreated(ctx context.Context, campaignID, proposalID, title string, recipientIDs []string) error
	NotifyProposalResponse(ctx context.Context, campaignID, proposalID, responderID, responderName string) error
	// NotifyUsers is the generic fan-in the notifications store supports, so a
	// feature outside the scheduler can write a bell notification without the
	// scheduler growing a method per feature and without that feature
	// reaching the repository.
	NotifyUsers(ctx context.Context, userIDs []string, campaignID, ntype, message, link string) error
	// NotifyUsersWithDetail is NotifyUsers with a short second line the bell
	// shows under the message, before the time ("On Bren").
	NotifyUsersWithDetail(ctx context.Context, userIDs []string, campaignID, ntype, message, detail, link string) error
	// NotifyUsersWithAction adds a label for the link, shown under the detail.
	NotifyUsersWithAction(ctx context.Context, userIDs []string, campaignID, ntype, message, detail, action, link string) error
	// FoldUnreadNotification keeps one unread row of a type and link per
	// recipient: a write while the row is unread rewrites it from the state it
	// kept; a read row starts a fresh one. See notifications_service.go.
	FoldUnreadNotification(ctx context.Context, userIDs []string, campaignID, ntype, link string, fold func(kept string) (message, detail, state string)) error
	// NotifyProposalConfirmed tells everyone who responded that the winning
	// slot was picked, linking to the new session.
	NotifyProposalConfirmed(ctx context.Context, campaignID, proposalID, sessionID string) error
	ListMyNotifications(ctx context.Context, userID string, limit int) ([]Notification, error)
	// OpenAsks drops the scheduled-night asks whose night is over (played,
	// completed, cancelled or removed), for the call-to-action banner and
	// the bell; for the banner it also drops date-poll asks whose poll is
	// closed or already answered. today is the reader's own date for a campaign's nights; nil
	// means the day where the date ends last, so no night is closed early.
	// A series' ask comes back worded and linked for its next night.
	OpenAsks(ctx context.Context, notes []Notification, today func(campaignID string) string) []Notification
	// ListMyUnreadAsks returns the member's unread "are you coming?" asks.
	ListMyUnreadAsks(ctx context.Context, userID string) ([]Notification, error)
	CountMyUnreadNotifications(ctx context.Context, userID string) (int, error)
	MarkNotificationRead(ctx context.Context, userID, notificationID string) error
	MarkAllNotificationsRead(ctx context.Context, userID string) error
}

// sessionService implements SessionService.
type sessionService struct {
	repo             SessionRepository
	entityChecker    EntityCampaignChecker
	entityVisibility EntityVisibilityFilter
	// calendarResolver stamps a session's in-world date with its calendar;
	// optional (see SetDefaultCalendarResolver).
	calendarResolver DefaultCalendarResolver
	// recipients drops people who switched a kind of message off. Nil
	// delivers to everyone, as in tests.
	recipients RecipientFilter
	// ringer tells a reader's open pages about a new bell row. Nil leaves it
	// to the bell's minute check.
	ringer BellRinger
	// clock tells the time for "is this night over"; nil is the real clock.
	clock func() time.Time
	// follower keeps members' game-night entries with a night that moves;
	// nil leaves them where they were, as in tests.
	follower NightEntryFollower
	// played hears that a planned night was marked played; nil tells nobody.
	played NightPlayedListener
}

// NightEntryFollower is the part of NightEntryService a moving night needs.
// It is a separate interface because the entries are built after the session
// service and wired back in (ConfigureNightEntryFollower).
type NightEntryFollower interface {
	FollowNight(ctx context.Context, campaignID string, from, to NightRef) error
	HandOnSeries(ctx context.Context, fromSessionID, toSessionID, fromDate string) error
}

// ConfigureNightEntryFollower wires the entries into the session service so
// a night that moves takes its entries along.
func ConfigureNightEntryFollower(svc SessionService, f NightEntryFollower) {
	if s, ok := svc.(*sessionService); ok {
		s.follower = f
	}
}

// followNight moves a night's entries and never fails the move itself: a
// missed re-point leaves the entry on the old date, where the next move or
// the tidy still finds it.
func (s *sessionService) followNight(ctx context.Context, campaignID string, from, to NightRef) {
	if s.follower == nil {
		return
	}
	if err := s.follower.FollowNight(ctx, campaignID, from, to); err != nil {
		slog.Warn("moving game-night entries with their night", slog.String("session_id", to.SessionID), slog.Any("error", err))
	}
}

// RecipientFilter narrows recipients to those whose notification choices
// allow this category on this channel, keeping their order. Implemented by
// the auth service.
type RecipientFilter interface {
	AllowedRecipients(ctx context.Context, ids []string, category string, ch notifyprefs.Channel) []string
}

// ConfigureRecipientFilter wires people's notification choices into the
// bell writes after construction, as the app builds auth first.
func ConfigureRecipientFilter(svc SessionService, f RecipientFilter) {
	if s, ok := svc.(*sessionService); ok {
		s.recipients = f
	}
}

// bellRecipients returns the ids that want a bell entry of this type. A type
// with no category on the account page always goes to everyone.
func (s *sessionService) bellRecipients(ctx context.Context, ids []string, ntype string) []string {
	cat := notifyprefs.CategoryForBellType(ntype)
	if s.recipients == nil || cat == "" || len(ids) == 0 {
		return ids
	}
	return s.recipients.AllowedRecipients(ctx, ids, cat, notifyprefs.Bell)
}

// NewSessionService creates a new session service. The EntityCampaignChecker
// is used to verify entities belong to the correct campaign when linking,
// preventing cross-campaign IDOR attacks. The EntityVisibilityFilter is used
// to keep a session's linked-entity list from naming an entity a Player
// could not otherwise see (ADR-055 rule 3); both may be nil in tests that
// never touch entity linking or the logbook.
func NewSessionService(repo SessionRepository, ec EntityCampaignChecker, ev EntityVisibilityFilter) SessionService {
	return &sessionService{repo: repo, entityChecker: ec, entityVisibility: ev}
}

// today is the calendar day a night must reach to count as still to come.
func (s *sessionService) today() string {
	return nightsToday(s.now())
}

// now is the current time, or the test clock's.
func (s *sessionService) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// CreateSession validates input and creates a new session.
func (s *sessionService) CreateSession(ctx context.Context, campaignID string, input CreateSessionInput) (*Session, error) {
	if input.Name == "" {
		return nil, apperror.NewBadRequest("session name is required")
	}
	if utf8.RuneCountInString(input.Name) > 200 {
		return nil, apperror.NewBadRequest("session name must be at most 200 characters")
	}

	// Validate recurrence settings.
	if input.IsRecurring && input.RecurrenceType != nil {
		switch *input.RecurrenceType {
		case RecurrenceWeekly, RecurrenceBiWeekly, RecurrenceMonthly, RecurrenceCustom:
			// Valid.
		default:
			return nil, apperror.NewBadRequest("invalid recurrence type")
		}
	}

	interval := input.RecurrenceInterval
	if interval < 1 {
		interval = 1
	}

	session := &Session{
		ID:                  generateUUID(),
		CampaignID:          campaignID,
		Name:                input.Name,
		Summary:             input.Summary,
		ScheduledDate:       input.ScheduledDate,
		ScheduledTime:       input.ScheduledTime,
		ScheduledTZ:         input.ScheduledTZ,
		CalendarYear:        input.CalendarYear,
		CalendarMonth:       input.CalendarMonth,
		CalendarDay:         input.CalendarDay,
		CalendarEventID:     input.CalendarEventID,
		Status:              StatusPlanned,
		IsRecurring:         input.IsRecurring,
		RecurrenceType:      input.RecurrenceType,
		RecurrenceInterval:  interval,
		RecurrenceDayOfWeek: input.RecurrenceDayOfWeek,
		RecurrenceEndDate:   input.RecurrenceEndDate,
		CreatedBy:           input.CreatedBy,
		CreatedAt:           time.Now().UTC(),
		UpdatedAt:           time.Now().UTC(),
	}
	stampSeriesDay(session)
	if d := input.RecurrenceDayOfMonth; d != nil && session.RecurrenceDayOfMonth != nil {
		if start, err := time.Parse("2006-01-02", *session.ScheduledDate); err == nil {
			try := *session
			try.RecurrenceDayOfMonth = d
			if seriesDay(&try, start) == *d {
				day := *d
				session.RecurrenceDayOfMonth = &day
			}
		}
	}

	s.stampWorldDateCalendar(ctx, session)

	if err := s.repo.Create(ctx, campaignID, session); err != nil {
		// A refusal the repository already worded (the event's night exists)
		// reaches the caller as it is, not as a server fault.
		var appErr *apperror.AppError
		if errors.As(err, &appErr) {
			return nil, err
		}
		return nil, apperror.NewInternal(fmt.Errorf("creating session: %w", err))
	}

	return session, nil
}

// ListLinkedEventIDs implements SessionService.
func (s *sessionService) ListLinkedEventIDs(ctx context.Context, campaignID string) ([]string, error) {
	ids, err := s.repo.ListLinkedEventIDs(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return ids, nil
}

// ListDismissedEventIDs implements SessionService.
func (s *sessionService) ListDismissedEventIDs(ctx context.Context, campaignID string) ([]string, error) {
	ids, err := s.repo.ListDismissedEventIDs(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return ids, nil
}

// DismissEvent implements SessionService.
func (s *sessionService) DismissEvent(ctx context.Context, campaignID, eventID, userID string) error {
	if err := s.repo.DismissEvent(ctx, campaignID, eventID, userID); err != nil {
		// The repository words an event that vanished mid-request as a 404.
		var appErr *apperror.AppError
		if errors.As(err, &appErr) {
			return err
		}
		return apperror.NewInternal(err)
	}
	return nil
}

// RestoreEvent implements SessionService.
func (s *sessionService) RestoreEvent(ctx context.Context, campaignID, eventID string) error {
	if err := s.repo.RestoreEvent(ctx, campaignID, eventID); err != nil {
		return apperror.NewInternal(err)
	}
	return nil
}

// GetSession retrieves a session by ID with attendees and entities.
func (s *sessionService) GetSession(ctx context.Context, id string) (*Session, error) {
	session, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Load attendees and entities.
	attendees, err := s.repo.ListAttendees(ctx, id)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("loading attendees: %w", err))
	}
	session.Attendees = attendees

	entities, err := s.repo.ListSessionEntities(ctx, id)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("loading entities: %w", err))
	}
	session.Entities = entities

	if session.NightRecaps, err = s.repo.ListNightRecaps(ctx, id); err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("loading night recaps: %w", err))
	}

	return session, nil
}

// GetSessionIncludingDeleted returns a session (soft-deleted or not) with no
// joined attendees/entities — see the interface doc comment for why this
// exists at all: only the restore flow's campaign-scoping check needs it.
func (s *sessionService) GetSessionIncludingDeleted(ctx context.Context, id string) (*Session, error) {
	return s.repo.FindByIDIncludingDeleted(ctx, id)
}

// ListSessions returns all sessions for a campaign.
func (s *sessionService) ListSessions(ctx context.Context, campaignID string) ([]Session, error) {
	sessions, err := s.repo.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing sessions: %w", err))
	}

	// Load attendee counts for each session.
	for i := range sessions {
		attendees, err := s.repo.ListAttendees(ctx, sessions[i].ID)
		if err == nil {
			sessions[i].Attendees = attendees
		}
	}

	return sessions, nil
}

// ListPlannedSessions returns only planned (upcoming) sessions for a campaign,
// ordered by scheduled date. Used by the calendar sessions modal.
func (s *sessionService) ListPlannedSessions(ctx context.Context, campaignID string) ([]Session, error) {
	sessions, err := s.repo.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing planned sessions: %w", err))
	}

	// Filter to planned only and load attendees.
	var planned []Session
	for _, sess := range sessions {
		if sess.Status == StatusPlanned {
			attendees, err := s.repo.ListAttendees(ctx, sess.ID)
			if err == nil {
				sess.Attendees = attendees
			}
			planned = append(planned, sess)
		}
	}

	return planned, nil
}

// UpdateSession validates and updates a session. If a recurring session is
// completed, auto-generates the next occurrence and returns it.
func (s *sessionService) UpdateSession(ctx context.Context, id string, input UpdateSessionInput) (*Session, error) {
	// Sweep R4 / partial-write contract: absent preserves, explicit null
	// clears, a present value replaces. A name is still required when the
	// caller SENDS one — an absent name means "I am not editing the name",
	// which is what "Mark Complete" means.
	if name, ok := input.Name.Get(); ok && name == "" {
		return nil, apperror.NewBadRequest("session name is required")
	}

	// Validate status. An absent status preserves the stored one; a present
	// but unrecognised status still falls back to "planned" as before.
	if status, ok := input.Status.Get(); ok {
		switch status {
		case StatusPlanned, StatusCompleted, StatusCancelled:
			// Valid.
		default:
			input.Status = patch.Of(StatusPlanned)
		}
	}

	// Validate recurrence type. CreateSession only checks this when IsRecurring
	// is set, but the update path validates unconditionally: the edit-session
	// modal reads RecurrenceType into an Alpine `x-data` JS string regardless of
	// IsRecurring, so an unvalidated value persisted here is a stored-XSS
	// vector. A nil type means "no recurrence" and is always allowed; jsEsc at
	// the sink is the second layer of defense.
	if rt, ok := input.RecurrenceType.Get(); ok {
		switch rt {
		case RecurrenceWeekly, RecurrenceBiWeekly, RecurrenceMonthly, RecurrenceCustom:
			// Valid.
		default:
			return nil, apperror.NewBadRequest("invalid recurrence type")
		}
	}

	if tz, ok := input.ScheduledTZ.Get(); ok && tz != "" && !timeutil.IsValidLocation(tz) {
		return nil, apperror.NewBadRequest("invalid time zone")
	}

	session, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	before := *session
	applyUpdate(session, input)
	// Looked up here so that no other service is called under the row lock.
	s.stampWorldDateCalendar(ctx, session)

	// What the row said just before the write, read again under its lock.
	wasPlanned, wasRecurring := before.Status == StatusPlanned, before.IsRecurring
	beforeDate, beforeName := derefStr(before.ScheduledDate), before.Name
	merge := func(stored Session) *RecapRekey {
		wasPlanned, wasRecurring = stored.Status == StatusPlanned, stored.IsRecurring
		beforeDate, beforeName = derefStr(stored.ScheduledDate), stored.Name

		// The edit is applied again to the row as it is now, so what another
		// request changed meanwhile is kept unless this one sends it too.
		next := stored
		next.ID, next.CampaignID, next.CreatedBy = session.ID, session.CampaignID, session.CreatedBy
		applyUpdate(&next, input)
		switch {
		case !next.HasCalendarDate():
			next.CalendarID = nil
		case next.CalendarID == nil:
			next.CalendarID = session.CalendarID
		}
		*session = next

		after := derefStr(next.ScheduledDate)
		if after == beforeDate {
			return nil
		}
		return &RecapRekey{
			Was: beforeDate, Now: after,
			// A played row is one night, so its recap moves with it.
			KeepOnDate: stored.Status != StatusCompleted && (stored.IsRecurring || next.IsRecurring),
			Begun:      beforeDate <= s.today(),
		}
	}
	if err := s.repo.Update(ctx, session, merge); err != nil {
		return nil, err
	}

	// A one-off night that changes day takes its entries along. A series
	// moving its start shifts every night at once, which no entry follows;
	// moving a single night of one goes through MoveOccurrence.
	if afterDate := derefStr(session.ScheduledDate); !wasRecurring && !session.IsRecurring &&
		beforeDate != "" && afterDate != "" && afterDate != beforeDate {
		s.followNight(ctx, session.CampaignID,
			NightRef{SessionID: id, Date: beforeDate, Name: beforeName},
			NightRef{SessionID: id, Date: afterDate, Name: session.Name})
	}

	// A night played before and set back to planned has made its next one.
	if wasPlanned && wasRecurring && session.Status == StatusCompleted && s.seriesGoesOn(ctx, session) {
		return nil, nil
	}

	// Auto-generate next occurrence when a recurring session is completed.
	// Read the MERGED status, not the raw input: "Mark Complete" sends only
	// {status}, and the generator must fire on that.
	if wasPlanned && wasRecurring && session.Status == StatusCompleted {
		nextSession, err := s.generateNextOccurrence(ctx, session)
		if err != nil {
			return nil, err
		}
		if nextSession != nil {
			return nextSession, nil
		}
	}

	return nil, nil
}

// DeleteSession soft-deletes a session (see game_night_service.go for the
// full move/delete/restore + needs-recheck logic this now shares).
func (s *sessionService) DeleteSession(ctx context.Context, id string) ([]string, error) {
	return s.cancelOrDeleteSession(ctx, id)
}

// applyUpdate merges an edit onto s: only a key the caller sent changes it.
func applyUpdate(s *Session, input UpdateSessionInput) {
	beforeDate, beforeType := derefStr(s.ScheduledDate), derefStr(s.RecurrenceType)
	s.Name = input.Name.Val(s.Name)
	s.Summary = input.Summary.Ptr(s.Summary)
	s.ScheduledDate = input.ScheduledDate.Ptr(s.ScheduledDate)
	s.ScheduledTime = input.ScheduledTime.Ptr(s.ScheduledTime)
	s.CalendarYear = input.CalendarYear.Ptr(s.CalendarYear)
	s.CalendarMonth = input.CalendarMonth.Ptr(s.CalendarMonth)
	s.CalendarDay = input.CalendarDay.Ptr(s.CalendarDay)
	s.Status = input.Status.Val(s.Status)
	s.IsRecurring = input.IsRecurring.Val(s.IsRecurring)
	s.RecurrenceType = input.RecurrenceType.Ptr(s.RecurrenceType)
	s.RecurrenceInterval = input.RecurrenceInterval.Val(s.RecurrenceInterval)
	if s.RecurrenceInterval < 1 {
		s.RecurrenceInterval = 1
	}
	s.RecurrenceDayOfWeek = input.RecurrenceDayOfWeek.Ptr(s.RecurrenceDayOfWeek)
	s.RecurrenceEndDate = input.RecurrenceEndDate.Ptr(s.RecurrenceEndDate)
	s.ScheduledTZ = input.ScheduledTZ.Ptr(s.ScheduledTZ)
	// A changed date or repeat sets the series' day afresh; an edit that
	// leaves both alone keeps the day, which a clamped night (the 31st on
	// Feb 28) would otherwise lose. A series saved before the day was kept
	// gets one now.
	if derefStr(s.ScheduledDate) != beforeDate || derefStr(s.RecurrenceType) != beforeType ||
		!s.IsRecurring || s.RecurrenceDayOfMonth == nil {
		stampSeriesDay(s)
	}
}

// UpdateSessionRecap saves the post-session recap (visible to all members).
// Sanitizes HTML before storage to prevent stored XSS. Every member reads
// the recap as stored, so GM-only text, pictures and rollers are dropped
// here rather than per reader: the recap editor offers none, and one pasted
// or sent through the API must not reach players.
func (s *sessionService) UpdateSessionRecap(ctx context.Context, id string, recap, recapHTML *string) error {
	recap, recapHTML = cleanRecap(recap, recapHTML)
	return s.repo.UpdateRecap(ctx, id, recap, recapHTML)
}

// cleanRecap makes a recap safe to store and show to every member.
func cleanRecap(recap, recapHTML *string) (*string, *string) {
	if recapHTML != nil && *recapHTML != "" {
		clean := sanitize.StripSecretsHTML(sanitize.HTML(*recapHTML))
		recapHTML = &clean
	}
	if recap != nil && isEditorDoc(*recap) {
		clean := sanitize.StripSecretsJSON(*recap)
		recap = &clean
	}
	return recap, recapHTML
}

// lastNightLookback is how far back home still offers to write up a night.
const lastNightLookback = 7

// LastNightToWriteUp is the latest night dated in the week before today, when
// it has no recap yet; nil otherwise. Only the latest counts: an older night
// nobody wrote up is not "last night". The returned session stands for that
// night, so its date and recap are the night's.
func (s *sessionService) LastNightToWriteUp(ctx context.Context, campaignID, today string) (*Session, error) {
	t, err := time.Parse("2006-01-02", today)
	if err != nil {
		return nil, apperror.NewBadRequest("today must be YYYY-MM-DD")
	}
	from := t.AddDate(0, 0, -lastNightLookback).Format("2006-01-02")
	latest, date, err := s.latestNight(ctx, campaignID, from, t.AddDate(0, 0, -1).Format("2006-01-02"))
	if err != nil || latest == nil {
		return nil, err
	}
	full, err := s.repo.FindByID(ctx, latest.ID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("reading last night: %w", err))
	}
	night, err := s.ResolveNight(ctx, full, date)
	if err != nil {
		return nil, err
	}
	view := night.On(full)
	if hasRecap(view) {
		return nil, nil
	}
	return view, nil
}

// LastGameNight finds the latest not cancelled night dated before today. The
// returned session's ScheduledDate is that night's, for a series too.
func (s *sessionService) LastGameNight(ctx context.Context, campaignID, today string) (*Session, error) {
	t, err := time.Parse("2006-01-02", today)
	if err != nil {
		return nil, apperror.NewBadRequest("today must be YYYY-MM-DD")
	}
	latest, date, err := s.latestNight(ctx, campaignID, "0000-01-01", t.AddDate(0, 0, -1).Format("2006-01-02"))
	if err != nil || latest == nil {
		return nil, err
	}
	latest.ScheduledDate = &date
	return latest, nil
}

// latestNight is the not cancelled game night with the latest date inside
// [from, to], and that date.
func (s *sessionService) latestNight(ctx context.Context, campaignID, from, to string) (*Session, string, error) {
	list, err := s.repo.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, "", apperror.NewInternal(fmt.Errorf("listing sessions for the last night: %w", err))
	}
	var latest *Session
	var date string
	for i := range list {
		n := &list[i]
		if n.Status == StatusCancelled {
			continue
		}
		if d := latestNightIn(*n, from, to); d > date {
			latest, date = n, d
		}
	}
	return latest, date, nil
}

// --- Attendees / RSVP ---

// InviteAll adds multiple users as attendees with "invited" status.
func (s *sessionService) InviteAll(ctx context.Context, sessionID string, userIDs []string) error {
	for _, userID := range userIDs {
		if err := s.repo.AddAttendee(ctx, sessionID, userID, RSVPInvited); err != nil {
			return apperror.NewInternal(fmt.Errorf("inviting user %s: %w", userID, err))
		}
	}
	return nil
}

// UpdateRSVP updates a user's attendance status for a session.
func (s *sessionService) UpdateRSVP(ctx context.Context, sessionID, userID, status string) error {
	switch status {
	case RSVPAccepted, RSVPDeclined, RSVPTentative:
		// Valid.
	default:
		return apperror.NewBadRequest("invalid RSVP status: must be accepted, declined, or tentative")
	}

	return s.repo.UpdateAttendeeStatus(ctx, sessionID, userID, status)
}

// RespondRSVP records a member's own answer to a session still taking them.
func (s *sessionService) RespondRSVP(ctx context.Context, session *Session, userID, status string, occurrenceDate *string, note patch.Field[string]) error {
	if !session.AcceptsRSVP() {
		return apperror.NewConflict("this game night is over, so it no longer takes answers")
	}
	// The day is judged where it ends last, so nobody is refused while the
	// night's own date is still under way for them.
	if isPlayed(*session, s.today()) {
		return apperror.NewConflict("this game night has been played, so it no longer takes answers")
	}
	var err error
	if note.Present() || occurrenceDate != nil {
		err = s.UpdateRSVPDetailed(ctx, session.ID, userID, status, occurrenceDate, note)
	} else {
		if err = s.UpdateRSVP(ctx, session.ID, userID, status); err == nil {
			err = s.answerNextNight(ctx, session, userID, status)
		}
	}
	if err == nil {
		s.clearScheduledAsk(ctx, userID, session)
	}
	return err
}

// answerNextNight records an answer that names no night on a series' next
// one. A series' answers are read per night, so without it the member's
// answer would show on the night's own page and nowhere else: not on the
// calendar, in the count, or to the reminders.
func (s *sessionService) answerNextNight(ctx context.Context, session *Session, userID, status string) error {
	if !session.IsRecurring {
		return nil
	}
	date := s.nextNightToAnswer(session)
	if date == "" {
		return nil
	}
	return s.repo.UpsertOccurrenceRSVP(ctx, session.ID, userID, date, status, nil)
}

// ListAttendees returns attendees for a session.
func (s *sessionService) ListAttendees(ctx context.Context, sessionID string) ([]Attendee, error) {
	return s.repo.ListAttendees(ctx, sessionID)
}

// --- Entity Linking ---

// LinkEntity links an entity to a session. Verifies the entity belongs to the
// same campaign to prevent cross-campaign IDOR attacks.
func (s *sessionService) LinkEntity(ctx context.Context, sessionID, entityID, role, campaignID string) error {
	// Verify entity belongs to the same campaign as the session.
	if s.entityChecker != nil {
		belongs, err := s.entityChecker.EntityBelongsToCampaign(ctx, entityID, campaignID)
		if err != nil {
			return apperror.NewInternal(fmt.Errorf("checking entity campaign: %w", err))
		}
		if !belongs {
			return apperror.NewBadRequest("entity does not belong to this campaign")
		}
	}

	switch role {
	case EntityRoleMentioned, EntityRoleEncountered, EntityRoleKey:
		// Valid.
	default:
		role = EntityRoleMentioned
	}
	return s.repo.LinkEntity(ctx, sessionID, entityID, role)
}

// UnlinkEntity removes an entity link from a session.
func (s *sessionService) UnlinkEntity(ctx context.Context, sessionID, entityID string) error {
	return s.repo.UnlinkEntity(ctx, sessionID, entityID)
}

// ListSessionEntities returns entities linked to a session.
func (s *sessionService) ListSessionEntities(ctx context.Context, sessionID string) ([]SessionEntity, error) {
	return s.repo.ListSessionEntities(ctx, sessionID)
}

// FilterEntitiesForViewer narrows a session's linked-entity list to what the
// given viewer may see (ADR-055 rule 3: hidden content is absent, not greyed
// or counted). The repository join that builds `ents` has no privacy
// predicate of its own — see ListSessionEntities — so this is the one place
// that gate is enforced before the list reaches a template.
//
// The owner and Co-DMs (role >= permissions.RoleOwner) get the list back
// unchanged. A Scribe, Player or anonymous viewer is checked
// against the SAME per-entity visibility policy the entities plugin itself
// applies, via EntityVisibilityFilter — never a cheaper approximation, so a
// session page can't disagree with the entity page about what is hidden.
func (s *sessionService) FilterEntitiesForViewer(ctx context.Context, campaignID string, ents []SessionEntity, role int, userID string) ([]SessionEntity, error) {
	if role >= permissions.RoleOwner || len(ents) == 0 {
		return ents, nil
	}

	if s.entityVisibility == nil {
		// Fail CLOSED: with no way to check, a linked entity's name must not
		// reach a viewer who might not be allowed to see it.
		return nil, nil
	}

	ids := make([]string, len(ents))
	for i, e := range ents {
		ids[i] = e.EntityID
	}
	viewable, err := s.entityVisibility.FilterViewableEntityIDs(ctx, campaignID, ids, role, userID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("filtering session entities: %w", err))
	}

	visible := make([]SessionEntity, 0, len(ents))
	for _, e := range ents {
		if viewable[e.EntityID] {
			visible = append(visible, e)
		}
	}
	return visible, nil
}

// SearchSessions returns sessions matching a query for the quick search system.
// Results are formatted to match the entity search JSON format.
func (s *sessionService) SearchSessions(ctx context.Context, campaignID, query string) ([]map[string]string, error) {
	sessions, err := s.repo.SearchByCampaign(ctx, campaignID, query)
	if err != nil {
		return nil, fmt.Errorf("search sessions: %w", err)
	}

	results := make([]map[string]string, 0, len(sessions))
	for _, sess := range sessions {
		results = append(results, map[string]string{
			"id":         sess.ID,
			"name":       sess.Name,
			"type_name":  "Session",
			"type_icon":  "fa-dice-d20",
			"type_color": "#8b5cf6",
			"url":        nightlink.Href(campaignID, sess.ID, "", false),
		})
	}
	return results, nil
}

// ListSessionsForDateRange returns sessions for a campaign that overlap the
// given date range. Used by the calendar plugin to display sessions on the grid.
func (s *sessionService) ListSessionsForDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error) {
	sessions, err := s.repo.ListByDateRange(ctx, campaignID, startDate, endDate)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing sessions for date range: %w", err))
	}
	// Load attendees for each session.
	for i := range sessions {
		attendees, err := s.repo.ListAttendees(ctx, sessions[i].ID)
		if err == nil {
			sessions[i].Attendees = attendees
		}
	}
	return sessions, nil
}

// ListPlannedSessionsInWorldDateRange implements the sessions side of the
// calendar's anchor-move preview.
func (s *sessionService) ListPlannedSessionsInWorldDateRange(ctx context.Context, campaignID, calendarID string, from, to WorldDate, limit int) ([]Session, error) {
	sessions, err := s.repo.ListPlannedByWorldDateRange(ctx, campaignID, calendarID, from, to, limit)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing sessions for world date range: %w", err))
	}
	return sessions, nil
}

// RSVPTokens are one member's single-use answer links for one game night.
type RSVPTokens struct {
	Accept  string
	Maybe   string
	Decline string
	Suggest string
}

// CreateRSVPTokens generates going, maybe, can't-make-it and
// suggest-another-time tokens for a game night invite, so the email can offer
// every answer as one press. night is the date the email names when the night
// is one of a series, "" for a one-off. Tokens are single-use and expire in 7 days.
func (s *sessionService) CreateRSVPTokens(ctx context.Context, sessionID, userID, night string) (RSVPTokens, error) {
	t := RSVPTokens{Accept: generateToken(), Maybe: generateToken(), Decline: generateToken(), Suggest: generateToken()}
	now := time.Now().UTC()
	expires := now.Add(7 * 24 * time.Hour)

	for _, tok := range []struct {
		token  string
		action string
	}{
		{t.Accept, RSVPAccepted},
		{t.Maybe, RSVPTentative},
		{t.Decline, RSVPDeclined},
		{t.Suggest, RSVPActionSuggest},
	} {
		if err := s.repo.CreateRSVPToken(ctx, &RSVPToken{
			Token:     tok.token,
			SessionID: sessionID,
			UserID:    userID,
			Action:    tok.action,
			Night:     night,
			ExpiresAt: expires,
			CreatedAt: now,
		}); err != nil {
			return RSVPTokens{}, apperror.NewInternal(fmt.Errorf("creating rsvp token: %w", err))
		}
	}

	return t, nil
}

// ValidateRSVPToken resolves + checks an RSVP token WITHOUT applying it. Used
// by the GET confirm page so a mail prefetcher's fetch is a pure read; the
// POST (ApplyRSVPToken) is what records the RSVP.
func (s *sessionService) ValidateRSVPToken(ctx context.Context, tokenStr string) (*RSVPToken, error) {
	token, err := s.repo.FindRSVPToken(ctx, tokenStr)
	if err != nil {
		return nil, err
	}
	if token.UsedAt != nil {
		return nil, apperror.NewBadRequest("this RSVP link has already been used")
	}
	if time.Now().UTC().After(token.ExpiresAt) {
		return nil, apperror.NewBadRequest("this RSVP link has expired")
	}
	// A link mailed before the night finished must not count anyone at it.
	if sess, err := s.repo.FindByID(ctx, token.SessionID); err == nil && sess != nil {
		night, ok := mailedNight(sess, token)
		if !takesAnswers(sess, s.today()) || nightEnded(sess, night, s.now()) {
			return nil, apperror.NewBadRequest("this game night is over, so this RSVP link no longer works")
		}
		if !ok {
			return nil, apperror.NewBadRequest("this game night has moved since the email, so please answer it in Chronicle")
		}
	}
	return token, nil
}

// ApplyRSVPToken validates, CONSUMES, then applies an RSVP token. State-changing,
// so it only runs from the POST route (no GET-driven auto-RSVP from link
// prefetchers).
//
// Order matters: consuming first makes the atomic `used_at IS NULL` UPDATE
// the gate, so on two submissions of one single-use link the loser is
// refused before it can write anything. A failure between the two steps
// burns the link without recording the RSVP — the right trade, since the
// member can still answer in the app, whereas applying first would let a
// link be replayed indefinitely.
func (s *sessionService) ApplyRSVPToken(ctx context.Context, tokenStr string) (*RSVPToken, error) {
	token, err := s.ValidateRSVPToken(ctx, tokenStr)
	if err != nil {
		return nil, err
	}
	// Read before consuming, so a failed read does not burn the link.
	sess, err := s.repo.FindByID(ctx, token.SessionID)
	if err != nil {
		return nil, fmt.Errorf("reading the answered game night: %w", err)
	}
	if err := s.repo.MarkRSVPTokenUsed(ctx, tokenStr); err != nil {
		if errors.Is(err, ErrRSVPTokenSpent) {
			return nil, err // lost the race; the winner already applied it
		}
		return nil, apperror.NewInternal(fmt.Errorf("marking token used: %w", err))
	}
	// The series' own row stands for its next night, so an answer about a later
	// one must not change it.
	later := sess != nil && sess.IsRecurring && token.Night != "" && token.Night != s.nextNightToAnswer(sess)
	if !later {
		if err := s.repo.UpdateAttendeeStatus(ctx, token.SessionID, token.UserID, token.Action); err != nil {
			return nil, err
		}
	}
	if sess == nil {
		return token, nil
	}
	// A series' answers are read per night, so the one the email asked about
	// needs its own.
	date, ok := mailedNight(sess, token)
	if ok && date != "" {
		if err := s.repo.UpsertOccurrenceRSVP(ctx, sess.ID, token.UserID, date, token.Action, nil); err != nil {
			return nil, err
		}
	}
	s.clearScheduledAsk(ctx, token.UserID, sess)
	return token, nil
}

// --- Recurring Session Auto-Generation ---

// seriesGoesOn reports whether the night after a played one already has its own
// row, as when the night was played, set back to planned and is played again.
// A cancelled row counts, so a night called off is not brought back; one in the
// Trash does not, or a series could end without anyone being told. Rows carry no
// series id, so the next night is known by what generateNextOccurrence copies,
// allowing for a new name or a new time on it, but not both.
func (s *sessionService) seriesGoesOn(ctx context.Context, played *Session) bool {
	nextDate := computeNextOccurrence(played)
	if nextDate == "" {
		return false
	}
	rows, err := s.repo.ListByCampaign(ctx, played.CampaignID)
	if err != nil {
		slog.Warn("looking for a series' next night", slog.String("session_id", played.ID), slog.Any("error", err))
		return false
	}
	for i := range rows {
		if continues(&rows[i], played, nextDate) {
			return true
		}
	}
	return false
}

// continues reports whether row is the night, on nextDate, that playing played
// made.
func continues(row, played *Session, nextDate string) bool {
	if row.ID == played.ID || !row.IsRecurring || !played.IsRecurring || row.CreatedBy != played.CreatedBy ||
		nextDate == "" || derefStr(row.ScheduledDate) != nextDate ||
		derefStr(row.RecurrenceType) != derefStr(played.RecurrenceType) || row.RecurrenceInterval != played.RecurrenceInterval {
		return false
	}
	at := derefStr(played.ScheduledTime)
	return row.Name == played.Name || (at != "" && derefStr(row.ScheduledTime) == at)
}

// maxSeriesBack bounds how many played nights SeriesBefore walks back.
const maxSeriesBack = 12

// SeriesBefore implements SessionService.
func (s *sessionService) SeriesBefore(ctx context.Context, campaignID, sessionID string) ([]string, error) {
	rows, err := s.repo.ListByCampaign(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("listing a series' played nights: %w", err))
	}
	return seriesBefore(rows, sessionID), nil
}

func seriesBefore(rows []Session, id string) []string {
	var cur *Session
	for i := range rows {
		if rows[i].ID == id {
			cur = &rows[i]
		}
	}
	var out []string
	for cur != nil && len(out) < maxSeriesBack {
		var before *Session
		for i := range rows {
			if r := &rows[i]; r.Status == StatusCompleted && continues(cur, r, computeNextOccurrence(r)) {
				before = r
				break
			}
		}
		if before != nil {
			out = append(out, before.ID)
		}
		cur = before
	}
	return out
}

// generateNextOccurrence creates the next session in a recurring series.
// Returns nil if no next occurrence should be created (past end date, etc.).
func (s *sessionService) generateNextOccurrence(ctx context.Context, completed *Session) (*Session, error) {
	if completed.ScheduledDate == nil || *completed.ScheduledDate == "" {
		return nil, nil
	}

	nextDate := computeNextOccurrence(completed)
	if nextDate == "" {
		return nil, nil
	}

	// Check if past the recurrence end date.
	if completed.RecurrenceEndDate != nil && *completed.RecurrenceEndDate != "" {
		if nextDate > *completed.RecurrenceEndDate {
			return nil, nil
		}
	}

	next := &Session{
		ID:            generateUUID(),
		CampaignID:    completed.CampaignID,
		Name:          completed.Name,
		Summary:       completed.Summary,
		ScheduledDate: &nextDate,
		// Carry the wall-clock time forward so a recurring session keeps its
		// slot (e.g. every Saturday at 7:00 PM); only the date advances.
		// The zone goes with it: without it an email can't put the time on
		// each reader's own clock.
		ScheduledTime:       completed.ScheduledTime,
		ScheduledTZ:         completed.ScheduledTZ,
		Status:              StatusPlanned,
		IsRecurring:         true,
		RecurrenceType:      completed.RecurrenceType,
		RecurrenceInterval:  completed.RecurrenceInterval,
		RecurrenceDayOfWeek: completed.RecurrenceDayOfWeek,
		RecurrenceEndDate:   completed.RecurrenceEndDate,
		// The series' own day goes on, so a night clamped into a short month
		// does not become the series' new day.
		RecurrenceDayOfMonth: completed.RecurrenceDayOfMonth,
		CreatedBy:            completed.CreatedBy,
		CreatedAt:            time.Now().UTC(),
		UpdatedAt:            time.Now().UTC(),
	}

	if err := s.repo.Create(ctx, completed.CampaignID, next); err != nil {
		return nil, nil
	}

	// Nights moved off the series stay off on the row that continues it;
	// without them the moved night comes back beside its one-off.
	if err := s.repo.CarrySkips(ctx, completed.ID, next.ID, nextDate); err != nil {
		slog.Warn("carrying skipped game nights", slog.String("session_id", completed.ID), slog.Any("error", err))
	}

	// So do the answers players have already given for those nights.
	if err := s.repo.CarryOccurrenceRSVPs(ctx, completed.ID, next.ID, nextDate); err != nil {
		slog.Warn("carrying game-night answers", slog.String("session_id", completed.ID), slog.Any("error", err))
	}

	// Entries already started for the nights the new row now carries go with
	// them, so a night shown under the new row finds its entry.
	if s.follower != nil {
		if err := s.follower.HandOnSeries(ctx, completed.ID, next.ID, nextDate); err != nil {
			slog.Warn("handing game-night entries to the next row", slog.String("session_id", completed.ID), slog.Any("error", err))
		}
	}

	// An ask still unread follows the series, or it would settle with the
	// played row and the next date would never be asked about.
	if err := s.repo.MoveUnreadNotificationLink(ctx, NotifSessionScheduled,
		sessionLink(completed.CampaignID, completed.ID), sessionLink(next.CampaignID, next.ID)); err != nil {
		slog.Warn("handing game-night asks to the next row", slog.String("session_id", completed.ID), slog.Any("error", err))
	}

	// Recaps written ahead for later nights belong to the continuing row. A
	// failure leaves them readable on the played row, on their own dates, and
	// must not stop what follows marking a night played.
	err := s.repo.HandOnNightRecaps(ctx, completed.ID, next.ID, nextDate)
	if err != nil {
		// Most failures here are a lock conflict that clears at once.
		err = s.repo.HandOnNightRecaps(ctx, completed.ID, next.ID, nextDate)
	}
	if err != nil {
		slog.Error("handing night recaps to the next row", slog.String("session_id", completed.ID), slog.Any("error", err))
	}

	// Copy attendees from the completed session (all reset to "invited").
	attendees, err := s.repo.ListAttendees(ctx, completed.ID)
	if err == nil {
		for _, a := range attendees {
			_ = s.repo.AddAttendee(ctx, next.ID, a.UserID, RSVPInvited)
		}
	}

	return next, nil
}

// computeNextOccurrence calculates the date one step after the session's own
// scheduled date. Callers that walk a series must use occurrenceAt instead:
// chaining this call re-anchors on each result, which cannot recover a day of
// month that a short month clamped.
func computeNextOccurrence(session *Session) string {
	return occurrenceAt(session, 1)
}

// occurrenceAt returns the nth occurrence (0 is the scheduled date itself) of
// a recurring session, counted from its scheduled date. Monthly steps are
// computed from the start date rather than from the previous result, so a
// series on the 31st lands on each month's last day and returns to the 31st
// instead of drifting (Jan 31, Feb 28, Mar 31, not Mar 3).
func occurrenceAt(session *Session, n int) string {
	if session.ScheduledDate == nil || session.RecurrenceType == nil || n < 0 {
		return ""
	}

	start, err := time.Parse("2006-01-02", *session.ScheduledDate)
	if err != nil {
		return ""
	}

	var at time.Time
	switch *session.RecurrenceType {
	case RecurrenceWeekly:
		at = start.AddDate(0, 0, 7*n)
	case RecurrenceBiWeekly:
		at = start.AddDate(0, 0, 14*n)
	case RecurrenceMonthly:
		at = addMonthsClampedTo(start, n, seriesDay(session, start))
	case RecurrenceCustom:
		interval := session.RecurrenceInterval
		if interval < 1 {
			interval = 1
		}
		at = start.AddDate(0, 0, interval*7*n)
	default:
		return ""
	}

	return at.Format("2006-01-02")
}

// occurrenceIndexBefore returns an occurrence index whose date is before
// date (YYYY-MM-DD), close enough that a walk from it reaches date in a
// step or two. It is 0 when date is not after the series start or cannot be
// read. Monthly steps back one month because a clamped day (the 31st in a
// short month) can land a night in the month after the plain count.
func occurrenceIndexBefore(session *Session, date string) int {
	if session.ScheduledDate == nil || session.RecurrenceType == nil {
		return 0
	}
	start, err := time.Parse("2006-01-02", *session.ScheduledDate)
	if err != nil {
		return 0
	}
	target, err := time.Parse("2006-01-02", date)
	if err != nil || !target.After(start) {
		return 0
	}
	var n int
	switch *session.RecurrenceType {
	case RecurrenceMonthly:
		n = (target.Year()-start.Year())*12 + int(target.Month()) - int(start.Month()) - 1
	case RecurrenceWeekly, RecurrenceBiWeekly, RecurrenceCustom:
		weeks := 1
		switch *session.RecurrenceType {
		case RecurrenceBiWeekly:
			weeks = 2
		case RecurrenceCustom:
			weeks = max(session.RecurrenceInterval, 1)
		}
		// Unix seconds, not Sub: a Duration overflows past about 292 years.
		days := int((target.Unix() - start.Unix()) / 86400)
		// One step short, so the night at the index is strictly before date.
		n = (days - 1) / (7 * weeks)
	default:
		return 0
	}
	return max(n, 0)
}

// addMonthsClampedTo adds n calendar months to t, landing on day clamped to
// the target month's last day. time.AddDate normalises overflow forward
// instead (Jan 31 + 1 month is Mar 3), which would shift the whole series.
func addMonthsClampedTo(t time.Time, n, day int) time.Time {
	year, month, _ := t.Date()
	firstOfTarget := time.Date(year, month+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	lastDay := firstOfTarget.AddDate(0, 1, -1).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day, 0, 0, 0, 0, time.UTC)
}

// seriesDay is the day of the month a monthly series lands on. The stored
// day counts only while start is that day clamped to start's month, so a
// series moved by any path that leaves the stored day behind counts from
// its new date instead of jumping back to the old day.
func seriesDay(s *Session, start time.Time) int {
	if s.RecurrenceDayOfMonth == nil {
		return start.Day()
	}
	d := *s.RecurrenceDayOfMonth
	if d < 1 || d > 31 {
		return start.Day()
	}
	if addMonthsClampedTo(start, 0, d).Day() != start.Day() {
		return start.Day()
	}
	return d
}

// stampSeriesDay records a monthly series' day of the month from its
// scheduled date, and clears it for anything else. It runs only where a
// person sets the series' date or repeat, never when a completed night makes
// the next one, which must keep the day a short month clamped away.
func stampSeriesDay(s *Session) {
	s.RecurrenceDayOfMonth = nil
	if !s.IsRecurring || s.RecurrenceType == nil || *s.RecurrenceType != RecurrenceMonthly || s.ScheduledDate == nil {
		return
	}
	if t, err := time.Parse("2006-01-02", *s.ScheduledDate); err == nil {
		d := t.Day()
		s.RecurrenceDayOfMonth = &d
	}
}

// generateToken creates a secure random token for RSVP email links.
func generateToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

// generateUUID creates a v4 UUID.
func generateUUID() string {
	uuid := make([]byte, 16)
	_, _ = rand.Read(uuid)
	uuid[6] = (uuid[6] & 0x0f) | 0x40
	uuid[8] = (uuid[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}
