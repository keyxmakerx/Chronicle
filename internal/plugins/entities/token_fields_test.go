package entities

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

const (
	tfPic   = "0b6f2f8e-4a52-4c3e-9d0a-2f1f6c2b7a10"
	tfLoop  = "1c7a3a9f-5b63-4d4f-8e1b-3a2a7d3c8b21"
	tfOther = "2d8b4bb0-6c74-4e5a-9f2c-4b3b8e4d9c32"
)

// validFraming is a framing as the token maker writes it.
func validFraming() map[string]any {
	return map[string]any{
		"v": float64(1), "frame": "fire", "colour": "#FFAA00", "shape": "round", "flip": true,
		"place": map[string]any{
			"img": map[string]any{"x": 1.5, "y": -2.0, "s": 0.8},
			"fr":  map[string]any{"x": 0.0, "y": 0.0, "w": 256.0, "h": 256.0},
		},
		"picture": map[string]any{
			"frame": "marble", "colour": "", "aspect": "wide",
			"place": map[string]any{"img": map[string]any{"x": 1.0, "y": 2.0, "s": 3.0}},
			"junk":  "dropped",
		},
		"unknown": "dropped",
	}
}

func TestNormaliseTokenFraming(t *testing.T) {
	with := func(mut func(m map[string]any)) map[string]any {
		m := validFraming()
		mut(m)
		return m
	}
	tests := []struct {
		name string
		in   any
		ok   bool
	}{
		{"valid", validFraming(), true},
		{"null clears", nil, true},
		{"minimal", map[string]any{"v": float64(1)}, true},
		{"not an object", "fire", false},
		{"an array", []any{1}, false},
		{"no version", with(func(m map[string]any) { delete(m, "v") }), false},
		{"wrong version", with(func(m map[string]any) { m["v"] = float64(2) }), false},
		{"bad colour", with(func(m map[string]any) { m["colour"] = "red" }), false},
		{"short colour", with(func(m map[string]any) { m["colour"] = "#fff" }), false},
		{"bad shape", with(func(m map[string]any) { m["shape"] = "star" }), false},
		{"flip not a bool", with(func(m map[string]any) { m["flip"] = "yes" }), false},
		{"empty frame", with(func(m map[string]any) { m["frame"] = "" }), false},
		{"long frame", with(func(m map[string]any) { m["frame"] = strings.Repeat("a", 41) }), false},
		{"frame not text", with(func(m map[string]any) { m["frame"] = 3.0 }), false},
		{"bad aspect", with(func(m map[string]any) { m["picture"].(map[string]any)["aspect"] = "tall" }), false},
		{"number as text", with(func(m map[string]any) { m["place"].(map[string]any)["img"].(map[string]any)["x"] = "1" }), false},
		{"missing coordinate", with(func(m map[string]any) { delete(m["place"].(map[string]any)["fr"].(map[string]any), "h") }), false},
		{"huge number", with(func(m map[string]any) { m["place"].(map[string]any)["img"].(map[string]any)["s"] = 1e12 }), false},
		{"picture not an object", with(func(m map[string]any) { m["picture"] = "x" }), false},
		{"over 2 KB", with(func(m map[string]any) { m["frame"] = "a"; m["pad"] = strings.Repeat("x", 2100) }), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NormaliseTokenFraming(tt.in)
			if (err == nil) != tt.ok {
				t.Errorf("err = %v, want ok=%v", err, tt.ok)
			}
		})
	}

	t.Run("normalised form", func(t *testing.T) {
		got, err := NormaliseTokenFraming(validFraming())
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(got)
		want := `{"colour":"#ffaa00","flip":true,"frame":"fire","picture":{"aspect":"wide","colour":"","frame":"marble","place":{"img":{"s":3,"x":1,"y":2}}},"place":{"fr":{"h":256,"w":256,"x":0,"y":0},"img":{"s":0.8,"x":1.5,"y":-2}},"shape":"round","v":1}`
		if string(raw) != want {
			t.Errorf("normalised = %s\nwant %s", raw, want)
		}
	})
	t.Run("survives a JSON round trip", func(t *testing.T) {
		var decoded map[string]any
		raw, _ := json.Marshal(validFraming())
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		if _, err := NormaliseTokenFraming(decoded); err != nil {
			t.Errorf("a decoded framing was refused: %v", err)
		}
	})
}

