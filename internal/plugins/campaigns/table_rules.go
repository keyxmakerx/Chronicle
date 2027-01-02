package campaigns

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
)

// table_rules.go is the Game & features page's "Table rules" card: house
// rules where the table plays differently from the book. Foundry reads them
// from the sync API's campaign answer and the campaign AI from its settings
// lookup, so a rule changed here reaches both without either storing a copy.

// TableRulesCard is what the card draws.
type TableRulesCard struct {
	CampaignID string
	CSRFToken  string
	// System is the game system's name as the picker shows it, or empty.
	System       string
	RideSameSize bool
	// Notice confirms a save; empty on a plain page load.
	Notice string
}

// SetTableRulesChanged hands in what to call after the table rules are saved
// here, so a connected Foundry world follows without a reconnect.
func (h *Handler) SetTableRulesChanged(fn func(campaignID string)) {
	h.tableRulesChanged = fn
}

// tableRulesCardFor builds the card from the campaign's stored rules.
func tableRulesCardFor(cc *CampaignContext, csrfToken string, addons []PluginHubAddon) TableRulesCard {
	s := cc.Campaign.ParseSettings()
	v := TableRulesCard{CampaignID: cc.Campaign.ID, CSRFToken: csrfToken, System: gameSystemName(s.SystemID, addons)}
	if s.TableRules != nil {
		v.RideSameSize = s.TableRules.RideSameSize
	}
	return v
}

// SaveTableRules stores the table's house rules and redraws the card. Owner
// only, like the rest of Game & features.
//
// Route: POST /campaigns/:id/extensions/table-rules
func (h *Handler) SaveTableRules(c *echo.Context) error {
	cc := GetCampaignContext(c)
	if cc == nil {
		return apperror.NewMissingContext()
	}
	if cc.MemberRole < RoleOwner {
		return apperror.NewNotFound("page not found")
	}
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 4*1024)
	var rules TableRules
	switch c.FormValue("riding") {
	case "book":
	case "same":
		rules.RideSameSize = true
	default:
		return apperror.NewBadRequest("pick a riding rule")
	}
	if err := h.service.UpdateTableRules(c.Request().Context(), cc.Campaign.ID, rules); err != nil {
		return err
	}
	h.logAudit(c, cc.Campaign.ID, "campaign.table_rules.updated", map[string]any{"ride_same_size": rules.RideSameSize})
	if h.tableRulesChanged != nil {
		h.tableRulesChanged(cc.Campaign.ID)
	}
	if !middleware.IsHTMX(c) {
		return c.Redirect(http.StatusSeeOther, "/campaigns/"+cc.Campaign.ID+"/extensions#table-rules")
	}
	var addons []PluginHubAddon
	if h.addonLister != nil {
		addons, _ = h.addonLister.ListForPluginHub(c.Request().Context(), cc.Campaign.ID)
	}
	// The context's campaign was read before the save, so the card takes the
	// rule just stored rather than the one it holds.
	v := tableRulesCardFor(cc, middleware.GetCSRFToken(c), addons)
	v.RideSameSize, v.Notice = rules.RideSameSize, "Saved."
	return middleware.Render(c, http.StatusOK, tableRulesCard(v))
}
