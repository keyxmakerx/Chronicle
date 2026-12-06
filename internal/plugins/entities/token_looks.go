package entities

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// A player's looks for states: "while Lycanthrope is on me, my token is the
// wolf". Each look names a state (a transformation layer, by its preset or
// its name), a finished token picture, and what the Hero stage needs to
// reopen it. The token follows a look only while that state is on the page
// AND shown to the page's owner as a player, so a hidden state, or one only
// the Director sees, never changes a token anywhere.

// TokenLooksFieldKey holds the looks, a list of objects.
const TokenLooksFieldKey = "token_looks"

// Limits on the looks: a handful per hero, short words.
const (
	maxTokenLooks       = 8
	maxTokenLookState   = 120
	maxTokenLookName    = 60
	tokenLookNameStatus = "name:"
)

// TokenLook is one stored look.
type TokenLook struct {
	State      string
	Name       string
	TokenImage string
	Source     string
}

// TokenStateKey is how a look names a transformation layer: its preset when
// it came from one (so the look survives the layer being taken off and put on
// again), otherwise its name.
func TokenStateKey(source, name string) string {
	if s := strings.TrimSpace(source); s != "" {
		return s
	}
	return tokenLookNameStatus + strings.ToLower(strings.TrimSpace(name))
}

// TokenStates lists the states that may change a page's token: the layers on
// the page as its owner sees them when read as a plain player, newest first,
// as TokenStateKey values. It is implemented over the transformations plugin,
// kept as an interface so this package does not import it.
type TokenStates interface {
	VisibleTokenStates(ctx context.Context, campaignID, entityID, ownerUserID string) ([]string, error)
}

// SetTokenStates wires the states a token may follow.
func (s *entityService) SetTokenStates(ts TokenStates) { s.tokenStates = ts }

// normaliseTokenLooks checks a token_looks value and returns the stored form:
// nil or an empty list clears; otherwise at most maxTokenLooks objects, each
// with a state and a name, a token picture id and optionally the picture it
// was cut from and its framing. Media kinds are checked by the caller.
func normaliseTokenLooks(v any) ([]any, []string, error) {
	if v == nil {
		return nil, nil, nil
	}
	bad := func(why string) error {
		return apperror.NewBadRequest(fmt.Sprintf("%q is not valid: %s", TokenLooksFieldKey, why))
	}
	list, ok := v.([]any)
	if !ok {
		return nil, nil, bad("it must be a list")
	}
	if len(list) > maxTokenLooks {
		return nil, nil, bad(fmt.Sprintf("at most %d looks", maxTokenLooks))
	}
	out := make([]any, 0, len(list))
	var ids []string
	seen := map[string]bool{}
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, nil, bad("each look is an object")
		}
		state, _ := m["state"].(string)
		name, _ := m["name"].(string)
		state, name = strings.TrimSpace(state), strings.TrimSpace(name)
		if state == "" || utf8.RuneCountInString(state) > maxTokenLookState || strings.ContainsAny(state, "\x00\r\n\t") {
			return nil, nil, bad("each look names a state")
		}
		if name == "" || utf8.RuneCountInString(name) > maxTokenLookName || strings.ContainsAny(name, "\x00\r\n\t") {
			return nil, nil, bad("each look has a short name")
		}
		if seen[state] {
			return nil, nil, bad("one look per state")
		}
		seen[state] = true
		img, err := checkTokenMediaID(TokenLooksFieldKey, m["token_image"])
		if err != nil || img == "" {
			return nil, nil, bad("each look has a token picture")
		}
		look := map[string]any{"state": state, "name": name, "token_image": img}
		ids = append(ids, img)
		if src, has := m["token_source"]; has && src != nil {
			id, err := checkTokenMediaID(TokenLooksFieldKey, src)
			if err != nil {
				return nil, nil, err
			}
			if id != "" {
				look["token_source"] = id
				ids = append(ids, id)
			}
		}
		if fr, has := m["token_framing"]; has && fr != nil {
			norm, err := NormaliseTokenFraming(fr)
			if err != nil {
				return nil, nil, err
			}
			look["token_framing"] = norm
		}
		out = append(out, look)
	}
	if len(out) == 0 {
		return nil, nil, nil
	}
	return out, ids, nil
}

// NormaliseTokenLook checks one look on its own, for a reader that keeps the
// good looks of a list and drops the rest (an import).
func NormaliseTokenLook(look any) (map[string]any, error) {
	out, _, err := normaliseTokenLooks([]any{look})
	if err != nil {
		return nil, err
	}
	if len(out) != 1 {
		return nil, apperror.NewBadRequest("not a look")
	}
	m, _ := out[0].(map[string]any)
	return m, nil
}

// ReadTokenLooks reads stored looks, skipping anything malformed: a reader
// never fails a page over one bad entry.
func ReadTokenLooks(fields map[string]any) []TokenLook {
	list, _ := fields[TokenLooksFieldKey].([]any)
	out := make([]TokenLook, 0, len(list))
	for _, it := range list {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		l := TokenLook{}
		l.State, _ = m["state"].(string)
		l.Name, _ = m["name"].(string)
		l.TokenImage, _ = m["token_image"].(string)
		l.Source, _ = m["token_source"].(string)
		if l.State == "" || l.TokenImage == "" {
			continue
		}
		out = append(out, l)
	}
	return out
}

// ActiveTokenLook picks the look the token shows now: the newest visible
// state that has a look. states are newest first, as TokenStates gives them.
func ActiveTokenLook(fields map[string]any, states []string) (TokenLook, bool) {
	looks := ReadTokenLooks(fields)
	if len(looks) == 0 || len(states) == 0 {
		return TokenLook{}, false
	}
	byState := make(map[string]TokenLook, len(looks))
	for _, l := range looks {
		byState[l.State] = l
	}
	for _, s := range states {
		if l, ok := byState[s]; ok {
			return l, true
		}
	}
	return TokenLook{}, false
}

// ActiveTokenLookFor resolves the look for a page with the service's wired
// TokenStates. A page nobody claimed has no player to see a state, so it
// never changes; a failed lookup changes nothing either.
func (s *entityService) ActiveTokenLookFor(ctx context.Context, e *Entity, fields map[string]any) (TokenLook, bool) {
	if s.tokenStates == nil || e == nil || e.OwnerUserID == nil || *e.OwnerUserID == "" {
		return TokenLook{}, false
	}
	if len(ReadTokenLooks(fields)) == 0 {
		return TokenLook{}, false
	}
	states, err := s.tokenStates.VisibleTokenStates(ctx, e.CampaignID, e.ID, *e.OwnerUserID)
	if err != nil {
		return TokenLook{}, false
	}
	return ActiveTokenLook(fields, states)
}
