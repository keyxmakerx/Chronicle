// hex_backup.go reads and writes a map's whole hex layer for a campaign
// export and its import.
package maps

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

// HexBackup is a hex layer as stored, unfiltered.
type HexBackup struct {
	Layer HexLayer
	Cells []HexCell
}

// BackupLayer returns the stored layer and every cell, for the owner's export
// only: nothing is filtered or repaired, so a hidden layer stays hidden in the
// copy. It is nil for a map that has no hexes.
func (s *hexService) BackupLayer(ctx context.Context, campaignID, mapID string) (*HexBackup, error) {
	if err := s.requireMapInCampaign(ctx, campaignID, mapID); err != nil {
		return nil, err
	}
	layer, err := s.repo.GetLayer(ctx, mapID)
	if err != nil {
		return nil, err
	}
	cells, err := s.repo.ListCells(ctx, mapID)
	if err != nil {
		return nil, err
	}
	if layer == nil && len(cells) == 0 {
		return nil, nil
	}
	if layer == nil {
		def := DefaultHexLayer(mapID)
		layer = &def
	}
	return &HexBackup{Layer: *layer, Cells: cells}, nil
}

// RestoreLayer writes a backup onto a freshly imported map, and returns how
// many cells were refused. What hides hexes (the anchor and the fog) is
// written before the hexes, so a failure part way never shows more than the
// original did. The caller remaps the anchor and region ids; an anchor naming
// no picture keeps the layer hidden from players. The sandstorm's test is not
// restored.
func (s *hexService) RestoreLayer(ctx context.Context, campaignID, mapID, userID string, b HexBackup) (int, error) {
	if err := s.requireMapInCampaign(ctx, campaignID, mapID); err != nil {
		return 0, err
	}
	l := b.Layer
	if l.AnchorDrawingID != nil {
		if _, err := s.repo.SetAnchor(ctx, mapID, l.AnchorDrawingID); err != nil {
			return 0, err
		}
	}
	if l.FogEnabled {
		if _, err := s.repo.SetFog(ctx, mapID, true); err != nil {
			return 0, err
		}
	}
	miles := func(v int) *int {
		if v < MinTravelMiles || v > MaxTravelMiles {
			return nil
		}
		return &v
	}
	if _, err := s.repo.SetTravel(ctx, mapID, miles(l.MilesPerHex), miles(l.MilesPerDay)); err != nil {
		return 0, err
	}
	if l.StormRegionID != nil {
		if _, err := s.repo.SetStorm(ctx, mapID, false, nil, true, l.StormRegionID); err != nil {
			return 0, err
		}
	}

	refused := 0
	var writes []HexCellWrite
	var explored []HexKey
	for i, c := range b.Cells {
		if i >= MaxHexCellsPerMap || c.Col < 0 || c.Row < 0 || c.Col > MaxHexCoord || c.Row > MaxHexCoord {
			refused++
			continue
		}
		if c.Explored {
			explored = append(explored, HexKey{c.Col, c.Row})
		}
		in := UpdateHexCellInput{Col: c.Col, Row: c.Row}
		if c.Terrain != nil {
			in.Terrain = patch.Of(*c.Terrain)
		}
		if c.Piece != nil {
			in.Piece = patch.Of(*c.Piece)
		}
		if c.Road != nil {
			in.Road = patch.Of(*c.Road)
		}
		if c.River != nil {
			in.River = patch.Of(*c.River)
		}
		if c.Trail != nil {
			in.Trail = patch.Of(*c.Trail)
		}
		if c.Name != "" {
			in.Name = patch.Of(c.Name)
		}
		if c.Notes != nil {
			in.Notes = patch.Of(*c.Notes)
		}
		if c.Terrain == nil && c.Piece == nil && c.Road == nil && c.River == nil && c.Trail == nil && c.Name == "" && c.Notes == nil {
			continue // Nothing but the explored mark.
		}
		w, err := buildWrite(in)
		if err == nil {
			err = fitPieces([]HexCellWrite{w}, nil)
		}
		if err != nil {
			refused++
			continue
		}
		writes = append(writes, w)
	}
	for start := 0; start < len(writes); start += MaxHexBatch {
		if _, err := s.repo.ApplyCells(ctx, mapID, userID, writes[start:min(start+MaxHexBatch, len(writes))]); err != nil {
			return refused, err
		}
	}
	for start := 0; start < len(explored); start += MaxHexBatch {
		if _, err := s.repo.SetExplored(ctx, mapID, userID, explored[start:min(start+MaxHexBatch, len(explored))], true); err != nil {
			return refused, err
		}
	}
	if p, q := l.PartyCol, l.PartyRow; p != nil && q != nil && *p >= 0 && *q >= 0 && *p <= MaxHexCoord && *q <= MaxHexCoord {
		if _, err := s.repo.ApplyParty(ctx, mapID, userID, nil, HexKey{*p, *q}, nil); err != nil {
			return refused, err
		}
	}
	return refused, nil
}
