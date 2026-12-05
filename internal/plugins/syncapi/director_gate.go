package syncapi

import (
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// directorKeyUser returns the key's user when they are the campaign owner or a
// co-DM, and fails closed on any lookup error. what names the thing refused,
// for the 403's wording.
func directorKeyUser(c *echo.Context, campaignSvc campaigns.CampaignService, what string) (string, error) {
	key := GetAPIKey(c)
	if key == nil {
		return "", apperror.NewUnauthorized("api key required")
	}
	ctx := c.Request().Context()
	if member, err := campaignSvc.GetMember(ctx, key.CampaignID, key.UserID); err == nil && member != nil && member.Role >= campaigns.RoleOwner {
		return key.UserID, nil
	}
	if granted, err := campaignSvc.IsUserDmGranted(ctx, key.CampaignID, key.UserID); err == nil && granted {
		return key.UserID, nil
	}
	return "", apperror.NewForbidden(what + " over the API need owner or co-DM access")
}
