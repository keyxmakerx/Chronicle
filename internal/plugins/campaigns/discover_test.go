package campaigns

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type fakePublicWorlds struct {
	list  []Campaign
	limit int
	err   error
}

func (f *fakePublicWorlds) ListPublic(_ context.Context, limit int) ([]Campaign, error) {
	f.limit = limit
	return append([]Campaign(nil), f.list...), f.err
}

type fakeVisitorPages struct {
	changed map[string]time.Time
	pages   map[string][]DiscoverPage
	err     error
	asked   []string
}

func (f *fakeVisitorPages) LastChanged(context.Context, []string) (map[string]time.Time, error) {
	return f.changed, f.err
}

func (f *fakeVisitorPages) Newest(_ context.Context, id string, _ int) ([]DiscoverPage, error) {
	f.asked = append(f.asked, id)
	return f.pages[id], f.err
}

func discoverNames(list []Campaign) string {
	var names []string
	for _, c := range list {
		names = append(names, c.Name)
	}
	return strings.Join(names, " ")
}

// The world whose readable pages changed last leads, whatever was last edited
// in anyone's settings, and a world with nothing to read never does while
// another has something.
func TestBuildDiscover(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 1, h, 0, 0, 0, time.UTC) }
	worlds := []Campaign{{ID: "a", Name: "Empty"}, {ID: "b", Name: "Older"}, {ID: "c", Name: "Newer"}, {ID: "d", Name: "Bare"}}
	var many []Campaign
	for i := 0; i < 40; i++ {
		many = append(many, Campaign{ID: fmt.Sprint(i), Name: fmt.Sprint(i)})
	}
	for _, tc := range []struct {
		name         string
		list         []Campaign
		listErr, err error
		changed      map[string]time.Time
		wantLead     string
		wantMore     string
		wantAll      int
	}{
		{name: "pages decide", list: worlds, changed: map[string]time.Time{"b": at(1), "c": at(5)}, wantLead: "Newer", wantMore: "Older Empty Bare", wantAll: 4},
		{name: "nobody has a page", list: worlds, wantLead: "Empty", wantMore: "Older Newer Bare", wantAll: 4},
		{name: "pages can't be read", list: worlds, err: errors.New("down"), wantLead: "Empty", wantMore: "Older Newer Bare", wantAll: 4},
		{name: "one world", list: worlds[:1], wantLead: "Empty", wantAll: 1},
		{name: "no worlds"},
		{name: "worlds can't be read", listErr: errors.New("down")},
		{name: "a busy world past the first page of settings", list: many, changed: map[string]time.Time{"39": at(3)}, wantLead: "39", wantAll: discoverWorlds},
	} {
		t.Run(tc.name, func(t *testing.T) {
			list := &fakePublicWorlds{list: tc.list, err: tc.listErr}
			pages := &fakeVisitorPages{changed: tc.changed, err: tc.err}
			v := BuildDiscover(context.Background(), list, pages)
			if got := len(v.worlds()); got != tc.wantAll {
				t.Fatalf("worlds = %d, want %d", got, tc.wantAll)
			}
			if list.limit > 50 {
				t.Errorf("asked for %d worlds; the service answers more than 50 with 12", list.limit)
			}
			if tc.wantLead == "" {
				if v.Lead != nil || len(pages.asked) > 0 {
					t.Fatalf("a site with no public world leads with %v", v.Lead)
				}
				return
			}
			if v.Lead.Name != tc.wantLead {
				t.Errorf("lead = %q, want %q", v.Lead.Name, tc.wantLead)
			}
			if tc.wantMore != "" && discoverNames(v.More) != tc.wantMore {
				t.Errorf("more = %q, want %q", discoverNames(v.More), tc.wantMore)
			}
			if len(pages.asked) != 1 || pages.asked[0] != v.Lead.ID {
				t.Errorf("pages read for %v, want only the lead's", pages.asked)
			}
		})
	}
}

