package aiexport

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
)

// A player's export leaves out what a hero carries when the hero's layout
// keeps it, and keeps the hero's other links; the Director's has all of it.
func TestGenerate_ItemsKeptByLayout(t *testing.T) {
	for _, tt := range []struct {
		name string
		mode PrivacyMode
		kept bool
		want bool
	}{{"player, kept", PrivacyModeSafe, true, false}, {"player, shown", PrivacyModeSafe, false, true}, {"director, kept", PrivacyModeEverything, true, true}} {
		t.Run(tt.name, func(t *testing.T) {
			svc := NewService(
				&stubEntityLister{kept: map[string]bool{"hero": tt.kept},
					ents:  []entities.Entity{{ID: "hero", Name: "Vale", EntityTypeID: 1}, {ID: "item", Name: "Lodestone", EntityTypeID: 1}},
					types: []entities.EntityType{{ID: 1, Name: "Page", NamePlural: "Pages"}}},
				nil, nil, nil, nil,
				&stubRelationLister{byEntity: map[string][]relations.Relation{"hero": {
					{SourceEntityID: "hero", TargetEntityID: "item", TargetEntityName: "Lodestone", RelationType: relations.HasItem},
					{SourceEntityID: "hero", TargetEntityID: "item", TargetEntityName: "Lodestone", RelationType: "made by"},
				}}}, nil)
			got, err := svc.Generate(context.Background(), "Ashfall", "owner-1", "camp-1", Options{Privacy: tt.mode})
			if err != nil {
				t.Fatal(err)
			}
			if has := strings.Contains(got, relations.HasItem); has != tt.want {
				t.Errorf("carried item in the export = %v, want %v\n%s", has, tt.want, got)
			}
			if !strings.Contains(got, "made by") {
				t.Error("another link was dropped")
			}
		})
	}
}
