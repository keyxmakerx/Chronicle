package campaigns

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// fakePlayerGroupRepo is an in-memory PlayerGroupRepository. It enforces the
// same rules the table does (unique name ignoring case, the group limit) so
// the service is tested against the contract the repository must keep.
type fakePlayerGroupRepo struct {
	groups map[string]*PlayerGroup
}

func newFakePlayerGroupRepo() *fakePlayerGroupRepo {
	return &fakePlayerGroupRepo{groups: map[string]*PlayerGroup{}}
}

func (r *fakePlayerGroupRepo) List(_ context.Context, campaignID string) ([]PlayerGroup, error) {
	var out []PlayerGroup
	for _, g := range r.groups {
		if g.CampaignID == campaignID {
			out = append(out, *g)
		}
	}
	slices.SortFunc(out, func(a, b PlayerGroup) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

func (r *fakePlayerGroupRepo) Get(_ context.Context, campaignID, id string) (*PlayerGroup, error) {
	g, ok := r.groups[id]
	if !ok || g.CampaignID != campaignID {
		return nil, apperror.NewNotFound("that group does not exist")
	}
	cp := *g
	return &cp, nil
}

func (r *fakePlayerGroupRepo) nameTaken(campaignID, name, exceptID string) bool {
	for _, g := range r.groups {
		if g.CampaignID == campaignID && g.ID != exceptID && strings.EqualFold(g.Name, name) {
			return true
		}
	}
	return false
}

func (r *fakePlayerGroupRepo) Create(_ context.Context, g *PlayerGroup, limit int) error {
	n := 0
	for _, e := range r.groups {
		if e.CampaignID == g.CampaignID {
			n++
		}
	}
	if n >= limit {
		return apperror.NewBadRequest("limit")
	}
	if r.nameTaken(g.CampaignID, g.Name, "") {
		return apperror.NewConflict("name taken")
	}
	cp := *g
	r.groups[g.ID] = &cp
	return nil
}

func (r *fakePlayerGroupRepo) Update(_ context.Context, campaignID, id string, name *string, userIDs *[]string) error {
	g, ok := r.groups[id]
	if !ok || g.CampaignID != campaignID {
		return apperror.NewNotFound("that group does not exist")
	}
	if name != nil {
		if r.nameTaken(campaignID, *name, id) {
			return apperror.NewConflict("name taken")
		}
		g.Name = *name
	}
	if userIDs != nil {
		g.UserIDs = slices.Clone(*userIDs)
	}
	return nil
}

func (r *fakePlayerGroupRepo) Delete(_ context.Context, campaignID, id string) error {
	g, ok := r.groups[id]
	if !ok || g.CampaignID != campaignID {
		return apperror.NewNotFound("that group does not exist")
	}
	delete(r.groups, id)
	return nil
}

// fakeGroupMembers is the campaign's current member list.
type fakeGroupMembers map[string][]string

func (m fakeGroupMembers) ListMembers(_ context.Context, campaignID string) ([]CampaignMember, error) {
	var out []CampaignMember
	for _, id := range m[campaignID] {
		out = append(out, CampaignMember{CampaignID: campaignID, UserID: id, Role: RolePlayer})
	}
	return out, nil
}

func playerGroupSvc() (PlayerGroupService, *fakePlayerGroupRepo, fakeGroupMembers) {
	repo := newFakePlayerGroupRepo()
	members := fakeGroupMembers{"c1": {"mira", "wren", "tarn"}, "c2": {"other"}}
	return NewPlayerGroupService(repo, members), repo, members
}

func TestPlayerGroups_DirectorOnly(t *testing.T) {
	svc, repo, _ := playerGroupSvc()
	ctx := context.Background()
	g, err := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "Crew", UserIDs: []string{"mira"}})
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]func() error{
		"list":    func() error { _, err := svc.List(ctx, "c1", false); return err },
		"create":  func() error { _, err := svc.Create(ctx, "c1", false, CreatePlayerGroupInput{Name: "X"}); return err },
		"rename":  func() error { _, err := svc.Rename(ctx, "c1", false, g.ID, "Y"); return err },
		"members": func() error { _, err := svc.SetMembers(ctx, "c1", false, g.ID, []string{"wren"}); return err },
		"update": func() error {
			_, err := svc.Update(ctx, "c1", false, g.ID, UpdatePlayerGroupInput{Name: patch.Of("Z")})
			return err
		},
		"delete": func() error { return svc.Delete(ctx, "c1", false, g.ID) },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) { assertAppError(t, call(), 403) })
	}
	if got := repo.groups[g.ID]; got == nil || got.Name != "Crew" || !slices.Equal(got.UserIDs, []string{"mira"}) {
		t.Errorf("a refused call changed the group: %+v", got)
	}
}

