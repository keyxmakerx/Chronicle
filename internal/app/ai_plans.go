package app

// ai_plans.go gives the AI engine the Director's plans: mysteries, hero
// threads and the world turn. Each plugin keeps its own lookup and block.

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/herothreads"
	"github.com/keyxmakerx/chronicle/internal/plugins/mysteries"
	"github.com/keyxmakerx/chronicle/internal/plugins/worldturn"
)

// plansAI holds the three AI parts; each is nil while its plugin is degraded.
type plansAI struct {
	mysteryAI *mysteries.AI
	threadAI  *herothreads.AI
	turnAI    *worldturn.AI
}

func newPlansAI(d *aiDeps) plansAI {
	var out plansAI
	pages := aiPlanPages{aiLayerPages{pages: d.Entities}, d.PageCards}
	if d.Mysteries != nil {
		out.mysteryAI = mysteries.NewAI(d.Mysteries, pages)
	}
	if d.HeroThreads != nil {
		out.threadAI = herothreads.NewAI(d.HeroThreads, pages)
	}
	if d.WorldTurn != nil {
		out.turnAI = worldturn.NewAI(d.WorldTurn, pages)
	}
	return out
}

func (p plansAI) lookups() []aiplug.Lookup {
	var out []aiplug.Lookup
	if p.mysteryAI != nil {
		out = append(out, p.mysteryAI)
	}
	if p.threadAI != nil {
		out = append(out, p.threadAI)
	}
	if p.turnAI != nil {
		out = append(out, p.turnAI)
	}
	return out
}

func (p plansAI) kinds() []records.Kind {
	var out []records.Kind
	if p.mysteryAI != nil {
		out = append(out, p.mysteryAI)
	}
	if p.threadAI != nil {
		out = append(out, p.threadAI)
	}
	if p.turnAI != nil {
		out = append(out, p.turnAI)
	}
	return out
}

// The Director's plans follow the recipes and sit before crafting.
func init() {
	addAIKinds(187, func(d *aiDeps) []records.Kind { return d.kinds() })
}

// aiPlanPages is aiLayerPages that also names pages by id.
type aiPlanPages struct {
	aiLayerPages
	cards entities.PageCards
}

func (p aiPlanPages) Names(ctx context.Context, campaignID string, ids []string) (map[string]string, error) {
	return (&worldTurnPages{svc: p.pages, cards: p.cards}).Names(ctx, campaignID, ids)
}
