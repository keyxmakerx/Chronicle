package media

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/redis/go-redis/v9"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// MemberChecker verifies campaign membership and role without importing the
// full campaigns service. Implemented via an adapter in app/routes.go.
type MemberChecker interface {
	IsCampaignMember(campaignID, userID string) bool

	// MemberRole returns the caller's role in campaignID on campaigns.Role's
	// scale (RoleNone=0, RolePlayer=1, RoleScribe=2, RoleOwner=3), or
	// RoleNone if not a member. Gates campaign-scoped media writes at the
	// same Scribe+ threshold other campaign media write routes use.
	MemberRole(campaignID, userID string) int

	// IsUserDmGranted reports whether the campaign owner granted the user
	// dm_only/co-DM visibility (mirrors campaigns.CampaignService.
	// IsUserDmGranted). ADR-058 requires the promoted role
	// (VisibilityRole()'s formula: DM-granted -> RoleOwner, else raw
	// MemberRole) wherever a campaign context exists, so a co-DM sees what
	// the DM sees. The unscoped /media/:id route has no
	// *campaigns.CampaignContext, so checkMediaAccess recomposes that
	// formula from MemberRole + this call.
	IsUserDmGranted(campaignID, userID string) bool
}

// EntityVisibilityFilter narrows a set of entity IDs to the ones a given
// viewer (role + userID) may see. Implemented by an adapter over the
// entities plugin's canonical EntityService.FilterViewableEntityIDs — media
// forwards to this seam rather than keeping its own copy of the visibility
// predicate.
//
// ADR-058: a file at least one entity references is readable when at least
// one of those entities is visible to the viewer. Nil is a valid (if
// unwired) value — checkMediaAccess fails closed when it is nil.
type EntityVisibilityFilter interface {
	FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)
}

// NoteMediaAccess answers the one question that decides who may open a note
// picture: can this person read a note in the campaign whose body holds the
// file? Implemented over the notes service in app/routes.go so media never
// reads note tables or repeats the notes visibility rule. Nil is a valid
// (unwired) value -- checkNoteImageAccess then admits only the uploader.
type NoteMediaAccess interface {
	CanReadNoteMedia(ctx context.Context, campaignID, mediaID string, role int, userID string) (bool, error)
}

// MapImageGuard says whether a media file is the background of a map that has a
// shadowed area. Implemented by the maps plugin (media never reads map data),
// because the original picture of such a map must not reach anyone who is not
// meant to see under the shadows, however they obtained its id or a link.
//
// IsMapPicture is the wider question (any map, shadowed or not) the sync media
// API asks before minting a cookieless link.
type MapImageGuard interface {
	IsShadowedMapImage(ctx context.Context, campaignID, mediaID string) (bool, error)
	IsMapPicture(ctx context.Context, campaignID, mediaID string) (bool, error)
	// HiddenMapPicture is whether the file is the picture only of maps this
	// viewer may not see: a Player sees a map once it is given to a character
	// of theirs.
	HiddenMapPicture(ctx context.Context, campaignID, mediaID string, role int, userID string) (bool, error)
}

// CardPictureViewer is who is asking about a card's picture: the same three
// facts the decks plugin reads off a request (membership role, the role the
// promoted visibility rule gives, and whether they are a Director), taken
// here from the one promotion formula the rest of the media server uses.
type CardPictureViewer struct {
	UserID         string
	MemberRole     int
	VisibilityRole int
	Director       bool
}

// CardPictureUse names one card that wears a media file, for the "where is
// this used" list a Director reads.
type CardPictureUse struct {
	DeckName string
	CardName string
}

// CardPictureGuard says whether a media file is the picture of a card in a
// deck, and whether a given viewer may see it right now. Implemented over the
// decks plugin (media never reads deck tables), because a card's face is
// secret until it is face up to someone, and its picture is the face. The
// answer is never cached here or on the decks side.
type CardPictureGuard interface {
	// IsCardPicture is true on error, so a caller that ignores the error refuses.
	IsCardPicture(ctx context.Context, campaignID, mediaID string) (bool, error)
	// CardPictureSeenBy is true while a copy of a card wearing the file is
	// face up to the viewer by the decks plugin's own rules.
	CardPictureSeenBy(ctx context.Context, campaignID, mediaID string, v CardPictureViewer) (bool, error)
	// CardPictureIDs lists every media file a card of the campaign wears.
	CardPictureIDs(ctx context.Context, campaignID string) ([]string, error)
	// CardPictureUses names the cards wearing the file; empty for a non-Director.
	CardPictureUses(ctx context.Context, campaignID, mediaID string, v CardPictureViewer) ([]CardPictureUse, error)
}

// OwnPageChecker answers the one question that lets a player upload into a
// campaign: is this the page they claimed there? A claiming player may
// change their own hero's picture (entities' authorizeOwnPageWrite), and the
// picture has to be uploaded first. Implemented over the entities service in
// app/routes.go; nil keeps campaign uploads at Scribe and above.
type OwnPageChecker interface {
	OwnsPage(ctx context.Context, campaignID, entityID, userID string) bool
}

// SecurityEventLogger records security events for the admin security dashboard.
// Implemented by the admin security service; wired after both are initialized.
type SecurityEventLogger interface {
	LogEvent(ctx context.Context, eventType, userID, actorID, ip, userAgent string, details map[string]any) error
}

// Handler handles HTTP requests for media operations.
type Handler struct {
	// hiddenUses are where pictures are used out of players' sight.
	hiddenUses []HiddenPictureUses

	service          MediaService
	signer           *URLSigner
	memberChecker    MemberChecker
	securityLogger   SecurityEventLogger
	entityVisibility EntityVisibilityFilter
	pagePictures     PagePictures
	// mapImages is consulted after every other access check. Nil means no maps
	// plugin is wired (tests); production wiring is pinned by a test in app.
	mapImages MapImageGuard
	// cardPictures is consulted after the map guard. Nil means no decks are
	// wired (tests); production wiring is pinned by a test in app.
	cardPictures CardPictureGuard
	// noteMedia decides note pictures; see NoteMediaAccess.
	noteMedia NoteMediaAccess
	// ownPages lets a claiming player upload their hero's picture.
	ownPages OwnPageChecker
	// cache is optional (nil in tests and any deploy without Redis wired).
	// A miss or error falls through to computing the decision fresh — the
	// cache can only make ADR-058's access check slower, never laxer.
	cache *redis.Client
	// refusalFloor is the earliest a "not found" from Serve or ServeThumbnail
	// may be answered, timed from the request's start; see holdRefusal.
	refusalFloor time.Duration
}

// mediaRefusalFloor is well above the slowest refusal (a lookup that finds
// a file, then the page-visibility queries that refuse it), so every refusal
// leaves at the same moment.
const mediaRefusalFloor = 50 * time.Millisecond

// NewHandler creates a new media handler.
func NewHandler(service MediaService) *Handler {
	return &Handler{service: service, refusalFloor: mediaRefusalFloor}
}

// holdRefusal answers a "not found" no sooner than refusalFloor after start.
// A refusal of a real file runs the access checks a missing id skips, so
// without the hold its response time would tell a caller that a guessed id
// names a real file. Anything else is answered at once.
//
// Every refusal is also marked uncacheable. A refusal is an answer for this
// viewer at this moment, and one that fails after the file's own headers were
// written would otherwise carry the long public lifetime meant for the file.
func (h *Handler) holdRefusal(c *echo.Context, start time.Time, err error) error {
	if err != nil {
		c.Response().Header().Set("Cache-Control", "no-store")
	}
	if err == nil || h.refusalFloor <= 0 || !isNotFound(err) {
		return err
	}
	wait := time.NewTimer(time.Until(start.Add(h.refusalFloor)))
	defer wait.Stop()
	select {
	case <-wait.C:
	case <-c.Request().Context().Done():
	}
	return err
}

// isNotFound is true for a domain 404 and for echo's own, which c.File
// returns when a file's row exists but its bytes are gone.
func isNotFound(err error) bool {
	if apperror.SafeCode(err) == http.StatusNotFound {
		return true
	}
	return echo.StatusCode(err) == http.StatusNotFound
}

// SetURLSigner sets the HMAC URL signer for signed URL generation and
// verification. Called during wiring in app/routes.go.
func (h *Handler) SetURLSigner(signer *URLSigner) {
	h.signer = signer
}

