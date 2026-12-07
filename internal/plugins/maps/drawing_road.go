package maps

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// The road drawings: a named route through stops, drawn as a smooth curve
// that passes through every stop. They share every rule of an ordinary drawing
// (visibility, who may draw, edit-own and delete-own, shadow and fog hiding,
// sync and export) and add the limits below, checked on every write so a
// partial update cannot leave a road the viewer cannot draw.
//
// points are the stops in order, in map percent; text_content is the road's
// optional name. The kind is the drawing_type, and is the one field of a
// drawing that may change after it is made, within this family only, so a
// road can become a trail without losing its id. What each kind looks like is
// the viewer's decision (theme tokens), so the stored colour is accepted and
// checked like a box's but does not recolour a road.
const (
	// DrawingTypeRoad is a made road.
	DrawingTypeRoad = "road"
	// DrawingTypeTrail is a footpath or track, drawn lighter and dashed.
	DrawingTypeTrail = "trail"
	// DrawingTypeRiverRoute is a way along a river, drawn in water blue.
	DrawingTypeRiverRoute = "river_route"
	// DrawingTypeSeaLane is a way across open water, drawn dashed blue.
	DrawingTypeSeaLane = "sea_lane"
)

const (
	// MinRoadStops and MaxRoadStops bound a road's stops. Two is a single leg;
	// a hundred is far more turns than a person clicks, and keeps the stored
	// points well inside maxPointsBytes.
	MinRoadStops = 2
	MaxRoadStops = 100
	// MaxRoadNameRunes bounds a road's name: it is drawn along the line.
	MaxRoadNameRunes = 80
	// minRoadLeg is the shortest distance, in map percent, between stops in a
	// row; a double-click that lands two stops on one spot is not a leg.
	minRoadLeg = 0.05
)

// isRoadType reports whether t is one of the road drawings.
func isRoadType(t string) bool {
	switch t {
	case DrawingTypeRoad, DrawingTypeTrail, DrawingTypeRiverRoute, DrawingTypeSeaLane:
		return true
	}
	return false
}

// changeRoadKind applies a requested drawing_type to a stored road. Only a
// road may change kind, and only to another road kind; sending a drawing's
// own type is always allowed, so a client that echoes the whole row works.
func changeRoadKind(d *Drawing, want string, present bool) error {
	if !present || want == d.DrawingType {
		return nil
	}
	if !isRoadType(d.DrawingType) || !isRoadType(want) {
		return apperror.NewBadRequest("only a road can change its kind, and only to road, trail, river_route or sea_lane")
	}
	d.DrawingType = want
	return nil
}

// validateRoad checks, and normalises in place, a road as it will be stored.
// It runs on create and on the merged row of an update. Stops are rounded to
// thousandths of a percent and stops repeated in a row are dropped, so a
// double-click that finishes a road does not leave a zero-length leg.
func validateRoad(d *Drawing) error {
	if !hexColorPattern.MatchString(d.StrokeColor) {
		return apperror.NewBadRequest("colour must be a hex colour like #2563eb")
	}
	if d.FillColor != nil && !hexColorPattern.MatchString(*d.FillColor) {
		return apperror.NewBadRequest("fill colour must be a hex colour like #2563eb")
	}
	if d.Rotation != 0 {
		return apperror.NewBadRequest("this drawing cannot be turned")
	}
	if math.IsNaN(d.StrokeWidth) || d.StrokeWidth <= 0 || d.StrokeWidth > maxAnnotationStroke {
		return apperror.NewBadRequest("line width must be above 0 and at most " + strconv.Itoa(maxAnnotationStroke))
	}
	if math.IsNaN(d.FillAlpha) || d.FillAlpha < 0 || d.FillAlpha > 1 {
		return apperror.NewBadRequest("fill opacity must be between 0 and 1")
	}
	if d.FontSize != nil {
		return apperror.NewBadRequest("a road has no text size")
	}
	pts, err := annotationPoints(d.Points)
	if err != nil {
		return err
	}
	stops := make([]pointXY, 0, len(pts))
	for _, p := range pts {
		p = pointXY{X: math.Round(p.X*1000) / 1000, Y: math.Round(p.Y*1000) / 1000}
		if n := len(stops); n > 0 && math.Hypot(p.X-stops[n-1].X, p.Y-stops[n-1].Y) < minRoadLeg {
			continue
		}
		stops = append(stops, p)
	}
	if len(stops) < MinRoadStops {
		return apperror.NewBadRequest("a road needs at least two different stops")
	}
	if len(stops) > MaxRoadStops {
		return apperror.NewBadRequest("a road has at most " + strconv.Itoa(MaxRoadStops) + " stops")
	}
	normal, err := json.Marshal(stops)
	if err != nil {
		return apperror.NewBadRequest("points must be a list of {x, y}")
	}
	d.Points = normal

	// A name is optional; blank means none.
	if d.TextContent != nil {
		t := strings.TrimSpace(*d.TextContent)
		if t == "" {
			d.TextContent = nil
			return nil
		}
		if strings.ContainsAny(t, "\n\t") {
			return apperror.NewBadRequest("a road's name is one line")
		}
		v, err := validateDrawingText(&t)
		if err != nil {
			return err
		}
		if utf8.RuneCountInString(*v) > MaxRoadNameRunes {
			return apperror.NewBadRequest("a road's name is at most " + strconv.Itoa(MaxRoadNameRunes) + " characters")
		}
		d.TextContent = v
	}
	return nil
}
