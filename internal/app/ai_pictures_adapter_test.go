package app

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// pictureMedia is the two calls view_picture's adapter makes; anything else
// panics through the nil embedded interface.
type pictureMedia struct {
	media.MediaService
	files map[string]*media.MediaFile
	dir   string
	// binned are in the campaign Trash, which the file row doesn't show.
	binned []string
}

func (p pictureMedia) ListTrashedPictures(context.Context, string) ([]media.TrashedPicture, error) {
	out := make([]media.TrashedPicture, 0, len(p.binned))
	for _, id := range p.binned {
		out = append(out, media.TrashedPicture{ID: id})
	}
	return out, nil
}

func (p pictureMedia) GetByID(_ context.Context, id string) (*media.MediaFile, error) {
	if f, ok := p.files[id]; ok {
		return f, nil
	}
	return nil, os.ErrNotExist
}

func (p pictureMedia) ThumbnailPath(f *media.MediaFile, size string) string {
	if t, ok := f.ThumbnailPaths[size]; ok {
		return filepath.Join(p.dir, t)
	}
	return filepath.Join(p.dir, f.Filename)
}

// The adapter shows only a picture of the asking campaign that is not in
// the Trash, and names the type its bytes are, not the type it was stored as.
func TestAIPicturesAdapter(t *testing.T) {
	dir := t.TempDir()
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wolf_800.webp"), jpg.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "song.mp3"), []byte("ID3"), 0o600); err != nil {
		t.Fatal(err)
	}
	camp, other, batch := "camp-1", "camp-2", "batch"
	files := map[string]*media.MediaFile{
		"wolf":    {ID: "wolf", CampaignID: &camp, MimeType: "image/webp", Filename: "wolf.webp", ThumbnailPaths: map[string]string{"800": "wolf_800.webp"}},
		"foreign": {ID: "foreign", CampaignID: &other, MimeType: "image/webp", Filename: "wolf.webp", ThumbnailPaths: map[string]string{"800": "wolf_800.webp"}},
		"trashed": {ID: "trashed", CampaignID: &camp, MimeType: "image/webp", Filename: "wolf.webp", ThumbnailPaths: map[string]string{"800": "wolf_800.webp"}, TrashBatchID: &batch},
		"song":    {ID: "song", CampaignID: &camp, MimeType: "audio/mpeg", Filename: "song.mp3"},
		"nofile":  {ID: "nofile", CampaignID: &camp, MimeType: "image/png", Filename: "gone.png"},
		"binned":  {ID: "binned", CampaignID: &camp, MimeType: "image/webp", Filename: "wolf.webp", ThumbnailPaths: map[string]string{"800": "wolf_800.webp"}},
		"note":    {ID: "note", CampaignID: &camp, MimeType: "image/webp", Filename: "wolf.webp", UsageType: media.UsageNoteImage, ThumbnailPaths: map[string]string{"800": "wolf_800.webp"}},
	}
	a := aiPicturesAdapter{svc: pictureMedia{files: files, dir: dir, binned: []string{"binned"}}}

	mime, data, err := a.SmallPicture(context.Background(), camp, "wolf")
	if err != nil || mime != "image/jpeg" || !bytes.Equal(data, jpg.Bytes()) {
		t.Errorf("wolf: mime=%q len=%d err=%v; want the 800 copy as image/jpeg", mime, len(data), err)
	}
	for _, id := range []string{"foreign", "trashed", "binned", "song", "nofile", "missing", "note"} {
		if _, data, err := a.SmallPicture(context.Background(), camp, id); err == nil || data != nil {
			t.Errorf("%s was shown (%d bytes)", id, len(data))
		}
	}
}
