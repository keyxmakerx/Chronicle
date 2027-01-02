package layouts

import "context"

// waitingURL is where the bell's "Waiting for you" list lives: the open
// campaign's for its members, the reader's own campaigns' outside one, and
// nothing for a visitor or a guest, who has no such list.
func waitingURL(ctx context.Context) string {
	switch {
	case !IsAuthenticated(ctx):
		return ""
	case InCampaign(ctx):
		if GetCampaignRole(ctx) < 1 {
			return ""
		}
		return "/campaigns/" + GetCampaignID(ctx) + "/waiting"
	case IsGuest(ctx):
		return ""
	}
	return "/waiting"
}
