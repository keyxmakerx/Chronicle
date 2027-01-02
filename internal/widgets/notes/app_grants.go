package notes

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// An app grant is a player's permission for an app outside Chronicle (the
// Foundry notebook) to use that player's notes in one campaign. It never
// widens what the player can do: every request still runs as the player at
// their live campaign role, so leaving the campaign ends it.

// appGrantTokenPrefix marks a notes grant token so it is recognisable in a
// leak report and never mistaken for a sync API key.
const appGrantTokenPrefix = "cnt_"

// appGrantIdleLimit ends a grant nobody has used for this long. A notebook
// in regular use never reaches it.
const appGrantIdleLimit = 90 * 24 * time.Hour

// appGrantTouchEvery limits last_used_at writes to one per grant per window,
// so reading notes doesn't write a row on every request.
const appGrantTouchEvery = 5 * time.Minute

// maxAppGrantsPerUser caps live grants per player per campaign. Each Allow
// makes one; a player who allows from many browsers keeps the newest.
const maxAppGrantsPerUser = 10

// AppGrant is one player's grant, as shown back to them. The token is never
// part of it.
type AppGrant struct {
	ID         string `json:"id"`
	CampaignID string `json:"campaignId"`
	UserID     string `json:"userId"`
	Origin     string `json:"origin"`
	// MayBuild lets the app make and change what its holder could on the
	// site's builders. It is asked for on its own and never added to a grant
	// already made.
	MayBuild   bool       `json:"mayBuild"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	RevokedAt  *time.Time `json:"-"`
}

// usable reports whether the grant may still authenticate at now.
func (g *AppGrant) usable(now time.Time) bool {
	if g.RevokedAt != nil {
		return false
	}
	last := g.CreatedAt
	if g.LastUsedAt != nil && g.LastUsedAt.After(last) {
		last = *g.LastUsedAt
	}
	return now.Sub(last) < appGrantIdleLimit
}

// AppGrantRepository is the data access for notes_app_grants.
type AppGrantRepository interface {
	Create(ctx context.Context, g *AppGrant, tokenHash string) error
	FindByTokenHash(ctx context.Context, tokenHash string) (*AppGrant, error)
	ListLive(ctx context.Context, campaignID, userID string) ([]AppGrant, error)
	// ListLiveForUser is ListLive across every campaign.
	ListLiveForUser(ctx context.Context, userID string) ([]AppGrant, error)
	Revoke(ctx context.Context, id string, at time.Time) error
	Touch(ctx context.Context, id string, at time.Time) error
	RevokeAllForUser(ctx context.Context, userID string, at time.Time) error
	// DeleteDead deletes every grant that can never authenticate again:
	// revoked, or unused since idleBefore.
	DeleteDead(ctx context.Context, idleBefore time.Time) (int64, error)
}

// AppGrantService issues, checks and revokes app grants.
type AppGrantService interface {
	// Issue makes a grant for userID in campaignID and returns the token,
	// which is not stored and cannot be recovered. origin must already have
	// been checked against the allowed origins by the caller. With mayBuild
	// the new grant takes the place of the holder's plain ones at that
	// origin, which are revoked.
	Issue(ctx context.Context, campaignID, userID, origin string, mayBuild bool) (token string, g *AppGrant, err error)

	// Authenticate returns the live grant for token, or an Unauthorized error.
	Authenticate(ctx context.Context, token string) (*AppGrant, error)

	// List returns the player's live grants in the campaign, newest first.
	List(ctx context.Context, campaignID, userID string) ([]AppGrant, error)

	// Revoke ends one of the player's own grants. Someone else's grant, or
	// one in another campaign, is NotFound.
	Revoke(ctx context.Context, campaignID, userID, grantID string) error

	// ListForUser returns the user's live grants in every campaign, newest
	// first, for their account page.
	ListForUser(ctx context.Context, userID string) ([]AppGrant, error)

	// RevokeForUser ends one of the user's own grants in whichever campaign
	// it is. Someone else's grant is NotFound.
	RevokeForUser(ctx context.Context, userID, grantID string) error

	// RevokeAllForUser ends every grant the user holds, in every campaign.
	// Runs when all the user's sessions are destroyed (password reset or
	// change, force sign-out), so a grant never outlives them.
	RevokeAllForUser(ctx context.Context, userID string) error

	// RevokeAllInCampaign ends every grant the user holds in one campaign.
	// Runs when the user is removed from it, so being invited back does not
	// bring an old grant back to life.
	RevokeAllInCampaign(ctx context.Context, campaignID, userID string) error

	// PruneDead deletes the grants that can never authenticate again, so a
	// revoked or expired token's row doesn't stay in the table forever.
	PruneDead(ctx context.Context) (int64, error)

	// SetConnectionRevoker wires the live-socket drop that makes a revoke
	// take effect on an open notes frame at once.
	SetConnectionRevoker(r AppConnectionRevoker)
}

// AppConnectionRevoker closes the live sockets a grant opened. Implemented by
// the WebSocket hub, wired in app/routes.go.
type AppConnectionRevoker interface {
	// RevokeNotesAppClients closes the player's notes grant sockets in the
	// campaign.
	RevokeNotesAppClients(campaignID, userID string)
	// RevokeNotesAppClientsEverywhere closes the user's notes grant sockets
	// in every campaign.
	RevokeNotesAppClientsEverywhere(userID string)
}

type appGrantService struct {
	repo AppGrantRepository
	now  func() time.Time
	// conns is nil until wired; a revoke then still stops every new request
	// and socket, and only an already-open socket waits for its next drop.
	conns AppConnectionRevoker
}

func (s *appGrantService) SetConnectionRevoker(r AppConnectionRevoker) {
	s.conns = r
}

// NewAppGrantService creates the app grant service.
func NewAppGrantService(repo AppGrantRepository) AppGrantService {
	return &appGrantService{repo: repo, now: time.Now}
}

// hashAppGrantToken is the stored form of a token. The token carries 256
// random bits, so a plain SHA-256 is enough; a slow hash would only slow
// down every notes request.
func hashAppGrantToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newAppGrantToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating notes grant token: %w", err)
	}
	return appGrantTokenPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *appGrantService) Issue(ctx context.Context, campaignID, userID, origin string, mayBuild bool) (string, *AppGrant, error) {
	if campaignID == "" || userID == "" || origin == "" {
		return "", nil, apperror.NewBadRequest("campaign, user and origin are required")
	}
	token, err := newAppGrantToken()
	if err != nil {
		return "", nil, apperror.NewInternal(err)
	}
	now := s.now().UTC().Truncate(time.Second)
	g := &AppGrant{
		ID:         generateID(),
		CampaignID: campaignID,
		UserID:     userID,
		Origin:     origin,
		MayBuild:   mayBuild,
		CreatedAt:  now,
	}
	if err := s.repo.Create(ctx, g, hashAppGrantToken(token)); err != nil {
		return "", nil, apperror.NewInternal(err)
	}

	// A building grant replaces the plain ones it was asked from, and only
	// the newest few are kept, so a grant left in a forgotten browser doesn't
	// stay valid forever.
	live, err := s.repo.ListLive(ctx, campaignID, userID)
	if err != nil {
		// The new grant stands; the next Allow clears what was missed.
		slog.Warn("listing notes app grants to replace failed", slog.Any("error", err))
	}
	revoked := false
	kept := 0
	for _, old := range live {
		if old.ID == g.ID {
			kept++
			continue
		}
		replaced := mayBuild && !old.MayBuild && old.Origin == origin
		if !replaced && kept < maxAppGrantsPerUser {
			kept++
			continue
		}
		if err := s.repo.Revoke(ctx, old.ID, now); err != nil {
			slog.Warn("revoking a replaced notes app grant failed", slog.Any("error", err))
			continue
		}
		revoked = true
	}
	// Sockets aren't tied to one grant, so all the player's frames drop;
	// those still holding a live grant reconnect on their own.
	if revoked && s.conns != nil {
		s.conns.RevokeNotesAppClients(campaignID, userID)
	}
	return token, g, nil
}

func (s *appGrantService) Authenticate(ctx context.Context, token string) (*AppGrant, error) {
	if !strings.HasPrefix(token, appGrantTokenPrefix) {
		return nil, apperror.NewUnauthorized("notes access not allowed")
	}
	g, err := s.repo.FindByTokenHash(ctx, hashAppGrantToken(token))
	if err != nil {
		var appErr *apperror.AppError
		if errors.As(err, &appErr) && appErr.Code == 404 {
			return nil, apperror.NewUnauthorized("notes access not allowed")
		}
		return nil, apperror.NewInternal(err)
	}
	now := s.now().UTC()
	if !g.usable(now) {
		return nil, apperror.NewUnauthorized("notes access not allowed")
	}
	if g.LastUsedAt == nil || now.Sub(*g.LastUsedAt) >= appGrantTouchEvery {
		// Best effort: a failed touch must not fail the request.
		_ = s.repo.Touch(ctx, g.ID, now.Truncate(time.Second))
	}
	return g, nil
}

func (s *appGrantService) List(ctx context.Context, campaignID, userID string) ([]AppGrant, error) {
	all, err := s.repo.ListLive(ctx, campaignID, userID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	now := s.now().UTC()
	out := make([]AppGrant, 0, len(all))
	for _, g := range all {
		if g.usable(now) {
			out = append(out, g)
		}
	}
	return out, nil
}

func (s *appGrantService) Revoke(ctx context.Context, campaignID, userID, grantID string) error {
	live, err := s.repo.ListLive(ctx, campaignID, userID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	for _, g := range live {
		if g.ID == grantID {
			if err := s.repo.Revoke(ctx, g.ID, s.now().UTC().Truncate(time.Second)); err != nil {
				return apperror.NewInternal(err)
			}
			if s.conns != nil {
				s.conns.RevokeNotesAppClients(campaignID, userID)
			}
			return nil
		}
	}
	return apperror.NewNotFound("connection not found")
}

func (s *appGrantService) ListForUser(ctx context.Context, userID string) ([]AppGrant, error) {
	all, err := s.repo.ListLiveForUser(ctx, userID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	now := s.now().UTC()
	out := make([]AppGrant, 0, len(all))
	for _, g := range all {
		if g.usable(now) {
			out = append(out, g)
		}
	}
	return out, nil
}

func (s *appGrantService) RevokeForUser(ctx context.Context, userID, grantID string) error {
	live, err := s.repo.ListLiveForUser(ctx, userID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	for _, g := range live {
		if g.ID != grantID {
			continue
		}
		if err := s.repo.Revoke(ctx, g.ID, s.now().UTC().Truncate(time.Second)); err != nil {
			return apperror.NewInternal(err)
		}
		if s.conns != nil {
			s.conns.RevokeNotesAppClients(g.CampaignID, userID)
		}
		return nil
	}
	return apperror.NewNotFound("connection not found")
}

func (s *appGrantService) RevokeAllInCampaign(ctx context.Context, campaignID, userID string) error {
	if campaignID == "" || userID == "" {
		return nil
	}
	live, err := s.repo.ListLive(ctx, campaignID, userID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	at := s.now().UTC().Truncate(time.Second)
	for _, g := range live {
		if err := s.repo.Revoke(ctx, g.ID, at); err != nil {
			return apperror.NewInternal(err)
		}
	}
	if len(live) > 0 && s.conns != nil {
		s.conns.RevokeNotesAppClients(campaignID, userID)
	}
	return nil
}

func (s *appGrantService) PruneDead(ctx context.Context) (int64, error) {
	return s.repo.DeleteDead(ctx, s.now().UTC().Add(-appGrantIdleLimit))
}

// appGrantPruneEvery is how often StartAppGrantPruner clears dead grants.
const appGrantPruneEvery = 24 * time.Hour

// StartAppGrantPruner deletes dead grants now and then once a day until ctx
// ends.
func StartAppGrantPruner(ctx context.Context, svc AppGrantService) {
	prune := func() {
		if n, err := svc.PruneDead(ctx); err != nil {
			slog.Error("pruning notes app grants failed", slog.Any("error", err))
		} else if n > 0 {
			slog.Info("pruned notes app grants", slog.Int64("deleted", n))
		}
	}
	prune()
	t := time.NewTicker(appGrantPruneEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			prune()
		}
	}
}

func (s *appGrantService) RevokeAllForUser(ctx context.Context, userID string) error {
	if userID == "" {
		return nil
	}
	if err := s.repo.RevokeAllForUser(ctx, userID, s.now().UTC().Truncate(time.Second)); err != nil {
		return apperror.NewInternal(err)
	}
	if s.conns != nil {
		s.conns.RevokeNotesAppClientsEverywhere(userID)
	}
	return nil
}

// --- repository ---

type appGrantRepository struct {
	db *sql.DB
}

// NewAppGrantRepository creates the MariaDB-backed app grant repository.
func NewAppGrantRepository(db *sql.DB) AppGrantRepository {
	return &appGrantRepository{db: db}
}

const appGrantColumns = `id, campaign_id, user_id, origin, may_build, created_at, last_used_at, revoked_at`

// appGrantColumnsG is appGrantColumns qualified for a query joining users.
const appGrantColumnsG = `g.id, g.campaign_id, g.user_id, g.origin, g.may_build, g.created_at, g.last_used_at, g.revoked_at`

func scanAppGrant(row interface{ Scan(...any) error }) (*AppGrant, error) {
	var g AppGrant
	var lastUsed, revoked sql.NullTime
	if err := row.Scan(&g.ID, &g.CampaignID, &g.UserID, &g.Origin, &g.MayBuild, &g.CreatedAt, &lastUsed, &revoked); err != nil {
		return nil, err
	}
	if lastUsed.Valid {
		t := lastUsed.Time
		g.LastUsedAt = &t
	}
	if revoked.Valid {
		t := revoked.Time
		g.RevokedAt = &t
	}
	return &g, nil
}

func (r *appGrantRepository) Create(ctx context.Context, g *AppGrant, tokenHash string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO notes_app_grants (id, campaign_id, user_id, token_hash, origin, may_build, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		g.ID, g.CampaignID, g.UserID, tokenHash, g.Origin, g.MayBuild, g.CreatedAt)
	if err != nil {
		return fmt.Errorf("creating notes app grant: %w", err)
	}
	return nil
}

func (r *appGrantRepository) FindByTokenHash(ctx context.Context, tokenHash string) (*AppGrant, error) {
	// A disabled account's grants stop at once, as its sessions do.
	g, err := scanAppGrant(r.db.QueryRowContext(ctx,
		`SELECT `+appGrantColumnsG+` FROM notes_app_grants g
		 JOIN users u ON u.id = g.user_id
		 WHERE g.token_hash = ? AND u.is_disabled = FALSE`, tokenHash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperror.NewNotFound("grant not found")
	}
	if err != nil {
		return nil, fmt.Errorf("finding notes app grant: %w", err)
	}
	return g, nil
}

func (r *appGrantRepository) ListLive(ctx context.Context, campaignID, userID string) ([]AppGrant, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+appGrantColumns+` FROM notes_app_grants
		 WHERE campaign_id = ? AND user_id = ? AND revoked_at IS NULL
		 ORDER BY created_at DESC, id DESC`, campaignID, userID)
	if err != nil {
		return nil, fmt.Errorf("listing notes app grants: %w", err)
	}
	defer rows.Close()
	var out []AppGrant
	for rows.Next() {
		g, err := scanAppGrant(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning notes app grant: %w", err)
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

func (r *appGrantRepository) ListLiveForUser(ctx context.Context, userID string) ([]AppGrant, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+appGrantColumns+` FROM notes_app_grants
		 WHERE user_id = ? AND revoked_at IS NULL
		 ORDER BY created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing notes app grants: %w", err)
	}
	defer rows.Close()
	var out []AppGrant
	for rows.Next() {
		g, err := scanAppGrant(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning notes app grant: %w", err)
		}
		out = append(out, *g)
	}
	return out, rows.Err()
}

func (r *appGrantRepository) Revoke(ctx context.Context, id string, at time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE notes_app_grants SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, at, id)
	if err != nil {
		return fmt.Errorf("revoking notes app grant: %w", err)
	}
	return nil
}

func (r *appGrantRepository) Touch(ctx context.Context, id string, at time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE notes_app_grants SET last_used_at = ? WHERE id = ?`, at, id)
	if err != nil {
		return fmt.Errorf("touching notes app grant: %w", err)
	}
	return nil
}

func (r *appGrantRepository) DeleteDead(ctx context.Context, idleBefore time.Time) (int64, error) {
	res, err := r.db.ExecContext(ctx,
		`DELETE FROM notes_app_grants
		  WHERE revoked_at IS NOT NULL
		     OR GREATEST(created_at, COALESCE(last_used_at, created_at)) < ?`, idleBefore)
	if err != nil {
		return 0, fmt.Errorf("deleting dead notes app grants: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (r *appGrantRepository) RevokeAllForUser(ctx context.Context, userID string, at time.Time) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE notes_app_grants SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, at, userID)
	if err != nil {
		return fmt.Errorf("revoking notes app grants for user: %w", err)
	}
	return nil
}
