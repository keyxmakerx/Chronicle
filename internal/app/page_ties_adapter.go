package app

import (
	"context"
	"time"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/maps"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
)

// pageTiesAdapter reads what other plugins tie a page to. Each answer comes
// from the reader that plugin's own block uses, for the same viewer, so
// nothing is told here that the page couldn't already show them. An app the
// campaign has turned off ties nothing.
type pageTiesAdapter struct {
	addons addonChecker
	pages  interface {
		FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)
	}
	rels interface {
		FirstPaint(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string, withTypes bool) ([]relations.Relation, any, error)
	}
	maps interface {
		WhereIs(ctx context.Context, campaignID, entityID string, role int, userID string) (*maps.WhereLadder, error)
	}
	sightings interface {
		SightingsFor(ctx context.Context, campaignID, entityID string, v permissions.Viewer) (*sessions.Sightings, error)
	}
	nights interface {
		NextGameNight(ctx context.Context, campaignID string, now time.Time) (*sessions.NextNight, error)
		ListSessionEntities(ctx context.Context, sessionID string) ([]sessions.SessionEntity, error)
	}
	answers interface {
		DeclinedOn(ctx context.Context, sessionID, date, userID string) (bool, error)
	}
}

func (a *pageTiesAdapter) TiedPages(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string) ([]entities.TiedPage, error) {
	rels, _, err := a.rels.FirstPaint(ctx, cc, entityID, userID, false)
	if err != nil {
		return nil, err
	}
	out := make([]entities.TiedPage, 0, len(rels))
	ids := make([]string, 0, len(rels))
	for _, r := range rels {
		out = append(out, entities.TiedPage{Label: r.RelationType, ID: r.TargetEntityID, Name: r.TargetEntityName, DmOnly: r.DmOnly})
		ids = append(ids, r.TargetEntityID)
	}
	// A link to a page players can't open is the DM team's alone, whatever
	// the link itself says.
	if len(ids) > 0 && cc.VisibilityRole() > int(campaigns.RolePlayer) {
		seen, err := a.pages.FilterViewableEntityIDs(ctx, cc.Campaign.ID, ids, int(campaigns.RolePlayer), "")
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i].DmOnly = out[i].DmOnly || !seen[out[i].ID]
		}
	}
	return out, nil
}

func (a *pageTiesAdapter) TiedMaps(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string) ([]entities.TiedMap, error) {
	if on, err := a.addons.IsEnabledForCampaign(ctx, cc.Campaign.ID, "maps"); err != nil || !on {
		return nil, err
	}
	ladder, err := a.maps.WhereIs(ctx, cc.Campaign.ID, entityID, cc.VisibilityRole(), userID)
	if err != nil || ladder == nil {
		return nil, err
	}
	// Only the maps the page itself is pinned on: the first step, not the
	// larger maps that one sits in.
	var out []entities.TiedMap
	if len(ladder.Steps) > 0 {
		s := ladder.Steps[0]
		out = append(out, entities.TiedMap{ID: s.Map.ID, Name: s.Map.Name, DmOnly: s.DMOnly})
	}
	for _, m := range ladder.Also {
		out = append(out, entities.TiedMap{ID: m.Map.ID, Name: m.Map.Name, DmOnly: m.DMOnly})
	}
	return out, nil
}

func (a *pageTiesAdapter) TiedNights(ctx context.Context, cc *campaigns.CampaignContext, entityID, userID string, now time.Time) (last, next *entities.TiedNight, err error) {
	// Game nights are for the people in the campaign.
	if cc.MemberRole < campaigns.RolePlayer {
		return nil, nil, nil
	}
	if on, err := a.addons.IsEnabledForCampaign(ctx, cc.Campaign.ID, sessions.SessionsAddonSlug); err != nil || !on {
		return nil, nil, err
	}
	seen, err := a.sightings.SightingsFor(ctx, cc.Campaign.ID, entityID, permissions.RequestViewer(cc.VisibilityRole(), userID))
	if err != nil {
		return nil, nil, err
	}
	today := now.Format("2006-01-02")
	// Newest first, and a night still to come may already be linked.
	for _, s := range seen.Seen {
		if s.Date == "" || s.Date > today {
			continue
		}
		last = &entities.TiedNight{ID: s.SessionID, Name: s.SessionName, Date: s.Date, Away: cc.CanAuthorDmOnly()}
		if !last.Away {
			if last.Away, err = a.answers.DeclinedOn(ctx, s.SessionID, s.Date, userID); err != nil {
				return last, nil, err
			}
		}
		break
	}
	coming, err := a.nights.NextGameNight(ctx, cc.Campaign.ID, now)
	if err != nil || coming == nil {
		return last, nil, err
	}
	linked, err := a.nights.ListSessionEntities(ctx, coming.SessionID)
	if err != nil {
		return last, nil, err
	}
	for _, l := range linked {
		if l.EntityID == entityID {
			next = &entities.TiedNight{ID: coming.SessionID, Name: coming.Name, Date: coming.Date}
			break
		}
	}
	return last, next, nil
}

// registerFitsInBlock registers "How it fits in": one page's links, map pins,
// quests and nights as a sentence. It has no settings and one per page.
func registerFitsInBlock(blockRegistry *entities.BlockRegistry, h *entities.Handler) {
	blockRegistry.Register(entities.BlockMeta{
		Type: entities.BlockFitsIn, Label: "How it fits in", Icon: "fa-quote-left", Picture: entities.PictureLines,
		Description: "A sentence that writes itself: what this page is linked to, its maps, its quests and when the party was last here",
		Contexts:    []string{"template"},
		TileSizes:   []string{"4x1", "2x1", "2x2"},
		Singleton:   true,
	}, func(rc entities.BlockRenderContext) templ.Component { return h.FitsInBlock(rc) })
}
