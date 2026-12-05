package syncapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"golang.org/x/net/html"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/editordoc"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/patch"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// What the DM can do with a sync problem. Each settles it once.
const (
	SettleKeep      = "keep"      // a clash: keep the page as it is
	SettleLeave     = "leave"     // a failure: stop showing it; the history keeps it
	SettleChronicle = "chronicle" // a clash: put Chronicle's version back
	SettleFoundry   = "foundry"   // a clash: put Foundry's version back
)

// ClashPages reads and replaces a page's name and words for settling a
// clash. Only a page of the named campaign is read or written.
type ClashPages interface {
	ClashPage(ctx context.Context, campaignID, entityID string) (page ClashPageNow, ok bool)
	ReplaceClashPage(ctx context.Context, campaignID, entityID, userID string, use *ClashCopy, seen *time.Time) error
}

// ClashPageNow is a page as it is now: its name and words, compared like
// the copies, and when it last changed, so a choice made against it can
// refuse to overwrite a later edit.
type ClashPageNow struct {
	Name, Text string
	UpdatedAt  time.Time
}

// ClashPage is the page as it is now.
func (h *APIHandler) ClashPage(ctx context.Context, campaignID, entityID string) (ClashPageNow, bool) {
	e, err := h.entitySvc.GetByID(ctx, entityID)
	if err != nil || e == nil || e.CampaignID != campaignID {
		return ClashPageNow{}, false
	}
	return ClashPageNow{Name: e.Name, Text: pageText(e), UpdatedAt: e.UpdatedAt}, true
}

// ReplaceClashPage writes one side's copy back as the DM's own save, so
// the page's history credits them and Foundry hears of it as any change.
// With seen set, an edit made after the DM looked refuses the save (409).
func (h *APIHandler) ReplaceClashPage(ctx context.Context, campaignID, entityID, userID string, use *ClashCopy, seen *time.Time) error {
	e, err := h.entitySvc.GetByID(ctx, entityID)
	if err != nil || e == nil || e.CampaignID != campaignID {
		return apperror.NewNotFound("the page is no longer in Chronicle")
	}
	in := entities.UpdateEntityInput{ExpectedUpdatedAt: seen}
	if use.Name != nil {
		in.Name = patch.Of(*use.Name)
	}
	if use.Entry != nil {
		// An empty copy is a cleared page; the service reads "" as "keep".
		if *use.Entry == "" {
			in.Entry = patch.Null[string]()
		} else {
			in.Entry = patch.Of(*use.Entry)
		}
	}
	_, err = h.entitySvc.Update(entities.WithActor(ctx, userID), entityID, in)
	return err
}

// settleAttention carries out one of the DM's choices. The problem is
// claimed (marked settled) before a version is written, so two people
// choosing at once write once; a failed write puts it back on the list.
// seen is when the chooser last saw the page, if known.
func (h *SyncHistoryHandler) settleAttention(ctx context.Context, campaignID string, id int64, userID, do string, seen *time.Time) (*AttentionItem, error) {
	if h.attention == nil {
		return nil, apperror.NewNotFound("sync problems are not available")
	}
	it, err := h.attention.Get(ctx, campaignID, id)
	if err != nil {
		return nil, err
	}
	if it.ResolvedAt != nil {
		return nil, apperror.NewConflict("this sync problem was already settled")
	}
	var resolution, words string
	var use *ClashCopy
	switch {
	case do == SettleLeave:
		resolution, words = ResolvedLeave, "sync problem left as it is"
	case do == SettleKeep && it.Kind == AttentionClash:
		resolution, words = ResolvedKeep, "clash settled, page kept as it is"
	case (do == SettleChronicle || do == SettleFoundry) && it.Kind == AttentionClash:
		side := "Chronicle’s"
		use, resolution = it.Chronicle, ResolvedChronicle
		if do == SettleFoundry {
			use, side, resolution = it.Foundry, "Foundry’s", ResolvedFoundry
		}
		if use == nil || h.pages == nil {
			return nil, apperror.NewNotFound("that version was not kept")
		}
		words = "clash settled, " + side + " version brought back"
	default:
		return nil, apperror.NewBadRequest("unknown choice for this sync problem")
	}
	if err := h.attention.Resolve(ctx, campaignID, id, userID, resolution, h.now()); err != nil {
		return nil, err
	}
	if use != nil {
		if err := h.pages.ReplaceClashPage(ctx, campaignID, it.ResourceID, userID, use, seen); err != nil {
			if rerr := h.attention.Reopen(ctx, campaignID, id, resolution); rerr != nil {
				slog.Warn("sync problem not reopened after a failed write", slog.String("campaign_id", campaignID), slog.Any("error", rerr))
			}
			if apperror.SafeCode(err) == http.StatusConflict {
				return nil, apperror.NewConflict("the page changed since you looked; compare again before choosing")
			}
			return nil, err
		}
	}
	h.noteSettled(ctx, campaignID, it, userID, words)
	return it, nil
}

