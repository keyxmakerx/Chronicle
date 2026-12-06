package entities

import "encoding/json"

// picturePlace returns the page picture's saved crop from the token maker
// (token_framing.picture.place) as JSON for the header to show, or "" when
// none is saved. The values were checked when they were saved; the browser
// checks again that they still fit the picture, since the picture can be
// changed afterwards without re-saving the crop.
func picturePlace(entity *Entity) string {
	if entity == nil || entity.FieldsData == nil {
		return ""
	}
	raw := entity.FieldsData[TokenFramingFieldKey]
	if s, ok := raw.(string); ok {
		var m map[string]any
		if json.Unmarshal([]byte(s), &m) != nil {
			return ""
		}
		raw = m
	}
	framing, _ := raw.(map[string]any)
	picture, _ := framing["picture"].(map[string]any)
	place, _ := picture["place"].(map[string]any)
	img, _ := place["img"].(map[string]any)
	fr, _ := place["fr"].(map[string]any)
	if img == nil || fr == nil {
		return ""
	}
	out := map[string]map[string]float64{"img": {}, "fr": {}}
	for part, keys := range map[string][]string{"img": {"x", "y", "s"}, "fr": {"x", "y", "w", "h"}} {
		src := img
		if part == "fr" {
			src = fr
		}
		for _, k := range keys {
			n, ok := src[k].(float64)
			if !ok {
				return ""
			}
			out[part][k] = n
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return string(b)
}
