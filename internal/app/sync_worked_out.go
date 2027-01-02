package app

// sync_worked_out.go lets the Foundry module's GM client read what one player
// may see of the mysteries, and tells it when that may have changed.

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/plugins/mysteries"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// syncWorkedOutAdapter implements syncapi.WorkedOutService. svc is set once the
// plugin is built, after the routes; until then it reads as the add-on off.
type syncWorkedOutAdapter struct{ svc mysteries.Service }

var _ syncapi.WorkedOutService = (*syncWorkedOutAdapter)(nil)

func (a *syncWorkedOutAdapter) WorkedOut(ctx context.Context, campaignID string, v syncapi.BoardViewer) ([]syncapi.WorkedOutGroup, bool, error) {
	if a.svc == nil {
		return nil, false, nil
	}
	known, on, err := a.svc.ForPlayers(ctx, campaignID, mysteries.Viewer{UserID: v.UserID, Role: v.VisibilityRole, Director: v.Director})
	if err != nil || !on {
		return nil, false, err
	}
	out := make([]syncapi.WorkedOutGroup, 0, len(known))
	for _, g := range known {
		lines := make([]syncapi.WorkedOutLine, 0, len(g.Lines))
		for _, l := range g.Lines {
			lines = append(lines, syncapi.WorkedOutLine{Body: l.Body, Page: l.Page, At: l.At})
		}
		out = append(out, syncapi.WorkedOutGroup{Heading: g.Heading, Lines: lines})
	}
	return out, true, nil
}

// workedOutLive is the mysteries service, saying worked_out.changed after each
// write that can change what players read. Marking an answer found again in
// private takes its shown line back, so every mark counts as one.
type workedOutLive struct {
	mysteries.Service
	bus ws.EventBus
}

func (l *workedOutLive) changed(campaignID string) {
	if l.bus == nil || campaignID == "" {
		return
	}
	msg := ws.NewMessage(ws.MsgWorkedOutChanged, campaignID, "", map[string]string{"campaignId": campaignID})
	msg.RequiresDM = true
	l.bus.Publish(msg)
}

// after passes a write's error on, and says the change when there was none.
func (l *workedOutLive) after(campaignID string, tell bool, err error) error {
	if err == nil && tell {
		l.changed(campaignID)
	}
	return err
}

// addonToggled is the add-on service's observer.
func (l *workedOutLive) addonToggled(campaignID, slug string) {
	if slug == mysteries.AddonSlug {
		l.changed(campaignID)
	}
}

func (l *workedOutLive) SaveMystery(ctx context.Context, campaignID string, v mysteries.Viewer, id int64, in mysteries.MysteryInput) error {
	return l.after(campaignID, in.Heading != nil, l.Service.SaveMystery(ctx, campaignID, v, id, in))
}

func (l *workedOutLive) RemoveMystery(ctx context.Context, campaignID string, v mysteries.Viewer, id int64) error {
	return l.after(campaignID, true, l.Service.RemoveMystery(ctx, campaignID, v, id))
}

func (l *workedOutLive) SaveAnswer(ctx context.Context, campaignID string, v mysteries.Viewer, id int64, in mysteries.AnswerInput) error {
	return l.after(campaignID, in.Told != nil, l.Service.SaveAnswer(ctx, campaignID, v, id, in))
}

func (l *workedOutLive) RemoveAnswer(ctx context.Context, campaignID string, v mysteries.Viewer, id int64) error {
	return l.after(campaignID, true, l.Service.RemoveAnswer(ctx, campaignID, v, id))
}

func (l *workedOutLive) Find(ctx context.Context, campaignID string, v mysteries.Viewer, answerID int64, in mysteries.FoundInput) error {
	return l.after(campaignID, true, l.Service.Find(ctx, campaignID, v, answerID, in))
}

func (l *workedOutLive) Unfind(ctx context.Context, campaignID string, v mysteries.Viewer, answerID int64) error {
	return l.after(campaignID, true, l.Service.Unfind(ctx, campaignID, v, answerID))
}

func (l *workedOutLive) UndoFind(ctx context.Context, campaignID string, v mysteries.Viewer, answerID int64, in mysteries.UndoInput) error {
	return l.after(campaignID, true, l.Service.UndoFind(ctx, campaignID, v, answerID, in))
}

func (l *workedOutLive) Tell(ctx context.Context, campaignID string, v mysteries.Viewer, answerID int64, in mysteries.FoundInput) error {
	return l.after(campaignID, true, l.Service.Tell(ctx, campaignID, v, answerID, in))
}

func (l *workedOutLive) Untell(ctx context.Context, campaignID string, v mysteries.Viewer, answerID int64) error {
	return l.after(campaignID, true, l.Service.Untell(ctx, campaignID, v, answerID))
}
