package syncapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

var errNotFoundForTest = apperror.NewNotFound("sync problem not found")

// fakeAttention records what the observer and the handlers ask of the store.
type fakeAttention struct {
	mu       sync.Mutex
	opened   []AttentionItem
	closed   []string
	items    map[int64]*AttentionItem
	resolved map[int64]string
	reopened []int64
	count    int
}

func (f *fakeAttention) Open(_ context.Context, _ string, it *AttentionItem) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, *it)
	return int64(len(f.opened)), nil
}
func (f *fakeAttention) CloseFixed(_ context.Context, _ string, resourceID, call string, _ time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, resourceID+" "+call)
	return 1, nil
}
func (f *fakeAttention) ListOpen(context.Context, string, int) ([]AttentionItem, error) {
	var out []AttentionItem
	for _, it := range f.items {
		if it.ResolvedAt == nil {
			out = append(out, *it)
		}
	}
	return out, nil
}
func (f *fakeAttention) CountOpen(context.Context, string) (int, error) { return f.count, nil }
func (f *fakeAttention) Get(_ context.Context, _ string, id int64) (*AttentionItem, error) {
	if it, ok := f.items[id]; ok {
		return it, nil
	}
	return nil, errNotFoundForTest
}
func (f *fakeAttention) Resolve(_ context.Context, _ string, id int64, _ string, resolution string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if it, ok := f.items[id]; ok {
		if it.ResolvedAt != nil {
			return apperror.NewConflict("this sync problem was already settled")
		}
		it.ResolvedAt, it.Resolution = &at, resolution
	}
	if f.resolved == nil {
		f.resolved = map[int64]string{}
	}
	f.resolved[id] = resolution
	return nil
}
func (f *fakeAttention) Reopen(_ context.Context, _ string, id int64, resolution string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if it, ok := f.items[id]; ok && it.Resolution == resolution {
		it.ResolvedAt, it.Resolution = nil, ""
	}
	delete(f.resolved, id)
	f.reopened = append(f.reopened, id)
	return nil
}
func (f *fakeAttention) PruneOlderThan(context.Context, time.Time) (int64, error) { return 0, nil }

type stubHistoryRepo struct {
	SyncHistoryRepository
	next int64
}

func (s *stubHistoryRepo) Insert(context.Context, string, *SyncEvent) (int64, error) {
	s.next++
	return s.next, nil
}

func TestObserveAttention_OpensAndClosesFromStoredRows(t *testing.T) {
	att := &fakeAttention{}
	repo := ObserveAttention(&stubHistoryRepo{}, att)
	ctx := context.Background()
	at := time.Now()
	gone := SyncEvent{OccurredAt: at, ReportedBy: reportedByChronicle, Direction: DirToChronicle, Kind: "page", ResourceID: "p-bell", ResourceName: "The Drowned Bell", Call: "PUT /entities/:entityID/fields", Status: "404", Message: "not found"}
	if _, err := repo.Insert(ctx, "c1", &gone); err != nil {
		t.Fatal(err)
	}
	ok := gone
	ok.Status, ok.OK, ok.Message = "200", true, ""
	if _, err := repo.Insert(ctx, "c1", &ok); err != nil {
		t.Fatal(err)
	}
	quiet := SyncEvent{OccurredAt: at, ReportedBy: reportedByChronicle, Direction: DirToChronicle, Call: "PUT /entities/:entityID/fields", Status: "429", ResourceID: "p-bell"}
	if _, err := repo.Insert(ctx, "c1", &quiet); err != nil {
		t.Fatal(err)
	}
	if len(att.opened) != 1 {
		t.Fatalf("opened %d problems, want 1: %+v", len(att.opened), att.opened)
	}
	got := att.opened[0]
	if got.Kind != AttentionFailed || got.ResourceID != "p-bell" || got.ResourceName != "The Drowned Bell" || got.Status != "404" || got.EventID == nil || *got.EventID != 1 || !got.OpenedAt.Equal(at) {
		t.Fatalf("opened %+v", got)
	}
	if strings.Join(att.closed, "|") != "p-bell PUT /entities/:entityID/fields" {
		t.Fatalf("closed %v", att.closed)
	}
}

