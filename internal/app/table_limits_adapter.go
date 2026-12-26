package app

import ws "github.com/keyxmakerx/chronicle/internal/websocket"

// tablePausePublisher tells the Directors' open browser pages that a pause was
// asked for or answered. The message has no payload, id or sender.
type tablePausePublisher struct{ bus ws.EventBus }

func (p *tablePausePublisher) PauseChanged(campaignID string) {
	msg := ws.NewMessage(ws.MsgTablePause, campaignID, "", nil)
	msg.RequiresDM = true
	msg.Sources = []string{ws.BrowserSource}
	p.bus.Publish(msg)
}
