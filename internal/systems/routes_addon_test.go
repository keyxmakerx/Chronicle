package systems

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/addons"
)

type addonSwitch struct {
	addons.AddonService
	on  bool
	err error
}

func (a addonSwitch) IsEnabledForCampaign(context.Context, string, string) (bool, error) {
	return a.on, a.err
}

// A switch that can't be read must not let a system the campaign turned off
// answer.
func TestRequireSystemAddon(t *testing.T) {
	tests := []struct {
		name     string
		sw       addonSwitch
		accept   string
		wantCode int // 0 means the request goes through
	}{
		{"switched on", addonSwitch{on: true}, "", 0},
		{"unreadable, a page", addonSwitch{err: errors.New("db down")}, "", http.StatusServiceUnavailable},
		{"unreadable, a widget's call", addonSwitch{err: errors.New("db down")}, "application/json", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.accept != "" {
				req.Header.Set("Accept", tt.accept)
			}
			c := echo.New().NewContext(req, httptest.NewRecorder())
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "camp"}, {Name: "mod", Value: "drawsteel"}})
			through := false
			err := requireSystemAddon(tt.sw, nil)(func(*echo.Context) error { through = true; return nil })(c)
			var ae *apperror.AppError
			got := 0
			if errors.As(err, &ae) {
				got = ae.Code
			}
			if got != tt.wantCode || through != (tt.wantCode == 0) {
				t.Errorf("went through = %v, err = %v; want code %d", through, err, tt.wantCode)
			}
		})
	}
}
