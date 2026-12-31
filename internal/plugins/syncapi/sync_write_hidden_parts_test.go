package syncapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/tags"
)

// A Scribe's own session reaches the sync API's page writes, so they must
// keep the hidden parts exactly as the web editor does: text with hidden
// parts is not overwritten, GM-only fields are neither changed nor cleared,
// and a Scribe cannot create hidden pages, pages in a Director-only category,
// or pages owned by another member.

const hiddenPartsSecretDoc = `<p>Open. <span data-secret="true">The duke is a vampire.</span></p>`

// hiddenPartsEntitySvc serves one page whose entry and player notes are
// locked when `locked` is set, and whose type 1 has a GM-only field.
type hiddenPartsEntitySvc struct {
	kept map[string]bool // pages whose layout keeps their text for the Director
	entities.EntityService
	locked  bool
	updates []entities.UpdateEntityInput
	patches []map[string]any
	created []entities.CreateEntityInput
}

func (s *hiddenPartsEntitySvc) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return s.kept
}

func (s *hiddenPartsEntitySvc) GetByID(_ context.Context, id string) (*entities.Entity, error) {
	e := &entities.Entity{ID: id, CampaignID: "camp-1", EntityTypeID: 1,
		FieldsData: map[string]any{"gm_notes": "secret", "notes": "plain"}}
	if s.locked {
		html := hiddenPartsSecretDoc
		e.EntryHTML, e.PlayerNotesHTML = &html, &html
	}
	return e, nil
}

func (s *hiddenPartsEntitySvc) CheckEntityAccess(_ context.Context, _ string, _ int, _ string) (*entities.EffectivePermission, error) {
	return &entities.EffectivePermission{CanView: true, CanEdit: true}, nil
}

func (s *hiddenPartsEntitySvc) GetEntityTypeByID(_ context.Context, id int) (*entities.EntityType, error) {
	et := &entities.EntityType{ID: id, CampaignID: "camp-1", Fields: []entities.FieldDefinition{
		{Key: "gm_notes", Label: "GM notes", Type: "text", GMOnly: true},
		{Key: "notes", Label: "Notes", Type: "text"},
	}}
	if id == 9 {
		preset := entities.PresetCategoryAdventures
		et.PresetCategory = &preset
	}
	return et, nil
}

func (s *hiddenPartsEntitySvc) HideUnviewableMentions(context.Context, string, int, string, ...*string) (int, error) {
	return 0, nil
}

func (s *hiddenPartsEntitySvc) Update(_ context.Context, id string, in entities.UpdateEntityInput) (*entities.Entity, error) {
	s.updates = append(s.updates, in)
	return &entities.Entity{ID: id, CampaignID: "camp-1", EntityTypeID: 1}, nil
}

func (s *hiddenPartsEntitySvc) MergeFields(_ context.Context, _ string, p map[string]any) error {
	s.patches = append(s.patches, p)
	return nil
}

func (s *hiddenPartsEntitySvc) Create(_ context.Context, campaignID, _ string, in entities.CreateEntityInput) (*entities.Entity, error) {
	s.created = append(s.created, in)
	return &entities.Entity{ID: "new", CampaignID: campaignID, EntityTypeID: in.EntityTypeID}, nil
}

