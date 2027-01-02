// Package prompt builds the "Copy AI Prompt" output for the Your AI page.
// Operator picks schema bits + content bits + a custom instruction; this
// package assembles them into a single markdown document via the template
// in template.go.
//
// Reuses internal/plugins/ai_workspace/aiexport.Service.Generate for
// the optional "Existing world context" section — same renderer that
// powers the AI export, same privacy modes, same SEC-6 egress
// sanitization. Don't duplicate privacy logic.
//
// The prompt template is a Go text/template (not html/template) — AI
// tools consume markdown, not HTML, so no template-side escaping is
// needed. The `join` helper is registered for the Subcategories list.
package prompt

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/widgets/tags"
)

// EntityLister is the narrow contract the prompt builder needs from
// the entities service. Mirrors aiexport.EntityLister minus the
// per-entity-row Tags batch — the prompt builder doesn't need tags
// inline on the schema list.
type EntityLister interface {
	GetEntityTypes(ctx context.Context, campaignID string) ([]entities.EntityType, error)
	List(ctx context.Context, campaignID string, typeID int, role int, userID string, opts entities.ListOptions) ([]entities.Entity, int, error)
}

// TagLister is the narrow contract for a tag vocabulary section. Build
// doesn't call it: the prompt has no such section.
type TagLister interface {
	ListByCampaign(ctx context.Context, campaignID string, includeDmOnly bool) ([]tags.Tag, error)
}

// Exporter is the narrow contract for the "Existing world context"
// section. Implemented by *aiexport.Service.
type Exporter interface {
	Generate(ctx context.Context, campaignName, ownerID, campaignID string, opts aiexport.Options) (string, error)
}

// ContentHouseRules is the content choice for writing house rules: the
// context is only the campaign's house rules (RecordContext), so the
// Exporter is not called.
const ContentHouseRules = "house-rules"

// ContentCalendar is the content choice for calendar work: the context is
// the main calendar as a lookup describes it (or how to set one up), so
// the Exporter is not called either.
const ContentCalendar = records.KindCalendar

// The two halves of a prompt, for an operator who saves the standing part
// in their AI once and then pastes only short requests.
const (
	// InstructionsOnly is the standing part alone: formats, lookups, rules.
	InstructionsOnly = "only"
	// InstructionsSaved is the request alone, for an AI that has them.
	InstructionsSaved = "saved"
)

// Service is the prompt builder's entry point. Wired in app/routes.go
// with the same plugin Services that back the aiexport renderer.
type Service struct {
	Entities EntityLister
	Tags     TagLister // optional; unused
	Exporter Exporter
	// Notes adds the game system's word on a category's fields; optional.
	Notes FieldNotes
	// Layouts names each category's page layouts; optional.
	Layouts LayoutLister
}

// LayoutLister is a campaign's named page layouts by category id
// (entities.PageLayoutService).
type LayoutLister interface {
	ForCampaign(ctx context.Context, campaignID string) map[int]entities.PageLayouts
}

// FieldNotes is what the campaign's game system says about a category's
// sheet fields, by field key: how a list is written, or that Foundry keeps
// the value. It reads the system's manifest, which this package can't.
type FieldNotes interface {
	FieldNotes(ctx context.Context, campaignID string, t entities.EntityType) map[string]string
}

// NewService constructs the prompt builder. Exporter is required;
// Entities is required if the picker enables any schema bits;
// Tags can be nil.
func NewService(ents EntityLister, tg TagLister, exp Exporter) *Service {
	return &Service{Entities: ents, Tags: tg, Exporter: exp}
}

