package notes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// MemberLister is satisfied by CampaignService for fetching campaign members.
type MemberLister interface {
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
}

// memberRef is a compact member representation for the sharing UI.
type memberRef struct {
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Role     string `json:"role"`
}

// MediaUploader is an interface for uploading files to the media system.
type MediaUploader interface {
	UploadRaw(ctx context.Context, campaignID, userID string, fileBytes []byte, originalName, mimeType string) (filePath string, err error)
}

// PictureUploader stores a picture written into a note and returns its media
// id. Separate from MediaUploader because the file is not an attachment: only
// readers of a note holding it may open it (media.UsageNoteImage).
type PictureUploader interface {
	UploadPicture(ctx context.Context, campaignID, userID string, fileBytes []byte, originalName, mimeType string) (mediaID string, err error)
}

// MaxNotePictureBytes caps one picture in a note. Notes are written by every
// player, so the cap is well under the Scribe upload limit; a bigger picture
// belongs on a page.
const MaxNotePictureBytes = 5 * 1024 * 1024

// notePictureTypes are the formats a note accepts, sniffed from the bytes
// rather than taken from the browser's claim.
var notePictureTypes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
}

// Handler handles HTTP requests for note operations. Handlers are thin:
// bind request, call service, render response. No business logic lives here.
type Handler struct {
	service         NoteService
	attService      AttachmentService
	mediaUploader   MediaUploader
	pictureUploader PictureUploader
	memberLister    MemberLister
	characterLister CharacterLister
	pageNamer       PageNamer
	pageLinker      PageLinker
	jotsGate        AppGate
	nights          NightEntries
	playerNotes     PlayerNotes
}

// SetNightEntries wires the game-night side for the route that starts a
// member's entry from the Journal. Without it that route answers not found.
func (h *Handler) SetNightEntries(n NightEntries) {
	h.nights = n
}

// StartNightEntry makes the viewer's Journal entry for one game night, or
// finds the one they have, and answers its id so the Journal can open it. It
// sits with the notes routes so the Journal's "Tonight" line works in the
// frame an outside app shows, which reaches only these.
// (POST /campaigns/:id/notes/night-entry  {"sessionId": "...", "date": "YYYY-MM-DD"})
func (h *Handler) StartNightEntry(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.nights == nil {
		return apperror.NewNotFound("game-night entries are not available")
	}
	var req struct {
		SessionID string `json:"sessionId"`
		Date      string `json:"date"`
	}
	if err := c.Bind(&req); err != nil {
		return apperror.NewBadRequest("invalid request")
	}
	id, err := h.nights.StartEntry(c.Request().Context(), cc.Campaign.ID, viewerFor(c, cc), req.SessionID, req.Date)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"noteId": id})
}

// NewHandler creates a new note handler backed by the given service.
func NewHandler(service NoteService) *Handler {
	return &Handler{service: service}
}

// SetJotsGate sets the check for whether Jot notes are on in a campaign
// (the "jot-notes" addon), for the frames an outside app shows.
func (h *Handler) SetJotsGate(g AppGate) {
	h.jotsGate = g
}

// SetAttachmentService sets the attachment service for audio upload support.
func (h *Handler) SetAttachmentService(as AttachmentService) {
	h.attService = as
}

// SetMediaUploader sets the media uploader for attachment file storage.
func (h *Handler) SetMediaUploader(mu MediaUploader) {
	h.mediaUploader = mu
}

// SetMemberLister sets the member lister for the share-with-players picker.
func (h *Handler) SetMemberLister(ml MemberLister) {
	h.memberLister = ml
}

// SetCharacterLister sets the lookup behind the Journal's claim card.
func (h *Handler) SetCharacterLister(cl CharacterLister) {
	h.characterLister = cl
}

// SetPageNamer sets the lookup that names the pages jots sit on.
func (h *Handler) SetPageNamer(pn PageNamer) {
	h.pageNamer = pn
}

// SetPageLinker sets the lookup of pages that link a note, for backlinks.
func (h *Handler) SetPageLinker(pl PageLinker) {
	h.pageLinker = pl
}

