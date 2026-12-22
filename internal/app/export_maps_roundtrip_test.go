package app

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
)

// mapsKept is one side of the trip: what a campaign's maps hold.
type mapsKept struct {
	frame    string
	maps     []maps.Map
	markers  []maps.Marker
	layers   []maps.Layer
	drawings []maps.Drawing
	tokens   []maps.Token
	hex      *maps.HexBackup
}

type keptMapSvc struct {
	maps.MapService
	k *mapsKept
}

func (f keptMapSvc) ListMaps(context.Context, string) ([]maps.Map, error) { return f.k.maps, nil }
func (f keptMapSvc) ListMarkers(context.Context, string, string, int, string) ([]maps.Marker, error) {
	return f.k.markers, nil
}
func (f keptMapSvc) GetCampaignFrame(context.Context, string) (string, error) { return f.k.frame, nil }
func (f keptMapSvc) SetCampaignFrame(_ context.Context, _, frame string) error {
	f.k.frame = frame
	return nil
}
func (f keptMapSvc) CreateMap(_ context.Context, in maps.CreateMapInput) (*maps.Map, error) {
	f.k.maps = append(f.k.maps, maps.Map{ID: "new-map", Name: in.Name, SortOrder: in.SortOrder})
	return &f.k.maps[len(f.k.maps)-1], nil
}
func (f keptMapSvc) UpdateMap(_ context.Context, _ string, in maps.UpdateMapInput) error {
	m := &f.k.maps[len(f.k.maps)-1]
	m.BackgroundColor = in.BackgroundColor
	if raw, ok := in.DisplaySettings.Get(); ok {
		return json.Unmarshal(raw, &m.Display)
	}
	return nil
}
func (f keptMapSvc) CreateMarker(_ context.Context, in maps.CreateMarkerInput) (*maps.Marker, error) {
	f.k.markers = append(f.k.markers, maps.Marker{ID: "new-marker", Name: in.Name, PinCategory: in.PinCategory})
	return &f.k.markers[len(f.k.markers)-1], nil
}

type keptDrawingSvc struct {
	maps.DrawingService
	k *mapsKept
}

func (f keptDrawingSvc) ListLayers(context.Context, string) ([]maps.Layer, error) { return f.k.layers, nil }
func (f keptDrawingSvc) ListDrawings(context.Context, string, int, string) ([]maps.Drawing, error) {
	return f.k.drawings, nil
}
func (f keptDrawingSvc) ListTokens(context.Context, string, int, string) ([]maps.Token, error) {
	return f.k.tokens, nil
}
func (f keptDrawingSvc) ListFog(context.Context, string) ([]maps.FogRegion, error) { return nil, nil }
func (f keptDrawingSvc) CreateLayer(_ context.Context, in maps.CreateLayerInput) (*maps.Layer, error) {
	l := maps.Layer{ID: "new-layer-" + in.LayerType, Name: in.Name, LayerType: in.LayerType}
	f.k.layers = append(f.k.layers, l)
	return &l, nil
}
func (f keptDrawingSvc) CreateDrawing(_ context.Context, in maps.CreateDrawingInput) (*maps.Drawing, error) {
	d := maps.Drawing{ID: "new-" + in.DrawingType, LayerID: in.LayerID, DrawingType: in.DrawingType,
		Visibility: in.Visibility, VisibilityRules: in.VisibilityRules,
		ImageID: in.ImageID, Crop: in.Crop, SortOrder: in.SortOrder}
	f.k.drawings = append(f.k.drawings, d)
	return &d, nil
}
func (f keptDrawingSvc) CreateToken(_ context.Context, in maps.CreateTokenInput) (*maps.Token, error) {
	f.k.tokens = append(f.k.tokens, maps.Token{Name: in.Name, Flags: in.Flags})
	return &f.k.tokens[len(f.k.tokens)-1], nil
}

type keptHexSvc struct {
	maps.HexService
	k *mapsKept
}

