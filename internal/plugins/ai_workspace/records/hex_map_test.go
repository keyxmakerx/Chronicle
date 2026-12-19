package records

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/hexsketch"
)

type fakeHexMaps struct {
	created []string
	size    [2]int
	notHex  map[string]bool
	cells   []HexCellState
	cols    int
	rows    int
	art     string
	batches [][]HexWrite
	actors  []Actor
	// failBatch is the 1-based batch that fails; 0 never fails.
	failBatch int
	settings  HexSettings
	setCalls  []HexSettings
	hideAll   bool
	fog       []hexsketch.FogHex
	party     *hexsketch.Hex
}

func (f *fakeHexMaps) SetSettings(_ context.Context, _, _ string, _ Actor, s HexSettings) error {
	f.setCalls = append(f.setCalls, s)
	return nil
}

func (f *fakeHexMaps) SetFog(_ context.Context, _, _ string, _ Actor, hideAll bool, fog []hexsketch.FogHex) error {
	f.hideAll, f.fog = hideAll, fog
	return nil
}

func (f *fakeHexMaps) MoveParty(_ context.Context, _, _ string, _ Actor, to hexsketch.Hex) error {
	f.party = &to
	return nil
}

func (f *fakeHexMaps) CreateHexMap(_ context.Context, _, name string, cols, rows int) (string, error) {
	f.created = append(f.created, name)
	f.size = [2]int{cols, rows}
	return "new-hex", nil
}

func (f *fakeHexMaps) UsesHexGrid(_ context.Context, id string) (bool, error) {
	return !f.notHex[id], nil
}

func (f *fakeHexMaps) Read(_ context.Context, _, _ string, a Actor) (HexMapState, error) {
	f.actors = append(f.actors, a)
	return HexMapState{Cells: f.cells, Cols: f.cols, Rows: f.rows, Art: f.art, Settings: f.settings}, nil
}

func (f *fakeHexMaps) PaintCells(_ context.Context, _, mapID string, a Actor, cells []HexWrite) error {
	if mapID != "new-hex" && mapID != "m1" {
		return errors.New("wrong map")
	}
	f.actors = append(f.actors, a)
	f.batches = append(f.batches, cells)
	if len(f.batches) == f.failBatch {
		return badRequestf("the map refused it")
	}
	return nil
}

func hexKit() (*fakeHexMaps, *fakeMaps, HexMapKind) {
	svc := &fakeHexMaps{notHex: map[string]bool{"m-square": true}}
	maps := &fakeMaps{maps: []MapRef{
		{ID: "m1", CampaignID: camp, Name: "Imix"},
		{ID: "m-square", CampaignID: camp, Name: "Grid"},
		{ID: "m2", CampaignID: "other", Name: "Elsewhere"},
	}}
	return svc, maps, HexMapKind{Svc: svc, Maps: maps}
}

func hexRec(action, name, size, body string) Record {
	return rec("hex-map", action, name, map[string]any{"size": size}, body)
}

const coastBody = "fill plains\nforest 1,1 to 2,2\nriver 0,0 3,0\nroad 0,1 3,1\nplace \"A\" 1,1\nplace \"B\" 2,2"