// List returns notes for the current user in the campaign (GET /campaigns/:id/notes).
// Returns own notes + shared notes from other users.
// Supports ?scope=all (default), ?scope=campaign (campaign-wide only),
// ?scope=entity&entity_id=<eid> (entity-scoped) and ?scope=jots.
func (h *Handler) List(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var scope ListScope
	switch c.QueryParam("scope") {
	case "entity":
		scope = ListScope{Kind: "entity", EntityID: c.QueryParam("entity_id")}
		if scope.EntityID == "" {
			return apperror.NewBadRequest("entity_id is required for entity scope")
		}
	case "campaign":
		scope = ListScope{Kind: "campaign"}
	case "jots":
		scope = ListScope{Kind: "jots"}
	}

	notes, err := h.service.ListVisible(c.Request().Context(), cc.Campaign.ID, viewerFor(c, cc), scope)
	if err != nil {
		return err
	}
	if notes == nil {
		notes = []Note{}
	}
	return c.JSON(http.StatusOK, notes)
}

// Get returns one note (GET /campaigns/:id/notes/:noteId).
func (h *Handler) Get(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	note, err := h.viewableNote(c, cc, c.Param("noteId"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, note)
}

// Index returns the viewer's Journal list (GET /campaigns/:id/notes/index).
func (h *Handler) Index(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	idx, err := h.service.JournalIndex(c.Request().Context(), cc.Campaign.ID, viewerFor(c, cc))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, idx)
}

// Search finds the viewer's notes by title or text
// (GET /campaigns/:id/notes/search?q=…[&jots=1]).
func (h *Handler) Search(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	hits, err := h.service.Search(c.Request().Context(), cc.Campaign.ID, viewerFor(c, cc),
		c.QueryParam("q"), c.QueryParam("jots") == "1")
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, hits)
}

// Backlinks lists what links to a note, as far as the viewer may see: notes
// and pages (GET /campaigns/:id/notes/:noteId/backlinks).
func (h *Handler) Backlinks(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	noteID := c.Param("noteId")
	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}
	ctx := c.Request().Context()
	viewer := viewerFor(c, cc)
	refs, err := h.service.Backlinks(ctx, cc.Campaign.ID, viewer, noteID)
	if err != nil {
		return err
	}
	out := LinksIn{Notes: refs, Pages: []PageRef{}}
	if out.Notes == nil {
		out.Notes = []NoteRef{}
	}
	if h.pageLinker != nil {
		// Inline secrets are for the owner and Co-DMs, as on the entry route.
		pages, err := h.pageLinker.PagesLinkingNote(ctx, cc.Campaign.ID, viewer, cc.CanAuthorDmOnly(), noteID)
		if err != nil {
			return err
		}
		if pages != nil {
			out.Pages = pages
		}
	}
	return c.JSON(http.StatusOK, out)
}

// PageRefs lists the viewer's Journal notes that link to a page
// (GET /campaigns/:id/notes/page-refs?entity_id=…).
func (h *Handler) PageRefs(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	refs, err := h.service.PageRefs(c.Request().Context(), cc.Campaign.ID, viewerFor(c, cc), c.QueryParam("entity_id"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, refs)
}

// Labels resolves [[note]] link labels for the viewer
// (GET /campaigns/:id/notes/labels?ids=a,b,…). A note the viewer cannot see
// is absent from the result, exactly like one that does not exist.
func (h *Handler) Labels(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	labels, err := h.service.Labels(c.Request().Context(), cc.Campaign.ID, viewerFor(c, cc),
		strings.Split(c.QueryParam("ids"), ","))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, labels)
}

