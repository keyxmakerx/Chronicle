package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// --- Mock Repository ---

// mockSessionRepo implements SessionRepository with function pointers so
// individual tests can override only the methods they care about. Nil
// methods return sensible zero values (nil error, empty slices).
type mockSessionRepo struct {
	nightRecaps                map[string][]DatedRecap
	skipOccurrenceFn           func(ctx context.Context, sessionID, date string, movedTo *string) error
	carrySkipsFn               func(ctx context.Context, fromID, toID, fromDate string) error
	carryOccurrenceRSVPsFn     func(ctx context.Context, fromID, toID, fromDate string) error
	createFn                   func(ctx context.Context, campaignID string, s *Session) error
	findByIDFn                 func(ctx context.Context, id string) (*Session, error)
	findByIDIncludingDeletedFn func(ctx context.Context, id string) (*Session, error)
	listByCampaignFn           func(ctx context.Context, campaignID string) ([]Session, error)
	listLinkedEventIDsFn       func(ctx context.Context, campaignID string) ([]string, error)
	listDismissedEventIDsFn    func(ctx context.Context, campaignID string) ([]string, error)
	dismissEventFn             func(ctx context.Context, campaignID, eventID, userID string) error
	restoreEventFn             func(ctx context.Context, campaignID, eventID string) error
	listPlannedByWorldDateFn   func(ctx context.Context, campaignID, calendarID string, from, to WorldDate, limit int) ([]Session, error)
	listPlayedByDateRangeFn    func(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error)
	listByDateRangeFn          func(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error)
	listUnstampedCampaignsFn   func(ctx context.Context) ([]string, error)
	stampWorldDateCalendarFn   func(ctx context.Context, campaignID, calendarID string) (int64, error)
	remapMonthPositionsFn      func(ctx context.Context, campaignID, calendarID string, remap map[int]int) (int64, error)
	searchByCampaignFn         func(ctx context.Context, campaignID, query string) ([]Session, error)
	handOnErr                  error
	updateFn                   func(ctx context.Context, s *Session) error
	updateRecapFn              func(ctx context.Context, id string, recap, recapHTML *string) error
	deleteFn                   func(ctx context.Context, id string) error
	addAttendeeFn              func(ctx context.Context, sessionID, userID, status string) error
	updateAttendeeStatusFn     func(ctx context.Context, sessionID, userID, status string) error
	markReadForLinkFn          func(ctx context.Context, userID, ntype, link string) error
	removeAttendeeFn           func(ctx context.Context, sessionID, userID string) error
	listAttendeesFn            func(ctx context.Context, sessionID string) ([]Attendee, error)
	listGoingOrMaybeUserIDsFn  func(ctx context.Context, sessionID, fromDate string) ([]string, error)
	linkEntityFn               func(ctx context.Context, sessionID, entityID, role string) error
	unlinkEntityFn             func(ctx context.Context, sessionID, entityID string) error
	listSessionEntitiesFn      func(ctx context.Context, sessionID string) ([]SessionEntity, error)
	createRSVPTokenFn          func(ctx context.Context, token *RSVPToken) error
	findRSVPTokenFn            func(ctx context.Context, tokenStr string) (*RSVPToken, error)
	markRSVPTokenUsedFn        func(ctx context.Context, tokenStr string) error
	// Availability.
	listUserAvailabilityFn        func(ctx context.Context, campaignID, userID string) ([]AvailabilityBlock, error)
	listCampaignAvailabilityFn    func(ctx context.Context, campaignID string) ([]AvailabilityBlock, error)
	replaceUserAvailabilityFn     func(ctx context.Context, campaignID, userID, tz string, blocks []AvailabilityBlock) error
	listAnsweredUserIDsFn         func(ctx context.Context, campaignID string) (map[string]time.Time, error)
	listUserExceptionsFn          func(ctx context.Context, campaignID, userID string) ([]AvailabilityException, error)
	listCampaignExceptionsRangeFn func(ctx context.Context, campaignID, startDate, endDate string) ([]AvailabilityException, error)
	addExceptionFn                func(ctx context.Context, e *AvailabilityException) error
	countUserExceptionsFn         func(ctx context.Context, campaignID, userID string) (int, error)
	replaceDayExceptionsFn        func(ctx context.Context, campaignID, userID, onDate string, excs []AvailabilityException) error
	deleteExceptionFn             func(ctx context.Context, campaignID, userID, exceptionID string) error
	// Proposals + notifications.
	createProposalFn                 func(ctx context.Context, p *SlotProposal, options []SlotProposalOption) error
	getProposalFn                    func(ctx context.Context, campaignID, proposalID string) (*SlotProposal, []SlotProposalOption, error)
	findProposalByIDFn               func(ctx context.Context, proposalID string) (*SlotProposal, error)
	setProposalWinnerAndCloseFn      func(ctx context.Context, proposalID, winningOptionID string) error
	listProposalsFn                  func(ctx context.Context, campaignID string) ([]SlotProposal, error)
	listProposalOptionsFn            func(ctx context.Context, proposalID string) ([]SlotProposalOption, error)
	findOptionFn                     func(ctx context.Context, optionID string) (*SlotProposalOption, error)
	upsertProposalResponseFn         func(ctx context.Context, r *SlotProposalResponse) error
	listProposalResponsesFn          func(ctx context.Context, proposalID string) ([]SlotProposalResponse, error)
	createProposalTokenFn            func(ctx context.Context, token *SlotProposalToken) error
	findProposalTokenFn              func(ctx context.Context, tokenStr string) (*SlotProposalToken, error)
	markProposalTokenUsedFn          func(ctx context.Context, tokenStr string) error
	latestCampaignNotificationAtFn   func(ctx context.Context, campaignID, ntype string) (time.Time, error)
	listCampaignIDsUsingGameNightsFn func(ctx context.Context) ([]string, error)
	touchAvailabilityAnsweredFn      func(ctx context.Context, campaignID, userID string, at time.Time) (bool, error)
	rewriteAvailabilityZoneFn        func(ctx context.Context, campaignID, userID, tz string, blocks []AvailabilityBlock, from string) error
	confirmAvailabilityZoneFn        func(ctx context.Context, campaignID, userID string) error
	zoneConfirmed                    bool
	mergeUnreadNotificationFn        func(ctx context.Context, n *Notification) error
	createNotificationFn             func(ctx context.Context, n *Notification) error
	listNotificationsFn              func(ctx context.Context, userID string, limit int) ([]Notification, error)
	countUnreadNotificationsFn       func(ctx context.Context, userID string) (int, error)
	listUnreadOfTypeFn               func(ctx context.Context, userID, ntype string, limit int) ([]Notification, error)
	markNotificationReadFn           func(ctx context.Context, userID, notificationID string) error
	markAllNotificationsReadFn       func(ctx context.Context, userID string) error
	// Game-night RSVP.
	setAttendeeNoteFn                   func(ctx context.Context, sessionID, userID string, note *string) error
	setAttendeeExcludedFn               func(ctx context.Context, sessionID, userID string, excluded bool) error
	markSeriesNeedsRecheckFn            func(ctx context.Context, sessionID string) error
	listRespondedUserIDsFn              func(ctx context.Context, sessionID string) ([]string, error)
	softDeleteSessionFn                 func(ctx context.Context, id string) error
	restoreSessionFn                    func(ctx context.Context, id string) (bool, error)
	upsertOccurrenceRSVPFn              func(ctx context.Context, sessionID, userID, occurrenceDate, status string, note *string) error
	listOccurrenceRSVPsFn               func(ctx context.Context, sessionID, occurrenceDate string) ([]OccurrenceRSVP, error)
	setOccurrenceExcludedFn             func(ctx context.Context, sessionID, userID, occurrenceDate string, excluded bool) error
	markOccurrenceNeedsRecheckFn        func(ctx context.Context, sessionID, occurrenceDate string) error
	listOccurrenceRespondedUserIDsFn    func(ctx context.Context, sessionID, occurrenceDate string) ([]string, error)
	markAllOccurrencesNeedsRecheckFn    func(ctx context.Context, sessionID string) error
	listAllOccurrenceRespondedUserIDsFn func(ctx context.Context, sessionID string) ([]string, error)
	createRescheduleSuggestionFn        func(ctx context.Context, s *RescheduleSuggestion) error
	getOrCreateFeedTokenFn              func(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error)
	replaceFeedTokenFn                  func(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error)
	findFeedTokenFn                     func(ctx context.Context, token string) (*CalendarFeedToken, error)
	isCalendarFeedEnabledFn             func(ctx context.Context, campaignID string) (bool, error)
	setCalendarFeedEnabledFn            func(ctx context.Context, campaignID string, enabled bool) error
}

func (m *mockSessionRepo) SetAttendeeNote(ctx context.Context, sessionID, userID string, note *string) error {
	if m.setAttendeeNoteFn != nil {
		return m.setAttendeeNoteFn(ctx, sessionID, userID, note)
	}
	return nil
}

func (m *mockSessionRepo) SetAttendeeExcluded(ctx context.Context, sessionID, userID string, excluded bool) error {
	if m.setAttendeeExcludedFn != nil {
		return m.setAttendeeExcludedFn(ctx, sessionID, userID, excluded)
	}
	return nil
}

func (m *mockSessionRepo) MarkSeriesNeedsRecheck(ctx context.Context, sessionID string) error {
	if m.markSeriesNeedsRecheckFn != nil {
		return m.markSeriesNeedsRecheckFn(ctx, sessionID)
	}
	return nil
}

func (m *mockSessionRepo) ListRespondedUserIDs(ctx context.Context, sessionID string) ([]string, error) {
	if m.listRespondedUserIDsFn != nil {
		return m.listRespondedUserIDsFn(ctx, sessionID)
	}
	return nil, nil
}