func TestHexMapKind_Plan(t *testing.T) {
	tests := []struct {
		name        string
		r           Record
		cells       []HexCellState
		wantErr     string
		wantSummary string
		wantWarn    string
	}{
		{name: "create", r: hexRec(ActionCreate, "Coast", "6 x 5", coastBody),
			wantSummary: "makes a hex map 6 by 5 with 30 hexes of land (plains 26, forest 4), 1 river, 1 road and 2 named places"},
		{name: "create with only land", r: hexRec(ActionCreate, "Coast", "6 x 5", "water 1,1"),
			wantSummary: "makes a hex map 6 by 5 with 1 hex of land (water 1)"},
		{name: "create with only a line", r: hexRec(ActionCreate, "Coast", "6 x 5", "trail 1,1 3,1"),
			wantSummary: "makes a hex map 6 by 5 with 1 trail"},
		{name: "many kinds are cut short", r: hexRec(ActionCreate, "Coast", "6 x 5",
			"plains 0,0\nforest 1,0\nhills 2,0\nwater 3,0\nsnow 4,0\nice 5,0"),
			wantSummary: "6 hexes of land (forest 1, hills 1, ice 1, plains 1, snow 1, …)"},
		{name: "same name warns", r: hexRec(ActionCreate, "Imix", "6 x 5", "water 1,1"),
			wantSummary: "makes a hex map", wantWarn: "already exists; this makes another"},
		{name: "bad line warns with its number", r: hexRec(ActionCreate, "Coast", "6 x 5", "water 1,1\ntower 2,2"),
			wantSummary: "1 hex of land", wantWarn: `Line 2: "tower" isn't a kind of land`},
		{name: "road as land is refused", r: hexRec(ActionCreate, "Coast", "6 x 5", "fill road"),
			wantErr: "nothing on this hex map", wantWarn: "Line 1: road is a line, not land: write road c,r c,r"},
		{name: "road as land beside good lines", r: hexRec(ActionCreate, "Coast", "6 x 5", "water 1,1\nroad around 2,2 radius 1"),
			wantSummary: "1 hex of land", wantWarn: "road is a line, not land"},
		{name: "delete refused", r: hexRec(ActionDelete, "Imix", "6 x 5", "water 1,1"), wantErr: "delete a map on its map page"},
		{name: "no name", r: hexRec(ActionCreate, "", "6 x 5", "water 1,1"), wantErr: "needs `name`"},
		{name: "no size", r: rec("hex-map", ActionCreate, "M", nil, "water 1,1"), wantErr: "needs `size`"},
		{name: "size too small", r: hexRec(ActionCreate, "M", "3 x 5", "water 1,1"), wantErr: "4 to 100"},
		{name: "size not numbers", r: hexRec(ActionCreate, "M", "big", "water 1,1"), wantErr: "like 30 x 20"},
		{name: "nothing drawable", r: hexRec(ActionCreate, "M", "6 x 5", "# only a note"), wantErr: "nothing on this hex map"},

		{name: "update new and painted over",
			r:           hexRec(ActionUpdate, "imix", "6 x 5", "forest 1,1 to 3,1\nriver 0,0 4,0\nplace \"X\" 1,1\nplace \"Y\" 2,0"),
			cells:       []HexCellState{{Col: 1, Row: 1}, {Col: 0, Row: 0}, {Col: 5, Row: 4}},
			wantSummary: "paints 8 hexes on the Imix map: 6 new, 2 painted over, of which 0 would change; adds 1 river; names 2 places"},
		{name: "update of one hex says hex",
			r:           hexRec(ActionUpdate, "Imix", "6 x 5", "water 1,1"),
			wantSummary: "paints 1 hex on the Imix map: 1 new, 0 painted over"},
		{name: "update names the map with map:",
			r:           rec("hex-map", ActionUpdate, "Whatever", map[string]any{"size": "6 x 5", "map": "Imix"}, "water 1,1"),
			wantSummary: "on the Imix map"},
		{name: "update refuses a square map",
			r: hexRec(ActionUpdate, "Grid", "6 x 5", "water 1,1"), wantErr: "does not use a hex grid; switch the map's grid to hexes on its map page"},
		{name: "update of a missing map", r: hexRec(ActionUpdate, "Nowhere", "6 x 5", "water 1,1"), wantErr: `no map called "Nowhere" to paint onto`},
		{name: "update cannot reach another campaign's map", r: hexRec(ActionUpdate, "Elsewhere", "6 x 5", "water 1,1"), wantErr: "no map called"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, maps, k := hexKit()
			svc.cells = tt.cells
			p := k.Plan(context.Background(), camp, owner, tt.r)
			if tt.wantErr != "" {
				if !strings.Contains(p.Error, tt.wantErr) {
					t.Fatalf("Error = %q, want %q", p.Error, tt.wantErr)
				}
			} else if p.Error != "" || !strings.Contains(p.Summary, tt.wantSummary) {
				t.Fatalf("plan = %+v, want summary with %q", p, tt.wantSummary)
			}
			joined := strings.Join(p.Warnings, "|")
			if tt.wantWarn != "" && !strings.Contains(joined, tt.wantWarn) {
				t.Errorf("warnings = %q, want %q", p.Warnings, tt.wantWarn)
			}
			if tt.wantWarn == "" && len(p.Warnings) > 0 {
				t.Errorf("unexpected warnings %q", p.Warnings)
			}
			if len(svc.created)+len(svc.batches) != 0 || len(maps.created) != 0 {
				t.Errorf("a plan wrote something: %v %v", svc.created, svc.batches)
			}
		})
	}
}

