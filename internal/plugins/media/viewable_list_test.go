package media

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
)

// listingMediaService serves a fixed campaign list in pages, so the walk and
// the paging of ListViewableMedia can be checked.
type listingMediaService struct {
	fakeAccessMediaService
	files []MediaFile
	refs  map[string][]MediaRef

	indexCalls int
}

func (l *listingMediaService) FindReferences(_ context.Context, _, id string) ([]MediaRef, error) {
	l.findReferencesCalls++
	return l.refs[id], nil
}

// ReferencingEntities builds the index from the same refs, and counts calls
// so the test can pin one read per list.
func (l *listingMediaService) ReferencingEntities(context.Context, string) (map[string][]string, error) {
	l.indexCalls++
	idx := map[string][]string{}
	for id, refs := range l.refs {
		for _, r := range refs {
			idx[id] = append(idx[id], r.EntityID)
		}
	}
	return idx, nil
}

func (l *listingMediaService) ListCampaignMedia(_ context.Context, _ string, page, perPage int) ([]MediaFile, int, error) {
	start := (page - 1) * perPage
	if start >= len(l.files) {
		return nil, len(l.files), nil
	}
	end := start + perPage
	if end > len(l.files) {
		end = len(l.files)
	}
	return l.files[start:end], len(l.files), nil
}

func listFixture() (*Handler, string) {
	camp := testCampaignID
	mk := func(id string) MediaFile {
		return MediaFile{ID: id, CampaignID: &camp, CampaignIsPublic: boolPtr(false)}
	}
	svc := &listingMediaService{
		files: []MediaFile{mk("plain"), mk("secret"), mk("shown")},
		refs: map[string][]MediaRef{
			"secret": {{EntityID: "ent-hidden"}},
			"shown":  {{EntityID: "ent-visible"}},
		},
	}
	h := &Handler{
		memberChecker: &stubMemberChecker{
			members: map[string]map[string]bool{camp: {"scribe": true, "owner": true}},
			roles:   map[string]map[string]int{camp: {"scribe": 2, "owner": 3}},
		},
		service:          svc,
		entityVisibility: &fakeEntityVisibilityFilter{viewableIDs: map[string]bool{"ent-visible": true}},
	}
	return h, camp
}

// A Scribe's picture list leaves out pictures used only on pages they cannot
// see, with the total and the paging counting only what is listed; a Director
// gets every picture.
func TestListViewableMedia(t *testing.T) {
	tests := []struct {
		name    string
		user    string
		page    int
		perPage int
		want    []string
		total   int
	}{
		{"scribe sees only viewable", "scribe", 1, 10, []string{"plain", "shown"}, 2},
		{"scribe second page", "scribe", 2, 1, []string{"shown"}, 2},
		{"scribe past the end", "scribe", 3, 1, nil, 2},
		{"owner sees all", "owner", 1, 10, []string{"plain", "secret", "shown"}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, camp := listFixture()
			files, total, err := h.ListViewableMedia(context.Background(), camp, tt.user, nil, tt.page, tt.perPage)
			if err != nil {
				t.Fatal(err)
			}
			if total != tt.total {
				t.Errorf("total = %d, want %d", total, tt.total)
			}
			var got []string
			for _, f := range files {
				got = append(got, f.ID)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("listed %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("listed %v, want %v", got, tt.want)
				}
			}
		})
	}
}

// A valid link bound to a Scribe's session still goes through the page rule,
// so a link minted before a page was hidden stops working; a Director's link,
// and the cookieless link the sync API mints, are unchanged.
func TestSessionSignedLinkRunsPageRule(t *testing.T) {
	tests := []struct {
		name    string
		user    string
		viewer  func(user string) string
		visible bool
		deny    bool
	}{
		{"scribe session link, page hidden", "scribe", ViewerSession, false, true},
		{"scribe session link, page visible", "scribe", ViewerSession, true, false},
		{"owner session link, page hidden", "owner", ViewerSession, false, false},
		{"api key link", "", func(string) string { return ViewerAPIKey }, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := listFixture()
			h.signer = NewURLSigner("s")
			vis := map[string]bool{}
			if tt.visible {
				vis["ent-x"] = true
			}
			h.entityVisibility = &fakeEntityVisibilityFilter{viewableIDs: vis}
			h.service.(*listingMediaService).refs["secret"] = []MediaRef{{EntityID: "ent-x"}}
			file := h.service.(*listingMediaService).files[1]
			expires, sig := signMediaURL(t, h.signer, file.ID, tt.viewer(tt.user), time.Hour)
			var session *auth.Session
			if tt.user != "" {
				session = &auth.Session{UserID: tt.user}
			}
			c := newAccessTestContext(map[string]string{"expires": expires, "sig": sig}, session)
			err := accessErr(h.checkMediaAccess(c, &file, false, ""))
			if tt.deny {
				mustDeny(t, err, tt.name)
			} else {
				mustAllow(t, err, tt.name)
			}
		})
	}
}

// A filtered list reads the page references once, never once per picture.
func TestListViewableMedia_OneReferenceRead(t *testing.T) {
	h, camp := listFixture()
	svc := h.service.(*listingMediaService)
	if _, _, err := h.ListViewableMedia(context.Background(), camp, "scribe", nil, 1, 10); err != nil {
		t.Fatal(err)
	}
	if svc.indexCalls != 1 || svc.findReferencesCalls != 0 {
		t.Errorf("index reads = %d, per-file reads = %d; want 1 and 0", svc.indexCalls, svc.findReferencesCalls)
	}
}

// MemberCanOpen answers for one picture by the list's rule: a Scribe may open
// an unused picture and one on a page they see, not one used only on a hidden
// page; a Director opens any; no user opens none.
func TestMemberCanOpen(t *testing.T) {
	h, camp := listFixture()
	file := func(id string) *MediaFile { return &MediaFile{ID: id, CampaignID: &camp} }
	tests := []struct {
		name string
		user string
		id   string
		want bool
	}{
		{"scribe, unused picture", "scribe", "plain", true},
		{"scribe, picture on a page they see", "scribe", "shown", true},
		{"scribe, picture only on a hidden page", "scribe", "secret", false},
		{"director, picture only on a hidden page", "owner", "secret", true},
		{"no user", "", "plain", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := h.MemberCanOpen(context.Background(), file(tt.id), tt.user)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("MemberCanOpen = %v, want %v", got, tt.want)
			}
		})
	}
}

type fixedHiddenUses []string

func (f fixedHiddenUses) HiddenPictureUses(context.Context, string) ([]string, error) { return f, nil }

// A picture used only where players are not told about it is not offered to a
// Scribe as unused, unless they uploaded it. One a visible page also shows
// stays, and the owner's list is whole.
func TestListViewableMedia_LeavesOutHiddenUses(t *testing.T) {
	h, camp := listFixture()
	svc := h.service.(*listingMediaService)
	mine := svc.files[0]
	mine.ID, mine.UploadedBy = "mine", "scribe"
	svc.files = append(svc.files, mine)
	h.AddHiddenPictureUses(fixedHiddenUses{`<img src="/media/plain">`, "2026/01/shown.png", "mine"})
	for user, want := range map[string]string{"scribe": "shown mine", "owner": "plain secret shown mine"} {
		files, _, err := h.ListViewableMedia(context.Background(), camp, user, nil, 1, 10)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range files {
			got = append(got, f.ID)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: listed %v, want %s", user, got, want)
		}
	}
}
