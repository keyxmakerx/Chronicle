package entities

// hidden_parts.go — what a writer who is served the player copy of a page
// may change. Hidden pages and the hidden parts of a page are the owner's and
// Co-DMs'; a Scribe sees what players see, so they write only to pages they
// can see, and a save of theirs must never erase what their copy left out.

import (
	"context"
	"log/slog"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// entryLockedMessage is the refusal a writer gets for text with hidden parts.
const entryLockedMessage = "Parts of this text are hidden from players, so only the owner or a Co-DM can edit it."

// pictureLockedMessage is the refusal for a picture the writer isn't shown.
const pictureLockedMessage = "This page's picture is hidden from players, so only the owner or a Co-DM can change it."

// requirePageWrite guards a Scribe route on one page. The owner and Co-DMs
// pass; anyone else must be allowed to view and edit the page, and a page
// they can't view answers 404, as if it were missing.
func (h *Handler) requirePageWrite(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if err := h.pageWriteErr(c, c.Param("eid")); err != nil {
			return err
		}
		return next(c)
	}
}

// pageWriteErr is requirePageWrite's check, for a route that names the page
// in its body rather than its path.
func (h *Handler) pageWriteErr(c *echo.Context, entityID string) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if cc.CanAuthorDmOnly() {
		return nil
	}
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entityID, cc.VisibilityRole(), auth.GetUserID(c))
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}
	if !access.CanEdit {
		return apperror.NewForbidden("you can't edit this page")
	}
	return nil
}

// pageViewErr refuses a page the viewer cannot see as not found.
func (h *Handler) pageViewErr(c *echo.Context, entityID string) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if cc.CanAuthorDmOnly() {
		return nil
	}
	access, err := h.service.CheckEntityAccess(c.Request().Context(), entityID, cc.VisibilityRole(), auth.GetUserID(c))
	if err != nil || !access.CanView {
		return apperror.NewNotFound("entity not found")
	}
	return nil
}

// keptFromReader reports whether the page's layout keeps a kind of block from
// this viewer; see LayoutAudience.
func (h *Handler) keptFromReader(c *echo.Context, cc *campaigns.CampaignContext, block string, page *Entity) bool {
	return !cc.CanAuthorDmOnly() && h.service.KeptFromPlayers(c.Request().Context(), block, page)[page.ID]
}

// fieldRules is what restricts this page's fields for this viewer.
func (h *Handler) fieldRules(c *echo.Context, cc *campaigns.CampaignContext, page *Entity, et *EntityType) []FieldDefinition {
	if cc.CanAuthorDmOnly() {
		return RestrictionDefs(et.Fields, page.FieldOverrides)
	}
	return KeptPartsOf(c.Request().Context(), h.service, page).FieldRules(page, et.Fields, auth.GetUserID(c))
}

// servedNotes is servedText for a page's player notes.
func (h *Handler) servedNotes(c *echo.Context, cc *campaigns.CampaignContext, page *Entity) (*string, *string, bool) {
	if h.keptFromReader(c, cc, NotesBlock, page) {
		return nil, nil, true
	}
	return h.servedText(c, cc, page.PlayerNotes, page.PlayerNotesHTML)
}

// servedEntry is servedText for a page's own text, or one of its versions: a
// reader whose layout keeps the text for the Director gets none of it, and a
// writer may not save over text they aren't shown.
func (h *Handler) servedEntry(c *echo.Context, cc *campaigns.CampaignContext, page *Entity, entry, entryHTML *string) (*string, *string, bool) {
	if h.keptFromReader(c, cc, entryBlock, page) {
		return nil, nil, true
	}
	return h.servedText(c, cc, entry, entryHTML)
}

// entryLocked is textLocked for a page's own text, or one of its versions.
func (h *Handler) entryLocked(c *echo.Context, cc *campaigns.CampaignContext, page *Entity, stored, storedHTML *string) bool {
	_, _, hidden := h.servedEntry(c, cc, page, stored, storedHTML)
	return hidden
}

