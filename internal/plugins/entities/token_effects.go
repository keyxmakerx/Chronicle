package entities

import (
	"encoding/json"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// TokenEffectsFieldKey holds the page's own looks for the conditions its
// abilities cause: an object of ability key to an object of condition to
// look, such as {"repent!": {"dazed": "halo"}}. The owner picks them on the
// Hero stage, the Director on a creature's. A hero's pick counts only when
// the campaign offers that look; the Foundry module checks that where it
// draws, so a look the Director stops offering stops showing without any
// page being rewritten.
const TokenEffectsFieldKey = "token_effects"

// maxTokenEffectAbilities bounds one page's abilities with looks: a hero or a
// creature has a few dozen abilities at most.
const maxTokenEffectAbilities = 80

// normaliseTokenEffects checks a token_effects value and returns the stored
// form, nil when it holds nothing (which clears the key).
func normaliseTokenEffects(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	bad := apperror.NewBadRequest(fmt.Sprintf("%q must be an object of abilities, each an object of condition to look", TokenEffectsFieldKey))
	m, ok := v.(map[string]any)
	if !ok {
		return nil, bad
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, bad
	}
	var typed map[string]map[string]string
	if err := json.Unmarshal(raw, &typed); err != nil {
		return nil, bad
	}
	norm, err := campaigns.NormaliseAbilityLooks(fmt.Sprintf("%q", TokenEffectsFieldKey), typed, maxTokenEffectAbilities)
	if err != nil {
		return nil, err
	}
	if norm == nil {
		return nil, nil
	}
	out := make(map[string]any, len(norm))
	for ab, picks := range norm {
		p := make(map[string]any, len(picks))
		for k, look := range picks {
			p[k] = look
		}
		out[ab] = p
	}
	return out, nil
}

// tokenEffectsOf reads a token_effects value as stored (or as sent, once
// normalised): ability key to look key to value; strings only, nil for
// anything else.
func tokenEffectsOf(v any) map[string]map[string]string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]map[string]string, len(m))
	for ab, raw := range m {
		picks, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		for k, look := range picks {
			if s, ok := look.(string); ok {
				if out[ab] == nil {
					out[ab] = map[string]string{}
				}
				out[ab][k] = s
			}
		}
	}
	return out
}

// CheckOwnerHeroStyles judges a claimed owner's write of token_effects:
// a style or shape they set must be one the campaign offers heroes
// (campaigns.CheckHeroStylePicks). Whose page it is was already checked by
// the owner door; a Director's or Scribe's write is not judged here, as
// their picks for a hero simply don't count while not offered. A patch that
// does not carry the key, or a value the format check will refuse anyway,
// passes here.
func CheckOwnerHeroStyles(looks *campaigns.EffectLooks, oldData, patch map[string]any) error {
	v, carried := patch[TokenEffectsFieldKey]
	if !carried || v == nil {
		return nil
	}
	norm, err := normaliseTokenEffects(v)
	if err != nil || norm == nil {
		return nil
	}
	return campaigns.CheckHeroStylePicks(looks, tokenEffectsOf(oldData[TokenEffectsFieldKey]), tokenEffectsOf(norm))
}
