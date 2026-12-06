package connector

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
)

// keyPrefix starts every connection key, so a key pasted in the wrong place
// is recognisable and never mistaken for a sync API key (chron_).
const keyPrefix = "chai_"

// keyBytes is the key's randomness: 256 bits, so the key can be kept as a
// plain SHA-256 (no slow hash needed) and can't be guessed.
const keyBytes = 32

// keyLen is the length of a whole key: the prefix and the random part in
// unpadded base64url.
var keyLen = len(keyPrefix) + base64.RawURLEncoding.EncodedLen(keyBytes)

// Why a request was refused. The endpoint turns each into a plain message
// for the owner, who reads it in their AI app.
var (
	// ErrBadKey: no key, a malformed one, or one that opens no campaign at
	// this address. One error for all, so a refusal never says which.
	ErrBadKey = errors.New("this key doesn't open this campaign")
	// ErrKeyEnded: the key was disconnected or ran out.
	ErrKeyEnded = errors.New("this key was disconnected or has run out")
	// ErrOwnerGone: whoever made the key no longer owns the campaign.
	ErrOwnerGone = errors.New("whoever made this key no longer owns the campaign")
	// ErrKeyPaused: the owner paused the key; resuming it brings it back.
	ErrKeyPaused = errors.New("this key is paused")
	// ErrNotOwner: Check found the user is not the campaign's owner.
	ErrNotOwner = errors.New("not the campaign's owner")
	// ErrNotMember: CheckMember found the user is not in the campaign.
	ErrNotMember = errors.New("not in the campaign")
	// ErrPlayerGone: the player who made the key has left the campaign.
	ErrPlayerGone = errors.New("whoever made this key is no longer in the campaign")
	// ErrGuest: CheckMember found a guest, who joined with only a name and
	// has no account of their own. Players' AI is for players with an
	// account, so a guest can neither make a key nor use one.
	ErrGuest = errors.New("guests can't use an AI here")
)

// Owners checks that a key's maker still has their place in its campaign,
// on every request: the owner for an owner's key, a member for a player's.
type Owners interface {
	// Check returns the campaign's name when userID is its owner and the
	// campaign is not deleted or in the Trash; otherwise an error
	// (ErrNotOwner when they simply aren't the owner).
	Check(ctx context.Context, campaignID, userID string) (campaignName string, err error)
	// CheckMember is Check for anyone in the campaign, the owner included
	// (ErrNotMember when they aren't in it, ErrGuest for a guest).
	CheckMember(ctx context.Context, campaignID, userID string) (campaignName string, err error)
}

// Service makes, checks and revokes connection keys and keeps the call log.
type Service struct {
	repo       Repository
	owners     Owners
	now        func() time.Time
	limits     *limiter // every request
	callLimits *limiter // tool calls
	calls      atomic.Int64
	check      ChangesCheck
	notes      ChangesNotes
	// watchRepo and watch are the switches and warnings (watch.go);
	// watchRepo is nil until SetWatch.
	watchRepo WatchRepository
	watch     *watcher
	// undoStore keeps what applied requests changed (undo.go); nil until SetUndo.
	undoStore UndoStore
}

// ChangesCheck looks at what the connection's AI asks for against the
// campaign, as its maker could apply it, and returns the problems it can fix
// itself; nil means none. An error only skips the check, since the review
// checks everything again. did is the line for "What it did" when a refusal
// can name the page, and "" otherwise.
type ChangesCheck func(ctx context.Context, c *Connection, changes string) (problems []string, did string, err error)

// ChangesNotes looks at a request that was kept and returns what the AI
// should hear about it anyway: advice, never a reason to refuse, so the
// owner still gets the request. It reads the campaign as the key's AI may.
type ChangesNotes func(ctx context.Context, c *Connection, changes string) []string

// SetNotes adds the advice given with the answer to a kept request. Optional.
func (s *Service) SetNotes(f ChangesNotes) { s.notes = f }

// SetCheck adds a check that runs when an AI asks for changes. Optional.
func (s *Service) SetCheck(f ChangesCheck) { s.check = f }

// NewService creates the connector service.
func NewService(repo Repository, owners Owners) *Service {
	return &Service{repo: repo, owners: owners, now: time.Now, limits: newLimiter(requestsBurst, requestsRefill, 0), callLimits: newLimiter(callsBurst, callRefill, callsPerDay), watch: newWatcher(time.Now())}
}

