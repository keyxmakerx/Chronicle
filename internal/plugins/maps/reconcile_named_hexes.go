package maps

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// This file keeps the pictures of hexes that were named while every Mix hex
// got its piece at random. A name is often about the picture ("The old
// volcano"), so before the gathered layout draws those hexes, the piece each
// one showed is stored on it.

// NamedHexesPinnedKey is the site setting that records the pin has run. It
// must run once only: a hex named later was named over its gathered piece.
const NamedHexesPinnedKey = "maps.named_hexes_pinned"

// scatteredPiece is the piece a Mix hex shows in the scattered layout. It is
// pieceOf in static/js/map_hex_art.js, and must give the same answers.
func scatteredPiece(col, row int) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strconv.Itoa(col) + "," + strconv.Itoa(row)))
	return int(h.Sum32()%997) % HexPiecesPerTerrain
}

// NamedHexStore is the persistence surface PinNamedHexes needs.
type NamedHexStore interface {
	// ListMapIDsWithNamedMix returns the maps holding a named hex on Mix.
	ListMapIDsWithNamedMix(ctx context.Context) ([]string, error)
	// PinMap stores pick's piece on each named Mix hex of the map and bumps the
	// layer version, in one transaction, and returns how many it pinned.
	PinMap(ctx context.Context, mapID string, pick func(col, row int) int) (int, error)
}

// OnceStore reads and writes the setting that marks one-time work as done. Get
// returns a not-found error for a key never set.
type OnceStore interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
}

// PinNamedHexes stores the scattered piece on every named hex left on Mix,
// once per install, and returns how many hexes it pinned. The scattered layout
// shows such a hex exactly as before. If any map fails, the setting is left
// unset and the next boot takes the rest: a pinned hex is no longer on Mix.
func PinNamedHexes(ctx context.Context, store NamedHexStore, once OnceStore) (int, error) {
	done, err := once.Get(ctx, NamedHexesPinnedKey)
	var ae *apperror.AppError
	if err != nil && (!errors.As(err, &ae) || ae.Code != http.StatusNotFound) {
		return 0, fmt.Errorf("maps.PinNamedHexes: read marker: %w", err)
	}
	if done != "" {
		return 0, nil
	}
	ids, err := store.ListMapIDsWithNamedMix(ctx)
	if err != nil {
		return 0, fmt.Errorf("maps.PinNamedHexes: list maps: %w", err)
	}
	total := 0
	var firstErr error
	for _, id := range ids {
		n, perr := store.PinMap(ctx, id, scatteredPiece)
		total += n
		if perr != nil {
			slog.Error("maps: pinning named hexes failed for one map; continuing",
				slog.String("map_id", id), slog.Any("error", perr))
			if firstErr == nil {
				firstErr = fmt.Errorf("maps.PinNamedHexes: map %s: %w", id, perr)
			}
		}
	}
	if firstErr != nil {
		return total, firstErr
	}
	if err := once.Set(ctx, NamedHexesPinnedKey, "1"); err != nil {
		return total, fmt.Errorf("maps.PinNamedHexes: write marker: %w", err)
	}
	return total, nil
}

// NewNamedHexStore returns the MariaDB-backed NamedHexStore.
func NewNamedHexStore(db *sql.DB) NamedHexStore { return &namedHexStore{db: db} }

type namedHexStore struct{ db *sql.DB }

// namedMix matches the hexes to pin. Roads have no pieces, and both layouts
// already give a town the same one.
const namedMix = "name <> '' AND piece IS NULL AND terrain IS NOT NULL AND terrain NOT IN ('road', 'town')"

func (s *namedHexStore) ListMapIDsWithNamedMix(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT DISTINCT map_id FROM map_hex_cells WHERE "+namedMix+" ORDER BY map_id")
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, apperror.NewInternal(err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.NewInternal(err)
	}
	return out, nil
}

func (s *namedHexStore) PinMap(ctx context.Context, mapID string, pick func(col, row int) int) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, apperror.NewInternal(err)
	}
	defer func() { _ = tx.Rollback() }()
	// The layer row is locked first, like every other hex write.
	if err := bumpLayer(ctx, tx, mapID); err != nil {
		return 0, err
	}
	rows, err := tx.QueryContext(ctx,
		"SELECT "+hexCellColumns+" FROM map_hex_cells WHERE map_id = ? AND "+namedMix+" ORDER BY `row`, col", mapID)
	if err != nil {
		return 0, apperror.NewInternal(err)
	}
	cells, err := scanHexCells(rows)
	if err != nil {
		return 0, err
	}
	for _, c := range cells {
		if _, err := tx.ExecContext(ctx,
			"UPDATE map_hex_cells SET piece = ? WHERE map_id = ? AND col = ? AND `row` = ? AND piece IS NULL",
			pick(c.Col, c.Row), mapID, c.Col, c.Row); err != nil {
			return 0, apperror.NewInternal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, apperror.NewInternal(err)
	}
	return len(cells), nil
}
