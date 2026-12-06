package entities

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/audit"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// Audit actions for sheet history. The campaign log already records each
// sheet edit as an update; these add the put-backs and the access changes.
const (
	auditSheetPutBack = "sheet.put_back"
	auditSheetAccess  = "sheet.history_access"
)

// SetSheetHistory wires the sheet history. Nil (an unhealthy schema) leaves
// every sheet history route answering 404 and its buttons out.
func (h *Handler) SetSheetHistory(s *SheetHistoryService) { h.sheetHistory = s }

// sheetHistoryViewer is what one person may do with one sheet's history.
type sheetHistoryViewer struct {
	director bool
	labels   map[string]string
	// shown is whether a field appears in this person's rows. Below the
	// Director team it is an allow-list of the page's fields today that
	// aren't restricted, so a key renamed or removed since never shows.
	shown  func(key string) bool
	canPut func(key string) bool
	// judge refuses a player's put-back by value, as their own edit would be;
	// nil for everyone else.
	judge func(patch map[string]any) map[string]error
	// fields is the page's field list, for the Directors' bell.
	fields []FieldDefinition
}

// mayPut is whether the drawer offers to put back this part: a field this
// person may put back, to an old value that was kept and that their own edit
// could set today.
func (v *sheetHistoryViewer) mayPut(c SheetFieldChange) bool {
	if !v.canPut(c.Key) || isSheetValueTooLong(c.Old) {
		return false
	}
	return v.judge == nil || len(v.judge(map[string]any{c.Key: c.Old})) == 0
}

func (v *sheetHistoryViewer) gate() SheetPutGate {
	return SheetPutGate{Allowed: v.canPut, Judge: v.judge}
}

// sheetHistoryFor decides whether this person may open the page's sheet
// history, and what they may see and put back in it. The Director team always
// may; a Scribe or a hero's player only while the Director has given their
// audience access. Everyone else, and anyone who can't see the page, gets 404.
func (h *Handler) sheetHistoryFor(ctx context.Context, cc *campaigns.CampaignContext, entity *Entity, userID string) (*sheetHistoryViewer, error) {
	notFound := apperror.NewNotFound("entity not found")
	if h.sheetHistory == nil || cc == nil || entity == nil || entity.CampaignID != cc.Campaign.ID {
		return nil, notFound
	}
	perm, err := h.service.CheckEntityAccess(ctx, entity.ID, int(cc.VisibilityRole()), userID)
	if err != nil || perm == nil || !perm.CanView {
		return nil, notFound
	}
	director := cc.CanAuthorDmOnly()
	scribe, player := false, false
	if !director {
		access, err := h.sheetHistory.Access(ctx, cc.Campaign.ID)
		if err != nil {
			return nil, err
		}
		_, scribesOpen := access[SheetAudienceScribes]
		_, playersOpen := access[SheetAudiencePlayers]
		scribe = scribesOpen && cc.MemberRole >= campaigns.RoleScribe
		player = playersOpen && IsClaimedOwnerPlayer(cc.MemberRole, entity, userID) && PlayerHolds(ctx, h.service, entity, userID)
		if !scribe && !player {
			return nil, notFound
		}
	}
	et, err := h.service.GetEntityTypeByID(ctx, entity.EntityTypeID)
	if err != nil {
		return nil, err
	}
	defs := map[string]*FieldDefinition{}
	labels := map[string]string{}
	fields := append([]FieldDefinition{}, et.Fields...)
	if entity.FieldOverrides != nil {
		fields = append(fields, entity.FieldOverrides.Added...)
	}
	for i := range fields {
		defs[fields[i].Key] = &fields[i]
		labels[fields[i].Key] = fieldName(fields[i])
	}
	hidden := restrictedFieldKeys(entity, et, director, entity.IsOwnedBy(userID))
	v := &sheetHistoryViewer{director: director, labels: labels, fields: fields}
	if director {
		v.shown = func(string) bool { return true }
	} else {
		v.shown = func(k string) bool {
			base, isOptions := strings.CutSuffix(k, heroOptionsSuffix)
			if !isOptions {
				base = k
			}
			_, hid := hidden[base]
			_, hidKey := hidden[k]
			return defs[base] != nil && !hid && !hidKey
		}
	}
	switch {
	case director:
		v.canPut = func(string) bool { return true }
	case scribe && perm.CanEdit:
		v.canPut = v.shown
	case player:
		// A player puts back only the numbers they may change themselves
		// during play (Recoveries, Stamina), and only to values their own
		// edit could set; a pick stays the Director's.
		v.canPut = func(k string) bool { return v.shown(k) && playOwnerNumber(defs[k]) }
		v.judge = func(patch map[string]any) map[string]error {
			return ownerFieldVerdicts(entity, patch, fields, nil, true)
		}
	default:
		v.canPut = func(string) bool { return false }
	}
	return v, nil
}