func TestSyncUpdate_KeepsHiddenParts(t *testing.T) {
	cases := []struct {
		name       string
		role       campaigns.Role
		dmGranted  bool
		locked     bool
		fields     bool // call the dedicated fields route
		body       string
		want       int
		wantPatch  map[string]any // nil: not checked
		wantNoSave bool
	}{
		{"scribe replaces text with hidden parts", campaigns.RoleScribe, false, true, false, `{"entry_html":"x","entry":"{}"}`, http.StatusForbidden, nil, true},
		{"scribe replaces player notes with hidden parts", campaigns.RoleScribe, false, true, false, `{"player_notes":"x"}`, http.StatusForbidden, nil, true},
		{"scribe replaces plain text", campaigns.RoleScribe, false, false, false, `{"entry":"{}"}`, http.StatusOK, nil, false},
		{"scribe renames a page with hidden text", campaigns.RoleScribe, false, true, false, `{"name":"x"}`, http.StatusOK, nil, false},
		{"scribe patch cannot touch GM-only fields", campaigns.RoleScribe, false, false, false, `{"fields_data":{"gm_notes":null,"notes":"y"}}`, http.StatusOK, map[string]any{"notes": "y"}, false},
		{"scribe fields route cannot touch GM-only fields", campaigns.RoleScribe, false, false, true, `{"fields_data":{"gm_notes":null,"notes":"y"}}`, http.StatusOK, map[string]any{"notes": "y"}, false},
		{"co-DM replaces text with hidden parts", campaigns.RoleScribe, true, true, false, `{"entry":"{}"}`, http.StatusOK, nil, false},
		{"co-DM patches GM-only fields", campaigns.RoleScribe, true, false, true, `{"fields_data":{"gm_notes":"new"}}`, http.StatusOK, map[string]any{"gm_notes": "new"}, false},
		{"owner patches GM-only fields", campaigns.RoleOwner, false, false, false, `{"fields_data":{"gm_notes":null}}`, http.StatusOK, map[string]any{"gm_notes": nil}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ents := &hiddenPartsEntitySvc{locked: tc.locked}
			h := NewAPIHandler(&stubSyncSvcForRole{}, ents, gateCampaignSvc{role: tc.role, dmGranted: tc.dmGranted}, nil)
			c, _ := gateContext(http.MethodPut, tc.body)
			var err error
			if tc.fields {
				err = h.UpdateEntityFields(c)
			} else {
				err = h.UpdateEntity(c)
			}
			if got := gateStatus(err); got != tc.want {
				t.Fatalf("status = %d (err %v), want %d", got, err, tc.want)
			}
			if tc.wantNoSave && (len(ents.updates) > 0 || len(ents.patches) > 0) {
				t.Fatalf("refused request still wrote")
			}
			if tc.wantPatch != nil {
				if len(ents.patches) != 1 || len(ents.patches[0]) != len(tc.wantPatch) {
					t.Fatalf("merged patch = %v, want %v", ents.patches, tc.wantPatch)
				}
				for k, v := range tc.wantPatch {
					if got, ok := ents.patches[0][k]; !ok || got != v {
						t.Fatalf("merged patch = %v, want %v", ents.patches[0], tc.wantPatch)
					}
				}
			}
		})
	}
}

// createCampaignSvc adds the campaign read a Director's create makes for the
// default visibility.
type createCampaignSvc struct{ gateCampaignSvc }

func (createCampaignSvc) GetByID(context.Context, string) (*campaigns.Campaign, error) {
	return &campaigns.Campaign{ID: "camp-1"}, nil
}

func TestSyncCreate_FollowsWebRules(t *testing.T) {
	cases := []struct {
		name      string
		role      campaigns.Role
		dmGranted bool
		body      string
		want      int
	}{
		{"scribe creates a plain page", campaigns.RoleScribe, false, `{"name":"a","entity_type_id":1}`, http.StatusCreated},
		{"scribe creates a private page", campaigns.RoleScribe, false, `{"name":"a","entity_type_id":1,"is_private":true}`, http.StatusForbidden},
		{"scribe creates a public page explicitly", campaigns.RoleScribe, false, `{"name":"a","entity_type_id":1,"is_private":false}`, http.StatusCreated},
		{"scribe creates in the Director-only category", campaigns.RoleScribe, false, `{"name":"a","entity_type_id":9}`, http.StatusForbidden},
		{"scribe sets an owner", campaigns.RoleScribe, false, `{"name":"a","entity_type_id":1,"owner_user_id":"u-2"}`, http.StatusForbidden},
		{"co-DM creates a private page", campaigns.RoleScribe, true, `{"name":"a","entity_type_id":1,"is_private":true}`, http.StatusCreated},
		{"co-DM creates in the Director-only category", campaigns.RoleScribe, true, `{"name":"a","entity_type_id":9}`, http.StatusCreated},
		{"co-DM sets an owner", campaigns.RoleScribe, true, `{"name":"a","entity_type_id":1,"owner_user_id":"u-2"}`, http.StatusCreated},
		{"owner creates in the Director-only category", campaigns.RoleOwner, false, `{"name":"a","entity_type_id":9,"is_private":true}`, http.StatusCreated},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ents := &hiddenPartsEntitySvc{}
			h := NewAPIHandler(&stubSyncSvcForRole{}, ents, createCampaignSvc{gateCampaignSvc{role: tc.role, dmGranted: tc.dmGranted}}, nil)
			c, rec := gateContext(http.MethodPost, tc.body)
			err := h.CreateEntity(c)
			got := gateStatus(err)
			if err == nil {
				got = rec.Code
			}
			if got != tc.want {
				t.Fatalf("status = %d (err %v), want %d", got, err, tc.want)
			}
			if tc.want != http.StatusCreated && len(ents.created) > 0 {
				t.Fatal("refused request still created a page")
			}
		})
	}
}