// textLocked reports whether this writer may not save over the stored text:
// they are served a copy with the hidden parts taken out, so their save
// would delete those parts.
func (h *Handler) textLocked(c *echo.Context, cc *campaigns.CampaignContext, stored, storedHTML *string) bool {
	_, _, hidden := h.servedText(c, cc, stored, storedHTML)
	return hidden
}

// servedText is stored editor text as this viewer is served it. For anyone
// but the owner and Co-DMs, GM-only parts are removed and each mention of a
// page they can't open reads "a hidden page", since the stored link carries
// that page's name. hidden reports whether the copy left anything out, so a
// save from it would erase what it left out. The stored text is not changed.
func (h *Handler) servedText(c *echo.Context, cc *campaigns.CampaignContext, entry, entryHTML *string) (*string, *string, bool) {
	if cc.CanAuthorDmOnly() {
		return entry, entryHTML, false
	}
	return serveText(c.Request().Context(), h.service, cc.Campaign.ID, int(cc.VisibilityRole()), auth.GetUserID(c), entry, entryHTML)
}

// MentionHider makes each mention of a page the reader can't open read "a
// hidden page". EntityService is one.
type MentionHider interface {
	HideUnviewableMentions(ctx context.Context, campaignID string, role int, userID string, texts ...*string) (int, error)
}

// PageServer is what serving a page to a reader asks. EntityService is one.
type PageServer interface {
	MentionHider
	LayoutAudience
}

// ServePages turns stored pages into the copies one reader may read, in
// place, for code outside this plugin that hands out whole pages: GM-only
// text, the parts the page's layout keeps for the Director, the names of pages
// they can't open and restricted field values are taken out below the owner and
// Co-DMs. types is the campaign's categories; a
// page whose category isn't there loses every field value, since nothing then
// says which are hidden.
func ServePages(ctx context.Context, svc PageServer, campaignID string, role int, userID string, types []EntityType, pages ...*Entity) {
	if role >= int(campaigns.RoleOwner) {
		return
	}
	byID := make(map[int]*EntityType, len(types))
	for i := range types {
		byID[types[i].ID] = &types[i]
	}
	kept := KeptPartsOf(ctx, svc, pages...)
	kept.Withhold(userID, pages...)
	for _, e := range pages {
		e.Entry, e.EntryHTML, _ = serveText(ctx, svc, campaignID, role, userID, e.Entry, e.EntryHTML)
		e.PlayerNotes, e.PlayerNotesHTML, _ = serveText(ctx, svc, campaignID, role, userID, e.PlayerNotes, e.PlayerNotesHTML)
		if et := byID[e.EntityTypeID]; et != nil {
			e.FieldsData = FilterRestrictedFields(e.FieldsData, kept.FieldRules(e, et.Fields, userID), false, e.IsOwnedBy(userID))
		} else {
			e.FieldsData = nil
		}
	}
}

// serveText is servedText without the web context, so the sync API judges a
// writer's text by the very same rule. role is the viewer's visibility role.
func serveText(ctx context.Context, svc MentionHider, campaignID string, role int, userID string, entry, entryHTML *string) (*string, *string, bool) {
	if role >= int(campaigns.RoleOwner) {
		return entry, entryHTML, false
	}
	hidden := sanitize.HasSecrets(deref(entry), deref(entryHTML))
	if entry != nil {
		strip := sanitize.StripSecretsJSON
		// A Scribe writes pages, so a starting text's hints reach them.
		if role >= int(campaigns.RoleScribe) {
			strip = sanitize.StripSecretsKeepPromptsJSON
		}
		s := strip(*entry)
		entry = &s
	}
	if entryHTML != nil {
		s := sanitize.StripSecretsHTML(*entryHTML)
		entryHTML = &s
	}
	if len(sanitize.MentionIDs(deref(entry))) > 0 || len(sanitize.MentionIDs(deref(entryHTML))) > 0 {
		n, err := svc.HideUnviewableMentions(ctx, campaignID, role, userID, entry, entryHTML)
		if err != nil {
			slog.Warn("checking which mentioned pages a reader can open failed; all are hidden",
				slog.String("campaign_id", campaignID), slog.Any("error", err))
		}
		hidden = hidden || n > 0
	}
	return entry, entryHTML, hidden
}