// Bulk applies one action to several of the viewer's own notes
// (POST /campaigns/:id/notes/bulk).
func (h *Handler) Bulk(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var req BulkRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	res, err := h.service.Bulk(c.Request().Context(), cc.Campaign.ID, viewerFor(c, cc), req)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

// maxPageNames caps one page-name lookup; the jot panel asks per list.
const maxPageNames = 200

// PageNames names the pages behind jots, for the viewer
// (GET /campaigns/:id/notes/page-names?ids=a,b,…). A page the viewer cannot
// see is absent, exactly like one that does not exist.
func (h *Handler) PageNames(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	var ids []string
	seen := map[string]bool{}
	for _, id := range strings.Split(c.QueryParam("ids"), ",") {
		if idPattern.MatchString(id) && !seen[id] && len(ids) < maxPageNames {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	names := map[string]string{}
	if h.pageNamer != nil && len(ids) > 0 {
		var err error
		if names, err = h.pageNamer.PageNames(c.Request().Context(), cc.Campaign.ID, viewerFor(c, cc), ids); err != nil {
			return err
		}
	}
	return c.JSON(http.StatusOK, names)
}

// SendToJournal copies one of the caller's jots into a new Journal note
// (POST /campaigns/:id/notes/:noteId/send-to-journal). Owner only.
func (h *Handler) SendToJournal(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	viewer := viewerFor(c, cc)
	jot, err := h.viewableNote(c, cc, c.Param("noteId"))
	if err != nil {
		return err
	}
	if !jot.IsOwnedBy(viewer.UserID(), cc.Campaign.ID) {
		return apperror.NewNotFound("note not found")
	}
	pageName := ""
	if h.pageNamer != nil && jot.EntityID != nil {
		// The note's backlink reads as the page's name, looked up as the
		// owner sees it; a page they can no longer see stays unnamed.
		if names, err := h.pageNamer.PageNames(c.Request().Context(), cc.Campaign.ID, viewer, []string{*jot.EntityID}); err == nil {
			pageName = names[*jot.EntityID]
		}
	}
	res, err := h.service.SendToJournal(c.Request().Context(), cc.Campaign.ID, viewer, jot.ID, pageName)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if res.Existing {
		status = http.StatusOK
	}
	return c.JSON(status, res)
}

// Create adds a new note (POST /campaigns/:id/notes).
func (h *Handler) Create(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}

	var req CreateNoteRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	note, err := h.service.Create(c.Request().Context(), cc.Campaign.ID, viewerFor(c, cc), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, note)
}

// Update modifies an existing note (PUT /campaigns/:id/notes/:noteId).
// Access: anyone who can view the note may edit its title and body; only its
// owner may change sharing, pinning, archiving or its folder.
func (h *Handler) Update(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	viewer := viewerFor(c, cc)
	noteID := c.Param("noteId")

	existing, err := h.viewableNote(c, cc, noteID)
	if err != nil {
		return err
	}

	var req UpdateNoteRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}
	if !existing.IsOwnedBy(viewer.UserID(), cc.Campaign.ID) {
		req.StripOwnerOnly()
	}

	note, err := h.service.Update(c.Request().Context(), noteID, viewer, req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, note)
}

// Delete removes a note (DELETE /campaigns/:id/notes/:noteId).
// Only the note owner can delete.
func (h *Handler) Delete(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)
	noteID := c.Param("noteId")

	existing, err := h.service.GetByID(c.Request().Context(), noteID)
	if err != nil {
		return err
	}
	if existing.UserID != userID || existing.CampaignID != cc.Campaign.ID {
		return apperror.NewNotFound("note not found")
	}

	if err := h.service.Delete(c.Request().Context(), noteID); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// ToggleCheck toggles a checklist item (POST /campaigns/:id/notes/:noteId/toggle).
func (h *Handler) ToggleCheck(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	noteID := c.Param("noteId")

	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	var req ToggleCheckRequest
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid JSON body")
	}

	note, err := h.service.ToggleCheck(c.Request().Context(), noteID, req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, note)
}

// Lock acquires the edit lock on a shared note (POST /campaigns/:id/notes/:noteId/lock).
func (h *Handler) Lock(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)
	noteID := c.Param("noteId")

	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	note, err := h.service.AcquireLock(c.Request().Context(), noteID, userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, note)
}

// Unlock releases the edit lock (POST /campaigns/:id/notes/:noteId/unlock).
func (h *Handler) Unlock(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)
	noteID := c.Param("noteId")

	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	if err := h.service.ReleaseLock(c.Request().Context(), noteID, userID); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// Heartbeat keeps the edit lock alive (POST /campaigns/:id/notes/:noteId/heartbeat).
func (h *Handler) Heartbeat(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)
	noteID := c.Param("noteId")

	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	if err := h.service.Heartbeat(c.Request().Context(), noteID, userID); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// ForceUnlock releases any user's lock (POST /campaigns/:id/notes/:noteId/force-unlock).