func TestPlayerGroups_CreateRules(t *testing.T) {
	long := strings.Repeat("é", 61)
	tests := []struct {
		name    string
		in      CreatePlayerGroupInput
		want    int // 0 = accepted
		wantNam string
	}{
		{"plain", CreatePlayerGroupInput{Name: "The Salt Crew", UserIDs: []string{"mira", "wren"}}, 0, "The Salt Crew"},
		{"trimmed", CreatePlayerGroupInput{Name: "  Crew  "}, 0, "Crew"},
		{"empty members is fine", CreatePlayerGroupInput{Name: "Empty"}, 0, "Empty"},
		{"blank name", CreatePlayerGroupInput{Name: "   "}, 400, ""},
		{"61 characters", CreatePlayerGroupInput{Name: long}, 400, ""},
		{"60 characters", CreatePlayerGroupInput{Name: strings.Repeat("é", 60)}, 0, strings.Repeat("é", 60)},
		{"stranger", CreatePlayerGroupInput{Name: "Crew", UserIDs: []string{"mira", "nobody"}}, 400, ""},
		{"member of another campaign", CreatePlayerGroupInput{Name: "Crew", UserIDs: []string{"other"}}, 400, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, _ := playerGroupSvc()
			g, err := svc.Create(context.Background(), "c1", true, tt.in)
			if tt.want != 0 {
				assertAppError(t, err, tt.want)
				if len(repo.groups) != 0 {
					t.Error("a refused create stored a group")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if g.Name != tt.wantNam || g.ID == "" || g.CampaignID != "c1" {
				t.Errorf("group = %+v", g)
			}
		})
	}
}

func TestPlayerGroups_MembersAreDeduplicated(t *testing.T) {
	svc, _, _ := playerGroupSvc()
	g, err := svc.Create(context.Background(), "c1", true, CreatePlayerGroupInput{Name: "Crew", UserIDs: []string{"mira", "mira", "wren"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.UserIDs, []string{"mira", "wren"}) {
		t.Errorf("members = %v", g.UserIDs)
	}
}

func TestPlayerGroups_NamesAreUniquePerCampaignIgnoringCase(t *testing.T) {
	svc, _, _ := playerGroupSvc()
	ctx := context.Background()
	if _, err := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "Salt Crew"}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "SALT crew"})
	assertAppError(t, err, 409)
	// The same name in another campaign is fine.
	if _, err := svc.Create(ctx, "c2", true, CreatePlayerGroupInput{Name: "Salt Crew"}); err != nil {
		t.Errorf("other campaign: %v", err)
	}
	other, _ := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "Other"})
	_, err = svc.Rename(ctx, "c1", true, other.ID, "salt crew")
	assertAppError(t, err, 409)
	// Renaming a group to its own name in another case is not a clash.
	got, err := svc.Rename(ctx, "c1", true, other.ID, "OTHER")
	if err != nil || got.Name != "OTHER" {
		t.Errorf("rename to own name in new case = %+v, %v", got, err)
	}
}

func TestPlayerGroups_Limit(t *testing.T) {
	svc, _, _ := playerGroupSvc()
	ctx := context.Background()
	for i := 0; i < maxPlayerGroups; i++ {
		if _, err := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "g" + strings.Repeat("x", i)}); err != nil {
			t.Fatalf("group %d: %v", i, err)
		}
	}
	_, err := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "one too many"})
	assertAppError(t, err, 400)
	// Another campaign has its own allowance.
	if _, err := svc.Create(ctx, "c2", true, CreatePlayerGroupInput{Name: "fresh"}); err != nil {
		t.Errorf("other campaign: %v", err)
	}
	// Deleting one frees a place.
	list, _ := svc.List(ctx, "c1", true)
	if err := svc.Delete(ctx, "c1", true, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "one too many"}); err != nil {
		t.Errorf("after a delete: %v", err)
	}
}

