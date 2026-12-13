package questions

import (
	"context"
	"errors"
	"time"

	"github.com/keyxmakerx/chronicle/internal/systems"
)

// memRepo is an in-memory Repository with the same version rules as SQL.
type memRepo struct {
	rows  map[string]Row
	order []string
}

func newMemRepo() *memRepo { return &memRepo{rows: map[string]Row{}} }

func (m *memRepo) ListForPage(_ context.Context, campaignID, entityID string) ([]Row, error) {
	var out []Row
	for _, id := range m.order {
		if r, ok := m.rows[id]; ok && r.CampaignID == campaignID && r.EntityID == entityID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memRepo) Get(_ context.Context, campaignID, id string) (Row, bool, error) {
	r, ok := m.rows[id]
	if !ok || r.CampaignID != campaignID {
		return Row{}, false, nil
	}
	return r, true, nil
}

func (m *memRepo) Create(_ context.Context, r Row, _ string) error {
	r.Version = 1
	r.UpdatedAt = time.Now()
	m.rows[r.ID] = r
	m.order = append(m.order, r.ID)
	return nil
}

func (m *memRepo) Update(_ context.Context, campaignID, id, name string, shown bool, data []byte, expected int, _ string) (bool, error) {
	r, ok := m.rows[id]
	if !ok || r.CampaignID != campaignID || r.Version != expected {
		return false, nil
	}
	r.Name, r.Shown, r.Data, r.Version = name, shown, data, r.Version+1
	m.rows[id] = r
	return true, nil
}

func (m *memRepo) Delete(_ context.Context, campaignID, id string) (bool, error) {
	r, ok := m.rows[id]
	if !ok || r.CampaignID != campaignID {
		return false, nil
	}
	delete(m.rows, id)
	return true, nil
}

// fakePages is a PageDirectory for campaign c1.
type fakePages struct {
	hidden   map[string]bool
	readOnly map[string]bool
}

func newFakePages() *fakePages {
	return &fakePages{hidden: map[string]bool{"secret": true}, readOnly: map[string]bool{}}
}

func (f *fakePages) Access(_ context.Context, campaignID, entityID string, _ Viewer) (PageAccess, error) {
	if campaignID != "c1" || (entityID != "page1" && entityID != "page2" && entityID != "secret") {
		return PageAccess{}, nil
	}
	view := !f.hidden[entityID]
	return PageAccess{Exists: true, CanView: view, CanEdit: view && !f.readOnly[entityID]}, nil
}

// fakeCal answers a fixed date label, none, or an error.
type fakeCal struct {
	ok  bool
	err error
}

func (f fakeCal) Today(context.Context, string) (string, bool, error) {
	if f.err != nil {
		return "", false, f.err
	}
	return "14 Sanguin 812", f.ok, nil
}

var errCalendar = errors.New("calendar down")

// fakeHeroes lets a player roll for the heroes they claimed and the DM for
// every hero.
type fakeHeroes struct{ claimed map[string][]Hero }

func (f fakeHeroes) Heroes(_ context.Context, _ string, v Viewer) ([]Hero, error) {
	if v.IsDM() {
		return []Hero{{ID: "h-saat", Name: "Saatraaol"}, {ID: "h-vel", Name: "Velka"}}, nil
	}
	return f.claimed[v.UserID], nil
}

// fakeSheets keeps each hero's reason and skills.
type fakeSheets struct {
	stat   map[string]int
	skills map[string][]string
}

func (f fakeSheets) Stat(_ context.Context, _, id, _ string) (int, bool, error) {
	n, ok := f.stat[id]
	return n, ok, nil
}

func (f fakeSheets) Skills(_ context.Context, _, id string) ([]string, bool, error) {
	s := f.skills[id]
	return s, len(s) > 0, nil
}

// fakeRules is a system with a tests block: skill +2, two difficulties and
// natural 19 and 20 as criticals.
type fakeRules struct{ plain bool }

func (f fakeRules) CraftingRules(context.Context, string) (systems.CraftingRules, string) {
	r := systems.DefaultCraftingRules()
	r.Characteristics = []systems.CraftingStat{{Key: "reason", Label: "Reason"}, {Key: "might", Label: "Might"}}
	if !f.plain {
		r.Tests = &systems.TestRules{Skill: 2, Critical: []int{19, 20}, Difficulties: []systems.TestDifficulty{
			{Key: "hard", Label: "Hard", Outcomes: [3]string{systems.TestFailCost, systems.TestSuccessCost, systems.TestSuccess}},
			{Key: "easy", Label: "Easy", Outcomes: [3]string{systems.TestFail, systems.TestSuccess, systems.TestSuccessReward}},
		}}
	}
	return r, "Test system"
}