// Input describes the picker state submitted by the prompt builder
// form. Each schema bool maps to a `{{ if .Include* }}` conditional
// in the template (see template.go); ContentMode controls the
// `Existing world context` block.
type Input struct {
	// --- Schema picker ---

	IncludeEntityTypes        bool
	IncludeCategoriesInUse    bool
	IncludeFrontMatterExample bool

	// IncludeSampleEntity and IncludeTagsVocabulary do nothing useful: the
	// picker has no toggle for them and Build fills neither section.
	IncludeSampleEntity   bool
	IncludeTagsVocabulary bool

	// --- Content picker ---

	// ContentMode is one of "none", "all", ContentHouseRules, ContentCalendar, or a
	// comma-separated list of category slugs (mapping to aiexport.Category
	// values). "none" short-circuits the Exporter call; the "Existing world
	// context" block is omitted from the rendered prompt.
	ContentMode string

	Privacy               aiexport.PrivacyMode
	IncludeSessionGMNotes bool

	// --- Custom ---

	OperatorInstruction string

	// Instructions is "" for the whole prompt, InstructionsOnly or
	// InstructionsSaved for one half.
	Instructions string

	// Capabilities is the opening one-line-per-kind list
	// (records.Registry.Capabilities); every prompt carries it.
	Capabilities string
	// RecordDocs describes the non-page kinds (records.Registry.Docs);
	// "" leaves the section out.
	RecordDocs string
	// Lookups describes lookup blocks (records.LookupDoc); "" leaves the
	// older NEED:-only wording.
	Lookups string
	// PageIndex is the page names per type (records.Lookups.PageIndex),
	// read in the chosen privacy mode; every prompt carries it.
	PageIndex string
	// RecordContext lists today's records (records.Registry.ExportAll),
	// added to the world context when content is included.
	RecordContext string
	// Today is the real-world date ("Saturday 24 October 2026") and
	// WorldToday the main calendar's (records.Lookups.WorldToday), so a
	// request like "next Friday" needs no guess; "" leaves either out.
	Today, WorldToday string
}

// Build assembles the prompt markdown by combining the schema fetch
// (Entities), the content fetch (via Exporter, only
// when ContentMode != "none"), and the operator instruction, then
// rendering through the template.
//
// Errors from the schema/content fetch abort the build — better to
// surface the failure than ship a half-prompt missing chunks.
func (s *Service) Build(
	ctx context.Context,
	campaignName, ownerID, campaignID string,
	in Input,
) (string, error) {
	data := templateData{
		IncludeEntityTypes:        in.IncludeEntityTypes,
		IncludeCategoriesInUse:    in.IncludeCategoriesInUse,
		IncludeFrontMatterExample: in.IncludeFrontMatterExample,
		IncludeSampleEntity:       in.IncludeSampleEntity,
		IncludeTagsVocabulary:     in.IncludeTagsVocabulary,
		ContentMode:               in.ContentMode,
		OperatorInstruction:       strings.TrimSpace(in.OperatorInstruction),
		RecordDocs:                strings.TrimSpace(in.RecordDocs),
		Capabilities:              strings.TrimSpace(in.Capabilities),
		Lookups:                   strings.TrimSpace(in.Lookups),
		PageIndex:                 strings.TrimSpace(in.PageIndex),
		Today:                     strings.TrimSpace(in.Today),
		WorldToday:                strings.TrimSpace(in.WorldToday),
	}

	switch in.Instructions {
	case InstructionsOnly:
		// Nothing about the campaign's current content: the AI keeps this.
		data.InstructionsOnly = true
		data.PageIndex, data.OperatorInstruction, data.ContentMode = "", "", "none"
		data.Today, data.WorldToday = "", ""
		data.IncludeCategoriesInUse, in.IncludeCategoriesInUse = false, false
		in.ContentMode = "none"
	case InstructionsSaved:
		data.InstructionsSaved = true
		data.Capabilities, data.RecordDocs = "", ""
		data.IncludeEntityTypes, data.IncludeFrontMatterExample, data.IncludeSampleEntity = false, false, false
		in.IncludeEntityTypes = false
	}

	if in.IncludeEntityTypes || in.IncludeCategoriesInUse {
		if s.Entities == nil {
			return "", fmt.Errorf("prompt: entity lister not wired")
		}
		types, err := s.Entities.GetEntityTypes(ctx, campaignID)
		if err != nil {
			return "", fmt.Errorf("prompt: load entity types: %w", err)
		}
		if in.IncludeEntityTypes {
			data.EntityTypes = mapEntityTypes(types, s.notesFor(ctx, campaignID))
			if s.Layouts != nil {
				data.AnyLayouts = addLayouts(data.EntityTypes, types, s.Layouts.ForCampaign(ctx, campaignID))
			}
		}
		if in.IncludeCategoriesInUse {
			cats, err := s.categoriesInUse(ctx, campaignID, types)
			if err != nil {
				return "", fmt.Errorf("prompt: count categories in use: %w", err)
			}
			data.CategoriesInUse = cats
		}
	}

	if in.ContentMode == ContentHouseRules {
		data.ExportedContent = strings.TrimSpace(in.RecordContext)
		if data.ExportedContent == "" {
			data.ExportedContent = "There are no house rules yet."
		}
	} else if in.ContentMode == ContentCalendar {
		data.ExportedContent = strings.TrimSpace(in.RecordContext)
		if data.ExportedContent == "" {
			data.ExportedContent = "The calendar could not be read; ask a `what: calendar` lookup."
		}
	} else if in.ContentMode != "" && in.ContentMode != "none" {
		if s.Exporter == nil {
			return "", fmt.Errorf("prompt: exporter not wired")
		}
		opts := aiexport.Options{
			Privacy:               in.Privacy,
			IncludeSessionGMNotes: in.IncludeSessionGMNotes,
		}
		if in.ContentMode != "all" {
			for _, slug := range strings.Split(in.ContentMode, ",") {
				slug = strings.TrimSpace(slug)
				if slug != "" {
					opts.Categories = append(opts.Categories, aiexport.Category(slug))
				}
			}
		}
		out, err := s.Exporter.Generate(ctx, campaignName, ownerID, campaignID, opts)
		if err != nil {
			return "", fmt.Errorf("prompt: render content: %w", err)
		}
		data.ExportedContent = out
		if rc := strings.TrimSpace(in.RecordContext); rc != "" {
			data.ExportedContent += "\n\n" + rc
		}
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("prompt: render template: %w", err)
	}
	return buf.String(), nil
}