// hashKey is the stored form of a key.
func hashKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newKey() (string, error) {
	b := make([]byte, keyBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return keyPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// Connect makes a new key for userID in the campaign and revokes their
// earlier one, so each person has one connection at a time. The key is
// returned once and never kept. Only Safe and Permitted can be chosen:
// lookups read the same in Permitted and Everything, so a third choice would
// mean nothing. canAsk is the Change setting.
//
// The owner makes an owner's key. Anyone else in the campaign makes a
// player's key, which always reads as them in Safe mode, and only while the
// site admin and the owner let players use AI.
func (s *Service) Connect(ctx context.Context, campaignID, userID string, privacy aiexport.PrivacyMode, canAsk bool) (string, *Connection, error) {
	if privacy != aiexport.PrivacyModeSafe && privacy != aiexport.PrivacyModePermitted {
		return "", nil, apperror.NewBadRequest("pick what your AI may see")
	}
	forPlayer := false
	if _, err := s.owners.Check(ctx, campaignID, userID); err != nil {
		if _, err := s.owners.CheckMember(ctx, campaignID, userID); err != nil {
			if errors.Is(err, ErrGuest) {
				return "", nil, apperror.NewForbidden("guests can't use an AI here; ask the campaign's owner for an account")
			}
			return "", nil, apperror.NewForbidden("only people in this campaign can connect an AI to it")
		}
		if err := s.checkPlayerSwitches(ctx, campaignID); err != nil {
			return "", nil, apperror.NewForbidden(err.Error())
		}
		forPlayer, privacy = true, aiexport.PrivacyModeSafe
	}
	raw, err := newKey()
	if err != nil {
		return "", nil, apperror.NewInternal(fmt.Errorf("ai connector: making key: %w", err))
	}
	now := s.now().UTC().Truncate(time.Second)
	c := &Connection{
		CampaignID: campaignID,
		UserID:     userID,
		KeyHash:    hashKey(raw),
		KeyHint:    raw[len(raw)-4:],
		Privacy:    privacy,
		CanAsk:     canAsk,
		CreatedAt:  now,
		ExpiresAt:  now.Add(KeyLifetime),
		ForPlayer:  forPlayer,
	}
	id, err := s.repo.Replace(ctx, c)
	if err != nil {
		return "", nil, err
	}
	c.ID = id
	return raw, c, nil
}

// Current is userID's connection in the campaign, or nil when there is none
// (an expired one is still returned, so the page can say it ran out).
func (s *Service) Current(ctx context.Context, campaignID, userID string) (*Connection, error) {
	return s.repo.Current(ctx, campaignID, userID)
}

// Disconnect revokes userID's connection; the key stops working at once.
func (s *Service) Disconnect(ctx context.Context, campaignID, userID string) error {
	return s.repo.RevokeMadeBy(ctx, campaignID, userID, s.now().UTC().Truncate(time.Second))
}

// EndCampaignKeys revokes every key of the campaign, everyone's. It runs
// when the campaign goes to the Trash.
func (s *Service) EndCampaignKeys(ctx context.Context, campaignID string) error {
	return s.repo.RevokeAll(ctx, campaignID, s.now().UTC().Truncate(time.Second))
}

// EndKeysMadeBy revokes the keys userID made in the campaign. It runs when
// the person's access there drops, an ownership handover included, so a key
// can't come back to life if ownership returns to them.
func (s *Service) EndKeysMadeBy(ctx context.Context, campaignID, userID string) error {
	return s.repo.RevokeMadeBy(ctx, campaignID, userID, s.now().UTC().Truncate(time.Second))
}

// EndAllKeysMadeBy revokes every key userID made, in every campaign. It runs
// whenever all their sign-ins are ended (a password reset or change, a forced
// sign-out): a key made by whoever held the account must end with them.
func (s *Service) EndAllKeysMadeBy(ctx context.Context, userID string) error {
	return s.repo.RevokeAllMadeBy(ctx, userID, s.now().UTC().Truncate(time.Second))
}

// EndGuestKeys revokes every key a guest made. Guests can't make a key, but
// one made before that rule held would otherwise come back to life if the
// guest later takes an account. It is safe to run at every start.
func (s *Service) EndGuestKeys(ctx context.Context) (int64, error) {
	return s.repo.RevokeGuestKeys(ctx, s.now().UTC().Truncate(time.Second))
}

// Authenticate checks a key against the campaign in the address. It returns
// the connection and the campaign's name, or ErrBadKey, ErrKeyEnded,
// ErrOwnerGone, ErrPlayerGone, ErrGuest, ErrKeyPaused, ErrAIOff or ErrCutOff. It reads the connection
// and the switches on every call, so a pause, a switch or a change of what
// the key may do applies from the next call.
func (s *Service) Authenticate(ctx context.Context, campaignID, raw string) (*Connection, string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) != keyLen || !strings.HasPrefix(raw, keyPrefix) || campaignID == "" {
		return nil, "", ErrBadKey
	}
	hash := hashKey(raw)
	c, err := s.repo.FindByHash(ctx, hash)
	if err != nil {
		return nil, "", err
	}
	if c == nil || subtle.ConstantTimeCompare([]byte(c.KeyHash), []byte(hash)) != 1 || c.CampaignID != campaignID {
		return nil, "", ErrBadKey
	}
	name, err := s.admit(ctx, c)
	if err != nil {
		return nil, "", err
	}
	return c, name, nil
}

// StillLive is the connection as it is now, if it would still be let in:
// not disconnected, run out, paused or stopped, and its maker still in the
// campaign. A drop link checks it when its picture arrives, since the link
// carries no key.
func (s *Service) StillLive(ctx context.Context, c Connection) (*Connection, bool) {
	fresh, err := s.repo.FindByHash(ctx, c.KeyHash)
	if err != nil || fresh == nil || fresh.ID != c.ID || fresh.CampaignID != c.CampaignID {
		return nil, false
	}
	if _, err := s.admit(ctx, fresh); err != nil {
		return nil, false
	}
	return fresh, true
}

// admit runs the checks a found key must pass, returning the campaign's name.
func (s *Service) admit(ctx context.Context, c *Connection) (string, error) {
	if !c.Live(s.now()) {
		return "", ErrKeyEnded
	}
	check, gone := s.owners.Check, ErrOwnerGone
	if c.ForPlayer {
		check, gone = s.owners.CheckMember, ErrPlayerGone
	}
	name, err := check(ctx, c.CampaignID, c.UserID)
	if err != nil {
		if errors.Is(err, ErrGuest) {
			return "", ErrGuest
		}
		if !errors.Is(err, ErrNotOwner) && !errors.Is(err, ErrNotMember) {
			slog.Warn("ai connector: maker check failed", slog.Int64("connection", c.ID), slog.Any("error", err))
		}
		return "", gone
	}
	if c.PausedAt != nil {
		return "", ErrKeyPaused
	}
	if err := s.checkSwitches(ctx, c.CampaignID); err != nil {
		return "", err
	}
	if c.ForPlayer {
		if err := s.checkPlayerSwitches(ctx, c.CampaignID); err != nil {
			return "", err
		}
	}
	return name, nil
}

// Pause stops the campaign's connection id at once, keeping its key and what
// it asked for; Resume brings it back. The owner's own key is paused by its
// holder, so anyone above them (the owner is the only one in the campaign)
// can lift it too.
func (s *Service) Pause(ctx context.Context, campaignID, userID string, id int64) error {
	c, err := s.ownCurrent(ctx, campaignID, userID, id)
	if err != nil {
		return err
	}
	return s.pauseKey(ctx, c, userID, pauseLevelOf(c, userID))
}

// Resume lets a paused connection work again, unless a site admin paused it.
func (s *Service) Resume(ctx context.Context, campaignID, userID string, id int64) error {
	c, err := s.ownCurrent(ctx, campaignID, userID, id)
	if err != nil {
		return err
	}
	return s.resumeKey(ctx, c, PauseOwner)
}

// pauseLevelOf is the standing of userID, a campaign member who is not a site
// admin, when pausing c: their own key, or the owner pausing someone else's.
func pauseLevelOf(c *Connection, userID string) PauseLevel {
	if c.UserID == userID {
		return PauseSelf
	}
	return PauseOwner
}

// pauseKey records a pause by userID at level. A pause that is already in
// force at the same or a higher level is left as it is, so pausing again can
// never lower who may lift it.
func (s *Service) pauseKey(ctx context.Context, c *Connection, userID string, level PauseLevel) error {
	if c.PausedAt != nil && c.PausedLevel.rank() >= level.rank() && c.PausedLevel != "" {
		return nil
	}
	at := s.now().UTC().Truncate(time.Second)
	return s.repo.SetPaused(ctx, c.CampaignID, c.ID, &Pause{At: at, By: userID, Level: level})
}

// resumeKey lifts c's pause for someone standing at by, or says who can.
func (s *Service) resumeKey(ctx context.Context, c *Connection, by PauseLevel) error {
	if !c.ResumableBy(by) {
		return apperror.NewForbidden("a site admin paused this key, so only a site admin can resume it")
	}
	return s.repo.SetPaused(ctx, c.CampaignID, c.ID, nil)
}

// ChangeAccess changes what the connection id may see and whether it may
// ask, on the same key, from its next call. It returns the connection as it
// was, so the change can be logged from and to.
func (s *Service) ChangeAccess(ctx context.Context, campaignID, userID string, id int64, privacy aiexport.PrivacyMode, canAsk bool) (*Connection, error) {
	if privacy != aiexport.PrivacyModeSafe && privacy != aiexport.PrivacyModePermitted {
		return nil, apperror.NewBadRequest("pick what your AI may see")
	}
	c, err := s.ownCurrent(ctx, campaignID, userID, id)
	if err != nil {
		return nil, err
	}
	if c.ForPlayer {
		privacy = aiexport.PrivacyModeSafe
	}
	if err := s.repo.SetAccess(ctx, campaignID, id, privacy, canAsk); err != nil {
		return nil, err
	}
	return c, nil
}

// ownCurrent is userID's live connection id in the campaign. The page names
// the key it shows, so a change never lands on a newer key made elsewhere
// since. A player's key is theirs to change while they are in the campaign.
func (s *Service) ownCurrent(ctx context.Context, campaignID, userID string, id int64) (*Connection, error) {
	if _, err := s.owners.CheckMember(ctx, campaignID, userID); err != nil {
		return nil, apperror.NewForbidden("only people in this campaign can change their AI connection")
	}
	c, err := s.repo.Current(ctx, campaignID, userID)
	if err != nil {
		return nil, err
	}
	if c == nil || c.ID != id {
		return nil, apperror.NewNotFound("that key isn't this campaign's key any more; reload the page")
	}
	if !c.Live(s.now()) {
		return nil, apperror.NewBadRequest("that key was disconnected or has run out")
	}
	if !c.ForPlayer {
		if _, err := s.owners.Check(ctx, campaignID, userID); err != nil {
			return nil, apperror.NewForbidden("only the campaign's owner can change its AI connection")
		}
	}
	return c, nil
}

// Allow spends one of the connection's requests, or says how long to wait.
func (s *Service) Allow(connID int64) (bool, time.Duration) {
	return s.limits.allow(strconv.FormatInt(connID, 10), s.now())
}

// AllowCall spends one of the person's tool calls, or says how long to wait
// for the next. The budget is counted per person and campaign, not per key,
// so making a new key never hands back a spent day.
func (s *Service) AllowCall(c *Connection) (bool, time.Duration) {
	return s.callLimits.allow(c.CampaignID+"\x00"+c.UserID, s.now())
}

// Seen stamps the connection as used, with the name the AI app gave itself
// when it connected ("" keeps the stored one).
func (s *Service) Seen(ctx context.Context, c *Connection, clientName string) {
	if err := s.repo.MarkUsed(ctx, c.ID, s.now(), cleanClientName(clientName)); err != nil {
		slog.Warn("ai connector: marking used", slog.Int64("connection", c.ID), slog.Any("error", err))
	}
}

// Record logs one tool call for "What it did". A failure is logged, never
// returned: the AI's answer doesn't wait on the log.
func (s *Service) Record(ctx context.Context, c *Connection, tool, summary, note string, ok bool) {
	call := &Call{
		ConnectionID: c.ID, CampaignID: c.CampaignID, At: s.now().UTC(),
		Tool: oneLine(tool, 40), Summary: oneLine(summary, summaryMax), Note: oneLine(note, noteMax), OK: ok,
	}
	if err := s.repo.AddCall(ctx, call); err != nil {
		slog.Warn("ai connector: logging call", slog.Int64("connection", c.ID), slog.Any("error", err))
		return
	}
	if s.calls.Add(1)%50 == 0 {
		if err := s.repo.PruneCalls(ctx, c.CampaignID, c.UserID, CallsKept); err != nil {
			slog.Warn("ai connector: pruning calls", slog.Any("error", err))
		}
	}
}

// Activity is every call userID's keys made in the campaign that is kept,
// newest first, for the page's sittings.
func (s *Service) Activity(ctx context.Context, campaignID, userID string) ([]Call, error) {
	return s.repo.RecentCalls(ctx, campaignID, userID, CallsKept)
}

// ErrCannotAsk: the connection's Change setting is Only look.
var ErrCannotAsk = errors.New("this connection may only look things up")

// Ask queues what an AI asked for, for the key's maker to review. Nothing in
// it is applied here or anywhere else until they press Apply on the review
// screen. A request the review couldn't use is refused now, with the reason,
// so the AI can fix it instead of leaving them a broken one.
func (s *Service) Ask(ctx context.Context, c *Connection, summary, changes string) (*Request, error) {
	if !c.CanAsk {
		return nil, ErrCannotAsk
	}
	counts, blocks, err := checkChanges(changes)
	if err != nil {
		return nil, err
	}
	if s.check != nil {
		problems, did, err := s.check(ctx, c, changes)
		if err != nil {
			slog.Warn("ai-connector: changes check failed", slog.String("campaign_id", c.CampaignID), slog.Any("error", err))
		} else if len(problems) > 0 {
			return nil, unusable(problems, did)
		}
	}
	app := c.ClientName
	if app == "" {
		app = "Your AI"
	}
	q := &Request{
		CampaignID: c.CampaignID, ConnectionID: c.ID, AppName: cleanClientName(app),
		Summary: oneLine(summary, summaryMax), Counts: counts, Blocks: blocks, Body: changes,
		Status: RequestWaiting, CreatedAt: s.now().UTC().Truncate(time.Second),
	}
	id, err := s.repo.AddRequest(ctx, q, requestsWaiting)
	if err != nil {
		return nil, err
	}
	q.ID = id
	if s.notes != nil {
		q.Notes = s.notes(ctx, c, changes)
	}
	return q, nil
}

// Waiting is the requests waiting for userID, newest first.
func (s *Service) Waiting(ctx context.Context, campaignID, userID string) ([]Request, error) {
	return s.repo.Requests(ctx, campaignID, userID, RequestWaiting, requestsWaiting)
}

// Decided is userID's answered requests (applied, turned down or withdrawn by the AI) from one
// seven-day window, newest answer first. olderDays is how many days back the
// window starts: 0 is the last seven days, 7 the seven before those. At most
// records.WaitingDecidedMax come back; Chronicle keeps no more than that per
// person (requestsKept), so the cap never hides an answer that exists.
func (s *Service) Decided(ctx context.Context, campaignID, userID string, olderDays int) ([]Request, error) {
	if olderDays < 0 {
		olderDays = 0
	}
	day := 24 * time.Hour
	to := s.now().Add(-time.Duration(olderDays) * day)
	from := to.Add(-records.WaitingWindowDays * day)
	if olderDays == 0 {
		// The newest window is open at the top, so an answer stamped a moment
		// after "now" (clock skew between app servers) still shows.
		to = s.now().Add(time.Minute)
	}
	return s.repo.DecidedRequests(ctx, campaignID, userID, from, to, records.WaitingDecidedMax)
}

// WaitingRequest is one of userID's waiting requests, with its blocks, or an
// error they can read.
func (s *Service) WaitingRequest(ctx context.Context, campaignID, userID string, id int64) (*Request, error) {
	q, err := s.repo.Request(ctx, campaignID, userID, id)
	if err != nil {
		return nil, err
	}
	if q == nil {
		return nil, apperror.NewNotFound("that request isn't here any more")
	}
	if q.Status == RequestWithdrawn {
		return nil, apperror.NewBadRequest("your AI withdrew that request: " + oneLine(q.Outcome, outcomeMax))
	}
	if q.Status != RequestWaiting {
		return nil, apperror.NewBadRequest("you already answered that request")
	}
	return q, nil
}

// Withdraw takes back one of the requests the key's maker's AI sent, while
// it still waits, keeping the AI's reason as its outcome so the owner reads
// why. It reaches only that person's requests (the same scope as
// waiting_for_review), never anyone else's, and never one being applied or
// already answered. Refusals are plain errors the AI can act on; a failure
// on Chronicle's side is an apperror.
func (s *Service) Withdraw(ctx context.Context, c *Connection, id int64, reason string) (*Request, error) {
	if !c.CanAsk {
		return nil, ErrCannotAsk
	}
	reason = oneLine(reason, withdrawReasonMax)
	if reason == "" {
		return nil, errors.New("give a reason: the owner sees it in Chronicle")
	}
	q, err := s.repo.Request(ctx, c.CampaignID, c.UserID, id)
	if err != nil {
		return nil, err
	}
	if q == nil {
		return nil, fmt.Errorf("there is no request %d from your AI", id)
	}
	switch q.Status {
	case RequestWaiting:
	case RequestApplying:
		return nil, errors.New("the owner is applying that request right now, so it can't be withdrawn")
	case RequestWithdrawn:
		return nil, errors.New("that request was already withdrawn")
	default:
		return nil, errors.New("the owner already answered that request, so it can't be withdrawn")
	}
	won, err := s.repo.MoveRequest(ctx, c.CampaignID, c.UserID, id, RequestWaiting, RequestWithdrawn, reason, s.now())
	if err != nil {
		return nil, err
	}
	if !won {
		return nil, errors.New("that request stopped waiting a moment ago; the owner may be answering it")
	}
	s.prune(ctx, c.CampaignID, c.UserID)
	q.Status, q.Outcome = RequestWithdrawn, reason
	return q, nil
}

// ClaimRequest takes a waiting request for an Apply before anything is
// written, so two overlapping Applies (a double click, two tabs) cannot both
// write it. The loser gets a conflict. The status moves in one conditional
// UPDATE; reading first only supplies the blocks and a readable not-found.
func (s *Service) ClaimRequest(ctx context.Context, campaignID, userID string, id int64) (*Request, error) {
	q, err := s.WaitingRequest(ctx, campaignID, userID, id)
	if err != nil {
		return nil, err
	}
	won, err := s.repo.MoveRequest(ctx, campaignID, userID, id, RequestWaiting, RequestApplying, "", s.now())
	if err != nil {
		return nil, err
	}
	if !won {
		return nil, apperror.NewConflict("that request is already being applied or was answered")
	}
	return q, nil
}

// ReleaseRequest puts a claimed request back to waiting when the commit
// failed, so the owner can try again or turn it down. It runs detached from
// the caller's cancellation: a dropped connection is when the release matters.
func (s *Service) ReleaseRequest(ctx context.Context, campaignID, userID string, id int64) error {
	_, err := s.repo.MoveRequest(context.WithoutCancel(ctx), campaignID, userID, id, RequestApplying, RequestWaiting, "", s.now())
	return err
}

// Answered settles a claimed request as applied; outcome says what was.
// It fails when the request was not claimed, which a caller that already
// wrote its changes should log loudly: the request stays claimed, so it
// still cannot be applied a second time.
func (s *Service) Answered(ctx context.Context, campaignID, userID string, id int64, outcome string) error {
	ok, err := s.repo.MoveRequest(context.WithoutCancel(ctx), campaignID, userID, id, RequestApplying, RequestAnswered, oneLine(outcome, outcomeMax), s.now())
	if err != nil {
		return err
	}
	if !ok {
		return apperror.NewConflict("that request was not being applied")
	}
	s.prune(ctx, campaignID, userID)
	return nil
}

// TurnDown answers a request No as a whole, applying nothing. A request an
// Apply already took, or that was answered, is a conflict so the owner is
// never told "turned down" over changes that were applied.
func (s *Service) TurnDown(ctx context.Context, campaignID, userID string, id int64) error {
	ok, err := s.repo.MoveRequest(ctx, campaignID, userID, id, RequestWaiting, RequestTurnedDown, "nothing changed", s.now())
	if err != nil {
		return err
	}
	if !ok {
		return apperror.NewConflict("that request is no longer waiting; it may already have been applied")
	}
	s.prune(ctx, campaignID, userID)
	return nil
}

func (s *Service) prune(ctx context.Context, campaignID, userID string) {
	if err := s.repo.PruneRequests(ctx, campaignID, userID, requestsKept); err != nil {
		slog.Warn("ai connector: pruning requests", slog.Any("error", err))
	}
}

// checkChanges reads a request's blocks as the review screen will, and
// counts what they would do. Lookups and part labels belong to copy and
// paste, so they are refused, as is any block that would not parse.
func checkChanges(changes string) (counts string, blocks int, err error) {
	if strings.TrimSpace(changes) == "" {
		return "", 0, errors.New("changes is empty")
	}
	if len(changes) > changesMax {
		return "", 0, fmt.Errorf("changes is too long (at most %d KB); send it in smaller requests", changesMax/1024)
	}
	var add, change, remove int
	var problems []string
	parsed := importer.Parse(changes)
	if len(parsed) > blocksMax {
		return "", 0, fmt.Errorf("changes has %d blocks; send at most %d in one request", len(parsed), blocksMax)
	}
	for _, p := range parsed {
		n := p.SourceIndex + 1
		kind := strings.ToLower(strings.TrimSpace(p.FrontMatter.Kind))
		switch {
		case p.Status == importer.StatusParseError:
			problems = append(problems, fmt.Sprintf("block %d: %s", n, strings.TrimRight(p.ParseError, ".")))
			continue
		case kind == records.KindLookup:
			problems = append(problems, fmt.Sprintf("block %d is a lookup; use the lookup tools instead", n))
			continue
		case kind == importer.KindPart:
			problems = append(problems, fmt.Sprintf("block %d is a part label; send the whole answer in one request", n))
			continue
		}
		switch strings.ToLower(strings.TrimSpace(p.FrontMatter.Action)) {
		case importer.ActionDelete:
			remove++
		case importer.ActionUpdate:
			change++
		default:
			add++
		}
	}
	if len(problems) > 0 {
		return "", 0, unusable(problems, "")
	}
	blocks = add + change + remove
	if blocks == 0 {
		return "", 0, errors.New("changes has no blocks")
	}
	var parts []string
	for _, x := range []struct {
		n    int
		what string
	}{{add, "to add"}, {change, "to change"}, {remove, "to remove"}} {
		if x.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", x.n, x.what))
		}
	}
	return strings.Join(parts, ", "), blocks, nil
}

