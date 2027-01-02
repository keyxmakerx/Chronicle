package entities

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// memSheetHistory is an in-memory SheetHistoryStore.
type memSheetHistory struct {
	rows   []SheetHistoryEntry
	access []SheetHistoryAccess
	nextID int64
}

func (m *memSheetHistory) Last(_ context.Context, entityID string) (*SheetHistoryEntry, error) {
	for i := len(m.rows) - 1; i >= 0; i-- {
		if m.rows[i].EntityID == entityID {
			e := m.rows[i]
			return &e, nil
		}
	}
	return nil, nil
}

func (m *memSheetHistory) Add(_ context.Context, e *SheetHistoryEntry) error {
	m.nextID++
	e.ID = m.nextID
	m.rows = append(m.rows, *e)
	return nil
}

func (m *memSheetHistory) Fold(_ context.Context, id int64, readAt time.Time, changes []SheetFieldChange, now time.Time) (bool, error) {
	for i := range m.rows {
		if m.rows[i].ID == id && m.rows[i].UpdatedAt.Equal(readAt) {
			m.rows[i].Changes, m.rows[i].UpdatedAt = changes, now
			return true, nil
		}
	}
	return false, nil
}

func (m *memSheetHistory) Delete(_ context.Context, id int64) error {
	for i := range m.rows {
		if m.rows[i].ID == id {
			m.rows = append(m.rows[:i], m.rows[i+1:]...)
			return nil
		}
	}
	return nil
}

func (m *memSheetHistory) List(_ context.Context, entityID string, limit int) ([]SheetHistoryEntry, error) {
	var out []SheetHistoryEntry
	for i := len(m.rows) - 1; i >= 0 && len(out) < limit; i-- {
		if m.rows[i].EntityID == entityID {
			out = append(out, m.rows[i])
		}
	}
	return out, nil
}

