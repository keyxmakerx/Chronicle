// Package media manages file uploads, storage, and serving for Chronicle.
// Supports image uploads with automatic thumbnail generation at multiple sizes.
// Files are stored on the local filesystem in a date-based directory structure.
package media

import (
	"path/filepath"
	"strings"
	"time"
)

// MediaFile represents an uploaded file stored on disk.
type MediaFile struct {
	ID             string            `json:"id"`
	CampaignID     *string           `json:"campaign_id,omitempty"`
	UploadedBy     string            `json:"uploaded_by"`
	Filename       string            `json:"filename"`       // UUID-based filename on disk.
	OriginalName   string            `json:"original_name"`  // User's original filename.
	MimeType       string            `json:"mime_type"`
	FileSize       int64             `json:"file_size"`
	// ContentHash is the sha256 of the original file bytes (hex). Populated
	// at upload time (after MIME validation, before disk write) so a
	// later upload of identical bytes within the same campaign reuses
	// this row instead of duplicating storage. Nullable on the DB side
	// for legacy rows that pre-date the column — they get backfilled
	// at startup.
	ContentHash    string            `json:"content_hash,omitempty"`
	UsageType      string            `json:"usage_type"`     // attachment, entity_image, avatar, backdrop.
	ThumbnailPaths map[string]string `json:"thumbnail_paths"` // size -> filename (e.g., "300" -> "uuid_300.jpg").
	CreatedAt      time.Time         `json:"created_at"`

	// CampaignIsPublic is populated by FindByID via a LEFT JOIN on campaigns.
	// nil means the file has no campaign (avatars, backdrops). Used by the
	// serve handler to enforce access control on private campaign media.
	CampaignIsPublic *bool `json:"-"`

	// CampaignTrashed is set by FindByID's join: the file's campaign is in
	// the site Trash. TrashBatchID is set when the file itself is in a file
	// clean-up batch. Either makes InTrash true.
	CampaignTrashed bool    `json:"-"`
	TrashBatchID    *string `json:"-"`

	// MatchedExisting and UsedBy are transient (ADR-058) — never persisted.
	// Set ONLY by mediaService.Upload's dedup path, and ONLY when the
	// content-hash match was safe to merge (canMergeWithExisting said
	// yes): MatchedExisting marks that this call reused an existing row,
	// and UsedBy names every page already using it.
	//
	// SECURITY: a REFUSED merge (the uploader can't see every referencing
	// page) never touches either field, so the response is byte-for-byte
	// what an ordinary upload's response would be — telling the uploader
	// "this matched a file you can't see" would let them fingerprint a
	// hidden page's artwork with candidate images. See UploadResponse.
	MatchedExisting bool       `json:"-"`
	UsedBy          []MediaRef `json:"-"`
}

// InTrash reports whether the file is out of use because its campaign, or the
// file itself, is waiting in the site Trash. Every route that opens a file for
// a person treats that as "not found", signed link or not.
func (f *MediaFile) InTrash() bool {
	return f.CampaignTrashed || f.TrashBatchID != nil
}

// UploadInput holds the validated input for creating a media file.
type UploadInput struct {
	CampaignID   string
	UploadedBy   string
	OriginalName string
	MimeType     string
	FileSize     int64
	UsageType    string
	FileBytes    []byte
	// NoMerge keeps the upload its own file even when the same bytes are
	// already in the campaign. A player's hero picture is uploaded this way,
	// so the upload can never hand them an existing file of the Director's.
	NoMerge bool
}

// UploadResponse is the JSON response returned after a successful upload.
type UploadResponse struct {
	ID           string `json:"id"`
	URL          string `json:"url"`
	ThumbnailURL string `json:"thumbnail_url,omitempty"`
	MimeType     string `json:"mime_type"`
	FileSize     int64  `json:"file_size"`

	// Deduplicated and UsedBy surface ADR-058's SAFE merge case: this
	// upload matched an existing file's content hash and the uploader
	// could already see every page using it, so it was merged rather than
	// stored again.
	//
	// SECURITY: a REFUSED merge (the uploader can't see at least one
	// referencing page) leaves both fields at zero value — `omitempty`
	// drops them from the JSON — and the rest of the struct is populated
	// exactly like an ordinary upload's. The response must never let an
	// uploader distinguish "matched a file you can't see" from "no match
	// at all", or they could confirm a hidden page's artwork exists by
	// trying candidate images (ADR-055 rule 3).
	Deduplicated bool       `json:"deduplicated,omitempty"`
	UsedBy       []MediaRef `json:"used_by,omitempty"`
}