// SetMemberChecker sets the campaign membership checker for access control
// on private campaign media. Called during wiring in app/routes.go.
func (h *Handler) SetMemberChecker(checker MemberChecker) {
	h.memberChecker = checker
}

// SetEntityVisibilityFilter wires the entity-visibility seam (ADR-058
// decision 1). Called during wiring in app/routes.go, reusing the same
// entityVisibilityFilterAdapter sessions/npcs/armory already construct
// there — media does not get its own adapter type either.
func (h *Handler) SetEntityVisibilityFilter(f EntityVisibilityFilter) {
	h.entityVisibility = f
}

// SetMapImageGuard wires the shadowed-map-picture check. Called during wiring in
// app/routes.go.
func (h *Handler) SetMapImageGuard(g MapImageGuard) {
	h.mapImages = g
}

// SetCardPictureGuard wires the card-picture check. Called during wiring in
// app/routes.go.
func (h *Handler) SetCardPictureGuard(g CardPictureGuard) {
	h.cardPictures = g
}

// CardPictureGuardWired reports whether the guard is set, so the app's wiring
// test can prove production never serves media without it.
func (h *Handler) CardPictureGuardWired() bool {
	return h.cardPictures != nil
}

// SetOwnPageChecker wires the claimed-page rule for hero pictures.
func (h *Handler) SetOwnPageChecker(o OwnPageChecker) {
	h.ownPages = o
}

// SetNoteMediaAccess wires the note-reader rule for note pictures.
func (h *Handler) SetNoteMediaAccess(n NoteMediaAccess) {
	h.noteMedia = n
}

// NoteMediaAccessWired reports whether the rule is set, so the app's wiring
// test can pin that production wires it.
func (h *Handler) NoteMediaAccessWired() bool {
	return h.noteMedia != nil
}

// MapImageGuardWired reports whether the guard is set, so the app's wiring test
// can prove production never serves media without it.
func (h *Handler) MapImageGuardWired() bool {
	return h.mapImages != nil
}

// SetCache wires the Redis client used to cache the ADR-058 entity-scoped
// access decision per (file, viewer). nil disables caching (every request
// recomputes the decision, fail-safe).
func (h *Handler) SetCache(rdb *redis.Client) {
	h.cache = rdb
}

// SetSecurityLogger wires a security event logger for recording media events
// (uploads, deletes, quota failures). Called during wiring in app/routes.go.
func (h *Handler) SetSecurityLogger(logger SecurityEventLogger) {
	h.securityLogger = logger
}

// logSecurityEvent fires a security event if a logger is wired. Fire-and-forget
// so media operations are never blocked by logging failures.
func (h *Handler) logSecurityEvent(ctx context.Context, eventType, userID, actorID, ip, userAgent string, details map[string]any) {
	if h.securityLogger != nil {
		_ = h.securityLogger.LogEvent(ctx, eventType, userID, actorID, ip, userAgent, details)
	}
}

// Upload handles multipart file uploads (POST /media/upload).
func (h *Handler) Upload(c *echo.Context) error {
	userID := auth.GetUserID(c)
	if userID == "" {
		return apperror.NewUnauthorized("authentication required")
	}

	// Authorize the write before touching the file: campaign_id is
	// caller-supplied form data, so without this check any authenticated
	// user who knew a campaign UUID could write into its media space (and
	// the dedup short-circuit would hand back an existing file's signed
	// URL for that campaign on a byte match). Scribe+ matches every other
	// campaign-scoped media write route. A blank campaign_id (avatars,
	// backdrops — routed through other endpoints) stays unscoped.
	// A Player gets in for one thing only: the picture of the page they
	// claimed, named by entity_id. Such an upload never merges with an
	// existing file (see UploadInput.NoMerge).
	ownPicture := false
	// A moving token belongs to a page, and the page is what decides who may
	// add one, so an upload that names no page is refused for every role.
	if c.FormValue("usage_type") == UsageTokenLoop && c.FormValue("entity_id") == "" {
		return apperror.NewBadRequest("a moving token must name its page")
	}
	if campaignID := c.FormValue("campaign_id"); campaignID != "" {
		role := int(campaigns.RoleNone)
		if h.memberChecker != nil {
			role = h.memberChecker.MemberRole(campaignID, userID)
		}
		if role < int(campaigns.RoleScribe) {
			ownPicture = role >= int(campaigns.RolePlayer) && h.ownPages != nil &&
				(c.FormValue("usage_type") == UsageEntityImage || c.FormValue("usage_type") == UsageTokenLoop) && c.FormValue("entity_id") != "" &&
				h.ownPages.OwnsPage(c.Request().Context(), campaignID, c.FormValue("entity_id"), userID)
			if !ownPicture {
				slog.Warn("media upload: rejected, insufficient campaign role",
					slog.String("user_id", userID),
					slog.String("campaign_id", campaignID),
				)
				return apperror.NewForbidden("insufficient permissions to upload media to this campaign")
			}
		}
	}

	file, err := c.FormFile("file")
	if err != nil {
		slog.Warn("media upload: FormFile error",
			slog.String("user_id", userID),
			slog.Any("error", err),
		)
		return apperror.NewBadRequest("no file provided")
	}

	src, err := file.Open()
	if err != nil {
		slog.Error("media upload: file open error",
			slog.String("user_id", userID),
			slog.Any("error", err),
		)
		return apperror.NewInternal(err)
	}
	defer func() { _ = src.Close() }()

	fileBytes, err := io.ReadAll(src)
	if err != nil {
		// MaxBytesReader returns a specific error when body exceeds limit.
		if err.Error() == "http: request body too large" {
			return apperror.NewBadRequest("file too large")
		}
		slog.Error("media upload: read error",
			slog.String("user_id", userID),
			slog.Any("error", err),
		)
		return apperror.NewInternal(err)
	}

	// Detect MIME type from file content if browser didn't provide one.
	declaredMime := file.Header.Get("Content-Type")
	if declaredMime == "" || declaredMime == "application/octet-stream" {
		declaredMime = http.DetectContentType(fileBytes)
	}

	input := UploadInput{
		CampaignID:   c.FormValue("campaign_id"),
		UploadedBy:   userID,
		OriginalName: file.Filename,
		MimeType:     declaredMime,
		FileSize:     int64(len(fileBytes)),
		UsageType:    c.FormValue("usage_type"),
		FileBytes:    fileBytes,
		NoMerge:      ownPicture,
	}

	if input.UsageType, err = ClientUsageType(input.UsageType); err != nil {
		return err
	}

	mediaFile, err := h.service.Upload(c.Request().Context(), input)
	if err != nil {
		// Log quota-exceeded errors as security events for admin visibility.
		if apperror.SafeCode(err) == http.StatusBadRequest &&
			(strings.Contains(err.Error(), "quota") || strings.Contains(err.Error(), "limit")) {
			h.logSecurityEvent(c.Request().Context(), "media.quota_exceeded",
				userID, "", c.RealIP(), c.Request().UserAgent(),
				map[string]any{
					"campaign_id": input.CampaignID,
					"mime_type":   input.MimeType,
					"size":        input.FileSize,
					"reason":      apperror.SafeMessage(err),
				})
		}
		return err
	}

	h.logSecurityEvent(c.Request().Context(), "media.uploaded",
		userID, "", c.RealIP(), c.Request().UserAgent(),
		map[string]any{
			"file_id":     mediaFile.ID,
			"campaign_id": input.CampaignID,
			"mime_type":   mediaFile.MimeType,
			"size":        mediaFile.FileSize,
		})

	// Return signed URLs if signer is available. Bound to the uploader's own
	// session (ADR-058 decision 6) -- userID is already known non-empty,
	// checked at the top of this handler.
	var url, thumbURL string
	if h.signer != nil {
		viewer := ViewerSession(userID)
		url = h.signer.SignFile(mediaFile, viewer, SignedURLTTL)
		if _, ok := mediaFile.ThumbnailPaths["300"]; ok {
			thumbURL = h.signer.SignThumb(mediaFile.ID, "300", viewer, SignedURLTTL)
		}
	} else {
		url = UnsignedPath(mediaFile)
		if _, ok := mediaFile.ThumbnailPaths["300"]; ok {
			thumbURL = "/media/" + mediaFile.ID + "/thumb/300"
		}
	}

	return c.JSON(http.StatusCreated, UploadResponse{
		ID:           mediaFile.ID,
		URL:          url,
		ThumbnailURL: thumbURL,
		MimeType:     mediaFile.MimeType,
		FileSize:     mediaFile.FileSize,
		// ADR-058 decision 5: populated only when the service safely merged
		// this upload into an existing file; see UploadResponse's comment.
		Deduplicated: mediaFile.MatchedExisting,
		UsedBy:       mediaFile.UsedBy,
	})
}

