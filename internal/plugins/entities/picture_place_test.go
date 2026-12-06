package entities

import "testing"

func TestPicturePlace(t *testing.T) {
	place := map[string]any{
		"img": map[string]any{"x": 550.0, "y": 500.0, "s": 0.5},
		"fr":  map[string]any{"x": 560.0, "y": 300.0, "w": 400.0, "h": 500.0},
	}
	tests := []struct {
		name string
		data map[string]any
		want string
	}{
		{"no fields", nil, ""},
		{"no framing", map[string]any{"token_image": "abc"}, ""},
		{"framing without picture", map[string]any{"token_framing": map[string]any{"v": 1.0}}, ""},
		{"saved crop", map[string]any{"token_framing": map[string]any{"v": 1.0, "picture": map[string]any{"place": place}}},
			`{"fr":{"h":500,"w":400,"x":560,"y":300},"img":{"s":0.5,"x":550,"y":500}}`},
		{"stored as text", map[string]any{"token_framing": `{"v":1,"picture":{"place":{"img":{"x":1,"y":2,"s":3},"fr":{"x":4,"y":5,"w":6,"h":7}}}}`},
			`{"fr":{"h":7,"w":6,"x":4,"y":5},"img":{"s":3,"x":1,"y":2}}`},
		{"a number missing", map[string]any{"token_framing": map[string]any{"picture": map[string]any{"place": map[string]any{
			"img": map[string]any{"x": 1.0, "y": 2.0}, "fr": place["fr"]}}}}, ""},
		{"not an object", map[string]any{"token_framing": map[string]any{"picture": "x"}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := picturePlace(&Entity{FieldsData: tt.data}); got != tt.want {
				t.Errorf("picturePlace = %s, want %s", got, tt.want)
			}
		})
	}
	if picturePlace(nil) != "" {
		t.Error("nil entity should give no crop")
	}
}