func TestPlayerGroups_SetMembersAndRename(t *testing.T) {
	svc, _, _ := playerGroupSvc()
	ctx := context.Background()
	g, _ := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "Crew", UserIDs: []string{"mira"}})

	got, err := svc.SetMembers(ctx, "c1", true, g.ID, []string{"wren", "tarn"})
	if err != nil || !slices.Equal(got.UserIDs, []string{"wren", "tarn"}) || got.Name != "Crew" {
		t.Fatalf("SetMembers = %+v, %v", got, err)
	}
	_, err = svc.SetMembers(ctx, "c1", true, g.ID, []string{"stranger"})
	assertAppError(t, err, 400)
	got, err = svc.SetMembers(ctx, "c1", true, g.ID, nil)
	if err != nil || len(got.UserIDs) != 0 {
		t.Errorf("emptying a group = %+v, %v", got, err)
	}

	got, err = svc.Rename(ctx, "c1", true, g.ID, " Salt Crew ")
	if err != nil || got.Name != "Salt Crew" {
		t.Errorf("Rename = %+v, %v", got, err)
	}
	_, err = svc.Rename(ctx, "c1", true, g.ID, "")
	assertAppError(t, err, 400)
}

// The update contract: an absent key preserves, an explicit null clears what
// can be cleared, a present value replaces.
func TestPlayerGroups_UpdateIsPartial(t *testing.T) {
	var cleared UpdatePlayerGroupInput
	cleared.UserIDs = patch.Null[[]string]()
	tests := []struct {
		name        string
		in          UpdatePlayerGroupInput
		wantName    string
		wantMembers []string
	}{
		{"nothing sent preserves both", UpdatePlayerGroupInput{}, "Crew", []string{"mira", "wren"}},
		{"name alone keeps members", UpdatePlayerGroupInput{Name: patch.Of("Salt")}, "Salt", []string{"mira", "wren"}},
		{"members alone keeps name", UpdatePlayerGroupInput{UserIDs: patch.Of([]string{"tarn"})}, "Crew", []string{"tarn"}},
		{"null members clears them", cleared, "Crew", nil},
		{"null name preserves it", UpdatePlayerGroupInput{Name: patch.Null[string]()}, "Crew", []string{"mira", "wren"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _, _ := playerGroupSvc()
			g, _ := svc.Create(context.Background(), "c1", true, CreatePlayerGroupInput{Name: "Crew", UserIDs: []string{"mira", "wren"}})
			got, err := svc.Update(context.Background(), "c1", true, g.ID, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Name != tt.wantName || !slices.Equal(got.UserIDs, tt.wantMembers) {
				t.Errorf("group = %q %v, want %q %v", got.Name, got.UserIDs, tt.wantName, tt.wantMembers)
			}
		})
	}
}

func TestPlayerGroups_OtherCampaignsGroupIsNotFound(t *testing.T) {
	svc, _, _ := playerGroupSvc()
	ctx := context.Background()
	g, _ := svc.Create(ctx, "c2", true, CreatePlayerGroupInput{Name: "Theirs"})
	_, err := svc.Rename(ctx, "c1", true, g.ID, "Mine")
	assertAppError(t, err, 404)
	_, err = svc.SetMembers(ctx, "c1", true, g.ID, []string{"mira"})
	assertAppError(t, err, 404)
	assertAppError(t, svc.Delete(ctx, "c1", true, g.ID), 404)
	assertAppError(t, svc.Delete(ctx, "c1", true, uuid.NewString()), 404)
	if list, _ := svc.List(ctx, "c1", true); len(list) != 0 {
		t.Errorf("list leaked %v", list)
	}
}

func TestPlayerGroups_Delete(t *testing.T) {
	svc, _, _ := playerGroupSvc()
	ctx := context.Background()
	g, _ := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "Crew"})
	if err := svc.Delete(ctx, "c1", true, g.ID); err != nil {
		t.Fatal(err)
	}
	assertAppError(t, svc.Delete(ctx, "c1", true, g.ID), 404)
	if _, found, _ := svc.ResolveMembers(ctx, "c1", g.ID); found {
		t.Error("a deleted group still resolves")
	}
}

