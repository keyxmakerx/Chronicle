package quests

import (
	"context"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/patch"
)

func TestHandOutClaims(t *testing.T) {
	svc := newQuestEnv().svc
	ctx := context.Background()
	dm := Viewer{UserID: "u", IsDM: true, MemberRole: 3, VisibilityRole: 3}
	amount := 100.0
	rewards := []Reward{
		{ID: "gold", Kind: "money", Text: "100 gold", Amount: &amount},
		{ID: "ring", Kind: "item", Text: "Ring", EntityID: "boss"},
	}
	saved, err := svc.Put(ctx, camp, qid, dm, QuestPatch{Version: patch.Of(0), Rewards: patch.Of(rewards)})
	if err != nil {
		t.Fatal(err)
	}

	claim := func(reward, who string, amt int64) (bool, error) {
		out, err := svc.ClaimStep(ctx, camp, qid, dm, PaidStep{RewardID: reward, CharacterID: who, Amount: amt})
		if err != nil {
			return false, err
		}
		return out.Claimed, nil
	}
	tests := []struct {
		name, reward, who string
		amount            int64
		claimed, refused  bool
	}{
		{"first payment", "gold", "ann", 5000, true, false},
		{"the same step again", "gold", "ann", 5000, false, false},
		{"a second share", "gold", "bo", 3000, true, false},
		{"more than the reward", "gold", "cy", 3000, false, true},
		{"the item", "ring", "ann", 0, true, false},
		{"the item to someone else", "ring", "bo", 0, false, false},
		{"no such reward", "gone", "ann", 0, false, true},
	}
	for _, tt := range tests {
		got, err := claim(tt.reward, tt.who, tt.amount)
		if (err != nil) != tt.refused || got != tt.claimed {
			t.Errorf("%s: claimed %v, err %v", tt.name, got, err)
		}
	}

	// Claims move the version, so an older copy cannot save over them.
	if _, err := svc.Put(ctx, camp, qid, dm, QuestPatch{Version: patch.Of(saved.Version), HandedOut: patch.Of(true)}); err == nil {
		t.Error("a save from before the claims was accepted")
	}

	if _, err := svc.ReleaseStep(ctx, camp, qid, dm, PaidStep{RewardID: "gold", CharacterID: "ann"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := claim("gold", "ann", 5000); err != nil || !ok {
		t.Errorf("a refused payment could not be claimed again: %v %v", ok, err)
	}
	got, err := svc.Get(ctx, camp, qid, dm)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.(*DMQuestView).Paid); n != 3 {
		t.Errorf("paid steps = %d, want 3", n)
	}
	if _, err := svc.ClaimStep(ctx, camp, qid, Viewer{MemberRole: 1, VisibilityRole: 1}, PaidStep{RewardID: "gold", CharacterID: "ann"}); err == nil {
		t.Error("a player claimed a step")
	}
}