// SheetHistoryView is the sheet history drawer.
type SheetHistoryView struct {
	CampaignID string
	EntityID   string
	EntityName string
	Rows       []SheetHistoryRowView
	Director   bool
	// Words is whether this person may also read the page's words history
	// (Scribes and up), so the drawer offers that tab.
	Words  bool
	Access map[string]SheetHistoryAccess
	// Still drops the slide-in, for a drawer reached by its tab.
	Still bool
	Note  string
	Now   time.Time
}

// SheetHistoryRowView is one change as the drawer shows it.
type SheetHistoryRowView struct {
	ID      int64
	Who     string
	At      time.Time
	Taken   int
	Parts   []SheetPartView
	CanUndo bool
	CanBack bool
	CanPick bool
	// Switch marks a category field switch's row: nothing older can be put back.
	Switch bool
}

// SheetPartView is one field of a change.
type SheetPartView struct {
	Key, Label, Old, New string
	Long                 bool
	CanPut               bool
}

// sheetHistoryWho names who made a change, as the drawer's row heading.
func sheetHistoryWho(e SheetHistoryEntry, viewerID string) string {
	name := e.UserName
	if e.UserID != "" && e.UserID == viewerID {
		name = "You"
	}
	if name == "" {
		name = "Someone"
	}
	switch {
	case e.SourceLabel == SheetHistoryLabel:
		return name + ", put back from history"
	case e.SourceLabel == SheetSwitchLabel:
		return name + ", changed the category's fields"
	case e.SourceKind == changesource.KindFoundry:
		return "Foundry sync"
	case e.SourceKind == changesource.KindWeb:
		return name
	case e.SourceKind == changesource.KindAI:
		return name + ", with AI"
	case e.SourceKind == changesource.KindShop:
		if e.SourceLabel != "" {
			return "Shop: " + e.SourceLabel
		}
		return "A shop"
	case e.SourceKind == changesource.KindStash:
		return name + ", from the stash"
	case e.SourceKind == changesource.KindCraft:
		return name + ", crafting"
	case e.SourceKind == changesource.KindExtension:
		if e.SourceLabel != "" {
			return e.SourceLabel
		}
		return "An extension"
	}
	return "Sync or import"
}

// sheetHistoryView builds the drawer for this person: fields they may not see
// are left out of every row, and a row left with nothing is dropped.
func (h *Handler) sheetHistoryView(ctx context.Context, cc *campaigns.CampaignContext, entity *Entity, v *sheetHistoryViewer, userID string) (SheetHistoryView, error) {
	rows, err := h.sheetHistory.List(ctx, entity.ID)
	if err != nil {
		return SheetHistoryView{}, err
	}
	out := SheetHistoryView{
		CampaignID: cc.Campaign.ID, EntityID: entity.ID, EntityName: entity.Name,
		Director: v.director, Now: time.Now(), Words: cc.MemberRole >= campaigns.RoleScribe,
	}
	if v.director {
		if out.Access, err = h.sheetHistory.Access(ctx, cc.Campaign.ID); err != nil {
			return SheetHistoryView{}, err
		}
	}
	// Go back to here puts back what the newer rows changed, so it is offered
	// when this person may put back at least one of those fields.
	newerPutable := false
	// Below a field switch's row nothing can be put back: those changes name
	// the fields as they were before it.
	crossed := false
	for i, e := range rows {
		var visible []SheetFieldChange
		row := SheetHistoryRowView{ID: e.ID, Who: sheetHistoryWho(e, userID), At: e.UpdatedAt}
		for _, c := range e.Changes {
			if !v.shown(c.Key) {
				continue
			}
			visible = append(visible, c)
			label := v.labels[c.Key]
			if label == "" {
				label = c.Key
			}
			row.Parts = append(row.Parts, SheetPartView{
				Key: c.Key, Label: label, Old: historyValueText(c.Old), New: historyValueText(c.New),
				Long: sheetChangeIsLong(c), CanPut: v.mayPut(c) && !sameHistoryValue(entity.FieldsData[c.Key], c.Old),
			})
		}
		if len(row.Parts) == 0 {
			// A switch that moved only fields this person can't see still
			// stops older rows from being put back.
			crossed = crossed || isSheetSwitch(e)
			continue
		}
		row.Taken = sheetTakenAway(visible)
		row.Switch = isSheetSwitch(e)
		if row.Switch || crossed {
			for j := range row.Parts {
				row.Parts[j].CanPut = false
			}
		}
		vis := SheetHistoryEntry{Changes: visible}
		row.CanUndo = sheetRowCanUndo(&vis, entity.FieldsData) && anyPart(row.Parts)
		row.CanPick = row.CanUndo && len(row.Parts) > 1
		row.CanBack = i > 0 && newerPutable && !crossed
		if row.Switch {
			crossed = true
		}
		out.Rows = append(out.Rows, row)
		for _, c := range visible {
			if v.canPut(c.Key) {
				newerPutable = true
			}
		}
	}
	return out, nil
}