// Serve serves a media file (GET /media/:id).
// Enforces HMAC-signed URL verification for campaign media and access
// control for private campaigns. Files without a campaign are served
// without signing: an avatar still requires an authenticated viewer
// (checkMediaAccess denies an anonymous request); a backdrop is fully
// public.
func (h *Handler) Serve(c *echo.Context) error {
	start := time.Now()
	return h.holdRefusal(c, start, h.serve(c))
}

// ServeLoop serves a token loop (GET /media/loops/:id). It is Serve for the one
// file kind that has its own route: the same signature, access layers, rate
// limit and refusal timing, and a 404 for anything that is not a loop.
func (h *Handler) ServeLoop(c *echo.Context) error {
	start := time.Now()
	return h.holdRefusal(c, start, h.serveFile(c, true))
}

func (h *Handler) serve(c *echo.Context) error {
	return h.serveFile(c, false)
}

// serveFile is the body of Serve and ServeLoop. wantLoop picks the route's
// kind: /media/:id never serves a loop and /media/loops/:id serves nothing
// else, so a link for one cannot be used to fetch the other as the wrong type.
func (h *Handler) serveFile(c *echo.Context, wantLoop bool) error {
	fileID := c.Param("id")
	fileID = strings.TrimSuffix(fileID, "/")

	file, err := h.service.GetByID(c.Request().Context(), fileID)
	if err != nil {
		return err
	}

	// A page file is opened only by its page's download route, as an
	// attachment; no signature, session or role makes this route serve one.
	if file.IsPageFile() {
		return apperror.NewNotFound("media file not found")
	}
	if file.IsTokenLoop() != wantLoop {
		return apperror.NewNotFound("media file not found")
	}

	// Enforce access control.
	guarded, err := h.checkMediaAccess(c, file, false, "")
	if err != nil {
		return err
	}

	filePath := h.service.FilePath(file)
	h.setSecurityHeaders(c, file, guarded || !h.openToEveryone(c.Request().Context(), file))
	if file.IsTokenLoop() {
		// Exactly video/webm whatever the row holds, so a clip is never
		// served as anything a browser would sniff differently.
		c.Response().Header().Set("Content-Type", MimeWebMVideo)
	} else {
		c.Response().Header().Set("Content-Type", file.MimeType)
	}

	return middleware.ServeFile(c, filePath)
}

// allowedThumbSizes restricts thumbnail size parameter to known values,
// preventing the size from being used as an arbitrary map key.
var allowedThumbSizes = map[string]bool{"300": true, "800": true}

// ServeThumbnail serves a thumbnail of a media file (GET /media/:id/thumb/:size).
func (h *Handler) ServeThumbnail(c *echo.Context) error {
	start := time.Now()
	return h.holdRefusal(c, start, h.serveThumbnail(c))
}

func (h *Handler) serveThumbnail(c *echo.Context) error {
	fileID := c.Param("id")
	size := c.Param("size")

	if !allowedThumbSizes[size] {
		return apperror.NewBadRequest("invalid thumbnail size")
	}

	file, err := h.service.GetByID(c.Request().Context(), fileID)
	if err != nil {
		return err
	}

	// A loop has no thumbnails and is served only by its own route; without
	// this the thumbnail fallback would send the clip itself.
	if file.IsPageFile() || file.IsTokenLoop() {
		return apperror.NewNotFound("media file not found")
	}

	// Enforce access control (includes size in signature check).
	guarded, err := h.checkMediaAccess(c, file, true, size)
	if err != nil {
		return err
	}

	thumbPath := h.service.ThumbnailPath(file, size)
	h.setSecurityHeaders(c, file, guarded || !h.openToEveryone(c.Request().Context(), file))

	return middleware.ServeFile(c, thumbPath)
}

// currentViewerIdentity resolves the presented viewer identity for verifying
// a signed media URL (ADR-058 decision 6): the session user id, or
// ViewerAnonymous when no session cookie is present (e.g. a cross-origin
// <img> request). Verify decides whether that still satisfies a link minted
// for ViewerAPIKey.
func currentViewerIdentity(c *echo.Context) string {
	if userID := auth.GetUserID(c); userID != "" {
		return ViewerSession(userID)
	}
	return ViewerAnonymous
}

// checkMediaAccess enforces signed URL verification and private/public
// campaign access control, then the shadowed-map-picture and card-picture
// rules. A nil error means access is allowed; any other is returned to the
// client.
//
// guarded says the file is one a guard decides per viewer (a shadowed map
// picture, a card's picture). Whoever it was allowed for, such a response must
// never be kept by a shared cache, which would hand it to a later request
// without asking the guard; setSecurityHeaders takes it for that reason.
func (h *Handler) checkMediaAccess(c *echo.Context, file *MediaFile, isThumb bool, thumbSize string) (guarded bool, err error) {
	// Backstop for the serve handlers' own refusal: whatever else is true, a
	// page file is never decided by the rules below.
	if file.IsPageFile() {
		return false, apperror.NewNotFound("media file not found")
	}
	// A file whose campaign is in the site Trash, or that is itself in a
	// clean-up batch, is out of use for everyone. This runs ahead of the
	// signature check: a link signed before the delete must stop working too.
	if file.InTrash() {
		return false, apperror.NewNotFound("media file not found")
	}
	if err := h.checkBaseMediaAccess(c, file, isThumb, thumbSize); err != nil {
		return false, err
	}
	shadowed, err := h.checkMapImageGuard(c, file, isThumb, thumbSize)
	if err != nil {
		return false, err
	}
	cardPicture, err := h.checkCardPictureGuard(c, file, isThumb, thumbSize)
	if err != nil {
		return false, err
	}
	return shadowed || cardPicture, nil
}

// checkCardPictureGuard (ADR-078) refuses the original (and any thumbnail) of a card's
// picture unless the viewer is a Director or a copy of a card wearing it is
// face up to them right now. A card is referenced by a deck, not a page, so
// without this the file would reach the "no page references it" branch of
// checkEntityScopedAccess and go to any campaign member holding its id. Like
// the map guard it runs even for a validly signed URL: a signature proves the
// link is genuine, not that its holder may see a face-down card.
//
// A file that a page the viewer can see also shows stays visible: the page
// already shows it, so this guard replaces only the "no page references it"
// grant and narrows nothing a page decides. Any error refuses, with the same
// 404 as every other denial. Nothing here is cached.
//
// guarded is true for any file that is a card's picture, whoever asked.
func (h *Handler) checkCardPictureGuard(c *echo.Context, file *MediaFile, isThumb bool, thumbSize string) (guarded bool, err error) {
	if h.cardPictures == nil || file.CampaignID == nil {
		return false, nil
	}
	ctx := c.Request().Context()
	// Asked first, and alone, because this runs on every campaign image: a
	// file no card wears costs one indexed lookup and no role lookup.
	isPicture, err := h.cardPictures.IsCardPicture(ctx, *file.CampaignID, file.ID)
	if err != nil {
		slog.Error("media: card picture check failed; denying access",
			slog.String("file_id", file.ID), slog.Any("error", err))
		return false, apperror.NewNotFound("media file not found")
	}
	if !isPicture {
		return false, nil
	}
	// Directors and the owner's API-key links see every card.
	if h.viewerSeesUnderShadow(c, file, isThumb, thumbSize) {
		return true, nil
	}
	allowed, err := h.cardPictureShownTo(ctx, file, auth.GetUserID(c))
	if err != nil {
		slog.Error("media: card picture check failed; denying access",
			slog.String("file_id", file.ID), slog.Any("error", err))
		return false, apperror.NewNotFound("media file not found")
	}
	if !allowed {
		return false, apperror.NewNotFound("media file not found")
	}
	return true, nil
}

