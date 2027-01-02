package app

// worldturn_adapters.go bridges the worldturn plugin to pages, trackers, the
// calendar, the DM Screen, game nights and the campaign export. The plugin
// owns the narrow interfaces, so it never imports another feature.

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/dmscreen"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
	"github.com/keyxmakerx/chronicle/internal/plugins/worldturn"
)

// worldTurnPages implements worldturn.Pages.
type worldTurnPages struct {
	svc   entities.EntityService
	cards entities.PageCards
}

func (a *worldTurnPages) Names(ctx context.Context, campaignID string, ids []string) (map[string]string, error) {
	cards, err := a.cards.InCampaign(ctx, campaignID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(cards))
	for id, c := range cards {
		out[id] = c.Name
	}
	return out, nil
}

// factionCategories are the category slugs offered before anything is typed.
var factionCategories = []string{"faction", "factions", "organization", "organizations"}

// worldTurnPicks is how many pages the picker lists at once.
const worldTurnPicks = 30

func (a *worldTurnPages) Find(ctx context.Context, campaignID, query string, v worldturn.Viewer) ([]worldturn.Page, error) {
	types, err := a.svc.GetEntityTypes(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	kind := map[int]string{}
	var wanted []int
	for _, t := range types {
		kind[t.ID] = t.Name
		if slices.Contains(factionCategories, strings.ToLower(t.Slug)) {
			wanted = append(wanted, t.ID)
		}
	}
	opts := entities.DefaultListOptions()
	opts.PerPage = worldTurnPicks
	var found []entities.Entity
	if query != "" {
		// The search refuses a single letter; it simply finds nothing yet.
		if len([]rune(query)) < 2 {
			return nil, nil
		}
		found, _, err = a.svc.Search(ctx, campaignID, query, 0, v.Role, v.UserID, opts)
		if err != nil {
			return nil, err
		}
	} else {
		for _, id := range wanted {
			list, _, err := a.svc.List(ctx, campaignID, id, v.Role, v.UserID, opts)
			if err != nil {
				return nil, err
			}
			found = append(found, list...)
		}
	}
	out := make([]worldturn.Page, 0, min(len(found), worldTurnPicks))
	for _, e := range found[:min(len(found), worldTurnPicks)] {
		out = append(out, worldturn.Page{ID: e.ID, Name: e.Name, Kind: kind[e.EntityTypeID]})
	}
	return out, nil
}

// worldTurnClocks implements worldturn.Clocks over the trackers service.
type worldTurnClocks struct{ svc trackers.Service }

// kindRef marks a tracker its kind puts on every page and nobody has changed
// yet: it has no id of its own until its first line.
const kindRef = "kind:"

func turnTrackerViewer(v worldturn.Viewer) trackers.Viewer {
	return trackers.Viewer{UserID: v.UserID, VisibilityRole: v.Role, Director: v.Director}
}

func (a *worldTurnClocks) On(ctx context.Context, campaignID, entityID string, v worldturn.Viewer) ([]worldturn.Clock, error) {
	page, err := a.svc.Page(ctx, campaignID, entityID, turnTrackerViewer(v))
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]worldturn.Clock, 0, len(page.Trackers))
	for _, t := range page.Trackers {
		out = append(out, clockFrom(t))
	}
	return out, nil
}

func clockFrom(t trackers.TrackerView) worldturn.Clock {
	c := worldturn.Clock{Ref: t.ID, Name: t.Name, Value: t.Value, Shown: t.Visibility != trackers.SeeDirectors && !t.LayoutKeeps}
	if t.KindID != "" {
		c.Was = kindRef + t.KindID
	}
	if c.Ref == "" {
		c.Ref = c.Was
	}
	if t.Min != nil {
		c.Min = *t.Min
	}
	if t.Max != nil {
		c.Max, c.Bounded = *t.Max, true
	}
	if t.Shape == trackers.ShapeSteps {
		c.Min, c.Max, c.Bounded = 0, len(t.Steps)-1, len(t.Steps) > 0
		if n := t.Value + 1; n < len(t.Steps) {
			c.NextAt, c.NextText = n, t.Steps[n].Text
		}
		return c
	}
	for _, b := range t.Bands {
		if b.At > t.Value && (c.NextText == "" || b.At < c.NextAt) {
			c.NextAt, c.NextText = b.At, b.Text
		}
	}
	return c
}

