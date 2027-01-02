package aiplug

import (
	"context"
	"testing"
	"time"
)

func TestNight(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	zone := func(context.Context, string, string) *time.Location { return chicago }
	tests := []struct {
		name     string
		fields   map[string]any
		zone     NightZone
		from, to string
		ok, bad  bool
	}{
		{name: "no night asked for", fields: map[string]any{"date": "2026-12-12"}},
		{name: "the table's own noon to noon", fields: map[string]any{"night": "2026-12-12"}, zone: zone, ok: true,
			from: "2026-12-12T18:00:00Z", to: "2026-12-13T18:00:00Z"},
		{name: "a clock change inside the night still ends at noon", fields: map[string]any{"night": "2026-10-31"}, zone: zone, ok: true,
			from: "2026-10-31T17:00:00Z", to: "2026-11-01T18:00:00Z"},
		{name: "UTC when the zone is not known", fields: map[string]any{"night": "2026-12-12"}, ok: true,
			from: "2026-12-12T12:00:00Z", to: "2026-12-13T12:00:00Z"},
		{name: "not a day", fields: map[string]any{"night": "last one"}, bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, to, ok, err := Night(context.Background(), "c1", Record{Fields: tt.fields}, tt.zone)
			if (err != nil) != tt.bad || ok != tt.ok {
				t.Fatalf("ok %v, err %v", ok, err)
			}
			if ok && (from.Format(time.RFC3339) != tt.from || to.Format(time.RFC3339) != tt.to) {
				t.Errorf("got %s to %s", from.Format(time.RFC3339), to.Format(time.RFC3339))
			}
		})
	}
}
