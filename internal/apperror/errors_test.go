package apperror

import (
	"fmt"
	"testing"

	"github.com/labstack/echo/v5"
)

// TestStatusCodeReadByEcho pins that echo.StatusCode reads a domain error's
// code, bare or wrapped: the sync API's request log and the request logger
// take the status from it before the error handler runs.
func TestStatusCodeReadByEcho(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"not found", NewNotFound("x"), 404},
		{"forbidden", NewForbidden("x"), 403},
		{"bad request", NewBadRequest("x"), 400},
		{"internal", NewInternal(fmt.Errorf("db")), 500},
		{"wrapped", fmt.Errorf("outer: %w", NewConflict("x")), 409},
	}
	for _, tc := range cases {
		if got := echo.StatusCode(tc.err); got != tc.want {
			t.Errorf("%s: echo.StatusCode = %d, want %d", tc.name, got, tc.want)
		}
	}
}