// noteSettled puts the DM's choice in the history, so the row of a fixed
// problem says who fixed it. Best effort: the choice is already made.
func (h *SyncHistoryHandler) noteSettled(ctx context.Context, campaignID string, it *AttentionItem, userID, words string) {
	uid := userID
	ev := &SyncEvent{
		OccurredAt: h.now(), Direction: DirLink, ReportedBy: reportedByChronicle,
		Kind: it.ResourceKind, ResourceID: it.ResourceID, ResourceName: it.ResourceName,
		Action: words, Call: "settle sync problem", Status: "200", OK: true,
	}
	if uid != "" {
		ev.UserID = &uid
	}
	if _, err := h.repo.Insert(ctx, campaignID, ev); err != nil {
		slog.Warn("sync problem settled but not noted in the history", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// attentionView is one open problem as the history page shows it.
type attentionView struct {
	Item  AttentionItem
	Icon  string
	Title string
	Line  string
	Fix   string
	// Trash links a page Chronicle no longer has to where it may be.
	Trash bool
	// A clash: whose version the page holds, and the two to compare.
	Gone          bool
	Kept          string
	Kept1, Aside1 attentionSide
	BringBack     string
	BringLabel    string
	KeepLabel     string
	// AltBack offers the other version too, when the page has moved on
	// from both.
	AltBack, AltLabel string
	// Seen is when the page last changed as this list was drawn.
	Seen string
}

// attentionSide is one column of Compare.
type attentionSide struct {
	Label string
	Name  []diffWord
	Words []diffWord
}

// attentionBlock is the "Needs you" list, also served alone after a choice.
type attentionBlock struct {
	CampaignID string
	Items      []attentionView
	Total      int
	Error      string
}

// More reports whether more problems are open than the list shows.
func (b attentionBlock) More() bool { return b.Total > len(b.Items) }

// loadAttention builds the "Needs you" list. A problem that fails to load
// is left out rather than failing the history page.
func (h *SyncHistoryHandler) loadAttention(ctx context.Context, campaignID string, now time.Time) attentionBlock {
	b := attentionBlock{CampaignID: campaignID}
	if h.attention == nil {
		return b
	}
	items, err := h.attention.ListOpen(ctx, campaignID, attentionListMax)
	if err != nil {
		slog.Warn("sync problems not listed", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return b
	}
	b.Total = len(items)
	if n, err := h.attention.CountOpen(ctx, campaignID); err == nil && n > b.Total {
		b.Total = n
	}
	for i := range items {
		it := items[i]
		if it.Kind == AttentionClash {
			full, err := h.attention.Get(ctx, campaignID, it.ID)
			if err != nil {
				continue
			}
			it = *full
		}
		b.Items = append(b.Items, h.viewAttention(ctx, campaignID, it, now))
	}
	return b
}

func (h *SyncHistoryHandler) viewAttention(ctx context.Context, campaignID string, it AttentionItem, drawn time.Time) attentionView {
	v := attentionView{Item: it}
	name := it.ResourceName
	if name == "" {
		name = "A page"
	}
	ago := attentionAgo(drawn, it.SeenAt)
	if it.Kind == AttentionClash {
		v.Icon, v.Title = "fa-code-compare", name+" was changed in both places"
		var now ClashPageNow
		ok := false
		if h.pages != nil {
			now, ok = h.pages.ClashPage(ctx, campaignID, it.ResourceID)
		}
		if !ok {
			v.Gone, v.Trash = true, true
			v.Line = "The page is no longer in Chronicle, so neither version can be brought back. If it is in the Trash, restore it first."
			return v
		}
		v.Kept = ClashKept(&it, now.Name, now.Text)
		v.Seen = now.UpdatedAt.UTC().Format(time.RFC3339Nano)
		made := attentionAgo(drawn, it.OpenedAt)
		chron := attentionSide{Label: "Chronicle"}
		found := attentionSide{Label: "Foundry, " + made}
		chron.Name, found.Name = diffSides(copyName(it.Chronicle), copyName(it.Foundry))
		chron.Words, found.Words = diffSides(copyText(it.Chronicle), copyText(it.Foundry))
		switch v.Kept {
		case SideFoundry:
			v.Line = "Your rule kept Foundry’s version. Chronicle’s, from before the clash " + made + ", is set aside."
			chron.Label, found.Label = "Set aside · "+chron.Label, "Kept · "+found.Label
			v.Kept1, v.Aside1 = found, chron
			v.BringBack, v.BringLabel, v.KeepLabel = SettleChronicle, "Bring back Chronicle’s", "Keep Foundry’s"
		case SideChronicle:
			v.Line = "Your rule kept Chronicle’s version. Foundry’s edit, made " + made + ", is set aside."
			chron.Label, found.Label = "Kept · "+chron.Label, "Set aside · "+found.Label
			v.Kept1, v.Aside1 = chron, found
			v.BringBack, v.BringLabel, v.KeepLabel = SettleFoundry, "Bring back Foundry’s", "Keep Chronicle’s"
		default:
			v.Line = "The page has changed again since the clash " + made + ". Both versions from then are kept, and either can be brought back."
			v.Kept1, v.Aside1 = chron, found
			v.BringBack, v.BringLabel, v.KeepLabel = SettleFoundry, "Bring back Foundry’s", "Keep the page as it is"
			v.AltBack, v.AltLabel = SettleChronicle, "Bring back Chronicle’s"
		}
		return v
	}

	ev := SyncEvent{Call: it.Call, Status: it.Status, Message: it.Message, ResourceName: it.ResourceName, Kind: it.ResourceKind, ReportedBy: reportedByChronicle}
	if it.EventID != nil {
		if row, err := h.repo.Get(ctx, campaignID, *it.EventID); err == nil && row != nil {
			ev = *row
		}
	}
	p := explainProblem(ev, nil, flowInput{})
	code := statusCode(ev)
	switch {
	case code == 404 && ev.ReportedBy != reportedByClient:
		what := it.ResourceName
		if what == "" {
			what = "a page"
		}
		v.Icon, v.Title = "fa-link-slash", "Foundry can’t find "+what
		v.Line = "Foundry tried to save it " + ago + ", but Chronicle no longer has it."
		v.Trash = true
	case code == 403:
		v.Icon, v.Title, v.Line = "fa-lock", p.Headline+": "+name, p.What
	default:
		v.Icon, v.Title, v.Line = "fa-circle-exclamation", p.Headline+": "+name, p.What
	}
	if it.Message != "" && code != 404 {
		v.Line += " Chronicle said: “" + it.Message + "”"
	}
	if it.Repeats > 1 {
		v.Line += fmt.Sprintf(" It has happened %d times, last %s.", it.Repeats, ago)
	}
	if len(p.Fix) > 0 && !v.Trash {
		v.Fix = strings.Join(p.Fix, " ")
	}
	return v
}

func copyName(c *ClashCopy) string {
	if c == nil || c.Name == nil {
		return ""
	}
	return *c.Name
}

// copyText is a copy's words as plain text, for comparing by eye. Editor
// documents are rendered first; GM secrets stay, as only the DM team reads
// this.
func copyText(c *ClashCopy) string {
	if c == nil || c.Entry == nil {
		return ""
	}
	body := *c.Entry
	if strings.HasPrefix(strings.TrimSpace(body), "{") {
		if rendered, ok := editordoc.ToHTML(body); ok {
			body = rendered
		}
	}
	return htmlText(body)
}

// htmlText is the visible text of an HTML fragment, blocks separated by
// spaces so words from two paragraphs never run together.
func htmlText(s string) string {
	z := html.NewTokenizer(strings.NewReader(s))
	var b strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(b.String()), " ")
		case html.TextToken:
			b.Write(z.Text())
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			b.WriteByte(' ')
		}
	}
}

// diffWord is one word of a Compare column; Changed marks a word the other
// side does not have.
type diffWord struct {
	Text    string
	Changed bool
}

// diffMaxCells bounds the word comparison; past it the columns are shown
// without marks rather than spending the request on a huge page.
const diffMaxCells = 400_000

// diffSides marks, on each side, the words not shared with the other, by
// longest common subsequence of words.
func diffSides(a, b string) (left, right []diffWord) {
	wa, wb := strings.Fields(a), strings.Fields(b)
	if len(wa)*len(wb) > diffMaxCells {
		return diffRuns(plainWords(wa)), diffRuns(plainWords(wb))
	}
	n, m := len(wa), len(wb)
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if wa[i] == wb[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	left, right = make([]diffWord, 0, n), make([]diffWord, 0, m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case wa[i] == wb[j]:
			left, right = append(left, diffWord{Text: wa[i]}), append(right, diffWord{Text: wb[j]})
			i, j = i+1, j+1
		case lcs[i+1][j] >= lcs[i][j+1]:
			left = append(left, diffWord{Text: wa[i], Changed: true})
			i++
		default:
			right = append(right, diffWord{Text: wb[j], Changed: true})
			j++
		}
	}
	for ; i < n; i++ {
		left = append(left, diffWord{Text: wa[i], Changed: true})
	}
	for ; j < m; j++ {
		right = append(right, diffWord{Text: wb[j], Changed: true})
	}
	return diffRuns(left), diffRuns(right)
}

// diffRuns joins neighbouring words that are both changed or both shared,
// so a changed phrase reads as one mark rather than a word at a time.
func diffRuns(ws []diffWord) []diffWord {
	var out []diffWord
	for _, w := range ws {
		if n := len(out); n > 0 && out[n-1].Changed == w.Changed {
			out[n-1].Text += " " + w.Text
			continue
		}
		out = append(out, w)
	}
	return out
}

func plainWords(ws []string) []diffWord {
	out := make([]diffWord, len(ws))
	for i, w := range ws {
		out[i] = diffWord{Text: w}
	}
	return out
}

// attentionAgo is a short "how long ago" for the list's sentences.
func attentionAgo(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}

// attentionID reads the problem's id from the path.
func attentionID(c *echo.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("aid"), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperror.NewNotFound("sync problem not found")
	}
	return id, nil
}

