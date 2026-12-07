package app

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"encoding/json"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

const (
	impOldPic  = "aaaaaaaa-0000-0000-0000-000000000001"
	impNewPic  = "bbbbbbbb-0000-0000-0000-000000000001"
	impLoop    = "dddddddd-0000-0000-0000-000000000004"
	impForeign = "cccccccc-0000-0000-0000-000000000002"
)

// An archived page's token keys are made safe for Create: the loop is always
// dropped (loops are not exported), pictures are remapped to the restored file
// or dropped, and bad values are dropped rather than failing the page.
func TestImportTokenFields(t *testing.T) {
	idMap := campaigns.NewIDMap("c")
	idMap.MediaIDs[impOldPic] = impNewPic
	framing := map[string]any{"v": 1.0, "frame": "fire"}
	tests := []struct {
		name        string
		in          map[string]any
		want        map[string]any
		wantDropped int
	}{
		{"remapped still and framed copy",
			map[string]any{"token_image": impOldPic, "framed_image": impOldPic, "token_motion": "still", "level": 2.0},
			map[string]any{"token_image": impNewPic, "framed_image": impNewPic, "token_motion": "still", "level": 2.0}, 0},
		{"the token's own picture remapped, or dropped when not restored",
			map[string]any{"token_source": impOldPic, "token_image": impForeign},
			map[string]any{"token_source": impNewPic}, 1},
		{"a look keeps its remapped pictures; a look whose picture did not come across is dropped",
			map[string]any{"token_looks": []any{
				map[string]any{"state": "s1", "name": "Wolf", "token_image": impOldPic, "token_source": impForeign},
				map[string]any{"state": "s2", "name": "Bat", "token_image": impForeign},
			}},
			map[string]any{"token_looks": []any{map[string]any{"state": "s1", "name": "Wolf", "token_image": impNewPic}}}, 2},
		{"a malformed or repeated look is dropped, not the page",
			map[string]any{"token_looks": []any{
				map[string]any{"state": "s1", "name": "Wolf", "token_image": impOldPic},
				map[string]any{"state": "s1", "name": "Again", "token_image": impOldPic},
				map[string]any{"state": "", "name": "No state", "token_image": impOldPic},
			}},
			map[string]any{"token_looks": []any{map[string]any{"state": "s1", "name": "Wolf", "token_image": impNewPic}}}, 2},
		{"looks that are not a list are dropped", map[string]any{"token_looks": "x"}, map[string]any{}, 1},
		{"loop dropped and motion set back to still",
			map[string]any{"token_image": impOldPic, "token_loop": impLoop, "token_motion": "moving"},
			map[string]any{"token_image": impNewPic, "token_motion": "still"}, 1},
		{"loop dropped, no motion written when there was none",
			map[string]any{"token_loop": impLoop}, map[string]any{}, 1},
		{"a file this import did not restore",
			map[string]any{"token_image": impForeign, "framed_image": impForeign, "name": "x"},
			map[string]any{"name": "x"}, 2},
		{"legacy free text in token_image",
			map[string]any{"token_image": "wolf.png"}, map[string]any{}, 1},
		{"a path or a link is not an id",
			map[string]any{"token_image": "/media/" + impOldPic}, map[string]any{}, 1},
		{"not a string", map[string]any{"token_image": 7.0}, map[string]any{}, 1},
		{"empty and null are kept as cleared",
			map[string]any{"token_image": "", "framed_image": nil}, map[string]any{"token_image": "", "framed_image": nil}, 0},
		{"bad motion dropped", map[string]any{"token_motion": "sideways"}, map[string]any{}, 0},
		{"bad framing dropped", map[string]any{"token_framing": "{}"}, map[string]any{}, 0},
		{"good framing kept", map[string]any{"token_framing": framing}, map[string]any{"token_framing": framing}, 0},
		{"no token keys", map[string]any{"a": 1.0}, map[string]any{"a": 1.0}, 0},
		{"nil map", nil, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := importTokenFields(tt.in, idMap)
			if got != tt.wantDropped {
				t.Errorf("dropped = %d, want %d", got, tt.wantDropped)
			}
			if tt.want != nil && !reflect.DeepEqual(tt.in, tt.want) {
				t.Errorf("fields = %v, want %v", tt.in, tt.want)
			}
		})
	}
}

