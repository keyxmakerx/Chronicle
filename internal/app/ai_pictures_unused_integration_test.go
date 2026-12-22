package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/media"
)

// A picture an AI brought goes to the Trash when nothing uses it. A use that
// is not on a page, here a tag's picture, must hold it back.
func TestAIBroughtPicture_UsedOffPageIsKept(t *testing.T) {
	fx := newTrashFixture(t)
	ctx := context.Background()
	onTag, idle := fx.addFile(&fx.campaignID, "entity_image", 10), fx.addFile(&fx.campaignID, "entity_image", 10)
	mustGalleryExec(t, fx.db, `INSERT INTO tags (campaign_id, name, slug, image_path) VALUES (?, 'Harbour', 'harbour', ?)`, fx.campaignID, onTag)

	k := aiBroughtKeeper{svc: fx.media, uses: media.NewFileUses(fx.db)}
	for id, want := range map[string]bool{onTag: false, idle: true} {
		if got, err := k.Unused(ctx, fx.campaignID, id); err != nil || got != want {
			t.Errorf("Unused(%s) = %v, %v; want %v", id, got, err, want)
		}
	}
}