// mapEntityTypes adapts the entities.EntityType slice to the slim
// template-shape (Name / Slug / PresetCategory string), leaving out
// disabled types and sorted by name for deterministic prompt output.
func mapEntityTypes(types []entities.EntityType, notes func(entities.EntityType) map[string]string) []entityTypeView {
	out := make([]entityTypeView, 0, len(types))
	names := make(map[int]string, len(types))
	for _, t := range types {
		names[t.ID] = t.Name
	}
	for _, t := range types {
		if !t.Enabled {
			continue
		}
		preset := ""
		if t.PresetCategory != nil {
			preset = *t.PresetCategory
		}
		out = append(out, entityTypeView{
			Name:           t.Name,
			Slug:           t.Slug,
			PresetCategory: preset,
			NewPages:       newPagesWords(t),
			Fields:         fieldLines(t.Fields, names, notes(t)),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// addLayouts names each category's layouts on its row, main one first, and
// reports whether any category has more than one.
func addLayouts(views []entityTypeView, types []entities.EntityType, byType map[int]entities.PageLayouts) bool {
	bySlug := make(map[string]*entities.EntityType, len(types))
	for i := range types {
		bySlug[types[i].Slug] = &types[i]
	}
	any := false
	for i := range views {
		t := bySlug[views[i].Slug]
		if t == nil {
			continue
		}
		pl, ok := byType[t.ID]
		if !ok || len(pl.Extra) == 0 {
			continue
		}
		names := []string{pl.MainLabel(t)}
		for _, l := range pl.Extra {
			names = append(names, l.Name)
		}
		views[i].Layouts = names
		any = true
	}
	return any
}

// categoriesInUse builds the "Categories currently in use" rows: per
// entity type, the distinct TypeLabel values + entity count. Pages
// without a TypeLabel show as `(uncategorised)` in the rendered
// prompt so the operator can see uncategorised volume.
//
// A single List call per type pages through up to 1000 entities. A
// dedicated repo method returning DISTINCT TypeLabel + count without
// loading bodies would be more efficient, but this is fine at current
// campaign sizes.
func (s *Service) categoriesInUse(
	ctx context.Context,
	campaignID string,
	types []entities.EntityType,
) ([]categoryInUseView, error) {
	out := make([]categoryInUseView, 0, len(types))
	for _, t := range types {
		if !t.Enabled {
			continue
		}
		ents, total, err := s.Entities.List(ctx, campaignID, t.ID, 0, "", entities.ListOptions{
			Page: 1, PerPage: 1000,
		})
		if err != nil {
			return nil, err
		}
		if total == 0 {
			continue
		}
		seen := make(map[string]struct{})
		var labels []string
		for _, e := range ents {
			label := "(uncategorised)"
			if e.TypeLabel != nil && strings.TrimSpace(*e.TypeLabel) != "" {
				label = strings.TrimSpace(*e.TypeLabel)
			}
			if _, ok := seen[label]; ok {
				continue
			}
			seen[label] = struct{}{}
			labels = append(labels, label)
		}
		sort.Strings(labels)
		out = append(out, categoryInUseView{
			TypeName:      t.Name,
			Subcategories: labels,
			Count:         total,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].TypeName < out[j].TypeName })
	return out, nil
}

// notesFor is the system's notes per category, or none when unwired.
func (s *Service) notesFor(ctx context.Context, campaignID string) func(entities.EntityType) map[string]string {
	return func(t entities.EntityType) map[string]string {
		if s.Notes == nil {
			return nil
		}
		return s.Notes.FieldNotes(ctx, campaignID, t)
	}
}

// fieldLines describes a category's sheet fields for the prompt: the key,
// its label, and the value it takes, matching what the importer's
// CheckFields accepts.
func fieldLines(defs []entities.FieldDefinition, typeNames map[int]string, notes map[string]string) []string {
	out := make([]string, 0, len(defs))
	for _, d := range defs {
		var takes string
		switch d.Type {
		case "number":
			takes = "a number"
		case "checkbox":
			takes = "yes or no"
		case "select":
			takes = "one of: " + strings.Join(d.Options, ", ")
			if len(d.Options) == 0 {
				takes = "text"
			}
		case "url":
			takes = "an http or https address"
		case entities.FieldTypeLink:
			takes = "the name of a page"
			if n := typeNames[d.LinkTo]; n != "" {
				takes = "the name of a " + n + " page"
			}
		case entities.FieldTypeRule:
			takes = "worked out by its rule; leave it out unless setting it by hand"
		case entities.FieldTypeClimate:
			takes = "a climate id from the weather-kinds lookup (desert, cold-coast, ...); leave it out to share the climate of the place around it"
		case entities.FieldTypeTerrain:
			takes = "one of mountains, coast, desert, forest, city, swamp; leave it out to let the place's climate decide"
		case entities.FieldTypeSky:
			takes = "the sky the place always has, one of " + lookIDs(entities.Skies) + "; leave it out for the world's own sky"
		case entities.FieldTypeCalendarDate:
			takes = "a date on the campaign calendar as year-month-day, month by number (1043-3-22)"
			var picks []string
			for _, cd := range d.Countdowns {
				if len(cd.Lengths) < 2 {
					continue
				}
				var ls []string
				for i, l := range cd.Lengths[1:] {
					ls = append(ls, fmt.Sprintf("%d for %s", i+1, l.Name))
				}
				picks = append(picks, cd.Name+": "+strings.Join(ls, ", "))
			}
			if len(picks) > 0 {
				takes += "; to pick a longer countdown length add |N, or |N,M for several countdowns in order (" + strings.Join(picks, "; ") + ")"
			}
		default:
			takes = "text, or a list"
		}
		line := "`" + d.Key + "` (" + d.Label + "): " + takes
		if n := notes[d.Key]; n != "" {
			line += ". " + n
		}
		out = append(out, line)
	}
	return out
}

// newPagesWords is how the category says its new pages start, in the words
// the owner's setting uses.
func newPagesWords(t entities.EntityType) string {
	if t.NewPagesHidden() {
		return "hidden from players"
	}
	return "visible to players"
}

// lookIDs lists a fixed set's ids, as a page gives them.
func lookIDs(list []entities.TerrainChoice) string {
	ids := make([]string, len(list))
	for i, c := range list {
		ids[i] = c.ID
	}
	return strings.Join(ids, ", ")
}
