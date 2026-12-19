package app

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/syncapi"
	"github.com/keyxmakerx/chronicle/internal/systems"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

type followSystems struct{ m *systems.SystemManifest }

func (f *followSystems) EnabledSystem(context.Context, string) systems.System {
	return fakeSystem{manifest: f.m}
}

func followManifest(class string) *systems.SystemManifest {
	return &systems.SystemManifest{ID: "ds", CompanionFollowsHero: json.RawMessage(
		`[{"hero_class_field":"class","hero_class_value":"` + class + `","copies":[{"hero_field":"stamina_max","companion_field":"stamina"}]}]`)}
}

// The parsed-rules cache keeps one entry per system: a reloaded manifest
// replaces its entry rather than adding another, and serves its new rules.
func TestCompanionFollowSourceCacheIsBounded(t *testing.T) {
	sys := &followSystems{m: followManifest("Beastheart")}
	src := &companionFollowSource{}
	src.setSystems(sys)

	first := src.CompanionFollowRules(context.Background(), "c1")
	if len(first) != 1 || first[0].HeroClassValue != "Beastheart" || first[0].Copies[0].CompanionField != "stamina" {
		t.Fatalf("rules = %+v", first)
	}
	sys.m = followManifest("Fury") // a reload makes a new manifest
	if got := src.CompanionFollowRules(context.Background(), "c1"); got[0].HeroClassValue != "Fury" {
		t.Errorf("a reloaded manifest still served %q", got[0].HeroClassValue)
	}
	n := 0
	src.parsed.Range(func(_, _ any) bool { n++; return true })
	if n != 1 {
		t.Errorf("cache holds %d entries after a reload, want 1", n)
	}
}

type recordingFeed struct {
	mu   sync.Mutex
	rows [][4]string
}

func (r *recordingFeed) Append(_ context.Context, campaignID, resourceType, resourceID, op string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows = append(r.rows, [4]string{campaignID, resourceType, resourceID, op})
	return int64(len(r.rows)), nil
}
func (r *recordingFeed) MarkGap(context.Context, string) error { return nil }

type dropBus struct{}

func (dropBus) Publish(*ws.Message) {}

// The announcement a hero's write makes for each companion goes through the
// same adapter and recording bus as any page write, so it lands in the feed
// GET /sync/changes serves: a client that was offline re-reads the companion
// on catch-up, and a replay only re-reads.
func TestCompanionAnnouncementLandsInChangeFeed(t *testing.T) {
	feed := &recordingFeed{}
	pub := &entityEventPublisherAdapter{bus: syncapi.NewRecordingEventBus(dropBus{}, feed)}
	pub.PublishEntityEvent("updated", "c1", "hawk", &entities.Entity{ID: "hawk", CampaignID: "c1"})
	want := [4]string{"c1", "entity", "hawk", "updated"}
	var updates int
	for _, row := range feed.rows {
		if row == want {
			updates++
		}
	}
	if updates != 1 {
		t.Errorf("feed rows = %v, want one %v", feed.rows, want)
	}
}

// The served overlay is for pages that are only read. A path that reads a
// page and writes the whole map back (the web editor, the sheet) must stay on
// the raw service, or a save would store served numbers. This pins that
// servedEntities reaches exactly the two serving paths.
func TestServedEntitiesOnlyReachServingPaths(t *testing.T) {
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	var uses []string
	for _, line := range strings.Split(string(src), "\n") {
		if strings.Contains(line, "servedEntities") && !strings.HasPrefix(strings.TrimSpace(line), "//") {
			uses = append(uses, strings.TrimSpace(line))
		}
	}
	want := []string{
		"servedEntities := entities.NewCompanionFollowReader(entityService, companionFollow)",
		"syncAPIHandler := syncapi.NewAPIHandler(syncService, servedEntities, campaignService, relService)",
		"encounterPages := &encountersPageAdapter{svc: servedEntities,",
	}
	if len(uses) != len(want) {
		t.Fatalf("servedEntities is used on %d lines, want %d:\n%s", len(uses), len(want), strings.Join(uses, "\n"))
	}
	for i, w := range want {
		if !strings.HasPrefix(uses[i], w) {
			t.Errorf("use %d = %q, want it to start %q", i, uses[i], w)
		}
	}
}