// Requires campaign owner role.
func (h *Handler) ForceUnlock(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	noteID := c.Param("noteId")

	if cc.MemberRole < campaigns.RoleOwner {
		return apperror.NewForbidden("only campaign owners can force-unlock notes")
	}
	// The note must be one this campaign's owner can see: an owner of one
	// campaign may not reach into another campaign's notes by ID.
	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	if err := h.service.ForceReleaseLock(c.Request().Context(), noteID); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// ListVersions returns version history (GET /campaigns/:id/notes/:noteId/versions).
func (h *Handler) ListVersions(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	noteID := c.Param("noteId")

	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	versions, err := h.service.ListVersions(c.Request().Context(), noteID)
	if err != nil {
		return err
	}
	if versions == nil {
		versions = []NoteVersion{}
	}
	return c.JSON(http.StatusOK, versions)
}

// GetVersion returns a specific version (GET /campaigns/:id/notes/:noteId/versions/:vid).
func (h *Handler) GetVersion(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	noteID := c.Param("noteId")
	versionID := c.Param("vid")

	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	version, err := h.service.GetVersion(c.Request().Context(), versionID)
	if err != nil {
		return err
	}
	// Access to the note in the URL is not access to a version of some
	// other note: the version must belong to it.
	if version.NoteID != noteID {
		return apperror.NewNotFound("note version not found")
	}
	return c.JSON(http.StatusOK, version)
}

// RestoreVersion reverts a note to a previous version
// (POST /campaigns/:id/notes/:noteId/versions/:vid/restore).
func (h *Handler) RestoreVersion(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)
	noteID := c.Param("noteId")
	versionID := c.Param("vid")

	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	note, err := h.service.RestoreVersion(c.Request().Context(), noteID, versionID, userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, note)
}

// ShowJournal renders the Journal (GET /campaigns/:id/journal, and
// /journal/:noteId to open it at one note). Full page or HTMX fragment.
func (h *Handler) ShowJournal(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	view := h.journalView(c, cc)
	// middleware.Render runs the layout injector: without it the page draws
	// the signed-out chrome and the widget never learns who is viewing.
	if middleware.IsHTMX(c) {
		return middleware.Render(c, http.StatusOK, JournalFragment(cc, view))
	}
	return middleware.Render(c, http.StatusOK, JournalPage(cc, view))
}

// EmbedFragment returns the Journal or the Jot notes panel as an HTML
// fragment for the frame an allowed app shows
// (GET /api/notes-app/campaigns/:id/notes/embed?mode=journal|jots&entity=).
// The same templates as the site, so the frame has every Journal feature.
func (h *Handler) EmbedFragment(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	switch c.QueryParam("mode") {
	case "journal":
		return middleware.Render(c, http.StatusOK, JournalFragment(cc, h.journalView(c, cc)))
	case "jots":
		if h.jotsGate != nil {
			on, err := h.jotsGate(c.Request().Context(), cc.Campaign.ID)
			if err != nil {
				return apperror.NewInternal(err)
			}
			if !on {
				return apperror.NewForbidden("Jot notes are turned off in this campaign")
			}
		}
		entityID := c.QueryParam("entity")
		if entityID != "" && !idPattern.MatchString(entityID) {
			entityID = ""
		}
		return middleware.Render(c, http.StatusOK, JotsEmbedFragment(cc, entityID, h.playerNotesOn(c, cc)))
	default:
		return apperror.NewBadRequest("mode must be journal or jots")
	}
}

