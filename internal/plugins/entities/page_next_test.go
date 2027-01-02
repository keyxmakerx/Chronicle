package entities

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

func TestMenuOrder(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2026, 1, n, 0, 0, 0, 0, time.UTC) }
	page := func(id, name string, sort, d int) menuRow {
		return menuRow{ID: id, Name: name, SortOrder: sort, Created: day(d)}
	}
	under := func(m menuRow, parent string) menuRow { m.ParentID = &parent; return m }
	filed := func(m menuRow, folder string) menuRow { m.ParentNodeID = &folder; return m }
	abc := []menuRow{page("a", "ash", 2, 1), page("b", "Birch", 0, 3), page("c", "cedar", 1, 2)}
	tests := []struct {
		name    string
		pages   []menuRow
		folders []SidebarNode
		orders  map[string]string
		pins    map[string]int
		want    string
	}{
		{name: "A to Z, whatever the case", pages: abc, want: "a b c"},
		{name: "by hand", pages: abc, orders: map[string]string{"category:7": OrderHand}, want: "b c a"},
		{name: "newest first", pages: abc, orders: map[string]string{"category:7": OrderNew}, want: "b c a"},
		{name: "pinned pages lead", pages: abc, pins: map[string]int{"c": 0, "b": 4}, want: "c b a"},
		{name: "folders before loose pages, in their own order",
			pages:   []menuRow{abc[0], filed(page("x", "x", 1, 1), "f"), filed(page("y", "y", 0, 1), "f")},
			folders: []SidebarNode{{ID: "f", Name: "zebra"}}, orders: map[string]string{"folder:f": OrderHand}, want: "y x a"},
		{name: "a folder in a folder",
			pages:   []menuRow{filed(page("x", "x", 0, 1), "g"), filed(page("w", "a", 0, 1), "f")},
			folders: []SidebarNode{{ID: "f", Name: "f"}, {ID: "g", Name: "g", ParentID: strPtr("f")}}, want: "x w"},
		{name: "a page's own pages follow it", pages: []menuRow{abc[0], abc[1], under(page("s", "z", 0, 1), "a")}, want: "a s b"},
		{name: "a page under one that isn't listed stands on its own", pages: []menuRow{under(abc[1], "hidden"), abc[0]}, want: "a b"},
		{name: "pages that hold each other are left out, not walked forever",
			pages: []menuRow{under(page("p", "p", 0, 1), "q"), under(page("q", "q", 0, 1), "p"), abc[0]}, want: "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Join(menuOrder(tt.pages, tt.folders, tt.orders, tt.pins, 7), " "); got != tt.want {
				t.Errorf("order = %q, want %q", got, tt.want)
			}
		})
	}
}

type menuRowStub []menuRow

func (s menuRowStub) MenuRows(context.Context, string, []int, int, string) ([]menuRow, error) {
	return slices.Clone(s), nil
}

type nextSvc struct{ lineSvc }

func (s *nextSvc) GetEntityTypeByID(_ context.Context, id int) (*EntityType, error) {
	return &EntityType{ID: id, CampaignID: "c", Name: "Lore", NamePlural: "Lore"}, nil
}

func (s *nextSvc) GetEntityTypes(context.Context, string) ([]EntityType, error) { return nil, nil }

func (s *nextSvc) GetByID(_ context.Context, id string) (*Entity, error) {
	return &Entity{ID: id, CampaignID: "c", EntityTypeID: 1, Name: "Page " + id, EntryHTML: strPtr("<p>Words of " + id + ".</p>")}, nil
}

// A page the reader can't open is stepped over, and nothing on the block says
// it was there.
func TestWhatsNext_StepsOverWhatTheReaderCantOpen(t *testing.T) {
	rows := menuRowStub{{ID: "a", Name: "a"}, {ID: "b", Name: "b"}, {ID: "c", Name: "c"}, {ID: "d", Name: "d"}}
	tests := []struct {
		name          string
		open          string // ids whose own address would open
		menuHidden    string // the campaign's sidebar settings
		role          campaigns.Role
		at            string
		before, after string
	}{
		{name: "both sides", open: "abcd", role: campaigns.RolePlayer, at: "b", before: "Page a", after: "Page c"},
		{name: "a page that won't open", open: "abd", role: campaigns.RolePlayer, at: "b", before: "Page a", after: "Page d"},
		{name: "the last one a player may read is the last", open: "ab", role: campaigns.RolePlayer, at: "b", before: "Page a"},
		{name: "a page left out of the players' menu", open: "abcd", menuHidden: `{"hidden_entity_ids":["c"]}`, role: campaigns.RolePlayer, at: "b", before: "Page a", after: "Page d"},
		{name: "which the owner still steps to", open: "abcd", menuHidden: `{"hidden_entity_ids":["c"]}`, role: campaigns.RoleOwner, at: "b", before: "Page a", after: "Page c"},
		{name: "a page not in the menu has no neighbours", open: "abcd", role: campaigns.RolePlayer, at: "x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &nextSvc{lineSvc{open: map[string]bool{}}}
			for _, r := range tt.open {
				svc.open[string(r)] = true
			}
			h := NewHandler(svc)
			h.SetMenuRows(rows)
			cc := lineCtx(tt.role)
			cc.Campaign.SidebarConfig = tt.menuHidden
			before, next, category, err := h.whatsNext(context.Background(), cc, "u", &Entity{ID: tt.at, CampaignID: "c", EntityTypeID: 1})
			if err != nil {
				t.Fatal(err)
			}
			name := func(p *nextPage) string {
				if p == nil {
					return ""
				}
				return p.Name
			}
			if name(before) != tt.before || name(next) != tt.after {
				t.Errorf("got %q and %q, want %q and %q", name(before), name(next), tt.before, tt.after)
			}
			var buf bytes.Buffer
			if err := whatsNext(before, next, category).Render(context.Background(), &buf); err != nil {
				t.Fatal(err)
			}
			if tt.before+tt.after == "" && strings.TrimSpace(buf.String()) != "" {
				t.Errorf("a page with no neighbours draws %q", buf.String())
			}
			if tt.after != "" && !strings.Contains(buf.String(), "Words of "+strings.TrimPrefix(tt.after, "Page ")) {
				t.Errorf("the next page's first line is missing: %s", buf.String())
			}
		})
	}
}
