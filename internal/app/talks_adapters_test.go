package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
	"github.com/keyxmakerx/chronicle/internal/plugins/talks"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

type talkBus struct{ sent []*ws.Message }

func (b *talkBus) Publish(m *ws.Message) { b.sent = append(b.sent, m) }

// Players hear that a talk moved, and nothing else about it.
func TestTalksPublisher(t *testing.T) {
	for _, everyone := range []bool{true, false} {
		b := &talkBus{}
		talksPublisher{bus: b}.Changed("c", everyone)
		m := b.sent[0]
		if m.Public != everyone || m.RequiresDM == everyone {
			t.Errorf("everyone=%v: Public %v, RequiresDM %v", everyone, m.Public, m.RequiresDM)
		}
		raw, _ := json.Marshal(m)
		want := map[bool]string{true: `{"type":"talk.changed","campaignId":"c"}`, false: `{"type":"talk.changed","campaignId":"c","requiresDm":true}`}[everyone]
		if string(raw) != want {
			t.Errorf("sent %s, want %s", raw, want)
		}
		if len(m.Sources) != 1 || m.Sources[0] != ws.BrowserSource {
			t.Errorf("sent to %v, want browsers only", m.Sources)
		}
	}
}

type talkEntities struct {
	e     *entities.Entity
	asked []int
}

func (f *talkEntities) GetByID(context.Context, string) (*entities.Entity, error) { return f.e, nil }
func (f *talkEntities) FilterViewableEntityIDs(_ context.Context, _ string, ids []string, role int, _ string) (map[string]bool, error) {
	f.asked = append(f.asked, role)
	return map[string]bool{ids[0]: role >= permissions.RoleOwner}, nil
}

func TestTalksPages(t *testing.T) {
	img := "2026/01/abc-def.webp"
	f := &talkEntities{e: &entities.Entity{ID: "npc", CampaignID: "c", Name: "Hadrun", ImagePath: &img}}
	p, err := talksPages{svc: f}.Page(context.Background(), "c", "npc")
	if err != nil || p.Picture != "abc-def" || p.Players {
		t.Errorf("page %+v, %v", p, err)
	}
	// Whether players can open it is asked as a plain player.
	if len(f.asked) != 1 || f.asked[0] != permissions.RolePlayer {
		t.Errorf("asked as %v", f.asked)
	}
	if _, err := (talksPages{svc: f}).Page(context.Background(), "other", "npc"); err == nil {
		t.Error("another campaign's page was found")
	}
	if (talksPages{svc: f}).MayOpen(context.Background(), "c", "npc", talks.Viewer{UserID: "p"}) {
		t.Error("a player may open a hidden page")
	}
}

type talkPower struct{ line rolls.PowerRollLine }

func (f talkPower) PowerRollOn(context.Context, string, string, string, bool) (rolls.PowerRollLine, error) {
	return f.line, nil
}

type talkTable struct {
	in   rolls.TableInput
	made int
}

func (f *talkTable) Table(_ context.Context, _ string, _ rolls.Viewer, in rolls.TableInput) (*rolls.View, error) {
	f.in, f.made = in, f.made+1
	total := 14
	return &rolls.View{Dice: []rolls.Die{{Value: 4}, {Value: 6}}, Total: &total}, nil
}

func TestTalksRoller(t *testing.T) {
	two := 2
	line := rolls.PowerRollLine{Declared: true, Dice: "2d10", HeroID: "vessa", Characteristics: []rolls.PowerStat{{Key: "presence", Label: "Presence", Value: &two}, {Key: "reason", Label: "Reason"}}}
	table := &talkTable{}
	r := &talksRoller{rolls: table, power: talkPower{line}}
	v := talks.Viewer{UserID: "p", Name: "Pat"}
	made, err := r.Roll(context.Background(), "c", v, "vessa", "presence", 2)
	if err != nil {
		t.Fatal(err)
	}
	// The label is in everyone's roll log: never the NPC, never the argument.
	if table.in.Formula != "2d10+4" || table.in.Label != "A talk, Presence" || table.in.Mode != rolls.ModePublic {
		t.Errorf("rolled %+v", table.in)
	}
	if made.Total != 14 || made.Natural != 10 || made.StatValue != 2 {
		t.Errorf("made %+v", made)
	}
	for name, call := range map[string]func() error{
		"another player's hero":     func() error { _, err := r.Roll(context.Background(), "c", v, "torren", "presence", 0); return err },
		"a number not on the sheet": func() error { _, err := r.Roll(context.Background(), "c", v, "vessa", "reason", 0); return err },
		"an unknown characteristic": func() error { _, err := r.Roll(context.Background(), "c", v, "vessa", "luck", 0); return err },
	} {
		if call() == nil {
			t.Errorf("%s: rolled", name)
		}
	}
	if table.made != 1 {
		t.Errorf("threw %d times, want 1", table.made)
	}
}
