package records

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// RoadAPI is what a map road needs from the maps plugin, in this package's
// own types (adapted in app wiring). Every call goes through the drawing
// service, so the map's "who can draw" rule, edit-own for Scribes and hidden
// roads apply exactly as on the map page.
type RoadAPI interface {
	// ListRoads is the roads on a map the actor may see.
	ListRoads(ctx context.Context, mapID string, a Actor) ([]RoadRef, error)
	CreateRoad(ctx context.Context, mapID string, a Actor, in RoadInput) error
	// UpdateRoad changes only the fields set on in.
	UpdateRoad(ctx context.Context, mapID, roadID string, a Actor, in RoadInput) error
	DeleteRoad(ctx context.Context, mapID, roadID string, a Actor) error
}

// RoadRef is a road as listed: its drawing id, kind (road, trail,
// river_route, sea_lane), name, stops in map percent and whether it is
// hidden from players.
type RoadRef struct {
	ID, Kind, Name string
	Stops          []SketchPoint
	DMOnly         bool
}

// RoadInput is a road's fields; on update a nil field is left as it is.
type RoadInput struct {
	Kind, Name, Visibility *string
	Stops                  []SketchPoint
}

// roadKinds maps what the AI may write to the stored kind.
var roadKinds = map[string]string{
	"road": "road", "trail": "trail", "path": "trail",
	"river route": "river_route", "river_route": "river_route", "river": "river_route",
	"sea lane": "sea_lane", "sea_lane": "sea_lane", "sea route": "sea_lane",
}

// roadKindWords is how each stored kind is said back.
var roadKindWords = map[string]string{"road": "road", "trail": "trail", "river_route": "river route", "sea_lane": "sea lane"}

// The road limits, mirroring MinRoadStops, MaxRoadStops and MaxRoadNameRunes
// in the maps plugin (drawing_road.go), so a review never promises what the
// server will refuse.
const (
	minRoadStops = 2
	maxRoadStops = 100
	maxRoadName  = 80
)

// MapRoadKind draws, changes and removes roads through places on any map, the
// same records the map page's Road tool makes.
type MapRoadKind struct {
	Svc  RoadAPI
	Maps MapsAPI
}

func (MapRoadKind) Name() string  { return "road" }
func (MapRoadKind) Label() string { return "Map road" }
func (MapRoadKind) Doc() string {
	return "A road through places on a map, drawn as a smooth curve that passes through each stop, like the map page's Road tool. It works on any map, with or without hexes (on a hex map, roads painted on hexes are the `hex-map` kind's). Matched by `map` (the map's name) and `name` (the road's name). Keys: `kind_of_road` (road, trail, river route or sea lane; default road), `visibility` (`everyone` or `dm_only`, hidden from players), `rename_to`. The body lists the stops in order, one per line: a pin's name on that map (the road goes through the pin), or `x,y` in percent across and down the map (0 to 100). At least 2 stops, at most 100. On `action: update` a body replaces every stop and no body keeps them; `action: delete` removes the road. The map page works out its length from the map's scale and its days on foot, so do not write those. A road with no name cannot be changed here; name it on the map page first.\n\n```\n---\nkind: road\nmap: Grimvale\nname: King's Road\nkind_of_road: road\n---\nOakhold\nMillbrook\n62,40\nHarbor\n```"
}

// roadKindOf reads the road's kind from `kind_of_road` (the front matter's
// `kind` names the record) or `style`.
func roadKindOf(r Record) (string, bool, error) {
	raw := r.Str("kind_of_road")
	if raw == "" {
		raw = r.Str("style")
	}
	if raw == "" {
		return "", false, nil
	}
	k, ok := roadKinds[strings.ToLower(strings.TrimSpace(raw))]
	if !ok {
		return "", false, badRequestf("a road's kind is road, trail, river route or sea lane, not %s", quote(raw))
	}
	return k, true, nil
}

