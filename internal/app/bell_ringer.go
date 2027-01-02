package app

import (
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// bellRinger tells one person's browser tabs that their bell has a new row.
type bellRinger struct {
	bus ws.EventBus
}

// RingBell reaches that person and nobody else: StrictAudience keeps it from
// a Director's tab even when they run the campaign, and the message holds only
// the row's id.
func (p *bellRinger) RingBell(campaignID, userID, notificationID string) {
	if p.bus == nil || userID == "" {
		return
	}
	msg := ws.NewMessage(ws.MsgBellRang, campaignID, notificationID, nil)
	msg.AllowedUsers, msg.StrictAudience = []string{userID}, true
	msg.Sources = []string{ws.BrowserSource}
	p.bus.Publish(msg)
}
