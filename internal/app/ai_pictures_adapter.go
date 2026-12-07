package app

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"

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
	if !aiPictureTypes[mime] {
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
