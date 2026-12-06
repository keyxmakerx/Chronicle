package media

import (
	"path"
	"regexp"
	"strings"
)

// mediaRefSource is one page's picture-bearing fields.
type mediaRefSource struct {
	EntityID       string
	ImagePath      string
	CoverImagePath string
	EntryHTML      string
	// The token keys of the page's fields_data, each a bare media id or "".
	TokenLoop, TokenImage, FramedImage, TokenSource string
}

// mediaPathInHTML finds the id after "/media/" in page text, the same
// reference FindReferences matches with LIKE.
var mediaPathInHTML = regexp.MustCompile(`/media/([A-Za-z0-9_-]+)`)

// indexMediaRefs maps media ids to the pages that use them. An image path
// counts either as the bare id or as ".../<id>.<ext>", as FindReferences does.
func indexMediaRefs(srcs []mediaRefSource) map[string][]string {
	idx := map[string][]string{}
	add := func(mediaID, entityID string, seen map[string]bool) {
		if mediaID == "" || seen[mediaID] {
			return
		}
		seen[mediaID] = true
		idx[mediaID] = append(idx[mediaID], entityID)
	}
	fromPath := func(p string) []string {
		if p == "" {
			return nil
		}
		out := []string{p}
		if i := strings.LastIndex(p, "/"); i >= 0 {
			base := path.Base(p)
			if j := strings.Index(base, "."); j > 0 {
				out = append(out, base[:j])
			}
		}
		return out
	}
	for _, s := range srcs {
		seen := map[string]bool{}
		for _, id := range fromPath(s.ImagePath) {
			add(id, s.EntityID, seen)
		}
		for _, id := range fromPath(s.CoverImagePath) {
			add(id, s.EntityID, seen)
		}
		for _, id := range []string{s.TokenLoop, s.TokenImage, s.FramedImage, s.TokenSource} {
			add(id, s.EntityID, seen)
		}
		for _, m := range mediaPathInHTML.FindAllStringSubmatch(s.EntryHTML, -1) {
			add(m[1], s.EntityID, seen)
		}
	}
	return idx
}
