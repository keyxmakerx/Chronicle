package entities

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/changesource"
)

// memVersions keeps a page's history rows in memory: the four calls a save
// makes. Anything else panics through the nil embedded interface.
type memVersions struct {
	PageSafetyRepository
	rows []EntityVersion
}

func (m *memVersions) LatestVersion(context.Context, string) (*EntityVersion, error) {
	if len(m.rows) == 0 {
		return nil, nil
	}
	v := m.rows[len(m.rows)-1]
	return &v, nil
}
func (m *memVersions) InsertVersion(_ context.Context, v *EntityVersion) error {
	m.rows = append(m.rows, *v)
	return nil
}
func (m *memVersions) ReplaceVersionContent(_ context.Context, v *EntityVersion) error {
	m.rows[len(m.rows)-1] = *v
	return nil
}
func (m *memVersions) PruneVersions(context.Context, string, int) error { return nil }

// A change the owner's AI made is its own row under the owner, never folded
// into the owner's hand edit just before or after it.
func TestRecordVersion_AIChangeIsItsOwnRow(t *testing.T) {
	m := &memVersions{}
	s := &entityService{safety: m}
	me := "u-me"
	page := func(entry string) *Entity { return &Entity{ID: "p1", Name: "Inn", Entry: &entry} }
	hand := WithActor(context.Background(), me)
	ai := WithActor(changesource.With(context.Background(), changesource.Source{Kind: changesource.KindAI, UserID: me}), me)

	s.recordVersion(hand, page("a"), page("b"), VersionEdit)
	s.recordVersion(ai, page("b"), page("c"), VersionEdit)
	s.recordVersion(hand, page("c"), page("d"), VersionEdit)
	kinds := []string{}
	for _, r := range m.rows {
		kinds = append(kinds, r.Kind)
	}
	want := []string{VersionBaseline, VersionEdit, VersionAI, VersionEdit}
	if len(kinds) != len(want) {
		t.Fatalf("rows = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("rows = %v, want %v", kinds, want)
		}
	}
	if u := m.rows[2].UserID; u == nil || *u != me {
		t.Errorf("the AI row's author = %v, want %s", u, me)
	}
	d := HistoryPanelData{ViewerID: me, Roles: map[string]string{"u-sam": "co-DM"}}
	if got := versionAuthor(VersionView{EntityVersion: m.rows[2]}, d); got != "You, with AI" {
		t.Errorf("author = %q", got)
	}
	sam := "u-sam"
	if got := versionAuthor(VersionView{EntityVersion: EntityVersion{UserID: &sam, UserName: "Sam", Kind: VersionAI}}, d); got != "Sam (co-DM), with AI" {
		t.Errorf("author = %q", got)
	}
}