func (m *mockSessionRepo) SoftDeleteSession(ctx context.Context, id string) error {
	if m.softDeleteSessionFn != nil {
		return m.softDeleteSessionFn(ctx, id)
	}
	return nil
}

func (m *mockSessionRepo) ListDeleted(ctx context.Context, campaignID string) ([]TrashedSession, error) {
	return nil, nil
}

func (m *mockSessionRepo) PurgeDeletedBefore(ctx context.Context, cutoff time.Time) (int, error) {
	return 0, nil
}

func (m *mockSessionRepo) RestoreSession(ctx context.Context, id string) (bool, error) {
	if m.restoreSessionFn != nil {
		return m.restoreSessionFn(ctx, id)
	}
	return true, nil
}

func (m *mockSessionRepo) UpsertOccurrenceRSVP(ctx context.Context, sessionID, userID, occurrenceDate, status string, note *string) error {
	if m.upsertOccurrenceRSVPFn != nil {
		return m.upsertOccurrenceRSVPFn(ctx, sessionID, userID, occurrenceDate, status, note)
	}
	return nil
}

func (m *mockSessionRepo) ListOccurrenceRSVPs(ctx context.Context, sessionID, occurrenceDate string) ([]OccurrenceRSVP, error) {
	if m.listOccurrenceRSVPsFn != nil {
		return m.listOccurrenceRSVPsFn(ctx, sessionID, occurrenceDate)
	}
	return nil, nil
}

func (m *mockSessionRepo) SetOccurrenceExcluded(ctx context.Context, sessionID, userID, occurrenceDate string, excluded bool) error {
	if m.setOccurrenceExcludedFn != nil {
		return m.setOccurrenceExcludedFn(ctx, sessionID, userID, occurrenceDate, excluded)
	}
	return nil
}

func (m *mockSessionRepo) MarkOccurrenceNeedsRecheck(ctx context.Context, sessionID, occurrenceDate string) error {
	if m.markOccurrenceNeedsRecheckFn != nil {
		return m.markOccurrenceNeedsRecheckFn(ctx, sessionID, occurrenceDate)
	}
	return nil
}

func (m *mockSessionRepo) ListOccurrenceRespondedUserIDs(ctx context.Context, sessionID, occurrenceDate string) ([]string, error) {
	if m.listOccurrenceRespondedUserIDsFn != nil {
		return m.listOccurrenceRespondedUserIDsFn(ctx, sessionID, occurrenceDate)
	}
	return nil, nil
}

func (m *mockSessionRepo) MarkAllOccurrencesNeedsRecheck(ctx context.Context, sessionID string) error {
	if m.markAllOccurrencesNeedsRecheckFn != nil {
		return m.markAllOccurrencesNeedsRecheckFn(ctx, sessionID)
	}
	return nil
}

