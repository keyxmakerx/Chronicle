package connector

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// Pictures an AI brings: by a web link Chronicle fetches (picture_fetch.go)
// or a one-time drop link the AI app sends a file to. Either way the picture
// becomes a media file of the campaign through the media service's own
// checks (type from the bytes, size caps, quota, re-encoded so nothing
// hidden rides along) and is used only by naming it on a token block, which
// the owner reviews like every other change. Only a key that reads as the
// campaign's owner and may ask for changes can bring one.

// PictureKeeper stores a brought picture as a picture of the campaign, as
// its owner uploading it would, and puts an unused one in the Trash.
// Implemented in internal/app over the media service.
type PictureKeeper interface {
	Keep(ctx context.Context, campaignID, userID, name, mimeType string, data []byte) (mediaID string, err error)
	// Unused reports whether no page or other record uses the picture.
	Unused(ctx context.Context, campaignID, mediaID string) (bool, error)
	Trash(ctx context.Context, campaignID, mediaID string) error
}

// Brought is one picture an AI brought.
type Brought struct {
	MediaID, CampaignID string
	ConnectionID        int64
	Source              string // the site's name, or "drop"
	CreatedAt           time.Time
}

// BroughtSourceDrop is the source of a picture sent to a drop link.
const BroughtSourceDrop = "drop"

// broughtKeep is how long a picture no request has named is tracked.
const broughtKeep = 24 * time.Hour

// BroughtStore is the ai_brought_pictures table.
type BroughtStore interface {
	Add(ctx context.Context, b Brought) error
	// Source is where a brought picture came from; ok is false for a
	// picture no AI brought.
	Source(ctx context.Context, campaignID, mediaID string) (source string, ok bool, err error)
	// Older lists brought pictures made before t, oldest first.
	Older(ctx context.Context, t time.Time, limit int) ([]Brought, error)
	// Named reports whether a request that is waiting or being applied
	// names the picture, and whether any answered request does.
	Named(ctx context.Context, campaignID, mediaID string) (waiting, answered bool, err error)
	Forget(ctx context.Context, mediaID string) error
}

// NewBroughtStore is the SQL BroughtStore.
func NewBroughtStore(db *sql.DB) BroughtStore { return &broughtStore{db: db} }

type broughtStore struct{ db *sql.DB }

func (s *broughtStore) Add(ctx context.Context, b Brought) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ai_brought_pictures (media_id, campaign_id, connection_id, source, created_at) VALUES (?, ?, ?, ?, ?)`,
		b.MediaID, b.CampaignID, b.ConnectionID, b.Source, b.CreatedAt.UTC())
	if err != nil {
		return dbError("keeping a brought picture", err)
	}
	return nil
}

func (s *broughtStore) Source(ctx context.Context, campaignID, mediaID string) (string, bool, error) {
	var src string
	err := s.db.QueryRowContext(ctx, `SELECT source FROM ai_brought_pictures WHERE media_id = ? AND campaign_id = ?`, mediaID, campaignID).Scan(&src)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, dbError("reading a brought picture", err)
	}
	return src, true, nil
}

func (s *broughtStore) Older(ctx context.Context, t time.Time, limit int) ([]Brought, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT media_id, campaign_id, connection_id, source, created_at FROM ai_brought_pictures WHERE created_at < ? ORDER BY created_at LIMIT ?`, t.UTC(), limit)
	if err != nil {
		return nil, dbError("listing brought pictures", err)
	}
	defer rows.Close()
	var out []Brought
	for rows.Next() {
		var b Brought
		if err := rows.Scan(&b.MediaID, &b.CampaignID, &b.ConnectionID, &b.Source, &b.CreatedAt); err != nil {
			return nil, dbError("reading brought pictures", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *broughtStore) Named(ctx context.Context, campaignID, mediaID string) (bool, bool, error) {
	// A media id is 36 characters of hex and dashes, so it needs no escaping
	// inside LIKE.
	var waiting, answered int
	err := s.db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(status IN (?, ?)), 0), COALESCE(SUM(status NOT IN (?, ?)), 0)
		FROM ai_connection_requests WHERE campaign_id = ? AND body LIKE ?`,
		RequestWaiting, RequestApplying, RequestWaiting, RequestApplying, campaignID, "%"+mediaID+"%").Scan(&waiting, &answered)
	if err != nil {
		return false, false, dbError("finding requests that name a picture", err)
	}
	return waiting > 0, answered > 0, nil
}

func (s *broughtStore) Forget(ctx context.Context, mediaID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM ai_brought_pictures WHERE media_id = ?`, mediaID); err != nil {
		return dbError("forgetting a brought picture", err)
	}
	return nil
}

// Bringer brings pictures in for a connection. Nil fields leave bringing
// off on this site.
type Bringer struct {
	Keeper PictureKeeper
	Store  BroughtStore
	fetch  *pictureFetcher
	drops  *dropLinks
	now    func() time.Time
}

// NewBringer wires bringing pictures; the fetch reaches public addresses only.
func NewBringer(k PictureKeeper, s BroughtStore) *Bringer {
	return &Bringer{Keeper: k, Store: s, fetch: newPictureFetcher(publicAddr), drops: newDropLinks(), now: time.Now}
}

