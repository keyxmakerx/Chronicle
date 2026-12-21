package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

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
