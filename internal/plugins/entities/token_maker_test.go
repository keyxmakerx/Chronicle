package entities

import "testing"

func TestTakesToken(t *testing.T) {
	str := func(s string) *string { return &s }
	no := false
	path := "/media/pic.png"
	declared := &EntityType{Slug: "drawsteel-creature", Fields: []FieldDefinition{{Key: TokenFieldKey}}}
	tests := []struct {
		name string
		et   *EntityType
		over *FieldOverrides
		want bool
	}{
		{"type declares the field", declared, nil, true},
		{"plain character type", &EntityType{Slug: "character"}, nil, true},
		{"npc type", &EntityType{Slug: "npcs"}, nil, true},
		{"monster type", &EntityType{Slug: "homebrew-monster"}, nil, true},
		{"creature preset", &EntityType{Slug: "beasts", PresetCategory: str("creature")}, nil, true},
		{"claimable type of any name", &EntityType{Slug: "pets", Claimable: boolPtr(true)}, nil, true},
		{"character type made unclaimable still a character", &EntityType{Slug: "character", Claimable: &no}, nil, true},
		{"location", &EntityType{Slug: "location"}, nil, false},
		{"item", &EntityType{Slug: "item"}, nil, false},
		{"no type", nil, nil, false},
		{"location with the field added on the page", &EntityType{Slug: "location"}, &FieldOverrides{Added: []FieldDefinition{{Key: TokenFieldKey}}}, true},
		{"character with the field hidden on the page", &EntityType{Slug: "character"}, &FieldOverrides{Hidden: []string{TokenFieldKey}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &Entity{ImagePath: &path, FieldOverrides: tt.over}
			if got := takesToken(tt.et, e); got != tt.want {
				t.Errorf("takesToken = %v, want %v", got, tt.want)
			}
			if got := showsTokenMaker(tt.et, e); got != tt.want {
				t.Errorf("showsTokenMaker = %v, want %v", got, tt.want)
			}
		})
	}
	if showsTokenMaker(&EntityType{Slug: "character"}, &Entity{}) {
		t.Error("a page without a picture offers Make token")
	}
}

func TestHasToken(t *testing.T) {
	tests := []struct {
		name string
		e    *Entity
		want bool
	}{
		{"no page", nil, false},
		{"no fields", &Entity{}, false},
		{"blank token", &Entity{FieldsData: map[string]any{TokenFieldKey: "  "}}, false},
		{"not a string", &Entity{FieldsData: map[string]any{TokenFieldKey: 12}}, false},
		{"a token", &Entity{FieldsData: map[string]any{TokenFieldKey: "media-1"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasToken(tt.e); got != tt.want {
				t.Errorf("hasToken() = %v, want %v", got, tt.want)
			}
		})
	}
}