// TextLockedFor reports whether a writer at this visibility role may not save
// over the stored text, because the copy they are served leaves parts out.
// It is the check the web editor runs, for the sync API to call.
func TextLockedFor(ctx context.Context, svc EntityService, campaignID string, role int, userID string, stored, storedHTML *string) bool {
	_, _, hidden := serveText(ctx, svc, campaignID, role, userID, stored, storedHTML)
	return hidden
}

// EntryLockedFor is TextLockedFor for a page's own text, which its layout may
// keep from the writer altogether.
func EntryLockedFor(ctx context.Context, svc EntityService, page *Entity, role int, userID string) bool {
	if role < int(campaigns.RoleOwner) && svc.KeptFromPlayers(ctx, entryBlock, page)[page.ID] {
		return true
	}
	return TextLockedFor(ctx, svc, page.CampaignID, role, userID, page.Entry, page.EntryHTML)
}

// NotesLockedFor is TextLockedFor for a page's player notes.
func NotesLockedFor(ctx context.Context, svc EntityService, page *Entity, role int, userID string) bool {
	if role < int(campaigns.RoleOwner) && svc.KeptFromPlayers(ctx, NotesBlock, page)[page.ID] {
		return true
	}
	return TextLockedFor(ctx, svc, page.CampaignID, role, userID, page.PlayerNotes, page.PlayerNotesHTML)
}