func (m *memSheetHistory) ListSynced(_ context.Context, campaignID string, since time.Time, _ int) ([]SheetHistoryEntry, error) {
	var out []SheetHistoryEntry
	for i := len(m.rows) - 1; i >= 0; i-- {
		if r := m.rows[i]; r.CampaignID == campaignID && r.SourceKind == "foundry" && !r.UpdatedAt.Before(since) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memSheetHistory) ListCampaign(_ context.Context, campaignID string, limit int) ([]SheetHistoryEntry, error) {
	var out []SheetHistoryEntry
	for i := len(m.rows) - 1; i >= 0 && len(out) < limit; i-- {
		if m.rows[i].CampaignID == campaignID {
			out = append(out, m.rows[i])
		}
	}
	return out, nil
}

func (m *memSheetHistory) Get(_ context.Context, entityID string, id int64) (*SheetHistoryEntry, error) {
	for _, r := range m.rows {
		if r.EntityID == entityID && r.ID == id {
			return &r, nil
		}
	}
	return nil, nil
}

func (m *memSheetHistory) Before(ctx context.Context, entityID string, id int64, limit int) ([]SheetHistoryEntry, error) {
	all, err := m.List(ctx, entityID, len(m.rows))
	var out []SheetHistoryEntry
	for _, r := range all {
		if r.ID < id && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, err
}

func (m *memSheetHistory) Since(_ context.Context, entityID string, id int64, limit int) ([]SheetHistoryEntry, error) {
	var out []SheetHistoryEntry
	for _, r := range m.rows {
		if r.EntityID == entityID && r.ID > id && len(out) < limit {
			out = append(out, r)
		}
	}
	return out, nil
}

func (m *memSheetHistory) Prune(context.Context, string, time.Time, int, int) error { return nil }

func (m *memSheetHistory) Access(context.Context, string) ([]SheetHistoryAccess, error) {
	return m.access, nil
}

func (m *memSheetHistory) SetAccess(_ context.Context, _, audience string, until *time.Time, _ string) error {
	_ = m.RemoveAccess(context.Background(), "", audience)
	m.access = append(m.access, SheetHistoryAccess{Audience: audience, Until: until})
	return nil
}

func (m *memSheetHistory) RemoveAccess(_ context.Context, _, audience string) error {
	var keep []SheetHistoryAccess
	for _, a := range m.access {
		if a.Audience != audience {
			keep = append(keep, a)
		}
	}
	m.access = keep
	return nil
}

// recordingWriter keeps the patches a put-back writes and the door it used.
type recordingWriter struct {
	patches []map[string]any
	sources []changesource.Source
}

func (w *recordingWriter) MergeFields(ctx context.Context, _ string, patch map[string]any) error {
	w.patches = append(w.patches, patch)
	src, _ := changesource.From(ctx)
	w.sources = append(w.sources, src)
	return nil
}

func foundryCtx() context.Context {
	return changesource.With(context.Background(), changesource.Source{Kind: changesource.KindFoundry, UserID: "key"})
}

func webCtx(user string) context.Context {
	return changesource.With(context.Background(), changesource.Source{Kind: changesource.KindWeb, UserID: user})
}

func TestDiffSheetFields(t *testing.T) {
	old := map[string]any{"level": float64(1), "domains": []any{"Life", "War"}, "kit": "Sword", "same": float64(3)}
	now := map[string]any{"level": 2, "domains": []any{"Life"}, "same": 3, "new": "x"}
	got := diffSheetFields(old, now)
	var keys []string
	for _, c := range got {
		keys = append(keys, c.Key)
	}
	// An int and a float64 of the same number are the same value.
	if want := []string{"domains", "kit", "level", "new"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	if got[1].New != nil || got[3].Old != nil {
		t.Errorf("a blank side must be nil: %+v", got)
	}
}

func TestSheetFoldsInto(t *testing.T) {
	now := time.Date(2026, 12, 4, 21, 14, 0, 0, time.UTC)
	last := &SheetHistoryEntry{SourceKind: changesource.KindFoundry, UserID: "key",
		Changes: []SheetFieldChange{{Key: "stamina"}}, CreatedAt: now.Add(-5 * time.Minute), UpdatedAt: now.Add(-time.Minute)}
	stamina := []SheetFieldChange{{Key: "stamina"}}
	cases := []struct {
		name   string
		last   *SheetHistoryEntry
		kind   string
		user   string
		change []SheetFieldChange
		at     time.Time
		want   bool
	}{
		{"a Foundry tick on the same field folds", last, changesource.KindFoundry, "key", stamina, now, true},
		{"a person's press never folds", &SheetHistoryEntry{SourceKind: changesource.KindWeb, UserID: "u", Changes: stamina, CreatedAt: now, UpdatedAt: now}, changesource.KindWeb, "u", stamina, now, false},
		{"a shop buy never folds", &SheetHistoryEntry{SourceKind: changesource.KindShop, UserID: "u", Changes: stamina, CreatedAt: now, UpdatedAt: now}, changesource.KindShop, "u", stamina, now, false},
		{"a stash move never folds", &SheetHistoryEntry{SourceKind: changesource.KindStash, UserID: "u", Changes: stamina, CreatedAt: now, UpdatedAt: now}, changesource.KindStash, "u", stamina, now, false},
		{"a crafting step never folds", &SheetHistoryEntry{SourceKind: changesource.KindCraft, UserID: "u", Changes: stamina, CreatedAt: now, UpdatedAt: now}, changesource.KindCraft, "u", stamina, now, false},
		{"a push touching a new field starts a row", last, changesource.KindFoundry, "key", []SheetFieldChange{{Key: "domains"}}, now, false},
		{"another account starts a row", last, changesource.KindFoundry, "other", stamina, now, false},
		{"after the window it starts a row", last, changesource.KindFoundry, "key", stamina, now.Add(15 * time.Minute), false},
		{"no row yet", nil, changesource.KindFoundry, "key", stamina, now, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sheetFoldsInto(tc.last, tc.kind, "", tc.user, tc.change, tc.at); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFoldSheetChanges(t *testing.T) {
	last := []SheetFieldChange{{Key: "stamina", Old: float64(21), New: float64(17)}, {Key: "recoveries", Old: float64(8), New: float64(7)}}
	got := foldSheetChanges(last, []SheetFieldChange{{Key: "stamina", Old: float64(17), New: float64(12)}, {Key: "recoveries", Old: float64(7), New: float64(8)}})
	want := []SheetFieldChange{{Key: "stamina", Old: float64(21), New: float64(12)}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v (a field back where it began drops out)", got, want)
	}
}

func TestSheetUndoPatch(t *testing.T) {
	row := &SheetHistoryEntry{Changes: []SheetFieldChange{
		{Key: "domains", Old: []any{"Life", "War"}, New: []any{"Life"}},
		{Key: "traits", Old: []any{"Perseverance"}},
		{Key: "stamina", Old: float64(20), New: float64(15)},
	}}
	current := map[string]any{"domains": []any{"Life"}, "stamina": float64(9)}

	patch, skipped := sheetUndoPatch(row, nil, current)
	if !reflect.DeepEqual(skipped, []string{"stamina"}) {
		t.Errorf("a field changed again since is left: skipped = %v", skipped)
	}
	if _, ok := patch["stamina"]; ok || len(patch) != 2 {
		t.Errorf("patch = %v", patch)
	}

	// Picked by name, it is put back even though it changed since.
	patch, skipped = sheetUndoPatch(row, []string{"stamina"}, current)
	if len(skipped) != 0 || patch["stamina"] != float64(20) || len(patch) != 1 {
		t.Errorf("picked: patch = %v skipped = %v", patch, skipped)
	}
}

func TestSheetBackToPatch(t *testing.T) {
	later := []SheetHistoryEntry{
		{ID: 5, Changes: []SheetFieldChange{{Key: "stamina", Old: float64(15), New: float64(10)}}},
		{ID: 4, Changes: []SheetFieldChange{{Key: "stamina", Old: float64(20), New: float64(15)}, {Key: "level", Old: float64(1), New: float64(2)}}},
	}
	got := sheetBackToPatch(later, map[string]any{"stamina": float64(10), "level": float64(2)})
	want := map[string]any{"stamina": float64(20), "level": float64(1)}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v (each field takes its value from before the first later row)", got, want)
	}
}

func TestSheetTakenAwayAndText(t *testing.T) {
	changes := []SheetFieldChange{
		{Key: "domains", Old: []any{"Life", "War"}, New: []any{"Life"}},
		{Key: "traits", Old: []any{map[string]any{"name": "Perseverance"}, map[string]any{"name": "Staying Power"}}},
		{Key: "stamina", Old: float64(21), New: float64(17)},
	}
	changes = append(changes, SheetFieldChange{Key: "age", Old: "31", New: "32"}, SheetFieldChange{Key: "kit", Old: "Sword"})
	if got := sheetTakenAway(changes); got != 4 {
		t.Errorf("taken away = %d, want 4 (War, two traits and the cleared kit; a changed age takes nothing)", got)
	}
	for v, want := range map[string]any{"none": nil, "17": float64(17), "Life, War": []any{"Life", "War"}, "yes": true} {
		if got := historyValueText(want); got != v {
			t.Errorf("historyValueText(%v) = %q, want %q", want, got, v)
		}
	}
}

func TestSheetHistoryService_Records(t *testing.T) {
	store := &memSheetHistory{}
	svc := NewSheetHistoryService(store, &recordingWriter{})
	clock := time.Date(2026, 12, 4, 21, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return clock }
	e := &Entity{ID: "tyne", CampaignID: "c1"}

	// Two presses by a person are two rows, so one slip undoes alone.
	_ = svc.FieldsChanged(webCtx("u1"), e, map[string]any{"recoveries": float64(8)}, map[string]any{"recoveries": float64(7)})
	_ = svc.FieldsChanged(webCtx("u1"), e, map[string]any{"recoveries": float64(7)}, map[string]any{"recoveries": float64(6)})
	if len(store.rows) != 2 {
		t.Fatalf("person's presses: %d rows, want 2", len(store.rows))
	}
	// Foundry ticks on one field fold; a push on another field gets its own row.
	clock = clock.Add(time.Minute)
	_ = svc.FieldsChanged(foundryCtx(), e, map[string]any{"stamina": float64(21)}, map[string]any{"stamina": float64(17)})
	clock = clock.Add(time.Minute)
	_ = svc.FieldsChanged(foundryCtx(), e, map[string]any{"stamina": float64(17)}, map[string]any{"stamina": float64(12)})
	clock = clock.Add(time.Minute)
	_ = svc.FieldsChanged(foundryCtx(), e, map[string]any{"domains": []any{"Life", "War"}}, map[string]any{"domains": []any{"Life"}})
	if len(store.rows) != 4 {
		t.Fatalf("after Foundry: %d rows, want 4", len(store.rows))
	}
	if c := store.rows[2].Changes[0]; c.Old != float64(21) || c.New != float64(12) {
		t.Errorf("folded stamina = %+v, want 21 → 12", c)
	}
	if store.rows[2].UserID != "key" || store.rows[2].SourceKind != changesource.KindFoundry {
		t.Errorf("door not kept: %+v", store.rows[2])
	}
	// A write that changes nothing adds nothing.
	_ = svc.FieldsChanged(webCtx("u1"), e, map[string]any{"a": float64(1)}, map[string]any{"a": 1})
	if len(store.rows) != 4 {
		t.Errorf("unchanged write added a row")
	}
}

func TestSheetHistoryService_UndoAndBackTo(t *testing.T) {
	store := &memSheetHistory{}
	w := &recordingWriter{}
	svc := NewSheetHistoryService(store, w)
	e := &Entity{ID: "tyne", CampaignID: "c1"}
	_ = svc.FieldsChanged(webCtx("dm"), e, map[string]any{"level": float64(1)}, map[string]any{"level": float64(2)})
	_ = svc.FieldsChanged(foundryCtx(), e,
		map[string]any{"domains": []any{"Life", "War"}, "recoveries": float64(8)},
		map[string]any{"domains": []any{"Life"}, "recoveries": float64(7)})
	e.FieldsData = map[string]any{"level": float64(2), "domains": []any{"Life"}, "recoveries": float64(7)}

	// A player may put back only their own numbers: the domain stays.
	onlyRecoveries := func(k string) bool { return k == "recoveries" }
	res, err := svc.Undo(context.Background(), e, 2, nil, "player", SheetPutGate{Allowed: onlyRecoveries})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Put, []string{"recoveries"}) || !reflect.DeepEqual(res.Refused, []string{"domains"}) || len(res.Skipped) != 0 {
		t.Errorf("player undo = %+v", res)
	}
	if got := w.patches[0]; !reflect.DeepEqual(got, map[string]any{"recoveries": float64(8)}) {
		t.Errorf("patch = %v", got)
	}
	if src := w.sources[0]; src.Kind != changesource.KindWeb || src.Label != SheetHistoryLabel || src.UserID != "player" {
		t.Errorf("a put-back must be marked as one: %+v", src)
	}

	// Go back to the level-up: everything after it returns.
	if _, err := svc.BackTo(context.Background(), e, 1, "dm", SheetPutGate{}); err != nil {
		t.Fatal(err)
	}
	if got := w.patches[1]; !reflect.DeepEqual(got, map[string]any{"domains": []any{"Life", "War"}, "recoveries": float64(8)}) {
		t.Errorf("back-to patch = %v", got)
	}

	if _, err := svc.Undo(context.Background(), e, 99, nil, "dm", SheetPutGate{}); err == nil {
		t.Error("a row that is gone must say so")
	}
}

func TestSheetHistoryService_Access(t *testing.T) {
	store := &memSheetHistory{}
	svc := NewSheetHistoryService(store, &recordingWriter{})
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	ctx := context.Background()
	if err := svc.SetAccess(ctx, "c1", SheetAudiencePlayers, "day", "dm"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetAccess(ctx, "c1", SheetAudienceScribes, "always", "dm"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetAccess(ctx, "c1", "everyone", "always", "dm"); err == nil {
		t.Error("an unknown audience must be refused")
	}
	open, _ := svc.Access(ctx, "c1")
	if len(open) != 2 || open[SheetAudienceScribes].Until != nil {
		t.Fatalf("access = %+v", open)
	}
	now = now.Add(25 * time.Hour)
	open, _ = svc.Access(ctx, "c1")
	if _, ok := open[SheetAudiencePlayers]; ok {
		t.Error("a day's access must run out")
	}
	_ = svc.SetAccess(ctx, "c1", SheetAudienceScribes, "off", "dm")
	if open, _ = svc.Access(ctx, "c1"); len(open) != 0 {
		t.Errorf("off must take access back: %+v", open)
	}
}

// TestSheetHistoryHandler_Access pins who opens a sheet's history and what
// they see: the Director team always, everyone else only with access, and a
// GM-only field never reaches someone who may not see it.
func TestSheetHistoryHandler_Access(t *testing.T) {
	et := &EntityType{ID: 7, Name: "Character", Fields: []FieldDefinition{
		{Key: "recoveries", Label: "Recoveries", Play: &FieldPlay{Edit: playEditOwner, Kind: playKindResource}},
		{Key: "domains", Label: "Domains"},
		{Key: "secret", Label: "Weakness", GMOnly: true},
	}}
	owner := "player1"
	newEntity := func() *Entity {
		return &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, Name: "Tyne", OwnerUserID: &owner,
			FieldsData: map[string]any{"recoveries": float64(7), "domains": []any{"Life"}, "secret": "fire"}}
	}
	seed := func(store *memSheetHistory) {
		store.rows = []SheetHistoryEntry{{ID: 1, EntityID: "e1", CampaignID: "c1", SourceKind: changesource.KindFoundry, Changes: []SheetFieldChange{
			{Key: "domains", Old: []any{"Life", "War"}, New: []any{"Life"}},
			{Key: "recoveries", Old: float64(8), New: float64(7)},
			{Key: "secret", Old: "ice", New: "fire"},
			{Key: "retired_weakness", Old: "old", New: "new"},
		}}}
	}
	cases := []struct {
		name       string
		role       campaigns.Role
		dmGrant    bool
		user       string
		access     []SheetHistoryAccess
		canView    bool
		want404    bool
		wantSecret bool
		wantUndo   bool
	}{
		{"owner sees everything", campaigns.RoleOwner, false, "dm", nil, true, false, true, true},
		{"co-DM sees everything", campaigns.RoleScribe, true, "codm", nil, true, false, true, true},
		{"scribe without access gets 404", campaigns.RoleScribe, false, "s1", nil, true, true, false, false},
		{"scribe with access sees no GM-only field", campaigns.RoleScribe, false, "s1", []SheetHistoryAccess{{Audience: SheetAudienceScribes}}, true, false, false, false},
		{"player without access gets 404", campaigns.RolePlayer, false, owner, nil, true, true, false, false},
		{"player with access on own hero", campaigns.RolePlayer, false, owner, []SheetHistoryAccess{{Audience: SheetAudiencePlayers}}, true, false, false, true},
		{"player with access on another hero gets 404", campaigns.RolePlayer, false, "player2", []SheetHistoryAccess{{Audience: SheetAudiencePlayers}}, true, true, false, false},
		{"owner who can't see the page gets 404", campaigns.RoleOwner, false, "dm", nil, false, true, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &memSheetHistory{access: tc.access}
			seed(store)
			h := &Handler{service: &stubSvcForPeek{entity: newEntity(), etype: et, canView: tc.canView},
				sheetHistory: NewSheetHistoryService(store, &recordingWriter{})}
			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/campaigns/c1/entities/e1/sheet-history", nil)
			req.Header.Set("HX-Request", "true")
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}})
			c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: tc.role, IsDmGranted: tc.dmGrant})
			auth.SetSession(c, &auth.Session{UserID: tc.user})
			err := h.SheetHistory(c)
			if tc.want404 {
				var ae *apperror.AppError
				if !errors.As(err, &ae) || ae.Code != http.StatusNotFound {
					t.Fatalf("want 404, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			out := rec.Body.String()
			if !strings.Contains(out, "Domains") || !strings.Contains(out, "Life, War") {
				t.Errorf("history missing: %s", out)
			}
			if got := strings.Contains(out, "Weakness"); got != tc.wantSecret {
				t.Errorf("GM-only field shown=%v, want %v", got, tc.wantSecret)
			}
			// A key the page no longer has shows only to the Director team.
			if got := strings.Contains(out, "retired_weakness"); got != tc.wantSecret {
				t.Errorf("field no longer on the page shown=%v, want %v", got, tc.wantSecret)
			}
			if got := strings.Contains(out, "Undo this change"); got != tc.wantUndo {
				t.Errorf("Undo shown=%v, want %v", got, tc.wantUndo)
			}
			if got := strings.Contains(out, "Who else can use sheet history"); got != (tc.role >= campaigns.RoleOwner || tc.dmGrant) {
				t.Errorf("access box shown=%v to a non-Director", got)
			}
		})
	}
}

// A companion hidden from players after its tie opens no sheet history to
// its player, even with player access on; a private hero still does.
func TestSheetHistoryHandler_HiddenCompanion(t *testing.T) {
	et := &EntityType{ID: 7, Name: "Creature", Fields: []FieldDefinition{{Key: "stamina", Label: "Stamina"}}}
	owner := "player1"
	for _, tc := range []struct {
		name    string
		tied    bool
		want404 bool
	}{
		{"a private companion", true, true},
		{"a private hero", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &memSheetHistory{access: []SheetHistoryAccess{{Audience: SheetAudiencePlayers}}}
			store.rows = []SheetHistoryEntry{{ID: 1, EntityID: "e1", CampaignID: "c1", SourceKind: changesource.KindWeb,
				Changes: []SheetFieldChange{{Key: "stamina", Old: float64(8), New: float64(7)}}}}
			ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, Name: "Ash", OwnerUserID: &owner, IsPrivate: true,
				FieldsData: map[string]any{"stamina": float64(7)}}
			h := &Handler{service: &stubSvcForPeek{entity: ent, etype: et, canView: true, tied: tc.tied},
				sheetHistory: NewSheetHistoryService(store, &recordingWriter{})}
			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/campaigns/c1/entities/e1/sheet-history", nil)
			req.Header.Set("HX-Request", "true")
			c := e.NewContext(req, httptest.NewRecorder())
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}})
			c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RolePlayer})
			auth.SetSession(c, &auth.Session{UserID: owner})
			err := h.SheetHistory(c)
			var ae *apperror.AppError
			if got := errors.As(err, &ae) && ae.Code == http.StatusNotFound; got != tc.want404 {
				t.Fatalf("404 = %v, want %v (err %v)", got, tc.want404, err)
			}
		})
	}
}

