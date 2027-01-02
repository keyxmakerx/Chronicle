package sessions

import (
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type stubHidden []HiddenPage

func (s *stubHidden) HiddenPages(context.Context, string) ([]HiddenPage, error) { return *s, nil }

type countHidden struct {
	stubHidden
	asked int
}

func (s *countHidden) HiddenPages(ctx context.Context, c string) ([]HiddenPage, error) {
	s.asked++
	return s.stubHidden.HiddenPages(ctx, c)
}

// A mark says a hidden page exists, so only the Director's team gets one, and
// only on what a player wrote.
func TestLogbookNight_KnownNames(t *testing.T) {
	sess := plannedNight()
	sess.CampaignID = "camp-1"
	line := func(author string) []NightItem {
		return []NightItem{{Kind: "line", ID: "l1", AuthorID: author, HTML: "<p>I trust Ilse Varn.</p>", Audience: AudienceParty}}
	}
	for _, tt := range []struct {
		name, author string
		who          reader
		want         bool
	}{
		{"owner", "priya", reader{role: campaigns.RoleOwner, user: "gm"}, true},
		{"co-Director", "priya", reader{role: campaigns.RolePlayer, codm: true, user: "co"}, true},
		{"player", "priya", reader{role: campaigns.RolePlayer, user: "lena"}, false},
		{"scribe", "priya", reader{role: campaigns.RoleScribe, user: "s"}, false},
		{"the Director's own line", "gm", reader{role: campaigns.RoleOwner, user: "gm"}, false},
		{"someone who has left", "gone", reader{role: campaigns.RoleOwner, user: "gm"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := nightHandler(&sess)
			src := &countHidden{stubHidden: stubHidden{{ID: "e1", Name: "Ilse Varn"}}}
			h.SetHiddenPages(src)
			h.SetNightEntryService(stubMargins{items: line(tt.author)})
			h.SetMemberLister(&stubMemberLister{members: []campaigns.CampaignMember{
				{UserID: "gm", DisplayName: "Key", Role: campaigns.RoleOwner}, {UserID: "priya", DisplayName: "Priya", Role: campaigns.RolePlayer},
				{UserID: "lena", DisplayName: "Lena", Role: campaigns.RolePlayer}}})
			tt.who.date = "2026-10-10"
			out := nightFragment(t, h, "s1", tt.who)
			if !strings.Contains(out, "I trust ") {
				t.Fatal("the line itself is missing")
			}
			if got := strings.Contains(out, "data-lb-known") || strings.Contains(out, "data-lb-sees"); got != tt.want {
				t.Errorf("marked = %v, want %v", got, tt.want)
			}
			if tt.want != (src.asked > 0) {
				t.Errorf("hidden pages read %d times", src.asked)
			}
			if tt.want && !strings.Contains(out, "Priya and Lena will be able to open the page.") {
				t.Error("it does not say who a reveal opens the page to")
			}
		})
	}
}

// A co-Director by grant is on the team, whatever their role.
func TestPlayersOf(t *testing.T) {
	c := &campaigns.Campaign{Settings: `{"dm_grant_ids":["co"]}`}
	ids, names := playersOf(c, []campaigns.CampaignMember{{UserID: "gm", Role: campaigns.RoleOwner}, {UserID: "co", Role: campaigns.RoleScribe}, {UserID: "p", DisplayName: "Priya", Role: campaigns.RolePlayer}})
	if len(ids) != 1 || !ids["p"] || len(names) != 1 || names[0] != "Priya" {
		t.Errorf("players %v %v", ids, names)
	}
}

func TestMarkNames(t *testing.T) {
	pages := []HiddenPage{{"long", "Ilse Varn"}, {"amp", "Salt & Co"}, {"short", "Ilse"}, {"the", "The Pale Admiral"}}
	mark := func(id, name string) string {
		return `<span class="lb-known" role="button" tabindex="0" aria-haspopup="dialog" title="Players can’t open this page yet" data-lb-known="` + id + `">` + name + `</span>`
	}
	for _, tt := range []struct{ name, in, want string }{
		{"nothing named", "<p>A quiet night.</p>", ""},
		{"a whole name, not its start", "<p>Ilse Varn lied.</p>", "<p>" + mark("long", "Ilse Varn") + " lied.</p>"},
		{"two names, in the order written", "<p>Ilse knows Ilse Varn.</p>", "<p>" + mark("short", "Ilse") + " knows " + mark("long", "Ilse Varn") + ".</p>"},
		{"the first mention only", "<p>Ilse. Ilse!</p>", "<p>" + mark("short", "Ilse") + ". Ilse!</p>"},
		{"a small article, in the player's spelling", "<p>Then the Pale Admiral came.</p>", "<p>Then " + mark("the", "the Pale Admiral") + " came.</p>"},
		{"the rest of the name keeps its case", "<p>The pale admiral</p>", ""},
		{"inside a longer word", "<p>Ilsen</p>", ""},
		{"escaped words stay escaped", "<p>&lt;b&gt; Salt &amp; Co &lt;i&gt;</p>", "<p>&lt;b&gt; " + mark("amp", "Salt &amp; Co") + " &lt;i&gt;</p>"},
		{"a link is left alone", `<p><a href="/x">Ilse Varn</a></p>`, ""},
		{"an attribute is left alone", `<p title="Ilse">x</p>`, ""},
	} {
		if got := markNames(tt.in, pages); got != tt.want {
			t.Errorf("%s:\n got %s\nwant %s", tt.name, got, tt.want)
		}
	}
}

func TestWhoSees(t *testing.T) {
	for _, tt := range []struct {
		players []string
		public  bool
		want    string
	}{
		{nil, false, "Everyone who joins the campaign will be able to open the page."},
		{[]string{"Lena"}, false, "Lena will be able to open the page."},
		{[]string{"Lena", "Priya", "Tom"}, true, "Lena, Priya and Tom will be able to open the page, and so will anyone with the campaign’s link, because the campaign is public."},
	} {
		if got := whoSees(tt.players, tt.public); got != tt.want {
			t.Errorf("%v %v: %s", tt.players, tt.public, got)
		}
	}
}
