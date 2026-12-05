package syncapi

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// fakePages is the page as it is now, and what the DM put back.
type fakePages struct {
	name, text string
	updated    time.Time
	gone       bool
	replaced   []*ClashCopy
	by         string
	seen       *time.Time
}

func (p *fakePages) ClashPage(context.Context, string, string) (ClashPageNow, bool) {
	return ClashPageNow{Name: p.name, Text: p.text, UpdatedAt: p.updated}, !p.gone
}

// ReplaceClashPage refuses, like the entity service, a save made against a
// page that has changed since.
func (p *fakePages) ReplaceClashPage(_ context.Context, _, _, userID string, use *ClashCopy, seen *time.Time) error {
	if p.gone {
		return apperror.NewNotFound("the page is no longer in Chronicle")
	}
	if seen != nil && p.updated.After(*seen) {
		return apperror.NewConflict("entity was modified by another user")
	}
	p.replaced, p.by, p.seen = append(p.replaced, use), userID, seen
	return nil
}

var attNow = time.Date(2026, 12, 4, 22, 30, 0, 0, time.UTC)

func clashItem() *AttentionItem {
	s := func(v string) *string { return &v }
	return &AttentionItem{ID: 7, Kind: AttentionClash, ResourceKind: "page", ResourceID: "p-ressa", ResourceName: "Captain Ressa",
		Call: "PUT /entities/:entityID", Status: "409", OpenedAt: attNow.Add(-25 * time.Minute), SeenAt: attNow.Add(-25 * time.Minute),
		Foundry:   &ClashCopy{Entry: s("<p>Keeps the ledgers and trusts nobody from the north road.</p>")},
		Chronicle: &ClashCopy{Entry: s("<p>Keeps the ledgers and pays the smugglers.</p>")}}
}

func failedItem() *AttentionItem {
	return &AttentionItem{ID: 8, Kind: AttentionFailed, ResourceKind: "page", ResourceID: "p-bell", ResourceName: "The Drowned Bell",
		Call: "PUT /entities/:entityID/fields", Status: "404", Message: "not found", OpenedAt: attNow.Add(-4 * time.Minute), SeenAt: attNow.Add(-4 * time.Minute), Repeats: 1}
}

func attentionHandler(att *fakeAttention, pages *fakePages) *SyncHistoryHandler {
	h := NewSyncHistoryHandler(&stubHistoryRepo{}, stubCampaignSvcOwner{}, nil, nil)
	h.attention, h.now = att, func() time.Time { return attNow }
	if pages != nil {
		h.pages = pages
	}
	return h
}

