package maps

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// roadInput is a valid create input for a road kind; cases change one thing.
func roadInput(typ string) CreateDrawingInput {
	return CreateDrawingInput{
		MapID: "map-1", DrawingType: typ, StrokeColor: "#8b5a2b", StrokeWidth: 4,
		Points:     pts(`[{"x":10,"y":20},{"x":40,"y":30},{"x":80,"y":15}]`),
		CallerRole: permissions.RoleScribe, CreatedBy: "u-1",
	}
}

func TestCreateDrawing_Roads(t *testing.T) {
	long := strings.Repeat("a", MaxRoadNameRunes+1)
	many := "["
	for i := 0; i <= MaxRoadStops; i++ {
		if i > 0 {
			many += ","
		}
		many += `{"x":` + strconv.Itoa(i%100) + `,"y":` + strconv.Itoa(i/100*5+1) + `}`
	}
	many += "]"
	cases := []struct {
		name   string
		typ    string
		mutate func(*CreateDrawingInput)
		ok     bool
		points string // stored points, when checked
		text   *string
	}{
		{"road", DrawingTypeRoad, nil, true, "", nil},
		{"trail", DrawingTypeTrail, nil, true, "", nil},
		{"river route", DrawingTypeRiverRoute, nil, true, "", nil},
		{"sea lane", DrawingTypeSeaLane, nil, true, "", nil},
		{"named", DrawingTypeRoad, func(in *CreateDrawingInput) { in.TextContent = strp("  King's Road ") }, true, "", strp("King's Road")},
		{"blank name is none", DrawingTypeRoad, func(in *CreateDrawingInput) { in.TextContent = strp("   ") }, true, "", nil},
		{"name too long", DrawingTypeRoad, func(in *CreateDrawingInput) { in.TextContent = &long }, false, "", nil},
		{"name on two lines", DrawingTypeRoad, func(in *CreateDrawingInput) { in.TextContent = strp("King's\nRoad") }, false, "", nil},
		{"one stop", DrawingTypeRoad, func(in *CreateDrawingInput) { in.Points = pts(`[{"x":10,"y":20}]`) }, false, "", nil},
		{"two stops on one spot", DrawingTypeRoad, func(in *CreateDrawingInput) { in.Points = pts(`[{"x":10,"y":20},{"x":10.01,"y":20}]`) }, false, "", nil},
		{"double-click stop dropped", DrawingTypeRoad, func(in *CreateDrawingInput) {
			in.Points = pts(`[{"x":10,"y":20},{"x":40.00004,"y":30},{"x":40,"y":30}]`)
		}, true, `[{"x":10,"y":20},{"x":40,"y":30}]`, nil},
		{"off the map", DrawingTypeRoad, func(in *CreateDrawingInput) { in.Points = pts(`[{"x":10,"y":20},{"x":140,"y":30}]`) }, false, "", nil},
		{"too many stops", DrawingTypeRoad, func(in *CreateDrawingInput) { in.Points = pts(many) }, false, "", nil},
		{"colour not hex", DrawingTypeRoad, func(in *CreateDrawingInput) { in.StrokeColor = "red;x" }, false, "", nil},
		{"turned", DrawingTypeRoad, func(in *CreateDrawingInput) { in.Rotation = 10 }, false, "", nil},
		{"text size", DrawingTypeRoad, func(in *CreateDrawingInput) { fs := 14; in.FontSize = &fs }, false, "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := roadInput(tc.typ)
			if tc.mutate != nil {
				tc.mutate(&in)
			}
			repo := &shadowRepo{}
			_, err := NewDrawingService(repo).CreateDrawing(context.Background(), in)
			if tc.ok != (err == nil) {
				t.Fatalf("ok = %v, err = %v", tc.ok, err)
			}
			if !tc.ok {
				return
			}
			if tc.points != "" && string(repo.created.Points) != tc.points {
				t.Errorf("points stored as %s, want %s", repo.created.Points, tc.points)
			}
			if tc.name == "named" || tc.name == "blank name is none" {
				if (tc.text == nil) != (repo.created.TextContent == nil) || (tc.text != nil && *tc.text != *repo.created.TextContent) {
					t.Errorf("name stored as %v, want %v", repo.created.TextContent, tc.text)
				}
			}
		})
	}
}

// A road may change kind (road, trail, river route, sea lane) and keep its id;
// nothing else may change type, and a road cannot become another drawing.
func TestUpdateDrawing_RoadKindChanges(t *testing.T) {
	stored := func(typ string) Drawing {
		in := roadInput(typ)
		if typ == DrawingTypeArrow {
			in = annotationInput(typ)
		}
		return Drawing{ID: "d-1", MapID: "map-1", DrawingType: typ, Points: in.Points, StrokeColor: in.StrokeColor,
			StrokeWidth: in.StrokeWidth, Visibility: "everyone"}
	}
	cases := []struct {
		name   string
		typ    string
		input  UpdateDrawingInput
		ok     bool
		stored string
	}{
		{"road to trail", DrawingTypeRoad, UpdateDrawingInput{DrawingType: patch.Of(DrawingTypeTrail)}, true, DrawingTypeTrail},
		{"trail to sea lane", DrawingTypeTrail, UpdateDrawingInput{DrawingType: patch.Of(DrawingTypeSeaLane)}, true, DrawingTypeSeaLane},
		{"same kind echoed", DrawingTypeRoad, UpdateDrawingInput{DrawingType: patch.Of(DrawingTypeRoad)}, true, DrawingTypeRoad},
		{"road to arrow", DrawingTypeRoad, UpdateDrawingInput{DrawingType: patch.Of(DrawingTypeArrow)}, false, ""},
		{"road to shadow", DrawingTypeRoad, UpdateDrawingInput{DrawingType: patch.Of(DrawingTypeShadow)}, false, ""},
		{"arrow to road", DrawingTypeArrow, UpdateDrawingInput{DrawingType: patch.Of(DrawingTypeRoad)}, false, ""},
		{"arrow echoes its type", DrawingTypeArrow, UpdateDrawingInput{DrawingType: patch.Of(DrawingTypeArrow)}, true, DrawingTypeArrow},
		{"type cleared", DrawingTypeRoad, UpdateDrawingInput{DrawingType: patch.Null[string]()}, false, ""},
		{"rename only keeps the kind", DrawingTypeTrail, UpdateDrawingInput{TextContent: patch.Of("Goat path")}, true, DrawingTypeTrail},
		{"stops moved", DrawingTypeRoad, UpdateDrawingInput{Points: patch.Of(pts(`[{"x":5,"y":5},{"x":95,"y":95}]`))}, true, DrawingTypeRoad},
		{"stops collapsed", DrawingTypeRoad, UpdateDrawingInput{Points: patch.Of(pts(`[{"x":5,"y":5}]`))}, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &annotationRepo{stored: stored(tc.typ)}
			err := NewDrawingService(repo).UpdateDrawing(context.Background(), "d-1", "map-1", "", permissions.RoleOwner, true, tc.input)
			if tc.ok != (err == nil) {
				t.Fatalf("ok = %v, err = %v", tc.ok, err)
			}
			if !tc.ok {
				if repo.written != nil {
					t.Fatal("a refused update must not write")
				}
				return
			}
			if repo.written.DrawingType != tc.stored {
				t.Errorf("drawing_type = %q, want %q", repo.written.DrawingType, tc.stored)
			}
		})
	}
}
