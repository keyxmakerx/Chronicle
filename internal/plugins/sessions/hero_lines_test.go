package sessions

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
)

const heroID = "33333333-3333-3333-3333-333333333333"

// lineReaders are the people who can ask. A co-DM asks with the Owner's role;
// an Owner looking as a player asks with a Player's.
var lineReaders = map[string]permissions.Viewer{
	"author":        permissions.RequestViewer(permissions.RolePlayer, "writer"),
	"other player":  permissions.RequestViewer(permissions.RolePlayer, "other"),
	"scribe":        permissions.RequestViewer(permissions.RoleScribe, "scribe"),
	"co-DM":         permissions.RequestViewer(permissions.RoleOwner, "codm"),
	"owner":         permissions.RequestViewer(permissions.RoleOwner, "owner"),
	"owner as play": permissions.RequestViewer(permissions.RolePlayer, "owner"),
	"nobody":        permissions.RequestViewer(permissions.RoleNone, ""),
}

// TestLineReaders proves, for every audience and reader, that the night's page
// and the hero's log give the same answer.
func TestLineReaders(t *testing.T) {
	everyone := []string{"author", "other player", "scribe", "co-DM", "owner", "owner as play", "nobody"}
	for audience, want := range map[string][]string{
		"party":  everyone,
		"gm":     {"author", "co-DM", "owner"},
		"me":     {"author"},
		"custom": {"author"},
		"":       {"author"},
	} {
		for who, v := range lineReaders {
			t.Run(fmt.Sprintf("%q read by %s", audience, who), func(t *testing.T) {
				r := newLinesRig()
				r.repo.lines = []NightLineRow{{ID: "l1", CampaignID: "c1", SessionID: "s1", Date: nightOn,
					UserID: "writer", BodyHTML: "Orrin waits", Audience: audience, CharacterID: heroID}}
				expect := slices.Contains(want, who)
				night, err := r.svc.ForNight(context.Background(), r.sess, nightOn, v, time.Time{})
				if err != nil {
					t.Fatal(err)
				}
				if got := len(night.Items) == 1; got != expect {
					t.Errorf("night page shows it: %v, want %v", got, expect)
				}
				hero, err := r.svc.ListHeroLines(context.Background(), "c1", v, HeroQuery{CharacterID: heroID, Limit: 10})
				if err != nil {
					t.Fatal(err)
				}
				if got := len(hero) == 1; got != expect {
					t.Errorf("hero's log shows it: %v, want %v", got, expect)
				}
			})
		}
	}
}

// A line for the Director is never counted as shared with the party.
func TestHeroLines_GMLineIsNotInTheCheckIn(t *testing.T) {
	r := newLinesRig()
	owner := permissions.RequestViewer(permissions.RoleOwner, "owner")
	later := time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)
	if _, err := r.svc.AddLine(context.Background(), r.sess, nightOn, lineReaders["author"],
		NightLineInput{Text: "@Old Vey lied", Audience: AudienceGM}); err != nil {
		t.Fatal(err)
	}
	night, err := r.svc.ForNight(context.Background(), r.sess, nightOn, owner, later)
	if err != nil || len(night.Items) != 1 || len(night.CheckIn) != 0 {
		t.Fatalf("items %+v checkIn %+v err %v", night.Items, night.CheckIn, err)
	}
}

func TestNamesHero(t *testing.T) {
	link := func(id, name string) string { return `<a data-mention-id="` + id + `" href="/x">` + name + `</a>` }
	for _, c := range []struct {
		what, body string
		names      []string
		want       bool
	}{
		{"full name", "Orrin Vale fell", []string{"Orrin Vale"}, true},
		{"first name", "so Orrin, then", []string{"Orrin Vale", "Orrin"}, true},
		{"possessive", "Orrin&#39;s lamp", []string{"Orrin"}, true},
		{"inside a word", "Orrinsford burned", []string{"Orrin"}, false},
		{"other case", "orrin fell", []string{"Orrin"}, false},
		{"first name not offered", "Orrin fell", []string{"Orrin Vale"}, false},
		{"linked to the hero", link(heroID, "the lamplighter"), nil, true},
		{"another page's name", "at " + link(sorrelID, "Orrin's Rest"), []string{"Orrin"}, false},
		{"beside another link", link(sorrelID, "Sorrel") + " and Orrin", []string{"Orrin"}, true},
		{"accented neighbour", "Orriné", []string{"Orrin"}, false},
		{"escaped name", "D&#39;Arc ran", []string{"D'Arc"}, true},
	} {
		if got := namesHero(c.body, heroID, c.names); got != c.want {
			t.Errorf("%s: %v, want %v", c.what, got, c.want)
		}
	}
}

