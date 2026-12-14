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