func TestClashCopies(t *testing.T) {
	s := func(v string) *string { return &v }
	editorDoc := `{"type":"doc","content":[]}`
	cases := []struct {
		name      string
		stored    entities.Entity
		sentName  *string
		sentEntry *string
		sentNull  bool
		wantF     ClashCopy
		wantC     ClashCopy
	}{
		{"words only", entities.Entity{Name: "Captain Ressa", EntryHTML: s("<p>smugglers</p>")}, nil, s("  <p>north road</p> "), false,
			ClashCopy{Entry: s("<p>north road</p>")}, ClashCopy{Entry: s("<p>smugglers</p>")}},
		{"name and words", entities.Entity{Name: "Captain Ressa", EntryHTML: s("<p>a</p>")}, s(" Ressa "), s("<p>b</p>"), false,
			ClashCopy{Name: s("Ressa"), Entry: s("<p>b</p>")}, ClashCopy{Name: s("Captain Ressa"), Entry: s("<p>a</p>")}},
		{"a script never survives into a copy", entities.Entity{Name: "X"}, nil, s(`<p>hi</p><script>alert(1)</script>`), false,
			ClashCopy{Entry: s("<p>hi</p>")}, ClashCopy{Entry: s("")}},
		{"Chronicle's editor text is kept as written", entities.Entity{Name: "X", Entry: s(editorDoc), EntryHTML: s("<p></p>")}, nil, s("<p>b</p>"), false,
			ClashCopy{Entry: s("<p>b</p>")}, ClashCopy{Entry: s(editorDoc)}},
		{"a cleared page", entities.Entity{Name: "X", EntryHTML: s("<p>a</p>")}, nil, nil, true,
			ClashCopy{Entry: s("")}, ClashCopy{Entry: s("<p>a</p>")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, ch := clashCopies(&c.stored, c.sentName, c.sentEntry, c.sentNull)
			if !sameCopy(f, c.wantF) || !sameCopy(ch, c.wantC) {
				t.Fatalf("got Foundry %s / Chronicle %s", showCopy(f), showCopy(ch))
			}
		})
	}
}

func sameCopy(got *ClashCopy, want ClashCopy) bool {
	eq := func(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
	return got != nil && eq(got.Name, want.Name) && eq(got.Entry, want.Entry)
}

func showCopy(c *ClashCopy) string {
	if c == nil {
		return "<nil>"
	}
	v := func(p *string) string {
		if p == nil {
			return "-"
		}
		return *p
	}
	return "{name " + v(c.Name) + ", entry " + v(c.Entry) + "}"
}

// clashingEntities refuses every save as stale, as the entity service does
// when the page changed since the sender read it.
type clashingEntities struct {
	stubEntityServiceForPartialUpdate
}

func (*clashingEntities) Update(context.Context, string, entities.UpdateEntityInput) (*entities.Entity, error) {
	return nil, apperror.NewConflict("page changed since you read it")
}

func TestUpdateEntity_KeepsBothVersionsOfAClash(t *testing.T) {
	att := &fakeAttention{}
	h := NewAPIHandler(nil, &clashingEntities{}, stubCampaignSvcOwner{}, nil)
	h.history = &SyncHistoryHandler{attention: att}

	c, _ := newPartialUpdateContext(http.MethodPut, "/api/v1/campaigns/camp-1/entities/ent-1",
		`{"entry":"<p>Met at the north road.</p>","expected_updated_at":"2026-12-01T10:00:00Z"}`)
	err := h.UpdateEntity(c)
	if apperror.SafeCode(err) != http.StatusConflict {
		t.Fatalf("UpdateEntity = %v; the module must still get its 409", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		att.mu.Lock()
		n := len(att.opened)
		att.mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	att.mu.Lock()
	defer att.mu.Unlock()
	if len(att.opened) != 1 {
		t.Fatalf("clash kept %d times; want once", len(att.opened))
	}
	got := att.opened[0]
	if got.Kind != AttentionClash || got.ResourceID != "ent-1" || got.ResourceName != "Shadow Contact" {
		t.Fatalf("clash item = %+v", got)
	}
	if got.Foundry.Name != nil || got.Foundry.Entry == nil || *got.Foundry.Entry != "<p>Met at the north road.</p>" {
		t.Fatalf("Foundry's copy = %s; want only the words it sent", showCopy(got.Foundry))
	}
	if got.Chronicle.Entry == nil {
		t.Fatal("Chronicle's copy of the words was not kept")
	}
}

func TestUpdateEntity_NoClashKeptWithoutTheStore(t *testing.T) {
	h := NewAPIHandler(nil, &clashingEntities{}, stubCampaignSvcOwner{}, nil)
	c, _ := newPartialUpdateContext(http.MethodPut, "/api/v1/campaigns/camp-1/entities/ent-1",
		`{"name":"x","expected_updated_at":"2026-12-01T10:00:00Z"}`)
	if err := h.UpdateEntity(c); apperror.SafeCode(err) != http.StatusConflict {
		t.Fatalf("UpdateEntity = %v; want the 409 unchanged", err)
	}
}
