package decks

// slip.go is who a card may be slipped to: another hero with a player, whose
// page the giver may open, so a hidden hero is never named by the list or by
// a refusal.

import "context"

const slipWho = "choose another hero to give the card to"

// slipTarget checks the hero a card is slipped to and returns their id.
func (s *service) slipTarget(ctx context.Context, campaignID, from, heroID string, v Viewer) (string, error) {
	if !validToken(heroID) || heroID == from {
		return "", errInvalid(slipWho)
	}
	people, err := s.members(ctx, campaignID)
	if err != nil {
		return "", apperrorInternal(err)
	}
	owner, err := s.ownerOf(ctx, campaignID, heroID, people)
	if err != nil {
		return "", apperrorInternal(err)
	}
	if owner == "" {
		return "", errInvalid(slipWho)
	}
	if !v.Director {
		may, err := s.heroes.Viewable(ctx, campaignID, heroID, v)
		if err != nil {
			return "", apperrorInternal(err)
		}
		if !may {
			return "", errInvalid(slipWho)
		}
	}
	return heroID, nil
}

// slipHeroes lists who the viewer may slip a card held by this hero to.
func (r *request) slipHeroes(holder string) ([]Hero, error) {
	party, err := r.s.heroes.Party(r.ctx, r.cid, r.v)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	people, err := r.s.members(r.ctx, r.cid)
	if err != nil {
		return nil, apperrorInternal(err)
	}
	var out []Hero
	for _, h := range party {
		if _, member := people.byID[h.OwnerUserID]; h.ID != holder && h.OwnerUserID != "" && member {
			out = append(out, h)
		}
	}
	return out, nil
}