func anyPart(parts []SheetPartView) bool {
	for _, p := range parts {
		if p.CanPut {
			return true
		}
	}
	return false
}

// sheetHistoryEntity loads the page named in the route and what this person
// may do with its history.
func (h *Handler) sheetHistoryEntity(c *echo.Context) (*campaigns.CampaignContext, *Entity, *sheetHistoryViewer, error) {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return nil, nil, nil, apperror.NewMissingContext()
	}
	entity, err := h.service.GetByID(c.Request().Context(), c.Param("eid"))
	if err != nil {
		return nil, nil, nil, err
	}
	v, err := h.sheetHistoryFor(c.Request().Context(), cc, entity, auth.GetUserID(c))
	if err != nil {
		return nil, nil, nil, err
	}
	return cc, entity, v, nil
}

// SheetHistory renders the drawer (GET .../entities/:eid/sheet-history). A
// link followed in the browser lands on the page, which opens the drawer.
func (h *Handler) SheetHistory(c *echo.Context) error {
	cc, entity, v, err := h.sheetHistoryEntity(c)
	if err != nil {
		return err
	}
	if !middleware.IsHTMX(c) {
		return c.Redirect(http.StatusSeeOther, "/campaigns/"+cc.Campaign.ID+"/entities/"+entity.ID+"#sheet-history")
	}
	view, err := h.sheetHistoryView(c.Request().Context(), cc, entity, v, auth.GetUserID(c))
	if err != nil {
		return err
	}
	view.Still = c.QueryParam("tab") == "1"
	if n, _ := strconv.Atoi(c.QueryParam("skipped")); n > 0 {
		view.Note = fmt.Sprintf("Put back. %s changed again since, so %s left as %s.",
			pluralWord(n, "One part", fmt.Sprintf("%d parts", n)), pluralWord(n, "it was", "they were"), pluralWord(n, "it is", "they are"))
	}
	if n, _ := strconv.Atoi(c.QueryParam("held")); n > 0 {
		held := fmt.Sprintf("%s couldn't be put back: the old value was too long to keep, or is more than the sheet allows now.",
			pluralWord(n, "One part", fmt.Sprintf("%d parts", n)))
		view.Note = strings.TrimSpace(view.Note + " " + held)
	}
	return middleware.Render(c, http.StatusOK, SheetHistoryDrawer(view))
}

func pluralWord(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func sheetHistoryRowID(c *echo.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("hid"), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperror.NewNotFound("that change is no longer in the history")
	}
	return id, nil
}

