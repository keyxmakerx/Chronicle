package app

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// logbookPagesStub opens every page but "hidden", and keeps one page's picture
// for the Director's team.
type logbookPagesStub struct{}

func (logbookPagesStub) FilterViewableEntityIDs(_ context.Context, _ string, ids []string, _ int, _ string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = id != "hidden"
	}
	return out, nil
}

func (logbookPagesStub) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return map[string]bool{"kept": true}
}

func (logbookPagesStub) InCampaign(_ context.Context, _ string, ids []string) (map[string]entities.PageCard, error) {
	out := map[string]entities.PageCard{}
	for _, id := range ids {
		out[id] = entities.PageCard{ID: id, Name: id, ImagePath: "pic"}
	}
	return out, nil
}

// A page's picture is beside a night only for a reader its layout shows it to;
// its name stays.
func TestLogbookPages_KeptPicture(t *testing.T) {
	a := &logbookPagesAdapter{svc: logbookPagesStub{}, cards: logbookPagesStub{}}
	for role, want := range map[int]string{permissions.RoleOwner: "pic", permissions.RoleScribe: "", permissions.RolePlayer: "", permissions.RoleNone: ""} {
		got, err := a.LogbookPages(context.Background(), "c", []string{"open", "kept", "hidden"}, role, "u")
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got["open"].Image != "pic" || got["kept"].Name != "kept" || got["kept"].Image != want {
			t.Errorf("role %d: %+v", role, got)
		}
	}
}