// Discover draws the leading world with its pages and the rest as cards, each
// in its own look, and says nothing about the people in them.
func TestDiscoverWorlds(t *testing.T) {
	desc, cover := "Islands that owe a debt.", "cover-1"
	lead := Campaign{ID: "c-1", Name: "The Ember Coast", IsPublic: true, Description: &desc, BackdropPath: &cover,
		Settings: `{"accent_color":"#b45309","appearance":{"heading_font":"cinzel"}}`}
	other := Campaign{ID: "c-2", Name: "Night Trains", IsPublic: true, Settings: `{"accent_color":"#7c3aed"}`}
	v := DiscoverView{Lead: &lead, More: []Campaign{other}, Pages: []DiscoverPage{
		{ID: "e-1", Name: "Cinder <Quay>", Kind: "Location", Line: "Every boat pays."},
		{ID: "e-2", Name: "The Debt", Kind: "Lore"},
	}}
	html := renderCard(t, DiscoverBand(v)) + renderCard(t, DiscoverWorlds(v))
	cut := strings.Index(html, "More worlds")
	if cut < 0 {
		t.Fatal("the other worlds have no heading")
	}
	first, rest := html[:cut], html[cut:]
	for _, want := range []string{
		"/media/cover-1", ">The Ember Coast</a>", ">Islands that owe a debt.<", "Start reading", "Step inside",
		`href="/campaigns/c-1/entities/e-1"`, "Cinder &lt;Quay&gt;", ">Location<", ">Every boat pays.<", ">The Debt<",
		"--color-accent:#b45309;", "--annals-head:Cinzel, ",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("the lead lacks %q", want)
		}
	}
	if n := strings.Count(first, `class="dsc-line"`); n != 1 {
		t.Errorf("%d first lines, want 1: a page with none draws no empty line", n)
	}
	for _, want := range []string{`href="/campaigns/c-2"`, "Night Trains", "--color-accent:#7c3aed;", "stg-cover-drawn", `aria-level="3"`} {
		if !strings.Contains(rest, want) {
			t.Errorf("the other world's card lacks %q", want)
		}
	}
	for _, no := range []string{"sb-prow", "sb-av", "Public", "cl-dots"} {
		if strings.Contains(html, no) {
			t.Errorf("Discover carries %q, which is for the campaign's own people", no)
		}
	}

	alone := renderCard(t, DiscoverBand(DiscoverView{Lead: &other})) + renderCard(t, DiscoverWorlds(DiscoverView{Lead: &other}))
	for _, no := range []string{"More worlds", "Start reading", "dsc-desc"} {
		if strings.Contains(alone, no) {
			t.Errorf("a lone world with no pages or words still draws %q", no)
		}
	}
	if !strings.Contains(alone, "stg-cover-drawn") || !strings.Contains(alone, "Step inside") {
		t.Error("a lone world with no picture lacks its drawn hills or its way in")
	}
	if got := renderCard(t, DiscoverWorlds(DiscoverView{})); strings.TrimSpace(got) != "" {
		t.Errorf("no worlds draws %q", got)
	}
}

// The band shows the leading world's own picture first, then its sky, then the
// drawn hills; only a world with a calendar to read says what its sky shows.
func TestDiscoverBand(t *testing.T) {
	cover := "cover-1"
	pictured := Campaign{ID: "c-1", Name: "The Ember Coast", IsPublic: true, BackdropPath: &cover}
	bare := Campaign{ID: "c-2", Name: "Night <Trains>", IsPublic: true}
	for _, tc := range []struct {
		name      string
		v         DiscoverView
		wantsSky  bool
		want, not []string
	}{
		{"its own picture, even with a calendar", DiscoverView{Lead: &pictured, SkyCalendarID: "cal"}, false,
			[]string{"/media/cover-1"}, []string{"header-sky", "discover-sky", "dusk.webp", "stg-cover-drawn"}},
		{"its sky", DiscoverView{Lead: &bare, SkyCalendarID: "cal"}, true,
			[]string{"dusk.webp", `data-widget="header-sky"`, `data-calendar-id="cal"`, `data-campaign-id="c-2"`, `data-world="Night &lt;Trains&gt;"`},
			[]string{"stg-cover-drawn"}},
		{"no calendar a visitor may read", DiscoverView{Lead: &bare}, true,
			[]string{"stg-cover-drawn"}, []string{"header-sky", "discover-sky", "dusk.webp"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.v.WantsSky(); got != tc.wantsSky {
				t.Errorf("WantsSky = %v, want %v", got, tc.wantsSky)
			}
			html := renderCard(t, DiscoverBand(tc.v))
			for _, w := range tc.want {
				if !strings.Contains(html, w) {
					t.Errorf("lacks %q", w)
				}
			}
			for _, n := range tc.not {
				if strings.Contains(html, n) {
					t.Errorf("should not have %q", n)
				}
			}
		})
	}
	if (DiscoverView{}).WantsSky() {
		t.Error("a site with no public world asks for a sky")
	}
}
