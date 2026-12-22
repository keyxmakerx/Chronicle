package importer

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

type categoryCounter struct {
	EntityCreator
	made int
}

func (c *categoryCounter) CreateEntityType(context.Context, string, entities.CreateEntityTypeInput) (*entities.EntityType, error) {
	c.made++
	return &entities.EntityType{ID: 9}, nil
}

// Only an add can bring a new category with it.
func TestNewCategoryOnlyForAdds(t *testing.T) {
	for _, tt := range []struct {
		action string
		want   bool
	}{{ActionCreate, true}, {ActionUpdate, false}, {ActionDelete, false}} {
		t.Run(tt.action, func(t *testing.T) {
			cls, err := NewClassifier(&stubLookup{}, "c").ClassifyAll(context.Background(), []ParsedPage{{
				Name: "Lyra", FrontMatter: FrontMatter{Name: "Lyra", Type: "starship", Action: tt.action}, Status: StatusNew,
			}})
			if err != nil {
				t.Fatal(err)
			}
			if cls[0].IsNewCategory != tt.want {
				t.Errorf("IsNewCategory = %v, want %v", cls[0].IsNewCategory, tt.want)
			}
			creator := &categoryCounter{}
			(&Committer{creator: creator}).createNewCategories(context.Background(), "c",
				[]RowDecision{{Include: true, Action: tt.action, CategorySpec: "new:starship"}})
			if got := creator.made == 1; got != tt.want {
				t.Errorf("category made = %v, want %v", got, tt.want)
			}
		})
	}
}