// TestSheetHistoryHandler_PlayerUndoKeepsPicks: a player with access who
// undoes a Foundry push gets their number back, never the domain.
func TestSheetHistoryHandler_PlayerUndoKeepsPicks(t *testing.T) {
	et := &EntityType{ID: 7, Fields: []FieldDefinition{
		{Key: "recoveries", Label: "Recoveries", Play: &FieldPlay{Edit: playEditOwner, Kind: playKindResource}},
		{Key: "domains", Label: "Domains"},
	}}
	owner := "player1"
	ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, Name: "Tyne", OwnerUserID: &owner,
		FieldsData: map[string]any{"recoveries": float64(7), "domains": []any{"Life"}}}
	store := &memSheetHistory{access: []SheetHistoryAccess{{Audience: SheetAudiencePlayers}}}
	store.rows = []SheetHistoryEntry{{ID: 1, EntityID: "e1", CampaignID: "c1", Changes: []SheetFieldChange{
		{Key: "domains", Old: []any{"Life", "War"}, New: []any{"Life"}},
		{Key: "recoveries", Old: float64(8), New: float64(7)},
	}}}
	w := &recordingWriter{}
	h := &Handler{service: &stubSvcForPeek{entity: ent, etype: et, canView: true}, sheetHistory: NewSheetHistoryService(store, w)}
	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/campaigns/c1/entities/e1/sheet-history/1/undo", strings.NewReader(url.Values{}.Encode()))
	req.Header.Set("HX-Request", "true")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}, {Name: "hid", Value: "1"}})
	c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RolePlayer})
	auth.SetSession(c, &auth.Session{UserID: owner})
	if err := h.UndoSheetChange(c); err != nil {
		t.Fatal(err)
	}
	if len(w.patches) != 1 || !reflect.DeepEqual(w.patches[0], map[string]any{"recoveries": float64(8)}) {
		t.Fatalf("patches = %v", w.patches)
	}
	// Every put-back is a new address, so the page loads afresh; a refused
	// field is never counted in the note.
	loc := rec.Header().Get("HX-Redirect")
	if !strings.HasPrefix(loc, "/campaigns/c1/entities/e1?sheet_put=") || !strings.HasSuffix(loc, "#sheet-history") || strings.Contains(loc, "sheet_skipped") {
		t.Errorf("redirect = %q", loc)
	}
}

