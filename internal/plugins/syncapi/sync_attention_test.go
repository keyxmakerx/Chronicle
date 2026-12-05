package syncapi

import "testing"

func TestOpensAttention(t *testing.T) {
	page := "p-1"
	cases := []struct {
		name string
		ev   SyncEvent
		want bool
	}{
		{"refused page save", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "DELETE /entities/:entityID", Status: "403"}, true},
		{"gone page", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "PUT /entities/:entityID/fields", Status: "404"}, true},
		{"bad picture", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "PUT /entities/:entityID/image", Status: "422"}, true},
		{"a refused page save opens", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "PUT /entities/:entityID", Status: "403"}, true},
		{"page clash is recorded by the handler", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "PUT /entities/:entityID", Status: "409"}, false},
		{"a held level-up is the hold working", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "POST /entities/:entityID/levelup-hold", Status: "409"}, false},
		{"rate limited retries on its own", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "PUT /entities/:entityID/fields", Status: "429"}, false},
		{"server error retries on its own", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "PUT /entities/:entityID/fields", Status: "500"}, false},
		{"a read is not a change", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "GET /entities/:entityID", Status: "404"}, false},
		{"nothing named", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, Call: "POST /entities", Status: "400"}, false},
		{"worked", SyncEvent{ReportedBy: reportedByChronicle, Direction: DirToChronicle, ResourceID: page, Call: "PUT /entities/:entityID/fields", Status: "200", OK: true}, false},
		{"Foundry couldn't apply", SyncEvent{ReportedBy: reportedByClient, Direction: DirToFoundry, ResourceID: page, Status: "failed"}, true},
		{"the module's settled clash", SyncEvent{ReportedBy: reportedByClient, Direction: DirToChronicle, ResourceID: page, Status: "conflict"}, false},
		{"a connection step", SyncEvent{ReportedBy: reportedByClient, Direction: DirLink, ResourceID: page, Status: "failed"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := opensAttention(c.ev); got != c.want {
				t.Fatalf("opensAttention = %v, want %v", got, c.want)
			}
		})
	}
}

func TestClosesAttention(t *testing.T) {
	cases := []struct {
		name string
		ev   SyncEvent
		want bool
	}{
		{"same thing worked", SyncEvent{OK: true, ResourceID: "p-1", Call: "PUT /entities/:entityID/fields", Direction: DirToChronicle}, true},
		{"failed again", SyncEvent{OK: false, ResourceID: "p-1"}, false},
		{"nothing named", SyncEvent{OK: true}, false},
		{"a connect", SyncEvent{OK: true, ResourceID: "p-1", Direction: DirLink}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := closesAttention(c.ev); got != c.want {
				t.Fatalf("closesAttention = %v, want %v", got, c.want)
			}
		})
	}
}

func TestClashKept(t *testing.T) {
	s := func(v string) *string { return &v }
	clash := &AttentionItem{
		Kind:      AttentionClash,
		Foundry:   &ClashCopy{Entry: s("<p>north road</p>")},
		Chronicle: &ClashCopy{Entry: s("<p>smugglers</p>")},
	}
	renamed := &AttentionItem{
		Kind:      AttentionClash,
		Foundry:   &ClashCopy{Name: s("Ressa"), Entry: s("<p>a</p>")},
		Chronicle: &ClashCopy{Name: s("Captain Ressa"), Entry: s("<p>b</p>")},
	}
	cases := []struct {
		name     string
		it       *AttentionItem
		curName  string
		curEntry string
		want     string
	}{
		{"Chronicle's words stayed", clash, "Captain Ressa", "<p>smugglers</p>", SideChronicle},
		{"Foundry's words went in", clash, "Captain Ressa", "<p>north road</p>", SideFoundry},
		{"changed again since", clash, "Captain Ressa", "<p>both</p>", SideNeither},
		{"a name the clash did not cover is ignored", clash, "Ressa the Elder", "<p>smugglers</p>", SideChronicle},
		{"name and words both have to match", renamed, "Ressa", "<p>b</p>", SideNeither},
		{"all of Foundry's", renamed, "Ressa", "<p>a</p>", SideFoundry},
		{"no copies kept", &AttentionItem{Kind: AttentionClash}, "x", "y", SideNeither},
		{"an empty copy matches nothing", &AttentionItem{Foundry: &ClashCopy{}, Chronicle: &ClashCopy{}}, "x", "y", SideNeither},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ClashKept(c.it, c.curName, c.curEntry); got != c.want {
				t.Fatalf("ClashKept = %q, want %q", got, c.want)
			}
		})
	}
}
