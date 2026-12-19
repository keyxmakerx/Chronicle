package entities

import (
	"context"
	"log/slog"
	"math"
	"reflect"
	"strings"
)

// companion_follow.go: a game system can declare that a companion's served
// numbers follow its hero's (Draw Steel's Beastheart companion shares the
// hero's Stamina). The rule comes from the system package, so this file knows
// no game's class or field names.
//
// It is an overlay on reads only. The companion's stored fields_data is never
// touched: untying the page, or the system going away, shows what the Director
// last typed. Anything that reads a page here and writes a whole map back
// would persist the served value, so only serving paths are given the reader
// (see NewCompanionFollowReader), never the write paths.

// CompanionFollowCopy sets one companion field from one hero field. Half
// serves the hero's number halved and rounded down.
type CompanionFollowCopy struct {
	HeroField      string
	CompanionField string
	Half           bool
}

// CompanionFollowRule applies Copies to a companion whose hero's HeroClassField
// holds HeroClassValue, compared case-insensitively.
type CompanionFollowRule struct {
	HeroClassField string
	HeroClassValue string
	Copies         []CompanionFollowCopy
}

// CompanionFollowSource gives a campaign's rules from its enabled game system;
// empty when it has none, so a campaign without the declaration pays one map
// lookup per read and nothing else.
type CompanionFollowSource interface {
	CompanionFollowRules(ctx context.Context, campaignID string) []CompanionFollowRule
}

// CompanionHeroFields reads, in one query, the stored fields_data of the hero
// each given companion is tied to. A companion with no tie, or whose hero is
// in the Trash, is left out.
type CompanionHeroFields interface {
	CompanionHeroFields(ctx context.Context, companionIDs []string) (map[string]map[string]any, error)
}

// eachFollowed calls fn for every copy of a matching rule whose hero value is a
// number, with the number a companion is served. followedFields and
// followedKeys share it so what is served and what is protected from a write
// can never disagree. A hero value that is not a number is skipped, so a
// half-typed sheet never serves garbage.
func eachFollowed(hero map[string]any, rules []CompanionFollowRule, fn func(c CompanionFollowCopy, n float64)) {
	for _, r := range rules {
		class, _ := hero[r.HeroClassField].(string)
		if !strings.EqualFold(strings.TrimSpace(class), strings.TrimSpace(r.HeroClassValue)) {
			continue
		}
		for _, c := range r.Copies {
			n, ok := playNumber(hero[c.HeroField])
			if !ok {
				continue
			}
			if c.Half {
				n = math.Floor(n / 2)
			}
			fn(c, n)
		}
	}
}

// followedFields returns the fields a companion is served: a copy of its own
// with every matching rule's copies applied, and whether anything changed.
func followedFields(own, hero map[string]any, rules []CompanionFollowRule) (map[string]any, bool) {
	var out map[string]any
	eachFollowed(hero, rules, func(c CompanionFollowCopy, n float64) {
		if out == nil {
			out = cloneFields(own)
		}
		out[c.CompanionField] = n
	})
	if out == nil {
		return own, false
	}
	return out, true
}

// followedKeys is the set of companion fields the rules currently serve.
func followedKeys(hero map[string]any, rules []CompanionFollowRule) map[string]bool {
	keys := map[string]bool{}
	eachFollowed(hero, rules, func(c CompanionFollowCopy, _ float64) { keys[c.CompanionField] = true })
	return keys
}

// followsHeroFields reports whether a write that took a hero's fields from
// old to now could change what a companion is served.
func followsHeroFields(old, now map[string]any, rules []CompanionFollowRule) bool {
	differs := func(k string) bool { return !reflect.DeepEqual(old[k], now[k]) }
	for _, r := range rules {
		if differs(r.HeroClassField) {
			return true
		}
		for _, c := range r.Copies {
			if differs(c.HeroField) {
				return true
			}
		}
	}
	return false
}

// CompanionHeroFields implements the interface of the same name.
func (s *entityService) CompanionHeroFields(ctx context.Context, companionIDs []string) (map[string]map[string]any, error) {
	if s.companions == nil || len(companionIDs) == 0 {
		return map[string]map[string]any{}, nil
	}
	reader, ok := s.companions.(interface {
		HeroFieldsOf(ctx context.Context, companionIDs []string) (map[string]map[string]any, error)
	})
	if !ok {
		slog.Debug("companion follow: the companion store cannot read heroes' fields; serving stored values")
		return map[string]map[string]any{}, nil
	}
	return reader.HeroFieldsOf(ctx, companionIDs)
}