func TestSettleAttention(t *testing.T) {
	settled := failedItem()
	at := attNow
	settled.ResolvedAt = &at
	cases := []struct {
		name     string
		item     *AttentionItem
		do       string
		gone     bool
		wantCode int
		wantRes  string
		wantPut  string // which copy was written back, "" for none
	}{
		{"bring back Foundry's words", clashItem(), SettleFoundry, false, 0, ResolvedFoundry, "foundry"},
		{"bring back Chronicle's words", clashItem(), SettleChronicle, false, 0, ResolvedChronicle, "chronicle"},
		{"keep the page as it is", clashItem(), SettleKeep, false, 0, ResolvedKeep, ""},
		{"leave a failure", failedItem(), SettleLeave, false, 0, ResolvedLeave, ""},
		{"a failure has no version to bring back", failedItem(), SettleFoundry, false, http.StatusBadRequest, "", ""},
		{"keep is only for a clash", failedItem(), SettleKeep, false, http.StatusBadRequest, "", ""},
		{"an unknown choice", clashItem(), "delete", false, http.StatusBadRequest, "", ""},
		{"already settled", settled, SettleLeave, false, http.StatusConflict, "", ""},
		{"the page is gone: nothing is written or settled", clashItem(), SettleFoundry, true, http.StatusNotFound, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			att := &fakeAttention{items: map[int64]*AttentionItem{tc.item.ID: tc.item}}
			pages := &fakePages{gone: tc.gone}
			h := attentionHandler(att, pages)
			_, err := h.settleAttention(context.Background(), "c1", tc.item.ID, "u-dm", tc.do, nil)
			if tc.wantCode != 0 {
				if apperror.SafeCode(err) != tc.wantCode {
					t.Fatalf("err = %v; want %d", err, tc.wantCode)
				}
				if len(pages.replaced) != 0 || (tc.item.Resolution != "" && tc.item != settled) {
					t.Fatalf("a refused choice still settled %v or wrote %d copies", att.resolved, len(pages.replaced))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if att.resolved[tc.item.ID] != tc.wantRes {
				t.Fatalf("resolution = %q; want %q", att.resolved[tc.item.ID], tc.wantRes)
			}
			switch tc.wantPut {
			case "":
				if len(pages.replaced) != 0 {
					t.Fatal("a choice that keeps the page wrote to it")
				}
			case "foundry", "chronicle":
				want := tc.item.Foundry
				if tc.wantPut == "chronicle" {
					want = tc.item.Chronicle
				}
				if len(pages.replaced) != 1 || pages.replaced[0] != want || pages.by != "u-dm" {
					t.Fatalf("wrote %v by %q; want the %s copy by the DM", pages.replaced, pages.by, tc.wantPut)
				}
			}
		})
	}
}

func TestViewAttention_ClashSaysWhoseVersionStays(t *testing.T) {
	it := clashItem()
	cases := []struct {
		name      string
		pages     *fakePages
		wantLine  string
		wantBring string
		wantGone  bool
	}{
		{"Chronicle's kept", &fakePages{name: "Captain Ressa", text: *it.Chronicle.Entry}, "kept Chronicle’s version", SettleFoundry, false},
		{"Foundry's kept", &fakePages{name: "Captain Ressa", text: *it.Foundry.Entry}, "kept Foundry’s version", SettleChronicle, false},
		{"changed again since", &fakePages{name: "Captain Ressa", text: "<p>Something else.</p>"}, "changed again since", SettleFoundry, false},
		{"page gone", &fakePages{gone: true}, "no longer in Chronicle", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := attentionHandler(&fakeAttention{}, tc.pages)
			v := h.viewAttention(context.Background(), "c1", *it, attNow)
			if !strings.Contains(v.Line, tc.wantLine) || v.BringBack != tc.wantBring || v.Gone != tc.wantGone {
				t.Fatalf("view = %q bring %q gone %v", v.Line, v.BringBack, v.Gone)
			}
			if !tc.wantGone && !strings.Contains(v.Line, "25 min ago") {
				t.Fatalf("line %q does not say when", v.Line)
			}
		})
	}
}

func TestViewAttention_FailureExplainsItself(t *testing.T) {
	h := attentionHandler(&fakeAttention{}, nil)
	gone := h.viewAttention(context.Background(), "c1", *failedItem(), attNow)
	if gone.Title != "Foundry can’t find The Drowned Bell" || !gone.Trash || !strings.Contains(gone.Line, "4 min ago") {
		t.Fatalf("404 view = %+v", gone)
	}
	refused := failedItem()
	refused.Status, refused.Message, refused.Repeats = "422", "hp must be a number", 3
	v := h.viewAttention(context.Background(), "c1", *refused, attNow)
	if v.Trash || !strings.Contains(v.Line, "hp must be a number") || !strings.Contains(v.Line, "3 times") || v.Fix == "" {
		t.Fatalf("422 view = %+v", v)
	}
}

func TestDiffSides(t *testing.T) {
	l, r := diffSides("keeps the ledgers and pays the smugglers", "keeps the ledgers and trusts nobody")
	changed := func(ws []diffWord) string {
		var out []string
		for _, w := range ws {
			if w.Changed {
				out = append(out, w.Text)
			}
		}
		return strings.Join(out, " ")
	}
	if changed(l) != "pays the smugglers" || changed(r) != "trusts nobody" || len(l) != 2 || len(r) != 2 {
		t.Fatalf("left %q right %q", changed(l), changed(r))
	}
	if got := htmlText("<p>One</p><p>two <b>three</b></p><script>x</script>"); got != "One two three x" {
		t.Fatalf("htmlText = %q", got)
	}
}

