package dmscreen

import (
	"bytes"
	"context"
	"os"
	"testing"
)

// TestDumpLevelUpStoryForBrowser writes the real rendered story (the same
// body the page wraps in the site chrome) to $DMS_STORY_OUT so
// test/js/level_up_story_browser.test.mjs can drive it in a browser. It does
// nothing unless that variable is set.
func TestDumpLevelUpStoryForBrowser(t *testing.T) {
	out := os.Getenv("DMS_STORY_OUT")
	if out == "" {
		t.Skip("DMS_STORY_OUT not set")
	}
	r := newStoryRig(true, classRow())
	r.repo.rec.Extras = r.repo.rec.Extras[:2]
	st, err := r.svc.LevelUpStory(context.Background(), "c1", pat, "lu1")
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := levelUpStoryBody("c1", st, "/campaigns/c1/entities/h1").Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestDumpLevelUpChangedStoryForBrowser is the story after the Director asked
// for a change (picks kept, note shown), written to $DMS_STORY_CHANGED_OUT.
func TestDumpLevelUpChangedStoryForBrowser(t *testing.T) {
	out := os.Getenv("DMS_STORY_CHANGED_OUT")
	if out == "" {
		t.Skip("DMS_STORY_CHANGED_OUT not set")
	}
	if err := os.WriteFile(out, []byte(renderStoryAfterChange(t, "Pick another skill, <please>.")), 0o600); err != nil {
		t.Fatal(err)
	}
}
