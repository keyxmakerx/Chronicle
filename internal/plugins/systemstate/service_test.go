package systemstate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// fakeRepo applies the same per-half keep/replace rule as the SQL upsert so the
// service's partial-update behaviour can be observed end to end.
type fakeRepo struct {
	rows    map[string]*State
	names   map[string]string // entity id -> name for ListByKey
	upserts int
}

func newFakeRepo() *fakeRepo { return &fakeRepo{rows: map[string]*State{}} }

func rowKey(campaignID, entityID, systemID, key string) string {
	return campaignID + "/" + entityID + "/" + systemID + "/" + key
}

func (f *fakeRepo) Get(_ context.Context, campaignID, entityID, systemID, key string) (*State, error) {
	if r, ok := f.rows[rowKey(campaignID, entityID, systemID, key)]; ok {
		cp := *r
		return &cp, nil
	}
	return nil, nil
}

func (f *fakeRepo) Upsert(_ context.Context, w Write) error {
	f.upserts++
	k := rowKey(w.CampaignID, w.EntityID, w.SystemID, w.Key)
	row, ok := f.rows[k]
	if !ok {
		now := time.Now()
		row = &State{GM: json.RawMessage(`{}`), Public: json.RawMessage(`{}`), UpdatedAt: &now}
		f.rows[k] = row
	}
	if w.GM != nil {
		row.GM = w.GM
	}
	if w.Public != nil {
		row.Public = w.Public
	}
	return nil
}