func TestSyncAttentionBlockRenders(t *testing.T) {
	h := attentionHandler(&fakeAttention{items: map[int64]*AttentionItem{7: clashItem(), 8: failedItem()}},
		&fakePages{name: "Captain Ressa", text: *clashItem().Chronicle.Entry})
	b := h.loadAttention(context.Background(), "c1", attNow)
	var buf bytes.Buffer
	if err := SyncAttentionBlock(b).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"Needs you", "Captain Ressa was changed in both places", "Foundry can’t find The Drowned Bell",
		`hx-post="/campaigns/c1/sync-history/attention/7"`, `{&#34;do&#34;:&#34;foundry&#34;,&#34;seen&#34;:&#34;`, ">Bring back Foundry’s</button>",
		`data-sa-compare`, `aria-controls="sa-cmp-7"`, `<mark class="sa-diff">smugglers.</mark>`,
		`href="/campaigns/c1/trash"`, ">Leave it</button>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered list lacks %s", want)
		}
	}

	buf.Reset()
	if err := SyncAttentionBlock(attentionBlock{CampaignID: "c1"}).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "Needs you") || !strings.Contains(buf.String(), `id="sh-attention"`) {
		t.Fatalf("an empty list should leave only its anchor: %s", buf.String())
	}
}

func callAttentionIcon(h *SyncHistoryHandler, cc *campaigns.CampaignContext) *httptest.ResponseRecorder {
	e := echo.New()
	rec := httptest.NewRecorder()
	c := e.NewContext(httptest.NewRequest(http.MethodGet, "/campaigns/c1/sync-attention/icon", nil), rec)
	c.Set("campaign_context", cc)
	_ = h.AttentionIcon(c)
	return rec
}

func TestAttentionIcon(t *testing.T) {
	camp := &campaigns.Campaign{ID: "c1"}
	att := &fakeAttention{count: 3}
	h := attentionHandler(att, nil)
	if body := callAttentionIcon(h, &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RoleOwner}).Body.String(); !strings.Contains(body, "3 problems need you") || !strings.Contains(body, "/campaigns/c1/sync-history#sh-attention") {
		t.Fatalf("owner's icon = %s", body)
	}
	if body := callAttentionIcon(h, &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RolePlayer}).Body.String(); body != "" {
		t.Fatalf("a player saw the sync icon: %s", body)
	}
	att.count = 0
	if body := callAttentionIcon(h, &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RoleOwner}).Body.String(); body != "" {
		t.Fatalf("icon with nothing open = %s", body)
	}
}

func TestAttentionREST_OwnerOrDMOnly(t *testing.T) {
	att := &fakeAttention{items: map[int64]*AttentionItem{7: clashItem()}, count: 1}
	for _, tc := range []struct {
		name string
		role campaigns.Role
		want int
	}{
		{"owner reads both copies", campaigns.RoleOwner, http.StatusOK},
		{"player is refused", campaigns.RolePlayer, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := attentionHandler(att, &fakePages{})
			h.campaignSvc = actingCampaignSvc{roles: map[string]campaigns.Role{"u1": tc.role}}
			for _, call := range []struct {
				fn   func(*echo.Context) error
				body string
			}{{h.ListAttention, `"total":1`}, {h.GetAttention, "north road"}} {
				e := echo.New()
				rec := httptest.NewRecorder()
				c := e.NewContext(httptest.NewRequest(http.MethodGet, "/api/v1/campaigns/c1/sync/attention/7", nil), rec)
				c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "aid", Value: "7"}})
				c.Set(apiKeyContextKey, &APIKey{ID: 1, CampaignID: "c1", UserID: "u1", IsActive: true})
				code := rec.Code
				if err := call.fn(c); err != nil {
					code = apperror.SafeCode(err)
				}
				if code != tc.want {
					t.Fatalf("status %d; want %d", code, tc.want)
				}
				if tc.want == http.StatusOK && !strings.Contains(rec.Body.String(), call.body) {
					t.Fatalf("body %s lacks %s", rec.Body.String(), call.body)
				}
				if tc.want != http.StatusOK && strings.Contains(rec.Body.String(), "north road") {
					t.Fatal("a refused caller was sent a copy")
				}
			}
		})
	}
}