// A member who leaves the campaign is ignored when the group is resolved, and
// is back if they rejoin, because the stored list is left alone.
func TestPlayerGroups_ResolveIgnoresPeopleWhoLeft(t *testing.T) {
	svc, _, members := playerGroupSvc()
	ctx := context.Background()
	g, _ := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "Crew", UserIDs: []string{"mira", "wren", "tarn"}})

	ids, found, err := svc.ResolveMembers(ctx, "c1", g.ID)
	if err != nil || !found || !slices.Equal(ids, []string{"mira", "wren", "tarn"}) {
		t.Fatalf("resolve = %v %v %v", ids, found, err)
	}
	members["c1"] = []string{"mira", "tarn"} // wren left
	ids, _, _ = svc.ResolveMembers(ctx, "c1", g.ID)
	if !slices.Equal(ids, []string{"mira", "tarn"}) {
		t.Errorf("after wren left: %v", ids)
	}
	members["c1"] = []string{"mira", "wren", "tarn"}
	ids, _, _ = svc.ResolveMembers(ctx, "c1", g.ID)
	if !slices.Equal(ids, []string{"mira", "wren", "tarn"}) {
		t.Errorf("after wren rejoined: %v", ids)
	}
	// Another campaign's id resolves to nothing.
	if _, found, _ := svc.ResolveMembers(ctx, "c2", g.ID); found {
		t.Error("resolved through another campaign")
	}
}

// ListResolved is what another plugin's picker shows: every group with only
// the members still in the campaign.
func TestPlayerGroups_ListResolved(t *testing.T) {
	svc, _, members := playerGroupSvc()
	ctx := context.Background()
	if _, err := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "Crew", UserIDs: []string{"mira", "wren"}}); err != nil {
		t.Fatal(err)
	}
	members["c1"] = []string{"mira", "tarn"} // wren left
	got, err := svc.ListResolved(ctx, "c1")
	if err != nil || len(got) != 1 || !slices.Equal(got[0].UserIDs, []string{"mira"}) {
		t.Fatalf("ListResolved = %+v, %v", got, err)
	}
	if got, _ := svc.ListResolved(ctx, "c2"); len(got) != 0 {
		t.Errorf("another campaign's list = %+v", got)
	}
}

// The Director's list is what the "Edit groups" form is drawn from, and saving
// it sends the ticked members back; a member who left must not be in it, or
// every save would be refused as naming a stranger.
func TestPlayerGroups_DirectorListHidesPeopleWhoLeft(t *testing.T) {
	svc, repo, members := playerGroupSvc()
	ctx := context.Background()
	g, err := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "Crew", UserIDs: []string{"mira", "wren", "tarn"}})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := svc.Create(ctx, "c1", true, CreatePlayerGroupInput{Name: "Other", UserIDs: []string{"mira", "wren"}})
	members["c1"] = []string{"mira", "tarn"} // wren left

	got, err := svc.List(ctx, "c1", true)
	if err != nil || len(got) != 2 || got[0].ID != g.ID || !slices.Equal(got[0].UserIDs, []string{"mira", "tarn"}) {
		t.Fatalf("List = %+v, %v", got, err)
	}
	// Saving what the form shows is accepted.
	if _, err := svc.SetMembers(ctx, "c1", true, g.ID, got[0].UserIDs); err != nil {
		t.Fatalf("saving the listed members: %v", err)
	}
	// Reading never rewrites the stored list: the other group still holds wren as written.
	stored, _ := repo.Get(ctx, "c1", other.ID)
	if !slices.Equal(stored.UserIDs, []string{"mira", "wren"}) {
		t.Errorf("a list read changed the stored members: %v", stored.UserIDs)
	}
}