// PictureLockedFor reports whether a writer may not replace a page's picture,
// because they are not shown the one it has.
func PictureLockedFor(ctx context.Context, svc LayoutAudience, page *Entity, role int, userID string) bool {
	return role < int(campaigns.RoleOwner) && !page.IsOwnedBy(userID) && svc.KeptFromPlayers(ctx, imageBlock, page)[page.ID]
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// restrictedFieldKeys lists the fields this writer is not served: GM-only
// fields unless they see GM content, and owner-only fields unless they also
// own the page. A field added to just this page counts like a category field.
func restrictedFieldKeys(entity *Entity, et *EntityType, canSeeGM, isOwner bool) map[string]struct{} {
	if canSeeGM || et == nil {
		return nil
	}
	return restrictedIn(RestrictionDefs(et.Fields, entity.FieldOverrides), isOwner)
}

// restrictedIn lists the restricted keys among defs.
func restrictedIn(defs []FieldDefinition, isOwner bool) map[string]struct{} {
	var keys map[string]struct{}
	for i := range defs {
		if defs[i].GMOnly || (defs[i].OwnerOnly && !isOwner) {
			if keys == nil {
				keys = make(map[string]struct{}, 2)
			}
			keys[defs[i].Key] = struct{}{}
		}
	}
	return keys
}

// RestrictedFieldKeys lists the fields a reader below the Director's team is
// not served, those the page's layout keeps included, for code that reads or
// writes them without the served copy. et is the page's category.
func RestrictedFieldKeys(ctx context.Context, svc LayoutAudience, entity *Entity, et *EntityType, userID string) map[string]struct{} {
	if et == nil {
		return nil
	}
	return restrictedIn(KeptPartsOf(ctx, svc, entity).FieldRules(entity, et.Fields, userID), entity.IsOwnedBy(userID))
}

// KeepRestrictedFields is a whole-map save from a writer who was not served
// the restricted fields: those keep their stored values, whatever the save
// carries for them, and every other field is the writer's.
func KeepRestrictedFields(stored, incoming map[string]any, keys map[string]struct{}) map[string]any {
	if len(keys) == 0 {
		return incoming
	}
	out := make(map[string]any, len(incoming)+len(keys))
	for k, v := range incoming {
		if _, hidden := keys[k]; !hidden {
			out[k] = v
		}
	}
	for k := range keys {
		if v, ok := stored[k]; ok {
			out[k] = v
		}
	}
	return out
}

// keepUndeclaredFields returns incoming plus every stored value whose key is
// not one of the declared fields and that incoming does not set itself. A
// whole-map write comes from a form that only shows the declared fields, so
// a key outside them was never offered for change.
func keepUndeclaredFields(stored, incoming map[string]any, declared []FieldDefinition) map[string]any {
	keys := make(map[string]struct{}, len(declared))
	for _, f := range declared {
		keys[f.Key] = struct{}{}
	}
	out := make(map[string]any, len(incoming)+len(stored))
	for k, v := range stored {
		if _, ok := keys[k]; !ok {
			out[k] = v
		}
	}
	for k, v := range incoming {
		out[k] = v
	}
	return out
}

// DropRestrictedFields is dropRestrictedFields for the sync API.
func DropRestrictedFields(patch map[string]any, keys map[string]struct{}) map[string]any {
	return dropRestrictedFields(patch, keys)
}

// dropRestrictedFields takes out of a partial save the fields its writer was
// not served, so they can neither change nor clear a value they can't see.
func dropRestrictedFields(patch map[string]any, keys map[string]struct{}) map[string]any {
	if len(keys) == 0 {
		return patch
	}
	out := make(map[string]any, len(patch))
	for k, v := range patch {
		if _, hidden := keys[k]; !hidden {
			out[k] = v
		}
	}
	return out
}

// servedCopy is the page as this viewer is served it: for anyone but the
// owner and Co-DMs, the text as servedText gives it and the fields without
// the restricted values. The stored entity is not changed.
func (h *Handler) servedCopy(c *echo.Context, cc *campaigns.CampaignContext, entity *Entity, et *EntityType, userID string) *Entity {
	if entity == nil || cc.CanAuthorDmOnly() {
		return entity
	}
	cp := *entity
	kept := KeptPartsOf(c.Request().Context(), h.service, entity)
	kept.Withhold(userID, &cp)
	cp.Entry, cp.EntryHTML, _ = h.servedText(c, cc, cp.Entry, cp.EntryHTML)
	cp.PlayerNotes, cp.PlayerNotesHTML, _ = h.servedText(c, cc, cp.PlayerNotes, cp.PlayerNotesHTML)
	if et != nil {
		cp.FieldsData = FilterRestrictedFields(cp.FieldsData, kept.FieldRules(&cp, et.Fields, userID), false, cp.IsOwnedBy(userID))
	}
	return &cp
}

// servedReply is the page a write route answers with: the copy a read would
// serve this caller, never the stored row. A write the caller is allowed to
// make does not make them a reader of the hidden parts.
func (h *Handler) servedReply(c *echo.Context, cc *campaigns.CampaignContext, entity *Entity) *Entity {
	if entity == nil || cc.CanAuthorDmOnly() {
		return entity
	}
	et, err := h.service.GetEntityTypeByID(c.Request().Context(), entity.EntityTypeID)
	if err != nil {
		// Without the category the restricted fields can't be told apart, so
		// none are served.
		cp := h.servedCopy(c, cc, entity, nil, auth.GetUserID(c))
		cp.FieldsData = nil
		return cp
	}
	return h.servedCopy(c, cc, entity, et, auth.GetUserID(c))
}

// editablePageIDs keeps the ids of pages this caller may edit, in order. The
// owner and Co-DMs keep every id; the ids come from a request body, so for
// anyone else each is checked like requirePageWrite checks one page.
func (h *Handler) editablePageIDs(c *echo.Context, cc *campaigns.CampaignContext, ids []string) []string {
	if cc.CanAuthorDmOnly() {
		return ids
	}
	ctx := c.Request().Context()
	role, userID := cc.VisibilityRole(), auth.GetUserID(c)
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if access, err := h.service.CheckEntityAccess(ctx, id, role, userID); err == nil && access.CanEdit {
			out = append(out, id)
		}
	}
	return out
}

// parentInView refuses moving pages under a page this caller cannot see, with
// the answer a missing page gives, so the move can't be used to look for one.
func (h *Handler) parentInView(c *echo.Context, cc *campaigns.CampaignContext, parentID *string) error {
	if parentID == nil || *parentID == "" || cc.CanAuthorDmOnly() {
		return nil
	}
	access, err := h.service.CheckEntityAccess(c.Request().Context(), *parentID, cc.VisibilityRole(), auth.GetUserID(c))
	if err != nil || !access.CanView {
		return apperror.NewBadRequest("parent entity not found")
	}
	return nil
}