// journalView gathers the page's server-side inputs. The deep-linked id is
// only echoed back when id-shaped; whether the note exists or may be seen is
// answered later by the gated JSON route, never by this page.
func (h *Handler) journalView(c *echo.Context, cc *campaigns.CampaignContext) JournalView {
	// The same test that admits someone to notes shared with the GM.
	view := JournalView{IsGM: permissions.CanSeeDmOnly(cc.VisibilityRole())}
	if id := c.Param("noteId"); idPattern.MatchString(id) {
		view.NoteID = id
	}
	if view.IsGM || h.characterLister == nil {
		return view
	}
	chars, err := h.characterLister.ClaimedCharacters(c.Request().Context(), cc.Campaign.ID, auth.GetUserID(c))
	if err != nil {
		// The card is a nicety: a failed lookup must not take the page down.
		slog.Warn("journal: claimed character lookup failed",
			slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return view
	}
	if len(chars) > 0 {
		view.Character = &chars[0] // most recently played first
	}
	return view
}

// MembersAPI returns campaign members as JSON for the share-with-players picker.
// GET /campaigns/:id/notes/members
func (h *Handler) MembersAPI(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if h.memberLister == nil {
		return c.JSON(http.StatusOK, []memberRef{})
	}

	ms, err := h.memberLister.ListMembers(c.Request().Context(), cc.Campaign.ID)
	if err != nil {
		return err
	}

	refs := make([]memberRef, 0, len(ms))
	for _, m := range ms {
		refs = append(refs, memberRef{
			UserID:   m.UserID,
			Username: m.DisplayName,
			Role:     m.Role.String(),
		})
	}
	return c.JSON(http.StatusOK, refs)
}

// viewerFor is the note viewer for the session user. VisibilityRole folds a
// co-DM grant into the Owner tier, which is exactly who "shared with the GM"
// admits.
func viewerFor(c *echo.Context, cc *campaigns.CampaignContext) permissions.Viewer {
	return permissions.RequestViewer(cc.VisibilityRole(), auth.GetUserID(c))
}

// viewableNote loads noteID and returns it only if the session user can view
// it in this campaign (Note.CanView, the one predicate the web and REST API
// routes share). Anything else is a 404, so a response never confirms that a
// note the caller cannot see exists.
func (h *Handler) viewableNote(c *echo.Context, cc *campaigns.CampaignContext, noteID string) (*Note, error) {
	note, err := h.service.GetByID(c.Request().Context(), noteID)
	if err != nil {
		return nil, err
	}
	if !note.CanView(viewerFor(c, cc), cc.Campaign.ID) {
		return nil, apperror.NewNotFound("note not found")
	}
	return note, nil
}

// --- Attachment Handlers ---

// ListAttachments returns attachments for a note.
// GET /campaigns/:id/notes/:nid/attachments
func (h *Handler) ListAttachments(c *echo.Context) error {
	if h.attService == nil {
		return c.JSON(http.StatusOK, []NoteAttachment{})
	}

	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	noteID := c.Param("nid")

	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	attachments, err := h.attService.ListAttachments(c.Request().Context(), noteID)
	if err != nil {
		return err
	}
	if attachments == nil {
		attachments = []NoteAttachment{}
	}
	return c.JSON(http.StatusOK, attachments)
}

// SetPictureUploader wires the store for pictures written into notes.
func (h *Handler) SetPictureUploader(u PictureUploader) {
	h.pictureUploader = u
}

// UploadPicture stores a picture a player is writing into a note and returns
// its media id (POST /campaigns/:id/notes/pictures). Open to every member who
// can use notes: unlike /media/upload it needs no Scribe role, because the
// file is private to the readers of the note that ends up holding it.
func (h *Handler) UploadPicture(c *echo.Context) error {
	if h.pictureUploader == nil {
		return apperror.NewBadRequest("pictures not configured")
	}
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)

	// A little headroom over the file for the multipart framing.
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, MaxNotePictureBytes+64*1024)
	file, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return apperror.NewBadRequest("picture too large; maximum size is 5 MB")
		}
		return apperror.NewBadRequest("no file provided")
	}
	src, err := file.Open()
	if err != nil {
		return apperror.NewBadRequest("could not read uploaded file")
	}
	defer func() { _ = src.Close() }()

	fileBytes, err := io.ReadAll(io.LimitReader(src, MaxNotePictureBytes+1))
	if err != nil {
		return apperror.NewBadRequest("could not read uploaded file")
	}
	if len(fileBytes) > MaxNotePictureBytes {
		return apperror.NewBadRequest("picture too large; maximum size is 5 MB")
	}
	mimeType := http.DetectContentType(fileBytes)
	if !notePictureTypes[mimeType] {
		return apperror.NewBadRequest("unsupported file type; use a PNG, JPEG, GIF or WebP picture")
	}

	id, err := h.pictureUploader.UploadPicture(c.Request().Context(), cc.Campaign.ID, userID, fileBytes, file.Filename, mimeType)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, map[string]string{"id": id, "url": "/media/" + id})
}