func (f keptHexSvc) BackupLayer(context.Context, string, string) (*maps.HexBackup, error) {
	return f.k.hex, nil
}
func (f keptHexSvc) RestoreLayer(_ context.Context, _, _, _ string, b maps.HexBackup) (int, error) {
	f.k.hex = &b
	return 0, nil
}

func TestCampaignExportImport_MapsRoundTrip(t *testing.T) {
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }
	const oldPic, newPic = "11111111-1111-1111-1111-111111111111", "22222222-2222-2222-2222-222222222222"
	hiddenFrom := str(`{"denied_users":["u1"]}`)
	strangers := str(`{"denied_users":["elsewhere"]}`)
	crop := json.RawMessage(`{"t":1,"r":2,"b":3,"l":4}`)

	src := &mapsKept{
		frame: "stone",
		maps: []maps.Map{{ID: "m1", Name: "Wilds", SortOrder: 4, BackgroundColor: str("#102030"),
			Display: &maps.DisplaySettings{Grid: &maps.GridDisplay{Type: maps.GridHex, Size: 40}}}},
		markers: []maps.Marker{{Name: "Keep", PinCategory: str("town"), Visibility: "everyone"}},
		// Two layers of one name: drawings must stay on their own.
		layers: []maps.Layer{{ID: "l-gm", Name: "Layer", LayerType: "gm"}, {ID: "l-draw", Name: "Layer", LayerType: "drawing"}},
		drawings: []maps.Drawing{
			{ID: "d-pic", DrawingType: "image", LayerID: str("l-gm"), Visibility: "everyone",
				ImageID: str(oldPic), Crop: crop, SortOrder: 7, VisibilityRules: hiddenFrom},
			{ID: "d-line", DrawingType: "freehand", Visibility: "everyone", VisibilityRules: strangers},
		},
		tokens: []maps.Token{{Name: "Wolf", Flags: json.RawMessage(`{"a":1}`)}},
		hex: &maps.HexBackup{
			Layer: maps.HexLayer{AnchorDrawingID: str("d-pic"), FogEnabled: true, PartyCol: num(2), PartyRow: num(3),
				MilesPerHex: 5, MilesPerDay: 15, StormRegionID: str("old-page")},
			Cells: []maps.HexCell{{Col: 2, Row: 3, Terrain: str("forest"), Piece: num(1), Road: num(1), River: num(2),
				Trail: num(4), Name: "Wood", Notes: str("den"), Explored: true}},
		},
	}

	exp := &mapExportAdapter{mapSvc: keptMapSvc{k: src}, drawingSvc: keptDrawingSvc{k: src}, hexSvc: keptHexSvc{k: src}}
	exported, err := exp.ExportMaps(context.Background(), "c1", func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	frame, err := exp.ExportMapFrame(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	blob, err := json.Marshal(exported)
	if err != nil {
		t.Fatal(err)
	}
	var file []campaigns.ExportMap
	if err := json.Unmarshal(blob, &file); err != nil {
		t.Fatal(err)
	}

	dst := &mapsKept{}
	imp := &mapImportAdapter{mapSvc: keptMapSvc{k: dst}, drawingSvc: keptDrawingSvc{k: dst}, hexSvc: keptHexSvc{k: dst},
		users: fakeImportUsers{"u1": true}}
	idMap := campaigns.NewIDMap("c2")
	idMap.MediaIDs[oldPic] = newPic
	idMap.EntityIDs["old-page"] = "new-page"
	// The import rewrites restored media ids across the file before this.
	for i := range file[0].Drawings {
		if file[0].Drawings[i].ImageID != nil {
			file[0].Drawings[i].ImageID = str(newPic)
		}
	}
	report := campaigns.NewImportReport()
	if err := imp.ImportMapFrame(context.Background(), "c2", frame); err != nil {
		t.Fatal(err)
	}
	if err := imp.ImportMaps(context.Background(), "c2", "u9", file, idMap, report); err != nil {
		t.Fatal(err)
	}

	m := dst.maps[0]
	if dst.frame != "stone" || m.SortOrder != 4 || m.BackgroundColor == nil || *m.BackgroundColor != "#102030" ||
		!reflect.DeepEqual(m.Display, src.maps[0].Display) {
		t.Errorf("map look lost: frame %q, map %+v", dst.frame, m)
	}
	if dst.markers[0].PinCategory == nil || *dst.markers[0].PinCategory != "town" {
		t.Errorf("pin kind lost")
	}
	pic, line := dst.drawings[0], dst.drawings[1]
	if pic.ImageID == nil || *pic.ImageID != newPic || pic.SortOrder != 7 || string(pic.Crop) != string(crop) ||
		pic.VisibilityRules == nil || *pic.VisibilityRules != *hiddenFrom || pic.LayerID == nil || *pic.LayerID != "new-layer-gm" {
		t.Errorf("picture drawing = %+v", pic)
	}
	if line.Visibility != "dm_only" || line.VisibilityRules != nil {
		t.Errorf("drawing hidden from an unknown player = %+v, want Director-only", line)
	}
	if string(dst.tokens[0].Flags) != `{"a":1}` {
		t.Errorf("token flags lost: %s", dst.tokens[0].Flags)
	}
	want := *src.hex
	want.Layer.AnchorDrawingID, want.Layer.StormRegionID = str("new-image"), str("new-page")
	if !reflect.DeepEqual(dst.hex, &want) {
		t.Errorf("hex layer = %+v, want %+v", dst.hex, want)
	}

	// A file with no map settings or hexes, as older exports are, still imports.
	old := []campaigns.ExportMap{{Name: "Old"}}
	before := dst.hex
	if err := imp.ImportMaps(context.Background(), "c2", "u9", old, idMap, campaigns.NewImportReport()); err != nil || dst.hex != before {
		t.Errorf("old export: err %v, hex %v", err, dst.hex)
	}
}

// mapColumns says where each column of the maps tables goes in an export:
// "Type.Field", or "left: why".
var mapColumns = map[string]map[string]string{
	"maps": {
		"id": "ExportMap.Ref", "campaign_id": "left: the new campaign's", "name": "ExportMap.Name",
		"description": "ExportMap.Description", "image_id": "ExportMap.ImageID",
		"image_width": "ExportMap.ImageWidth", "image_height": "ExportMap.ImageHeight",
		"sort_order": "ExportMap.SortOrder", "created_at": "left: timestamp", "updated_at": "left: timestamp",
		"background_color": "ExportMap.BackgroundColor", "display_settings": "ExportMap.Display",
		"deleted_at": "left: trashed maps are not exported",
		"grid_type": "left: unused", "grid_size": "left: unused", "grid_color": "left: unused",
		"grid_opacity": "left: unused", "fog_exploration": "left: unused", "initial_view_x": "left: unused",
		"initial_view_y": "left: unused", "initial_zoom": "left: unused",
		"foundry_scene_id": "left: belongs to one Foundry world",
	},
	"map_markers": {
		"id": "left: new id", "map_id": "left: nested", "name": "ExportMarker.Name",
		"description": "ExportMarker.Description", "x": "ExportMarker.X", "y": "ExportMarker.Y",
		"icon": "ExportMarker.Icon", "color": "ExportMarker.Color", "pin_category": "ExportMarker.PinCategory",
		"entity_id": "ExportMarker.EntitySlug", "linked_map_id": "ExportMarker.LinkedMapRef",
		"visibility": "ExportMarker.Visibility", "visibility_rules": "ExportMarker.VisibilityRules",
		"created_by": "left: the importer", "foundry_id": "left: belongs to one Foundry world",
		"created_at": "left: timestamp", "updated_at": "left: timestamp",
	},
	"map_layers": {
		"id": "ExportLayer.Ref", "map_id": "left: nested", "name": "ExportLayer.Name",
		"layer_type": "ExportLayer.LayerType", "sort_order": "ExportLayer.SortOrder",
		"is_visible": "ExportLayer.Visible", "opacity": "ExportLayer.Opacity", "is_locked": "ExportLayer.Locked",
		"created_at": "left: timestamp", "updated_at": "left: timestamp",
	},
	"map_drawings": {
		"id": "ExportDrawing.Ref", "map_id": "left: nested", "layer_id": "ExportDrawing.LayerRef",
		"drawing_type": "ExportDrawing.DrawingType", "points": "ExportDrawing.Points",
		"stroke_color": "ExportDrawing.StrokeColor", "stroke_width": "ExportDrawing.StrokeWidth",
		"fill_color": "ExportDrawing.FillColor", "fill_alpha": "ExportDrawing.FillAlpha",
		"text_content": "ExportDrawing.TextContent", "font_size": "ExportDrawing.FontSize",
		"rotation": "ExportDrawing.Rotation", "visibility": "ExportDrawing.Visibility",
		"visibility_rules": "ExportDrawing.VisibilityRules", "image_id": "ExportDrawing.ImageID",
		"crop": "ExportDrawing.Crop", "sort_order": "ExportDrawing.SortOrder",
		"created_by": "left: the importer", "foundry_id": "left: belongs to one Foundry world",
		"created_at": "left: timestamp", "updated_at": "left: timestamp",
	},
	"map_tokens": {
		"id": "left: new id", "map_id": "left: nested", "layer_id": "ExportToken.LayerName",
		"entity_id": "ExportToken.EntitySlug", "name": "ExportToken.Name", "image_path": "ExportToken.ImagePath",
		"x": "ExportToken.X", "y": "ExportToken.Y", "width": "ExportToken.Width", "height": "ExportToken.Height",
		"rotation": "ExportToken.Rotation", "scale": "ExportToken.Scale", "is_hidden": "ExportToken.IsHidden",
		"is_locked": "ExportToken.IsLocked", "bar1_value": "ExportToken.Bar1Value", "bar1_max": "ExportToken.Bar1Max",
		"bar2_value": "ExportToken.Bar2Value", "bar2_max": "ExportToken.Bar2Max",
		"aura_radius": "ExportToken.AuraRadius", "aura_color": "ExportToken.AuraColor",
		"light_radius": "ExportToken.LightRadius", "light_dim_radius": "ExportToken.LightDimRadius",
		"light_color": "ExportToken.LightColor", "vision_enabled": "ExportToken.VisionEnabled",
		"vision_range": "ExportToken.VisionRange", "elevation": "ExportToken.Elevation",
		"status_effects": "ExportToken.StatusEffects", "flags": "ExportToken.Flags",
		"sort_order": "left: never written", "foundry_id": "left: belongs to one Foundry world",
		"created_by": "left: the importer", "created_at": "left: timestamp", "updated_at": "left: timestamp",
	},
	"map_fog": {
		"id": "left: new id", "map_id": "left: nested", "points": "ExportFogRegion.Points",
		"is_explored": "ExportFogRegion.IsExplored", "created_at": "left: timestamp", "updated_at": "left: timestamp",
	},
	"map_campaign_settings": {
		"campaign_id": "left: the new campaign's", "frame_style": "CampaignExport.MapFrame", "updated_at": "left: timestamp",
	},
	"map_hex_layers": {
		"map_id": "left: nested", "anchor_drawing_id": "ExportHexLayer.AnchorRef",
		"fog_enabled": "ExportHexLayer.FogEnabled", "party_col": "ExportHexLayer.PartyCol",
		"party_row": "ExportHexLayer.PartyRow", "miles_per_hex": "ExportHexLayer.MilesPerHex",
		"miles_per_day": "ExportHexLayer.MilesPerDay", "storm_region_id": "ExportHexLayer.StormRegionID",
		"storm_test_id": "left: tests are not exported", "version": "left: change counter",
		"updated_at": "left: timestamp",
	},
	"map_hex_cells": {
		"map_id": "left: nested", "col": "ExportHexCell.Col", "row": "ExportHexCell.Row",
		"terrain": "ExportHexCell.Terrain", "piece": "ExportHexCell.Piece", "road": "ExportHexCell.Road",
		"river": "ExportHexCell.River", "trail": "ExportHexCell.Trail", "name": "ExportHexCell.Name",
		"notes": "ExportHexCell.Notes", "explored": "ExportHexCell.Explored",
		"updated_by": "left: who last edited", "updated_at": "left: timestamp",
	},
}

// A new maps column has to be carried by the export or listed as left out.
func TestEveryMapColumnIsExportedOrLeftOut(t *testing.T) {
	types := map[string]reflect.Type{}
	for _, v := range []any{campaigns.CampaignExport{}, campaigns.ExportMap{}, campaigns.ExportMarker{},
		campaigns.ExportLayer{}, campaigns.ExportDrawing{}, campaigns.ExportToken{}, campaigns.ExportFogRegion{},
		campaigns.ExportHexLayer{}, campaigns.ExportHexCell{}} {
		types[reflect.TypeOf(v).Name()] = reflect.TypeOf(v)
	}
	create := regexp.MustCompile("(?s)CREATE TABLE (?:IF NOT EXISTS )?(\\w+) \\((.*?)\\n\\)")
	column := regexp.MustCompile("(?m)^\\s+`?([a-z][a-z0-9_]*)`?\\s+[A-Z]")
	alter := regexp.MustCompile("(?s)ALTER TABLE (\\w+)(.*?);")
	add := regexp.MustCompile("ADD COLUMN (?:IF NOT EXISTS )?`?(\\w+)")

	columns := map[string][]string{}
	err := fs.WalkDir(maps.MigrationsFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(p, ".up.sql") {
			return err
		}
		sql, err := fs.ReadFile(maps.MigrationsFS, p)
		if err != nil {
			return err
		}
		for _, m := range create.FindAllStringSubmatch(string(sql), -1) {
			for _, c := range column.FindAllStringSubmatch(m[2], -1) {
				columns[m[1]] = append(columns[m[1]], c[1])
			}
		}
		for _, m := range alter.FindAllStringSubmatch(string(sql), -1) {
			for _, c := range add.FindAllStringSubmatch(m[2], -1) {
				if strings.HasPrefix(m[1], "map") {
					columns[m[1]] = append(columns[m[1]], c[1])
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(columns) != len(mapColumns) {
		t.Errorf("migrations have %d maps tables, listed %d", len(columns), len(mapColumns))
	}
	for table, cols := range columns {
		if len(cols) != len(mapColumns[table]) {
			t.Errorf("%s has %d columns, listed %d", table, len(cols), len(mapColumns[table]))
		}
		for _, col := range cols {
			to, ok := mapColumns[table][col]
			if !ok {
				t.Errorf("%s.%s is neither exported nor listed as left out", table, col)
				continue
			}
			if strings.HasPrefix(to, "left: ") {
				continue
			}
			typ, field, _ := strings.Cut(to, ".")
			if types[typ] == nil {
				t.Errorf("%s.%s: unknown export type %q", table, col, typ)
			} else if _, ok := types[typ].FieldByName(field); !ok {
				t.Errorf("%s.%s: %s has no field %s", table, col, typ, field)
			}
		}
	}
}

type brokenPins struct{ keptMapSvc }

func (brokenPins) ListMarkers(context.Context, string, string, int, string) ([]maps.Marker, error) {
	return nil, errors.New("table gone")
}

// A read inside a section fails it too, rather than leaving its rows out.
func TestExportMapsFailsWhenPinsCannotBeRead(t *testing.T) {
	k := &mapsKept{maps: []maps.Map{{ID: "m1", Name: "Wilds"}}}
	exp := &mapExportAdapter{mapSvc: brokenPins{keptMapSvc{k: k}}, drawingSvc: keptDrawingSvc{k: k}}
	if _, err := exp.ExportMaps(context.Background(), "c1", func(string) string { return "" }); err == nil {
		t.Error("export succeeded without the pins")
	}
}