func (a *worldTurnClocks) Tick(ctx context.Context, campaignID, entityID, ref, note string, v worldturn.Viewer) (int64, error) {
	in := trackers.LogInput{TrackerID: ref, Op: "add", Amount: 1, Note: note}
	if id, ok := strings.CutPrefix(ref, kindRef); ok {
		in.TrackerID, in.KindID = "", id
	}
	t, err := a.svc.Log(ctx, campaignID, entityID, turnTrackerViewer(v), in)
	if err != nil {
		return 0, err
	}
	var last int64
	for _, e := range t.Log {
		last = max(last, e.ID)
	}
	return last, nil
}

func (a *worldTurnClocks) Untick(ctx context.Context, campaignID string, entryID int64, v worldturn.Viewer) error {
	_, err := a.svc.Strike(ctx, campaignID, entryID, true, turnTrackerViewer(v))
	return err
}

// worldTurnDay implements worldturn.GameDay over the default calendar.
type worldTurnDay struct{ svc calendar.CalendarService }

func (a *worldTurnDay) Today(ctx context.Context, campaignID string, v worldturn.Viewer) (string, error) {
	cal, err := a.svc.GetDefaultCalendarForViewer(ctx, campaignID, permissions.RequestViewer(v.Role, v.UserID))
	if err != nil {
		if isNotFound(err) {
			return "", nil
		}
		return "", err
	}
	return cal.FullDateLabel(), nil
}

// worldTurnSwitch implements worldturn.Switch.
type worldTurnSwitch struct{ addons addons.AddonService }

func (a *worldTurnSwitch) On(ctx context.Context, campaignID string) (bool, error) {
	return a.addons.IsEnabledForCampaign(ctx, campaignID, worldturn.AddonSlug)
}

// worldTurnBridge joins the DM Screen and the game nights to the world turn.
// svc is set once its plugin is built, after both of them.
type worldTurnBridge struct{ svc worldturn.Service }

func (a *worldTurnBridge) WorldTurnSection(ctx context.Context, campaignID string, v dmscreen.Viewer) (templ.Component, string, int, bool, error) {
	if a.svc == nil {
		return nil, "", 0, false, nil
	}
	view, on, err := a.svc.Screen(ctx, campaignID, worldturn.Viewer{UserID: v.UserID, Role: v.Role, Director: v.IsOwner()})
	if err != nil || !on {
		return nil, "", 0, false, err
	}
	return worldturn.Screen(view), view.Summary(), view.Waiting(), true, nil
}

func (a *worldTurnBridge) DayPassed(ctx context.Context, campaignID string) error {
	return a.pass(ctx, campaignID, worldturn.CauseDay)
}

// NightPlayed implements sessions.NightPlayedListener.
func (a *worldTurnBridge) NightPlayed(ctx context.Context, campaignID string) error {
	return a.pass(ctx, campaignID, worldturn.CauseNight)
}

func (a *worldTurnBridge) pass(ctx context.Context, campaignID, cause string) error {
	if a.svc == nil {
		return nil
	}
	return a.svc.TimePassed(ctx, campaignID, cause)
}

// worldTurnExport implements campaigns.WorldTurnExporter.
type worldTurnExport struct{ svc worldturn.Service }

func (a *worldTurnExport) ExportWorldTurn(ctx context.Context, campaignID string) (json.RawMessage, error) {
	doc, err := a.svc.Export(ctx, campaignID)
	if err != nil || doc == nil {
		return nil, err
	}
	return json.Marshal(doc)
}

// worldTurnImport implements campaigns.WorldTurnImporter.
type worldTurnImport struct{ svc worldturn.Service }

func (a *worldTurnImport) ImportWorldTurn(ctx context.Context, campaignID string, data json.RawMessage, idMap *campaigns.IDMap, report *campaigns.ImportReport) error {
	var doc worldturn.Archive
	if err := json.Unmarshal(data, &doc); err != nil {
		return apperror.NewBadRequest(fmt.Sprintf("the %s part is not readable", campaigns.SectionWorldTurn))
	}
	left, err := a.svc.Import(ctx, campaignID, &doc, func(id string) (string, bool) { n, ok := idMap.EntityIDs[id]; return n, ok })
	for _, line := range left {
		report.Fail(campaigns.SectionWorldTurn, campaigns.KindFaction, "", line)
	}
	return err
}