// TestSheetHistoryHandler_NothingTicked: the form with tick boxes, sent with
// none ticked, puts nothing back; the plain Undo still means all of it, and a
// put-back that changed nothing says so.
func TestSheetHistoryHandler_NothingTicked(t *testing.T) {
	owner := "gm"
	send := func(form url.Values, age string) (*recordingWriter, *httptest.ResponseRecorder, error) {
		ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, FieldsData: map[string]any{"title": "two", "age": age}}
		et := &EntityType{ID: 7, Fields: []FieldDefinition{{Key: "title", Label: "Title"}, {Key: "age", Label: "Age"}}}
		store := &memSheetHistory{rows: []SheetHistoryEntry{{ID: 1, EntityID: "e1", CampaignID: "c1", Changes: []SheetFieldChange{{Key: "age", Old: "uno", New: "dos"}}}}}
		w := &recordingWriter{}
		h := &Handler{service: &stubSvcForPeek{entity: ent, etype: et, canView: true}, sheetHistory: NewSheetHistoryService(store, w)}
		req := httptest.NewRequest(http.MethodPost, "/campaigns/c1/entities/e1/sheet-history/1/undo", strings.NewReader(form.Encode()))
		req.Header.Set("HX-Request", "true")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		c := echo.New().NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}, {Name: "hid", Value: "1"}})
		c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner})
		auth.SetSession(c, &auth.Session{UserID: owner})
		return w, rec, h.UndoSheetChange(c)
	}

	w, _, err := send(url.Values{"ticked": {"1"}}, "dos")
	if apperror.SafeCode(err) != http.StatusUnprocessableEntity || len(w.patches) != 0 {
		t.Errorf("nothing ticked: %v, wrote %v", err, w.patches)
	}
	w, rec, err := send(url.Values{"ticked": {"1"}, "key": {"age"}}, "dos")
	if err != nil || len(w.patches) != 1 || strings.Contains(rec.Header().Get("HX-Redirect"), "sheet_none") {
		t.Errorf("one ticked: %v, wrote %v, %s", err, w.patches, rec.Header().Get("HX-Redirect"))
	}
	w, _, err = send(url.Values{}, "dos")
	if err != nil || len(w.patches) != 1 {
		t.Errorf("plain Undo: %v, wrote %v", err, w.patches)
	}
	w, rec, err = send(url.Values{}, "tres")
	if loc := rec.Header().Get("HX-Redirect"); err != nil || len(w.patches) != 0 || !strings.Contains(loc, "sheet_none=1") || !strings.Contains(loc, "sheet_skipped=1") {
		t.Errorf("changed again since: %v, wrote %v, %s", err, w.patches, loc)
	}
}