// SetCompanionFollow wires the source of a campaign's follow rules. Without it
// no companion follows and no change is announced for one.
func (s *entityService) SetCompanionFollow(src CompanionFollowSource) {
	s.follow = src
}

func (s *entityService) followRules(ctx context.Context, campaignID string) []CompanionFollowRule {
	if s.follow == nil || s.companions == nil {
		return nil
	}
	return s.follow.CompanionFollowRules(ctx, campaignID)
}

// announceFollowers tells the live-sync bus that each companion of a hero was
// changed by the hero's write, so the change feed makes Foundry re-read it.
// A failure is logged: the hero's own write already succeeded.
func (s *entityService) announceFollowers(ctx context.Context, hero *Entity, oldFields, newFields map[string]any) {
	if hero == nil {
		return
	}
	rules := s.followRules(ctx, hero.CampaignID)
	if len(rules) == 0 || !followsHeroFields(oldFields, newFields, rules) {
		return
	}
	ids, err := s.companions.CompanionIDsOf(ctx, hero.ID)
	if err != nil {
		slog.Warn("companion follow: listing companions failed",
			slog.String("hero_id", hero.ID), slog.Any("error", err))
		return
	}
	for _, id := range ids {
		s.announceFollowed(ctx, id)
	}
}

// announceFollowed publishes one companion as it is now served, after a tie,
// an untie or a hero write moved what it follows.
func (s *entityService) announceFollowed(ctx context.Context, companionID string) {
	e, err := s.entities.FindByID(ctx, companionID)
	if err != nil || e == nil {
		return
	}
	if rules := s.followRules(ctx, e.CampaignID); len(rules) > 0 {
		if heroes, err := s.CompanionHeroFields(ctx, []string{companionID}); err == nil {
			if f, changed := followedFields(e.FieldsData, heroes[companionID], rules); changed {
				e.FieldsData = f
			}
		}
	}
	s.publishEntity(ctx, "updated", e.CampaignID, companionID, e)
}

// companionFollowReader serves the overlay. It embeds the service so every
// method it does not override behaves exactly as before.
type companionFollowReader struct {
	EntityService
	rules CompanionFollowSource
	heros CompanionHeroFields
}

// NewCompanionFollowReader wraps inner so the page reads it serves carry the
// followed numbers. Hand it to serving paths (the sync API, the fight start),
// not to a path that reads a page and writes the whole field map back. When
// inner cannot read heroes' fields it returns inner unchanged.
func NewCompanionFollowReader(inner EntityService, rules CompanionFollowSource) EntityService {
	h, ok := inner.(CompanionHeroFields)
	if !ok || rules == nil {
		if rules != nil {
			slog.Debug("companion follow: the inner service lacks CompanionHeroFields; companions are served stored values")
		}
		return inner
	}
	return &companionFollowReader{EntityService: inner, rules: rules, heros: h}
}

// FollowedFieldDropper is implemented by the reader so a sync write can leave
// out the keys a tied companion is being served from its hero.
type FollowedFieldDropper interface {
	// DropFollowedFields returns patch without the keys the page is served
	// from its hero right now, and never changes patch itself. While tied to a
	// matching hero the rule wins, so the stored number is left as it was and
	// comes back when the page is untied.
	DropFollowedFields(ctx context.Context, entityID string, patch map[string]any) (map[string]any, error)
}

// DropFollowedFields implements FollowedFieldDropper. It fails rather than
// guess when the hero cannot be read: letting the patch through could store a
// served number as the companion's own.
func (r *companionFollowReader) DropFollowedFields(ctx context.Context, entityID string, patch map[string]any) (map[string]any, error) {
	if len(patch) == 0 {
		return patch, nil
	}
	e, err := r.EntityService.GetByID(ctx, entityID)
	if err != nil || e == nil {
		return patch, err
	}
	rules := r.rules.CompanionFollowRules(ctx, e.CampaignID)
	if len(rules) == 0 {
		return patch, nil
	}
	heroes, err := r.heros.CompanionHeroFields(ctx, []string{entityID})
	if err != nil {
		return nil, err
	}
	hero, tied := heroes[entityID]
	if !tied {
		return patch, nil
	}
	keys := followedKeys(hero, rules)
	if len(keys) == 0 {
		return patch, nil
	}
	out := make(map[string]any, len(patch))
	for k, v := range patch {
		if !keys[k] {
			out[k] = v
		}
	}
	return out, nil
}

