// Package app — import_page_ids.go restores the parts of categories and pages
// that name another category, page or homebrew rule by id. Those ids are only
// known once everything has been created, so they are put back in a second
// pass.
package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"slices"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// namesAnID reports a field whose settings hold a category's or a rule's id.
func namesAnID(f entities.FieldDefinition) bool {
	return f.Type == entities.FieldTypeLink || f.Type == entities.FieldTypeRule
}

// fieldsBeforeIDs is fields with every link and worked-out field as plain
// text: with the old campaign's ids the service refuses the whole category.
// held is whether any was changed.
func fieldsBeforeIDs(fields []entities.FieldDefinition) (plain []entities.FieldDefinition, held bool) {
	plain = append([]entities.FieldDefinition{}, fields...)
	for i := range plain {
		if namesAnID(plain[i]) {
			plain[i].Type, plain[i].LinkTo, plain[i].RuleID = "text", 0, 0
			held = true
		}
	}
	return plain, held
}

// fieldsWithNewIDs points link and worked-out fields at the restored category
// or rule. One whose target did not come back stays plain text and is reported
// against owner.
func fieldsWithNewIDs(fields []entities.FieldDefinition, idMap *campaigns.IDMap, owner string, report *campaigns.ImportReport) []entities.FieldDefinition {
	out := append([]entities.FieldDefinition{}, fields...)
	for i := range out {
		f := &out[i]
		if !namesAnID(*f) {
			continue
		}
		f.LinkTo, f.RuleID = idMap.EntityTypeIDs[f.LinkTo], idMap.RuleIDs[f.RuleID]
		if f.LinkTo == 0 && f.RuleID == 0 {
			reason := "the category it links to did not come back, so it is a plain text field"
			if f.Type == entities.FieldTypeRule {
				reason = "the homebrew rule it follows did not come back, so it is a plain text field"
			}
			report.Fail("entities", "entity type field", owner+": "+f.Label, reason)
			f.Type = "text"
		}
	}
	return out
}

// addedFields is the fields a page has besides its category's.
func addedFields(o *entities.FieldOverrides) []entities.FieldDefinition {
	if o == nil {
		return nil
	}
	return o.Added
}

// pageToFinish is a created page whose text and links wait for the second pass.
type pageToFinish struct {
	id     string
	entry  campaigns.ExportEntity
	fields map[string]any // the other fields, as the page was created
	links  map[string]any // link field key → the old page id
}

// holdLinks takes the link fields' values out of a page's fields, since the
// pages they name may not exist yet and a wrong one refuses the whole page.
func holdLinks(fieldsData map[string]any, defs ...[]entities.FieldDefinition) map[string]any {
	links := map[string]any{}
	for _, list := range defs {
		for _, d := range list {
			if v, ok := fieldsData[d.Key]; ok && d.Type == entities.FieldTypeLink {
				links[d.Key] = v
				delete(fieldsData, d.Key)
			}
		}
	}
	return links
}

// finishPage writes what waited for every page to exist: the page's text, with
// its links pointing at the restored pages, its link fields, and any page id
// inside another field.
func (a *entityImportAdapter) finishPage(ctx context.Context, p pageToFinish, idMap *campaigns.IDMap, report *campaigns.ImportReport) {
	e := p.entry
	for _, text := range []**string{&e.Entry, &e.EntryHTML} {
		if *text != nil {
			mapped := idMap.RemapPageIDs(**text)
			*text = &mapped
		}
	}
	if err := a.restoreEntityBody(ctx, p.id, e); err != nil {
		slog.Warn("import: restore entity text failed", slog.String("entity", e.Name), slog.Any("error", err))
		report.Fail("entities", "entity body", e.Name, apperror.SafeMessage(err))
	}

	links := map[string]any{}
	for key, old := range p.links {
		oldID, _ := old.(string)
		if oldID == "" {
			continue
		}
		newID, ok := idMap.EntityIDs[oldID]
		if !ok {
			report.Fail("entities", "link field", e.Name, "the page its "+key+" field names did not come back")
			continue
		}
		links[key] = newID
	}
	if _, changed := remapFieldValues(p.fields, idMap); !changed && len(links) == 0 {
		return
	}
	page, err := a.entitySvc.GetByID(ctx, p.id)
	if err != nil {
		slog.Warn("import: reading a page back failed", slog.String("entity", e.Name), slog.Any("error", err))
		report.Fail("entities", "link field", e.Name, apperror.SafeMessage(err))
		return
	}
	fields, changed := remapFieldValues(page.FieldsData, idMap)
	all := maps.Clone(fields)
	maps.Copy(all, links)
	if a.entitySvc.UpdateFields(ctx, p.id, all) == nil {
		return
	}
	// One link the new campaign refuses must not cost the page its others.
	refused := func(what string, err error) {
		slog.Warn("import: restore links between pages failed", slog.String("entity", e.Name), slog.Any("error", err))
		report.Fail("entities", "link field", e.Name, what+apperror.SafeMessage(err))
	}
	if changed {
		if err := a.entitySvc.UpdateFields(ctx, p.id, fields); err != nil {
			refused("", err)
			return
		}
	}
	for _, key := range slices.Sorted(maps.Keys(links)) {
		fields[key] = links[key]
		if err := a.entitySvc.UpdateFields(ctx, p.id, fields); err != nil {
			delete(fields, key)
			refused(key+": ", err)
		}
	}
}

// remapFieldValues returns the values with every page id mapped to its new one,
// and whether that changed any.
func remapFieldValues(values map[string]any, idMap *campaigns.IDMap) (map[string]any, bool) {
	out := maps.Clone(values)
	if out == nil {
		out = map[string]any{}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return out, false
	}
	mapped := idMap.RemapPageIDs(string(raw))
	if mapped == string(raw) {
		return out, false
	}
	var next map[string]any
	if err := json.Unmarshal([]byte(mapped), &next); err != nil {
		return out, false
	}
	return next, true
}
