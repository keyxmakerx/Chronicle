package syncapi

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/sanitize"
)

// observedHistory stores history rows and, from each one, opens or closes a
// sync problem. Every row passes through here, Chronicle's own and the
// module's reports, so the problem list and the history never disagree.
type observedHistory struct {
	SyncHistoryRepository
	att SyncAttentionRepository
}

// ObserveAttention wraps the history repository so stored rows feed the
// open-problem list. att may be nil, which leaves repo as it is.
func ObserveAttention(repo SyncHistoryRepository, att SyncAttentionRepository) SyncHistoryRepository {
	if att == nil {
		return repo
	}
	return observedHistory{SyncHistoryRepository: repo, att: att}
}

// Insert stores the row, then notes it. The note is best effort: a failure
// is logged and never fails the history write.
func (o observedHistory) Insert(ctx context.Context, campaignID string, ev *SyncEvent) (int64, error) {
	id, err := o.SyncHistoryRepository.Insert(ctx, campaignID, ev)
	if err != nil {
		return id, err
	}
	noteAttention(ctx, o.att, campaignID, id, *ev)
	return id, nil
}

// PruneOlderThan prunes the history, then the problems on their own, shorter
// clock: a clash's two copies are kept for attentionRetention.
func (o observedHistory) PruneOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	n, err := o.SyncHistoryRepository.PruneOlderThan(ctx, cutoff)
	if pn, perr := o.att.PruneOlderThan(ctx, time.Now().UTC().Add(-attentionRetention)); perr != nil {
		slog.Warn("sync problems prune failed", slog.Any("error", perr))
	} else if pn > 0 {
		slog.Info("sync problems pruned", slog.Int64("rows", pn))
	}
	return n, err
}

func noteAttention(ctx context.Context, att SyncAttentionRepository, campaignID string, eventID int64, ev SyncEvent) {
	var err error
	switch {
	case opensAttention(ev):
		at := ev.OccurredAt
		if at.IsZero() {
			at = time.Now()
		}
		_, err = att.Open(ctx, campaignID, &AttentionItem{
			Kind:         AttentionFailed,
			ResourceKind: ev.Kind,
			ResourceID:   ev.ResourceID,
			ResourceName: ev.ResourceName,
			Call:         ev.Call,
			Status:       ev.Status,
			Message:      ev.Message,
			EventID:      &eventID,
			OpenedAt:     at,
		})
	case closesAttention(ev):
		_, err = att.CloseFixed(ctx, campaignID, ev.ResourceID, ev.Call, ev.OccurredAt)
	}
	if err != nil {
		slog.Warn("sync problem not noted", slog.String("campaign_id", campaignID), slog.Any("error", err))
	}
}

// clashCopies is each side's version of the clashing page: what Foundry
// sent (only the parts it sent) and what Chronicle held. Foundry's text is
// cleaned as a save would clean it, so it compares equal to the page once
// Foundry's version is in place and is safe to put back.
func clashCopies(stored *entities.Entity, sentName, sentEntry *string, sentNull bool) (foundry, chronicle *ClashCopy) {
	foundry, chronicle = &ClashCopy{}, &ClashCopy{}
	if sentName != nil {
		n := strings.TrimSpace(*sentName)
		foundry.Name = &n
		cn := stored.Name
		chronicle.Name = &cn
	}
	if sentEntry != nil || sentNull {
		e := ""
		if sentEntry != nil {
			e = sanitize.HTML(strings.TrimSpace(*sentEntry))
		}
		foundry.Entry = &e
		ce := pageText(stored)
		chronicle.Entry = &ce
	}
	return foundry, chronicle
}

// pageText is a page's words in the form a save takes back: the editor's
// own document when there is one, else the HTML.
func pageText(e *entities.Entity) string {
	if e.Entry != nil && *e.Entry != "" {
		return *e.Entry
	}
	if e.EntryHTML != nil {
		return *e.EntryHTML
	}
	return ""
}

// noteClash keeps both versions of a page whose save was refused because
// Chronicle's copy had changed. The write runs in its own goroutine, so a
// slow or failed one never holds up the module. A refused save whose words
// match the page's (the module resends a journal's text on any update) is
// no clash: there is nothing to choose between.
func noteClash(att SyncAttentionRepository, campaignID string, stored *entities.Entity, sentName, sentEntry *string, sentNull bool) {
	if att == nil || stored == nil || (sentName == nil && sentEntry == nil && !sentNull) {
		return
	}
	foundry, chronicle := clashCopies(stored, sentName, sentEntry, sentNull)
	if copyName(foundry) == copyName(chronicle) && copyText(foundry) == copyText(chronicle) {
		return
	}
	it := &AttentionItem{
		Kind:         AttentionClash,
		ResourceKind: "page",
		ResourceID:   stored.ID,
		ResourceName: stored.Name,
		Call:         attentionClashCall,
		Status:       "409",
		OpenedAt:     time.Now(),
		Foundry:      foundry,
		Chronicle:    chronicle,
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), historyRecordTimeout)
		defer cancel()
		if _, err := att.Open(ctx, campaignID, it); err != nil {
			slog.Warn("sync clash not kept", slog.String("campaign_id", campaignID), slog.Any("error", err))
		}
	}()
}
