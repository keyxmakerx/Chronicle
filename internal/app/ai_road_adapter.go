package app

import (
	"context"
	"encoding/json"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
)

// aiRoadAdapter gives the AI's map roads the drawing service, so a road the
// AI draws is the same record, under the same rules, as one drawn with the
// map page's Road tool: the map's "who can draw" gate, edit-own for Scribes,
// and hidden roads withheld from those who may not see them.
type aiRoadAdapter struct {
	drawings maps.DrawingService
}

// roadStroke is the colour a road is saved with. The map page draws each
// kind from its own theme colours and ignores it, but the record carries a
// valid one like every drawing.
const roadStroke = "#8a5a2c"

func isRoadKind(t string) bool {
	switch t {
	case maps.DrawingTypeRoad, maps.DrawingTypeTrail, maps.DrawingTypeRiverRoute, maps.DrawingTypeSeaLane:
		return true
	}
	return false
}

func (r aiRoadAdapter) ListRoads(ctx context.Context, mapID string, a records.Actor) ([]records.RoadRef, error) {
	ds, err := r.drawings.ListDrawings(ctx, mapID, a.Role, a.UserID)
	if err != nil {
		return nil, err
	}
	var out []records.RoadRef
	for _, d := range ds {
		if !isRoadKind(d.DrawingType) {
			continue
		}
		var stops []records.SketchPoint
		if err := json.Unmarshal(d.Points, &stops); err != nil {
			continue
		}
		ref := records.RoadRef{ID: d.ID, Kind: d.DrawingType, Stops: stops, DMOnly: d.Visibility == "dm_only"}
		if d.TextContent != nil {
			ref.Name = *d.TextContent
		}
		out = append(out, ref)
	}
	return out, nil
}

func (r aiRoadAdapter) CreateRoad(ctx context.Context, mapID string, a records.Actor, in records.RoadInput) error {
	pts, err := json.Marshal(in.Stops)
	if err != nil {
		return err
	}
	vis := "everyone"
	if in.Visibility != nil {
		vis = *in.Visibility
	}
	kind := maps.DrawingTypeRoad
	if in.Kind != nil {
		kind = *in.Kind
	}
	_, err = r.drawings.CreateDrawing(ctx, maps.CreateDrawingInput{
		MapID: mapID, DrawingType: kind, Points: pts, StrokeColor: roadStroke, StrokeWidth: 4,
		TextContent: in.Name, Visibility: vis, CreatedBy: a.UserID,
		CallerRole: a.Role, CallerIsDM: a.CanAuthorDmOnly(),
	})
	return err
}

func (r aiRoadAdapter) UpdateRoad(ctx context.Context, mapID, roadID string, a records.Actor, in records.RoadInput) error {
	var up maps.UpdateDrawingInput
	if in.Kind != nil {
		up.DrawingType = patch.Of(*in.Kind)
	}
	if in.Name != nil {
		up.TextContent = patch.Of(*in.Name)
	}
	if in.Visibility != nil {
		up.Visibility = patch.Of(*in.Visibility)
	}
	if in.Stops != nil {
		pts, err := json.Marshal(in.Stops)
		if err != nil {
			return err
		}
		up.Points = patch.Of(json.RawMessage(pts))
	}
	return r.drawings.UpdateDrawing(ctx, roadID, mapID, a.UserID, a.Role, a.CanAuthorDmOnly(), up)
}

func (r aiRoadAdapter) DeleteRoad(ctx context.Context, mapID, roadID string, a records.Actor) error {
	return r.drawings.DeleteDrawing(ctx, roadID, mapID, nil, a.UserID, a.Role, a.CanAuthorDmOnly())
}