// --- MIME Type Validation ---

// AllowedMimeTypes defines which MIME types are accepted for upload.
var AllowedMimeTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
	"image/gif":  true,
	// Audio types for note attachments.
	"audio/mpeg": true,
	"audio/ogg":  true,
	"audio/wav":  true,
	"audio/webm": true,
}

// MimeToExtension maps MIME types to file extensions.
var MimeToExtension = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
	"audio/mpeg": ".mp3",
	"audio/ogg":  ".ogg",
	"audio/wav":  ".wav",
	"audio/webm": ".webm",
	// Token loops only; AllowedMimeTypes does not list it, so no other usage
	// type can store a video.
	MimeWebMVideo: ".webm",
	// Page files only; AllowedMimeTypes does not list them, so no other
	// upload route can store one.
	mimePDF:  ".pdf",
	mimeText: ".txt",
	mimeMD:   ".md",
	mimeDocx: ".docx",
	mimeXlsx: ".xlsx",
	mimeOdt:  ".odt",
	mimeZip:  ".zip",
}

// IsNotePicture reports whether the file is a picture that lives in notes.
func (f *MediaFile) IsNotePicture() bool {
	return f.UsageType == UsageNoteImage
}

// IsTokenLoop reports whether the file is a creature's moving token: a short
// silent WebM clip that only its own route serves, never as a picture.
func (f *MediaFile) IsTokenLoop() bool {
	return f.UsageType == UsageTokenLoop
}

// IsPageFile reports whether the file is attached to a page.
func (f *MediaFile) IsPageFile() bool {
	return f.UsageType == UsagePageFile
}

// IsBound reports whether the file's readers come only from what it is bound to
// (a note, or a page), so every route that treats media as campaign-wide
// content must pass it by.
func (f *MediaFile) IsBound() bool {
	return f.IsNotePicture() || f.IsPageFile()
}

// IsImage returns true if the file is an image based on MIME type.
func (f *MediaFile) IsImage() bool {
	return strings.HasPrefix(f.MimeType, "image/")
}

// Extension returns the file extension for this media file.
func (f *MediaFile) Extension() string {
	if ext, ok := MimeToExtension[f.MimeType]; ok {
		return ext
	}
	return filepath.Ext(f.OriginalName)
}

// Usage type constants.
const (
	UsageAttachment  = "attachment"
	UsageEntityImage = "entity_image"
	UsageAvatar      = "avatar"
	UsageBackdrop    = "backdrop"

	// UsageNoteImage is a picture written into a note. Its readers are
	// decided by who can read a note holding it, never by the entity-page
	// rule, so it is kept out of every campaign-wide listing, lookup and
	// dedup that the page rule relies on.
	UsageNoteImage = "note_image"

	// UsagePageFile is a file attached to a page (a handout, a PDF). It is
	// opened only through the page it is bound to in page_files, and always as
	// a download, so like a note picture it stays out of every campaign-wide
	// listing, lookup and dedup.
	UsagePageFile = "page_file"

	// UsageTokenLoop is the moving token of a page: a looping, silent WebM clip
	// made by the token maker. Readers are decided like a page picture's (a
	// page naming it in fields_data counts as a reference), but
	// the file is served only from /media/loops/:id and never offered as a
	// picture, so it stays out of every picture list, lookup and dedup.
	UsageTokenLoop = "token_loop"
)

// MimeWebMVideo is the one video type the server stores, and only for
// UsageTokenLoop.
const MimeWebMVideo = "video/webm"

// MediaRef is a lightweight reference from an entity to a media file.
// Used by the campaign media browser to show which entities use each file,
// AND (ADR-058) by checkMediaAccess to decide whether a file inherits an
// entity's visibility instead of falling back to plain campaign membership.
type MediaRef struct {
	EntityID   string `json:"entity_id"`
	EntityName string `json:"entity_name"`
	EntitySlug string `json:"entity_slug"`
	RefType    string `json:"ref_type"` // "image" (entity image_path or cover_image_path) or "content" (in editor HTML).
}

// CampaignMediaStats holds aggregate storage stats scoped to one campaign.
type CampaignMediaStats struct {
	TotalFiles int
	TotalBytes int64
}