// follow overlays a list of pages in place of the originals' maps: one hero
// read for the whole list, and the entities are copied before being changed.
func (r *companionFollowReader) follow(ctx context.Context, list []Entity) []Entity {
	rulesBy := map[string][]CompanionFollowRule{}
	var ids []string
	for i := range list {
		c := list[i].CampaignID
		rs, seen := rulesBy[c]
		if !seen {
			rs = r.rules.CompanionFollowRules(ctx, c)
			rulesBy[c] = rs
		}
		if len(rs) > 0 {
			ids = append(ids, list[i].ID)
		}
	}
	if len(ids) == 0 {
		return list
	}
	heroes, err := r.heros.CompanionHeroFields(ctx, ids)
	if err != nil {
		slog.Warn("companion follow: reading heroes failed; serving stored values", slog.Any("error", err))
		return list
	}
	if len(heroes) == 0 {
		return list
	}
	out := make([]Entity, len(list))
	copy(out, list)
	for i := range out {
		hf, ok := heroes[out[i].ID]
		if !ok {
			continue
		}
		if f, changed := followedFields(out[i].FieldsData, hf, rulesBy[out[i].CampaignID]); changed {
			out[i].FieldsData = f
		}
	}
	return out
}

func (r *companionFollowReader) followOne(ctx context.Context, e *Entity, err error) (*Entity, error) {
	if err != nil || e == nil {
		return e, err
	}
	got := r.follow(ctx, []Entity{*e})
	cp := got[0]
	return &cp, nil
}

func (r *companionFollowReader) GetByID(ctx context.Context, id string) (*Entity, error) {
	e, err := r.EntityService.GetByID(ctx, id)
	return r.followOne(ctx, e, err)
}

func (r *companionFollowReader) GetBySlug(ctx context.Context, campaignID, slug string) (*Entity, error) {
	e, err := r.EntityService.GetBySlug(ctx, campaignID, slug)
	return r.followOne(ctx, e, err)
}

func (r *companionFollowReader) GetByNameSlug(ctx context.Context, campaignID, nameSlug string) (*Entity, error) {
	e, err := r.EntityService.GetByNameSlug(ctx, campaignID, nameSlug)
	return r.followOne(ctx, e, err)
}

func (r *companionFollowReader) List(ctx context.Context, campaignID string, typeID int, role int, userID string, opts ListOptions) ([]Entity, int, error) {
	list, total, err := r.EntityService.List(ctx, campaignID, typeID, role, userID, opts)
	if err != nil {
		return list, total, err
	}
	return r.follow(ctx, list), total, nil
}

func (r *companionFollowReader) Search(ctx context.Context, campaignID, query string, typeID int, role int, userID string, opts ListOptions) ([]Entity, int, error) {
	list, total, err := r.EntityService.Search(ctx, campaignID, query, typeID, role, userID, opts)
	if err != nil {
		return list, total, err
	}
	return r.follow(ctx, list), total, nil
}

func (r *companionFollowReader) ListRecent(ctx context.Context, campaignID string, role int, userID string, limit int) ([]Entity, error) {
	list, err := r.EntityService.ListRecent(ctx, campaignID, role, userID, limit)
	if err != nil {
		return list, err
	}
	return r.follow(ctx, list), nil
}

func (r *companionFollowReader) ListByOwner(ctx context.Context, campaignID, ownerUserID string) ([]Entity, error) {
	list, err := r.EntityService.ListByOwner(ctx, campaignID, ownerUserID)
	if err != nil {
		return list, err
	}
	return r.follow(ctx, list), nil
}

func (r *companionFollowReader) ListClaimed(ctx context.Context, campaignID string, role int, userID string) ([]Entity, error) {
	list, err := r.EntityService.ListClaimed(ctx, campaignID, role, userID)
	if err != nil {
		return list, err
	}
	return r.follow(ctx, list), nil
}

func (r *companionFollowReader) GetChildren(ctx context.Context, entityID string, role int, userID string) ([]Entity, error) {
	list, err := r.EntityService.GetChildren(ctx, entityID, role, userID)
	if err != nil {
		return list, err
	}
	return r.follow(ctx, list), nil
}
