package dmscreen

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

var errLevelUpsUnavailable = errors.New("level-up store or settings not wired")

// StartLevelUp records a level-up night. It writes only level-up records:
// the hero's sheet and any hold on it are the player flow's to touch, so a
// hero changes only when its player finishes or the Director allows.
func (s *service) StartLevelUp(ctx context.Context, campaignID string, v Viewer, in StartLevelUpInput) (int, error) {
	if !v.IsOwner() {
		return 0, apperror.NewForbidden("the DM Screen is for the people running this campaign")
	}
	if s.src.LevelUps == nil || s.src.LevelUpSettings == nil || s.src.Party == nil {
		return 0, apperror.NewInternalMessage("level-ups are not available right now", errLevelUpsUnavailable)
	}
	if _, wantsSelf := in.SelfServe.Get(); wantsSelf && !v.Layouts {
		// Campaign settings are the owner's, as for the other campaign switches.
		return 0, apperror.NewForbidden("only the campaign owner can change who may level up on their own")
	}
	heroes, err := s.src.Party.Heroes(ctx, campaignID, v)
	if err != nil {
		return 0, err
	}
	known := map[string]HeroView{}
	for _, h := range heroViews(nil, heroes, nil, nil) {
		known[h.ID] = h
	}
	var items []LevelUpItem
	seen := map[string]bool{}
	for _, hi := range in.Heroes {
		id := hi.ID
		if seen[id] {
			continue
		}
		seen[id] = true
		h, ok := known[id]
		if !ok {
			return 0, apperror.NewBadRequest("that hero is not in this campaign's party")
		}
		// Each hero has its own target, so one already ahead of the party
		// can still be levelled alone.
		from := heroLevelNum(h.Level)
		to := hi.Target
		if to == 0 {
			to = ownTarget(h.Level)
		}
		if to <= from || to < 2 || to > maxLevelUpTarget {
			return 0, apperror.NewBadRequest(fmt.Sprintf("%s can go to a level above %d, up to %d", h.Name, from, maxLevelUpTarget))
		}
		items = append(items, LevelUpItem{ID: uuid.NewString(), EntityID: id, From: from, To: to, Status: LevelUpOpen})
	}
	if len(items) == 0 {
		return 0, apperror.NewBadRequest("pick at least one hero to level up")
	}

	members, err := s.src.LevelUpSettings.Members(ctx, campaignID)
	if err != nil {
		return 0, err
	}
	memberSet := make(map[string]bool, len(members))
	for _, m := range members {
		memberSet[m.UserID] = true
	}
	groupSet, err := s.groupsNamed(ctx, campaignID, in.Extras)
	if err != nil {
		return 0, err
	}
	extras, err := validateExtras(in.Extras, memberSet, groupSet)
	if err != nil {
		return 0, err
	}

	night := &LevelUpNight{
		ID: uuid.NewString(), CampaignID: campaignID, Extras: extras,
		CheckPicks: in.CheckPicks.Val(true), CreatedBy: v.UserID, Items: items,
	}
	if err := s.src.LevelUps.Start(ctx, night); err != nil {
		return 0, err
	}
	// Told as soon as the records exist, before the switch below can fail the
	// call, since the night has started either way.
	for _, it := range items {
		s.publishReady(campaignID, known[it.EntityID].PlayerUserID, it.EntityID, it.ID, it.To)
	}
	// The setting is written after the records, so a refused start never
	// flips a campaign switch.
	if on, ok := in.SelfServe.Get(); ok {
		if err := s.src.LevelUpSettings.SetSelfServe(ctx, campaignID, on); err != nil {
			// The records are already saved, so say that instead of a
			// failed start the Director would retry.
			return 0, apperror.NewInternalMessage("The level-up night started, but the self-serve switch did not change. Set it on Campaign settings.", err)
		}
	}
	return len(items), nil
}

// groupsNamed is the set of group ids the extras name that exist in this
// campaign. A read error is the Director's to retry, not a reason to treat
// the group as missing; with no groups wired the set is empty, so a group
// extra is refused.
func (s *service) groupsNamed(ctx context.Context, campaignID string, extras []LevelUpExtra) (map[string]bool, error) {
	set := map[string]bool{}
	if s.src.PlayerGroups == nil {
		return set, nil
	}
	for _, e := range extras {
		id := e.Audience.GroupID
		if e.Audience.Kind != audienceGroup || id == "" || set[id] {
			continue
		}
		_, found, err := s.src.PlayerGroups.Members(ctx, campaignID, id)
		if err != nil {
			return nil, err
		}
		if found {
			set[id] = true
		}
	}
	return set, nil
}

// WithdrawLevelUp sets one hero's open or waiting level-up aside.
func (s *service) WithdrawLevelUp(ctx context.Context, campaignID string, v Viewer, id string) error {
	if !v.IsOwner() {
		return apperror.NewForbidden("the DM Screen is for the people running this campaign")
	}
	if s.src.LevelUps == nil {
		return apperror.NewInternalMessage("level-ups are not available right now", errLevelUpsUnavailable)
	}
	ok, err := s.src.LevelUps.Withdraw(ctx, campaignID, id)
	if err != nil {
		return err
	}
	if !ok {
		return apperror.NewNotFound("that level-up is not open")
	}
	return nil
}

// levelUpView fills the party card's level-up control, or nil when the
// table or settings are not wired or there are no heroes. It marks the
// heroes with a live level-up, then those below the target, in party, which
// draws their pills. A failed read of the live rows leaves the card as if no
// night were open rather than hiding the control.
func (s *service) levelUpView(ctx context.Context, campaignID string, v Viewer, party []HeroView, warn func(string, error)) *LevelUpView {
	if s.src.LevelUps == nil || s.src.LevelUpSettings == nil || len(party) == 0 {
		return nil
	}
	self, err := s.src.LevelUpSettings.SelfServe(ctx, campaignID)
	if err != nil {
		warn("level-up settings", err)
	}
	live, err := s.src.LevelUps.Live(ctx, campaignID)
	if err != nil {
		warn("level-ups", err)
	}
	markOffered(party, live)
	lu := buildLevelUpView(party, v.Layouts, self)
	if s.src.PlayerGroups != nil && v.IsOwner() {
		groups, err := s.src.PlayerGroups.List(ctx, campaignID)
		if err != nil {
			warn("player groups", err)
		}
		lu.Groups = groups
		lu.GroupsOn = true
	}
	markReady(party, lu.Target)
	return lu
}
