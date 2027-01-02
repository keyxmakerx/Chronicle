package entities

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// token_fields.go is the one place that says what the token keys of a
// page's fields_data may hold. A game system declares them on its creature
// and hero types; the token maker writes them; the hover card and the Foundry
// module read them. Every writer (Director and Scribe edits, a claimed
// owner's edit, the sync API, a player's AI, era versions) reaches the same
// checks, through the owner door's format rules and the service's media rules.

// The token keys beside TokenFieldKey ("token_image", the still token).
const (
	// TokenLoopFieldKey holds the media id of the moving token, a token loop.
	TokenLoopFieldKey = "token_loop"
	// TokenMotionFieldKey holds "moving" or "still" (absent means still).
	TokenMotionFieldKey = "token_motion"
	// TokenFramingFieldKey holds what the token maker needs to reopen where it
	// left off, stored as an object.
	TokenFramingFieldKey = "token_framing"
	// FramedImageFieldKey holds the media id of the page picture's framed
	// copy, which hover art prefers to the raw picture.
	FramedImageFieldKey = "framed_image"
	// TokenSourceFieldKey holds the media id of the picture the token is cut
	// from when the player chose one of its own; absent means the token is
	// cut from the page picture, which stays the profile picture either way.
	TokenSourceFieldKey = "token_source"
)

// Token motion values.
const (
	TokenMotionMoving = "moving"
	TokenMotionStill  = "still"
)

// maxTokenFramingBytes caps the serialized framing: it is a handful of
// numbers and short words, never a place to keep a document on a page.
const maxTokenFramingBytes = 2048

// tokenFieldKeys are the token keys, in one place so the owner door, the
// service check and the hover card agree on which keys are token keys.
var tokenFieldKeys = map[string]bool{
	TokenFieldKey:        true,
	TokenLoopFieldKey:    true,
	TokenMotionFieldKey:  true,
	TokenFramingFieldKey: true,
	FramedImageFieldKey:  true,
	TokenSourceFieldKey:  true,
	TokenLooksFieldKey:   true,
	TokenEffectsFieldKey: true,
}

// TokenMediaKind is what a media id names, from the page's campaign's point of
// view.
type TokenMediaKind int

// The kinds a media id can be. Missing covers an id that names nothing, a
// file of another campaign and a file only a note or page may open: all are
// answered alike so a probe learns nothing.
const (
	TokenMediaMissing TokenMediaKind = iota
	TokenMediaPicture
	TokenMediaLoop
)

// TokenMediaKinds tells a picture from a token loop. It is implemented by the
// adapter over the media service that already verifies page pictures, kept as
// its own small interface so this package does not import the media plugin.
type TokenMediaKinds interface {
	TokenMediaKind(ctx context.Context, mediaID, campaignID string) (TokenMediaKind, error)
}

