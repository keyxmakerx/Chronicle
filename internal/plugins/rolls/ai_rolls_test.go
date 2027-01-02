package rolls

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/aiplug"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// aiRollLog is a log with one roll of every audience, over two days.
func aiRollLog(t *testing.T) *AIRolls {
	t.Helper()
	s, repo, _ := newTestService()
	day1 := time.Date(2026, 10, 27, 20, 5, 0, 0, time.UTC)
	day2 := time.Date(2026, 10, 28, 19, 30, 0, 0, time.UTC)
	total := func(n int) int { return n }
	repo.rolls = []Roll{
		{ID: "a", CampaignID: "c1", RollerID: "u-player", RollerName: "Kai", Label: "Old roll", Formula: "2d10", Mode: ModePublic, Total: 9, CreatedAt: day1},
		{ID: "b", CampaignID: "c1", RollerID: "u-player", RollerName: "Kai", Label: "Might test", Formula: "2d10+2", Mode: ModePublic, Total: total(17),
			Dice: []Die{{Sides: 10, Value: 10, Crit: "succ"}, {Sides: 10, Value: 5}}, Outcome: "Tier 3", CreatedAt: day2},
		{ID: "c", CampaignID: "c1", RollerID: "u-dm", RollerName: "Director", Label: "Secret ambush", Formula: "1d6", Mode: ModeGM, Total: 4, CreatedAt: day2.Add(time.Minute)},
		{ID: "d", CampaignID: "c1", RollerID: "u-dm", RollerName: "Director", Label: "Hidden trap", Formula: "1d20", Mode: ModeBlind, Total: 19, CreatedAt: day2.Add(2 * time.Minute)},
		{ID: "e", CampaignID: "c1", RollerID: "u-player", RollerName: "Kai", Label: "Blind guess", Formula: "1d20", Mode: ModeBlind, Total: 12, CreatedAt: day2.Add(3 * time.Minute)},
		{ID: "f", CampaignID: "c1", RollerID: "u-other", RollerName: "Mara", Label: "Private note roll", Formula: "1d4", Mode: ModeSelf, Total: 3, CreatedAt: day2.Add(4 * time.Minute)},
		{ID: "g", CampaignID: "c1", RollerID: "u-other", RollerName: "Mara", Label: "Mara jump", Formula: "1d6", Mode: ModePublic, Total: 5, CreatedAt: day2.Add(5 * time.Minute)},
	}
	return NewAIRolls(s)
}

func TestAIRolls(t *testing.T) {
	l := aiRollLog(t)
	director := aiplug.Actor{UserID: "u-dm", Role: int(permissions.RoleOwner)}
	kai := aiplug.Actor{UserID: "u-player", Role: int(permissions.RolePlayer), ReadsOwnNotes: true}
	ownerSafe := aiplug.Actor{UserID: "u-dm", Role: int(permissions.RolePlayer)}

	tests := []struct {
		name    string
		actor   aiplug.Actor
		fields  map[string]any
		want    []string
		notWant []string
		wantErr bool
	}{
		{name: "the Director reads Director-only and blind rolls, with modes", actor: director,
			want:    []string{"Secret ambush", "mode gm", "Hidden trap", "total 19", "mode blind", "Might test", "mode public", "dice d10=10 d10=5", "crit success", "Tier 3", "total 17"},
			notWant: []string{"Private note roll"}},
		{name: "a player reads public rolls and their own blind roll as a stub", actor: kai,
			want:    []string{"Might test", "Mara jump", "Blind guess", "blind roll, result hidden"},
			notWant: []string{"Secret ambush", "Hidden trap", "Private note roll", "mode ", "total 12"}},
		{name: "the owner's players-view key reads the public log alone", actor: ownerSafe,
			want:    []string{"Might test"},
			notWant: []string{"Secret ambush", "Hidden trap", "Blind guess", "Private note roll", "mode "}},
		{name: "a day keeps only that day's rolls, as times", actor: kai, fields: map[string]any{"date": "2026-10-27"},
			want: []string{"Old roll", "20:05"}, notWant: []string{"Might test"}},
		{name: "who keeps one roller", actor: kai, fields: map[string]any{"who": "mara"},
			want: []string{"Mara jump"}, notWant: []string{"Might test"}},
		{name: "a game night runs past midnight", actor: kai, fields: map[string]any{"night": "2026-10-28"},
			want: []string{"Might test", "the night of 2026-10-28"}, notWant: []string{"Old roll"}},
		{name: "night and date together are refused", actor: kai, fields: map[string]any{"night": "2026-10-28", "date": "2026-10-28"}, wantErr: true},
		{name: "a bad day is refused", actor: kai, fields: map[string]any{"date": "last tuesday"}, wantErr: true},
		{name: "a day with no rolls says so", actor: kai, fields: map[string]any{"date": "2020-01-01"}, want: []string{"No rolls to show"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, text, err := l.Answer(context.Background(), "c1", tt.actor, aiplug.Record{Fields: tt.fields})
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			for _, w := range tt.want {
				if !strings.Contains(text, w) {
					t.Errorf("answer lacks %q:\n%s", w, text)
				}
			}
			for _, w := range tt.notWant {
				if strings.Contains(text, w) {
					t.Errorf("answer holds %q:\n%s", w, text)
				}
			}
		})
	}
}

// Newest first, and a long log is cut with a note.
func TestAIRollsOrderAndCut(t *testing.T) {
	s, repo, _ := newTestService()
	base := time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)
	for i := 0; i < aiRollsRecent+5; i++ {
		repo.rolls = append(repo.rolls, Roll{ID: string(rune('A' + i%26)), CampaignID: "c1", RollerName: "Kai", Label: "r", Formula: "1d6", Mode: ModePublic, CreatedAt: base.Add(time.Duration(i) * time.Minute)})
	}
	_, text, err := NewAIRolls(s).Answer(context.Background(), "c1", aiplug.Actor{Role: int(permissions.RolePlayer)}, aiplug.Record{})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(text, "\n- 28 Oct"); got != aiRollsRecent {
		t.Errorf("%d rolls listed, want %d:\n%s", got, aiRollsRecent, text)
	}
	if !strings.Contains(text, "older rolls") {
		t.Error("a cut log must say there are older rolls")
	}
	// The newest roll is minute 104 (01:44), the oldest kept is minute 5.
	if newest, oldest := strings.Index(text, "28 Oct 01:44"), strings.Index(text, "28 Oct 00:05"); newest < 0 || oldest < 0 || newest > oldest {
		t.Errorf("not newest first (%d, %d)", newest, oldest)
	}
}

func TestAIRollsTool(t *testing.T) {
	info := (&AIRolls{}).LookupInfo()
	if info.Tool.Name != "rolls" || info.Tool.Title != "Rolls" || info.Tool.Did != "Looked at the roll log" || info.Tool.Owner {
		t.Errorf("tool: %+v", info.Tool)
	}
}
