package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
)

// Each page keeps details on its own side of a relation. Whichever page is
// exported first, the other's details arrive on a row the import has already
// made as a mirror, so one of the two fails if mirrors are not filled in.
func TestCampaignExportImport_RelationDetails_DBRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	h := newRoundTripHarness(t)
	ctx := context.Background()
	owner := h.newUser("owner")
	src, _ := h.sourceWithPlayerCharacter(owner)
	page := func(name string) string {
		e, err := h.entities.Create(ctx, src.ID, owner, entities.CreateEntityInput{Name: name, EntityTypeID: h.typeID(src.ID, "item")})
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		return e.ID
	}
	shop, rope := page("Shop"), page("Rope")
	relSvc := relations.NewRelationService(relations.NewRelationRepository(h.db))
	for _, r := range []struct{ from, to, kind, back, meta string }{
		{shop, rope, "sells", "sold by", `{"price":5,"quantity":3}`},
		{rope, shop, "stored in", "stores", `{"shelf":2}`},
	} {
		if _, err := relSvc.Create(ctx, src.ID, r.from, r.to, r.kind, r.back, owner, json.RawMessage(r.meta)); err != nil {
			t.Fatalf("create relation %s: %v", r.kind, err)
		}
	}

	newID, body := h.importBlob(h.newUser("importer"), "campaign.zip", h.exportZip(src, owner))
	if strings.Contains(body, "could not be restored") {
		t.Errorf("import reported a loss: %s", body)
	}
	var rows int
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM entity_relations WHERE campaign_id = ?`, newID).Scan(&rows); err != nil || rows != 4 {
		t.Errorf("imported relation rows = %d (err %v), want 4", rows, err)
	}
	for kind, path := range map[string]string{"sells": "$.price", "stored in": "$.shelf"} {
		var got *string
		if err := h.db.QueryRow(`SELECT JSON_VALUE(metadata, ?) FROM entity_relations WHERE campaign_id = ? AND relation_type = ?`, path, newID, kind).Scan(&got); err != nil {
			t.Fatalf("read %q: %v", kind, err)
		}
		if got == nil {
			t.Errorf("%q lost its details in the round trip", kind)
		}
	}
}

// The two sides of a relation can differ in who sees them. The mirror takes
// the setting of whichever side is imported first, so a GM-only side's
// details must not be filled into a mirror that players can see.
func TestImportRelations_GMOnlyDetailsStayOffVisibleRow_DB(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test requires a database; skipped under -short")
	}
	for _, tt := range []struct {
		name        string
		firstGMOnly bool
		wantDetails bool
	}{
		{"visible mirror refuses GM-only details", false, false},
		{"GM-only mirror takes them", true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newRoundTripHarness(t)
			ctx := context.Background()
			owner := h.newUser("owner")
			src, _ := h.sourceWithPlayerCharacter(owner)
			ids := map[string]string{}
			for _, name := range []string{"Shop", "Rope"} {
				e, err := h.entities.Create(ctx, src.ID, owner, entities.CreateEntityInput{Name: name, EntityTypeID: h.typeID(src.ID, "item")})
				if err != nil {
					t.Fatalf("create %s: %v", name, err)
				}
				ids[name] = e.ID
			}
			relSvc := relations.NewRelationService(relations.NewRelationRepository(h.db))
			if _, err := relSvc.Create(ctx, src.ID, ids["Rope"], ids["Shop"], "sold by", "sells", owner, nil, tt.firstGMOnly); err != nil {
				t.Fatalf("create first side: %v", err)
			}
			a := &entityImportAdapter{relationSvc: relSvc}
			err := a.fillMirroredRelation(ctx, src.ID, ids["Shop"], ids["Rope"], campaigns.ExportRelation{
				RelationType: "sells", ReverseRelationType: "sold by", DmOnly: true, Metadata: json.RawMessage(`{"price":5}`),
			})
			if (err == nil) != tt.wantDetails {
				t.Errorf("fillMirroredRelation error = %v, want filled = %v", err, tt.wantDetails)
			}
			var got *string
			if err := h.db.QueryRow(`SELECT JSON_VALUE(metadata, '$.price') FROM entity_relations WHERE campaign_id = ? AND relation_type = 'sells'`, src.ID).Scan(&got); err != nil {
				t.Fatalf("read the standing row: %v", err)
			}
			if (got != nil) != tt.wantDetails {
				t.Errorf("details on the standing row = %v, want filled = %v", got, tt.wantDetails)
			}
		})
	}
}