func TestNeedsYouMarksOnlyTheOpenProblemsRows(t *testing.T) {
	opened := attNow.Add(-10 * time.Minute)
	d := SyncHistoryPageData{markedRows: map[int64]bool{12: true}, markedPages: map[string]time.Time{"p-ressa": opened}}
	cases := []struct {
		name string
		ev   SyncEvent
		want bool
	}{
		{"the failure's row", SyncEvent{ID: 12, Status: "404"}, true},
		{"another failure", SyncEvent{ID: 13, Status: "404"}, false},
		{"the clash's 409", SyncEvent{ID: 20, Status: "409", Call: attentionClashCall, ResourceID: "p-ressa", OccurredAt: opened.Add(time.Second)}, true},
		{"a level-up hold's 409 on that page", SyncEvent{ID: 22, Status: "409", Call: "POST /entities/:entityID/levelup-hold", ResourceID: "p-ressa", OccurredAt: opened.Add(time.Minute)}, false},
		{"an earlier, settled clash on the same page", SyncEvent{ID: 5, Status: "409", Call: attentionClashCall, ResourceID: "p-ressa", OccurredAt: opened.Add(-time.Hour)}, false},
		{"a save that worked on that page", SyncEvent{ID: 21, Status: "200", ResourceID: "p-ressa", OccurredAt: opened.Add(time.Minute)}, false},
	}
	for _, tc := range cases {
		if got := d.needsYou(tc.ev); got != tc.want {
			t.Errorf("%s: needsYou = %v; want %v", tc.name, got, tc.want)
		}
	}
}

func TestSettleAttention_AWriteThatFailsPutsItBack(t *testing.T) {
	looked := attNow.Add(-time.Minute)
	it := clashItem()
	att := &fakeAttention{items: map[int64]*AttentionItem{it.ID: it}}
	pages := &fakePages{updated: attNow} // edited after the DM looked
	h := attentionHandler(att, pages)
	_, err := h.settleAttention(context.Background(), "c1", it.ID, "u-dm", SettleFoundry, &looked)
	if apperror.SafeCode(err) != http.StatusConflict || !strings.Contains(err.Error(), "changed since you looked") {
		t.Fatalf("err = %v; want the page-changed conflict", err)
	}
	if len(pages.replaced) != 0 || it.ResolvedAt != nil || len(att.reopened) != 1 {
		t.Fatalf("after a refused write: wrote %d, resolved %v, reopened %v; want it open again", len(pages.replaced), it.ResolvedAt, att.reopened)
	}
	// Looked again: the choice goes through, checked against the new time.
	seen := attNow
	if _, err := h.settleAttention(context.Background(), "c1", it.ID, "u-dm", SettleFoundry, &seen); err != nil {
		t.Fatal(err)
	}
	if len(pages.replaced) != 1 || pages.seen == nil || !pages.seen.Equal(seen) {
		t.Fatalf("second try wrote %d with seen %v", len(pages.replaced), pages.seen)
	}
}

func TestSettleAttention_SecondChooserWritesNothing(t *testing.T) {
	// The problem reads as open, but someone else claims it first: the
	// second chooser is told so and nothing is written for them.
	it := clashItem()
	pages := &fakePages{}
	h := attentionHandler(&fakeAttention{items: map[int64]*AttentionItem{it.ID: it}}, pages)
	h.attention = &claimedOnResolve{fakeAttention: h.attention.(*fakeAttention)}
	if _, err := h.settleAttention(context.Background(), "c1", it.ID, "u-b", SettleChronicle, nil); apperror.SafeCode(err) != http.StatusConflict {
		t.Fatalf("second chooser = %v; want already settled", err)
	}
	if len(pages.replaced) != 0 {
		t.Fatalf("the page was written %d times for a chooser who lost", len(pages.replaced))
	}
}

