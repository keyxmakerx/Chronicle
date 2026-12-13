package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/plugins/audit"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/history"
	"github.com/keyxmakerx/chronicle/internal/plugins/history/historyschema"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/timeutil"
)

// historyDeps are the services the campaign history reads from or acts on.
// sheets may be nil when sheet history's schema is unhealthy.
type historyDeps struct {
	campaigns campaigns.CampaignService
	auth      auth.AuthService
	audit     audit.AuditService
	entities  entities.EntityService
	sheets    *entities.SheetHistoryService
	changes   syncapi.SyncChangeRepository
	ws        *wsRevokerHolder
	nights    sessions.NightEntryService
	settings  *campaigns.Handler
}

// wireHistory mounts Campaign settings › History, starts the game-night save
// points and settles any going-back a restart cut short. While its schema is
// unhealthy the page is left out and the gate stays open. It returns the
// history's AI part, nil while the schema is unhealthy.
func (a *App) wireHistory(d historyDeps) *history.AI {
	if !a.PluginHealth.IsHealthy(historyschema.SchemaSlug) {
		slog.Warn("campaign history schema degraded — save points and the History page are off")
		return nil
	}
	svc := history.NewService(a.DB, history.NewRepository(a.DB), a.CampaignPause,
		&historyHooks{rdb: a.Redis, ws: d.ws, changes: d.changes})
	svc.CleanUpAfterRestart(a.ShutdownCtx)

	h := history.NewHandler(svc,
		&historyActivity{audit: d.audit, sheets: d.sheets, entities: d.entities},
		&historyMembers{campaigns: d.campaigns})
	h.SetRecorder(historyRecorder{audit: d.audit})
	ai := history.NewAI(svc, historyRecorder{audit: d.audit})
	ai.SetMembers(&historyMembers{campaigns: d.campaigns})
	ai.SetMember(func(ctx context.Context, campaignID, userID string) (bool, error) {
		m, err := d.campaigns.GetMember(ctx, campaignID, userID)
		if err != nil {
			if apperror.SafeCode(err) == 404 {
				return false, nil
			}
			return false, err
		}
		return m != nil && m.Role >= campaigns.RolePlayer, nil
	})
	h.SetZone(func(ctx context.Context, userID string) *time.Location {
		u, err := d.auth.GetUser(ctx, userID)
		if err != nil || u == nil || u.Timezone == nil {
			return nil
		}
		return timeutil.LoadLocation(*u.Timezone)
	})
	history.RegisterRoutes(a.Echo, h, d.campaigns, d.auth)
	if d.settings != nil {
		d.settings.RegisterSettingsTab(history.DataSection)
	}

	if d.nights != nil {
		go svc.RunGameNightSaves(a.ShutdownCtx, func(ctx context.Context, from, to time.Time) ([]history.UpcomingNight, error) {
			starts, err := d.nights.NightsStarting(ctx, from, to)
			if err != nil {
				return nil, err
			}
			out := make([]history.UpcomingNight, 0, len(starts))
			for _, n := range starts {
				out = append(out, history.UpcomingNight{
					CampaignID: n.CampaignID, Name: n.Name, StartsAt: n.StartsAt,
					Occasion: n.SessionID + "@" + n.Date,
				})
			}
			return out, nil
		})
	}
	return ai
}

// historyRecorder logs save point actions in the campaign's activity log.
// A failed log entry never blocks the action, as everywhere else.
type historyRecorder struct{ audit audit.AuditService }

func (r historyRecorder) Record(ctx context.Context, campaignID, userID, action string, details map[string]any) {
	if err := r.audit.Log(ctx, &audit.AuditEntry{CampaignID: campaignID, UserID: userID, Action: action, Details: details}); err != nil {
		slog.Warn("history: could not log a save point action", slog.String("action", action), slog.Any("error", err))
	}
}

// historyHooks are the app-side steps around going back.
type historyHooks struct {
	rdb     *redis.Client
	ws      *wsRevokerHolder
	changes syncapi.SyncChangeRepository
}

func (h *historyHooks) Disconnect(campaignID string) { h.ws.RevokeCampaign(campaignID) }

// Resync marks a gap in the Foundry change feed, which makes a connected
// world reload everything from Chronicle instead of replaying changes.
func (h *historyHooks) Resync(ctx context.Context, campaignID string) error {
	return h.changes.MarkGap(ctx, campaignID)
}

// FlushCaches drops the same derived answers a restore drops: they are keyed
// by ids whose rows were just replaced.
func (h *historyHooks) FlushCaches(ctx context.Context) error {
	if h.rdb == nil {
		return nil
	}
	for _, pattern := range derivedCachePatterns {
		iter := h.rdb.Scan(ctx, 0, pattern, 200).Iterator()
		for key := range iter.Vals(ctx) {
			if err := h.rdb.Del(ctx, key).Err(); err != nil {
				return fmt.Errorf("clearing a cached answer: %w", err)
			}
		}
		if err := iter.Err(); err != nil {
			return fmt.Errorf("clearing cached answers: %w", err)
		}
	}
	return nil
}

// historyActivity lists recent changes from the activity log and sheet history.
type historyActivity struct {
	audit    audit.AuditService
	sheets   *entities.SheetHistoryService
	entities entities.EntityService
}

