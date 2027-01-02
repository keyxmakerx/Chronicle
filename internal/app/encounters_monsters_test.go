package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

type monsterListRepo struct {
	syncapi.FoundryMonsterRepository
	list *syncapi.FoundryMonsterList
}

func (r monsterListRepo) Get(context.Context, string) (*syncapi.FoundryMonsterList, error) {
	return r.list, nil
}

// A world actor wins over a compendium entry of the same name, because
// Foundry places it first, whichever order the report has them in.
func TestEncountersMonsterAdapter(t *testing.T) {
	a := encountersMonsterAdapter{repo: monsterListRepo{list: &syncapi.FoundryMonsterList{Monsters: []syncapi.FoundryMonster{
		{Name: "Human Brawler", Pack: "Monsters", EV: "6"},
		{Name: "Human Brawler", EV: "7"},
		{Name: "Human Brawler", Pack: "Other", EV: "8"},
		{Name: "Human Raider", Pack: "Monsters", Organization: "Minion", EV: "3"},
		{Name: "Ogre", EV: "20"},
	}}}}
	got, err := a.Monsters(context.Background(), "c1", []string{"Human Brawler ", "human raider", "Nobody"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["human brawler"].EV != "7" || got["human raider"].Organization != "Minion" {
		t.Errorf("got %v", got)
	}
	if got, err := (encountersMonsterAdapter{repo: monsterListRepo{}}).Monsters(context.Background(), "c1", []string{"Ogre"}); err != nil || len(got) != 0 {
		t.Errorf("with no report: %v, %v", got, err)
	}
}
