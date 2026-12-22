package campaigns

import (
	"testing"
)

const (
	oldCampaign = "aaaaaaaa-0000-4000-8000-000000000000"
	newCampaign = "bbbbbbbb-0000-4000-8000-000000000000"
	oldPage     = "11111111-1111-4111-8111-111111111111"
	newPage     = "22222222-2222-4222-8222-222222222222"
	lostPage    = "33333333-3333-4333-8333-333333333333"
)

func linkMap() *IDMap {
	m := NewIDMap(newCampaign)
	m.EntityIDs[oldPage] = newPage
	return m
}

func TestRemapPageIDs(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"mention link", `<a data-mention-id="` + oldPage + `" href="/campaigns/` + oldCampaign + `/entities/` + oldPage + `">`,
			`<a data-mention-id="` + newPage + `" href="/campaigns/` + newCampaign + `/entities/` + newPage + `">`},
		{"full address keeps its site", `https://example.test/campaigns/` + oldCampaign + `/entities/` + oldPage + `#top`,
			`https://example.test/campaigns/` + newCampaign + `/entities/` + newPage + `#top`},
		{"stored id", `{"home":"` + oldPage + `"}`, `{"home":"` + newPage + `"}`},
		{"page that did not come back", `/campaigns/` + oldCampaign + `/entities/` + lostPage, `/campaigns/` + oldCampaign + `/entities/` + lostPage},
		{"other ids", `{"user":"` + lostPage + `"}`, `{"user":"` + lostPage + `"}`},
		{"no ids", `Gold & "silver"`, `Gold & "silver"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := linkMap().RemapPageIDs(tc.in); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

// Sections after the pages get the new ids, and one that looks a page up by
// id still finds it.
func TestRemapPageReferences(t *testing.T) {
	recap := `<a href="/campaigns/` + oldCampaign + `/entities/` + oldPage + `">Town</a>`
	data := &CampaignExport{
		Entities: []ExportEntity{{OriginalID: oldPage, Name: "Town"}},
		Sessions: []ExportSession{{Name: "One", RecapHTML: &recap}},
	}
	m := linkMap()
	if err := remapPageReferences(data, m); err != nil {
		t.Fatal(err)
	}
	if want := `<a href="/campaigns/` + newCampaign + `/entities/` + newPage + `">Town</a>`; *data.Sessions[0].RecapHTML != want {
		t.Errorf("recap = %s, want %s", *data.Sessions[0].RecapHTML, want)
	}
	if data.Entities[0].OriginalID != oldPage {
		t.Errorf("the page's own old id changed to %s", data.Entities[0].OriginalID)
	}
	for _, id := range []string{oldPage, newPage} {
		if m.EntityIDs[id] != newPage {
			t.Errorf("id %s maps to %q, want %s", id, m.EntityIDs[id], newPage)
		}
	}
}