// TestSheetHistoryService_Gate: a field the gate refuses is never counted as
// "changed again since", a judged value is refused rather than written, and
// Go back to here refuses a row older than the history reaches.
func TestSheetHistoryService_Gate(t *testing.T) {
	store := &memSheetHistory{}
	w := &recordingWriter{}
	svc := NewSheetHistoryService(store, w)
	e := &Entity{ID: "e1", CampaignID: "c1"}
	_ = svc.FieldsChanged(webCtx("dm"), e,
		map[string]any{"secret": "ice", "recoveries": float64(8)},
		map[string]any{"secret": "fire", "recoveries": float64(7)})
	e.FieldsData = map[string]any{"secret": "mud", "recoveries": float64(7)}

	notSecret := func(k string) bool { return k != "secret" }
	res, err := svc.Undo(context.Background(), e, 1, nil, "player", SheetPutGate{Allowed: notSecret})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) != 0 {
		t.Errorf("a refused field counted as changed since: %+v", res)
	}

	judge := func(patch map[string]any) map[string]error {
		return map[string]error{"recoveries": apperror.NewBadRequest("too high")}
	}
	w.patches = nil
	res, err = svc.Undo(context.Background(), e, 1, []string{"recoveries"}, "player", SheetPutGate{Allowed: notSecret, Judge: judge})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.patches) != 0 || len(res.Put) != 0 || !reflect.DeepEqual(res.Held, []string{"recoveries"}) {
		t.Errorf("a judged value was written: %+v, patches %v", res, w.patches)
	}

	for i := 0; i < sheetHistoryCeiling+1; i++ {
		_ = svc.FieldsChanged(webCtx("dm"), e, map[string]any{"n": float64(i)}, map[string]any{"n": float64(i + 1)})
	}
	if _, err := svc.BackTo(context.Background(), e, 1, "dm", SheetPutGate{}); err == nil {
		t.Error("going back past what the history reaches must be refused")
	}
}