// cardPictureAllowed is the card rule for one viewer ("" is anonymous): true
// for a file that is no card's picture, and otherwise whatever
// cardPictureShownTo says. An error means "could not tell"; callers refuse.
func (h *Handler) cardPictureAllowed(ctx context.Context, file *MediaFile, userID string) (bool, error) {
	isPicture, err := h.cardPictures.IsCardPicture(ctx, *file.CampaignID, file.ID)
	if err != nil {
		return false, err
	}
	if !isPicture {
		return true, nil
	}
	return h.cardPictureShownTo(ctx, file, userID)
}

// cardPictureShownTo answers for a file already known to be a card's picture:
// true for a Director, while a copy of a card wearing it is face up to the
// viewer, or while a page they can see also shows it.
func (h *Handler) cardPictureShownTo(ctx context.Context, file *MediaFile, userID string) (bool, error) {
	campaignID := *file.CampaignID
	if userID != "" {
		if v, ok := h.cardPictureViewer(campaignID, userID); ok {
			if v.Director {
				return true, nil
			}
			seen, err := h.cardPictures.CardPictureSeenBy(ctx, campaignID, file.ID, v)
			if err != nil {
				return false, err
			}
			if seen {
				return true, nil
			}
		}
	}
	return h.pageShowsFile(ctx, file, userID)
}

// cardPictureViewer describes a signed-in user to the decks side from the same
// promotion formula ADR-058 uses. ok is false for a non-member, who is shown no
// card.
func (h *Handler) cardPictureViewer(campaignID, userID string) (CardPictureViewer, bool) {
	if h.memberChecker == nil || !h.memberChecker.IsCampaignMember(campaignID, userID) {
		return CardPictureViewer{}, false
	}
	vis := promotedVisibilityRole(h.memberChecker, campaignID, userID)
	return CardPictureViewer{
		UserID:         userID,
		MemberRole:     h.memberChecker.MemberRole(campaignID, userID),
		VisibilityRole: vis,
		Director:       vis >= int(campaigns.RoleOwner),
	}, true
}

// pageShowsFile is true when a page that references the file is visible to the
// viewer, by the same reference lookup and visibility filter ADR-058 decision 1
// uses, but computed fresh and never from the cache. A signed-in viewer must be
// a current member; an anonymous one counts only in a public campaign.
func (h *Handler) pageShowsFile(ctx context.Context, file *MediaFile, userID string) (bool, error) {
	campaignID := *file.CampaignID
	if userID != "" {
		if h.memberChecker == nil || !h.memberChecker.IsCampaignMember(campaignID, userID) {
			return false, nil
		}
	} else if file.CampaignIsPublic == nil || !*file.CampaignIsPublic {
		return false, nil
	}
	refs, err := h.service.FindReferences(ctx, campaignID, file.ID)
	if err != nil {
		return false, fmt.Errorf("finding media references: %w", err)
	}
	return h.anyRefViewable(ctx, campaignID, file.ID, userID, refs)
}

