package app

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// companionFollowSource answers the entities plugin's CompanionFollowSource
// from the campaign's enabled game system. The system handler is built after
// the entities plugin, so it is set once wiring reaches it; until then no
// companion follows.
type companionFollowSource struct {
	sys atomic.Pointer[enabledManifestSource]
	// parsed caches each system's rules, one entry per system id, because
	// every page read asks. An entry remembers the manifest it was parsed
	// from, so a reloaded manifest replaces it instead of adding another.
	parsed sync.Map // system id -> parsedFollowRules
}

type parsedFollowRules struct {
	manifest *systems.SystemManifest
	rules    []entities.CompanionFollowRule
}

// setSystems wires the enabled-system lookup.
func (s *companionFollowSource) setSystems(sys enabledManifestSource) {
	s.sys.Store(&sys)
}

// CompanionFollowRules implements entities.CompanionFollowSource.
func (s *companionFollowSource) CompanionFollowRules(ctx context.Context, campaignID string) []entities.CompanionFollowRule {
	p := s.sys.Load()
	if p == nil {
		return nil
	}
	active := (*p).EnabledSystem(ctx, campaignID)
	if active == nil || active.Info() == nil {
		return nil
	}
	m := active.Info()
	if cached, ok := s.parsed.Load(m.ID); ok {
		if c := cached.(parsedFollowRules); c.manifest == m {
			return c.rules
		}
	}
	var out []entities.CompanionFollowRule
	for _, r := range m.CompanionFollowRules() {
		rule := entities.CompanionFollowRule{HeroClassField: r.HeroClassField, HeroClassValue: r.HeroClassValue}
		for _, c := range r.Copies {
			rule.Copies = append(rule.Copies, entities.CompanionFollowCopy{
				HeroField: c.HeroField, CompanionField: c.CompanionField, Half: c.Half,
			})
		}
		out = append(out, rule)
	}
	s.parsed.Store(m.ID, parsedFollowRules{manifest: m, rules: out})
	return out
}
