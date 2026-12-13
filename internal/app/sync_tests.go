package app

// sync_tests.go gives the Foundry module's GM client the Tests block, so a
// montage rolled in Foundry moves the same tally the page, an encounter's
// versions and a map's sandstorm read. The sync handler has already checked
// the key is the owner's or a co-DM's; the pagetests service applies its own
// DM and page rules on every call.

import (
	"context"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/pagetests"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
)

// syncTestsAdapter implements syncapi.TestsSyncService. svc is attached once
// the Tests plugin is built; until then, or while it is degraded, a call is
// not found.
type syncTestsAdapter struct {
	svc pagetests.Service
}

var _ syncapi.TestsSyncService = (*syncTestsAdapter)(nil)

func (a *syncTestsAdapter) attach(svc pagetests.Service) { a.svc = svc }

func (a *syncTestsAdapter) ready() error {
	if a.svc == nil {
		return apperror.NewNotFound("tests are not available")
	}
	return nil
}

func syncTestViewer(v syncapi.BoardViewer) pagetests.Viewer {
	return pagetests.Viewer{UserID: v.UserID, VisibilityRole: v.VisibilityRole}
}

func (a *syncTestsAdapter) List(ctx context.Context, campaignID string, v syncapi.BoardViewer) (any, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	tests, truncated, err := a.svc.ListAll(ctx, campaignID, syncTestViewer(v))
	if err != nil {
		return nil, err
	}
	return map[string]any{"data": tests, "total": len(tests), "truncated": truncated}, nil
}

func (a *syncTestsAdapter) Get(ctx context.Context, campaignID, testID string, v syncapi.BoardViewer) (any, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.Get(ctx, campaignID, testID, syncTestViewer(v))
}

func (a *syncTestsAdapter) Tally(ctx context.Context, campaignID, testID string, v syncapi.BoardViewer, s syncapi.TestStep) (any, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	in := pagetests.TallyInput{Side: s.Side, Step: s.Step, Version: s.Version}
	if s.Roll != nil {
		in.Roll = &pagetests.RollInput{Hero: s.Roll.Hero, What: s.Roll.What, Total: s.Roll.Total, Result: s.Roll.Result}
	}
	return a.svc.Tally(ctx, campaignID, testID, syncTestViewer(v), in)
}

func (a *syncTestsAdapter) Record(ctx context.Context, campaignID, testID string, v syncapi.BoardViewer, r syncapi.TestRecord) (any, error) {
	if err := a.ready(); err != nil {
		return nil, err
	}
	return a.svc.Record(ctx, campaignID, testID, syncTestViewer(v), pagetests.RecordInput{Result: r.Result, Reset: r.Reset, Version: r.Version})
}