// MaxNoteAttachmentBytes is the most one attached recording is read; the media
// service's own per-file limit is usually lower.
const MaxNoteAttachmentBytes = 100 * 1024 * 1024

// UploadAttachment uploads an audio file and attaches it to a note.
// POST /campaigns/:id/notes/:nid/attachments
func (h *Handler) UploadAttachment(c *echo.Context) error {
	if h.attService == nil || h.mediaUploader == nil {
		return apperror.NewBadRequest("attachments not configured")
	}

	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)
	noteID := c.Param("nid")

	// Attaching audio is editing the note: anyone who can view it in this
	// campaign, as for its body.
	if _, err := h.viewableNote(c, cc, noteID); err != nil {
		return err
	}

	file, err := c.FormFile("file")
	if err != nil {
		return apperror.NewBadRequest("no file provided")
	}

	// Read file bytes.
	src, err := file.Open()
	if err != nil {
		return apperror.NewBadRequest("could not read uploaded file")
	}
	defer func() { _ = src.Close() }()

	fileBytes, err := io.ReadAll(io.LimitReader(src, MaxNoteAttachmentBytes))
	if err != nil {
		return apperror.NewBadRequest("could not read uploaded file")
	}

	mimeType := file.Header.Get("Content-Type")

	// Upload via media service.
	filePath, err := h.mediaUploader.UploadRaw(c.Request().Context(),
		cc.Campaign.ID, userID, fileBytes, file.Filename, mimeType)
	if err != nil {
		return err
	}

	// Create attachment record.
	att := &NoteAttachment{
		NoteID:       noteID,
		CampaignID:   cc.Campaign.ID,
		FilePath:     filePath,
		OriginalName: file.Filename,
		MimeType:     mimeType,
		FileSize:     int64(len(fileBytes)),
	}
	if err := h.attService.CreateAttachment(c.Request().Context(), att); err != nil {
		return err
	}

	return c.JSON(http.StatusCreated, att)
}

// DeleteAttachment removes an attachment.
// DELETE /campaigns/:id/notes/:nid/attachments/:aid
func (h *Handler) DeleteAttachment(c *echo.Context) error {
	if h.attService == nil {
		return apperror.NewBadRequest("attachments not configured")
	}

	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)
	noteID := c.Param("nid")
	attID := c.Param("aid")

	note, err := h.viewableNote(c, cc, noteID)
	if err != nil {
		return err
	}
	// Only note owner or campaign owner can delete attachments.
	if note.UserID != userID && cc.MemberRole < campaigns.RoleOwner {
		return apperror.NewForbidden("only note owner or campaign owner can delete attachments")
	}

	// Verify attachment belongs to this note.
	att, err := h.attService.GetAttachment(c.Request().Context(), attID)
	if err != nil {
		return err
	}
	if att.NoteID != noteID {
		return apperror.NewNotFound("attachment not found")
	}

	if _, err := h.attService.DeleteAttachment(c.Request().Context(), attID); err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}

// UpdateTranscript saves or updates the transcript text for an attachment.
// PUT /campaigns/:id/notes/:nid/attachments/:aid/transcript
func (h *Handler) UpdateTranscript(c *echo.Context) error {
	if h.attService == nil {
		return apperror.NewBadRequest("attachments not configured")
	}

	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	userID := auth.GetUserID(c)
	noteID := c.Param("nid")
	attID := c.Param("aid")

	note, err := h.viewableNote(c, cc, noteID)
	if err != nil {
		return err
	}
	if note.UserID != userID && cc.MemberRole < campaigns.RoleOwner {
		return apperror.NewForbidden("access denied")
	}

	// Verify attachment belongs to this note.
	att, err := h.attService.GetAttachment(c.Request().Context(), attID)
	if err != nil {
		return err
	}
	if att.NoteID != noteID {
		return apperror.NewNotFound("attachment not found")
	}

	var req struct {
		Transcript string `json:"transcript"`
	}
	if err := json.NewDecoder(c.Request().Body).Decode(&req); err != nil {
		return apperror.NewBadRequest("invalid request body")
	}

	if err := h.attService.UpdateTranscript(c.Request().Context(), attID, req.Transcript); err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}