// anyRefViewable reports whether at least one referencing page shows the file
// to the viewer. An unwired filter is an error, so the caller refuses.
func (h *Handler) anyRefViewable(ctx context.Context, campaignID, mediaID, userID string, refs []MediaRef) (bool, error) {
	if len(refs) == 0 {
		return false, nil
	}
	if h.entityVisibility == nil {
		return false, fmt.Errorf("media: entity visibility filter not configured")
	}
	ids := make([]string, 0, len(refs))
	seen := make(map[string]bool, len(refs))
	for _, ref := range refs {
		if !seen[ref.EntityID] {
			seen[ref.EntityID] = true
			ids = append(ids, ref.EntityID)
		}
	}
	viewable, err := pagesShowing(ctx, h.entityVisibility, h.pagePictures, campaignID, mediaID, ids, h.viewerVisibilityRole(campaignID, userID), userID)
	if err != nil {
		return false, fmt.Errorf("filtering viewable entities: %w", err)
	}
	for _, ok := range viewable {
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// checkMapImageGuard refuses the original (and any thumbnail) of a map picture
// that has a shadowed area unless the viewer is owner/DM-equivalent. It runs
// even for a validly signed URL: a signature proves the link is genuine, not
// that its holder may see under the shadows. Any error refuses, with the same
// 404 as every other denial so the response does not reveal the file exists.
//
// guarded is true for any map picture that has a shadow, whoever asked.
func (h *Handler) checkMapImageGuard(c *echo.Context, file *MediaFile, isThumb bool, thumbSize string) (guarded bool, err error) {
	if h.mapImages == nil || file.CampaignID == nil {
		return false, nil
	}
	hidden, err := h.mapImages.IsShadowedMapImage(c.Request().Context(), *file.CampaignID, file.ID)
	if err != nil {
		slog.Error("media: map picture shadow check failed; denying access",
			slog.String("file_id", file.ID), slog.Any("error", err))
		return false, apperror.NewNotFound("media file not found")
	}
	if hidden && !h.viewerSeesUnderShadow(c, file, isThumb, thumbSize) {
		return false, apperror.NewNotFound("media file not found")
	}
	// The picture of a map the viewer was not given is refused like a missing
	// file, however its id or a link was obtained. The owner's sync module
	// (a cookieless link minted for an API key) sees every map.
	if !h.viewerSeesUnderShadow(c, file, isThumb, thumbSize) {
		userID := auth.GetUserID(c)
		role := 0
		if userID != "" {
			role = promotedVisibilityRole(h.memberChecker, *file.CampaignID, userID)
		}
		notGiven, err := h.mapImages.HiddenMapPicture(c.Request().Context(), *file.CampaignID, file.ID, role, userID)
		if err != nil {
			slog.Error("media: map picture given check failed; denying access",
				slog.String("file_id", file.ID), slog.Any("error", err))
			return false, apperror.NewNotFound("media file not found")
		}
		if notGiven {
			return false, apperror.NewNotFound("media file not found")
		}
	}
	return hidden, nil
}

// viewerSeesUnderShadow is true for a signed-in user whose promoted role is
// owner (co-DM grants count), or for a cookieless request carrying a link
// minted for an API key (the owner's sync module, which cannot send cookies).
// The sync media API mints such links for map pictures only to owner callers,
// whether or not the picture has a shadow yet, so no link below owner predates
// a shadow and stays valid for the signed-URL lifetime. Everything else,
// including an anonymous-bound link, is refused.
func (h *Handler) viewerSeesUnderShadow(c *echo.Context, file *MediaFile, isThumb bool, thumbSize string) bool {
	if userID := auth.GetUserID(c); userID != "" {
		return promotedVisibilityRole(h.memberChecker, *file.CampaignID, userID) >= int(campaigns.RoleOwner)
	}
	expires, sig := c.QueryParam("expires"), c.QueryParam("sig")
	if h.signer == nil || expires == "" || sig == "" {
		return false
	}
	if isThumb {
		return h.signer.VerifyThumbAPIKeyLink(file.ID, thumbSize, expires, sig)
	}
	return h.signer.VerifyAPIKeyLink(file.ID, expires, sig)
}

// avatarLinkAllowed is true for a cookieless request for an avatar thumbnail
// whose link was signed for a campaign (SignAvatarThumb) that the avatar's
// uploader is a member of. The signature proves the sync API minted it for
// that campaign; the membership check keeps a link from outliving the
// member's place in it. Every other case, including every non-avatar file,
// is refused by the caller.
func (h *Handler) avatarLinkAllowed(c *echo.Context, file *MediaFile, isThumb bool, thumbSize string) bool {
	if !isThumb || h.signer == nil || h.memberChecker == nil || file.UploadedBy == "" {
		return false
	}
	campaignID := c.QueryParam(AvatarCampaignParam)
	if !h.signer.VerifyAvatarThumbLink(file.ID, thumbSize, campaignID, c.QueryParam("expires"), c.QueryParam("sig")) {
		return false
	}
	return h.memberChecker.IsCampaignMember(campaignID, file.UploadedBy)
}

// checkBaseMediaAccess is signed URL verification and private/public campaign
// access control; checkMediaAccess adds the map picture rule on top.
func (h *Handler) checkBaseMediaAccess(c *echo.Context, file *MediaFile, isThumb bool, thumbSize string) error {
	// A nil campaign_id only skips the checks below for a usage type that
	// was uploaded without a campaign on purpose: an avatar (gated on
	// sign-in, not campaign membership) or a backdrop (fully public, no
	// owner to protect). Campaign-scoped usage types (attachment,
	// entity_image) can end up with a nil campaign_id later — the FK is
	// ON DELETE SET NULL, and campaign-delete's media cleanup is
	// best-effort — and must not fall through to either of those just
	// because the column went NULL. Deny exactly like an unknown id, so an
	// orphaned row isn't distinguishable from one that was never there.
	if file.CampaignID == nil {
		switch file.UsageType {
		case UsageAvatar:
			// A profile picture is visible to any signed-in user, but not
			// to an anonymous visitor, except through a thumbnail link the
			// sync API minted for a campaign its owner belongs to (the
			// Foundry module cannot send a session cookie).
			if auth.GetUserID(c) == "" && !h.avatarLinkAllowed(c, file, isThumb, thumbSize) {
				return apperror.NewNotFound("media file not found")
			}
			return nil
		case UsageBackdrop:
			return nil
		default:
			return apperror.NewNotFound("media file not found")
		}
	}

	fileID := file.ID
	expiresStr := c.QueryParam("expires")
	sig := c.QueryParam("sig")
	presentedViewer := currentViewerIdentity(c)

	// signatureValid is hoisted to function scope so the defense-in-depth
	// block below can gate on it. A valid signed URL (HMAC-SHA256 over
	// fileID:viewer:expires, time-bounded by `expires`, scoped to the
	// minted viewer per ADR-058 decision 6) is itself proof of
	// authorization, so a request presenting one must not also be forced
	// through the cookie+membership check — that would break cross-origin
	// <img> requests (e.g. from Foundry) that can't carry session cookies.
	signatureValid := false

	// Check signed URL if signer is configured.
	if h.signer != nil {
		if expiresStr != "" && sig != "" {
			if isThumb {
				signatureValid = h.signer.VerifyThumb(fileID, thumbSize, presentedViewer, expiresStr, sig)
			} else {
				signatureValid = h.signer.Verify(fileID, presentedViewer, expiresStr, sig)
			}
		}

		if !signatureValid {
			// No valid signature. Fall back: allow if the user is an
			// authenticated member of the file's campaign.
			if !h.allowUnsignedAccess(c, file) {
				// An anonymous, unsigned request against a real private file
				// must get the same NotFound an unknown id gets (not
				// Forbidden), or the status code becomes an id-existence
				// oracle (see existence_oracle_reachability_test.go); Serve's
				// holdRefusal evens out the time. An authenticated
				// non-member still gets Forbidden: that caller already
				// proved an identity.
				if file.CampaignIsPublic != nil && !*file.CampaignIsPublic && auth.GetUserID(c) == "" {
					return apperror.NewNotFound("media file not found")
				}
				return apperror.NewForbidden("signed URL required")
			}
		}
	}

	// A signature bound to a signed-in session proves the link was minted for
	// that person, not that the page showing the picture is still visible to
	// them; below Director the page rule runs as it does for an unsigned
	// request. A cookieless link (the sync API's) cannot name its holder, so
	// those are filtered where they are minted.
	if signatureValid && presentedViewer != ViewerAnonymous {
		if err := h.checkSessionSignedAccess(c, file); err != nil {
			return err
		}
	}

	// Defense-in-depth: for private campaigns, also require authenticated
	// campaign membership if no signed URL was validated above. A valid
	// signature (HMAC-SHA256 over a server-side secret) is itself proof of
	// authorization, so skipping this check when signatureValid lets
	// cross-origin <img> tags (e.g. Foundry) resolve without a cookie.
	if !signatureValid {
		userID := auth.GetUserID(c)

		// A note picture is decided by its notes alone, ahead of the admin
		// bypass: notes are private even from the people who run the site,
		// and a refusal is the same 404 as any other.
		if file.IsNotePicture() {
			allowed, err := h.checkNoteImageAccess(c.Request().Context(), file, userID)
			if err != nil {
				slog.Error("media: note picture access check failed; denying access",
					slog.String("file_id", file.ID),
					slog.String("campaign_id", *file.CampaignID),
					slog.Any("error", err),
				)
				return apperror.NewNotFound("media file not found")
			}
			if !allowed {
				return apperror.NewNotFound("media file not found")
			}
			return nil
		}

		// Site admins bypass every check below. ADR-058 narrows what a
		// campaign member (or anonymous visitor) may reach, not an admin.
		if session := auth.GetSession(c); session != nil && session.IsAdmin {
			return nil
		}

		switch {
		case file.CampaignIsPublic != nil && !*file.CampaignIsPublic:
			// ADR-058 decisions 1-3: a private campaign requires at least
			// one referencing entity to be visible to this viewer (falling
			// back to plain membership when the file has no reference).
			// Anonymous callers are rejected outright — campaign privacy
			// trumps any individual entity's visibility setting.
			if userID == "" {
				return apperror.NewNotFound("media file not found")
			}
			allowed, err := h.checkEntityScopedAccess(c.Request().Context(), file, userID)
			if err != nil {
				// Fail closed: log the real reason, return the same generic
				// 404 as every other denial so a probing client can't tell
				// "hidden" from "broken".
				slog.Error("media: entity-scoped access check failed; denying access",
					slog.String("file_id", file.ID),
					slog.String("campaign_id", *file.CampaignID),
					slog.Any("error", err),
				)
				return apperror.NewNotFound("media file not found")
			}
			if !allowed {
				return apperror.NewNotFound("media file not found")
			}

		case file.CampaignIsPublic != nil && *file.CampaignIsPublic:
			// ADR-058 decision 7: a public campaign no longer grants an
			// unsigned request to any of its files by default — it reuses
			// decision 1's checkEntityScopedAccess instead. userID may be ""
			// here (unlike the private branch); viewerVisibilityRole
			// resolves an anonymous caller to RoleNone.
			allowed, err := h.checkEntityScopedAccess(c.Request().Context(), file, userID)
			if err != nil {
				slog.Error("media: entity-scoped access check failed (public campaign); denying access",
					slog.String("file_id", file.ID),
					slog.String("campaign_id", *file.CampaignID),
					slog.Any("error", err),
				)
				return apperror.NewNotFound("media file not found")
			}
			if !allowed {
				return apperror.NewNotFound("media file not found")
			}
		}
	}

	return nil
}

// checkNoteImageAccess is the rule for a picture that lives in notes: only a
// current campaign member who can read at least one note the uploader bound
// the picture to by saving it there, or the uploader (so it shows before the
// note is first saved). An id pasted into anyone else's note binds nothing.
// The uploader must still be a member. It never consults the pages that
// reference the file and never falls back to plain membership, so a picture used only in someone's private note is
// closed to the rest of the table. Fails closed: an unwired rule admits only
// the uploader.
func (h *Handler) checkNoteImageAccess(ctx context.Context, file *MediaFile, userID string) (bool, error) {
	if userID == "" || file.CampaignID == nil || h.memberChecker == nil {
		return false, nil
	}
	campaignID := *file.CampaignID
	if !h.memberChecker.IsCampaignMember(campaignID, userID) {
		return false, nil
	}
	if file.UploadedBy == userID {
		return true, nil
	}
	if h.noteMedia == nil {
		return false, nil
	}
	// The uploader must still be a member: a picture whose uploader has left
	// stops loading for everyone else, since the note rule is anchored on them.
	if !h.memberChecker.IsCampaignMember(campaignID, file.UploadedBy) {
		return false, nil
	}
	return h.noteMedia.CanReadNoteMedia(ctx, campaignID, file.ID, h.viewerVisibilityRole(campaignID, userID), userID)
}

// mediaAccessCacheTTL bounds how long an ADR-058 entity-scoped access
// decision is trusted before recompute. Kept short so a viewer loses access
// to a newly-hidden page's image within about a minute, matching the TTL
// entities.Handler uses for its own hover-card cache.
const mediaAccessCacheTTL = 60 * time.Second

// mediaAccessCacheAllow/Deny are the cached payloads for the ADR-058
// entity-scoped decision. Plain strings so an unrecognized value is
// trivially detected and treated as a miss rather than misread.
const (
	mediaAccessCacheAllow = "1"
	mediaAccessCacheDeny  = "0"
)

// mediaAccessCacheKey scopes the cache per (file, viewer), as ADR-058
// requires. Only written for the has-references branch of
// checkEntityScopedAccess; the no-references branch is deliberately
// uncached.
func mediaAccessCacheKey(fileID, userID string) string {
	return "media:access:" + fileID + ":" + userID
}

// checkEntityScopedAccess applies ADR-058 decisions 1-3, and (per decision 7)
// the has-references half of the public-campaign rule. The private-campaign
// caller always passes a real authenticated userID; the public-campaign
// caller (decision 7) may pass "" for anonymous, which viewerVisibilityRole
// resolves to RoleNone via the same MemberChecker calls.
//
// Fails closed throughout: an error from the reference lookup or the
// visibility filter denies access rather than being treated as "visible".
func (h *Handler) checkEntityScopedAccess(ctx context.Context, file *MediaFile, userID string) (bool, error) {
	campaignID := *file.CampaignID

	// Cache hit skips both the reference lookup and the visibility filter
	// call. A miss (including a connection error or unrecognized payload)
	// falls through to a fresh computation — the cache can only make this
	// slower, never laxer.
	cacheKey := mediaAccessCacheKey(file.ID, userID)
	if h.cache != nil {
		switch cached, cerr := h.cache.Get(ctx, cacheKey).Result(); {
		case cerr == nil && cached == mediaAccessCacheAllow:
			return true, nil
		case cerr == nil && cached == mediaAccessCacheDeny:
			return false, nil
		}
	}

	refs, err := h.service.FindReferences(ctx, campaignID, file.ID)
	if err != nil {
		return false, fmt.Errorf("finding media references for access check: %w", err)
	}

	if len(refs) == 0 {
		// Decision 3: no entity references this file — campaign membership
		// decides. Deliberately not cached: caching would add a staleness
		// window a revoked member could ride out.
		//
		// An absent checker refuses rather than admits (fail closed), same
		// as the upload gate above.
		if h.memberChecker == nil {
			return false, fmt.Errorf("media: member checker not configured")
		}
		return h.memberChecker.IsCampaignMember(campaignID, userID), nil
	}

	// Decision 1: at least one referencing entity must be visible to this
	// viewer, and show them the picture.
	if h.entityVisibility == nil {
		// Misconfiguration, not a policy outcome — the caller logs this
		// loudly and returns the same generic 404 as a real denial.
		return false, fmt.Errorf("media: entity visibility filter not configured")
	}

	entityIDs := make([]string, 0, len(refs))
	seen := make(map[string]bool, len(refs))
	for _, ref := range refs {
		if seen[ref.EntityID] {
			continue
		}
		seen[ref.EntityID] = true
		entityIDs = append(entityIDs, ref.EntityID)
	}

	role := h.viewerVisibilityRole(campaignID, userID)

	viewable, err := pagesShowing(ctx, h.entityVisibility, h.pagePictures, campaignID, file.ID, entityIDs, role, userID)
	if err != nil {
		return false, fmt.Errorf("filtering viewable entities for access check: %w", err)
	}

	allowed := false
	for _, ok := range viewable {
		if ok {
			allowed = true
			break
		}
	}

	if h.cache != nil {
		val := mediaAccessCacheDeny
		if allowed {
			val = mediaAccessCacheAllow
		}
		if err := h.cache.Set(ctx, cacheKey, val, mediaAccessCacheTTL).Err(); err != nil {
			// Cache write failure never affects the decision just made —
			// only the NEXT request's cost. Log and move on.
			slog.Warn("media: failed to cache entity-scoped access decision",
				slog.String("file_id", file.ID), slog.Any("error", err))
		}
	}

	return allowed, nil
}

// viewerVisibilityRole computes the same promotion
// campaigns.CampaignContext.VisibilityRole() applies (DM-granted →
// RoleOwner, else raw member role) via MemberChecker, since the unscoped
// /media/:id route has no real *campaigns.CampaignContext to call it on.
// Delegates to promotedVisibilityRole so mediaService.canMergeWithExisting
// (decision 5) shares the same formula.
func (h *Handler) viewerVisibilityRole(campaignID, userID string) int {
	return promotedVisibilityRole(h.memberChecker, campaignID, userID)
}

// promotedVisibilityRole is the shared ADR-058 promotion formula: DM-granted
// -> RoleOwner, else the raw member role. A nil checker or DM-grant error
// resolves to the un-promoted role, never a guessed promotion — fail closed,
// never more visible than the raw role. Package-level so mediaService.
// canMergeWithExisting shares the identical formula.
func promotedVisibilityRole(checker MemberChecker, campaignID, userID string) int {
	if checker == nil {
		return int(campaigns.RoleNone)
	}
	if checker.IsUserDmGranted(campaignID, userID) {
		return int(campaigns.RoleOwner)
	}
	return checker.MemberRole(campaignID, userID)
}

// allowUnsignedAccess is the coarse fallback gate when no valid signed URL is
// present: it only decides whether checkMediaAccess proceeds to its
// fine-grained defense-in-depth switch (ADR-058 decisions 1-3, 7), which can
// still deny regardless. Allows authenticated campaign members through so
// pre-signing URLs keep working.
func (h *Handler) allowUnsignedAccess(c *echo.Context, file *MediaFile) bool {
	// Public campaigns: let the request through to the decision-7 check
	// rather than answering "signed URL required" outright; that check has
	// the final word, not this function.
	if file.CampaignIsPublic != nil && *file.CampaignIsPublic {
		return true
	}

	// Authenticated user who is a campaign member.
	userID := auth.GetUserID(c)
	if userID != "" && file.CampaignID != nil {
		if h.memberChecker != nil && h.memberChecker.IsCampaignMember(*file.CampaignID, userID) {
			return true
		}
		// Site admins always have access.
		if session := auth.GetSession(c); session != nil && session.IsAdmin {
			return true
		}
	}

	return false
}

// openToEveryone reports whether any visitor to a public campaign may see the
// file, which is what allows a shared cache to keep it: a campaign backdrop, a
// map picture no one is left out of, or a picture on a page anyone can open.
// Anything it cannot show is open, a failed lookup included, is not. Files
// outside a public campaign get their headers from other rules.
func (h *Handler) openToEveryone(ctx context.Context, file *MediaFile) bool {
	if file.CampaignID == nil || file.CampaignIsPublic == nil || !*file.CampaignIsPublic {
		return true
	}
	campaignID := *file.CampaignID
	if h.mapImages != nil {
		hidden, err := h.mapImages.HiddenMapPicture(ctx, campaignID, file.ID, int(campaigns.RoleNone), "")
		if err != nil || hidden {
			return false
		}
		isMap, err := h.mapImages.IsMapPicture(ctx, campaignID, file.ID)
		if err != nil {
			return false
		}
		if isMap {
			return true
		}
	}
	if file.UsageType == UsageBackdrop {
		return true
	}
	// The page rule as an anonymous visitor meets it; a file on no page
	// answers false there.
	open, err := h.checkEntityScopedAccess(ctx, file, "")
	return err == nil && open
}

// setSecurityHeaders applies defense-in-depth headers to media responses.
// restricted says not every visitor may see this file, so no shared cache may
// keep it.
func (h *Handler) setSecurityHeaders(c *echo.Context, file *MediaFile, restricted bool) {
	resp := c.Response()

	// Force browser to respect declared Content-Type (prevents MIME sniffing).
	resp.Header().Set("X-Content-Type-Options", "nosniff")

	// Safe filename for Content-Disposition. Serve images inline with a
	// sanitized filename to prevent header injection. A loop's name always
	// ends in .webm, whatever it was uploaded as.
	name := sanitizeFilename(file.OriginalName)
	if file.IsTokenLoop() {
		name = loopFilename(file.OriginalName)
	}
	resp.Header().Set("Content-Disposition", fmt.Sprintf(`inline; filename="%s"`, name))

	// Prevent media URLs from being embedded as iframes.
	resp.Header().Set("X-Frame-Options", "DENY")

	// Restrictive CSP on media responses: no scripts, no styles. A loop is the
	// one response that is a video, so it may load media from itself.
	if file.IsTokenLoop() {
		resp.Header().Set("Content-Security-Policy", "default-src 'none'; media-src 'self'")
	} else {
		resp.Header().Set("Content-Security-Policy",
			"default-src 'none'; img-src 'self'; style-src 'none'; script-src 'none'")
	}

	// Prevent referrer leakage of signed URLs or UUIDs.
	resp.Header().Set("Referrer-Policy", "no-referrer")

	// Cache control based on campaign privacy.
	switch {
	case restricted:
		// Who may open this file is decided on each request, in a public
		// campaign too. A shared cache that kept one answer would serve it to
		// the next request without the guard ever running.
		resp.Header().Set("Cache-Control", "private, no-store, max-age=0")
	case file.IsNotePicture():
		// Readers change as the note's sharing does, and a public campaign's
		// notes are no more public than a private one's: never cacheable.
		resp.Header().Set("Cache-Control", "private, no-store, max-age=0")
	case file.CampaignIsPublic != nil && !*file.CampaignIsPublic:
		// Private campaign media must not be cached by shared proxies.
		resp.Header().Set("Cache-Control", "private, no-store, max-age=0")
	case file.CampaignID == nil && file.UsageType == UsageAvatar:
		// An avatar is gated on sign-in, not campaign membership --
		// checkMediaAccess denies an anonymous request for it. The signed
		// URL also changes on every render, so there's nothing stable to
		// cache; no-store also keeps a shared/proxy cache (nginx, a CDN, a
		// corporate proxy) from serving this response back to a later
		// request after the viewer signs out.
		resp.Header().Set("Cache-Control", "private, no-store, max-age=0")
	default:
		// Public/orphan media: cache aggressively (UUID filenames are immutable).
		resp.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
}

// loopFilename is the Content-Disposition name of a token loop: the sanitized
// stem of the uploaded name with a .webm extension, so no uploaded extension
// can suggest another type.
func loopFilename(original string) string {
	stem := strings.TrimSuffix(original, filepath.Ext(original))
	safe := sanitizeFilename(stem)
	if safe == "" || safe == "file" {
		safe = "token"
	}
	return safe + ".webm"
}

// sanitizeFilename strips characters that could be used for header injection,
// allowing only safe characters for Content-Disposition filenames.
func sanitizeFilename(name string) string {
	safe := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) ||
			r == '-' || r == '_' || r == '.' || r == ' ' {
			return r
		}
		return '_'
	}, name)
	if safe == "" {
		safe = "file"
	}
	return safe
}