// strictCreateSvc refuses a page the way the real service does for token keys
// it would not accept, so the test fails if the importer hands them over.
type strictCreateSvc struct {
	entities.EntityService
	created []entities.CreateEntityInput
}

func (s *strictCreateSvc) GetEntityTypes(context.Context, string) ([]entities.EntityType, error) {
	return nil, nil
}
func (s *strictCreateSvc) CreateEntityType(_ context.Context, _ string, in entities.CreateEntityTypeInput) (*entities.EntityType, error) {
	return &entities.EntityType{ID: 9, Name: in.Name}, nil
}
func (s *strictCreateSvc) RestoreEntityTypePlacement(context.Context, string, int, int, bool, bool) error {
	return nil
}
func (s *strictCreateSvc) Create(_ context.Context, campaignID, _ string, in entities.CreateEntityInput) (*entities.Entity, error) {
	if _, bad := in.FieldsData["token_loop"]; bad {
		return nil, errors.New("token_loop names no moving token")
	}
	if v, ok := in.FieldsData["token_image"].(string); ok && v != impNewPic {
		return nil, errors.New("token_image is not a picture of this campaign")
	}
	s.created = append(s.created, in)
	return &entities.Entity{ID: "new-" + in.Name, CampaignID: campaignID, Name: in.Name}, nil
}

// Importing a campaign whose creature pages carry token keys keeps every
// page: the loop and unrestorable pictures are dropped and counted, the rest
// of each page is kept.
func TestImportEntities_TokenKeysNeverFailAPage(t *testing.T) {
	raw := func(m map[string]any) json.RawMessage { b, _ := json.Marshal(m); return b }
	data := &campaigns.ExportEntityData{
		Types: []campaigns.ExportEntityType{{OriginalID: 1, Slug: "creature", Name: "Creature", NamePlural: "Creatures"}},
		Entities: []campaigns.ExportEntity{
			{OriginalID: "e1", EntityTypeSlug: "creature", Name: "Wolf", Slug: "wolf",
				FieldsData: raw(map[string]any{"token_image": impOldPic, "token_loop": impLoop, "token_motion": "moving", "level": 3})},
			{OriginalID: "e2", EntityTypeSlug: "creature", Name: "Bat", Slug: "bat",
				FieldsData: raw(map[string]any{"token_image": "bat.png", "framed_image": impForeign, "level": 1})},
		},
	}
	idMap := campaigns.NewIDMap("c")
	idMap.MediaIDs[impOldPic] = impNewPic
	svc := &strictCreateSvc{}
	report := campaigns.NewImportReport()
	a := &entityImportAdapter{entitySvc: svc}
	if err := a.ImportEntities(context.Background(), "c", "u", data, idMap, report); err != nil {
		t.Fatal(err)
	}
	if len(svc.created) != 2 {
		t.Fatalf("created %d pages, want both (failures: %v)", len(svc.created), report.Failures())
	}
	wolf := svc.created[0].FieldsData
	if wolf["token_image"] != impNewPic || wolf["token_motion"] != "still" || wolf["level"] != float64(3) {
		t.Errorf("wolf fields = %v", wolf)
	}
	if _, has := wolf["token_loop"]; has {
		t.Error("the moving token was handed to Create")
	}
	bat := svc.created[1].FieldsData
	if _, has := bat["token_image"]; has || bat["level"] != float64(1) {
		t.Errorf("bat fields = %v", bat)
	}
	if report.Count() != 3 {
		t.Errorf("report counts %d dropped token keys, want 3 (the wolf's loop, the bat's two pictures): %v", report.Count(), report.Failures())
	}
}
