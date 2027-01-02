package aiexport

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
	"github.com/keyxmakerx/chronicle/internal/plugins/timeline"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
	"github.com/keyxmakerx/chronicle/internal/widgets/tags"
)

// Service is the top-level entry point. The app builds one at startup and
// the ai_workspace handler calls Generate on it. Dependencies are narrow
// interfaces (see interfaces.go) so the orchestrator is testable without a
// database.
type Service struct {
	Entities  EntityLister
	Notes     NoteLister
	Calendar  CalendarLister
	Sessions  SessionLister
	Timelines TimelineLister
	Relations RelationLister
	Tags      TagLister
	// EraVersions is optional: nil exports every page as its usual self.
	EraVersions EraVersionSource
	// Folders is optional: nil leaves out which folder a page sits in.
	Folders FolderNamer
	// RollTables is optional: nil writes each table roller by its table's id.
	RollTables RollTableNamer
	// Pages says which mentioned pages the player view may open. nil writes
	// every mention in a Safe export as "a hidden page".
	Pages PageFilter
}

// visiblePages is, for a Safe export, the pages mentioned in texts that the
// player view may open, from one batch check. A failed check leaves the map
// empty, so every mention is hidden rather than named wrongly.
func (s *Service) visiblePages(ctx context.Context, campaignID string, role int, ownerID string, opts Options, texts ...*string) map[string]bool {
	if opts.Privacy != PrivacyModeSafe || s.Pages == nil {
		return nil
	}
	var ids []string
	seen := map[string]bool{}
	for _, t := range texts {
		if t == nil {
			continue
		}
		for _, id := range sanitize.MentionIDs(*t) {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	out, err := s.Pages.FilterViewableEntityIDs(ctx, campaignID, ids, role, ownerID)
	if err != nil {
		slog.Warn("aiexport: hiding every page mention after a failed visibility check",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return nil
	}
	return out
}

// playerVisibleLinks keeps a page's own links that the player view shows:
// Director-only links and links to pages the player view cannot open are
// dropped, as the AI lookups drop them, and so is what a page carries when its
// layout keeps that (keptItems, by the page that carries).
func playerVisibleLinks(rels []relations.Relation, entityID string, visible, keptItems map[string]bool) []relations.Relation {
	out := rels[:0:0]
	for _, r := range rels {
		if r.SourceEntityID != entityID || r.DmOnly || !visible[r.TargetEntityID] || keptItems[relations.ItemHolder(r)] {
			continue
		}
		out = append(out, r)
	}
	return out
}

// dropHiddenLinked removes, from each game night's linked pages, the ones the
// player view cannot open. A failed or missing visibility check drops them
// all, so a name is never written on a guess.
func (s *Service) dropHiddenLinked(ctx context.Context, campaignID string, role int, ownerID string, linked map[string][]sessions.SessionEntity) {
	var ids []string
	seen := map[string]bool{}
	for _, list := range linked {
		for _, l := range list {
			if !seen[l.EntityID] {
				seen[l.EntityID] = true
				ids = append(ids, l.EntityID)
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	var ok map[string]bool
	if s.Pages != nil {
		var err error
		if ok, err = s.Pages.FilterViewableEntityIDs(ctx, campaignID, ids, role, ownerID); err != nil {
			slog.Warn("aiexport: hiding every linked page after a failed visibility check",
				slog.String("campaign_id", campaignID), slog.Any("error", err))
			ok = nil
		}
	}
	for id, list := range linked {
		kept := list[:0:0]
		for _, l := range list {
			if ok[l.EntityID] {
				kept = append(kept, l)
			}
		}
		linked[id] = kept
	}
}

// NewService constructs a Service. A nil dependency for a Category the owner
// has enabled never panics or fails the export: that one section becomes the
// "could not be exported" note.
func NewService(
	ents EntityLister,
	notes NoteLister,
	cal CalendarLister,
	sess SessionLister,
	tl TimelineLister,
	rel RelationLister,
	tg TagLister,
) *Service {
	return &Service{
		Entities:  ents,
		Notes:     notes,
		Calendar:  cal,
		Sessions:  sess,
		Timelines: tl,
		Relations: rel,
		Tags:      tg,
	}
}

// Generate runs every enabled Category renderer and returns the assembled
// markdown. The token-estimate placeholder in the header is substituted
// with the final count once the body is rendered.
//
// A single category's failure never aborts the export: the bad section is
// logged and replaced with a short "could not be exported" note, so the
// export degrades to a partial document instead of failing outright.
// (Per-field conversion failures are absorbed lower down, in bodyOrSkip.)
//
// ownerID and campaignID are the operator's authenticated identity; this
// method trusts them: the ai_workspace route's owner gate runs before this
// is called.
func (s *Service) Generate(ctx context.Context, campaignName, ownerID, campaignID string, opts Options) (string, error) {
	if campaignID == "" {
		return "", fmt.Errorf("aiexport: campaignID required")
	}

	var body strings.Builder

	for _, c := range opts.EnabledCategories() {
		section, err := s.renderCategory(ctx, c, ownerID, campaignID, opts)
		if err != nil {
			// One category's lister/DB failure must not blank the whole
			// export: log for triage, drop a visible note, and continue.
			slog.Warn("aiexport: skipping category after render error",
				slog.String("category", string(c)),
				slog.String("campaign_id", campaignID),
				slog.Any("error", err))
			body.WriteString(categorySkipNote(c))
			continue
		}
		if section != "" {
			body.WriteString(section)
		}
	}

	header := RenderHeader(campaignName, time.Now(), opts)
	full := header + body.String()
	full = substituteTokenCount(full, estimateTokens(full))
	return full, nil
}

// renderCategory dispatches one Category to its renderer. Each branch
// performs the lister calls + filters + delegates to the per-category
// Render* helper in renderer.go.
func (s *Service) renderCategory(
	ctx context.Context,
	c Category,
	ownerID, campaignID string,
	opts Options,
) (string, error) {
	role := roleFor(opts.Privacy)

	switch c {
	case CategoryEntities:
		if s.Entities == nil {
			return "", fmt.Errorf("entities lister not wired")
		}
		// Page through the whole campaign; see listAllEntities for why.
		ents, err := s.listAllEntities(ctx, campaignID, role, ownerID)
		if err != nil {
			return "", err
		}
		if len(ents) == 0 {
			return "", nil
		}
		types, err := s.Entities.GetEntityTypes(ctx, campaignID)
		if err != nil {
			return "", err
		}

		// Relations rendered on both endpoints means one query per entity;
		// the N+1 is accepted because entity count is bounded (100-300 per
		// typical campaign).
		relByEntity := map[string][]relations.Relation{}
		if s.Relations != nil {
			// The player view lists only the pages it can open, so a link's
			// other end is checked against that same list.
			listed := make(map[string]bool, len(ents))
			holders := make([]*entities.Entity, len(ents))
			for i := range ents {
				listed[ents[i].ID] = true
				holders[i] = &ents[i]
			}
			// The player view belongs to no one player, so it has no hero of
			// its own whose items stay in.
			var keptItems map[string]bool
			if opts.Privacy == PrivacyModeSafe {
				keptItems = entities.KeptItemHolders(ctx, s.Entities, "", holders...)
			}
			for _, e := range ents {
				rels, err := s.Relations.ListByEntity(ctx, e.CampaignID, e.ID)
				if err != nil {
					return "", fmt.Errorf("entity %q relations: %w", e.Name, err)
				}
				if opts.Privacy == PrivacyModeSafe {
					rels = playerVisibleLinks(rels, e.ID, listed, keptItems)
				}
				if len(rels) > 0 {
					relByEntity[e.ID] = rels
				}
			}
		}

		tagsByEntity := map[string][]tags.Tag{}
		if s.Tags != nil {
			ids := make([]string, 0, len(ents))
			for _, e := range ents {
				ids = append(ids, e.ID)
			}
			tagsByEntity, err = s.Tags.GetEntityTagsBatch(ctx, ids, opts.Privacy != PrivacyModeSafe)
			if err != nil {
				return "", err
			}
		}

		// A failed era read costs only the versions: the pages still export.
		if s.EraVersions != nil {
			ids := make([]string, 0, len(ents))
			for _, e := range ents {
				ids = append(ids, e.ID)
			}
			vs, err := s.EraVersions.EraVersionsFor(ctx, campaignID, ids, permissions.RequestViewer(role, ownerID))
			if err != nil {
				slog.Warn("aiexport: exporting pages without their era versions",
					slog.String("campaign_id", campaignID), slog.Any("error", err))
			} else {
				opts.EraVersions = vs
			}
		}

		if s.Folders != nil {
			if names, err := s.Folders.FolderNames(ctx, campaignID); err != nil {
				slog.Warn("aiexport: exporting pages without their folders",
					slog.String("campaign_id", campaignID), slog.Any("error", err))
			} else {
				opts.FolderNames = names
			}
		}

		if s.RollTables != nil && opts.Privacy != PrivacyModeSafe {
			if names, err := s.RollTables.RollTableNames(ctx, campaignID); err != nil {
				slog.Warn("aiexport: exporting table rollers by their table ids",
					slog.String("campaign_id", campaignID), slog.Any("error", err))
			} else {
				opts.RollTableNames = names
			}
		}

		if opts.Privacy == PrivacyModeSafe {
			pages := make([]*entities.Entity, len(ents))
			for i := range ents {
				pages[i] = &ents[i]
			}
			opts.Kept = entities.KeptPartsOf(ctx, s.Entities, pages...)
		}

		texts := make([]*string, 0, len(ents))
		for i := range ents {
			texts = append(texts, ents[i].EntryHTML)
			for j := range opts.EraVersions[ents[i].ID] {
				texts = append(texts, opts.EraVersions[ents[i].ID][j].EntryHTML)
			}
		}
		opts.VisiblePages = s.visiblePages(ctx, campaignID, role, ownerID, opts, texts...)

		return RenderEntities(ctx, ents, types, tagsByEntity, relByEntity, opts)

	case CategoryNotes:
		if s.Notes == nil {
			return "", fmt.Errorf("notes lister not wired")
		}
		list, err := s.Notes.ListByUserAndCampaign(ctx, ownerID, campaignID)
		if err != nil {
			return "", err
		}
		// The export carries only the operator's own notes. Notes others
		// shared with them are read one at a time through the note lookups,
		// each marked with its writer.
		own := list[:0:0]
		for _, n := range list {
			if n.UserID == ownerID {
				own = append(own, n)
			}
		}
		return RenderNotes(ctx, own, opts)

	case CategoryCalendarEvents:
		if s.Calendar == nil {
			return "", fmt.Errorf("calendar lister not wired")
		}
		cal, err := s.Calendar.GetCalendar(ctx, campaignID)
		if err != nil {
			// aiExportCalendarListerAdapter.GetCalendar already maps "no
			// calendar yet" (NotFound) to (nil, nil) — see its doc comment —
			// so a non-nil err here is a genuine read failure (e.g. a DB
			// error), not the ordinary "nothing to export" case below. It
			// must surface, like every sibling category's read error does,
			// rather than silently rendering as an empty calendar section.
			return "", fmt.Errorf("get calendar: %w", err)
		}
		if cal == nil {
			// Calendar addon disabled or no calendar yet: skip gracefully —
			// distinct from "the export failed", which bodyOrSkip's caller
			// would otherwise render as a "could not be exported" note.
			return "", nil
		}
		events, err := s.Calendar.ListAllEventsForCalendar(ctx, campaignID, cal.ID)
		if err != nil {
			return "", err
		}
		texts := make([]*string, 0, len(events))
		for i := range events {
			texts = append(texts, events[i].DescriptionHTML)
		}
		opts.VisiblePages = s.visiblePages(ctx, campaignID, role, ownerID, opts, texts...)
		return RenderCalendarEvents(ctx, cal, events, opts)

	case CategorySessions:
		if s.Sessions == nil {
			return "", fmt.Errorf("sessions lister not wired")
		}
		list, err := s.Sessions.ListSessions(ctx, campaignID)
		if err != nil {
			return "", err
		}
		attendees := map[string][]sessions.Attendee{}
		linked := map[string][]sessions.SessionEntity{}
		for i, s2 := range list {
			night, err := s.Sessions.GetSession(ctx, s2.ID)
			if err != nil {
				return "", fmt.Errorf("session %q recap: %w", s2.Name, err)
			}
			list[i].Recap, list[i].RecapHTML = night.Recap, night.RecapHTML
			list[i].NightRecaps = night.NightRecaps
			a, err := s.Sessions.ListAttendees(ctx, s2.ID)
			if err != nil {
				return "", fmt.Errorf("session %q attendees: %w", s2.Name, err)
			}
			attendees[s2.ID] = a
			ents, err := s.Sessions.ListSessionEntities(ctx, s2.ID)
			if err != nil {
				return "", fmt.Errorf("session %q linked entities: %w", s2.Name, err)
			}
			linked[s2.ID] = ents
		}
		if opts.Privacy == PrivacyModeSafe {
			s.dropHiddenLinked(ctx, campaignID, role, ownerID, linked)
		}
		texts := make([]*string, 0, len(list))
		for i := range list {
			texts = append(texts, list[i].RecapHTML)
			for _, n := range list[i].NightRecaps {
				texts = append(texts, n.RecapHTML)
			}
		}
		opts.VisiblePages = s.visiblePages(ctx, campaignID, role, ownerID, opts, texts...)
		return RenderSessions(ctx, list, attendees, linked, opts)

	case CategoryTimelines:
		if s.Timelines == nil {
			return "", fmt.Errorf("timelines lister not wired")
		}
		tls, err := s.Timelines.ListTimelines(ctx, campaignID, permissions.RequestViewer(role, ownerID))
		if err != nil {
			return "", err
		}
		eventsByTimeline := map[string][]timeline.EventLink{}
		for _, tl := range tls {
			evs, err := s.Timelines.ListTimelineEvents(ctx, tl.ID, campaignID, permissions.RequestViewer(role, ownerID))
			if err != nil {
				return "", fmt.Errorf("timeline %q events: %w", tl.Name, err)
			}
			eventsByTimeline[tl.ID] = evs
		}
		var texts []*string
		for i := range tls {
			texts = append(texts, tls[i].DescriptionHTML)
			for j := range eventsByTimeline[tls[i].ID] {
				texts = append(texts, eventsByTimeline[tls[i].ID][j].EventDescription)
			}
		}
		opts.VisiblePages = s.visiblePages(ctx, campaignID, role, ownerID, opts, texts...)
		return RenderTimelines(ctx, tls, eventsByTimeline, opts)
	}

	return "", fmt.Errorf("unknown category %q", c)
}

// exportPageSize is the largest page entityService.List honors — it clamps
// PerPage to 100 (and silently defaults anything larger to 24). The export
// must page at this size, never with a fat single-page request.
const exportPageSize = 100

// exportMaxPages bounds the paging loop so a pathological campaign — or a
// test stub that always returns a full page — can never spin forever.
// 500 × 100 = 50,000 entities, far beyond any real campaign.
const exportMaxPages = 500

// listAllEntities pages through every entity visible at the given role and
// returns them all, since a single request larger than exportPageSize would
// be silently clamped to 24 by entityService.List (see exportPageSize).
// Rows are de-duplicated by ID so a same-name reorder at a page boundary
// (ORDER BY is name-only) can't double-count; paging stops as soon as a
// page is short or adds nothing new.
func (s *Service) listAllEntities(ctx context.Context, campaignID string, role int, ownerID string) ([]entities.Entity, error) {
	seen := make(map[string]struct{})
	var all []entities.Entity
	for page := 1; page <= exportMaxPages; page++ {
		ents, _, err := s.Entities.List(ctx, campaignID, 0, role, ownerID, entities.ListOptions{
			Page: page, PerPage: exportPageSize,
		})
		if err != nil {
			return nil, err
		}
		added := 0
		for i := range ents {
			if _, dup := seen[ents[i].ID]; dup {
				continue
			}
			seen[ents[i].ID] = struct{}{}
			all = append(all, ents[i])
			added++
		}
		// Short page (the last one) or no forward progress → done.
		if len(ents) < exportPageSize || added == 0 {
			break
		}
	}
	return all, nil
}

// categorySkipNote is the visible placeholder Generate emits when a whole
// category fails to render (a lister/DB error). Keeps the document flowing
// so a partial export beats a blank error modal.
func categorySkipNote(c Category) string {
	return fmt.Sprintf("> _[The %q section could not be exported and was skipped.]_\n\n", string(c))
}