// afterPutBack logs the put-back, rings the Directors' bell for a player's
// own put-back as for their own edit, and loads the page afresh with the
// drawer open, so the sheet shows the values that came back.
func (h *Handler) afterPutBack(c *echo.Context, cc *campaigns.CampaignContext, entity *Entity, v *sheetHistoryViewer, res SheetPutBack) error {
	if len(res.Put) > 0 {
		h.logAuditWithDetails(c, cc.Campaign.ID, auditSheetPutBack, entity.ID, entity.Name,
			map[string]any{"count": len(res.Put)})
	}
	if v.judge != nil && len(res.Patch) > 0 && h.heroChanges != nil {
		bell := heroBellChanges(entity, res.Patch, nil, nil, v.fields)
		h.heroChanges.Changed(c.Request().Context(), entity, auth.GetUserID(c), bell)
	}
	// sheet_put makes every put-back a new address, so the browser loads the
	// page afresh (a change to the hash alone would leave the sheet stale);
	// page_safety.js drops both parameters as it reopens the drawer.
	q := url.Values{"sheet_put": {strconv.FormatInt(time.Now().UnixMilli(), 10)}}
	if len(res.Skipped) > 0 {
		q.Set("sheet_skipped", strconv.Itoa(len(res.Skipped)))
	}
	if len(res.Held) > 0 {
		q.Set("sheet_held", strconv.Itoa(len(res.Held)))
	}
	return middleware.HTMXRedirect(c, "/campaigns/"+cc.Campaign.ID+"/entities/"+entity.ID+"?"+q.Encode()+"#sheet-history")
}

// UndoSheetChange puts back what one change did
// (POST .../entities/:eid/sheet-history/:hid/undo). key, repeated, puts back
// only those fields.
func (h *Handler) UndoSheetChange(c *echo.Context) error {
	cc, entity, v, err := h.sheetHistoryEntity(c)
	if err != nil {
		return err
	}
	id, err := sheetHistoryRowID(c)
	if err != nil {
		return err
	}
	var keys []string
	if form, err := c.FormValues(); err == nil {
		for _, k := range form["key"] {
			if k = strings.TrimSpace(k); k != "" {
				keys = append(keys, k)
			}
		}
	}
	res, err := h.sheetHistory.Undo(c.Request().Context(), entity, id, keys, auth.GetUserID(c), v.gate())
	if err != nil {
		return err
	}
	return h.afterPutBack(c, cc, entity, v, res)
}

// SheetBackTo returns the sheet to how it was right after one change
// (POST .../entities/:eid/sheet-history/:hid/back).
func (h *Handler) SheetBackTo(c *echo.Context) error {
	cc, entity, v, err := h.sheetHistoryEntity(c)
	if err != nil {
		return err
	}
	id, err := sheetHistoryRowID(c)
	if err != nil {
		return err
	}
	res, err := h.sheetHistory.BackTo(c.Request().Context(), entity, id, auth.GetUserID(c), v.gate())
	if err != nil {
		return err
	}
	return h.afterPutBack(c, cc, entity, v, res)
}

// SetSheetHistoryAccess gives Scribes or players access for a day, a week or
// until taken back, or takes it back (POST .../entities/:eid/sheet-history/access).
// The Director team only; the drawer redraws.
func (h *Handler) SetSheetHistoryAccess(c *echo.Context) error {
	cc, entity, v, err := h.sheetHistoryEntity(c)
	if err != nil {
		return err
	}
	if !v.director {
		return apperror.NewNotFound("entity not found")
	}
	audience, choice := c.FormValue("audience"), c.FormValue("choice")
	if err := h.sheetHistory.SetAccess(c.Request().Context(), cc.Campaign.ID, audience, choice, auth.GetUserID(c)); err != nil {
		return err
	}
	if h.auditSvc != nil {
		_ = h.auditSvc.Log(c.Request().Context(), &audit.AuditEntry{
			CampaignID: cc.Campaign.ID, UserID: auth.GetUserID(c), Action: auditSheetAccess,
			Details: map[string]any{"audience": audience, "length": choice},
		})
	}
	view, err := h.sheetHistoryView(c.Request().Context(), cc, entity, v, auth.GetUserID(c))
	if err != nil {
		return err
	}
	return middleware.Render(c, http.StatusOK, SheetHistoryDrawer(view))
}

// sheetHistoryOnKey carries, to the page's templates, whether this viewer
// gets the Sheet history button.
type sheetHistoryOnKey struct{}

func withSheetHistoryOn(ctx context.Context, on bool) context.Context {
	return context.WithValue(ctx, sheetHistoryOnKey{}, on)
}

func sheetHistoryOn(ctx context.Context) bool {
	on, _ := ctx.Value(sheetHistoryOnKey{}).(bool)
	return on
}