func TestHexMapKind_ApplyCreate(t *testing.T) {
	svc, _, k := hexKit()
	r := hexRec(ActionCreate, "Coast", "6 x 5", coastBody)
	if err := k.Apply(context.Background(), camp, owner, r); err != nil {
		t.Fatal(err)
	}
	if len(svc.created) != 1 || svc.created[0] != "Coast" || svc.size != [2]int{6, 5} {
		t.Fatalf("created %v at %v, want one Coast of 6 x 5", svc.created, svc.size)
	}
	if len(svc.batches) != 1 || len(svc.batches[0]) != 30 {
		t.Fatalf("batches = %d", len(svc.batches))
	}
	byHex := map[[2]int]HexWrite{}
	for _, w := range svc.batches[0] {
		byHex[[2]int{w.Col, w.Row}] = w
	}
	// The river runs along row 0, so 1,0 has exits east and west.
	if w := byHex[[2]int{1, 0}]; w.Terrain != "plains" || w.River == nil || *w.River != 1|8 || w.Road != nil || w.Place {
		t.Errorf("1,0 = %+v", w)
	}
	if w := byHex[[2]int{1, 1}]; w.Terrain != "forest" || !w.Place || w.Name != "A" || w.Notes != "" || *w.Road != 1|8 {
		t.Errorf("1,1 = %+v", w)
	}
	if svc.actors[0] != owner {
		t.Errorf("painted as %+v, want the owner", svc.actors[0])
	}
}