func TestHeroLines_WhichNight(t *testing.T) {
	now := time.Date(2026, 10, 24, 20, 0, 0, 0, time.UTC)
	night := func(id, date, hhmm, status string) Session {
		s := Session{ID: id, CampaignID: "c1", Name: id, Status: status, ScheduledDate: &date}
		if hhmm != "" {
			s.ScheduledTime = &hhmm
		}
		return s
	}
	weekly := RecurrenceWeekly
	series := night("series", "2024-01-06", "19:00", StatusPlanned)
	series.IsRecurring, series.RecurrenceType = true, &weekly
	for _, c := range []struct {
		what          string
		list          []Session
		who           permissions.Viewer
		id, date      string
		on, wantNight bool
	}{
		{"one going on", []Session{night("old", "2026-10-10", "", StatusPlanned), night("tonight", "2026-10-24", "19:00", StatusPlanned)},
			lineReaders["author"], "tonight", "2026-10-24", true, true},
		{"not begun yet", []Session{night("old", "2026-10-10", "19:00", StatusCompleted), night("later", "2026-10-24", "22:00", StatusPlanned)},
			lineReaders["author"], "old", "2026-10-10", false, true},
		{"cancelled is passed over", []Session{night("old", "2026-10-10", "", StatusPlanned), night("off", "2026-10-24", "19:00", StatusCancelled)},
			lineReaders["author"], "old", "2026-10-10", false, true},
		{"a series gives its date", []Session{series}, lineReaders["author"], "series", "2026-10-24", true, true},
		{"none has begun", []Session{night("next", "2026-11-01", "", StatusPlanned)}, lineReaders["author"], "", "", false, false},
		{"not a member", []Session{night("old", "2026-10-10", "", StatusPlanned)}, lineReaders["nobody"], "", "", false, false},
	} {
		t.Run(c.what, func(t *testing.T) {
			svc := NewNightEntryService(&fakeSessionLister{list: c.list}, &fakeEntryRepo{}, &fakeJournal{}, &fakePageNamer{}, &fakeSightingRepo{})
			svc.SetLines(&fakeLineRepo{}, &fakeResolver{}, &fakeOffers{})
			got, err := svc.HeroNight(context.Background(), "c1", c.who, now)
			if err != nil {
				t.Fatal(err)
			}
			if (got != nil) != c.wantNight {
				t.Fatalf("night = %+v", got)
			}
			if got != nil && (got.SessionID != c.id || got.Date != c.date || got.On != c.on) {
				t.Errorf("night = %+v, want %s %s on=%v", got, c.id, c.date, c.on)
			}
		})
	}
}

// The night's page says which hero a line is about, unless the reader may not
// see that page; removing from the hero takes only the writer's own.
func TestHeroLines_NameAndRemove(t *testing.T) {
	ctx := context.Background()
	r := newLinesRig()
	namer := &fakePageNamer{names: map[string]string{heroID: "Orrin Vale"}}
	svc := NewNightEntryService(&fakeSessionLister{}, r.entries, r.journal, namer, &fakeSightingRepo{})
	svc.SetLines(r.repo, r.resolver, r.offers)
	author := lineReaders["author"]
	it, err := svc.AddLine(ctx, r.sess, nightOn, author, NightLineInput{Text: "x", CharacterID: heroID})
	if err != nil {
		t.Fatal(err)
	}
	read := func() NightItem {
		n, err := svc.ForNight(ctx, r.sess, nightOn, author, time.Time{})
		if err != nil || len(n.Items) != 1 {
			t.Fatal(n, err)
		}
		return n.Items[0]
	}
	if got := read(); got.CharacterID != heroID || got.CharacterName != "Orrin Vale" {
		t.Errorf("named = %+v", got)
	}
	delete(namer.names, heroID)
	if got := read(); got.CharacterID != "" || got.CharacterName != "" {
		t.Errorf("a hidden hero is named: %+v", got)
	}
	owner := lineReaders["owner"]
	if err := svc.RemoveHeroLine(ctx, "c1", heroID, it.ID, owner); err == nil {
		t.Error("the Owner removed someone else's night line")
	}
	if err := svc.RemoveHeroLine(ctx, "c1", sorrelID, it.ID, author); err == nil {
		t.Error("removed through another hero")
	}
	if err := svc.RemoveHeroLine(ctx, "c1", heroID, it.ID, author); err != nil || len(r.repo.lines) != 0 {
		t.Errorf("remove = %v, left %d", err, len(r.repo.lines))
	}
}
