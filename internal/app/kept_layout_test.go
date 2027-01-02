package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/trackers"
)

// keptLayouts answers pages by id and which kinds of block a page keeps.
type keptLayouts struct {
	entities.EntityService
	pages map[string]*entities.Entity
	kept  map[string]bool // "page|block"
	err   error
}

func (k *keptLayouts) GetByID(_ context.Context, id string) (*entities.Entity, error) {
	if k.err != nil {
		return nil, k.err
	}
	if e, ok := k.pages[id]; ok {
		return e, nil
	}
	return nil, apperror.NewNotFound("page")
}

func (k *keptLayouts) KeptFromPlayers(_ context.Context, block string, pages ...*entities.Entity) map[string]bool {
	out := map[string]bool{}
	for _, e := range pages {
		if k.kept[e.ID+"|"+block] {
			out[e.ID] = true
		}
	}
	return out
}

// A tracker asks the layout about the Trackers block, and a recipe's tracker
// about its recipe. A page that is gone or foreign keeps everything.
func TestTrackersLayoutKeeps(t *testing.T) {
	svc := &keptLayouts{
		pages: map[string]*entities.Entity{"a": {ID: "a", CampaignID: "c"}, "b": {ID: "b", CampaignID: "c"}, "far": {ID: "far", CampaignID: "z"}},
		kept:  map[string]bool{"a|" + entities.TrackersBlock: true, "b|" + entities.RecipeTrackers("r1"): true},
	}
	ad := &trackersEntityAdapter{svc: svc}
	for _, tt := range []struct {
		page, owner string
		want        bool
	}{
		{"a", "", true}, {"b", "", false},
		{"b", recipeOwnerPrefix("r1") + "tracker:x", true}, {"b", recipeOwnerPrefix("r2") + "tracker:x", false},
		{"far", "", true}, {"gone", "", true},
	} {
		if got, err := ad.LayoutKeeps(context.Background(), "c", tt.page, tt.owner); err != nil || got != tt.want {
			t.Errorf("%s %q: %v %v, want %v", tt.page, tt.owner, got, err, tt.want)
		}
	}
	svc.err = errors.New("down")
	if _, err := ad.LayoutKeeps(context.Background(), "c", "a", ""); err == nil {
		t.Error("a failed read was answered")
	}
}

func TestKeptItemHoldersAdapter(t *testing.T) {
	sam := "sam"
	svc := &keptLayouts{
		pages: map[string]*entities.Entity{"hero": {ID: "hero", CampaignID: "c", OwnerUserID: &sam}, "open": {ID: "open", CampaignID: "c"}, "far": {ID: "far", CampaignID: "z"}},
		kept:  map[string]bool{"hero|" + entities.BlockCharacterItems: true},
	}
	ids := []string{"hero", "open", "far", "gone"}
	for user, hero := range map[string]bool{"sam": false, "ilse": true, "": true} {
		got, err := (&entityAccessAdapter{svc: svc}).KeptItemHolders(context.Background(), "c", user, ids)
		if err != nil || got["hero"] != hero || got["open"] || !got["far"] || !got["gone"] {
			t.Errorf("%q: %v %v", user, got, err)
		}
	}
}

// The live message a page sends the Director's team names what its layout
// keeps, on a copy: the page the publisher was handed is not touched.
func TestPublishEntityEvent_NamesKeptParts(t *testing.T) {
	e := &entities.Entity{ID: "a", CampaignID: "c"}
	bus := &captureBus{}
	(&entityEventPublisherAdapter{bus: bus, layouts: &keptLayouts{kept: map[string]bool{"a|entry": true}}}).PublishEntityEvent("updated", "c", "a", e)
	if !bus.last.RequiresDM || !strings.Contains(string(bus.last.Payload), `"kept_from_players":["words"]`) {
		t.Errorf("sent %s (Director only: %v)", bus.last.Payload, bus.last.RequiresDM)
	}
	if e.KeptFromPlayers != nil {
		t.Error("the page itself was changed")
	}
}

// A turn of the world tells players of a clock only when they are shown it.
func TestClockFrom_KeptByLayout(t *testing.T) {
	for _, tt := range []struct {
		t    trackers.TrackerView
		want bool
	}{
		{trackers.TrackerView{Visibility: trackers.SeeEveryone}, true},
		{trackers.TrackerView{Visibility: trackers.SeeEveryone, LayoutKeeps: true}, false},
		{trackers.TrackerView{Visibility: trackers.SeeDirectors}, false},
	} {
		if got := clockFrom(tt.t).Shown; got != tt.want {
			t.Errorf("%+v shown = %v, want %v", tt.t, got, tt.want)
		}
	}
}