// checkTokenFields judges the token keys an incoming write carries, against
// the page as stored. Only keys the write carries are looked at (an absent key
// preserves), and only those whose value changed, so a stale value a client
// echoes back never blocks saving something else. incoming is the map being
// written (a patch or a whole replacement); token_framing in it is replaced by
// its normalised form.
//
// A media key must hold a bare media id (or be cleared). token_loop must name
// a loop of this campaign; token_image, framed_image and token_source must name a picture of
// this campaign (not a loop, audio, a trashed file or another campaign's).
// A write that names a loop while the media check is not wired is refused:
// without it a picture key could be pointed at a video.
func (s *entityService) checkTokenFields(ctx context.Context, e *Entity, oldData, incoming map[string]any) error {
	if e == nil || len(incoming) == 0 {
		return nil
	}
	// The mount mark rides along every token write door, so it is judged here.
	if err := checkRideable(incoming); err != nil {
		return err
	}
	dropStaleTokenLoop(oldData, incoming)
	kinds, _ := s.mediaVerifier.(TokenMediaKinds)
	for key := range tokenFieldKeys {
		v, carried := incoming[key]
		if !carried || (v == nil && oldData[key] == nil) {
			continue
		}
		if key != TokenFramingFieldKey && key != TokenLooksFieldKey && key != TokenEffectsFieldKey && fieldText(v) == fieldText(oldData[key]) {
			continue
		}
		switch key {
		case TokenMotionFieldKey:
			if err := checkTokenMotion(v); err != nil {
				return err
			}
		case TokenEffectsFieldKey:
			norm, err := normaliseTokenEffects(v)
			if err != nil {
				return err
			}
			incoming[key] = norm
		case TokenLooksFieldKey:
			if v != nil && sameJSON(v, oldData[key]) {
				continue
			}
			norm, ids, err := normaliseTokenLooks(v)
			if err != nil {
				return err
			}
			if norm == nil {
				incoming[key] = nil
			} else {
				incoming[key] = norm
			}
			for _, id := range ids {
				if kinds == nil {
					continue
				}
				kind, err := kinds.TokenMediaKind(ctx, id, e.CampaignID)
				if err != nil {
					return apperror.NewInternal(fmt.Errorf("verifying token media: %w", err))
				}
				if kind != TokenMediaPicture {
					return apperror.NewBadRequest(fmt.Sprintf("%q takes pictures of this campaign", key))
				}
			}
		case TokenFramingFieldKey:
			if v != nil && sameJSON(v, oldData[key]) {
				continue
			}
			norm, err := NormaliseTokenFraming(v)
			if err != nil {
				return err
			}
			incoming[key] = norm
		default:
			id, err := checkTokenMediaID(key, v)
			if err != nil {
				return err
			}
			if id == "" {
				continue
			}
			if kinds == nil {
				if key == TokenLoopFieldKey {
					return apperror.NewBadRequest(fmt.Sprintf("%q cannot be checked right now", key))
				}
				continue
			}
			kind, err := kinds.TokenMediaKind(ctx, id, e.CampaignID)
			if err != nil {
				return apperror.NewInternal(fmt.Errorf("verifying token media: %w", err))
			}
			switch {
			case key == TokenLoopFieldKey && kind != TokenMediaLoop:
				return apperror.NewBadRequest(fmt.Sprintf("%q takes a moving token made for this campaign", key))
			case (key == FramedImageFieldKey || key == TokenFieldKey || key == TokenSourceFieldKey) && kind != TokenMediaPicture:
				// A changed value only: audio, a trashed file, another
				// campaign's file and a moving token are all "missing" or
				// "loop" here, and none is a picture of this campaign.
				return apperror.NewBadRequest(fmt.Sprintf("%q takes a picture of this campaign", key))
			}
		}
	}
	return nil
}

// dropStaleTokenLoop clears the moving token when a write changes the still
// token without bringing a loop of its own: the old loop was made from the
// old picture, and Foundry plays the loop whenever motion is "moving", so it
// would keep showing a token the page no longer has. The token maker already
// writes all of these together; this keeps every other writer (the
// Attributes form, the sync API, an AI change) to the same rule.
func dropStaleTokenLoop(oldData, incoming map[string]any) {
	v, carried := incoming[TokenFieldKey]
	if !carried || fieldText(v) == fieldText(oldData[TokenFieldKey]) {
		return
	}
	if _, loopCarried := incoming[TokenLoopFieldKey]; loopCarried {
		return
	}
	if fieldText(oldData[TokenLoopFieldKey]) == "" && fieldText(oldData[TokenMotionFieldKey]) != TokenMotionMoving {
		return
	}
	incoming[TokenLoopFieldKey] = nil
	incoming[TokenMotionFieldKey] = TokenMotionStill
}

// sameJSON reports whether two stored values serialize identically, which is
// how an echoed-back token_framing is told from a changed one.
func sameJSON(a, b any) bool {
	if b == nil {
		return false
	}
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && string(x) == string(y)
}

// checkTokenMediaID checks a media key's value: nil or "" clears it, anything
// else is one bare media id, the form the token maker saves and the hover card
// and Foundry module read. It returns the id ("" when cleared).
func checkTokenMediaID(key string, v any) (string, error) {
	if v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", apperror.NewBadRequest(fmt.Sprintf("%q takes an uploaded file", key))
	}
	if s == "" {
		return "", nil
	}
	if len(s) != 36 {
		return "", apperror.NewBadRequest(fmt.Sprintf("%q takes an uploaded file", key))
	}
	if id, err := uuid.Parse(s); err != nil || id.String() != s {
		return "", apperror.NewBadRequest(fmt.Sprintf("%q takes an uploaded file", key))
	}
	return s, nil
}

// checkTokenMotion accepts null (which clears the choice, so the token is
// still) or exactly "moving" or "still".
func checkTokenMotion(v any) error {
	if v == nil {
		return nil
	}
	if s, ok := v.(string); ok && (s == TokenMotionMoving || s == TokenMotionStill) {
		return nil
	}
	return apperror.NewBadRequest(fmt.Sprintf("%q is %q or %q", TokenMotionFieldKey, TokenMotionMoving, TokenMotionStill))
}