// AttentionIcon is the top bar's sync icon: nothing when no problem is
// open or the reader is not on the DM team, so the bar stays quiet.
// GET /campaigns/:id/sync-attention/icon
func (h *SyncHistoryHandler) AttentionIcon(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil || !canSeeHistory(cc) || h.attention == nil {
		return c.NoContent(http.StatusOK)
	}
	n, err := h.attention.CountOpen(c.Request().Context(), cc.Campaign.ID)
	if err != nil || n == 0 {
		return c.NoContent(http.StatusOK)
	}
	return middleware.Render(c, http.StatusOK, SyncAttentionIcon(cc.Campaign.ID, n))
}

// SettleAttentionPage carries out the DM's choice from the history page and
// answers with the list as it now stands.
// POST /campaigns/:id/sync-history/attention/:aid
func (h *SyncHistoryHandler) SettleAttentionPage(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	id, err := attentionID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	_, serr := h.settleAttention(ctx, cc.Campaign.ID, id, auth.GetUserID(c), c.FormValue("do"), seenFrom(c.FormValue("seen")))
	b := h.loadAttention(ctx, cc.Campaign.ID, h.now())
	if serr != nil {
		var ae *apperror.AppError
		if !errors.As(serr, &ae) || ae.Code >= 500 {
			return serr
		}
		b.Error = ae.Message
	}
	return middleware.Render(c, http.StatusOK, SyncAttentionBlock(b))
}