type dmOnlyTagSvc struct {
	tags.TagService
	hidden  bool
	created []bool
	updates []tags.UpdateTagInput
	deleted bool
}

func (s *dmOnlyTagSvc) GetByID(_ context.Context, id int) (*tags.Tag, error) {
	return &tags.Tag{ID: id, CampaignID: "camp-1", Name: "Secret", DmOnly: s.hidden}, nil
}

func (s *dmOnlyTagSvc) Create(_ context.Context, _, name, _ string, dmOnly bool) (*tags.Tag, error) {
	s.created = append(s.created, dmOnly)
	return &tags.Tag{ID: 2, CampaignID: "camp-1", Name: name, DmOnly: dmOnly}, nil
}

func (s *dmOnlyTagSvc) Update(_ context.Context, id int, in tags.UpdateTagInput) (*tags.Tag, error) {
	s.updates = append(s.updates, in)
	return &tags.Tag{ID: id, CampaignID: "camp-1", Name: in.Name}, nil
}

func (s *dmOnlyTagSvc) Delete(context.Context, int) error {
	s.deleted = true
	return nil
}

func TestSyncTagWrites_DirectorOnlyTags(t *testing.T) {
	cases := []struct {
		name      string
		role      campaigns.Role
		dmGranted bool
		hidden    bool // the stored tag is Director-only
		op        string
		body      string
		want      int
	}{
		{"scribe creates a Director-only tag", campaigns.RoleScribe, false, false, "create", `{"name":"a","dm_only":true}`, http.StatusForbidden},
		{"scribe creates a public tag", campaigns.RoleScribe, false, false, "create", `{"name":"a"}`, http.StatusCreated},
		{"scribe updates a Director-only tag", campaigns.RoleScribe, false, true, "update", `{}`, http.StatusNotFound},
		{"scribe deletes a Director-only tag", campaigns.RoleScribe, false, true, "delete", ``, http.StatusNotFound},
		{"scribe makes a public tag Director-only", campaigns.RoleScribe, false, false, "update", `{"dm_only":true}`, http.StatusForbidden},
		{"scribe renames a public tag", campaigns.RoleScribe, false, false, "update", `{"name":"b"}`, http.StatusOK},
		{"co-DM creates a Director-only tag", campaigns.RoleScribe, true, false, "create", `{"name":"a","dm_only":true}`, http.StatusCreated},
		{"co-DM updates a Director-only tag", campaigns.RoleScribe, true, true, "update", `{"dm_only":false}`, http.StatusOK},
		{"owner deletes a Director-only tag", campaigns.RoleOwner, false, true, "delete", ``, http.StatusNoContent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &dmOnlyTagSvc{hidden: tc.hidden}
			h := NewTagAPIHandler(&stubSyncSvcForRole{}, svc, &hiddenPartsEntitySvc{}, gateCampaignSvc{role: tc.role, dmGranted: tc.dmGranted})
			method := map[string]string{"create": http.MethodPost, "update": http.MethodPut, "delete": http.MethodDelete}[tc.op]
			c, rec := gateContext(method, tc.body)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp-1"}, {Name: "tagId", Value: "1"}})
			var err error
			switch tc.op {
			case "create":
				err = h.CreateTag(c)
			case "update":
				err = h.UpdateTag(c)
			default:
				err = h.DeleteTag(c)
			}
			got := gateStatus(err)
			if err == nil {
				got = rec.Code
			}
			if got != tc.want {
				t.Fatalf("status = %d (err %v), want %d", got, err, tc.want)
			}
			if got >= 400 && (len(svc.created) > 0 || len(svc.updates) > 0 || svc.deleted) {
				t.Fatal("refused request still wrote")
			}
		})
	}
}
