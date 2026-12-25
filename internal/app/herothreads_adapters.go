package app

// herothreads_adapters.go bridges the herothreads plugin to pages, game nights,
// the DM Screen and the campaign export. The plugin owns the narrow
// interfaces, so it never imports another feature.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/herothreads"
	"github.com/keyxmakerx/chronicle/internal/plugins/mysteries"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// heroThreadPages implements herothreads.Pages on the mysteries' page reads.
type heroThreadPages struct {
	pages   mysteryPages
	members campaigns.CampaignService
}

func (a *heroThreadPages) Hero(ctx context.Context, campaignID, id string) (herothreads.Hero, bool, error) {
	e, err := a.pages.turn.svc.GetByID(ctx, id)
	if isNotFound(err) || err == nil && (e == nil || e.CampaignID != campaignID) {
		return herothreads.Hero{}, false, nil
	}
	if err != nil {
		return herothreads.Hero{}, false, err
	}
	h := herothreads.Hero{ID: e.ID, Playable: e.Playable}
	if e.OwnerUserID == nil || *e.OwnerUserID == "" {
		return h, true, nil
	}
	h.PlayerID = *e.OwnerUserID
	members, err := a.members.ListMembers(ctx, campaignID)
	if err != nil {
		return h, false, err
	}
	for _, m := range members {
		if m.UserID == h.PlayerID {
			h.PlayerName = m.DisplayName
		}
	}
	return h, true, nil
}

func (a *heroThreadPages) Openable(ctx context.Context, campaignID string, ids []string, v herothreads.Viewer) (map[string]string, error) {
	return a.pages.Openable(ctx, campaignID, ids, mysteries.Viewer(v))
}

func (a *heroThreadPages) Find(ctx context.Context, campaignID, query string, v herothreads.Viewer) ([]herothreads.Page, error) {
	list, err := a.pages.Find(ctx, campaignID, query, mysteries.Viewer(v))
	if err != nil {
		return nil, err
	}
	out := make([]herothreads.Page, 0, len(list))
	for _, p := range list {
		out = append(out, herothreads.Page(p))
	}
	return out, nil
}

// heroThreadNights implements herothreads.Nights.
type heroThreadNights struct{ nights sessions.NightRecords }

func (a *heroThreadNights) Played(ctx context.Context, campaignID string) ([]herothreads.PlayedNight, error) {
	list, err := a.nights.PlayedNights(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	out := make([]herothreads.PlayedNight, 0, len(list))
	for _, n := range list {
		out = append(out, herothreads.PlayedNight{Date: n.Date, Missed: n.Declined})
	}
	return out, nil
}

func (a *heroThreadNights) Planned(ctx context.Context, campaignID string, now time.Time) ([]herothreads.PlannedNight, error) {
	list, err := a.nights.PlannedNights(ctx, campaignID, now)
	if err != nil {
		return nil, err
	}
	out := make([]herothreads.PlannedNight, 0, len(list))
	found := false
	for _, n := range list {
		next := !found && !n.At.Before(now)
		found = found || next
		out = append(out, herothreads.PlannedNight{SessionID: n.SessionID, Date: n.Date, OneOff: !n.Recurring, Next: next})
	}
	return out, nil
}

func (a *heroThreadNights) LastSeen(ctx context.Context, campaignID string, ids []string) (map[string]string, error) {
	return a.nights.LastSeenAmong(ctx, campaignID, ids)
}

// heroThreadSwitch implements herothreads.Switch.
type heroThreadSwitch struct{ addons addons.AddonService }

func (a *heroThreadSwitch) On(ctx context.Context, campaignID string) (bool, error) {
	return a.addons.IsEnabledForCampaign(ctx, campaignID, herothreads.AddonSlug)
}

// heroThreadsBridge gives the party card each hero's threads. svc is set once
// its plugin is built, after the screen.
type heroThreadsBridge struct{ svc herothreads.Service }

func (a *heroThreadsBridge) HeroStories(ctx context.Context, campaignID string, v dmscreen.Viewer) (map[string]dmscreen.HeroStory, error) {
	if a.svc == nil {
		return nil, nil
	}
	heroes, on, err := a.svc.Party(ctx, campaignID, herothreads.Viewer{UserID: v.UserID, Role: v.Role, Director: v.IsOwner()})
	if err != nil || !on {
		return nil, err
	}
	out := make(map[string]dmscreen.HeroStory, len(heroes))
	for id, h := range heroes {
		out[id] = dmscreen.HeroStory{Folded: herothreads.PartyLine(h), Open: herothreads.PartyList(h)}
	}
	return out, nil
}

// registerStoryThreadsBlock registers "Story threads" for a hero's page. It
// draws only for the hero's player and the Directors; the service decides.
func registerStoryThreadsBlock(blockRegistry *entities.BlockRegistry, svc herothreads.Service) {
	blockRegistry.Register(entities.BlockMeta{
		Type: herothreads.PageBlockType, Label: "Story threads", Icon: "fa-feather", Picture: entities.PictureSteps,
		Description: "What this hero still wants, owes or fears. Only the hero's player and the DM team see it",
		Addon:       herothreads.AddonSlug, Contexts: []string{"template"},
		Singleton: true,
	}, func(rc entities.BlockRenderContext) templ.Component {
		if rc.CC == nil || rc.CC.Campaign == nil || rc.Entity == nil || rc.UserID == "" {
			return templ.NopComponent
		}
		mine, dm, ok, err := svc.OnPage(context.Background(), rc.CC.Campaign.ID, rc.Entity.ID, herothreads.ViewerOf(rc.CC, rc.UserID))
		if err != nil {
			slog.Error("hero threads: cannot read a hero's threads",
				slog.String("entity_id", rc.Entity.ID), slog.Any("error", err))
		}
		if err != nil || !ok {
			return templ.NopComponent
		}
		return herothreads.PageBlock(mine, dm)
	})
}

// heroThreadsExport implements campaigns.HeroThreadsExporter.
type heroThreadsExport struct{ svc herothreads.Service }

func (a *heroThreadsExport) ExportHeroThreads(ctx context.Context, campaignID string) (json.RawMessage, error) {
	doc, err := a.svc.Export(ctx, campaignID)
	if err != nil || doc == nil {
		return nil, err
	}
	return json.Marshal(doc)
}

// heroThreadsImport implements campaigns.HeroThreadsImporter.
type heroThreadsImport struct{ svc herothreads.Service }

func (a *heroThreadsImport) ImportHeroThreads(ctx context.Context, campaignID string, data json.RawMessage, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	var doc herothreads.Archive
	if err := json.Unmarshal(data, &doc); err != nil {
		return apperror.NewBadRequest(fmt.Sprintf("the %s part is not readable", campaigns.SectionHeroThreads))
	}
	left, err := a.svc.Import(ctx, campaignID, &doc, func(id string) (string, bool) { n, ok := idMap.EntityIDs[id]; return n, ok })
	for _, line := range left {
		report.Fail(campaigns.SectionHeroThreads, campaigns.KindHeroThread, "", line)
	}
	return err
}