func TestCheckTokenMotion(t *testing.T) {
	for _, v := range []any{nil, "moving", "still"} {
		if err := checkTokenMotion(v); err != nil {
			t.Errorf("checkTokenMotion(%v) = %v", v, err)
		}
	}
	for _, v := range []any{"", "Moving", "fast", 1, true, []any{}} {
		if err := checkTokenMotion(v); err == nil {
			t.Errorf("checkTokenMotion(%v) was accepted", v)
		}
	}
}

// The owner door takes the five token keys under the rule token_image has: a
// claimed owner, a key the category declares, a well-formed value.
func TestOwnerFieldVerdicts_TokenKeys(t *testing.T) {
	owner := "u1"
	ent := &Entity{CampaignID: "c1", OwnerUserID: &owner}
	declared := func(keys ...string) []FieldDefinition {
		var out []FieldDefinition
		for _, k := range keys {
			out = append(out, FieldDefinition{Key: k})
		}
		return out
	}
	all := declared(TokenFieldKey, TokenLoopFieldKey, TokenMotionFieldKey, TokenFramingFieldKey, FramedImageFieldKey)
	cases := []struct {
		name   string
		uid    string
		patch  map[string]any
		fields []FieldDefinition
		ok     bool
	}{
		{"all five at once", "u1", map[string]any{
			TokenFieldKey: tfPic, TokenLoopFieldKey: tfLoop, TokenMotionFieldKey: "moving",
			TokenFramingFieldKey: validFraming(), FramedImageFieldKey: tfOther}, all, true},
		{"clear every one", "u1", map[string]any{
			TokenFieldKey: nil, TokenLoopFieldKey: nil, TokenMotionFieldKey: nil,
			TokenFramingFieldKey: nil, FramedImageFieldKey: nil}, all, true},
		{"loop that is not an id", "u1", map[string]any{TokenLoopFieldKey: "/media/x"}, all, false},
		{"framed image that is not an id", "u1", map[string]any{FramedImageFieldKey: 7}, all, false},
		{"motion outside the two words", "u1", map[string]any{TokenMotionFieldKey: "spin"}, all, false},
		{"framing as text", "u1", map[string]any{TokenFramingFieldKey: "{}"}, all, false},
		{"framing with a bad colour", "u1", map[string]any{TokenFramingFieldKey: map[string]any{"v": 1.0, "colour": "x"}}, all, false},
		{"loop rides on a declared token_image", "u1", map[string]any{TokenLoopFieldKey: tfLoop}, declared(TokenFieldKey), true},
		{"motion rides on a declared token_image", "u1", map[string]any{TokenMotionFieldKey: "moving"}, declared(TokenFieldKey), true},
		{"framing rides on a declared token_image", "u1", map[string]any{TokenFramingFieldKey: validFraming()}, declared(TokenFieldKey), true},
		{"framed image rides on a declared token_image", "u1", map[string]any{FramedImageFieldKey: tfPic}, declared(TokenFieldKey), true},
		{"token source rides on a declared token_image", "u1", map[string]any{TokenSourceFieldKey: tfPic}, declared(TokenFieldKey), true},
		{"loop with no token_image on the category", "u1", map[string]any{TokenLoopFieldKey: tfLoop}, declared("name"), false},
		{"framed image with no token_image on the category", "u1", map[string]any{FramedImageFieldKey: tfPic}, declared("name"), false},
		{"GM-only loop", "u1", map[string]any{TokenLoopFieldKey: tfLoop}, []FieldDefinition{{Key: TokenLoopFieldKey, GMOnly: true}}, false},
		{"another player", "u2", map[string]any{TokenLoopFieldKey: tfLoop}, all, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := authorizeFieldsWrite(campaigns.RolePlayer, ent, tc.uid, "c1", false, tc.patch, tc.fields, nil)
			if (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

// kindsVerifier is a media check with a fixed table of what each id is.
type kindsVerifier struct {
	stubMediaVerifier
	kinds map[string]TokenMediaKind
	err   error
}

func (k *kindsVerifier) TokenMediaKind(_ context.Context, id, _ string) (TokenMediaKind, error) {
	return k.kinds[id], k.err
}

func tokenTestService(v MediaCampaignVerifier) *entityService {
	svc := NewEntityService(&mockEntityRepo{}, &mockEntityTypeRepo{}, &mockPermissionRepo{}).(*entityService)
	if v != nil {
		svc.SetMediaVerifier(v)
	}
	return svc
}

// Every writer reaches checkTokenFields: the loop must be a loop of the
// campaign, the pictures must not be a loop, and a clear always passes.
func TestCheckTokenFields(t *testing.T) {
	kinds := &kindsVerifier{kinds: map[string]TokenMediaKind{
		tfPic: TokenMediaPicture, tfLoop: TokenMediaLoop, tfOther: TokenMediaPicture,
	}}
	ent := &Entity{ID: "e1", CampaignID: "c1"}
	tests := []struct {
		name     string
		verifier MediaCampaignVerifier
		old      map[string]any
		in       map[string]any
		wantErr  bool
	}{
		{"loop that is a loop", kinds, nil, map[string]any{TokenLoopFieldKey: tfLoop}, false},
		{"loop that is a picture", kinds, nil, map[string]any{TokenLoopFieldKey: tfPic}, true},
		{"loop that does not exist", kinds, nil, map[string]any{TokenLoopFieldKey: "3e9c5cc1-7d85-4f6b-8a3d-5c4c9f5eada3"}, true},
		{"loop cleared", kinds, map[string]any{TokenLoopFieldKey: tfLoop}, map[string]any{TokenLoopFieldKey: nil}, false},
		{"loop with the check unwired", nil, nil, map[string]any{TokenLoopFieldKey: tfLoop}, true},
		{"loop lookup failing", &kindsVerifier{err: errors.New("db down")}, nil, map[string]any{TokenLoopFieldKey: tfLoop}, true},
		{"still that is a picture", kinds, nil, map[string]any{TokenFieldKey: tfPic}, false},
		{"still that is a loop", kinds, nil, map[string]any{TokenFieldKey: tfLoop}, true},
		{"changed still that is audio, trashed or another campaign's (all read as missing)", kinds, nil, map[string]any{TokenFieldKey: "3e9c5cc1-7d85-4f6b-8a3d-5c4c9f5eada3"}, true},
		{"unchanged still that is no longer a picture is skipped", kinds, map[string]any{TokenFieldKey: "3e9c5cc1-7d85-4f6b-8a3d-5c4c9f5eada3"}, map[string]any{TokenFieldKey: "3e9c5cc1-7d85-4f6b-8a3d-5c4c9f5eada3", "name": "x"}, false},
		{"unchanged legacy free-text still is skipped", kinds, map[string]any{TokenFieldKey: "wolf.png"}, map[string]any{TokenFieldKey: "wolf.png"}, false},
		{"changed legacy free-text still is refused", kinds, map[string]any{TokenFieldKey: tfPic}, map[string]any{TokenFieldKey: "wolf.png"}, true},
		{"still with the check unwired (as before)", nil, nil, map[string]any{TokenFieldKey: tfPic}, false},
		{"framed image that is a picture", kinds, nil, map[string]any{FramedImageFieldKey: tfOther}, false},
		{"framed image that is a loop", kinds, nil, map[string]any{FramedImageFieldKey: tfLoop}, true},
		{"framed image that does not exist", kinds, nil, map[string]any{FramedImageFieldKey: "3e9c5cc1-7d85-4f6b-8a3d-5c4c9f5eada3"}, true},
		{"framed image not an id", kinds, nil, map[string]any{FramedImageFieldKey: "x"}, true},
		{"token source that is a picture", kinds, nil, map[string]any{TokenSourceFieldKey: tfOther}, false},
		{"token source that is a loop", kinds, nil, map[string]any{TokenSourceFieldKey: tfLoop}, true},
		{"token source that does not exist", kinds, nil, map[string]any{TokenSourceFieldKey: "3e9c5cc1-7d85-4f6b-8a3d-5c4c9f5eada3"}, true},
		{"token source cleared", kinds, nil, map[string]any{TokenSourceFieldKey: nil}, false},
		{"motion moving", kinds, nil, map[string]any{TokenMotionFieldKey: "moving"}, false},
		{"motion bad", kinds, nil, map[string]any{TokenMotionFieldKey: "sideways"}, true},
		{"framing bad", kinds, nil, map[string]any{TokenFramingFieldKey: map[string]any{"v": 2.0}}, true},
		{"a stale loop echoed back is not rechecked", kinds, map[string]any{TokenLoopFieldKey: tfPic}, map[string]any{TokenLoopFieldKey: tfPic, "name": "x"}, false},
		{"a write that carries no token key", kinds, nil, map[string]any{"level": 3.0}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := tokenTestService(tt.verifier)
			err := svc.checkTokenFields(context.Background(), ent, tt.old, tt.in)
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, want error=%v", err, tt.wantErr)
			}
		})
	}

	t.Run("framing is replaced by its normal form", func(t *testing.T) {
		in := map[string]any{TokenFramingFieldKey: validFraming()}
		if err := tokenTestService(kinds).checkTokenFields(context.Background(), ent, nil, in); err != nil {
			t.Fatal(err)
		}
		got := in[TokenFramingFieldKey].(map[string]any)
		if _, kept := got["unknown"]; kept || got["colour"] != "#ffaa00" {
			t.Errorf("the stored framing was not normalised: %v", got)
		}
	})
}

// A still token changed without a loop of its own drops the old loop: it was
// made from the old picture, and Foundry plays a loop whenever motion is
// moving.
func TestDropStaleTokenLoop(t *testing.T) {
	moving := map[string]any{TokenFieldKey: tfPic, TokenLoopFieldKey: tfLoop, TokenMotionFieldKey: TokenMotionMoving}
	tests := []struct {
		name      string
		old, in   map[string]any
		wantClear bool
	}{
		{"new still alone clears the loop", moving, map[string]any{TokenFieldKey: tfOther}, true},
		{"still removed clears the loop", moving, map[string]any{TokenFieldKey: nil}, true},
		{"new still with its own loop keeps it", moving, map[string]any{TokenFieldKey: tfOther, TokenLoopFieldKey: tfLoop}, false},
		{"same still echoed back keeps the loop", moving, map[string]any{TokenFieldKey: tfPic, "name": "x"}, false},
		{"write without the still keeps the loop", moving, map[string]any{"name": "x"}, false},
		{"no loop before leaves motion alone", map[string]any{TokenFieldKey: tfPic}, map[string]any{TokenFieldKey: tfOther}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := map[string]any{}
			for k, v := range tt.in {
				in[k] = v
			}
			kinds := &kindsVerifier{kinds: map[string]TokenMediaKind{tfPic: TokenMediaPicture, tfLoop: TokenMediaLoop, tfOther: TokenMediaPicture}}
			if err := tokenTestService(kinds).checkTokenFields(context.Background(), &Entity{ID: "e1", CampaignID: "c1"}, tt.old, in); err != nil {
				t.Fatal(err)
			}
			loop, hasLoop := in[TokenLoopFieldKey]
			cleared := hasLoop && loop == nil && in[TokenMotionFieldKey] == TokenMotionStill
			if cleared != tt.wantClear {
				t.Errorf("cleared = %v, want %v (write now %v)", cleared, tt.wantClear, in)
			}
		})
	}
}
