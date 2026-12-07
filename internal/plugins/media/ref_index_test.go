package media

import (
	"reflect"
	"sort"
	"testing"
)

// The index matches what FindReferences matches: the bare id or
// ".../<id>.<ext>" in either picture field, and "/media/<id>" in page text.
func TestIndexMediaRefs(t *testing.T) {
	idx := indexMediaRefs([]mediaRefSource{
		{EntityID: "e1", ImagePath: "abc-1"},
		{EntityID: "e2", CoverImagePath: "media/2026/def-2.webp"},
		{EntityID: "e3", EntryHTML: `<img src="/media/ghi-3"> and <a href="/media/abc-1/thumb">`},
		{EntityID: "e4", ImagePath: "uploads/abc-1.png", EntryHTML: `<img src="/media/abc-1">`},
		{EntityID: "e5", TokenLoop: "loop-5", TokenImage: "abc-1", FramedImage: "frm-5"},
		{EntityID: "e6", TokenSource: "src-6"},
		{EntityID: "e7", TokenLooks: `[{"state":"x","name":"Wolf","token_image":"look-7","token_source":"lsrc-7"}]`},
		{EntityID: "e8", TokenLooks: `not json`},
	})
	for _, ids := range idx {
		sort.Strings(ids)
	}
	cases := []struct {
		media string
		want  []string
	}{
		{"abc-1", []string{"e1", "e3", "e4", "e5"}},
		{"loop-5", []string{"e5"}},
		{"frm-5", []string{"e5"}},
		{"src-6", []string{"e6"}},
		{"look-7", []string{"e7"}},
		{"lsrc-7", []string{"e7"}},
		{"def-2", []string{"e2"}},
		{"ghi-3", []string{"e3"}},
		{"nope", nil},
	}
	for _, tc := range cases {
		if got := idx[tc.media]; !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.media, got, tc.want)
		}
	}
}
