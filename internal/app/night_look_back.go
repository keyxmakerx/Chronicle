package app

import (
	"context"
	"errors"
	"net/url"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/calendar"
	"github.com/keyxmakerx/chronicle/internal/plugins/sessions"
)

// nightPlayedListeners tells each listener a game night was played. One
// failing does not keep the others from hearing.
type nightPlayedListeners []sessions.NightPlayedListener

func (l nightPlayedListeners) NightPlayed(ctx context.Context, campaignID string) error {
	errs := make([]error, 0, len(l))
	for _, one := range l {
		errs = append(errs, one.NightPlayed(ctx, campaignID))
	}
	return errors.Join(errs...)
}

// nightLookBack satisfies sessions.LookBackFinder from the calendars that ask
// at a game night's end. The others keep their quiet count to themselves.
type nightLookBack struct {
	svc calendar.CalendarService
}

func (a *nightLookBack) NightLookBack(ctx context.Context, campaignID, userID string) (int, string, error) {
	v := permissions.RequestViewer(permissions.RoleOwner, userID)
	cals, err := a.svc.ListCalendars(ctx, campaignID, v)
	if err != nil {
		return 0, "", err
	}
	for i := range cals {
		if !cals[i].AskAtNightEnd {
			continue
		}
		got, err := a.svc.ListLookBack(ctx, cals[i].ID, campaignID, v)
		if err != nil {
			return 0, "", err
		}
		if n := len(got.Events); n > 0 {
			return n, "/campaigns/" + url.PathEscape(campaignID) + "/calendars/" + url.PathEscape(cals[i].ID) + "/view?look=back", nil
		}
	}
	return 0, "", nil
}