// Info returns metadata about a media file (GET /media/:fileID/info).
// Requires authentication. Only the uploader or a site admin can view info.
func (h *Handler) Info(c *echo.Context) error {
	userID := auth.GetUserID(c)
	if userID == "" {
		return apperror.NewUnauthorized("authentication required")
	}

	fileID := c.Param("fileID")
	file, err := h.service.GetByID(c.Request().Context(), fileID)
	if err != nil {
		return err
	}

	// Ownership check: only uploader or admin can see file info. A page file
	// has its page's rule and nothing here, so it answers like a missing file.
	session := auth.GetSession(c)
	if file.IsPageFile() || file.InTrash() || (file.UploadedBy != userID && (session == nil || !session.IsAdmin)) {
		return apperror.NewNotFound("media file not found")
	}

	info := map[string]any{
		"id":            file.ID,
		"original_name": file.OriginalName,
		"mime_type":     file.MimeType,
		"file_size":     file.FileSize,
		"usage_type":    file.UsageType,
		"created_at":    file.CreatedAt.Format(time.RFC3339),
		"thumbnails":    file.ThumbnailPaths,
	}
	// A note picture's name and stored paths belong to the person who pasted it;
	// an admin reading someone's picture gets no more than the admin storage
	// page shows.
	if file.IsNotePicture() && file.UploadedBy != userID {
		delete(info, "original_name")
		delete(info, "thumbnails")
	}
	return c.JSON(http.StatusOK, info)
}

