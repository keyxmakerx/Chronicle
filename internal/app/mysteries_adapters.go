package app

// mysteries_adapters.go bridges the mysteries plugin to pages, game nights,
// rumours, the DM Screen and the campaign export. The plugin owns the narrow
// interfaces, so it never imports another feature.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/mysteries"
	"github.com/keyxmakerx/chronicle/internal/plugins/rumours"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/worldturn"
)

// mysteryPages implements mysteries.Pages on the world turn's page reads.
type mysteryPages struct{ turn worldTurnPages }

func (a *mysteryPages) Names(ctx context.Context, campaignID string, ids []string) (map[string]string, error) {
	return a.turn.Names(ctx, campaignID, ids)
}

func (a *mysteryPages) Openable(ctx context.Context, campaignID string, ids []string, v mysteries.Viewer) (map[string]string, error) {
	may, err := a.turn.svc.FilterViewableEntityIDs(ctx, campaignID, ids, v.Role, v.UserID)
	if err != nil {
		return nil, err
	}
	var open []string
	for _, id := range ids {
		if may[id] {
			open = append(open, id)
		}
	}
	return a.turn.Names(ctx, campaignID, open)
}

func (a *mysteryPages) Find(ctx context.Context, campaignID, query string, v mysteries.Viewer) ([]mysteries.Page, error) {
	if query == "" {
		return nil, nil
	}
	list, err := a.turn.Find(ctx, campaignID, query, worldturn.Viewer{UserID: v.UserID, Role: v.Role, Director: v.Director})
	if err != nil {
		return nil, err
	}
	out := make([]mysteries.Page, 0, len(list))
	for _, p := range list {
		out = append(out, mysteries.Page(p))
	}
	return out, nil
}

// mysteryNights implements mysteries.Nights over the nights' records.
type mysteryNights struct{ seen sessions.SeenPages }

func (a *mysteryNights) Seen(ctx context.Context, campaignID string, ids []string) (map[string]bool, error) {
	return a.seen.SeenAmong(ctx, campaignID, ids)
}

// mysteryRumours implements mysteries.Rumours.
type mysteryRumours struct{ svc rumours.Service }

func (a *mysteryRumours) On(ctx context.Context, campaignID, entityID string, v mysteries.Viewer) ([]mysteries.Rumour, error) {
	view, err := a.svc.View(ctx, campaignID, entityID, rumours.Viewer{UserID: v.UserID, Role: v.Role})
	if err != nil {
		return nil, err
	}
	out := make([]mysteries.Rumour, 0, len(view.Rumours))
	for _, r := range view.Rumours {
		out = append(out, mysteries.Rumour{ID: r.ID, Quote: r.Quote})
	}
	return out, nil
}

// mysterySwitch implements mysteries.Switch.
type mysterySwitch struct{ addons addons.AddonService }

func (a *mysterySwitch) On(ctx context.Context, campaignID string) (bool, error) {
	return a.addons.IsEnabledForCampaign(ctx, campaignID, mysteries.AddonSlug)
}

// mysteriesBridge gives the DM Screen its Mysteries card. svc is set once its
// plugin is built, after the screen.
type mysteriesBridge struct{ svc mysteries.Service }

func (a *mysteriesBridge) MysteriesSection(ctx context.Context, campaignID string, v dmscreen.Viewer) (templ.Component, string, bool, error) {
	if a.svc == nil {
		return nil, "", false, nil
	}
	view, on, err := a.svc.Screen(ctx, campaignID, mysteries.Viewer{UserID: v.UserID, Role: v.Role, Director: v.IsOwner()})
	if err != nil || !on {
		return nil, "", false, err
	}
	return mysteries.Screen(view), view.Summary(), true, nil
}

// registerGivesAwayBlock registers "What this page gives away": the answers
// this page can reveal. It draws nothing for anyone but the owner and
// co-Directors; the service refuses them again.
func registerGivesAwayBlock(blockRegistry *entities.BlockRegistry, svc mysteries.Service) {
	blockRegistry.Register(entities.BlockMeta{
		Type: mysteries.PageBlockType, Label: "What this page gives away", Icon: "fa-magnifying-glass", Picture: entities.PictureSteps,
		Description: "Which answers to your mysteries the party can learn here. Only you see it",
		Addon:       mysteries.AddonSlug, Contexts: []string{"template"},
		Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.CC.Campaign == nil || rc.Entity == nil || !rc.CC.CanAuthorDmOnly() {
			return templ.NopComponent
		}
		view, on, err := svc.OnPage(context.Background(), rc.CC.Campaign.ID, rc.Entity.ID, mysteries.ViewerOf(rc.CC, rc.UserID))
		if err != nil {
			slog.Error("mysteries: cannot read what the page gives away",
				slog.String("entity_id", rc.Entity.ID), slog.Any("error", err))
			return templ.NopComponent
		}
		if !on {
			return templ.NopComponent
		}
		return mysteries.PageBlock(view)
	})
}

// mysteriesExport implements campaigns.MysteriesExporter.
type mysteriesExport struct{ svc mysteries.Service }

func (a *mysteriesExport) ExportMysteries(ctx context.Context, campaignID string) (json.RawMessage, error) {
	doc, err := a.svc.Export(ctx, campaignID)
	if err != nil || doc == nil {
		return nil, err
	}
	return json.Marshal(doc)
}

// mysteriesImport implements campaigns.MysteriesImporter.
type mysteriesImport struct{ svc mysteries.Service }

func (a *mysteriesImport) ImportMysteries(ctx context.Context, campaignID string, data json.RawMessage, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	var doc mysteries.Archive
	if err := json.Unmarshal(data, &doc); err != nil {
		return apperror.NewBadRequest(fmt.Sprintf("the %s part is not readable", campaigns.SectionMysteries))
	}
	left, err := a.svc.Import(ctx, campaignID, &doc, func(id string) (string, bool) { n, ok := idMap.EntityIDs[id]; return n, ok })
	for _, line := range left {
		report.Fail(campaigns.SectionMysteries, campaigns.KindMystery, "", line)
	}
	return err
}