// TestSheetHistory_LongValues: a value past the cap is kept as its hash, still
// matches the value it stands for, reads as too long, and is never put back.
func TestSheetHistory_LongValues(t *testing.T) {
	long := strings.Repeat("a", sheetValueCap+10)
	changes := diffSheetFields(map[string]any{"story": long}, map[string]any{"story": "short"})
	if len(changes) != 1 || !isSheetValueTooLong(changes[0].Old) || changes[0].New != "short" {
		t.Fatalf("changes = %+v", changes)
	}
	if b, _ := json.Marshal(changes[0].Old); len(b) > 200 {
		t.Errorf("stand-in is %d bytes", len(b))
	}
	if !sameHistoryValue(long, changes[0].Old) || sameHistoryValue(long+"b", changes[0].Old) {
		t.Error("a stand-in must match only the value it stands for")
	}
	if got := historyValueText(changes[0].Old); got != "too long to keep" {
		t.Errorf("text = %q", got)
	}
	store := &memSheetHistory{}
	w := &recordingWriter{}
	svc := NewSheetHistoryService(store, w)
	e := &Entity{ID: "e1", CampaignID: "c1"}
	_ = svc.FieldsChanged(webCtx("dm"), e, map[string]any{"story": long}, map[string]any{"story": "short"})
	e.FieldsData = map[string]any{"story": "short"}
	res, err := svc.Undo(context.Background(), e, 1, nil, "dm", SheetPutGate{})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.patches) != 0 || !reflect.DeepEqual(res.Held, []string{"story"}) {
		t.Errorf("a stand-in was written back: %+v, %v", res, w.patches)
	}
}

