package records

import (
	"context"
	"fmt"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// MapAccessAPI is what the map access kind needs from the maps plugin, in this
// package's own types (adapted in app wiring).
type MapAccessAPI interface {
	// IsOwner reports whether userID owns the campaign; the map settings are
	// the owner's, as the map page's settings route requires.
	IsOwner(ctx context.Context, campaignID, userID string) (bool, error)
	ListMaps(ctx context.Context, campaignID string) ([]MapRef, error)
	// DrawWho is who may draw on the map now: "owners" or "scribes".
	DrawWho(ctx context.Context, campaignID, mapID string) (string, error)
	// SetDrawWho changes only that setting, through the map settings' own
	// save, so the stored other settings stay as they are.
	SetDrawWho(ctx context.Context, campaignID, mapID, who string) error
}

// MapAccessKind changes who may draw on a map, which any kind of map has
// (hex or square, with or without a picture).
type MapAccessKind struct{ Svc MapAccessAPI }

func (MapAccessKind) Name() string  { return "map-settings" }
func (MapAccessKind) Label() string { return "Map settings" }
func (MapAccessKind) Brief() string {
	return "map settings: who may draw on a map (owners only, or scribes too)"
}
func (MapAccessKind) Doc() string {
	return "Changes a setting of a map that exists, matched by `name` (only `action: update`; a new map is made with a `map` or `hex-map` block, and the party's movers on a hex map are `party_movers` there). Keys: `drawers` (`owners`: only the owner draws on the map; `scribes`: owners and scribes draw, which is what a new map allows). Only the owner's key, as on the map's settings; leaving `drawers` out changes nothing. Players never draw.\n\n```\n---\nkind: map-settings\naction: update\nname: Imix\ndrawers: owners\n---\n```"
}

// drawersFor reads `drawers`: the stored word, or why not.
func drawersFor(r Record) (string, string) {
	if !r.Has("drawers") {
		return "", "map settings need a key to change; the only one is `drawers`"
	}
	switch strings.ToLower(r.Str("drawers")) {
	case "owners", "owner":
		return "owners", ""
	case "scribes", "scribe", "owners and scribes":
		return "scribes", ""
	}
	return "", "drawers is owners, or scribes for owners and scribes"
}

// plan checks the row and finds its map and who draws there now.
func (k MapAccessKind) plan(ctx context.Context, campaignID string, a Actor, r Record) (MapRef, string, string, string) {
	// The map settings route asks for the campaign's owner, not a co-DM. The
	// role comes first: the owner's players-view key carries the owner's id
	// with a player's role and must not pass.
	if !a.CanAuthorDmOnly() || a.UserID == "" {
		return MapRef{}, "", "", "only the campaign's owner can change a map's settings"
	}
	owner, err := k.Svc.IsOwner(ctx, campaignID, a.UserID)
	if err != nil {
		return MapRef{}, "", "", "could not check who owns the campaign; try again in a moment"
	}
	if !owner {
		return MapRef{}, "", "", "only the campaign's owner can change a map's settings"
	}
	if r.Action != ActionUpdate {
		return MapRef{}, "", "", "map settings can only be changed (`action: update`) on a map that exists; make a map with a `map` or `hex-map` block"
	}
	if r.Name == "" {
		return MapRef{}, "", "", "map settings need the map's `name`"
	}
	want, bad := drawersFor(r)
	if bad != "" {
		return MapRef{}, "", "", bad
	}
	ms, err := k.Svc.ListMaps(ctx, campaignID)
	if err != nil {
		return MapRef{}, "", "", "could not read the maps"
	}
	var hits []MapRef
	for _, m := range ms {
		if m.CampaignID == campaignID && sameName(m.Name, r.Name) {
			hits = append(hits, m)
		}
	}
	switch len(hits) {
	case 0:
		return MapRef{}, "", "", fmt.Sprintf("no map called %s", quote(r.Name))
	case 1:
	default:
		return MapRef{}, "", "", fmt.Sprintf("more than one map is called %s", quote(r.Name))
	}
	have, err := k.Svc.DrawWho(ctx, campaignID, hits[0].ID)
	if err != nil {
		return MapRef{}, "", "", fmt.Sprintf("could not read the map %s", quote(r.Name))
	}
	return hits[0], want, have, ""
}

func (k MapAccessKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	m, want, have, bad := k.plan(ctx, campaignID, a, r)
	if bad != "" {
		return Plan{Error: bad}
	}
	if want == have {
		return Plan{Summary: "changes nothing on the " + m.Name + " map: drawing is already " + drawersWords(want)}
	}
	return Plan{Summary: "on the " + m.Name + " map, " + drawersWords(want)}
}

func drawersWords(who string) string {
	if who == "owners" {
		return "only owners draw"
	}
	return "owners and scribes draw"
}

func (k MapAccessKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	m, want, have, bad := k.plan(ctx, campaignID, a, r)
	if bad != "" {
		return apperror.NewBadRequest(bad)
	}
	if want == have {
		return nil
	}
	return k.Svc.SetDrawWho(ctx, campaignID, m.ID, want)
}

// Export lists nothing: a map's settings are read on the map page.
func (MapAccessKind) Export(context.Context, string, Actor) (string, error) { return "", nil }
