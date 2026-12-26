package app

import (
	"context"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/changesource"
	"github.com/keyxmakerx/chronicle/internal/extensions"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/importer/htmlconv"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// extensionPackPages creates an extension's entity-pack pages through the
// entities service, so they get the same checks, history and events as a
// page made by hand.
type extensionPackPages struct {
	svc entities.EntityService
}

// EntityTypeIDBySlug implements extensions.PackEntityCreator.
func (a extensionPackPages) EntityTypeIDBySlug(ctx context.Context, campaignID, slug string) (int, error) {
	et, err := a.svc.GetEntityTypeBySlug(ctx, campaignID, slug)
	if err != nil {
		return 0, err
	}
	return et.ID, nil
}

// createCategory makes a category an extension's template describes.
func (a extensionPackPages) createCategory(ctx context.Context, campaignID string, in extensions.EntityTypeCreateInput) (int, string, error) {
	et, err := a.svc.CreateEntityType(ctx, campaignID, entities.CreateEntityTypeInput{
		Name:           in.Name,
		NamePlural:     in.NamePlural,
		Icon:           in.Icon,
		Color:          in.Color,
		PresetCategory: in.PresetCategory,
		Fields:         templateFields(in.Fields),
	})
	if err != nil {
		return 0, "", err
	}
	return et.ID, et.Slug, nil
}

// templateFields reads an extension template's fields. A field with no key
// has nowhere to keep its value, and a repeated key would show one value
// twice, so both are left out.
func templateFields(in []extensions.TemplateField) []entities.FieldDefinition {
	var out []entities.FieldDefinition
	seen := map[string]bool{}
	for _, f := range in {
		if f.Key == "" || seen[f.Key] {
			continue
		}
		seen[f.Key] = true
		def := entities.FieldDefinition{Key: f.Key, Label: f.Label, Type: templateFieldType(f.Type), Section: f.Group, Options: f.Options}
		if def.Label == "" {
			def.Label = f.Key
		}
		out = append(out, def)
	}
	return out
}

// templateFieldType takes the page form's own field types as they are, and
// the words a game system's manifest uses for them.
func templateFieldType(t string) string {
	switch t {
	case "textarea", "select", "checkbox":
		return t
	}
	return mapPresetFieldType(t)
}

// CreatePackEntity implements extensions.PackEntityCreator. The body is
// Markdown, rendered through the same sanitising funnel the AI import uses.
// Writes are marked as an extension's, so WASM plugins do not hear a pack's
// pages one by one.
func (a extensionPackPages) CreatePackEntity(ctx context.Context, campaignID, userID string, typeID int, e extensions.PackEntry) (string, error) {
	ctx = changesource.With(ctx, changesource.Source{Kind: changesource.KindExtension, UserID: userID})
	ent, err := a.svc.Create(ctx, campaignID, userID, entities.CreateEntityInput{
		Name:         e.Name,
		EntityTypeID: typeID,
		TypeLabel:    e.TypeLabel,
		IsPrivate:    e.IsPrivate(),
		// A pack decides its own pages' visibility (hidden unless it says otherwise).
		PrivacyChosen: true,
		FieldsData:    e.Fields,
	})
	if err != nil {
		return "", err
	}
	if e.Entry == "" {
		return ent.ID, nil
	}
	html, err := importer.MarkdownToHTML(e.Entry)
	if err != nil {
		return ent.ID, fmt.Errorf("page body: %w", err)
	}
	doc, err := htmlconv.Convert(html)
	if err != nil {
		return ent.ID, fmt.Errorf("page body: %w", err)
	}
	if err := a.svc.UpdateEntry(ctx, ent.ID, doc, html); err != nil {
		return ent.ID, fmt.Errorf("page body: %w", err)
	}
	return ent.ID, nil
}