// unusable refuses a request with its first few problems, for the AI to fix.
func unusable(problems []string, did string) error {
	if len(problems) > 5 {
		problems = append(problems[:5:5], fmt.Sprintf("and %d more", len(problems)-5))
	}
	return &unusableError{msg: "Chronicle couldn't use it: " + strings.Join(problems, "; "), did: did}
}

// unusableError is a refusal for the AI to fix, so "What it did" can say the
// request was refused rather than asked.
type unusableError struct{ msg, did string }

func (e *unusableError) Error() string { return e.msg }

// cleanClientName keeps the plain characters of an app's name, cut short.
func cleanClientName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == ' ', r == '-', r == '_', r == '.', r == '(', r == ')', r == '/':
			b.WriteRune(r)
		}
		if b.Len() >= clientNameMax {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// oneLine flattens s to one line of at most n bytes, cut on a rune boundary.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	cut := n - len("…")
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// limiter is a per-key bucket of calls that refills at a steady
// pace, with an optional cap per day, kept in memory: a restart forgets it,
// which only ever gives a connection a full bucket, never more.
type limiter struct {
	mu      sync.Mutex
	burst   int
	refill  time.Duration
	daily   int // 0: no day cap
	windows map[string]*window
}

type window struct {
	tokens   float64
	last     time.Time
	dayStart time.Time
	day      int
}

func newLimiter(burst int, refill time.Duration, daily int) *limiter {
	return &limiter{burst: burst, refill: refill, daily: daily, windows: map[string]*window{}}
}

// allow spends one call from the connection's bucket, or says how long
// until the next one is there.
func (l *limiter) allow(id string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.windows) > 10000 {
		for k, w := range l.windows {
			if now.Sub(w.last) > 24*time.Hour {
				delete(l.windows, k)
			}
		}
	}
	w := l.windows[id]
	if w == nil {
		w = &window{tokens: float64(l.burst), last: now, dayStart: now}
		l.windows[id] = w
	}
	if now.After(w.last) {
		w.tokens = math.Min(float64(l.burst), w.tokens+float64(now.Sub(w.last))/float64(l.refill))
		w.last = now
	}
	if now.Sub(w.dayStart) >= 24*time.Hour {
		w.dayStart, w.day = now, 0
	}
	if l.daily > 0 && w.day >= l.daily {
		return false, w.dayStart.Add(24 * time.Hour).Sub(now)
	}
	if w.tokens < 1 {
		return false, time.Duration((1 - w.tokens) * float64(l.refill))
	}
	w.tokens--
	w.day++
	return true, 0
}