// ListByKey mimics the SQL: campaign/system/key scope, name order, row limit.
// Names default to the entity id; fakeNames overrides them per test.
func (f *fakeRepo) ListByKey(_ context.Context, campaignID, systemID, key string, limit int) ([]ListItem, error) {
	var out []ListItem
	for k, r := range f.rows {
		parts := strings.SplitN(k, "/", 4)
		if len(parts) != 4 || parts[0] != campaignID || parts[2] != systemID || parts[3] != key {
			continue
		}
		name := parts[1]
		if n, ok := f.names[parts[1]]; ok {
			name = n
		}
		out = append(out, ListItem{EntityID: parts[1], EntityName: name, GM: r.GM, Public: r.Public, UpdatedAt: *r.UpdatedAt})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].EntityName != out[j].EntityName {
			return out[i].EntityName < out[j].EntityName
		}
		return out[i].EntityID < out[j].EntityID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ListByKeyForPage mimics the SQL's name filter, which compares without case
// under the column's collation.
func (f *fakeRepo) ListByKeyForPage(ctx context.Context, campaignID, systemID, key, name string, limit int) ([]ListItem, error) {
	all, err := f.ListByKey(ctx, campaignID, systemID, key, len(f.rows)+1)
	if err != nil {
		return nil, err
	}
	var out []ListItem
	for _, it := range all {
		if strings.EqualFold(it.EntityName, name) {
			out = append(out, it)
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// The campaign-wide document shares the row map under an empty entity id,
// which no page id can be.
func (f *fakeRepo) GetCampaign(ctx context.Context, campaignID, systemID, key string) (*State, error) {
	return f.Get(ctx, campaignID, "", systemID, key)
}

func (f *fakeRepo) Change(ctx context.Context, w Write, fn ChangeFunc) error {
	cur, _ := f.Get(ctx, w.CampaignID, w.EntityID, w.SystemID, w.Key)
	if cur == nil {
		e := emptyState()
		cur = &e
	}
	gm, pub, err := fn(*cur)
	if err != nil {
		return err
	}
	w.GM, w.Public = gm, pub
	return f.Upsert(ctx, w)
}

func (f *fakeRepo) UpsertCampaign(ctx context.Context, w Write) error {
	w.EntityID = ""
	return f.Upsert(ctx, w)
}

type fakeEntities map[string]string // entity id -> campaign id

func (f fakeEntities) EntityCampaignID(_ context.Context, id string) (string, error) {
	c, ok := f[id]
	if !ok {
		return "", apperror.NewNotFound("entity not found")
	}
	return c, nil
}

type fakeSystems map[string]bool // "campaign/system" -> enabled

func (f fakeSystems) IsSystemEnabled(_ context.Context, campaignID, systemID string) (bool, error) {
	return f[campaignID+"/"+systemID], nil
}

type fakePublisher struct{ sent []string }

func (f *fakePublisher) PublishSystemStateUpdated(campaignID, entityID, systemID, key string) {
	f.sent = append(f.sent, campaignID+"/"+entityID+"/"+systemID+"/"+key)
}

func newTestService() (Service, *fakeRepo, *fakePublisher) {
	repo := newFakeRepo()
	pub := &fakePublisher{}
	svc := NewService(repo,
		fakeEntities{"npc-1": "camp-1", "other-npc": "camp-2"},
		fakeSystems{"camp-1/drawsteel": true},
		pub)
	return svc, repo, pub
}

func raw(s string) *json.RawMessage { r := json.RawMessage(s); return &r }

func errCode(err error) int {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return 0
}

func TestService_PutValidation(t *testing.T) {
	big := `{"k":"` + strings.Repeat("x", MaxHalfBytes) + `"}`
	tests := []struct {
		name     string
		campaign string
		entity   string
		system   string
		key      string
		gm       *json.RawMessage
		public   *json.RawMessage
		wantCode int
	}{
		{"ok both", "camp-1", "npc-1", "drawsteel", "negotiation", raw(`{"a":1}`), raw(`{"b":2}`), 0},
		{"ok one half", "camp-1", "npc-1", "drawsteel", "negotiation", nil, raw(`{"b":2}`), 0},
		{"key uppercase", "camp-1", "npc-1", "drawsteel", "Negotiation", raw(`{}`), nil, http.StatusUnprocessableEntity},
		{"key leading dash", "camp-1", "npc-1", "drawsteel", "-x", raw(`{}`), nil, http.StatusUnprocessableEntity},
		{"key with slash", "camp-1", "npc-1", "drawsteel", "a/b", raw(`{}`), nil, http.StatusUnprocessableEntity},
		{"key too long", "camp-1", "npc-1", "drawsteel", strings.Repeat("a", 65), raw(`{}`), nil, http.StatusUnprocessableEntity},
		{"empty key", "camp-1", "npc-1", "drawsteel", "", raw(`{}`), nil, http.StatusUnprocessableEntity},
		{"bad system id", "camp-1", "npc-1", "Draw Steel", "k", raw(`{}`), nil, http.StatusUnprocessableEntity},
		{"gm is array", "camp-1", "npc-1", "drawsteel", "k", raw(`[1]`), nil, http.StatusUnprocessableEntity},
		{"public is scalar", "camp-1", "npc-1", "drawsteel", "k", nil, raw(`3`), http.StatusUnprocessableEntity},
		{"public is string", "camp-1", "npc-1", "drawsteel", "k", nil, raw(`"x"`), http.StatusUnprocessableEntity},
		{"gm is null", "camp-1", "npc-1", "drawsteel", "k", raw(`null`), nil, http.StatusUnprocessableEntity},
		{"truncated json", "camp-1", "npc-1", "drawsteel", "k", raw(`{"a":`), nil, http.StatusUnprocessableEntity},
		{"half too big", "camp-1", "npc-1", "drawsteel", "k", raw(big), nil, http.StatusUnprocessableEntity},
		{"entity from another campaign", "camp-1", "other-npc", "drawsteel", "k", raw(`{}`), nil, http.StatusNotFound},
		{"unknown entity", "camp-1", "ghost", "drawsteel", "k", raw(`{}`), nil, http.StatusNotFound},
		{"system not enabled", "camp-1", "npc-1", "dnd5e", "k", raw(`{}`), nil, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, pub := newTestService()
			_, err := svc.Put(context.Background(), tt.campaign, tt.entity, tt.system, tt.key, tt.gm, tt.public, "user-1")
			if got := errCode(err); got != tt.wantCode {
				t.Fatalf("code = %d (err %v), want %d", got, err, tt.wantCode)
			}
			if tt.wantCode != 0 {
				if repo.upserts != 0 {
					t.Error("a rejected write must not reach the repository")
				}
				if len(pub.sent) != 0 {
					t.Error("a rejected write must not notify")
				}
			}
		})
	}
}

func TestService_PutIsPartial(t *testing.T) {
	svc, _, pub := newTestService()
	ctx := context.Background()
	put := func(gm, public *json.RawMessage) State {
		t.Helper()
		st, err := svc.Put(ctx, "camp-1", "npc-1", "drawsteel", "negotiation", gm, public, "user-1")
		if err != nil {
			t.Fatal(err)
		}
		return st
	}

	st := put(raw(`{"secret": 1}`), raw(`{"shown": 1}`))
	if string(st.GM) != `{"secret":1}` || string(st.Public) != `{"shown":1}` {
		t.Fatalf("initial = gm %s public %s", st.GM, st.Public)
	}
	// Public only: the gm half is preserved.
	st = put(nil, raw(`{"shown": 2}`))
	if string(st.GM) != `{"secret":1}` || string(st.Public) != `{"shown":2}` {
		t.Fatalf("public-only put changed gm: gm %s public %s", st.GM, st.Public)
	}
	// Gm only: the public half is preserved.
	st = put(raw(`{"secret": 2}`), nil)
	if string(st.GM) != `{"secret":2}` || string(st.Public) != `{"shown":2}` {
		t.Fatalf("gm-only put changed public: gm %s public %s", st.GM, st.Public)
	}
	// An empty object is a present half and clears it.
	st = put(raw(`{}`), nil)
	if string(st.GM) != `{}` || string(st.Public) != `{"shown":2}` {
		t.Fatalf("clearing gm: gm %s public %s", st.GM, st.Public)
	}
	if len(pub.sent) != 4 || pub.sent[0] != "camp-1/npc-1/drawsteel/negotiation" {
		t.Errorf("notifications = %v", pub.sent)
	}
}

func TestService_GetEmptyAndScoped(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	st, err := svc.Get(ctx, "camp-1", "npc-1", "drawsteel", "negotiation")
	if err != nil {
		t.Fatal(err)
	}
	if string(st.GM) != `{}` || string(st.Public) != `{}` || st.UpdatedAt != nil {
		t.Errorf("empty read = %+v", st)
	}

	if _, err := svc.Put(ctx, "camp-1", "npc-1", "drawsteel", "negotiation", raw(`{"a":1}`), nil, "u"); err != nil {
		t.Fatal(err)
	}
	// The same entity id read through another campaign is a 404, not data.
	if _, err := svc.Get(ctx, "camp-2", "npc-1", "drawsteel", "negotiation"); errCode(err) != http.StatusNotFound {
		t.Errorf("cross-campaign get code = %d, want 404 (err %v)", errCode(err), err)
	}
	if _, err := svc.Get(ctx, "camp-1", "npc-1", "BAD", "negotiation"); errCode(err) != http.StatusUnprocessableEntity {
		t.Errorf("bad system id get code = %d", errCode(err))
	}
}

func TestService_ListByKey(t *testing.T) {
	seed := func(repo *fakeRepo, campaign string, n int) {
		now := time.Now()
		for i := 0; i < n; i++ {
			id := fmt.Sprintf("e%03d", i)
			repo.rows[rowKey(campaign, id, "drawsteel", "negotiation")] = &State{GM: json.RawMessage(`{"g":1}`), Public: json.RawMessage(`{}`), UpdatedAt: &now}
		}
	}
	tests := []struct {
		name          string
		campaign      string
		system, key   string
		seedCount     int
		wantLen       int
		wantTruncated bool
		wantCode      int
	}{
		{"empty", "camp-1", "drawsteel", "negotiation", 0, 0, false, 0},
		{"few", "camp-1", "drawsteel", "negotiation", 3, 3, false, 0},
		{"exactly the cap is not truncated", "camp-1", "drawsteel", "negotiation", MaxListItems, MaxListItems, false, 0},
		{"over the cap is flagged", "camp-1", "drawsteel", "negotiation", MaxListItems + 1, MaxListItems, true, 0},
		{"other campaign rows never appear", "camp-2", "drawsteel", "negotiation", 0, 0, false, 0},
		{"bad system id", "camp-1", "BAD", "negotiation", 0, 0, false, http.StatusUnprocessableEntity},
		{"bad key", "camp-1", "drawsteel", "a/b", 0, 0, false, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, _ := newTestService()
			seed(repo, "camp-1", tt.seedCount)
			items, truncated, err := svc.ListByKey(context.Background(), tt.campaign, tt.system, tt.key)
			if tt.wantCode != 0 {
				if errCode(err) != tt.wantCode {
					t.Fatalf("code = %d (err %v), want %d", errCode(err), err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != tt.wantLen || truncated != tt.wantTruncated {
				t.Errorf("len=%d truncated=%v, want %d/%v", len(items), truncated, tt.wantLen, tt.wantTruncated)
			}
		})
	}
}

func TestService_ListByKeyOrdersByName(t *testing.T) {
	svc, repo, _ := newTestService()
	now := time.Now()
	repo.names = map[string]string{"a": "Zed", "b": "Alma"}
	for _, id := range []string{"a", "b"} {
		repo.rows[rowKey("camp-1", id, "drawsteel", "negotiation")] = &State{GM: json.RawMessage(`{}`), Public: json.RawMessage(`{}`), UpdatedAt: &now}
	}
	items, _, err := svc.ListByKey(context.Background(), "camp-1", "drawsteel", "negotiation")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].EntityName != "Alma" || items[1].EntityName != "Zed" {
		t.Errorf("order = %+v", items)
	}
}

// A page sorted past the listing's cap is still read by name.
func TestService_ListByKeyForPage(t *testing.T) {
	svc, repo, _ := newTestService()
	now := time.Now()
	repo.names = map[string]string{}
	for i := 0; i <= MaxListItems; i++ {
		id := fmt.Sprintf("e%03d", i)
		repo.names[id] = fmt.Sprintf("Page %03d", i)
		repo.rows[rowKey("camp-1", id, "drawsteel", "negotiation")] = &State{GM: json.RawMessage(`{}`), Public: json.RawMessage(`{}`), UpdatedAt: &now}
	}
	last := fmt.Sprintf("Page %03d", MaxListItems)
	tests := []struct {
		name     string
		page     string
		wantLen  int
		wantCode int
	}{
		{"past the listing's cap", last, 1, 0},
		{"any case, outer spaces", "  " + strings.ToLower(last) + " ", 1, 0},
		{"a page without it", "Nobody", 0, 0},
		{"no name", "  ", 0, http.StatusUnprocessableEntity},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items, truncated, err := svc.ListByKeyForPage(context.Background(), "camp-1", "drawsteel", "negotiation", tt.page)
			if tt.wantCode != 0 {
				if errCode(err) != tt.wantCode {
					t.Fatalf("code = %d (err %v), want %d", errCode(err), err, tt.wantCode)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != tt.wantLen || truncated {
				t.Errorf("len=%d truncated=%v, want %d/false", len(items), truncated, tt.wantLen)
			}
		})
	}
}

func TestService_CampaignState(t *testing.T) {
	svc, repo, pub := newTestService()
	ctx := context.Background()

	st, err := svc.GetCampaign(ctx, "camp-1", "drawsteel", "party")
	if err != nil {
		t.Fatal(err)
	}
	if string(st.GM) != `{}` || string(st.Public) != `{}` || st.UpdatedAt != nil {
		t.Errorf("empty read = %+v", st)
	}

	if _, err := svc.PutCampaign(ctx, "camp-1", "drawsteel", "party", raw(`{"handles": 1200}`), nil, "u"); err != nil {
		t.Fatal(err)
	}
	st, err = svc.PutCampaign(ctx, "camp-1", "drawsteel", "party", nil, raw(`{"shown": 1}`), "u")
	if err != nil {
		t.Fatal(err)
	}
	if string(st.GM) != `{"handles":1200}` || string(st.Public) != `{"shown":1}` {
		t.Errorf("partial put: gm %s public %s", st.GM, st.Public)
	}
	// Another campaign reads its own, empty document.
	if other, _ := svc.GetCampaign(ctx, "camp-2", "drawsteel", "party"); string(other.GM) != `{}` {
		t.Errorf("campaign document leaked across campaigns: %s", other.GM)
	}
	// A page's document under the same key is a different document.
	if page, _ := svc.Get(ctx, "camp-1", "npc-1", "drawsteel", "party"); string(page.GM) != `{}` {
		t.Errorf("campaign document read as a page's: %s", page.GM)
	}
	if len(pub.sent) != 0 {
		t.Errorf("campaign writes notified %v", pub.sent)
	}

	before := repo.upserts
	for _, bad := range []struct {
		name, system, key string
		gm                *json.RawMessage
		want              int
	}{
		{"system not enabled", "dnd5e", "party", raw(`{}`), http.StatusUnprocessableEntity},
		{"bad key", "drawsteel", "Party", raw(`{}`), http.StatusUnprocessableEntity},
		{"gm is null", "drawsteel", "party", raw(`null`), http.StatusUnprocessableEntity},
		{"gm is array", "drawsteel", "party", raw(`[]`), http.StatusUnprocessableEntity},
	} {
		if _, err := svc.PutCampaign(ctx, "camp-1", bad.system, bad.key, bad.gm, nil, "u"); errCode(err) != bad.want {
			t.Errorf("%s: code = %d (err %v), want %d", bad.name, errCode(err), err, bad.want)
		}
	}
	if repo.upserts != before {
		t.Error("a rejected campaign write reached the repository")
	}
}
