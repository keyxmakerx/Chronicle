package sessions

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// stubMargins hands every night the same margin.
type stubMargins struct {
	NightEntryService
	items []NightItem
}

func (s stubMargins) Margins(_ context.Context, _ string, _ permissions.Viewer, keys []NightKey) (map[NightKey][]NightItem, error) {
	out := map[NightKey][]NightItem{}
	for _, k := range keys {
		if k.SessionID == "s1" {
			out[k] = s.items
		}
	}
	return out, nil
}

// TestDumpLogbookForBrowser writes the logbook as really rendered, and the
// fragments it fetches, to $LOGBOOK_OUT for
// test/js/night_in_logbook_browser.test.mjs. It does nothing unless that
// variable is set.
func TestDumpLogbookForBrowser(t *testing.T) {
	dir := os.Getenv("LOGBOOK_OUT")
	if dir == "" {
		t.Skip("LOGBOOK_OUT not set")
	}
	day := func(d string) *string { return &d }
	old, last := "<p>The party boards the empty ship.</p>", "<p>The well was dry.</p>"
	nights := map[string]*Session{
		"s0": {ID: "s0", CampaignID: "camp-1", Name: "The empty ship", Status: StatusCompleted, ScheduledDate: day("2020-12-05"), RecapHTML: &old},
		"s1": {ID: "s1", CampaignID: "camp-1", Name: "The bell", Status: StatusPlanned, ScheduledDate: day("2020-12-26"), RecapHTML: &last},
		"s2": {ID: "s2", CampaignID: "camp-1", Name: "Rowing out", Status: StatusPlanned},
	}
	h := NewHandler(NewSessionService(&mockSessionRepo{
		findByIDFn: func(_ context.Context, id string) (*Session, error) { c := *nights[id]; return &c, nil },
	}, nil, &stubEntityVisibility{}))
	h.SetMentionHider(recapSeesOnly{})
	h.SetLogbook(stubLogbook{
		{ID: "s0", Name: "The empty ship", Date: "2020-12-05", RecapHTML: old},
		{ID: "s1", Name: "The bell", Date: "2020-12-26", RecapHTML: last},
	}, &stubLogbookPages{})
	h.SetMemberLister(&stubMemberLister{members: []campaigns.CampaignMember{
		{UserID: "me", DisplayName: "Ilse"}, {UserID: "priya", DisplayName: "Priya"},
	}})
	h.SetHiddenPages(&stubHidden{{ID: "rope", Name: "rope"}})
	h.SetNightEntryService(stubMargins{items: []NightItem{
		{Kind: "line", ID: "l1", HTML: "<p>The rope was cut from below.</p>", Audience: AudienceParty, AuthorID: "priya", AuthorName: "Priya"},
		{Kind: "line", ID: "l2", HTML: "<p>We owe the ferryman.</p>", Audience: AudienceParty, AuthorName: "Ilse", Mine: true},
	}})

	who := reader{role: campaigns.RoleScribe, codm: true, user: "me"}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c, rec := nightCtx(who, "/campaigns/camp-1/logbook?night=s1")
	if err := h.Logbook(c); err != nil {
		t.Fatal(err)
	}
	write("page.html", rec.Body.String())
	for _, id := range []string{"s0", "s1", "s2"} {
		write(id+"-read.html", nightFragment(t, h, id, who))
		writer := who
		writer.write = true
		write(id+"-write.html", nightFragment(t, h, id, writer))
	}
}