func (m *mockSessionRepo) ListGoingOrMaybeUserIDs(ctx context.Context, sessionID, fromDate string) ([]string, error) {
	if m.listGoingOrMaybeUserIDsFn != nil {
		return m.listGoingOrMaybeUserIDsFn(ctx, sessionID, fromDate)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListAllOccurrenceRespondedUserIDs(ctx context.Context, sessionID string) ([]string, error) {
	if m.listAllOccurrenceRespondedUserIDsFn != nil {
		return m.listAllOccurrenceRespondedUserIDsFn(ctx, sessionID)
	}
	return nil, nil
}

func (m *mockSessionRepo) CreateRescheduleSuggestion(ctx context.Context, s *RescheduleSuggestion) error {
	if m.createRescheduleSuggestionFn != nil {
		return m.createRescheduleSuggestionFn(ctx, s)
	}
	return nil
}

func (m *mockSessionRepo) GetOrCreateFeedToken(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error) {
	if m.getOrCreateFeedTokenFn != nil {
		return m.getOrCreateFeedTokenFn(ctx, campaignID, userID)
	}
	return nil, nil
}

func (m *mockSessionRepo) ReplaceFeedToken(ctx context.Context, campaignID, userID string) (*CalendarFeedToken, error) {
	if m.replaceFeedTokenFn != nil {
		return m.replaceFeedTokenFn(ctx, campaignID, userID)
	}
	return nil, nil
}

func (m *mockSessionRepo) FindFeedToken(ctx context.Context, token string) (*CalendarFeedToken, error) {
	if m.findFeedTokenFn != nil {
		return m.findFeedTokenFn(ctx, token)
	}
	return nil, nil
}

func (m *mockSessionRepo) IsCalendarFeedEnabled(ctx context.Context, campaignID string) (bool, error) {
	if m.isCalendarFeedEnabledFn != nil {
		return m.isCalendarFeedEnabledFn(ctx, campaignID)
	}
	return true, nil
}

func (m *mockSessionRepo) SetCalendarFeedEnabled(ctx context.Context, campaignID string, enabled bool) error {
	if m.setCalendarFeedEnabledFn != nil {
		return m.setCalendarFeedEnabledFn(ctx, campaignID, enabled)
	}
	return nil
}

func (m *mockSessionRepo) CarrySkips(ctx context.Context, fromID, toID, fromDate string) error {
	if m.carrySkipsFn != nil {
		return m.carrySkipsFn(ctx, fromID, toID, fromDate)
	}
	return nil
}

func (m *mockSessionRepo) CarryOccurrenceRSVPs(ctx context.Context, fromID, toID, fromDate string) error {
	if m.carryOccurrenceRSVPsFn != nil {
		return m.carryOccurrenceRSVPsFn(ctx, fromID, toID, fromDate)
	}
	return nil
}

func (m *mockSessionRepo) GetNightRecap(_ context.Context, id, date string) (*DatedRecap, error) {
	for _, r := range m.nightRecaps[id] {
		if r.Date == date {
			return &r, nil
		}
	}
	return nil, nil
}

func (m *mockSessionRepo) ListNightRecaps(_ context.Context, id string) ([]DatedRecap, error) {
	return m.nightRecaps[id], nil
}

func (m *mockSessionRepo) UpsertNightRecap(_ context.Context, id, date string, recap, recapHTML *string) error {
	if m.nightRecaps == nil {
		m.nightRecaps = map[string][]DatedRecap{}
	}
	m.nightRecaps[id] = append(m.nightRecaps[id], DatedRecap{Date: date, Recap: recap, RecapHTML: recapHTML})
	return nil
}

func (m *mockSessionRepo) SaveNightRecap(ctx context.Context, id string, night NightTarget, recap, recapHTML *string, _ *int64) (RecapSaved, error) {
	if slot := recapSlot(&Session{ScheduledDate: &night.own}, night.date); slot != "" {
		return RecapSaved{Rev: recapRev(recap, recapHTML)}, m.UpsertNightRecap(ctx, id, slot, recap, recapHTML)
	}
	return RecapSaved{Rev: recapRev(recap, recapHTML)}, m.UpdateRecap(ctx, id, recap, recapHTML)
}

func (m *mockSessionRepo) HandOnNightRecaps(context.Context, string, string, string) error {
	return m.handOnErr
}

func (m *mockSessionRepo) SkipOccurrence(ctx context.Context, sessionID, date string, movedTo *string, _ string) error {
	if m.skipOccurrenceFn != nil {
		return m.skipOccurrenceFn(ctx, sessionID, date, movedTo)
	}
	return nil
}

func (m *mockSessionRepo) Create(ctx context.Context, campaignID string, s *Session) error {
	if m.createFn != nil {
		return m.createFn(ctx, campaignID, s)
	}
	return nil
}

func (m *mockSessionRepo) FindByID(ctx context.Context, id string) (*Session, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockSessionRepo) FindByIDIncludingDeleted(ctx context.Context, id string) (*Session, error) {
	if m.findByIDIncludingDeletedFn != nil {
		return m.findByIDIncludingDeletedFn(ctx, id)
	}
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListByCampaign(ctx context.Context, campaignID string) ([]Session, error) {
	if m.listByCampaignFn != nil {
		return m.listByCampaignFn(ctx, campaignID)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListLinkedEventIDs(ctx context.Context, campaignID string) ([]string, error) {
	if m.listLinkedEventIDsFn != nil {
		return m.listLinkedEventIDsFn(ctx, campaignID)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListDismissedEventIDs(ctx context.Context, campaignID string) ([]string, error) {
	if m.listDismissedEventIDsFn != nil {
		return m.listDismissedEventIDsFn(ctx, campaignID)
	}
	return nil, nil
}

func (m *mockSessionRepo) DismissEvent(ctx context.Context, campaignID, eventID, userID string) error {
	if m.dismissEventFn != nil {
		return m.dismissEventFn(ctx, campaignID, eventID, userID)
	}
	return nil
}

func (m *mockSessionRepo) RestoreEvent(ctx context.Context, campaignID, eventID string) error {
	if m.restoreEventFn != nil {
		return m.restoreEventFn(ctx, campaignID, eventID)
	}
	return nil
}

func (m *mockSessionRepo) ListPlannedByWorldDateRange(ctx context.Context, campaignID, calendarID string, from, to WorldDate, limit int) ([]Session, error) {
	if m.listPlannedByWorldDateFn != nil {
		return m.listPlannedByWorldDateFn(ctx, campaignID, calendarID, from, to, limit)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListCampaignIDsWithUnstampedWorldDates(ctx context.Context) ([]string, error) {
	if m.listUnstampedCampaignsFn != nil {
		return m.listUnstampedCampaignsFn(ctx)
	}
	return nil, nil
}

func (m *mockSessionRepo) StampWorldDateCalendar(ctx context.Context, campaignID, calendarID string) (int64, error) {
	if m.stampWorldDateCalendarFn != nil {
		return m.stampWorldDateCalendarFn(ctx, campaignID, calendarID)
	}
	return 0, nil
}

func (m *mockSessionRepo) RemapMonthPositions(ctx context.Context, campaignID, calendarID string, remap map[int]int) (int64, error) {
	if m.remapMonthPositionsFn != nil {
		return m.remapMonthPositionsFn(ctx, campaignID, calendarID, remap)
	}
	return 0, nil
}

func (m *mockSessionRepo) ListPlayedByDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error) {
	if m.listPlayedByDateRangeFn != nil {
		return m.listPlayedByDateRangeFn(ctx, campaignID, startDate, endDate)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListByDateRange(ctx context.Context, campaignID, startDate, endDate string) ([]Session, error) {
	if m.listByDateRangeFn != nil {
		return m.listByDateRangeFn(ctx, campaignID, startDate, endDate)
	}
	return nil, nil
}

func (m *mockSessionRepo) SearchByCampaign(ctx context.Context, campaignID, query string) ([]Session, error) {
	if m.searchByCampaignFn != nil {
		return m.searchByCampaignFn(ctx, campaignID, query)
	}
	return nil, nil
}

func (m *mockSessionRepo) Update(ctx context.Context, s *Session, _ func(Session) *RecapRekey) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, s)
	}
	return nil
}

func (m *mockSessionRepo) UpdateRecap(ctx context.Context, id string, recap, recapHTML *string) error {
	if m.updateRecapFn != nil {
		return m.updateRecapFn(ctx, id, recap, recapHTML)
	}
	return nil
}

func (m *mockSessionRepo) Delete(ctx context.Context, id string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockSessionRepo) AddAttendee(ctx context.Context, sessionID, userID, status string) error {
	if m.addAttendeeFn != nil {
		return m.addAttendeeFn(ctx, sessionID, userID, status)
	}
	return nil
}

func (m *mockSessionRepo) UpdateAttendeeStatus(ctx context.Context, sessionID, userID, status string) error {
	if m.updateAttendeeStatusFn != nil {
		return m.updateAttendeeStatusFn(ctx, sessionID, userID, status)
	}
	return nil
}

func (m *mockSessionRepo) RemoveAttendee(ctx context.Context, sessionID, userID string) error {
	if m.removeAttendeeFn != nil {
		return m.removeAttendeeFn(ctx, sessionID, userID)
	}
	return nil
}

func (m *mockSessionRepo) ListAttendees(ctx context.Context, sessionID string) ([]Attendee, error) {
	if m.listAttendeesFn != nil {
		return m.listAttendeesFn(ctx, sessionID)
	}
	return nil, nil
}

func (m *mockSessionRepo) LinkEntity(ctx context.Context, sessionID, entityID, role string) error {
	if m.linkEntityFn != nil {
		return m.linkEntityFn(ctx, sessionID, entityID, role)
	}
	return nil
}

func (m *mockSessionRepo) UnlinkEntity(ctx context.Context, sessionID, entityID string) error {
	if m.unlinkEntityFn != nil {
		return m.unlinkEntityFn(ctx, sessionID, entityID)
	}
	return nil
}

func (m *mockSessionRepo) ListSessionEntities(ctx context.Context, sessionID string) ([]SessionEntity, error) {
	if m.listSessionEntitiesFn != nil {
		return m.listSessionEntitiesFn(ctx, sessionID)
	}
	return nil, nil
}

func (m *mockSessionRepo) CreateRSVPToken(ctx context.Context, token *RSVPToken) error {
	if m.createRSVPTokenFn != nil {
		return m.createRSVPTokenFn(ctx, token)
	}
	return nil
}

func (m *mockSessionRepo) FindRSVPToken(ctx context.Context, tokenStr string) (*RSVPToken, error) {
	if m.findRSVPTokenFn != nil {
		return m.findRSVPTokenFn(ctx, tokenStr)
	}
	return nil, nil
}

func (m *mockSessionRepo) MarkRSVPTokenUsed(ctx context.Context, tokenStr string) error {
	if m.markRSVPTokenUsedFn != nil {
		return m.markRSVPTokenUsedFn(ctx, tokenStr)
	}
	return nil
}

// --- Availability ---

func (m *mockSessionRepo) ListUserAvailability(ctx context.Context, campaignID, userID string) ([]AvailabilityBlock, error) {
	if m.listUserAvailabilityFn != nil {
		return m.listUserAvailabilityFn(ctx, campaignID, userID)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListCampaignAvailability(ctx context.Context, campaignID string) ([]AvailabilityBlock, error) {
	if m.listCampaignAvailabilityFn != nil {
		return m.listCampaignAvailabilityFn(ctx, campaignID)
	}
	return nil, nil
}

func (m *mockSessionRepo) ReplaceUserAvailability(ctx context.Context, campaignID, userID, tz string, blocks []AvailabilityBlock) error {
	if m.replaceUserAvailabilityFn != nil {
		return m.replaceUserAvailabilityFn(ctx, campaignID, userID, tz, blocks)
	}
	return nil
}

func (m *mockSessionRepo) ListAnsweredUserIDs(ctx context.Context, campaignID string) (map[string]time.Time, error) {
	if m.listAnsweredUserIDsFn != nil {
		return m.listAnsweredUserIDsFn(ctx, campaignID)
	}
	return map[string]time.Time{}, nil
}

func (m *mockSessionRepo) ListUserExceptions(ctx context.Context, campaignID, userID string) ([]AvailabilityException, error) {
	if m.listUserExceptionsFn != nil {
		return m.listUserExceptionsFn(ctx, campaignID, userID)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListCampaignExceptionsInRange(ctx context.Context, campaignID, startDate, endDate string) ([]AvailabilityException, error) {
	if m.listCampaignExceptionsRangeFn != nil {
		return m.listCampaignExceptionsRangeFn(ctx, campaignID, startDate, endDate)
	}
	return nil, nil
}

func (m *mockSessionRepo) AddException(ctx context.Context, e *AvailabilityException) error {
	if m.addExceptionFn != nil {
		return m.addExceptionFn(ctx, e)
	}
	return nil
}

func (m *mockSessionRepo) DeleteException(ctx context.Context, campaignID, userID, exceptionID string) error {
	if m.deleteExceptionFn != nil {
		return m.deleteExceptionFn(ctx, campaignID, userID, exceptionID)
	}
	return nil
}

func (m *mockSessionRepo) CountUserExceptions(ctx context.Context, campaignID, userID string) (int, error) {
	if m.countUserExceptionsFn != nil {
		return m.countUserExceptionsFn(ctx, campaignID, userID)
	}
	return 0, nil
}

func (m *mockSessionRepo) ReplaceDayExceptions(ctx context.Context, campaignID, userID, onDate string, excs []AvailabilityException) error {
	if m.replaceDayExceptionsFn != nil {
		return m.replaceDayExceptionsFn(ctx, campaignID, userID, onDate, excs)
	}
	return nil
}

// --- Proposal + notification mock stubs ---

func (m *mockSessionRepo) CreateProposal(ctx context.Context, p *SlotProposal, options []SlotProposalOption) error {
	if m.createProposalFn != nil {
		return m.createProposalFn(ctx, p, options)
	}
	return nil
}

func (m *mockSessionRepo) GetProposal(ctx context.Context, campaignID, proposalID string) (*SlotProposal, []SlotProposalOption, error) {
	if m.getProposalFn != nil {
		return m.getProposalFn(ctx, campaignID, proposalID)
	}
	return nil, nil, nil
}

func (m *mockSessionRepo) FindProposalByID(ctx context.Context, proposalID string) (*SlotProposal, error) {
	if m.findProposalByIDFn != nil {
		return m.findProposalByIDFn(ctx, proposalID)
	}
	return nil, nil
}

func (m *mockSessionRepo) SetProposalWinnerAndClose(ctx context.Context, proposalID, winningOptionID string) error {
	if m.setProposalWinnerAndCloseFn != nil {
		return m.setProposalWinnerAndCloseFn(ctx, proposalID, winningOptionID)
	}
	return nil
}

func (m *mockSessionRepo) ListProposals(ctx context.Context, campaignID string) ([]SlotProposal, error) {
	if m.listProposalsFn != nil {
		return m.listProposalsFn(ctx, campaignID)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListProposalOptions(ctx context.Context, proposalID string) ([]SlotProposalOption, error) {
	if m.listProposalOptionsFn != nil {
		return m.listProposalOptionsFn(ctx, proposalID)
	}
	return nil, nil
}

func (m *mockSessionRepo) FindOption(ctx context.Context, optionID string) (*SlotProposalOption, error) {
	if m.findOptionFn != nil {
		return m.findOptionFn(ctx, optionID)
	}
	return nil, nil
}

func (m *mockSessionRepo) UpsertProposalResponse(ctx context.Context, r *SlotProposalResponse) error {
	if m.upsertProposalResponseFn != nil {
		return m.upsertProposalResponseFn(ctx, r)
	}
	return nil
}

func (m *mockSessionRepo) ListProposalResponses(ctx context.Context, proposalID string) ([]SlotProposalResponse, error) {
	if m.listProposalResponsesFn != nil {
		return m.listProposalResponsesFn(ctx, proposalID)
	}
	return nil, nil
}

func (m *mockSessionRepo) CreateProposalToken(ctx context.Context, token *SlotProposalToken) error {
	if m.createProposalTokenFn != nil {
		return m.createProposalTokenFn(ctx, token)
	}
	return nil
}

func (m *mockSessionRepo) FindProposalToken(ctx context.Context, tokenStr string) (*SlotProposalToken, error) {
	if m.findProposalTokenFn != nil {
		return m.findProposalTokenFn(ctx, tokenStr)
	}
	return nil, nil
}

func (m *mockSessionRepo) MarkProposalTokenUsed(ctx context.Context, tokenStr string) error {
	if m.markProposalTokenUsedFn != nil {
		return m.markProposalTokenUsedFn(ctx, tokenStr)
	}
	return nil
}

func (m *mockSessionRepo) CreateNotification(ctx context.Context, n *Notification) error {
	if m.createNotificationFn != nil {
		return m.createNotificationFn(ctx, n)
	}
	return nil
}

func (m *mockSessionRepo) MergeUnreadNotification(ctx context.Context, n *Notification) error {
	if m.mergeUnreadNotificationFn != nil {
		return m.mergeUnreadNotificationFn(ctx, n)
	}
	return nil
}

func (m *mockSessionRepo) LatestCampaignNotificationAt(ctx context.Context, campaignID, ntype string) (time.Time, error) {
	if m.latestCampaignNotificationAtFn != nil {
		return m.latestCampaignNotificationAtFn(ctx, campaignID, ntype)
	}
	return time.Time{}, nil
}

func (m *mockSessionRepo) RewriteAvailabilityZone(ctx context.Context, campaignID, userID, tz string, blocks []AvailabilityBlock, from string) error {
	if m.rewriteAvailabilityZoneFn != nil {
		return m.rewriteAvailabilityZoneFn(ctx, campaignID, userID, tz, blocks, from)
	}
	return nil
}

func (m *mockSessionRepo) ConfirmAvailabilityZone(ctx context.Context, campaignID, userID string) error {
	if m.confirmAvailabilityZoneFn != nil {
		return m.confirmAvailabilityZoneFn(ctx, campaignID, userID)
	}
	return nil
}

func (m *mockSessionRepo) AvailabilityZoneConfirmed(ctx context.Context, campaignID, userID string) (bool, error) {
	return m.zoneConfirmed, nil
}

func (m *mockSessionRepo) TouchAvailabilityAnswered(ctx context.Context, campaignID, userID string, at time.Time) (bool, error) {
	if m.touchAvailabilityAnsweredFn != nil {
		return m.touchAvailabilityAnsweredFn(ctx, campaignID, userID, at)
	}
	return true, nil
}

func (m *mockSessionRepo) ListNotifications(ctx context.Context, userID string, limit int) ([]Notification, error) {
	if m.listNotificationsFn != nil {
		return m.listNotificationsFn(ctx, userID, limit)
	}
	return nil, nil
}

func (m *mockSessionRepo) ListUnreadNotificationsOfType(ctx context.Context, userID, ntype string, limit int) ([]Notification, error) {
	if m.listUnreadOfTypeFn != nil {
		return m.listUnreadOfTypeFn(ctx, userID, ntype, limit)
	}
	return nil, nil
}

func (m *mockSessionRepo) ReadCampaignAsks(context.Context, string, string) error { return nil }

func (m *mockSessionRepo) CountUnreadNotifications(ctx context.Context, userID string) (int, error) {
	if m.countUnreadNotificationsFn != nil {
		return m.countUnreadNotificationsFn(ctx, userID)
	}
	return 0, nil
}

func (m *mockSessionRepo) MarkNotificationRead(ctx context.Context, userID, notificationID string) error {
	if m.markNotificationReadFn != nil {
		return m.markNotificationReadFn(ctx, userID, notificationID)
	}
	return nil
}

func (m *mockSessionRepo) MarkNotificationsReadForLink(ctx context.Context, userID, ntype, link string) error {
	if m.markReadForLinkFn != nil {
		return m.markReadForLinkFn(ctx, userID, ntype, link)
	}
	return nil
}

func (m *mockSessionRepo) MoveUnreadNotificationLink(context.Context, string, string, string) error {
	return nil
}

func (m *mockSessionRepo) MarkAllNotificationsRead(ctx context.Context, userID string) error {
	if m.markAllNotificationsReadFn != nil {
		return m.markAllNotificationsReadFn(ctx, userID)
	}
	return nil
}

// --- Mock Entity Campaign Checker ---

// mockEntityChecker implements EntityCampaignChecker for testing entity linking.
type mockEntityChecker struct {
	belongsFn func(ctx context.Context, entityID, campaignID string) (bool, error)
}

func (m *mockEntityChecker) EntityBelongsToCampaign(ctx context.Context, entityID, campaignID string) (bool, error) {
	if m.belongsFn != nil {
		return m.belongsFn(ctx, entityID, campaignID)
	}
	return true, nil
}

// --- Test Helpers ---

// newTestSessionService creates a session service with the given mock repo
// and no entity checker (nil). Use newTestSessionServiceWithChecker when
// testing entity linking.
func newTestSessionService(repo *mockSessionRepo) SessionService {
	return NewSessionService(repo, nil, nil)
}

// newTestSessionServiceWithChecker creates a session service with both a
// mock repo and a mock entity campaign checker.
func newTestSessionServiceWithChecker(repo *mockSessionRepo, checker *mockEntityChecker) SessionService {
	return NewSessionService(repo, checker, nil)
}

// assertAppError asserts that err is a non-nil *apperror.AppError with the
// expected HTTP status code.
func assertAppError(t *testing.T, err error, expectedCode int) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var appErr *apperror.AppError
	if !errors.As(err, &appErr) {
		t.Fatalf("expected AppError, got %T: %v", err, err)
	}
	if appErr.Code != expectedCode {
		t.Errorf("expected status code %d, got %d (message: %s)", expectedCode, appErr.Code, appErr.Message)
	}
}

// strPtr returns a pointer to the given string.
func strPtr(s string) *string { return &s }

// intPtr returns a pointer to the given int.
func intPtr(i int) *int { return &i }

// --- CreateSession Tests ---

func TestCreateSession_Success(t *testing.T) {
	repo := &mockSessionRepo{}
	svc := newTestSessionService(repo)

	session, err := svc.CreateSession(context.Background(), "camp-1", CreateSessionInput{
		Name:      "Session 1",
		CreatedBy: "user-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session == nil {
		t.Fatal("expected session, got nil")
	}
	if session.Name != "Session 1" {
		t.Errorf("expected name 'Session 1', got %q", session.Name)
	}
	if session.CampaignID != "camp-1" {
		t.Errorf("expected campaign_id 'camp-1', got %q", session.CampaignID)
	}
	if session.Status != StatusPlanned {
		t.Errorf("expected status %q, got %q", StatusPlanned, session.Status)
	}
	if session.ID == "" {
		t.Error("expected a generated UUID, got empty string")
	}
	if session.CreatedBy != "user-1" {
		t.Errorf("expected created_by 'user-1', got %q", session.CreatedBy)
	}
}

func TestCreateSession_WithOptionalFields(t *testing.T) {
	repo := &mockSessionRepo{}
	svc := newTestSessionService(repo)

	recType := RecurrenceWeekly
	session, err := svc.CreateSession(context.Background(), "camp-1", CreateSessionInput{
		Name:           "Weekly Game",
		Summary:        strPtr("Our weekly D&D session"),
		ScheduledDate:  strPtr("2026-03-14"),
		CalendarYear:   intPtr(1492),
		CalendarMonth:  intPtr(3),
		CalendarDay:    intPtr(15),
		IsRecurring:    true,
		RecurrenceType: &recType,
		CreatedBy:      "user-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.Summary == nil || *session.Summary != "Our weekly D&D session" {
		t.Errorf("expected summary set, got %v", session.Summary)
	}
	if session.ScheduledDate == nil || *session.ScheduledDate != "2026-03-14" {
		t.Errorf("expected scheduled_date '2026-03-14', got %v", session.ScheduledDate)
	}
	if !session.IsRecurring {
		t.Error("expected is_recurring true")
	}
	if session.RecurrenceType == nil || *session.RecurrenceType != RecurrenceWeekly {
		t.Errorf("expected recurrence_type 'weekly', got %v", session.RecurrenceType)
	}
}

func TestCreateSession_EmptyName(t *testing.T) {
	svc := newTestSessionService(&mockSessionRepo{})
	_, err := svc.CreateSession(context.Background(), "camp-1", CreateSessionInput{
		Name: "",
	})
	assertAppError(t, err, 400)
}

func TestCreateSession_NameTooLong(t *testing.T) {
	svc := newTestSessionService(&mockSessionRepo{})
	longName := strings.Repeat("a", 201)
	_, err := svc.CreateSession(context.Background(), "camp-1", CreateSessionInput{
		Name: longName,
	})
	assertAppError(t, err, 400)
}

func TestCreateSession_NameExactly200Chars(t *testing.T) {
	svc := newTestSessionService(&mockSessionRepo{})
	name := strings.Repeat("a", 200)
	session, err := svc.CreateSession(context.Background(), "camp-1", CreateSessionInput{
		Name:      name,
		CreatedBy: "user-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.Name != name {
		t.Error("expected 200-char name to be accepted")
	}
}

func TestCreateSession_InvalidRecurrenceType(t *testing.T) {
	svc := newTestSessionService(&mockSessionRepo{})
	badType := "daily"
	_, err := svc.CreateSession(context.Background(), "camp-1", CreateSessionInput{
		Name:           "Bad Recurrence",
		IsRecurring:    true,
		RecurrenceType: &badType,
	})
	assertAppError(t, err, 400)
}

func TestCreateSession_ValidRecurrenceTypes(t *testing.T) {
	validTypes := []string{RecurrenceWeekly, RecurrenceBiWeekly, RecurrenceMonthly, RecurrenceCustom}
	for _, rt := range validTypes {
		t.Run(rt, func(t *testing.T) {
			svc := newTestSessionService(&mockSessionRepo{})
			recType := rt
			session, err := svc.CreateSession(context.Background(), "camp-1", CreateSessionInput{
				Name:           "Recurring",
				IsRecurring:    true,
				RecurrenceType: &recType,
				CreatedBy:      "user-1",
			})
			if err != nil {
				t.Fatalf("unexpected error for recurrence type %q: %v", rt, err)
			}
			if session.RecurrenceType == nil || *session.RecurrenceType != rt {
				t.Errorf("expected recurrence type %q, got %v", rt, session.RecurrenceType)
			}
		})
	}
}

func TestCreateSession_IntervalDefaultsToOne(t *testing.T) {
	svc := newTestSessionService(&mockSessionRepo{})
	session, err := svc.CreateSession(context.Background(), "camp-1", CreateSessionInput{
		Name:               "Default Interval",
		RecurrenceInterval: 0,
		CreatedBy:          "user-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.RecurrenceInterval != 1 {
		t.Errorf("expected recurrence_interval 1 (default), got %d", session.RecurrenceInterval)
	}
}

func TestCreateSession_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		createFn: func(_ context.Context, _ string, _ *Session) error {
			return errors.New("db connection lost")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.CreateSession(context.Background(), "camp-1", CreateSessionInput{
		Name:      "Will Fail",
		CreatedBy: "user-1",
	})
	assertAppError(t, err, 500)
}

// --- GetSession Tests ---

func TestGetSession_Success(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id, Name: "Session 1", CampaignID: "camp-1"}, nil
		},
		listAttendeesFn: func(_ context.Context, _ string) ([]Attendee, error) {
			return []Attendee{{UserID: "user-1", Status: RSVPAccepted}}, nil
		},
		listSessionEntitiesFn: func(_ context.Context, _ string) ([]SessionEntity, error) {
			return []SessionEntity{{EntityID: "ent-1", Role: EntityRoleKey}}, nil
		},
	}
	svc := newTestSessionService(repo)

	session, err := svc.GetSession(context.Background(), "sess-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if session.ID != "sess-1" {
		t.Errorf("expected ID 'sess-1', got %q", session.ID)
	}
	if len(session.Attendees) != 1 {
		t.Errorf("expected 1 attendee, got %d", len(session.Attendees))
	}
	if len(session.Entities) != 1 {
		t.Errorf("expected 1 entity, got %d", len(session.Entities))
	}
}

func TestGetSession_NotFound(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, _ string) (*Session, error) {
			return nil, apperror.NewNotFound("session not found")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.GetSession(context.Background(), "nonexistent")
	assertAppError(t, err, 404)
}

func TestGetSession_AttendeesRepoError(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id, Name: "Session 1"}, nil
		},
		listAttendeesFn: func(_ context.Context, _ string) ([]Attendee, error) {
			return nil, errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.GetSession(context.Background(), "sess-1")
	assertAppError(t, err, 500)
}

func TestGetSession_EntitiesRepoError(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id, Name: "Session 1"}, nil
		},
		listAttendeesFn: func(_ context.Context, _ string) ([]Attendee, error) {
			return []Attendee{}, nil
		},
		listSessionEntitiesFn: func(_ context.Context, _ string) ([]SessionEntity, error) {
			return nil, errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.GetSession(context.Background(), "sess-1")
	assertAppError(t, err, 500)
}

// --- ListSessions Tests ---

func TestListSessions_Success(t *testing.T) {
	repo := &mockSessionRepo{
		listByCampaignFn: func(_ context.Context, _ string) ([]Session, error) {
			return []Session{
				{ID: "sess-1", Name: "Session 1"},
				{ID: "sess-2", Name: "Session 2"},
			}, nil
		},
		listAttendeesFn: func(_ context.Context, _ string) ([]Attendee, error) {
			return []Attendee{{UserID: "user-1"}}, nil
		},
	}
	svc := newTestSessionService(repo)

	sessions, err := svc.ListSessions(context.Background(), "camp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) != 2 {
		t.Errorf("expected 2 sessions, got %d", len(sessions))
	}
	// Verify attendees were loaded.
	if len(sessions[0].Attendees) != 1 {
		t.Errorf("expected 1 attendee on first session, got %d", len(sessions[0].Attendees))
	}
}

func TestListSessions_Empty(t *testing.T) {
	repo := &mockSessionRepo{
		listByCampaignFn: func(_ context.Context, _ string) ([]Session, error) {
			return []Session{}, nil
		},
	}
	svc := newTestSessionService(repo)

	sessions, err := svc.ListSessions(context.Background(), "camp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) != 0 {
		t.Errorf("expected 0 sessions, got %d", len(sessions))
	}
}

func TestListSessions_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		listByCampaignFn: func(_ context.Context, _ string) ([]Session, error) {
			return nil, errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.ListSessions(context.Background(), "camp-1")
	assertAppError(t, err, 500)
}

// --- ListPlannedSessions Tests ---

func TestListPlannedSessions_Success(t *testing.T) {
	repo := &mockSessionRepo{
		listByCampaignFn: func(_ context.Context, _ string) ([]Session, error) {
			return []Session{
				{ID: "sess-1", Name: "Upcoming", Status: StatusPlanned},
				{ID: "sess-2", Name: "Done", Status: StatusCompleted},
				{ID: "sess-3", Name: "Also Upcoming", Status: StatusPlanned},
				{ID: "sess-4", Name: "Cancelled", Status: StatusCancelled},
			}, nil
		},
	}
	svc := newTestSessionService(repo)

	sessions, err := svc.ListPlannedSessions(context.Background(), "camp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) != 2 {
		t.Errorf("expected 2 planned sessions, got %d", len(sessions))
	}
	for _, s := range sessions {
		if s.Status != StatusPlanned {
			t.Errorf("expected only planned sessions, got status %q", s.Status)
		}
	}
}

func TestListPlannedSessions_NoneExist(t *testing.T) {
	repo := &mockSessionRepo{
		listByCampaignFn: func(_ context.Context, _ string) ([]Session, error) {
			return []Session{
				{ID: "sess-1", Name: "Done", Status: StatusCompleted},
			}, nil
		},
	}
	svc := newTestSessionService(repo)

	sessions, err := svc.ListPlannedSessions(context.Background(), "camp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) != 0 {
		t.Errorf("expected 0 planned sessions, got %d", len(sessions))
	}
}

func TestListPlannedSessions_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		listByCampaignFn: func(_ context.Context, _ string) ([]Session, error) {
			return nil, errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.ListPlannedSessions(context.Background(), "camp-1")
	assertAppError(t, err, 500)
}

// --- UpdateSession Tests ---

func TestUpdateSession_Success(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id, Name: "Old Name", Status: StatusPlanned, CampaignID: "camp-1"}, nil
		},
		updateFn: func(_ context.Context, s *Session) error {
			if s.Name != "New Name" {
				t.Errorf("expected updated name 'New Name', got %q", s.Name)
			}
			return nil
		},
	}
	svc := newTestSessionService(repo)

	_, err := svc.UpdateSession(context.Background(), "sess-1", UpdateSessionInput{
		Name:   patch.Of("New Name"),
		Status: patch.Of(StatusPlanned),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateSession_NotFound(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, _ string) (*Session, error) {
			return nil, apperror.NewNotFound("session not found")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.UpdateSession(context.Background(), "nonexistent", UpdateSessionInput{
		Name:   patch.Of("Updated"),
		Status: patch.Of(StatusPlanned),
	})
	assertAppError(t, err, 404)
}

func TestUpdateSession_EmptyName(t *testing.T) {
	svc := newTestSessionService(&mockSessionRepo{})
	_, err := svc.UpdateSession(context.Background(), "sess-1", UpdateSessionInput{
		Name:   patch.Of(""),
		Status: patch.Of(StatusPlanned),
	})
	assertAppError(t, err, 400)
}

func TestUpdateSession_InvalidStatusDefaultsToPlanned(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id, Name: "Session", Status: StatusPlanned}, nil
		},
		updateFn: func(_ context.Context, s *Session) error {
			if s.Status != StatusPlanned {
				t.Errorf("expected invalid status to default to 'planned', got %q", s.Status)
			}
			return nil
		},
	}
	svc := newTestSessionService(repo)

	_, err := svc.UpdateSession(context.Background(), "sess-1", UpdateSessionInput{
		Name:   patch.Of("Session"),
		Status: patch.Of("invalid_status"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateSession_RepoUpdateError(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id, Name: "Session", Status: StatusPlanned}, nil
		},
		updateFn: func(_ context.Context, _ *Session) error {
			return apperror.NewInternal(errors.New("db error"))
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.UpdateSession(context.Background(), "sess-1", UpdateSessionInput{
		Name:   patch.Of("Updated"),
		Status: patch.Of(StatusPlanned),
	})
	assertAppError(t, err, 500)
}

func TestUpdateSession_RecurrenceIntervalDefaultsToOne(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id, Name: "Session", Status: StatusPlanned}, nil
		},
		updateFn: func(_ context.Context, s *Session) error {
			if s.RecurrenceInterval != 1 {
				t.Errorf("expected interval to default to 1, got %d", s.RecurrenceInterval)
			}
			return nil
		},
	}
	svc := newTestSessionService(repo)

	_, err := svc.UpdateSession(context.Background(), "sess-1", UpdateSessionInput{
		Name:               patch.Of("Session"),
		Status:             patch.Of(StatusPlanned),
		RecurrenceInterval: patch.Of(0),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateSession_CompletingRecurringSessionGeneratesNext(t *testing.T) {
	createCalled := false
	recType := RecurrenceWeekly
	scheduledDate := "2026-03-07"
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{
				ID:             id,
				CampaignID:     "camp-1",
				Name:           "Weekly Game",
				Status:         StatusPlanned,
				IsRecurring:    true,
				RecurrenceType: &recType,
				ScheduledDate:  &scheduledDate,
				CreatedBy:      "user-1",
			}, nil
		},
		updateFn: func(_ context.Context, _ *Session) error {
			return nil
		},
		createFn: func(_ context.Context, _ string, s *Session) error {
			createCalled = true
			// The next occurrence should be one week later.
			if s.ScheduledDate == nil || *s.ScheduledDate != "2026-03-14" {
				t.Errorf("expected next date '2026-03-14', got %v", s.ScheduledDate)
			}
			if s.Status != StatusPlanned {
				t.Errorf("expected new session to be planned, got %q", s.Status)
			}
			return nil
		},
		listAttendeesFn: func(_ context.Context, _ string) ([]Attendee, error) {
			return []Attendee{{UserID: "user-1"}, {UserID: "user-2"}}, nil
		},
	}
	svc := newTestSessionService(repo)

	nextSession, err := svc.UpdateSession(context.Background(), "sess-1", UpdateSessionInput{
		Name:           patch.Of("Weekly Game"),
		Status:         patch.Of(StatusCompleted),
		IsRecurring:    patch.Of(true),
		RecurrenceType: patch.Of(recType),
		ScheduledDate:  patch.Of(scheduledDate),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !createCalled {
		t.Error("expected next occurrence to be created")
	}
	if nextSession == nil {
		t.Fatal("expected next session to be returned, got nil")
	}
}

func TestUpdateSession_CompletingNonRecurringReturnsNil(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{
				ID:          id,
				Name:        "One-off Game",
				Status:      StatusPlanned,
				IsRecurring: false,
			}, nil
		},
	}
	svc := newTestSessionService(repo)

	nextSession, err := svc.UpdateSession(context.Background(), "sess-1", UpdateSessionInput{
		Name:   patch.Of("One-off Game"),
		Status: patch.Of(StatusCompleted),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if nextSession != nil {
		t.Errorf("expected nil for non-recurring completion, got %v", nextSession)
	}
}

// --- DeleteSession Tests ---

func TestDeleteSession_Success(t *testing.T) {
	deleted := false
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id}, nil
		},
		softDeleteSessionFn: func(_ context.Context, id string) error {
			deleted = true
			if id != "sess-1" {
				t.Errorf("expected delete ID 'sess-1', got %q", id)
			}
			return nil
		},
	}
	svc := newTestSessionService(repo)

	_, err := svc.DeleteSession(context.Background(), "sess-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !deleted {
		t.Error("expected SoftDeleteSession to be called on repo")
	}
}

func TestDeleteSession_NotFound(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, _ string) (*Session, error) {
			return nil, apperror.NewNotFound("session not found")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.DeleteSession(context.Background(), "nonexistent")
	assertAppError(t, err, 404)
}

func TestDeleteSession_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) {
			return &Session{ID: id}, nil
		},
		softDeleteSessionFn: func(_ context.Context, _ string) error {
			return errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.DeleteSession(context.Background(), "sess-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- UpdateSessionRecap Tests ---

func TestUpdateSessionRecap_Success(t *testing.T) {
	recapCalled := false
	repo := &mockSessionRepo{
		updateRecapFn: func(_ context.Context, id string, recap, recapHTML *string) error {
			recapCalled = true
			if id != "sess-1" {
				t.Errorf("expected id 'sess-1', got %q", id)
			}
			if recap == nil || *recap != "Session recap content" {
				t.Errorf("expected recap content, got %v", recap)
			}
			if recapHTML == nil || *recapHTML != "<p>Session recap content</p>" {
				t.Errorf("expected recap HTML, got %v", recapHTML)
			}
			return nil
		},
	}
	svc := newTestSessionService(repo)

	recap := "Session recap content"
	recapHTML := "<p>Session recap content</p>"
	err := svc.UpdateSessionRecap(context.Background(), "sess-1", &recap, &recapHTML)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !recapCalled {
		t.Error("expected UpdateRecap to be called on repo")
	}
}

func TestUpdateSessionRecap_NilValues(t *testing.T) {
	repo := &mockSessionRepo{
		updateRecapFn: func(_ context.Context, _ string, recap, recapHTML *string) error {
			if recap != nil {
				t.Errorf("expected nil recap, got %v", recap)
			}
			if recapHTML != nil {
				t.Errorf("expected nil recapHTML, got %v", recapHTML)
			}
			return nil
		},
	}
	svc := newTestSessionService(repo)

	err := svc.UpdateSessionRecap(context.Background(), "sess-1", nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpdateSessionRecap_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		updateRecapFn: func(_ context.Context, _ string, _, _ *string) error {
			return apperror.NewNotFound("session not found")
		},
	}
	svc := newTestSessionService(repo)

	recap := "content"
	err := svc.UpdateSessionRecap(context.Background(), "nonexistent", &recap, nil)
	assertAppError(t, err, 404)
}

// --- UpdateRSVP Tests ---

func TestUpdateRSVP_Success(t *testing.T) {
	validStatuses := []string{RSVPAccepted, RSVPDeclined, RSVPTentative}
	for _, status := range validStatuses {
		t.Run(status, func(t *testing.T) {
			updateCalled := false
			repo := &mockSessionRepo{
				updateAttendeeStatusFn: func(_ context.Context, sessionID, userID, s string) error {
					updateCalled = true
					if sessionID != "sess-1" {
						t.Errorf("expected sessionID 'sess-1', got %q", sessionID)
					}
					if userID != "user-1" {
						t.Errorf("expected userID 'user-1', got %q", userID)
					}
					if s != status {
						t.Errorf("expected status %q, got %q", status, s)
					}
					return nil
				},
			}
			svc := newTestSessionService(repo)

			err := svc.UpdateRSVP(context.Background(), "sess-1", "user-1", status)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !updateCalled {
				t.Error("expected UpdateAttendeeStatus to be called on repo")
			}
		})
	}
}

func TestUpdateRSVP_InvalidStatus(t *testing.T) {
	svc := newTestSessionService(&mockSessionRepo{})
	err := svc.UpdateRSVP(context.Background(), "sess-1", "user-1", "maybe")
	assertAppError(t, err, 400)
}

func TestUpdateRSVP_InvitedStatusIsInvalid(t *testing.T) {
	// "invited" is a valid attendee status but NOT a valid RSVP response.
	svc := newTestSessionService(&mockSessionRepo{})
	err := svc.UpdateRSVP(context.Background(), "sess-1", "user-1", RSVPInvited)
	assertAppError(t, err, 400)
}

func TestUpdateRSVP_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		updateAttendeeStatusFn: func(_ context.Context, _, _, _ string) error {
			return apperror.NewNotFound("attendee not found")
		},
	}
	svc := newTestSessionService(repo)
	err := svc.UpdateRSVP(context.Background(), "sess-1", "user-1", RSVPAccepted)
	assertAppError(t, err, 404)
}

// --- ListAttendees Tests ---

func TestListAttendees_Success(t *testing.T) {
	repo := &mockSessionRepo{
		listAttendeesFn: func(_ context.Context, sessionID string) ([]Attendee, error) {
			return []Attendee{
				{UserID: "user-1", Status: RSVPAccepted, DisplayName: "Alice"},
				{UserID: "user-2", Status: RSVPDeclined, DisplayName: "Bob"},
			}, nil
		},
	}
	svc := newTestSessionService(repo)

	attendees, err := svc.ListAttendees(context.Background(), "sess-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(attendees) != 2 {
		t.Errorf("expected 2 attendees, got %d", len(attendees))
	}
}

func TestListAttendees_Empty(t *testing.T) {
	repo := &mockSessionRepo{
		listAttendeesFn: func(_ context.Context, _ string) ([]Attendee, error) {
			return nil, nil
		},
	}
	svc := newTestSessionService(repo)

	attendees, err := svc.ListAttendees(context.Background(), "sess-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(attendees) != 0 {
		t.Errorf("expected 0 attendees, got %d", len(attendees))
	}
}

func TestListAttendees_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		listAttendeesFn: func(_ context.Context, _ string) ([]Attendee, error) {
			return nil, errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.ListAttendees(context.Background(), "sess-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- InviteAll Tests ---

func TestInviteAll_Success(t *testing.T) {
	invitedUsers := make(map[string]bool)
	repo := &mockSessionRepo{
		addAttendeeFn: func(_ context.Context, sessionID, userID, status string) error {
			invitedUsers[userID] = true
			if status != RSVPInvited {
				t.Errorf("expected status %q, got %q", RSVPInvited, status)
			}
			return nil
		},
	}
	svc := newTestSessionService(repo)

	err := svc.InviteAll(context.Background(), "sess-1", []string{"user-1", "user-2", "user-3"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invitedUsers) != 3 {
		t.Errorf("expected 3 users invited, got %d", len(invitedUsers))
	}
}

func TestInviteAll_EmptyList(t *testing.T) {
	svc := newTestSessionService(&mockSessionRepo{})
	err := svc.InviteAll(context.Background(), "sess-1", []string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInviteAll_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		addAttendeeFn: func(_ context.Context, _, _, _ string) error {
			return errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	err := svc.InviteAll(context.Background(), "sess-1", []string{"user-1"})
	assertAppError(t, err, 500)
}

// --- LinkEntity Tests ---

func TestLinkEntity_Success(t *testing.T) {
	linkCalled := false
	checker := &mockEntityChecker{
		belongsFn: func(_ context.Context, entityID, campaignID string) (bool, error) {
			return true, nil
		},
	}
	repo := &mockSessionRepo{
		linkEntityFn: func(_ context.Context, sessionID, entityID, role string) error {
			linkCalled = true
			if role != EntityRoleKey {
				t.Errorf("expected role %q, got %q", EntityRoleKey, role)
			}
			return nil
		},
	}
	svc := newTestSessionServiceWithChecker(repo, checker)

	err := svc.LinkEntity(context.Background(), "sess-1", "ent-1", EntityRoleKey, "camp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !linkCalled {
		t.Error("expected LinkEntity to be called on repo")
	}
}

func TestLinkEntity_EntityNotInCampaign(t *testing.T) {
	checker := &mockEntityChecker{
		belongsFn: func(_ context.Context, _, _ string) (bool, error) {
			return false, nil
		},
	}
	svc := newTestSessionServiceWithChecker(&mockSessionRepo{}, checker)

	err := svc.LinkEntity(context.Background(), "sess-1", "ent-1", EntityRoleKey, "camp-1")
	assertAppError(t, err, 400)
}

func TestLinkEntity_CheckerError(t *testing.T) {
	checker := &mockEntityChecker{
		belongsFn: func(_ context.Context, _, _ string) (bool, error) {
			return false, errors.New("db error")
		},
	}
	svc := newTestSessionServiceWithChecker(&mockSessionRepo{}, checker)

	err := svc.LinkEntity(context.Background(), "sess-1", "ent-1", EntityRoleKey, "camp-1")
	assertAppError(t, err, 500)
}

func TestLinkEntity_InvalidRoleDefaultsToMentioned(t *testing.T) {
	repo := &mockSessionRepo{
		linkEntityFn: func(_ context.Context, _, _, role string) error {
			if role != EntityRoleMentioned {
				t.Errorf("expected invalid role to default to %q, got %q", EntityRoleMentioned, role)
			}
			return nil
		},
	}
	// No checker so the campaign ownership check is skipped.
	svc := newTestSessionService(repo)

	err := svc.LinkEntity(context.Background(), "sess-1", "ent-1", "unknown_role", "camp-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLinkEntity_ValidRoles(t *testing.T) {
	roles := []string{EntityRoleMentioned, EntityRoleEncountered, EntityRoleKey}
	for _, role := range roles {
		t.Run(role, func(t *testing.T) {
			repo := &mockSessionRepo{
				linkEntityFn: func(_ context.Context, _, _, r string) error {
					if r != role {
						t.Errorf("expected role %q, got %q", role, r)
					}
					return nil
				},
			}
			svc := newTestSessionService(repo)
			err := svc.LinkEntity(context.Background(), "sess-1", "ent-1", role, "camp-1")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// --- UnlinkEntity Tests ---

func TestUnlinkEntity_Success(t *testing.T) {
	unlinkCalled := false
	repo := &mockSessionRepo{
		unlinkEntityFn: func(_ context.Context, sessionID, entityID string) error {
			unlinkCalled = true
			return nil
		},
	}
	svc := newTestSessionService(repo)

	err := svc.UnlinkEntity(context.Background(), "sess-1", "ent-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !unlinkCalled {
		t.Error("expected UnlinkEntity to be called on repo")
	}
}

func TestUnlinkEntity_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		unlinkEntityFn: func(_ context.Context, _, _ string) error {
			return errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	err := svc.UnlinkEntity(context.Background(), "sess-1", "ent-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- ListSessionEntities Tests ---

func TestListSessionEntities_Success(t *testing.T) {
	repo := &mockSessionRepo{
		listSessionEntitiesFn: func(_ context.Context, _ string) ([]SessionEntity, error) {
			return []SessionEntity{
				{EntityID: "ent-1", Role: EntityRoleKey, EntityName: "Dragon"},
				{EntityID: "ent-2", Role: EntityRoleMentioned, EntityName: "Innkeeper"},
			}, nil
		},
	}
	svc := newTestSessionService(repo)

	entities, err := svc.ListSessionEntities(context.Background(), "sess-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entities) != 2 {
		t.Errorf("expected 2 entities, got %d", len(entities))
	}
}

func TestListSessionEntities_Empty(t *testing.T) {
	repo := &mockSessionRepo{
		listSessionEntitiesFn: func(_ context.Context, _ string) ([]SessionEntity, error) {
			return nil, nil
		},
	}
	svc := newTestSessionService(repo)

	entities, err := svc.ListSessionEntities(context.Background(), "sess-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(entities) != 0 {
		t.Errorf("expected 0 entities, got %d", len(entities))
	}
}

// --- SearchSessions Tests ---

func TestSearchSessions_Success(t *testing.T) {
	repo := &mockSessionRepo{
		searchByCampaignFn: func(_ context.Context, campaignID, query string) ([]Session, error) {
			return []Session{
				{ID: "sess-1", Name: "Dragon's Lair"},
			}, nil
		},
	}
	svc := newTestSessionService(repo)

	results, err := svc.SearchSessions(context.Background(), "camp-1", "dragon")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0]["name"] != "Dragon's Lair" {
		t.Errorf("expected name 'Dragon's Lair', got %q", results[0]["name"])
	}
	if results[0]["type_name"] != "Session" {
		t.Errorf("expected type_name 'Session', got %q", results[0]["type_name"])
	}
	if results[0]["type_icon"] != "fa-dice-d20" {
		t.Errorf("expected type_icon 'fa-dice-d20', got %q", results[0]["type_icon"])
	}
	if results[0]["type_color"] != "#8b5cf6" {
		t.Errorf("expected type_color '#8b5cf6', got %q", results[0]["type_color"])
	}
	expectedURL := "/campaigns/camp-1/logbook?night=sess-1"
	if results[0]["url"] != expectedURL {
		t.Errorf("expected url %q, got %q", expectedURL, results[0]["url"])
	}
}

func TestSearchSessions_Empty(t *testing.T) {
	repo := &mockSessionRepo{
		searchByCampaignFn: func(_ context.Context, _, _ string) ([]Session, error) {
			return []Session{}, nil
		},
	}
	svc := newTestSessionService(repo)

	results, err := svc.SearchSessions(context.Background(), "camp-1", "nonexistent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

func TestSearchSessions_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		searchByCampaignFn: func(_ context.Context, _, _ string) ([]Session, error) {
			return nil, errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.SearchSessions(context.Background(), "camp-1", "query")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- ListSessionsForDateRange Tests ---

func TestListSessionsForDateRange_Success(t *testing.T) {
	repo := &mockSessionRepo{
		listByDateRangeFn: func(_ context.Context, campaignID, start, end string) ([]Session, error) {
			if start != "2026-03-01" || end != "2026-03-31" {
				t.Errorf("expected date range 2026-03-01 to 2026-03-31, got %s to %s", start, end)
			}
			return []Session{
				{ID: "sess-1", Name: "March Session"},
			}, nil
		},
		listAttendeesFn: func(_ context.Context, _ string) ([]Attendee, error) {
			return []Attendee{{UserID: "user-1"}}, nil
		},
	}
	svc := newTestSessionService(repo)

	sessions, err := svc.ListSessionsForDateRange(context.Background(), "camp-1", "2026-03-01", "2026-03-31")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sessions) != 1 {
		t.Errorf("expected 1 session, got %d", len(sessions))
	}
	if len(sessions[0].Attendees) != 1 {
		t.Errorf("expected attendees loaded, got %d", len(sessions[0].Attendees))
	}
}

func TestListSessionsForDateRange_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		listByDateRangeFn: func(_ context.Context, _, _, _ string) ([]Session, error) {
			return nil, errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.ListSessionsForDateRange(context.Background(), "camp-1", "2026-03-01", "2026-03-31")
	assertAppError(t, err, 500)
}

// --- CreateRSVPTokens Tests ---

func TestCreateRSVPTokens_Success(t *testing.T) {
	tokensCreated := 0
	repo := &mockSessionRepo{
		createRSVPTokenFn: func(_ context.Context, token *RSVPToken) error {
			tokensCreated++
			if token.SessionID != "sess-1" {
				t.Errorf("expected session_id 'sess-1', got %q", token.SessionID)
			}
			if token.UserID != "user-1" {
				t.Errorf("expected user_id 'user-1', got %q", token.UserID)
			}
			if token.Action != RSVPAccepted && token.Action != RSVPTentative && token.Action != RSVPDeclined && token.Action != RSVPActionSuggest {
				t.Errorf("expected action 'accepted', 'tentative', 'declined', or 'suggest', got %q", token.Action)
			}
			if token.Token == "" {
				t.Error("expected non-empty token")
			}
			// Verify expiry is roughly 7 days from now.
			expectedExpiry := time.Now().UTC().Add(7 * 24 * time.Hour)
			if token.ExpiresAt.Before(expectedExpiry.Add(-time.Minute)) || token.ExpiresAt.After(expectedExpiry.Add(time.Minute)) {
				t.Errorf("expected expiry near %v, got %v", expectedExpiry, token.ExpiresAt)
			}
			return nil
		},
	}
	svc := newTestSessionService(repo)

	toks, err := svc.CreateRSVPTokens(context.Background(), "sess-1", "user-1", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seen := map[string]bool{}
	for name, tok := range map[string]string{"accept": toks.Accept, "maybe": toks.Maybe, "decline": toks.Decline, "suggest": toks.Suggest} {
		if tok == "" {
			t.Errorf("expected non-empty %s token", name)
		}
		if seen[tok] {
			t.Errorf("the %s token repeats another", name)
		}
		seen[tok] = true
	}
	if tokensCreated != 4 {
		t.Errorf("expected 4 tokens created (accept, maybe, decline, suggest), got %d", tokensCreated)
	}
}

func TestCreateRSVPTokens_RepoError(t *testing.T) {
	repo := &mockSessionRepo{
		createRSVPTokenFn: func(_ context.Context, _ *RSVPToken) error {
			return errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.CreateRSVPTokens(context.Background(), "sess-1", "user-1", "")
	assertAppError(t, err, 500)
}

// --- RedeemRSVPToken Tests ---

func TestRedeemRSVPToken_Success(t *testing.T) {
	repo := &mockSessionRepo{
		findRSVPTokenFn: func(_ context.Context, tokenStr string) (*RSVPToken, error) {
			return &RSVPToken{
				Token:     tokenStr,
				SessionID: "sess-1",
				UserID:    "user-1",
				Action:    RSVPAccepted,
				ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
				UsedAt:    nil,
			}, nil
		},
		updateAttendeeStatusFn: func(_ context.Context, sessionID, userID, status string) error {
			if status != RSVPAccepted {
				t.Errorf("expected status %q, got %q", RSVPAccepted, status)
			}
			return nil
		},
		markRSVPTokenUsedFn: func(_ context.Context, _ string) error {
			return nil
		},
	}
	svc := newTestSessionService(repo)

	token, err := svc.ApplyRSVPToken(context.Background(), "valid-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token == nil {
		t.Fatal("expected token, got nil")
	}
	if token.Action != RSVPAccepted {
		t.Errorf("expected action %q, got %q", RSVPAccepted, token.Action)
	}
}

func TestRedeemRSVPToken_NotFound(t *testing.T) {
	repo := &mockSessionRepo{
		findRSVPTokenFn: func(_ context.Context, _ string) (*RSVPToken, error) {
			return nil, apperror.NewNotFound("this link doesn't work any more")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.ApplyRSVPToken(context.Background(), "bad-token")
	assertAppError(t, err, 404)
}

func TestRedeemRSVPToken_AlreadyUsed(t *testing.T) {
	usedAt := time.Now().UTC().Add(-time.Hour)
	repo := &mockSessionRepo{
		findRSVPTokenFn: func(_ context.Context, _ string) (*RSVPToken, error) {
			return &RSVPToken{
				Token:     "used-token",
				SessionID: "sess-1",
				UserID:    "user-1",
				Action:    RSVPAccepted,
				ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
				UsedAt:    &usedAt,
			}, nil
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.ApplyRSVPToken(context.Background(), "used-token")
	assertAppError(t, err, 400)
}

func TestRedeemRSVPToken_Expired(t *testing.T) {
	repo := &mockSessionRepo{
		findRSVPTokenFn: func(_ context.Context, _ string) (*RSVPToken, error) {
			return &RSVPToken{
				Token:     "expired-token",
				SessionID: "sess-1",
				UserID:    "user-1",
				Action:    RSVPAccepted,
				ExpiresAt: time.Now().UTC().Add(-24 * time.Hour), // Expired yesterday.
				UsedAt:    nil,
			}, nil
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.ApplyRSVPToken(context.Background(), "expired-token")
	assertAppError(t, err, 400)
}

func TestRedeemRSVPToken_UpdateAttendeeError(t *testing.T) {
	repo := &mockSessionRepo{
		findRSVPTokenFn: func(_ context.Context, _ string) (*RSVPToken, error) {
			return &RSVPToken{
				Token:     "valid-token",
				SessionID: "sess-1",
				UserID:    "user-1",
				Action:    RSVPAccepted,
				ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
				UsedAt:    nil,
			}, nil
		},
		updateAttendeeStatusFn: func(_ context.Context, _, _, _ string) error {
			return apperror.NewNotFound("attendee not found")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.ApplyRSVPToken(context.Background(), "valid-token")
	assertAppError(t, err, 404)
}

func TestRedeemRSVPToken_MarkUsedError(t *testing.T) {
	repo := &mockSessionRepo{
		findRSVPTokenFn: func(_ context.Context, _ string) (*RSVPToken, error) {
			return &RSVPToken{
				Token:     "valid-token",
				SessionID: "sess-1",
				UserID:    "user-1",
				Action:    RSVPDeclined,
				ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
				UsedAt:    nil,
			}, nil
		},
		updateAttendeeStatusFn: func(_ context.Context, _, _, _ string) error {
			return nil
		},
		markRSVPTokenUsedFn: func(_ context.Context, _ string) error {
			return errors.New("db error")
		},
	}
	svc := newTestSessionService(repo)
	_, err := svc.ApplyRSVPToken(context.Background(), "valid-token")
	assertAppError(t, err, 500)
}

// --- computeNextOccurrence Tests ---

func TestComputeNextOccurrence_Weekly(t *testing.T) {
	recType := RecurrenceWeekly
	date := "2026-03-07"
	session := &Session{
		ScheduledDate:  &date,
		RecurrenceType: &recType,
	}
	next := computeNextOccurrence(session)
	if next != "2026-03-14" {
		t.Errorf("expected '2026-03-14', got %q", next)
	}
}

func TestComputeNextOccurrence_BiWeekly(t *testing.T) {
	recType := RecurrenceBiWeekly
	date := "2026-03-07"
	session := &Session{
		ScheduledDate:  &date,
		RecurrenceType: &recType,
	}
	next := computeNextOccurrence(session)
	if next != "2026-03-21" {
		t.Errorf("expected '2026-03-21', got %q", next)
	}
}

func TestComputeNextOccurrence_Monthly(t *testing.T) {
	recType := RecurrenceMonthly
	date := "2026-03-07"
	session := &Session{
		ScheduledDate:  &date,
		RecurrenceType: &recType,
	}
	next := computeNextOccurrence(session)
	if next != "2026-04-07" {
		t.Errorf("expected '2026-04-07', got %q", next)
	}
}

func TestComputeNextOccurrence_Custom(t *testing.T) {
	recType := RecurrenceCustom
	date := "2026-03-07"
	session := &Session{
		ScheduledDate:      &date,
		RecurrenceType:     &recType,
		RecurrenceInterval: 3, // Every 3 weeks.
	}
	next := computeNextOccurrence(session)
	if next != "2026-03-28" {
		t.Errorf("expected '2026-03-28', got %q", next)
	}
}

func TestComputeNextOccurrence_CustomDefaultInterval(t *testing.T) {
	recType := RecurrenceCustom
	date := "2026-03-07"
	session := &Session{
		ScheduledDate:      &date,
		RecurrenceType:     &recType,
		RecurrenceInterval: 0, // Should default to 1 week.
	}
	next := computeNextOccurrence(session)
	if next != "2026-03-14" {
		t.Errorf("expected '2026-03-14' for default interval, got %q", next)
	}
}

func TestComputeNextOccurrence_NilScheduledDate(t *testing.T) {
	recType := RecurrenceWeekly
	session := &Session{
		ScheduledDate:  nil,
		RecurrenceType: &recType,
	}
	next := computeNextOccurrence(session)
	if next != "" {
		t.Errorf("expected empty string for nil scheduled date, got %q", next)
	}
}

func TestComputeNextOccurrence_NilRecurrenceType(t *testing.T) {
	date := "2026-03-07"
	session := &Session{
		ScheduledDate:  &date,
		RecurrenceType: nil,
	}
	next := computeNextOccurrence(session)
	if next != "" {
		t.Errorf("expected empty string for nil recurrence type, got %q", next)
	}
}

func TestComputeNextOccurrence_InvalidDate(t *testing.T) {
	recType := RecurrenceWeekly
	badDate := "not-a-date"
	session := &Session{
		ScheduledDate:  &badDate,
		RecurrenceType: &recType,
	}
	next := computeNextOccurrence(session)
	if next != "" {
		t.Errorf("expected empty string for invalid date, got %q", next)
	}
}

func TestComputeNextOccurrence_UnknownRecurrenceType(t *testing.T) {
	unknownType := "daily"
	date := "2026-03-07"
	session := &Session{
		ScheduledDate:  &date,
		RecurrenceType: &unknownType,
	}
	next := computeNextOccurrence(session)
	if next != "" {
		t.Errorf("expected empty string for unknown recurrence type, got %q", next)
	}
}

// TestAttendee_NoteNeverSerializesToJSON pins Attendee.Note's json:"-" tag:
// nothing in this codebase serializes Attendee to JSON today (every read
// renders Templ/HTML), so this only guards against a future JSON endpoint
// silently handing every attendee's private note to every viewer by
// inheriting a stray json tag.
func TestAttendee_NoteNeverSerializesToJSON(t *testing.T) {
	note := "running 15 late"
	a := Attendee{ID: 1, SessionID: "s1", UserID: "u1", Status: RSVPAccepted, Note: &note}
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(b), "running 15 late") || strings.Contains(string(b), `"note"`) {
		t.Errorf("Attendee.Note leaked into JSON output: %s", b)
	}
}

func TestListPlannedSessionsInWorldDateRange(t *testing.T) {
	y, m, d := 1000, 3, 4
	tests := []struct {
		name    string
		repoErr error
		wantErr bool
	}{
		{"passes the repository result through", nil, false},
		{"a repository failure is wrapped, never returned raw", errors.New("db down"), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotCamp, gotCal string
			var gotFrom, gotTo WorldDate
			var gotLimit int
			svc := NewSessionService(&mockSessionRepo{
				listPlannedByWorldDateFn: func(_ context.Context, camp, cal string, from, to WorldDate, limit int) ([]Session, error) {
					gotCal = cal
					gotCamp, gotFrom, gotTo, gotLimit = camp, from, to, limit
					if tc.repoErr != nil {
						return nil, tc.repoErr
					}
					return []Session{{ID: "s1", Name: "Night", CalendarYear: &y, CalendarMonth: &m, CalendarDay: &d}}, nil
				},
			}, nil, nil)

			got, err := svc.ListPlannedSessionsInWorldDateRange(context.Background(), "camp-1", "cal-1",
				WorldDate{1000, 1, 1}, WorldDate{1002, 12, 30}, 3)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				var ae *apperror.AppError
				if !errors.As(err, &ae) {
					t.Errorf("error %T is not an apperror", err)
				}
				return
			}
			if err != nil || len(got) != 1 || got[0].Name != "Night" {
				t.Fatalf("got %+v, %v", got, err)
			}
			if gotCamp != "camp-1" || gotCal != "cal-1" || gotFrom != (WorldDate{1000, 1, 1}) || gotTo != (WorldDate{1002, 12, 30}) || gotLimit != 3 {
				t.Errorf("repo called with %q %+v %+v limit %d", gotCamp, gotFrom, gotTo, gotLimit)
			}
		})
	}
}

func (m *mockSessionRepo) ListCampaignIDsUsingGameNights(ctx context.Context) ([]string, error) {
	if m.listCampaignIDsUsingGameNightsFn != nil {
		return m.listCampaignIDsUsingGameNightsFn(ctx)
	}
	return nil, nil
}

func (m *mockSessionRepo) FindUnreadNotification(context.Context, string, string, string) (*Notification, error) {
	return nil, nil
}

func (m *mockSessionRepo) RewriteUnreadNotification(context.Context, string, *string, *string, time.Time) (bool, error) {
	return false, nil
}
