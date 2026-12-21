package media

import (
	"encoding/json"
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
	// TokenLooks is the page's token_looks list as stored JSON, or "".
	TokenLooks string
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
	for _, s := range srcs {
		seen := map[string]bool{}
		for _, id := range mediaIDsInPath(s.ImagePath) {
			add(id, s.EntityID, seen)
		}
		for _, id := range mediaIDsInPath(s.CoverImagePath) {
			add(id, s.EntityID, seen)
		}
		for _, id := range []string{s.TokenLoop, s.TokenImage, s.FramedImage, s.TokenSource} {
			add(id, s.EntityID, seen)
		}
		for _, id := range lookPictureIDs(s.TokenLooks) {
			add(id, s.EntityID, seen)
		}
		for _, m := range mediaPathInHTML.FindAllStringSubmatch(s.EntryHTML, -1) {
			add(m[1], s.EntityID, seen)
		}
	}
	return idx
}

// mediaIDsInPath is what a stored image path may name: the value itself, and
// the id in ".../<id>.<ext>".
func mediaIDsInPath(p string) []string {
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

// lookPictureIDs reads the picture ids of a stored token_looks list; anything
// that does not parse names no file.
func lookPictureIDs(raw string) []string {
	if raw == "" {
		return nil
	}
	var looks []struct {
		TokenImage  string `json:"token_image"`
		TokenSource string `json:"token_source"`
	}
	if json.Unmarshal([]byte(raw), &looks) != nil {
		return nil
	}
	out := make([]string, 0, 2*len(looks))
	for _, l := range looks {
		out = append(out, l.TokenImage, l.TokenSource)
	}
	return out
}