// requireCreatableType refuses a Scribe a new page in the DM-only category:
// the page would vanish from their own view as soon as it was made.
func (h *Handler) requireCreatableType(c *echo.Context, cc *campaigns.CampaignContext, typeID int) error {
	if cc.CanAuthorDmOnly() {
		return nil
	}
	if et, err := h.service.GetEntityTypeByID(c.Request().Context(), typeID); err == nil && et.DMOnly() {
		return apperror.NewForbidden("only the owner or a Co-DM can add pages to this category")
	}
	return nil
}

// restrictionLevels maps each restricted key to how far it is hidden: 2 for
// GM-only, 1 for owner-only. Unlisted keys are shown to everyone.
func restrictionLevels(defs []FieldDefinition) map[string]int {
	out := make(map[string]int, 2)
	for i := range defs {
		lv := 0
		switch {
		case defs[i].GMOnly:
			lv = 2
		case defs[i].OwnerOnly:
			lv = 1
		}
		if lv > out[defs[i].Key] {
			out[defs[i].Key] = lv
		}
	}
	return out
}

// typeChangeUnhides reports whether moving a page from one category to
// another would show a stored value its current category hides: hidden
// fields are a deny-list, so a key the new category leaves unmarked is
// public. An unknown category counts as unhiding, so a failed lookup refuses.
func typeChangeUnhides(entity *Entity, from, to *EntityType) bool {
	if from == nil || to == nil {
		return true
	}
	now := restrictionLevels(RestrictionDefs(from.Fields, entity.FieldOverrides))
	after := restrictionLevels(RestrictionDefs(to.Fields, entity.FieldOverrides))
	for key, lv := range now {
		if v, ok := entity.FieldsData[key]; ok && v != nil && v != "" && after[key] < lv {
			return true
		}
	}
	return false
}

// keepRestrictedOverrides is a page field-list save from a writer who may
// not hide or show content: every field the stored list hides stays exactly
// as stored, mark included, whatever the save carries for its key, so the
// writer can neither unmark nor drop it. Fields the writer adds are theirs.
// A nil incoming list (a reset) keeps only the hidden fields.
func keepRestrictedOverrides(stored, incoming *FieldOverrides) *FieldOverrides {
	var kept []FieldDefinition
	keptKeys := map[string]bool{}
	if stored != nil {
		for _, f := range stored.Added {
			if f.GMOnly || f.OwnerOnly {
				kept = append(kept, f)
				keptKeys[f.Key] = true
			}
		}
	}
	if len(kept) == 0 {
		return incoming
	}
	out := &FieldOverrides{}
	if incoming != nil {
		out.Hidden = incoming.Hidden
		out.Modified = incoming.Modified
		for _, f := range incoming.Added {
			if !keptKeys[f.Key] {
				out.Added = append(out.Added, f)
			}
		}
	}
	out.Added = append(out.Added, kept...)
	return out
}

// keepHiddenOnMove leaves out of a Scribe's category change the pages whose
// move would show a value or a block their current category hides; only the
// owner or a Co-DM decides that.
func (h *Handler) keepHiddenOnMove(c *echo.Context, ids []string, target *EntityType) []string {
	ctx := c.Request().Context()
	types := map[int]*EntityType{}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		e, err := h.service.GetByID(ctx, id)
		if err != nil || e == nil {
			continue
		}
		from, seen := types[e.EntityTypeID]
		if !seen {
			from, _ = h.service.GetEntityTypeByID(ctx, e.EntityTypeID)
			types[e.EntityTypeID] = from
		}
		if typeChangeUnhides(e, from, target) {
			continue
		}
		moved := *e
		moved.EntityTypeID = target.ID
		if !uncoveredBy(ctx, h.service, e, &moved) {
			out = append(out, id)
		}
	}
	return out
}
