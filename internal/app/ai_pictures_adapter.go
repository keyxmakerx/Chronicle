package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/connector"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// aiPictureMax caps the bytes view_picture sends: a small copy is enough to
// judge art, and an original whose thumbnail was never made could be huge.
const aiPictureMax = 2 << 20

// aiPictureTypes are the picture formats an AI app can be shown.
var aiPictureTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true, "image/gif": true}

var errAIPictureNotShown = errors.New("picture not shown")

// aiPicturesAdapter reads view_picture's small copy through the media
// service. The page and which picture were already checked against the
// AI's sight (records.Lookups.PictureOf); this checks the file itself
// belongs to that campaign, is a picture, is not in the Trash and is not a
// file bound to a note or page (as the page picture checks refuse), so a
// stale or foreign id shows nothing.
type aiPicturesAdapter struct {
	svc media.MediaService
}

func (a aiPicturesAdapter) SmallPicture(ctx context.Context, campaignID, mediaID string) (string, []byte, error) {
	f, err := a.svc.GetByID(ctx, mediaID)
	if err != nil || f == nil || f.CampaignID == nil || *f.CampaignID != campaignID || f.InTrash() || f.IsBound() || f.IsTokenLoop() {
		return "", nil, errAIPictureNotShown
	}
	mime := strings.ToLower(strings.TrimSpace(f.MimeType))
	if !aiPictureTypes[mime] || inCampaignTrash(ctx, a.svc, campaignID, mediaID) {
		return "", nil, errAIPictureNotShown
	}
	// The 800 copy when there is one; a picture no bigger than that has none
	// and ThumbnailPath gives the original. The 300 copy is the fallback for
	// an original too big to send.
	for _, size := range []string{"800", "300"} {
		path := a.svc.ThumbnailPath(f, size)
		st, err := os.Stat(path)
		if err != nil || st.Size() > aiPictureMax {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		// A WebP's thumbnails are written as JPEG under the original's name,
		// so the type sent is read from the bytes, not the stored type.
		if got := http.DetectContentType(data); aiPictureTypes[got] {
			return got, data, nil
		}
	}
	return "", nil, errAIPictureNotShown
}

// aiBroughtKeeper stores pictures an AI brings through the media service, so
// they pass the same checks as the owner's own upload: the type read from the
// bytes, the size and storage caps, and the re-encode that drops anything
// riding along. NoMerge keeps each one its own file, so bringing the bytes of
// an existing picture never hands back that file, and the sweep that clears
// unused brought pictures can never take one the campaign already had.
type aiBroughtKeeper struct {
	svc  media.MediaService
	uses *media.FileUses
}

func (k aiBroughtKeeper) Keep(ctx context.Context, campaignID, userID, name, mimeType string, data []byte) (string, error) {
	f, err := k.svc.Upload(ctx, media.UploadInput{
		CampaignID: campaignID, UploadedBy: userID, OriginalName: name, MimeType: mimeType,
		FileSize: int64(len(data)), UsageType: media.UsageEntityImage, FileBytes: data, NoMerge: true,
	})
	if err != nil {
		return "", err
	}
	return f.ID, nil
}

// Unused looks everywhere a picture can be used, not only on pages: the owner
// may have picked it from the library for a map, a deck or a scene. The
// request that brought it always names it, so requests don't count.
func (k aiBroughtKeeper) Unused(ctx context.Context, _, mediaID string) (bool, error) {
	used, err := k.uses.InUse(ctx, []string{mediaID}, "ai_connection_requests")
	if err != nil {
		return false, err
	}
	return !used[mediaID], nil
}

func (k aiBroughtKeeper) Trash(ctx context.Context, campaignID, mediaID string) error {
	return k.svc.DeleteCampaignMedia(ctx, campaignID, mediaID)
}

// aiTokenPictures checks a picture a token block names by id: one of this
// campaign's own pictures, not in the Trash and not bound to a note or page,
// and says where it came from when an AI brought it.
type aiTokenPictures struct {
	svc     media.MediaService
	brought connector.BroughtStore
}

func (p aiTokenPictures) TokenPicture(ctx context.Context, campaignID, mediaID string) (string, error) {
	f, err := p.svc.GetByID(ctx, mediaID)
	if err != nil || f == nil || f.CampaignID == nil || *f.CampaignID != campaignID || f.InTrash() || f.IsBound() || f.IsTokenLoop() ||
		!aiPictureTypes[strings.ToLower(strings.TrimSpace(f.MimeType))] {
		return "", errAIPictureNotShown
	}
	if inCampaignTrash(ctx, p.svc, campaignID, mediaID) {
		return "", errAIPictureNotShown
	}
	src, _, err := p.brought.Source(ctx, campaignID, mediaID)
	if err != nil {
		return "", err
	}
	return src, nil
}

// aiPictureLibrary lists the campaign's pictures for list_pictures, as the
// media library lists them, with how many pages use each. Sounds kept with
// notes are left out of the list.
type aiPictureLibrary struct {
	svc media.MediaService
}

func (l aiPictureLibrary) ListPictures(ctx context.Context, campaignID string, page, perPage int) ([]connector.LibraryPicture, int, error) {
	files, total, err := l.svc.ListCampaignMedia(ctx, campaignID, page, perPage)
	if err != nil {
		return nil, 0, err
	}
	used, err := l.svc.ReferencingEntities(ctx, campaignID)
	if err != nil {
		return nil, 0, err
	}
	out := make([]connector.LibraryPicture, 0, len(files))
	for _, f := range files {
		if !aiPictureTypes[strings.ToLower(strings.TrimSpace(f.MimeType))] {
			continue
		}
		out = append(out, connector.LibraryPicture{ID: f.ID, Name: f.OriginalName, Pages: len(used[f.ID])})
	}
	return out, total, nil
}

// inCampaignTrash reports a picture in the campaign Trash, or one that can't
// be checked. That Trash is kept apart from the file's own row (InTrash
// doesn't see it), so it is asked separately: a picture the sweep or the
// owner put there is no longer shown or offered.
func inCampaignTrash(ctx context.Context, svc media.MediaService, campaignID, mediaID string) bool {
	trashed, err := svc.ListTrashedPictures(ctx, campaignID)
	if err != nil {
		return true
	}
	for _, t := range trashed {
		if t.ID == mediaID {
			return true
		}
	}
	return false
}
