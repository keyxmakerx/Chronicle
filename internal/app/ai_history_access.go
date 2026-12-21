package app

import "github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"

// History access sits right after save points: both are the History page's.
func init() {
	addAIKinds(216, func(d *aiDeps) []records.Kind {
		if d.HistoryAI == nil {
			return nil
		}
		return []records.Kind{d.HistoryAI.AccessKind()}
	})
}
