package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// notifKeyDeviceWaiting is the bell type of a Foundry server asking to use a
// key locked to another world. It has no category on the account page, so it
// is always delivered: the owner has to act on it.
const notifKeyDeviceWaiting = "key_device_waiting"

// pendingDeviceMembers is the slice of the campaign service the bell needs.
type pendingDeviceMembers interface {
	ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
}

// pendingDeviceBell rings the campaign owner, who alone manages keys, when a
// key gets a waiting request. One unread row per key: a server retrying from
// a new address folds into it.
type pendingDeviceBell struct {
	camps pendingDeviceMembers
	bell  heroBellStore
}

// PendingDevice links straight to the key's card on the keys page.
func (b pendingDeviceBell) PendingDevice(ctx context.Context, key *syncapi.APIKey) {
	if key == nil || key.CampaignID == "" {
		return
	}
	members, err := b.camps.ListMembers(ctx, key.CampaignID)
	if err != nil {
		slog.Warn("key request bell: members unavailable", slog.Int("key_id", key.ID), slog.Any("error", err))
		return
	}
	var owners []string
	for _, m := range members {
		if m.Role == campaigns.RoleOwner {
			owners = append(owners, m.UserID)
		}
	}
	if len(owners) == 0 {
		return
	}
	link := fmt.Sprintf("/campaigns/%s/api-keys#key-%d", key.CampaignID, key.ID)
	message := "Another Foundry server asked to use your key " + key.Name
	detail := "If you moved Foundry or set up a new server, open the key and press Allow. Otherwise leave it, and it stays refused."
	if err := b.bell.FoldUnreadNotification(ctx, owners, key.CampaignID, notifKeyDeviceWaiting, link,
		func(string) (string, string, string) { return message, detail, "" }); err != nil {
		slog.Warn("key request bell: sending failed", slog.Int("key_id", key.ID), slog.Any("error", err))
	}
}