// checkOwnerTokenField is the format check a claimed owner's write of one
// token key gets at the door. The media rules (same campaign, loop or picture)
// are the service's, applied to every writer.
func checkOwnerTokenField(key string, v any) error {
	switch key {
	case TokenMotionFieldKey:
		return checkTokenMotion(v)
	case TokenFramingFieldKey:
		_, err := NormaliseTokenFraming(v)
		return err
	case TokenLooksFieldKey:
		_, _, err := normaliseTokenLooks(v)
		return err
	case TokenEffectsFieldKey:
		_, err := normaliseTokenEffects(v)
		return err
	default:
		_, err := checkTokenMediaID(key, v)
		return err
	}
}

var framingColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// framingMaxString bounds a framing word (a frame's name); framingMaxNumber
// bounds a coordinate, which is a pixel position or a scale, never large.
const (
	framingMaxString = 40
	framingMaxNumber = 1e6
)

// NormaliseTokenFraming checks a token_framing value and returns it as the
// object that is stored: version 1, known keys only, numbers finite and
// bounded, colours "#rrggbb" or empty, shape and aspect from their lists.
// nil clears. The whole value may serialize to at most 2 KB as sent.
func NormaliseTokenFraming(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	bad := func(why string) error {
		return apperror.NewBadRequest(fmt.Sprintf("%q is not a valid framing: %s", TokenFramingFieldKey, why))
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, bad("it must be an object")
	}
	raw, err := json.Marshal(m)
	if err != nil || len(raw) > maxTokenFramingBytes {
		return nil, bad(fmt.Sprintf("it must be under %d bytes", maxTokenFramingBytes))
	}
	if n, ok := framingNumber(m["v"]); !ok || n != 1 {
		return nil, bad("v must be 1")
	}
	out := map[string]any{"v": float64(1)}
	if err := normaliseFramingLook(m, out, true, bad); err != nil {
		return nil, err
	}
	if p, has := m["picture"]; has && p != nil {
		pm, ok := p.(map[string]any)
		if !ok {
			return nil, bad("picture must be an object")
		}
		pout := map[string]any{}
		if err := normaliseFramingLook(pm, pout, false, bad); err != nil {
			return nil, err
		}
		if a, has := pm["aspect"]; has {
			s, _ := a.(string)
			if s != "portrait" && s != "square" && s != "wide" {
				return nil, bad("aspect is portrait, square or wide")
			}
			pout["aspect"] = s
		}
		out["picture"] = pout
	}
	return out, nil
}

// normaliseFramingLook copies the keys the token and the picture share (frame,
// colour, place), plus the token's own shape and flip when isToken.
func normaliseFramingLook(in, out map[string]any, isToken bool, bad func(string) error) error {
	if f, has := in["frame"]; has {
		s, ok := f.(string)
		if !ok || s == "" || utf8.RuneCountInString(s) > framingMaxString || strings.ContainsAny(s, "\x00\r\n\t") {
			return bad("frame is a short name")
		}
		out["frame"] = s
	}
	if c, has := in["colour"]; has {
		s, ok := c.(string)
		if !ok || (s != "" && !framingColour.MatchString(s)) {
			return bad("colour is empty or #rrggbb")
		}
		out["colour"] = strings.ToLower(s)
	}
	if isToken {
		if sh, has := in["shape"]; has {
			s, _ := sh.(string)
			if s != "round" && s != "square" {
				return bad("shape is round or square")
			}
			out["shape"] = s
		}
		if fl, has := in["flip"]; has {
			b, ok := fl.(bool)
			if !ok {
				return bad("flip is true or false")
			}
			out["flip"] = b
		}
	}
	if pl, has := in["place"]; has && pl != nil {
		pm, ok := pl.(map[string]any)
		if !ok {
			return bad("place must be an object")
		}
		place := map[string]any{}
		for _, part := range []struct {
			key  string
			nums []string
		}{{"img", []string{"x", "y", "s"}}, {"fr", []string{"x", "y", "w", "h"}}} {
			sub, has := pm[part.key]
			if !has {
				continue
			}
			sm, ok := sub.(map[string]any)
			if !ok {
				return bad("place." + part.key + " must be an object")
			}
			clean := map[string]any{}
			for _, k := range part.nums {
				n, ok := framingNumber(sm[k])
				if !ok {
					return bad("place." + part.key + "." + k + " must be a number")
				}
				clean[k] = n
			}
			place[part.key] = clean
		}
		out["place"] = place
	}
	return nil
}

// framingNumber reads a finite, bounded number from a decoded value.
func framingNumber(v any) (float64, bool) {
	var n float64
	switch x := v.(type) {
	case float64:
		n = x
	case float32:
		n = float64(x)
	case int:
		n = float64(x)
	case int64:
		n = float64(x)
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return 0, false
		}
		n = f
	default:
		return 0, false
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > framingMaxNumber {
		return 0, false
	}
	return n, true
}