// Delete removes a media file (DELETE /media/:fileID). Only the uploader or a
// site admin can delete, and the uploader of a campaign file only while still
// a member: the campaign uses it. A campaign file goes to the campaign Trash;
// what the Trash never holds (a note picture, a moving token) and a file with
// no campaign are deleted outright.
func (h *Handler) Delete(c *echo.Context) error {
	userID := auth.GetUserID(c)
	if userID == "" {
		return apperror.NewUnauthorized("authentication required")
	}

	fileID := c.Param("fileID")
	file, err := h.service.GetByID(c.Request().Context(), fileID)
	if err != nil {
		return err
	}

	// Ownership check. A page file is removed from its page by someone who can
	// still edit that page, never by its uploader alone.
	session := auth.GetSession(c)
	isAdmin := session != nil && session.IsAdmin
	if file.IsPageFile() || file.InTrash() || (file.UploadedBy != userID && !isAdmin) {
		return apperror.NewNotFound("media file not found")
	}

	var campaignID string
	if file.CampaignID != nil {
		campaignID = *file.CampaignID
		if !isAdmin && (h.memberChecker == nil || !h.memberChecker.IsCampaignMember(campaignID, userID)) {
			return apperror.NewNotFound("media file not found")
		}
	}

	toTrash := campaignID != "" && !file.IsNotePicture() && !file.IsTokenLoop()
	if toTrash {
		err = h.service.DeleteCampaignMedia(c.Request().Context(), campaignID, fileID)
	} else {
		err = h.service.Delete(c.Request().Context(), fileID)
	}
	if err != nil {
		return err
	}
	h.logSecurityEvent(c.Request().Context(), "media.deleted",
		userID, "", c.RealIP(), c.Request().UserAgent(),
		map[string]any{
			"file_id":     fileID,
			"campaign_id": campaignID,
			"to_trash":    toTrash,
		})

	return c.JSON(http.StatusOK, map[string]string{"status": "deleted"})
}

// --- Campaign-scoped media browser ---

// CampaignMediaPageData holds all data for rendering the campaign media browser.
type CampaignMediaPageData struct {
	Files     []MediaFile
	Stats     *CampaignMediaStats
	Total     int
	Page      int
	PerPage   int
	CSRFToken string
}