// TestSheetHistoryHandler_PlayerPutBackMeetsTheirLimits: a player's put-back
// meets the checks their own edit would, so Recoveries can't come back above
// a maximum the Director lowered since.
func TestSheetHistoryHandler_PlayerPutBackMeetsTheirLimits(t *testing.T) {
	et := &EntityType{ID: 7, Fields: []FieldDefinition{
		{Key: "recoveries", Label: "Recoveries", Play: &FieldPlay{Edit: playEditOwner, Kind: playKindResource, MaxField: "recoveries_max"}},
		{Key: "recoveries_max", Label: "Recoveries max"},
	}}
	owner := "player1"
	ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, Name: "Tyne", OwnerUserID: &owner,
		FieldsData: map[string]any{"recoveries": float64(5), "recoveries_max": float64(6)}}
	store := &memSheetHistory{access: []SheetHistoryAccess{{Audience: SheetAudiencePlayers}}}
	store.rows = []SheetHistoryEntry{{ID: 1, EntityID: "e1", CampaignID: "c1", Changes: []SheetFieldChange{
		{Key: "recoveries", Old: float64(8), New: float64(5)},
	}}}
	w := &recordingWriter{}
	h := &Handler{service: &stubSvcForPeek{entity: ent, etype: et, canView: true}, sheetHistory: NewSheetHistoryService(store, w)}
	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/campaigns/c1/entities/e1/sheet-history/1/undo", strings.NewReader(""))
	req.Header.Set("HX-Request", "true")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}, {Name: "hid", Value: "1"}})
	c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RolePlayer})
	auth.SetSession(c, &auth.Session{UserID: owner})
	if err := h.UndoSheetChange(c); err != nil {
		t.Fatal(err)
	}
	if len(w.patches) != 0 {
		t.Errorf("Recoveries came back above the maximum: %v", w.patches)
	}
	if loc := rec.Header().Get("HX-Redirect"); !strings.Contains(loc, "sheet_held=1") {
		t.Errorf("a held part must be counted for the note: %q", loc)
	}

	// The drawer doesn't offer what would be held, and says why after a try.
	req = httptest.NewRequest(http.MethodGet, "/campaigns/c1/entities/e1/sheet-history?held=1", nil)
	req.Header.Set("HX-Request", "true")
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "eid", Value: "e1"}})
	c.Set("campaign_context", &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RolePlayer})
	auth.SetSession(c, &auth.Session{UserID: owner})
	if err := h.SheetHistory(c); err != nil {
		t.Fatal(err)
	}
	out := rec.Body.String()
	if strings.Contains(out, "Undo this change") {
		t.Error("Put back offered for a value the player may not set now")
	}
	if !strings.Contains(out, "couldn") {
		t.Errorf("held note missing: %s", out)
	}
}