// keep stores data as a picture the connection brought from source.
func (b *Bringer) keep(ctx context.Context, c *Connection, name, source string, data []byte) (string, error) {
	typ, ok := pictureType(data)
	if !ok {
		return "", refusal("that is not a JPEG, PNG, WebP or GIF picture")
	}
	if len(data) > BroughtPictureMax {
		return "", refusalf("the picture is over %d MB", BroughtPictureMax>>20)
	}
	id, err := b.Keeper.Keep(ctx, c.CampaignID, c.UserID, name, typ, data)
	if err != nil {
		return "", err
	}
	if err := b.Store.Add(ctx, Brought{MediaID: id, CampaignID: c.CampaignID, ConnectionID: c.ID, Source: source, CreatedAt: b.now()}); err != nil {
		// Untracked, it would never be cleared away; take it out again.
		_ = b.Keeper.Trash(ctx, c.CampaignID, id)
		return "", err
	}
	return id, nil
}

// FromLink fetches a picture by link and keeps it.
func (b *Bringer) FromLink(ctx context.Context, c *Connection, link string) (id, source string, err error) {
	f, err := b.fetch.Fetch(ctx, link)
	if err != nil {
		return "", "", err
	}
	id, err = b.keep(ctx, c, f.Name, f.Host, f.Data)
	return id, f.Host, err
}

// Sweep puts in the Trash the brought pictures a request named and the
// owner did not keep: the request was answered (turned down, withdrawn or
// failed), no waiting request names them, and no page uses them. A picture
// no request named is never trashed on time alone, since the owner may have
// picked it from the library for something a page check can't see; after a
// day it is simply no longer tracked, and stays the campaign's like any
// upload. A picture a page uses is forgotten here too.
func (b *Bringer) Sweep(ctx context.Context) (int, error) {
	list, err := b.Store.Older(ctx, b.now().Add(-5*time.Minute), 200)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range list {
		// Requests first: one applied between the two checks then reads as
		// answered and the page check after it sees the picture in use.
		waiting, answered, err := b.Store.Named(ctx, p.CampaignID, p.MediaID)
		if err != nil || waiting {
			continue
		}
		if !answered {
			if b.now().Sub(p.CreatedAt) >= broughtKeep {
				_ = b.Store.Forget(ctx, p.MediaID)
			}
			continue
		}
		unused, err := b.Keeper.Unused(ctx, p.CampaignID, p.MediaID)
		if err != nil {
			continue
		}
		if !unused {
			_ = b.Store.Forget(ctx, p.MediaID)
			continue
		}
		if err := b.Keeper.Trash(ctx, p.CampaignID, p.MediaID); err != nil {
			// Already gone (the owner trashed or purged it): nothing to clear.
			if apperror.SafeCode(err) == http.StatusNotFound {
				_ = b.Store.Forget(ctx, p.MediaID)
				continue
			}
			slog.Warn("ai connector: trashing a brought picture", slog.String("media_id", p.MediaID), slog.Any("error", err))
			continue
		}
		_ = b.Store.Forget(ctx, p.MediaID)
		n++
	}
	return n, nil
}

// StartSweeper runs Sweep every few minutes until ctx ends.
func (b *Bringer) StartSweeper(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		if n, err := b.Sweep(ctx); err != nil {
			slog.Warn("ai connector: sweeping brought pictures", slog.Any("error", err))
		} else if n > 0 {
			slog.Info("ai connector: put unused brought pictures in the Trash", slog.Int("pictures", n))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// ---- Drop links ----

// dropLife is how long a drop link takes a picture.
const dropLife = 15 * time.Minute

// dropLinksMax caps the links waiting at once, per connection.
const dropLinksMax = 10

type dropLink struct {
	conn    Connection
	expires time.Time
}

// dropLinks are one-time links, held in memory: a link is good for one
// picture, for one connection, for dropLife, and a restart ends them all.
type dropLinks struct {
	mu    sync.Mutex
	links map[string]dropLink
}

func newDropLinks() *dropLinks { return &dropLinks{links: map[string]dropLink{}} }

// make returns a new link's secret part.
func (d *dropLinks) make(c *Connection, now time.Time) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for k, l := range d.links {
		if now.After(l.expires) {
			delete(d.links, k)
		} else if l.conn.ID == c.ID {
			n++
		}
	}
	if n >= dropLinksMax {
		return "", refusalf("%d drop links are already waiting; use one or wait a few minutes", dropLinksMax)
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := base64.RawURLEncoding.EncodeToString(buf)
	d.links[tok] = dropLink{conn: *c, expires: now.Add(dropLife)}
	return tok, nil
}

// take uses up a link, returning its connection, or false when the link is
// unknown, used or past its time.
func (d *dropLinks) take(tok string, now time.Time) (Connection, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	l, ok := d.links[tok]
	if !ok {
		return Connection{}, false
	}
	delete(d.links, tok)
	if now.After(l.expires) {
		return Connection{}, false
	}
	return l.conn, true
}

// waiting reports whether a link is known and in time, without using it up.
func (d *dropLinks) waiting(tok string, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	l, ok := d.links[tok]
	return ok && !now.After(l.expires)
}

// DropWaiting reports whether tok is a drop link that can still take a
// picture, so the route can turn a made-up link away before reading a body.
func (b *Bringer) DropWaiting(tok string) bool { return b.drops.waiting(tok, b.now()) }

// NewDrop makes a drop link's secret for a connection.
func (b *Bringer) NewDrop(c *Connection) (string, error) { return b.drops.make(c, b.now()) }

// Drop keeps a picture sent to a drop link. The link is used up whether or
// not the picture is good, so a link can't be tried over and over.
func (b *Bringer) Drop(ctx context.Context, tok string, live func(Connection) bool, name string, data []byte) (string, error) {
	c, ok := b.drops.take(tok, b.now())
	if !ok {
		return "", errDropGone
	}
	if live != nil && !live(c) {
		return "", errDropGone
	}
	return b.keep(ctx, &c, name, BroughtSourceDrop, data)
}

var errDropGone = refusal("this drop link is used up or past its time; ask the AI for a new one")
