package notes

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type stubPlayerNotes struct {
	rows []PageNote
	err  error
}

func (s stubPlayerNotes) On(context.Context, string) (bool, error) { return true, s.err }
func (s stubPlayerNotes) Own(context.Context, string, permissions.Viewer) ([]PageNote, error) {
	return s.rows, s.err
}

type pageNames map[string]string

func (s pageNames) PageNames(_ context.Context, _ string, _ permissions.Viewer, ids []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range ids {
		if n, ok := s[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

func onPages(t *testing.T, h *Handler, userID, query string) ([]PageNote, error) {
	t.Helper()
	c, rec := ctxFor(http.MethodGet, "/"+query, userID, campaigns.RolePlayer, nil, nil)
	if err := h.OnPages(c); err != nil {
		return nil, err
	}
	var rows []PageNote
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	return rows, nil
}

func ids(rows []PageNote) string {
	out := ""
	for _, r := range rows {
		out += r.ID + " "
	}
	return out
}

// The repository hands over everything the viewer can read, as it does for
// real: the list keeps only what they wrote, and only what sits on a page.
func TestOnPages_OnlyTheViewersOwn(t *testing.T) {
	inn, vault := "inn", "vault"
	at := func(h int) time.Time { return time.Date(2026, 5, 1, h, 0, 0, 0, time.UTC) }
	repo := &mockNoteRepo{listVisibleFn: func(_ context.Context, campaignID string, _ permissions.Viewer, scope ListScope) ([]Note, error) {
		if campaignID != "c1" || scope.Kind != "jots" {
			t.Errorf("asked for %s %+v", campaignID, scope)
		}
		return []Note{
			{ID: "mine", CampaignID: "c1", UserID: "ana", EntityID: &inn, Title: "Untitled", Content: []Block{{Type: "text", Value: "The lions roared twice"}}, UpdatedAt: at(1)},
			{ID: "mine-hidden", CampaignID: "c1", UserID: "ana", EntityID: &vault, UpdatedAt: at(2)},
			{ID: "bo-party", CampaignID: "c1", UserID: "bo", EntityID: &inn, IsShared: true, UpdatedAt: at(3)},
			{ID: "bo-for-ana", CampaignID: "c1", UserID: "bo", EntityID: &inn, SharedWith: []string{"ana"}, UpdatedAt: at(4)},
			{ID: "journal", CampaignID: "c1", UserID: "ana", UpdatedAt: at(5)},
		}, nil
	}}
	h := NewHandler(NewNoteService(repo))
	h.SetPageNamer(pageNames{"inn": "Lions Gate"})
	players := stubPlayerNotes{rows: []PageNote{
		{ID: "player", Kind: PageNotePlayer, EntityID: inn, UserID: "ana", Text: "Hale pays in old coin", UpdatedAt: at(6)},
		{ID: "player-hidden", Kind: PageNotePlayer, EntityID: vault, UserID: "ana", UpdatedAt: at(7)},
	}}
	h.SetPlayerNotes(players)

	rows, err := onPages(t, h, "ana", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(rows); got != "player mine-hidden mine " {
		t.Fatalf("listed %q", got)
	}
	if rows[0].PageName != "Lions Gate" || rows[1].PageName != "" {
		t.Errorf("page names %q and %q: a page the viewer can't open must stay unnamed", rows[0].PageName, rows[1].PageName)
	}
	if rows[2].Snippet != "The lions roared twice" {
		t.Errorf("snippet %q", rows[2].Snippet)
	}

	for q, want := range map[string]string{"?q=OLD+coin": "player ", "?q=roared": "mine ", "?q=lions+gate": "player mine ", "?q=vault": ""} {
		rows, err := onPages(t, h, "ana", q)
		if err != nil || ids(rows) != want {
			t.Errorf("%s: %q, %v; want %q", q, ids(rows), err, want)
		}
	}

	// Jots switched off leaves the Player Notes alone.
	h.SetJotsGate(func(context.Context, string) (bool, error) { return false, nil })
	if rows, _ := onPages(t, h, "ana", ""); ids(rows) != "player " {
		t.Errorf("with jots off: %q", ids(rows))
	}

	// A store that can't be read fails the list; it never passes for empty.
	h.SetPlayerNotes(stubPlayerNotes{err: errors.New("down")})
	if _, err := onPages(t, h, "ana", ""); err == nil {
		t.Error("a failed read was listed as no notes")
	}
}
