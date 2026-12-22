// The record of which hand-out steps have been paid. A step is claimed on the
// sheet before the Armory pays it, so a second press, a reopened page or a
// second Director skips it instead of paying again.
package quests

import (
	"context"
	"encoding/json"
	"math"
	"slices"
)

// claimAttempts bounds the retries when another save lands between a claim's
// read and its write.
const claimAttempts = 8

// PaidStep is one reward paid to one character. Amount is the money share in
// hundredths; 0 for an item.
type PaidStep struct {
	RewardID    string `json:"rewardId"`
	CharacterID string `json:"characterId"`
	Amount      int64  `json:"amount,omitempty"`
}

// StepClaim answers a claim or release: Claimed is false when the step was
// already paid, and Version is the sheet's version afterwards.
type StepClaim struct {
	Claimed bool `json:"claimed"`
	Version int  `json:"version"`
}

func (s *questService) ClaimStep(ctx context.Context, campaignID, entityID string, v Viewer, step PaidStep) (*StepClaim, error) {
	return s.editPaid(ctx, campaignID, entityID, v, step, func(q *Quest) (bool, error) {
		i := slices.IndexFunc(q.Rewards, func(r Reward) bool { return r.ID == step.RewardID })
		if i < 0 {
			return false, errInvalid("that reward is no longer on the quest")
		}
		r := q.Rewards[i]
		var sum int64
		for _, p := range q.Paid {
			if p.RewardID != step.RewardID {
				continue
			}
			// An item goes to one character, so any payment of it counts.
			if r.Kind == "item" || p.CharacterID == step.CharacterID {
				return false, nil
			}
			sum += p.Amount
		}
		switch r.Kind {
		case "item":
			step.Amount = 0
		case "money":
			if r.Amount == nil || step.Amount <= 0 {
				return false, errInvalid("there is no amount to pay")
			}
			// Two people splitting the same money differently must not add
			// up to more than the reward.
			if sum+step.Amount > int64(math.Round(*r.Amount*100)) {
				return false, errInvalid("some of " + r.Text + " has already been paid; this would pay more than the reward")
			}
		default:
			return false, errInvalid("that reward is not one to hand out")
		}
		q.Paid = append(q.Paid, step)
		return true, nil
	})
}

func (s *questService) ReleaseStep(ctx context.Context, campaignID, entityID string, v Viewer, step PaidStep) (*StepClaim, error) {
	return s.editPaid(ctx, campaignID, entityID, v, step, func(q *Quest) (bool, error) {
		n := len(q.Paid)
		q.Paid = slices.DeleteFunc(q.Paid, func(p PaidStep) bool {
			return p.RewardID == step.RewardID && p.CharacterID == step.CharacterID
		})
		if len(q.Paid) == n {
			return false, nil
		}
		// Someone may have marked it all handed out while this was pending.
		q.HandedOut = false
		return true, nil
	})
}

// editPaid applies edit to the stored sheet, retrying on a lost race. edit
// returns false to leave the sheet as it is.
func (s *questService) editPaid(ctx context.Context, campaignID, entityID string, v Viewer, step PaidStep, edit func(*Quest) (bool, error)) (*StepClaim, error) {
	if !v.IsDM {
		return nil, errForbidden("only the campaign owner or a member with DM access may do this")
	}
	ent, err := s.requireViewable(ctx, campaignID, entityID, v)
	if err != nil {
		return nil, err
	}
	if step.RewardID == "" || step.CharacterID == "" || len(step.RewardID) > 64 || len(step.CharacterID) > 64 {
		return nil, errInvalid("a reward and a character are required")
	}
	for range claimAttempts {
		q, version, err := s.load(ctx, campaignID, ent)
		if err != nil {
			return nil, err
		}
		changed, err := edit(&q)
		if err != nil {
			return nil, err
		}
		if !changed {
			return &StepClaim{Claimed: false, Version: version}, nil
		}
		data, err := json.Marshal(q)
		if err != nil {
			return nil, apperrorInternal(err)
		}
		saved, err := s.repo.Save(ctx, campaignID, entityID, data, version, v.UserID)
		if err != nil {
			return nil, apperrorInternal(err)
		}
		if saved {
			return &StepClaim{Claimed: true, Version: version + 1}, nil
		}
	}
	return nil, errBusy()
}