// CampaignMediaList returns paginated campaign media as JSON. Drives the
// media-picker widget ("Choose from campaign" next to file inputs), distinct
// from CampaignMedia which renders the admin browser HTML page. Scribe+ at
// the route level; folds in signed URLs so the widget need not know the
// signing scheme.
//
// GET /campaigns/:id/media/list?page=N&perPage=M
func (h *Handler) CampaignMediaList(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	ctx := c.Request().Context()

	page, _ := strconv.Atoi(c.QueryParam("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(c.QueryParam("perPage"))
	if perPage <= 0 || perPage > 100 {
		perPage = 24
	}

	hidden, err := h.hiddenCardPictures(ctx, cc)
	if err != nil {
		return err
	}
	// Below Director only pictures the viewer may open are listed, by the
	// same rule the media server applies to a fetch; a Director gets the
	// plain list.
	var files []MediaFile
	var total int
	if cc.CanAuthorDmOnly() {
		files, total, err = h.service.ListCampaignMedia(ctx, cc.Campaign.ID, page, perPage)
	} else {
		files, total, err = h.ListViewableMedia(ctx, cc.Campaign.ID, auth.GetUserID(c), hidden, page, perPage)
	}
	if err != nil {
		return err
	}

	// Bind every URL to the caller's own session (ADR-058 decision 6).
	// userID is expected non-empty (route requires auth); a fallback to
	// ViewerAnonymous only narrows who can use the resulting link.
	viewer := ViewerAnonymous
	if userID := auth.GetUserID(c); userID != "" {
		viewer = ViewerSession(userID)
	}

	type mediaListItem struct {
		ID           string    `json:"id"`
		OriginalName string    `json:"original_name"`
		MimeType     string    `json:"mime_type"`
		FileSize     int64     `json:"file_size"`
		URL          string    `json:"url"`
		ThumbnailURL string    `json:"thumbnail_url,omitempty"`
		CreatedAt    time.Time `json:"created_at"`
	}

	out := make([]mediaListItem, 0, len(files))
	for i := range files {
		f := &files[i]
		item := mediaListItem{
			ID:           f.ID,
			OriginalName: f.OriginalName,
			MimeType:     f.MimeType,
			FileSize:     f.FileSize,
			CreatedAt:    f.CreatedAt,
		}
		// Same signed-URL logic the upload handler uses — keep the
		// picker's URLs viewer-bound and short-lived (SignedURLTTL),
		// fall back to unsigned when no signer is configured (dev / tests).
		if h.signer != nil {
			item.URL = h.signer.SignFile(f, viewer, SignedURLTTL)
			if thumb := pickThumbnail(f); thumb != "" {
				item.ThumbnailURL = h.signer.SignThumb(f.ID, thumb, viewer, SignedURLTTL)
			}
		} else {
			item.URL = "/media/" + f.ID
			if thumb := pickThumbnail(f); thumb != "" {
				item.ThumbnailURL = "/media/" + f.ID + "/thumb/" + thumb
			}
		}
		out = append(out, item)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"items":    out,
		"total":    total,
		"page":     page,
		"per_page": perPage,
	})
}

// hiddenCardPictures lists the files a picker must leave out for this viewer:
// every card's picture, for anyone below Director. Unlike the fetch rule it
// makes no exception for a picture a visible page also shows: that exception
// costs a full reference scan per picture, and a listing is not how a page
// shows a picture. The files go to the repository as one NOT IN, so page
// counts stay right. An error refuses the whole list rather than risk naming a
// face-down card's art. Not cached.
func (h *Handler) hiddenCardPictures(ctx context.Context, cc *campaigns.CampaignContext) ([]string, error) {
	if h.cardPictures == nil || cc.CanAuthorDmOnly() {
		return nil, nil
	}
	ids, err := h.cardPictures.CardPictureIDs(ctx, cc.Campaign.ID)
	if err != nil {
		slog.Error("media: card picture list failed; refusing the media list",
			slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return nil, apperror.NewInternal(fmt.Errorf("listing media"))
	}
	return ids, nil
}

// pickThumbnail picks the smallest available thumbnail size key for a
// file. Picker UIs prefer small thumbs to keep the slideout snappy.
func pickThumbnail(f *MediaFile) string {
	if !f.IsImage() || len(f.ThumbnailPaths) == 0 {
		return ""
	}
	// Prefer 300px if present; fall back to anything else.
	if _, ok := f.ThumbnailPaths["300"]; ok {
		return "300"
	}
	for size := range f.ThumbnailPaths {
		return size
	}
	return ""
}

// CampaignMedia renders the campaign media browser page (GET /campaigns/:id/media).
func (h *Handler) CampaignMedia(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewNotFound("campaign not found")
	}

	ctx := c.Request().Context()

	page, _ := strconv.Atoi(c.QueryParam("page"))
	if page < 1 {
		page = 1
	}
	perPage := 24

	files, total, err := h.service.ListCampaignMedia(ctx, cc.Campaign.ID, page, perPage)
	if err != nil {
		return err
	}

	stats, err := h.service.GetCampaignStats(ctx, cc.Campaign.ID)
	if err != nil {
		return err
	}

	data := CampaignMediaPageData{
		Files:     files,
		Stats:     stats,
		Total:     total,
		Page:      page,
		PerPage:   perPage,
		CSRFToken: middleware.GetCSRFToken(c),
	}

	if middleware.IsHTMX(c) {
		return middleware.Render(c, http.StatusOK, CampaignMediaFragment(cc, data))
	}
	return middleware.Render(c, http.StatusOK, CampaignMediaPage(cc, data))
}

// CampaignDeleteMedia moves a campaign picture to the campaign Trash
// (DELETE /campaigns/:id/media/:mid).
func (h *Handler) CampaignDeleteMedia(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewNotFound("campaign not found")
	}

	mediaID := c.Param("mid")
	if err := h.service.DeleteCampaignMedia(c.Request().Context(), cc.Campaign.ID, mediaID); err != nil {
		return err
	}

	h.logSecurityEvent(c.Request().Context(), "media.deleted",
		auth.GetUserID(c), "", c.RealIP(), c.Request().UserAgent(),
		map[string]any{
			"file_id":     mediaID,
			"campaign_id": cc.Campaign.ID,
			"to_trash":    true,
		})

	// Back to the media page, which offers Undo for the trashed picture.
	c.Response().Header().Set("HX-Redirect", fmt.Sprintf("/campaigns/%s/media?trashed=%s&kind=picture", cc.Campaign.ID, url.QueryEscape(mediaID)))
	return c.JSON(http.StatusOK, map[string]string{"status": "trashed"})
}

// CampaignMediaRefs returns an HTMX fragment showing which entities reference
// a media file (GET /campaigns/:id/media/:mid/refs).
//
// ADR-058 decision 4: the list names pages, so the gate is keyed on the
// promoted role (VisibilityRole() >= RoleScribe) rather than raw MemberRole,
// so a co-DM sees what the DM sees. The result is then filtered to entities
// this viewer may see via the same FilterViewableEntityIDs seam checkMediaAccess
// uses, since being a Scribe doesn't mean seeing every entity.
func (h *Handler) CampaignMediaRefs(c *echo.Context) error {
	cc := campaigns.GetCampaignContext(c)
	if cc == nil {
		return apperror.NewNotFound("campaign not found")
	}

	if cc.VisibilityRole() < int(campaigns.RoleScribe) {
		return apperror.NewForbidden("insufficient permissions")
	}

	ctx := c.Request().Context()
	mediaID := c.Param("mid")
	if _, err := uuid.Parse(mediaID); err != nil {
		// FindReferences' LIKE arm assumes mediaID is a server-generated
		// UUID with no wildcard characters; mediaID here is the raw URL
		// segment, never validated against a real media record. A
		// non-UUID value (e.g. "%" or "_") would otherwise widen the
		// LIKE match to any path-form reference in the campaign instead
		// of erroring, so reject it the same as a real not-found id.
		return apperror.NewNotFound("media file not found")
	}
	refs, err := h.service.FindReferences(ctx, cc.Campaign.ID, mediaID)
	if err != nil {
		return err
	}

	refs = h.filterViewableRefs(ctx, cc, mediaID, auth.GetUserID(c), refs)

	// Cards are named to Directors only: a player or Scribe learning which
	// card wears a picture would learn what a face-down card is.
	var cards []CardPictureUse
	if h.cardPictures != nil && cc.CanAuthorDmOnly() {
		v := CardPictureViewer{UserID: auth.GetUserID(c), MemberRole: int(cc.MemberRole), VisibilityRole: cc.VisibilityRole(), Director: true}
		cards, err = h.cardPictures.CardPictureUses(ctx, cc.Campaign.ID, mediaID, v)
		if err != nil {
			slog.Error("media: card picture uses failed; naming none",
				slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
			cards = nil
		}
	}

	return middleware.Render(c, http.StatusOK, MediaRefsFragment(cc, mediaID, refs, cards))
}

// filterViewableRefs narrows refs to the entities userID may see, using cc's
// promoted VisibilityRole() (co-DM parity with checkEntityScopedAccess).
// Fails closed: a nil filter or filter error empties the list rather than
// risk showing a page name the viewer cannot open.
func (h *Handler) filterViewableRefs(ctx context.Context, cc *campaigns.CampaignContext, mediaID, userID string, refs []MediaRef) []MediaRef {
	if len(refs) == 0 {
		return refs
	}
	if h.entityVisibility == nil {
		slog.Error("media: entity visibility filter not configured; hiding all media references",
			slog.String("campaign_id", cc.Campaign.ID))
		return nil
	}

	entityIDs := make([]string, 0, len(refs))
	seen := make(map[string]bool, len(refs))
	for _, ref := range refs {
		if seen[ref.EntityID] {
			continue
		}
		seen[ref.EntityID] = true
		entityIDs = append(entityIDs, ref.EntityID)
	}

	viewable, err := pagesShowing(ctx, h.entityVisibility, h.pagePictures, cc.Campaign.ID, mediaID, entityIDs, cc.VisibilityRole(), userID)
	if err != nil {
		slog.Error("media: filtering viewable entities for media refs failed; hiding all references",
			slog.String("campaign_id", cc.Campaign.ID), slog.Any("error", err))
		return nil
	}

	filtered := make([]MediaRef, 0, len(refs))
	for _, ref := range refs {
		if viewable[ref.EntityID] {
			filtered = append(filtered, ref)
		}
	}
	return filtered
}