func TestHexMapKind_ApplyBatches(t *testing.T) {
	tests := []struct {
		name      string
		size      string
		body      string
		failBatch int
		want      []int
		wantErr   string
	}{
		{name: "one batch exactly full", size: "25 x 20", body: "fill plains", want: []int{500}},
		{name: "over 500 splits", size: "30 x 20", body: "fill plains", want: []int{500, 100}},
		{name: "three batches", size: "50 x 30", body: "fill plains", want: []int{500, 500, 500}},
		{name: "second batch fails", size: "30 x 20", body: "fill plains", failBatch: 2, want: []int{500, 100},
			wantErr: "made the Coast map, but painted only 500 of its 600 hexes: the other 100 were not painted (the map refused it)"},
		{name: "first batch fails", size: "30 x 20", body: "fill plains", failBatch: 1, want: []int{500},
			wantErr: "made the Coast map, but painted only 0 of its 600 hexes: the other 600 were not painted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, k := hexKit()
			svc.failBatch = tt.failBatch
			err := k.Apply(context.Background(), camp, owner, hexRec(ActionCreate, "Coast", tt.size, tt.body))
			var got []int
			for _, b := range svc.batches {
				got = append(got, len(b))
			}
			if len(got) != len(tt.want) {
				t.Fatalf("batches = %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("batches = %v, want %v", got, tt.want)
				}
			}
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(planError(err), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}

func TestHexMapKind_ApplyUpdate(t *testing.T) {
	t.Run("lines are OR-ed onto what is stored, land replaces land, a place replaces name and notes", func(t *testing.T) {
		svc, _, k := hexKit()
		two, sixteen := 2, 16
		svc.cells = []HexCellState{{Col: 3, Row: 2, Road: &two, River: &sixteen}, {Col: 9, Row: 9, Road: &two}}
		body := "road 2,2 to 4,2\nforest 3,2\nplace \"Old Shrine\" 4,2\nplace \"Inn\" 2,2: warm beds"
		if err := k.Apply(context.Background(), camp, owner, hexRec(ActionUpdate, "Imix", "6 x 5", body)); err != nil {
			t.Fatal(err)
		}
		if len(svc.created) != 0 {
			t.Fatalf("an update made a map: %v", svc.created)
		}
		if len(svc.batches) != 1 || len(svc.batches[0]) != 3 {
			t.Fatalf("batches = %+v, want one of the 3 hexes the block names (9,9 is not touched)", svc.batches)
		}
		by := map[[2]int]HexWrite{}
		for _, w := range svc.batches[0] {
			by[[2]int{w.Col, w.Row}] = w
		}
		mid := by[[2]int{3, 2}]
		if mid.Road == nil || *mid.Road != 1|8|2 {
			t.Errorf("3,2 road = %v, want stored exit 2 kept with the new 1 and 8", mid.Road)
		}
		if mid.River != nil {
			t.Errorf("3,2 river = %d: the block drew none, so it must be left as stored", *mid.River)
		}
		if mid.Terrain != "forest" || mid.Place {
			t.Errorf("3,2 = %+v", mid)
		}
		if w := by[[2]int{4, 2}]; !w.Place || w.Name != "Old Shrine" || w.Notes != "" || w.Terrain != "" {
			t.Errorf("4,2 = %+v", w)
		}
		if w := by[[2]int{2, 2}]; w.Name != "Inn" || w.Notes != "warm beds" {
			t.Errorf("2,2 = %+v", w)
		}
	})
	t.Run("a partial failure says how many were painted", func(t *testing.T) {
		svc, _, k := hexKit()
		svc.failBatch = 2
		err := k.Apply(context.Background(), camp, owner, hexRec(ActionUpdate, "Imix", "30 x 20", "fill plains"))
		want := "painted only 500 of the 600 hexes onto the Imix map: the other 100 were not painted (the map refused it)"
		if err == nil || !strings.Contains(planError(err), want) {
			t.Fatalf("err = %v, want %q", err, want)
		}
	})
	t.Run("a square map writes nothing", func(t *testing.T) {
		svc, _, k := hexKit()
		err := k.Apply(context.Background(), camp, owner, hexRec(ActionUpdate, "Grid", "6 x 5", "water 1,1"))
		if err == nil || !strings.Contains(planError(err), "does not use a hex grid") {
			t.Fatalf("err = %v", err)
		}
		if len(svc.batches) != 0 {
			t.Errorf("wrote despite refusal: %v", svc.batches)
		}
	})
	t.Run("a missing map writes nothing", func(t *testing.T) {
		svc, _, k := hexKit()
		err := k.Apply(context.Background(), camp, owner, hexRec(ActionUpdate, "Nowhere", "6 x 5", "water 1,1"))
		if err == nil || !strings.Contains(planError(err), `no map called "Nowhere"`) {
			t.Fatalf("err = %v", err)
		}
		if len(svc.batches)+len(svc.created) != 0 {
			t.Errorf("wrote despite refusal")
		}
	})
	t.Run("a delete writes nothing", func(t *testing.T) {
		svc, _, k := hexKit()
		if err := k.Apply(context.Background(), camp, owner, hexRec(ActionDelete, "Imix", "6 x 5", "water 1,1")); err == nil {
			t.Fatal("delete was applied")
		}
		if len(svc.batches)+len(svc.created) != 0 {
			t.Errorf("wrote despite refusal")
		}
	})
}

// A pin may name a hex map an earlier row of the same paste makes.
func TestPlanAll_PinOnHexMapMadeInPaste(t *testing.T) {
	svc, maps, _ := hexKit()
	r := NewRegistry(HexMapKind{Svc: svc, Maps: maps}, PinKind{Svc: maps, Entities: fakeEntities{}})
	recs := []Record{
		hexRec(ActionCreate, "The Coast", "6 x 5", "water 1,1"),
		rec("pin", ActionCreate, "Gate", map[string]any{"map": "the coast", "x": 10, "y": 20}, ""),
	}
	_, plans := r.PlanAll(context.Background(), camp, owner, recs)
	if plans[0].Error != "" || plans[1].Error != "" || !strings.Contains(plans[1].Summary, "made earlier in this paste") {
		t.Errorf("plans = %+v", plans)
	}
}

func TestHexMapKind_PromptText(t *testing.T) {
	svc, maps, k := hexKit()
	reg := NewRegistry(k)
	if got := reg.Capabilities(); !strings.Contains(got, "- `kind: hex-map`: hex maps: land painted hex by hex, with roads, rivers and trails on top and named places") {
		t.Errorf("capabilities = %q", got)
	}
	if !strings.Contains(reg.Docs(), "### kind: hex-map (Hex map)") {
		t.Errorf("docs lack the kind")
	}
	if got, err := k.Export(context.Background(), camp, owner); got != "" || err != nil {
		t.Errorf("Export = %q, %v", got, err)
	}

	// Every worked example in the Doc must be accepted by the real parser.
	doc := k.Doc()
	blocks := strings.Split(doc, "```")
	var examples int
	for i := 1; i < len(blocks); i += 2 {
		parts := strings.SplitN(strings.TrimSpace(blocks[i]), "---", 3)
		if len(parts) != 3 {
			t.Fatalf("example %d has no front matter: %q", i, blocks[i])
		}
		var size string
		for _, l := range strings.Split(parts[1], "\n") {
			if v, ok := strings.CutPrefix(l, "size: "); ok {
				size = v
			}
		}
		cols, rows, err := hexsketch.ParseSize(size)
		if err != nil {
			t.Fatalf("example %d: %v", i, err)
		}
		if res := hexsketch.Parse(parts[2], cols, rows); len(res.Problems) != 0 || len(res.Parts) == 0 {
			t.Errorf("example %d: parts %d, problems %v", i, len(res.Parts), res.Problems)
		}
		examples++
	}
	if examples != 3 {
		t.Errorf("%d examples in the Doc, want a create, an update and one with settings, fog and the party", examples)
	}
	_, _ = svc, maps
}

func boolp(b bool) *bool { return &b }

func TestHexMapKind_Settings(t *testing.T) {
	have := HexSettings{Across: intp(20), GridStrength: intp(30), MilesPerHex: intp(6), MilesPerDay: intp(24), Fog: boolp(false), Art: strp("detailed"), PartyWho: strp("scribes")}
	tests := []struct {
		name    string
		action  string
		fields  map[string]any
		body    string
		wantErr string
		wantSum string
		wantSet *HexSettings // nil: SetSettings is not called
	}{
		{name: "settings alone need no size or body", action: ActionUpdate,
			fields:  map[string]any{"hex_size": 40, "miles_per_hex": 3, "fog": "on", "art": "Realistic", "party_movers": "owners", "grid_strength": 50},
			wantSum: "sets hexes about 40 across, hex lines at strength 50, 3 miles a hex, fog of war on, realistic art and only owners move the party",
			wantSet: &HexSettings{Across: intp(40), GridStrength: intp(50), MilesPerHex: intp(3), Fog: boolp(true), Art: strp("real"), PartyWho: strp("owners")}},
		{name: "settings already as stored change nothing", action: ActionUpdate,
			fields:  map[string]any{"hex_size": 20, "miles_per_hex": 6, "fog": "off"},
			wantSum: "changes nothing on the Imix map"},
		{name: "only the changed one is written", action: ActionUpdate,
			fields:  map[string]any{"hex_size": 20, "miles_per_day": 30},
			wantSum: "sets 30 miles a day",
			wantSet: &HexSettings{MilesPerDay: intp(30)}},
		{name: "hex size out of range", action: ActionUpdate, fields: map[string]any{"hex_size": 200}, wantErr: "hex_size is about how many hexes across, 4 to 100"},
		{name: "fog must be on or off", action: ActionUpdate, fields: map[string]any{"fog": "maybe"}, wantErr: "fog is on or off"},
		{name: "art must be a style", action: ActionUpdate, fields: map[string]any{"art": "neon"}, wantErr: "art is realistic, detailed or simple"},
		{name: "miles must fit", action: ActionUpdate, fields: map[string]any{"miles_per_hex": 0}, wantErr: "miles_per_hex is a whole number from 1 to 1000"},
		{name: "hex size not on a new map", action: ActionCreate, fields: map[string]any{"size": "6 x 5", "hex_size": 30}, body: "fill plains", wantErr: "on a new map `size` decides the hexes"},
		{name: "a body still needs size", action: ActionUpdate, fields: map[string]any{"fog": "on"}, body: "water 1,1", wantErr: "a hex map needs `size`"},
		{name: "a new map takes travel and fog", action: ActionCreate, fields: map[string]any{"size": "6 x 5", "miles_per_hex": 12, "fog": "on"}, body: "fill plains\nreveal 0,0 to 2,2\nparty 1,1",
			wantSum: "sets 12 miles a hex and fog of war on; reveals 9 hexes to players and walks the party to 1,1",
			wantSet: &HexSettings{MilesPerHex: intp(12), Fog: boolp(true)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, k := hexKit()
			svc.settings = have
			r := rec("hex-map", tt.action, "Imix", tt.fields, tt.body)
			if tt.action == ActionCreate {
				r.Name = "Fresh"
			}
			p := k.Plan(context.Background(), camp, owner, r)
			if tt.wantErr != "" {
				if !strings.Contains(p.Error, tt.wantErr) {
					t.Fatalf("plan error %q, want %q", p.Error, tt.wantErr)
				}
				return
			}
			if p.Error != "" {
				t.Fatalf("plan error %q", p.Error)
			}
			if !strings.Contains(p.Summary, tt.wantSum) {
				t.Errorf("summary %q, want it to contain %q", p.Summary, tt.wantSum)
			}
			if err := k.Apply(context.Background(), camp, owner, r); err != nil {
				t.Fatal(err)
			}
			if tt.wantSet == nil {
				if len(svc.setCalls) != 0 {
					t.Errorf("SetSettings called with %+v", svc.setCalls)
				}
				return
			}
			if len(svc.setCalls) != 1 {
				t.Fatalf("SetSettings called %d times", len(svc.setCalls))
			}
			got, want := svc.setCalls[0], *tt.wantSet
			eqI := func(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
			eqS := func(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
			eqB := func(a, b *bool) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
			if !eqI(got.Across, want.Across) || !eqI(got.GridStrength, want.GridStrength) || !eqI(got.MilesPerHex, want.MilesPerHex) ||
				!eqI(got.MilesPerDay, want.MilesPerDay) || !eqB(got.Fog, want.Fog) || !eqS(got.Art, want.Art) || !eqS(got.PartyWho, want.PartyWho) {
				t.Errorf("SetSettings got %+v", got)
			}
		})
	}
}

func TestHexMapKind_ClearFogParty(t *testing.T) {
	svc, _, k := hexKit()
	road := 1
	svc.cells = []HexCellState{
		{Col: 1, Row: 1, Terrain: "forest", Road: &road, Name: "Keep", Notes: "old"},
		{Col: 2, Row: 1, Terrain: "hills", Road: &road},
	}
	svc.settings = HexSettings{Across: intp(20)}
	body := "clear 1,1\nclear road 2,1\nclear 3,3\nhide all\nreveal 1,1\nparty 2,1"
	r := hexRec(ActionUpdate, "Imix", "6 x 5", body)
	p := k.Plan(context.Background(), camp, owner, r)
	if p.Error != "" {
		t.Fatal(p.Error)
	}
	for _, want := range []string{"clears 3 hexes", "hides every hex from players", "reveals 1 hex to players", "walks the party to 2,1", "2 would change"} {
		if !strings.Contains(p.Summary, want) {
			t.Errorf("summary %q lacks %q", p.Summary, want)
		}
	}
	if err := k.Apply(context.Background(), camp, owner, r); err != nil {
		t.Fatal(err)
	}
	if len(svc.batches) != 1 || len(svc.batches[0]) != 2 {
		t.Fatalf("writes %+v, want the two stored hexes only (3,3 holds nothing)", svc.batches)
	}
	w1, w2 := svc.batches[0][0], svc.batches[0][1]
	if !w1.ClearLand || !w1.ClearRoad || !w1.ClearPlace || w1.Road != nil || w1.Terrain != "" {
		t.Errorf("1,1 write %+v, want everything cleared", w1)
	}
	if w2.ClearLand || !w2.ClearRoad || w2.Road != nil {
		t.Errorf("2,1 write %+v, want only the road cleared", w2)
	}
	if !svc.hideAll || len(svc.fog) != 1 || !svc.fog[0].Explored {
		t.Errorf("fog hideAll=%v fog=%+v", svc.hideAll, svc.fog)
	}
	if svc.party == nil || *svc.party != (hexsketch.Hex{Col: 2, Row: 1}) {
		t.Errorf("party %v", svc.party)
	}
}

func TestHexMapKind_ClearThenRoadReplacesStoredRoad(t *testing.T) {
	svc, _, k := hexKit()
	stored := 1 << 3
	svc.cells = []HexCellState{{Col: 1, Row: 1, Road: &stored}}
	if err := k.Apply(context.Background(), camp, owner, hexRec(ActionUpdate, "Imix", "6 x 5", "clear road 1,1\nroad 1,1 2,1")); err != nil {
		t.Fatal(err)
	}
	for _, w := range svc.batches[0] {
		if w.Col == 1 && w.Row == 1 && (w.Road == nil || *w.Road&stored != 0) {
			t.Errorf("1,1 road %v still carries the cleared exit", w.Road)
		}
	}
}

func TestHexMapWritesTheTileNamedOnALandLine(t *testing.T) {
	res := hexsketch.Parse("forest \"Fey ring\" 1,1\nforest 2,2", 6, 6)
	var tile, mix *HexWrite
	ws := writesFor(res.Cells, nil)
	for i := range ws {
		switch {
		case ws[i].Col == 1 && ws[i].Row == 1:
			tile = &ws[i]
		case ws[i].Col == 2 && ws[i].Row == 2:
			mix = &ws[i]
		}
	}
	if tile == nil || tile.Piece == nil || *tile.Piece != 16 || tile.Terrain != "forest" {
		t.Fatalf("named tile write = %+v", tile)
	}
	if mix == nil || mix.Piece != nil {
		t.Fatalf("land with no tile named must leave the piece alone: %+v", mix)
	}
}

func TestHexTilesLookupListsEachLandsTiles(t *testing.T) {
	run := &lookupRun{}
	all, err := run.hexTiles("")
	if err != nil || !strings.Contains(all.Text, "- forest: Mixed woods,") || !strings.Contains(all.Text, "Fey ring") || !strings.Contains(all.Text, "- desert:") {
		t.Fatalf("all tiles = %v %q", err, all.Text)
	}
	one, err := run.hexTiles("caverns")
	if err != nil || !strings.Contains(one.Text, "- cavern:") || strings.Contains(one.Text, "- forest:") {
		t.Fatalf("one land = %v %q", err, one.Text)
	}
	if _, err := run.hexTiles("moon"); err == nil {
		t.Fatal("an unknown land must be refused")
	}
}
