// Package app — export_adapters_fieldrules.go carries homebrew rules and local
// words through the campaign export and import.
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/fieldrules"
)

// ruleOwner is the viewer an owner-only export or import acts as.
func ruleOwner(userID string) fieldrules.Viewer {
	return fieldrules.Viewer{UserID: userID, Role: int(campaigns.RoleOwner)}
}

// fieldRuleExportAdapter implements campaigns.FieldRuleExporter.
type fieldRuleExportAdapter struct{ svc fieldrules.Service }

// ExportFieldRules returns every rule and local word. A word whose era is gone
// is left out by the service, as it can never apply.
func (a *fieldRuleExportAdapter) ExportFieldRules(ctx context.Context, campaignID string) ([]campaigns.ExportFieldRule, []campaigns.ExportLocalWord, error) {
	rules, err := a.svc.Rules(ctx, campaignID, ruleOwner(""))
	if err != nil {
		return nil, nil, err
	}
	outRules := make([]campaigns.ExportFieldRule, 0, len(rules))
	for _, r := range rules {
		raw, err := json.Marshal(r)
		if err != nil {
			return nil, nil, fmt.Errorf("export homebrew rule %q: %w", r.Name, err)
		}
		outRules = append(outRules, campaigns.ExportFieldRule{OriginalID: r.ID, Name: r.Name, Rule: raw})
	}
	words, err := a.svc.Words(ctx, campaignID, ruleOwner(""))
	if err != nil {
		return nil, nil, err
	}
	outWords := make([]campaigns.ExportLocalWord, 0, len(words))
	for _, w := range words {
		outWords = append(outWords, campaigns.ExportLocalWord{
			Word: w.Word, Local: w.Local, PlaceID: w.PlaceID, Era: w.EraName, DmOnly: w.DMOnly,
		})
	}
	return outRules, outWords, nil
}

// fieldRuleImportAdapter implements campaigns.FieldRuleImporter.
type fieldRuleImportAdapter struct{ svc fieldrules.Service }

// ImportFieldRules saves each rule through the plugin's own checks and records
// its new id. One that is refused is reported and the rest carry on.
func (a *fieldRuleImportAdapter) ImportFieldRules(ctx context.Context, campaignID, userID string, data []campaigns.ExportFieldRule, idMap *campaigns.IDMap, report *campaigns.ImportReport) {
	for _, e := range data {
		var r fieldrules.Rule
		if err := json.Unmarshal(e.Rule, &r); err != nil {
			report.Fail(campaigns.SectionFieldRules, campaigns.KindFieldRule, e.Name, "it was not readable")
			continue
		}
		saved, err := a.svc.SaveRule(ctx, campaignID, fieldrules.RuleInput{
			Name: r.Name, Follows: r.Follows, Rows: r.Rows, Adjust: r.Adjust,
		}, ruleOwner(userID))
		if err != nil {
			slog.Warn("import: save homebrew rule failed", slog.String("name", e.Name), slog.Any("error", err))
			report.Fail(campaigns.SectionFieldRules, campaigns.KindFieldRule, e.Name, apperror.SafeMessage(err))
			continue
		}
		idMap.RuleIDs[e.OriginalID] = saved.ID
	}
}

// ImportLocalWords saves each word on its place's new page, or on the era of
// the same name.
func (a *fieldRuleImportAdapter) ImportLocalWords(ctx context.Context, campaignID, userID string, data []campaigns.ExportLocalWord, idMap *campaigns.IDMap, report *campaigns.ImportReport) {
	eras := map[string]int{}
	for id, name := range a.svc.Eras(ctx, campaignID, ruleOwner(userID)) {
		eras[name] = id
	}
	for _, w := range data {
		in := fieldrules.WordInput{Word: w.Word, Local: w.Local, DMOnly: w.DmOnly}
		if w.PlaceID != "" {
			in.PlaceID = idMap.EntityIDs[w.PlaceID]
		} else {
			in.EraID = eras[w.Era]
		}
		if in.PlaceID == "" && in.EraID == 0 {
			report.Fail(campaigns.SectionFieldRules, campaigns.KindLocalWord, w.Word, "the place or era it belongs to did not come back")
			continue
		}
		if _, err := a.svc.SaveWord(ctx, campaignID, in, ruleOwner(userID)); err != nil {
			slog.Warn("import: save local word failed", slog.String("word", w.Word), slog.Any("error", err))
			report.Fail(campaigns.SectionFieldRules, campaigns.KindLocalWord, w.Word, apperror.SafeMessage(err))
		}
	}
}
