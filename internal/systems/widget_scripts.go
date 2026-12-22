package systems

import (
	"context"
	"fmt"
	"net/url"
	"slices"
)

// WidgetScripts says when a campaign page loads each of the game system's
// scripts.
type WidgetScripts struct {
	// Every lists the scripts every page loads, in order.
	Every []string
	// OnSight maps a widget to the scripts it needs, in load order.
	OnSight map[string][]string
	// With maps a Chronicle widget to the package widgets that add to it.
	With map[string][]string
}

// GetSystemWidgetScripts returns the scripts of the campaign's enabled game
// system, nil when it has none. Text renderers come first, because they define
// globals that widgets use.
func (h *SystemHandler) GetSystemWidgetScripts(ctx context.Context, campaignID string) *WidgetScripts {
	sys := h.resolveEnabledSystem(ctx, campaignID)
	if sys == nil {
		return nil
	}
	manifest := sys.Info()
	// A campaign's custom system serves no scripts (see WidgetScriptAPI).
	if len(manifest.TextRenderers)+len(manifest.Widgets) == 0 || Dir(manifest.ID) == "" {
		return nil
	}
	return widgetScripts(manifest, campaignID)
}

// widgetScripts sorts a manifest's scripts by when they load. URLs carry the
// package version, so an update changes them and no browser keeps an old copy
// (paired with the immutable cache in WidgetScriptAPI).
func widgetScripts(manifest *SystemManifest, campaignID string) *WidgetScripts {
	type script struct {
		slug, url string
		onSight   bool
	}
	scripts := make([]script, 0, len(manifest.TextRenderers)+len(manifest.Widgets))
	add := func(slug string, onSight bool) {
		scripts = append(scripts, script{slug, fmt.Sprintf("/campaigns/%s/systems/%s/widgets/%s.js?v=%s",
			campaignID, manifest.ID, slug, url.QueryEscape(manifest.Version)), onSight})
	}
	for _, tr := range manifest.TextRenderers {
		add(tr.Slug, tr.OnSight)
	}
	for i := range manifest.Widgets {
		add(manifest.Widgets[i].Slug, manifest.Widgets[i].OnSight)
	}

	out := &WidgetScripts{OnSight: map[string][]string{}, With: map[string][]string{}}
	for _, s := range scripts {
		if !s.onSight {
			out.Every = append(out.Every, s.url)
		}
	}
	for i := range manifest.Widgets {
		w := &manifest.Widgets[i]
		if !w.OnSight {
			continue
		}
		for _, s := range scripts {
			// A script every page loads is there already; asking again would run it twice.
			if s.onSight && (s.slug == w.Slug || slices.Contains(w.Needs, s.slug)) {
				out.OnSight[w.Slug] = append(out.OnSight[w.Slug], s.url)
			}
		}
		for _, host := range w.LoadsWith {
			out.With[host] = append(out.With[host], w.Slug)
		}
	}
	return out
}

// validateWidgetLoading checks the on_sight, needs and loads_with keys, so a
// misspelt slug fails the package instead of leaving a widget without a helper.
func validateWidgetLoading(m *SystemManifest) error {
	known := map[string]bool{}
	for _, tr := range m.TextRenderers {
		known[tr.Slug] = true
	}
	for i := range m.Widgets {
		known[m.Widgets[i].Slug] = true
	}
	for i := range m.Widgets {
		w := &m.Widgets[i]
		if !w.OnSight && len(w.Needs)+len(w.LoadsWith) > 0 {
			return fmt.Errorf("widget %d (%s): needs and loads_with only apply with on_sight", i, w.Slug)
		}
		for _, n := range w.Needs {
			if !known[n] {
				return fmt.Errorf("widget %d (%s): needs %q, which is not a widget or text renderer of this package", i, w.Slug, n)
			}
		}
		for _, n := range w.LoadsWith {
			if !slugPattern.MatchString(n) {
				return fmt.Errorf("widget %d (%s): loads_with %q is not a widget name", i, w.Slug, n)
			}
		}
	}
	return nil
}