// attentionResponse is the module's list of open problems.
type attentionResponse struct {
	Data  []AttentionItem `json:"data"`
	Total int             `json:"total"`
}

// ListAttention lists the open problems, newest first, without the copies.
// GET /api/v1/campaigns/:id/sync/attention
func (h *SyncHistoryHandler) ListAttention(c *echo.Context) error {
	if !h.isDMEquivalent(c) {
		return apperror.NewForbidden("sync problems require owner or DM access")
	}
	if h.attention == nil {
		return c.JSON(http.StatusOK, attentionResponse{Data: []AttentionItem{}})
	}
	ctx := c.Request().Context()
	items, err := h.attention.ListOpen(ctx, c.Param("id"), attentionListMax)
	if err != nil {
		return err
	}
	total, err := h.attention.CountOpen(ctx, c.Param("id"))
	if err != nil {
		return err
	}
	if items == nil {
		items = []AttentionItem{}
	}
	return c.JSON(http.StatusOK, attentionResponse{Data: items, Total: total})
}

// GetAttention is one problem with both copies of a clash.
// GET /api/v1/campaigns/:id/sync/attention/:aid
func (h *SyncHistoryHandler) GetAttention(c *echo.Context) error {
	if !h.isDMEquivalent(c) {
		return apperror.NewForbidden("sync problems require owner or DM access")
	}
	if h.attention == nil {
		return apperror.NewNotFound("sync problem not found")
	}
	id, err := attentionID(c)
	if err != nil {
		return err
	}
	it, err := h.attention.Get(c.Request().Context(), c.Param("id"), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, it)
}

type settleRequest struct {
	Do string `json:"do"`
	// Seen, optional, is when the module last read the page; a later edit
	// then refuses the write.
	Seen *time.Time `json:"seen"`
}

// seenFrom reads the page time a choice was made against; blank or
// unreadable means none, and the write goes ahead unchecked.
func seenFrom(v string) *time.Time {
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return nil
	}
	return &t
}

// ResolveAttention settles a problem from Foundry, with the same choices
// as the history page.
// POST /api/v1/campaigns/:id/sync/attention/:aid/resolve
func (h *SyncHistoryHandler) ResolveAttention(c *echo.Context) error {
	if !h.isDMEquivalent(c) {
		return apperror.NewForbidden("sync problems require owner or DM access")
	}
	id, err := attentionID(c)
	if err != nil {
		return err
	}
	var req settleRequest
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}
	key := GetAPIKey(c)
	it, err := h.settleAttention(c.Request().Context(), c.Param("id"), id, key.UserID, req.Do, req.Seen)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"id": it.ID, "settled": true})
}
