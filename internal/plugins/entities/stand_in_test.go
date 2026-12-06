package entities

import (
	"reflect"
	"strings"
	"testing"
)

func TestStandInOf(t *testing.T) {
	tests := []struct {
		name string
		tags []EntityTagInfo
		want *StandIn
	}{
		{"no tags", nil, nil},
		{"no tag has a picture", []EntityTagInfo{{Name: "Saltreach"}}, nil},
		{"the first tag with a picture wins", []EntityTagInfo{{Name: "Saltreach"}, {Name: "Guard", ImagePath: "g"}, {Name: "Soldier", ImagePath: "s"}, {Name: "Veteran", ImagePath: "v"}},
			&StandIn{ImagePath: "g", Tag: "Guard", Others: []string{"Soldier", "Veteran"}}},
		{"one picture, no others", []EntityTagInfo{{Name: "Townsfolk", ImagePath: "t"}}, &StandIn{ImagePath: "t", Tag: "Townsfolk"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StandInOf(tt.tags); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("StandInOf = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestStandInWarning(t *testing.T) {
	one := standInWarning(&StandIn{Tag: "Guard", Others: []string{"Soldier"}})
	two := standInWarning(&StandIn{Tag: "Guard", Others: []string{"Soldier", "Veteran"}})
	if !strings.Contains(one, "Also has a picture: Soldier.") || !strings.Contains(two, "Also have a picture: Soldier, Veteran.") {
		t.Errorf("warnings = %q / %q", one, two)
	}
}

func TestLayoutHasBlock(t *testing.T) {
	plain := DefaultLayout()
	if layoutHasBlock(plain, "tags") {
		t.Fatal("the default layout has no tags block")
	}
	if !layoutHasBlock(NewCategoryLayout(), "tags") {
		t.Fatal("a new category's layout has tags")
	}
	nested := EntityTypeLayout{Rows: []TemplateRow{{Columns: []TemplateColumn{{Blocks: []TemplateBlock{
		{ID: "t", Type: "tabs", Config: map[string]any{"tabs": []any{map[string]any{"blocks": []any{map[string]any{"id": "x", "type": "tags"}}}}}},
	}}}}}}
	if !layoutHasBlock(nested, "tags") {
		t.Fatal("a tags block inside tabs counts")
	}
}

func TestPageHasPicture(t *testing.T) {
	empty, set := "", "id"
	for _, tt := range []struct {
		e    *Entity
		want bool
	}{{nil, false}, {&Entity{}, false}, {&Entity{ImagePath: &empty}, false}, {&Entity{ImagePath: &set}, true}} {
		if got := tt.e.HasPicture(); got != tt.want {
			t.Errorf("HasPicture(%+v) = %v", tt.e, got)
		}
	}
}