// roadStops reads the body's stops: pin names on the map, or x,y in percent.
// A pin name is matched as the map page names places; two pins with one name
// are refused, since the road could go through either.
func roadStops(body string, pins []PinRef) ([]SketchPoint, []string, error) {
	var out []SketchPoint
	var said []string
	for _, line := range strings.Split(body, "\n") {
		l := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if p, ok := parsePercentPoint(l); ok {
			out = append(out, p)
			said = append(said, fmt.Sprintf("%g,%g", p.X, p.Y))
			continue
		}
		var hit *PinRef
		for i := range pins {
			if sameName(pins[i].Name, l) {
				if hit != nil {
					return nil, nil, badRequestf("the map has more than one pin called %s; give that stop as x,y", quote(l))
				}
				hit = &pins[i]
			}
		}
		if hit == nil {
			return nil, nil, badRequestf("no pin called %s on this map; give that stop as x,y in percent", quote(l))
		}
		out = append(out, SketchPoint{X: round3(hit.X), Y: round3(hit.Y)})
		said = append(said, hit.Name)
	}
	// The server drops a stop repeated in a row; count as it will.
	kept := out[:0:0]
	for _, p := range out {
		if n := len(kept); n > 0 && math.Hypot(p.X-kept[n-1].X, p.Y-kept[n-1].Y) < 0.05 {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) < minRoadStops {
		return nil, nil, badRequestf("a road needs at least %d different stops", minRoadStops)
	}
	if len(out) > maxRoadStops {
		return nil, nil, badRequestf("a road has at most %d stops", maxRoadStops)
	}
	return out, said, nil
}

// parsePercentPoint reads "x,y" with both between 0 and 100.
func parsePercentPoint(s string) (SketchPoint, bool) {
	a, b, ok := strings.Cut(s, ",")
	if !ok {
		return SketchPoint{}, false
	}
	x, err1 := strconv.ParseFloat(strings.TrimSpace(a), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if err1 != nil || err2 != nil || x < 0 || x > 100 || y < 0 || y > 100 {
		return SketchPoint{}, false
	}
	return SketchPoint{X: round3(x), Y: round3(y)}, true
}

// roadTarget is everything a road record resolves to.
type roadTarget struct {
	m     *MapRef
	pins  []PinRef
	road  *RoadRef
	kind  string
	stops []SketchPoint
	said  []string
}

func (k MapRoadKind) resolve(ctx context.Context, campaignID string, a Actor, r Record) (roadTarget, error) {
	var t roadTarget
	if r.Name == "" || r.Str("map") == "" {
		return t, apperror.NewBadRequest("a road needs `map` and `name`")
	}
	if utf8.RuneCountInString(strings.TrimSpace(r.Name)) > maxRoadName || utf8.RuneCountInString(r.Str("rename_to")) > maxRoadName {
		return t, badRequestf("a road's name is at most %d characters", maxRoadName)
	}
	m, err := PinKind{Svc: k.Maps}.findMap(ctx, campaignID, r.Str("map"))
	if err != nil {
		return t, err
	}
	t.m = m
	kind, _, err := roadKindOf(r)
	if err != nil {
		return t, err
	}
	t.kind = kind
	vis := r.Visibility()
	if vis != "" && vis != "everyone" && vis != "dm_only" {
		return t, apperror.NewBadRequest("visibility must be everyone or dm_only")
	}
	if vis == "dm_only" && !a.CanAuthorDmOnly() {
		return t, apperror.NewBadRequest("only the owner or a co-DM can hide a road from players")
	}
	roads, err := k.Svc.ListRoads(ctx, m.ID, a)
	if err != nil {
		return t, badRequestf("could not read the roads on %s", m.Name)
	}
	for i := range roads {
		if sameName(roads[i].Name, r.Name) {
			if t.road != nil {
				return t, badRequestf("%s has more than one road called %s", m.Name, quote(r.Name))
			}
			t.road = &roads[i]
		}
	}
	if strings.TrimSpace(r.Body) != "" && r.Action != ActionDelete {
		pins, err := k.Maps.ListPins(ctx, campaignID, m.ID, a.Role, a.UserID)
		if err != nil {
			return t, badRequestf("could not read the pins on %s", m.Name)
		}
		t.pins = pins
		if t.stops, t.said, err = roadStops(r.Body, pins); err != nil {
			return t, err
		}
	}
	return t, nil
}

func (k MapRoadKind) Plan(ctx context.Context, campaignID string, a Actor, r Record) Plan {
	t, err := k.resolve(ctx, campaignID, a, r)
	if err != nil {
		return Plan{Error: planError(err)}
	}
	kindWord := roadKindWords[t.kind]
	switch r.Action {
	case ActionCreate:
		if t.stops == nil {
			return Plan{Error: "a new road needs its stops, one per line in the body"}
		}
		if kindWord == "" {
			kindWord = "road"
		}
		p := Plan{Summary: fmt.Sprintf("a %s on the %s map through %s", kindWord, t.m.Name, strings.Join(t.said, " → "))}
		if r.Visibility() == "dm_only" {
			p.Summary += ", hidden from players"
		}
		if t.road != nil {
			p.Warnings = append(p.Warnings, "A road with this name is already on this map; this adds another")
		}
		return p
	case ActionUpdate:
		if t.road == nil {
			return Plan{Error: "no road called " + quote(r.Name) + " on " + t.m.Name}
		}
		var parts []string
		if t.kind != "" && t.kind != t.road.Kind {
			parts = append(parts, "makes it a "+kindWord)
		}
		if to := r.Str("rename_to"); to != "" && to != t.road.Name {
			parts = append(parts, "renames it "+quote(to))
		}
		if t.stops != nil {
			parts = append(parts, "runs it through "+strings.Join(t.said, " → "))
		}
		if v := r.Visibility(); v != "" && (v == "dm_only") != t.road.DMOnly {
			if v == "dm_only" {
				parts = append(parts, "hides it from players")
			} else {
				parts = append(parts, "shows it to players")
			}
		}
		if len(parts) == 0 {
			return Plan{Summary: "changes nothing on " + quote(t.road.Name)}
		}
		return Plan{Summary: "on the " + t.m.Name + " map, " + strings.Join(parts, ", ")}
	default:
		if t.road == nil {
			return Plan{Error: "no road called " + quote(r.Name) + " on " + t.m.Name}
		}
		return Plan{Summary: "removes the road from the " + t.m.Name + " map"}
	}
}

func (k MapRoadKind) Apply(ctx context.Context, campaignID string, a Actor, r Record) error {
	if p := k.Plan(ctx, campaignID, a, r); p.Error != "" {
		return apperror.NewBadRequest(p.Error)
	}
	t, err := k.resolve(ctx, campaignID, a, r)
	if err != nil {
		return err
	}
	if r.Action != ActionCreate && t.road == nil {
		return apperror.NewBadRequest("it changed while you were reviewing; check it again")
	}
	if r.Action == ActionDelete {
		return k.Svc.DeleteRoad(ctx, t.m.ID, t.road.ID, a)
	}
	in := RoadInput{Stops: t.stops}
	if t.kind != "" {
		in.Kind = &t.kind
	}
	if v := r.Visibility(); v != "" {
		in.Visibility = &v
	}
	if r.Action == ActionCreate {
		name := strings.TrimSpace(r.Name)
		in.Name = &name
		if in.Kind == nil {
			road := "road"
			in.Kind = &road
		}
		return k.Svc.CreateRoad(ctx, t.m.ID, a, in)
	}
	if to := strings.TrimSpace(r.Str("rename_to")); to != "" {
		in.Name = &to
	}
	return k.Svc.UpdateRoad(ctx, t.m.ID, t.road.ID, a, in)
}

// roadsText is a map's roads for the lookup, as `road` blocks the AI can send
// back. A player never reads which roads are hidden; the list already leaves
// those out for them.
func roadsText(mapName string, roads []RoadRef, pins []PinRef, director bool) string {
	if len(roads) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n## Roads on %s (%d)\n\nEach as a `road` block; a stop on a pin is written as the pin's name.\n\n", mapName, len(roads))
	for _, rd := range roads {
		if rd.Name == "" {
			fmt.Fprintf(&b, "- An unnamed %s through %s (name it on the map page to change it here)\n", roadKindWords[rd.Kind], stopList(rd.Stops, pins))
			continue
		}
		b.WriteString("```\n---\nkind: road\nmap: " + mapName + "\nname: " + rd.Name + "\nkind_of_road: " + roadKindWords[rd.Kind] + "\n")
		if director && rd.DMOnly {
			b.WriteString("visibility: dm_only\n")
		}
		b.WriteString("---\n")
		for _, s := range rd.Stops {
			b.WriteString(stopWord(s, pins) + "\n")
		}
		b.WriteString("```\n")
	}
	return b.String()
}

// stopWord names a stop by the pin it sits on, or writes it as x,y.
func stopWord(s SketchPoint, pins []PinRef) string {
	for _, p := range pins {
		if round3(p.X) == s.X && round3(p.Y) == s.Y && p.Name != "" {
			return p.Name
		}
	}
	return fmt.Sprintf("%g,%g", s.X, s.Y)
}

// stopList is a road's stops as one line.
func stopList(stops []SketchPoint, pins []PinRef) string {
	words := make([]string, len(stops))
	for i, s := range stops {
		words[i] = stopWord(s, pins)
	}
	return strings.Join(words, " → ")
}

// Export writes every road the actor may see, map by map, as `road` blocks.
func (k MapRoadKind) Export(ctx context.Context, campaignID string, a Actor) (string, error) {
	ms, err := k.Maps.ListMaps(ctx, campaignID)
	if err != nil {
		return "", err
	}
	seen, err := k.Maps.SeenMaps(ctx, campaignID, a.Role, a.UserID)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for _, m := range ms {
		if m.CampaignID != campaignID || (seen != nil && !seen(m.ID)) {
			continue
		}
		roads, err := k.Svc.ListRoads(ctx, m.ID, a)
		if err != nil {
			return "", err
		}
		if len(roads) == 0 {
			continue
		}
		pins, err := k.Maps.ListPins(ctx, campaignID, m.ID, a.Role, a.UserID)
		if err != nil {
			return "", err
		}
		b.WriteString(roadsText(m.Name, roads, pins, a.CanAuthorDmOnly()))
	}
	return b.String(), nil
}