// auditAreas sorts the activity log's areas into the History page's tabs,
// keyed by each area's first action so no other plugin's name is spelled here.
var auditAreas = map[string]string{
	areaOf(audit.ActionEntityCreated): "page", areaOf(audit.ActionEntityTypeCreated): "page",
	areaOf(audit.ActionTagCreated): "page", areaOf(audit.ActionTrashRestored): "page",
	areaOf(audit.ActionCalendarCreated): "dates", areaOf(audit.ActionTimelineCreated): "dates",
	areaOf(audit.ActionMemberJoined): "people",
}

// areaOf is an action's area, the word before its first dot.
func areaOf(action string) string {
	area, _, _ := strings.Cut(action, ".")
	return area
}

func (s *historyActivity) Recent(ctx context.Context, campaignID string, viewer history.Viewer, limit int) ([]history.Activity, bool, error) {
	// canSee answers, once per page, whether the viewer may see it. A page
	// that cannot be read (deleted since) is shown only to the owner.
	seen := map[string]bool{}
	canSee := func(entityID string) bool {
		if viewer.Owner || entityID == "" {
			return true
		}
		ok, done := seen[entityID]
		if !done {
			access, err := s.entities.CheckEntityAccess(ctx, entityID, viewer.Role, viewer.UserID)
			ok = err == nil && access != nil && access.CanView
			seen[entityID] = ok
		}
		return ok
	}
	var out []history.Activity
	more := false
	read := 0
	for page := 1; read < limit; page++ {
		entries, total, err := s.audit.GetCampaignActivity(ctx, campaignID, page)
		if err != nil {
			return nil, false, err
		}
		read += len(entries)
		for _, e := range entries {
			if e.EntityID != "" && audit.Area(e) == areaOf(audit.ActionEntityCreated) && !canSee(e.EntityID) {
				continue
			}
			out = append(out, auditActivity(campaignID, e))
		}
		if len(entries) == 0 {
			break
		}
		if read >= limit {
			more = total > read
		}
	}
	if s.sheets != nil {
		rows, err := s.sheets.RecentInCampaign(ctx, campaignID, limit)
		if err != nil {
			return nil, false, err
		}
		more = more || len(rows) >= limit
		names := map[string]string{}
		for _, r := range rows {
			if !canSee(r.EntityID) {
				continue
			}
			if _, ok := names[r.EntityID]; !ok {
				names[r.EntityID] = ""
				if e, err := s.entities.GetByID(ctx, r.EntityID); err == nil && e != nil {
					names[r.EntityID] = e.Name
				}
			}
			out = append(out, sheetActivity(campaignID, r, names[r.EntityID]))
		}
	}
	return out, more, nil
}

func auditActivity(campaignID string, e audit.AuditEntry) history.Activity {
	words := audit.Words(e)
	if e.EntityName != "" {
		words += " " + e.EntityName
	}
	area := auditAreas[audit.Area(e)]
	if area == "" {
		area = "other"
	}
	a := history.Activity{At: e.CreatedAt, Who: e.UserName, Words: words, Area: area}
	if audit.Area(e) == areaOf(audit.ActionEntityCreated) && e.EntityID != "" && e.Action != audit.ActionEntityDeleted {
		a.Href, a.HrefWord = "/campaigns/"+campaignID+"/entities/"+e.EntityID, "Open"
	}
	return a
}

// sheetActivity words a sheet change and links it to the page's sheet
// history, where it can be undone one change at a time.
func sheetActivity(campaignID string, r entities.SheetHistoryEntry, name string) history.Activity {
	who := r.UserName
	if r.SourceKind == changesource.KindFoundry {
		who = "Foundry"
	}
	what := "a sheet"
	if name != "" {
		what = name + "’s sheet"
	}
	keys := make([]string, 0, len(r.Changes))
	for _, c := range r.Changes {
		keys = append(keys, c.Key)
	}
	words := "changed " + what
	if len(keys) > 0 && len(keys) <= 3 {
		words += ": " + strings.Join(keys, ", ")
	} else if len(keys) > 3 {
		words += fmt.Sprintf(": %d values", len(keys))
	}
	return history.Activity{
		At: r.UpdatedAt, Who: who, Words: words, Area: "sheet",
		Href:     "/campaigns/" + campaignID + "/entities/" + r.EntityID + "#sheet-history",
		HrefWord: "Undo…",
	}
}

// historyMembers lists the members the Director team can give the history to.
type historyMembers struct {
	campaigns campaigns.CampaignService
}

func (m *historyMembers) OtherMembers(ctx context.Context, campaignID string) ([]history.Member, error) {
	all, err := m.campaigns.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	var out []history.Member
	for _, mem := range all {
		if mem.Role >= campaigns.RoleOwner || mem.Role < campaigns.RolePlayer {
			continue
		}
		if co, err := m.campaigns.IsUserDmGranted(ctx, campaignID, mem.UserID); err != nil || co {
			continue
		}
		name := mem.DisplayName
		if name == "" {
			name = "A member"
		}
		out = append(out, history.Member{UserID: mem.UserID, Name: name})
	}
	return out, nil
}