// claimedOnResolve reads the problem as open but finds it claimed when it
// tries to settle it: someone else got there in between.
type claimedOnResolve struct {
	*fakeAttention
}

func (c *claimedOnResolve) Resolve(context.Context, string, int64, string, string, time.Time) error {
	return apperror.NewConflict("this sync problem was already settled")
}

func TestViewAttention_PageMovedOnOffersBoth(t *testing.T) {
	h := attentionHandler(&fakeAttention{}, &fakePages{name: "Captain Ressa", text: "<p>Something else.</p>", updated: attNow})
	v := h.viewAttention(context.Background(), "c1", *clashItem(), attNow)
	if v.BringBack != SettleFoundry || v.AltBack != SettleChronicle || v.Seen != attNow.Format(time.RFC3339Nano) {
		t.Fatalf("view = bring %q alt %q seen %q", v.BringBack, v.AltBack, v.Seen)
	}
}

func TestNoteClash_SameWordsIsNoClash(t *testing.T) {
	att := &fakeAttention{}
	html := "<p>Keeps the ledgers.</p>"
	stored := &entities.Entity{ID: "p1", CampaignID: "c1", Name: "Ressa", EntryHTML: &html}
	same := " <p>Keeps the ledgers.</p> "
	noteClash(att, "c1", stored, nil, &same, false)
	other := "<p>Trusts nobody.</p>"
	noteClash(att, "c1", stored, nil, &other, false)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		att.mu.Lock()
		n := len(att.opened)
		att.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	att.mu.Lock()
	defer att.mu.Unlock()
	if len(att.opened) != 1 || *att.opened[0].Foundry.Entry != other {
		t.Fatalf("opened %d clashes; want only the one with different words", len(att.opened))
	}
}

func TestResolveAttentionREST_RefusesAPlayerAndAllowsDMAccess(t *testing.T) {
	for _, tc := range []struct {
		name    string
		svc     campaigns.CampaignService
		want    int
		written int
	}{
		{"player key is refused", actingCampaignSvc{roles: map[string]campaigns.Role{"u1": campaigns.RolePlayer}}, http.StatusForbidden, 0},
		{"scribe key is refused", actingCampaignSvc{roles: map[string]campaigns.Role{"u1": campaigns.RoleScribe}}, http.StatusForbidden, 0},
		{"member with DM access may", dmGrantedSvc{}, http.StatusOK, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			att := &fakeAttention{items: map[int64]*AttentionItem{7: clashItem()}}
			pages := &fakePages{}
			h := attentionHandler(att, pages)
			h.campaignSvc = tc.svc
			e := echo.New()
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/campaigns/c1/sync/attention/7/resolve", strings.NewReader(`{"do":"foundry"}`))
			req.Header.Set("Content-Type", "application/json")
			c := e.NewContext(req, rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "c1"}, {Name: "aid", Value: "7"}})
			c.Set(apiKeyContextKey, &APIKey{ID: 1, CampaignID: "c1", UserID: "u1", IsActive: true})
			code := rec.Code
			if err := h.ResolveAttention(c); err != nil {
				code = apperror.SafeCode(err)
			}
			if code != tc.want || len(pages.replaced) != tc.written {
				t.Fatalf("status %d, wrote %d; want %d, %d", code, len(pages.replaced), tc.want, tc.written)
			}
		})
	}
}

// dmGrantedSvc is a player the owner has given DM access.
type dmGrantedSvc struct{ campaigns.CampaignService }

func (dmGrantedSvc) GetMember(_ context.Context, campaignID, userID string) (*campaigns.CampaignMember, error) {
	return &campaigns.CampaignMember{CampaignID: campaignID, UserID: userID, Role: campaigns.RolePlayer}, nil
}
func (dmGrantedSvc) IsUserDmGranted(context.Context, string, string) (bool, error) { return true, nil }