// TestHistorySideBar: Scribes and up have one History button. With sheet
// history it opens the side bar on the sheet's changes, which has a Words tab;
// the page's words open in the same side bar, never a box in the page, and
// carry the Sheet tab back only when reached from it.
func TestHistorySideBar(t *testing.T) {
	ent := &Entity{ID: "e1", CampaignID: "c1", Name: "Tyne"}
	render := func(c templ.Component, ctx context.Context) string {
		var buf bytes.Buffer
		if err := c.Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	on := withSheetHistoryOn(context.Background(), true)
	off := withSheetHistoryOn(context.Background(), false)

	dm := foldTestCC(campaigns.RoleOwner)
	if got := render(entityHistoryButton(dm, ent, "b"), on); !strings.Contains(got, `hx-get="/campaigns/c1/entities/e1/sheet-history"`) {
		t.Errorf("History should open the sheet's changes: %s", got)
	}
	if got := render(entityHistoryButton(dm, ent, "b"), off); !strings.Contains(got, `hx-get="/campaigns/c1/entities/e1/history"`) {
		t.Errorf("without sheet history, History opens the words: %s", got)
	}
	if got := render(sheetHistoryButton(dm, ent, "b", false), on); strings.Contains(got, "Sheet history") {
		t.Error("a Director gets one History button, not a second Sheet history one")
	}
	if got := render(sheetHistoryButton(foldTestCC(campaigns.RolePlayer), ent, "b", false), on); !strings.Contains(got, "Sheet history") {
		t.Error("a player with sheet history keeps its button")
	}

	drawer := render(SheetHistoryDrawer(SheetHistoryView{CampaignID: "c1", EntityID: "e1", EntityName: "Tyne", Words: true}), context.Background())
	if !strings.Contains(drawer, "shx-tabs") || !strings.Contains(drawer, "/history?sheet=1") {
		t.Errorf("the sheet's changes should offer the Words tab: %s", drawer)
	}
	if got := render(SheetHistoryDrawer(SheetHistoryView{CampaignID: "c1", EntityID: "e1"}), context.Background()); strings.Contains(got, "shx-tabs") {
		t.Error("a player can't read the words, so no tabs")
	}

	words := HistoryPanelData{CampaignID: "c1", Entity: ent, Versions: []VersionView{{ID: "v1"}, {ID: "v2"}}}
	got := render(HistoryPanel(words), context.Background())
	if !strings.Contains(got, `class="shx"`) || strings.Contains(got, "card") || strings.Contains(got, "onclick") || strings.Contains(got, "shx-tabs") {
		t.Errorf("the words should open as the side bar, with no tabs of their own: %s", got)
	}
	words.SheetTab, words.Still = true, true
	got = render(HistoryPanel(words), context.Background())
	if !strings.Contains(got, "shx-tabs") || !strings.Contains(got, "is-still") || !strings.Contains(got, "?v=v2&amp;sheet=1") {
		t.Errorf("reached from the sheet, the words carry the tab back: %s", got)
	}
}

// recordingSwitchHistory keeps what a field switch reported.
type recordingSwitchHistory struct {
	pages []SwitchedPage
	by    string
}

func (r *recordingSwitchHistory) FieldsSwitched(_ context.Context, pages []SwitchedPage, userID string) error {
	r.pages, r.by = append(r.pages, pages...), userID
	return nil
}

// TestFieldSwitchIsInSheetHistory: a category field switch reports each page
// it moved, by the person who switched; the row it leaves isn't undone here,
// and nothing older can be put back across it, while going back to right
// after it still works.
func TestFieldSwitchIsInSheetHistory(t *testing.T) {
	svc, _ := newSwitchService(true)
	rec := &recordingSwitchHistory{}
	svc.SetHistory(rec)
	if _, err := svc.Accept(context.Background(), "c1", 4, "owner"); err != nil {
		t.Fatal(err)
	}
	if len(rec.pages) != 1 || rec.pages[0].ID != "p1" || rec.by != "owner" || rec.pages[0].Old["rarity"] != "Rare" {
		t.Fatalf("switch reported %+v by %q", rec.pages, rec.by)
	}

	store := &memSheetHistory{}
	w := &recordingWriter{}
	hist := NewSheetHistoryService(store, w)
	e := &Entity{ID: "p1", CampaignID: "c1"}
	_ = hist.FieldsChanged(webCtx("dm"), e, map[string]any{"rarity": "Common"}, map[string]any{"rarity": "Rare"})
	if err := hist.FieldsSwitched(context.Background(), []SwitchedPage{{ID: "p1", CampaignID: "c1",
		Old: map[string]any{"rarity": "Rare"}, New: map[string]any{"kind": "Rare"}}}, "dm"); err != nil {
		t.Fatal(err)
	}
	_ = hist.FieldsChanged(webCtx("dm"), e, map[string]any{"kind": "Rare"}, map[string]any{"kind": "Epic"})
	e.FieldsData = map[string]any{"kind": "Epic"}
	if len(store.rows) != 3 || store.rows[1].SourceLabel != SheetSwitchLabel || store.rows[1].UserID != "dm" {
		t.Fatalf("rows = %+v", store.rows)
	}
	if _, err := hist.Undo(context.Background(), e, 1, nil, "dm", SheetPutGate{}); err == nil {
		t.Error("a change from before the switch must not be undone across it")
	}
	if _, err := hist.Undo(context.Background(), e, 2, nil, "dm", SheetPutGate{}); err == nil {
		t.Error("the switch's own row is switched back from the category")
	}
	if _, err := hist.BackTo(context.Background(), e, 1, "dm", SheetPutGate{}); err == nil {
		t.Error("going back across the switch must be refused")
	}
	if _, err := hist.BackTo(context.Background(), e, 2, "dm", SheetPutGate{}); err != nil {
		t.Errorf("going back to right after the switch: %v", err)
	}
	if len(w.patches) != 1 || !reflect.DeepEqual(w.patches[0], map[string]any{"kind": "Rare"}) {
		t.Errorf("patches = %v", w.patches)
	}
}

// TestSheetHistoryDrawer_SwitchLocksOlderRows: the drawer offers nothing to
// put back below a field switch's row, and says why on that row.
func TestSheetHistoryDrawer_SwitchLocksOlderRows(t *testing.T) {
	et := &EntityType{ID: 7, Fields: []FieldDefinition{{Key: "kind", Label: "Kind"}, {Key: "rarity", Label: "Rarity"}}}
	ent := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 7, Name: "Lamp", FieldsData: map[string]any{"kind": "Epic"}}
	store := &memSheetHistory{rows: []SheetHistoryEntry{
		{ID: 1, EntityID: "e1", CampaignID: "c1", SourceKind: changesource.KindWeb, Changes: []SheetFieldChange{{Key: "rarity", Old: "Common", New: "Rare"}}},
		{ID: 2, EntityID: "e1", CampaignID: "c1", SourceKind: changesource.KindWeb, SourceLabel: SheetSwitchLabel, Changes: []SheetFieldChange{{Key: "kind", Old: nil, New: "Rare"}, {Key: "rarity", Old: "Rare", New: nil}}},
		{ID: 3, EntityID: "e1", CampaignID: "c1", SourceKind: changesource.KindWeb, Changes: []SheetFieldChange{{Key: "kind", Old: "Rare", New: "Epic"}}},
	}}
	h := &Handler{service: &stubSvcForPeek{entity: ent, etype: et, canView: true}, sheetHistory: NewSheetHistoryService(store, &recordingWriter{})}
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner}
	v, err := h.sheetHistoryFor(context.Background(), cc, ent, "dm")
	if err != nil {
		t.Fatal(err)
	}
	view, err := h.sheetHistoryView(context.Background(), cc, ent, v, "dm")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Rows) != 3 {
		t.Fatalf("rows = %d", len(view.Rows))
	}
	newest, sw, oldest := view.Rows[0], view.Rows[1], view.Rows[2]
	if !newest.CanUndo || !sw.Switch || sw.CanUndo || !sw.CanBack || oldest.CanUndo || oldest.CanBack || oldest.Parts[0].CanPut {
		t.Errorf("newest %+v\nswitch %+v\noldest %+v", newest, sw, oldest)
	}
	if !strings.Contains(sheetHistoryWho(store.rows[1], "x"), "changed the category's fields") {
		t.Error("the switch row should say what it was")
	}
}
