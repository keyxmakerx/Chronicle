package entities

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// companions.go: a companion is an ordinary page (a pet, a retainer, a mount, a
// summoned minion) that a Director ties to one hero page. It follows whoever
// plays the hero: its owner is the hero's owner, so the owner-based powers (the
// play controls, owner-only fields, the Foundry actor) work for it without a
// second rule, while it never counts as a second hero.
//
// The invariant is kept by one idempotent reconcile that every path able to
// move a hero's owner calls afterwards, rather than by each path knowing about
// companions. The tie lives in its own schema (companionschema), so a failed
// migration leaves companions out and nothing else.

// CompanionTie is a tie as the header and the party read it.
type CompanionTie struct {
	CompanionID string
	HeroID      string
	CampaignID  string
}

// CompanionStore owns the entity_companions table and the reconcile that keeps
// a companion's owner equal to its hero's.
type CompanionStore interface {
	// Link ties companionID to heroID, replacing any earlier tie of that
	// companion, so a re-tie moves it in one write.
	Link(ctx context.Context, campaignID, companionID, heroID, tiedBy string) error
	// Unlink removes a companion's tie. It reports whether there was one.
	Unlink(ctx context.Context, companionID string) (bool, error)
	// HeroOf is the hero a companion is tied to; ok is false when it is not a
	// companion.
	HeroOf(ctx context.Context, companionID string) (heroID string, ok bool, err error)
	// CompanionIDsOf lists the companions tied to one hero.
	CompanionIDsOf(ctx context.Context, heroID string) ([]string, error)
	// CompanionIDsOfHeroes lists the companions tied to any of the heroes.
	CompanionIDsOfHeroes(ctx context.Context, heroIDs []string) ([]string, error)
	// Links is every tie in a campaign, companion id to hero id.
	Links(ctx context.Context, campaignID string) (map[string]string, error)
	// Reconcile sets each companion's owner to its hero's and keeps it off
	// the playable roster, returning the ids it changed.
	Reconcile(ctx context.Context, campaignID string) ([]string, error)
	// ReconcileOne is Reconcile for a single companion (after a tie).
	ReconcileOne(ctx context.Context, companionID string) (bool, error)
	// ClearOwner empties a companion's owner without touching playable, for
	// an untie: the player held the page only through the hero.
	ClearOwner(ctx context.Context, companionID string) error
}

// CompanionService is the tie rules and the reads the party and the lists use.
// The entity service implements it; every method degrades to "no companions"
// when the store is not wired (its schema did not migrate).
type CompanionService interface {
	// CompanionsAvailable reports whether ties can be made at all.
	CompanionsAvailable() bool
	// TieCompanion ties companionID to heroID, or unties it when heroID is
	// nil, and brings the companion's owner in line. Director rules apply:
	// the caller has already been held to Scribe and up.
	TieCompanion(ctx context.Context, campaignID, companionID string, heroID *string, actorID string) (*CompanionTie, error)
	// CompanionHero is the hero a page is a companion of; ok is false for any
	// page that is not one.
	CompanionHero(ctx context.Context, entityID string) (heroID string, ok bool, err error)
	// CompanionLinks is every tie of a campaign, companion id to hero id.
	CompanionLinks(ctx context.Context, campaignID string) (map[string]string, error)
	// CompanionsOfHeroes lists, for each hero id, its companions the viewer
	// may see. A companion the viewer cannot see is left out.
	CompanionsOfHeroes(ctx context.Context, campaignID string, heroIDs []string, role int, userID string) (map[string][]Entity, error)
	// ReconcileCompanions re-points the campaign's companions at their heroes'
	// owners, announcing each page whose owner moved.
	ReconcileCompanions(ctx context.Context, campaignID string) error
	// CheckCompanionTie runs every rule TieCompanion runs and writes nothing,
	// so a review can show the refusal before anyone says yes.
	CheckCompanionTie(ctx context.Context, campaignID, companionID string, heroID *string) error
	// ShowAndTieCompanion shows a page players cannot see to everyone and ties
	// it to heroID, the one step the pet panel offers for a hidden page. Only
	// the Director's team may change who sees a page: the caller checks that.
	ShowAndTieCompanion(ctx context.Context, campaignID, companionID, heroID, actorID string) (*CompanionTie, error)
}

// companionRepository is the MariaDB CompanionStore.
type companionRepository struct {
	db *sql.DB
}

// NewCompanionRepository creates the MariaDB store for companion ties.
func NewCompanionRepository(db *sql.DB) CompanionStore {
	return &companionRepository{db: db}
}

func (r *companionRepository) Link(ctx context.Context, campaignID, companionID, heroID, tiedBy string) error {
	var by any
	if tiedBy != "" {
		by = tiedBy
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO entity_companions (companion_id, hero_id, campaign_id, tied_by) VALUES (?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE hero_id = VALUES(hero_id), campaign_id = VALUES(campaign_id), tied_by = VALUES(tied_by)`,
		companionID, heroID, campaignID, by)
	if err != nil {
		return fmt.Errorf("tying companion: %w", err)
	}
	return nil
}

func (r *companionRepository) Unlink(ctx context.Context, companionID string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM entity_companions WHERE companion_id = ?`, companionID)
	if err != nil {
		return false, fmt.Errorf("untying companion: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("untying companion: %w", err)
	}
	return n > 0, nil
}

func (r *companionRepository) HeroOf(ctx context.Context, companionID string) (string, bool, error) {
	var hero string
	err := r.db.QueryRowContext(ctx,
		`SELECT hero_id FROM entity_companions WHERE companion_id = ?`, companionID).Scan(&hero)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading companion tie: %w", err)
	}
	return hero, true, nil
}

func (r *companionRepository) CompanionIDsOf(ctx context.Context, heroID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT companion_id FROM entity_companions WHERE hero_id = ? ORDER BY created_at, companion_id`, heroID)
	if err != nil {
		return nil, fmt.Errorf("listing companions of a hero: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning companion id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *companionRepository) CompanionIDsOfHeroes(ctx context.Context, heroIDs []string) ([]string, error) {
	if len(heroIDs) == 0 {
		return nil, nil
	}
	args := make([]any, len(heroIDs))
	for i, id := range heroIDs {
		args[i] = id
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT companion_id FROM entity_companions WHERE hero_id IN (`+sqlPlaceholders(len(heroIDs))+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing companions of heroes: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning companion id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// HeroFieldsOf reads the stored fields_data of each companion's hero in one
// query, so a list of pages needs one read however many companions it holds.
func (r *companionRepository) HeroFieldsOf(ctx context.Context, companionIDs []string) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	if len(companionIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(companionIDs))
	for i, id := range companionIDs {
		args[i] = id
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT l.companion_id, h.fields_data
		 FROM entity_companions l
		 JOIN entities h ON h.id = l.hero_id AND h.deleted_at IS NULL
		 WHERE l.companion_id IN (`+sqlPlaceholders(len(companionIDs))+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("reading companions' heroes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var raw []byte
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, fmt.Errorf("scanning hero fields: %w", err)
		}
		fields := map[string]any{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &fields); err != nil {
				// A hero whose fields do not parse is served as having none.
				fields = map[string]any{}
			}
		}
		out[id] = fields
	}
	return out, rows.Err()
}

func (r *companionRepository) Links(ctx context.Context, campaignID string) (map[string]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT companion_id, hero_id FROM entity_companions WHERE campaign_id = ?`, campaignID)
	if err != nil {
		return nil, fmt.Errorf("listing companion ties: %w", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var c, h string
		if err := rows.Scan(&c, &h); err != nil {
			return nil, fmt.Errorf("scanning companion tie: %w", err)
		}
		out[c] = h
	}
	return out, rows.Err()
}

// reconcileWhere picks the companions whose owner or playable mark is not what
// the tie says. <=> is MariaDB's null-safe equality, so "both unowned" counts
// as already in line and a second run changes nothing.
const reconcileWhere = `NOT (c.owner_user_id <=> h.owner_user_id AND c.playable = 0)`

// reconcileSet is the write: the hero's owner, never playable. A companion is
// kept off the roster so it never shows under "Free to pick" when its hero is
// released (the release paths mark every released page playable). updated_at
// moves so the Foundry catch-up read, which orders by it, sees the change.
const reconcileSet = `SET c.owner_user_id = h.owner_user_id, c.playable = 0, c.updated_at = NOW()`

func (r *companionRepository) Reconcile(ctx context.Context, campaignID string) ([]string, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("starting companion reconcile: %w", err)
	}
	defer tx.Rollback()

	// The ids are read first, under the same locks the update takes, so the
	// pages announced are the pages written.
	rows, err := tx.QueryContext(ctx,
		`SELECT c.id FROM entities c
		 JOIN entity_companions l ON l.companion_id = c.id
		 JOIN entities h ON h.id = l.hero_id
		 WHERE l.campaign_id = ? AND `+reconcileWhere+` FOR UPDATE`, campaignID)
	if err != nil {
		return nil, fmt.Errorf("finding companions to reconcile: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scanning companion to reconcile: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(ids) == 0 {
		return nil, nil
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE entities c
		 JOIN entity_companions l ON l.companion_id = c.id
		 JOIN entities h ON h.id = l.hero_id
		 `+reconcileSet+`
		 WHERE l.campaign_id = ? AND `+reconcileWhere, campaignID); err != nil {
		return nil, fmt.Errorf("reconciling companions: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing companion reconcile: %w", err)
	}
	return ids, nil
}

func (r *companionRepository) ClearOwner(ctx context.Context, companionID string) error {
	if _, err := r.db.ExecContext(ctx,
		`UPDATE entities SET owner_user_id = NULL, updated_at = NOW() WHERE id = ?`, companionID); err != nil {
		return fmt.Errorf("clearing companion owner: %w", err)
	}
	return nil
}

func (r *companionRepository) ReconcileOne(ctx context.Context, companionID string) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE entities c
		 JOIN entity_companions l ON l.companion_id = c.id
		 JOIN entities h ON h.id = l.hero_id
		 `+reconcileSet+`
		 WHERE c.id = ? AND `+reconcileWhere, companionID)
	if err != nil {
		return false, fmt.Errorf("reconciling companion: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("reconciling companion: %w", err)
	}
	return n > 0, nil
}

// --- service side ---

// SetCompanionStore wires the companion store. Without it no page is a
// companion, the lists are unfiltered and ties are refused.
func (s *entityService) SetCompanionStore(store CompanionStore) {
	s.companions = store
}

func (s *entityService) CompanionsAvailable() bool { return s.companions != nil }

// companionRefusal is why a page may not be tied as a companion or to a hero,
// worded for a Director. The checks are pure over what the caller loaded, so
// the rules are table-testable without a store.
type companionRefusal struct{ msg string }

// checkCompanionTie applies the tie rules to the two pages and the types the
// caller loaded for them. heroIsCompanion and companionHasCompanions come from
// the store: a companion cannot have companions, in either direction.
func checkCompanionTie(companion, hero *Entity, companionType, heroType *EntityType, heroIsCompanion, companionHasCompanions bool) *companionRefusal {
	switch {
	case companion == nil || hero == nil:
		return &companionRefusal{"page not found"}
	case companion.ID == hero.ID:
		return &companionRefusal{"a page cannot be its own companion"}
	case companion.CampaignID != hero.CampaignID:
		return &companionRefusal{"both pages must be in the same campaign"}
	case companionType == nil || companionType.DMOnly():
		// An owner can see their own page, so a Director-only page is never
		// handed to a player through a tie.
		return &companionRefusal{"a Director-only page cannot be a companion"}
	case companionHiddenFromPlayers(companion):
		return &companionRefusal{companionHiddenRefusal}
	case !isClaimableType(heroType):
		return &companionRefusal{"a companion can only be tied to a character page"}
	case heroIsCompanion:
		return &companionRefusal{"a companion cannot have companions"}
	case companionHasCompanions:
		return &companionRefusal{"this page already has companions of its own, so it cannot be one"}
	case companion.Playable:
		// A page marked playable is a hero (or waiting to be one).
		return &companionRefusal{"this page is a playable hero, so it cannot be a companion"}
	case !isCreatureType(*companionType):
		return &companionRefusal{"only a creature page can be a pet"}
	}
	return nil
}

// companionHiddenRefusal is the tie rule's answer for a page some player may
// not read; the pet panel swaps it for words that say how to fix it.
const companionHiddenRefusal = "show this page to players before tying it to a hero"

// companionHiddenFromPlayers reports a page some player may not read. A tie
// hands the page to the hero's player, so it must be one every player may
// already read; a hidden or hand-picked page would reach someone it was kept
// from.
func companionHiddenFromPlayers(e *Entity) bool {
	return e.IsPrivate || e.Visibility == VisibilityCustom
}

// TieCompanion ties or unties a companion and brings its owner in line.
func (s *entityService) TieCompanion(ctx context.Context, campaignID, companionID string, heroID *string, actorID string) (*CompanionTie, error) {
	companion, hero, err := s.companionTiePages(ctx, campaignID, companionID, heroID, false)
	if err != nil {
		return nil, err
	}
	if hero == nil {
		return s.untieCompanion(ctx, campaignID, companion)
	}

	if err := s.companions.Link(ctx, campaignID, companion.ID, hero.ID, actorID); err != nil {
		return nil, apperror.NewInternal(err)
	}
	if err := s.announceReconciled(ctx, campaignID, companion.ID, func() (bool, error) {
		return s.companions.ReconcileOne(ctx, companion.ID)
	}); err != nil {
		return nil, apperror.NewInternal(err)
	}
	// A tie changes what the page is served even when its owner did not move.
	if len(s.followRules(ctx, campaignID)) > 0 {
		s.announceFollowed(ctx, companion.ID)
	}
	return &CompanionTie{CompanionID: companion.ID, HeroID: hero.ID, CampaignID: campaignID}, nil
}

// CheckCompanionTie runs TieCompanion's rules and writes nothing.
func (s *entityService) CheckCompanionTie(ctx context.Context, campaignID, companionID string, heroID *string) error {
	_, _, err := s.companionTiePages(ctx, campaignID, companionID, heroID, false)
	return err
}

// ShowAndTieCompanion checks the tie as if the page were already shown, so a
// tie some other rule refuses never changes who sees the page, then shows it
// to everyone and ties it.
func (s *entityService) ShowAndTieCompanion(ctx context.Context, campaignID, companionID, heroID, actorID string) (*CompanionTie, error) {
	companion, _, err := s.companionTiePages(ctx, campaignID, companionID, &heroID, true)
	if err != nil {
		return nil, err
	}
	if companionHiddenFromPlayers(companion) {
		if err := s.SetEntityPermissions(ctx, companion.ID, SetPermissionsInput{Visibility: VisibilityDefault}); err != nil {
			return nil, err
		}
	}
	return s.TieCompanion(ctx, campaignID, companionID, &heroID, actorID)
}

// companionTiePages loads the two pages of a tie and applies every rule to
// them; hero is nil for an untie. TieCompanion and the review share it, so a
// tie the review allows is the tie the write allows. assumeShown checks the
// companion as if every player could already see it.
func (s *entityService) companionTiePages(ctx context.Context, campaignID, companionID string, heroID *string, assumeShown bool) (companion, hero *Entity, err error) {
	if s.companions == nil {
		return nil, nil, apperror.NewNotFound("companions are not available")
	}
	companion, err = s.entities.FindByID(ctx, companionID)
	if err != nil {
		return nil, nil, err
	}
	if companion.CampaignID != campaignID {
		return nil, nil, apperror.NewNotFound("entity not found")
	}
	// Companions ride on the claiming addon: without it no owner is ever
	// assigned, so the same gate as AssignOwner applies.
	if !s.isAddonEnabled(ctx, campaignID, AddonPlayerCharacterClaiming) {
		return nil, nil, apperror.NewForbidden("player character claiming is not enabled for this campaign")
	}
	if heroID == nil || *heroID == "" {
		return companion, nil, nil
	}

	hero, err = s.entities.FindByID(ctx, *heroID)
	if err != nil {
		return nil, nil, err
	}
	if hero.CampaignID != campaignID {
		// The same answer as a missing page, so a foreign id is not probed.
		return nil, nil, apperror.NewNotFound("entity not found")
	}
	cType, err := s.types.FindByID(ctx, companion.EntityTypeID)
	if err != nil {
		return nil, nil, apperror.NewInternal(fmt.Errorf("loading companion type: %w", err))
	}
	hType, err := s.types.FindByID(ctx, hero.EntityTypeID)
	if err != nil {
		return nil, nil, apperror.NewInternal(fmt.Errorf("loading hero type: %w", err))
	}
	_, heroIsCompanion, err := s.companions.HeroOf(ctx, hero.ID)
	if err != nil {
		return nil, nil, apperror.NewInternal(err)
	}
	own, err := s.companions.CompanionIDsOf(ctx, companion.ID)
	if err != nil {
		return nil, nil, apperror.NewInternal(err)
	}
	checked := companion
	if assumeShown {
		shown := *companion
		shown.IsPrivate, shown.Visibility = false, VisibilityDefault
		checked = &shown
	}
	if r := checkCompanionTie(checked, hero, cType, hType, heroIsCompanion, len(own) > 0); r != nil {
		return nil, nil, apperror.NewBadRequest(r.msg)
	}
	return companion, hero, nil
}

// untieCompanion removes the tie and clears the companion's owner. The owner is
// cleared (not kept) because the player held the page only through the hero; a
// Director who wants it to stay theirs can assign it afterwards like any page.
func (s *entityService) untieCompanion(ctx context.Context, campaignID string, companion *Entity) (*CompanionTie, error) {
	was, err := s.companions.Unlink(ctx, companion.ID)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	if !was {
		return nil, nil
	}
	defer func() {
		if len(s.followRules(ctx, campaignID)) > 0 {
			s.announceFollowed(ctx, companion.ID)
		}
	}()
	if companion.OwnerUserID != nil {
		// A dedicated statement that leaves playable alone: the page was
		// never on the roster and must not join it now.
		if err := s.companions.ClearOwner(ctx, companion.ID); err != nil {
			return nil, apperror.NewInternal(err)
		}
		companion.OwnerUserID = nil
		s.publishEntity(ctx, "updated", campaignID, companion.ID, companion)
	}
	return nil, nil
}

// releaseCompanionsOf clears the owner of every companion of the given heroes,
// the way an untie does. It runs before a hero row is hard-deleted: the delete
// cascades the tie away, and without this the companion would keep the hero's
// owner with playable off, then read as a second hero in the player's lists.
// A trashed hero is not passed here; it keeps the tie so a restore is whole.
func (s *entityService) releaseCompanionsOf(ctx context.Context, heroIDs []string) error {
	if s.companions == nil || len(heroIDs) == 0 {
		return nil
	}
	ids, err := s.companions.CompanionIDsOfHeroes(ctx, heroIDs)
	if err != nil {
		return err
	}
	for _, id := range ids {
		e, err := s.entities.FindByID(ctx, id)
		if err != nil {
			// A companion that is already gone has nothing to release.
			continue
		}
		if e.OwnerUserID == nil {
			continue
		}
		if err := s.companions.ClearOwner(ctx, id); err != nil {
			return err
		}
		e.OwnerUserID = nil
		s.publishEntity(ctx, "updated", e.CampaignID, id, e)
	}
	return nil
}

// announceReconciled runs one reconcile write and, if it moved the page, tells
// the live-sync bus (the Foundry module grants actor ownership from the
// entity's owner_user_id on entity.updated).
func (s *entityService) announceReconciled(ctx context.Context, campaignID, companionID string, run func() (bool, error)) error {
	changed, err := run()
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	if e, err := s.entities.FindByID(ctx, companionID); err == nil {
		s.publishEntity(ctx, "updated", campaignID, companionID, e)
	}
	return nil
}

func (s *entityService) CompanionHero(ctx context.Context, entityID string) (string, bool, error) {
	if s.companions == nil || entityID == "" {
		return "", false, nil
	}
	return s.companions.HeroOf(ctx, entityID)
}

func (s *entityService) CompanionLinks(ctx context.Context, campaignID string) (map[string]string, error) {
	if s.companions == nil {
		return nil, nil
	}
	return s.companions.Links(ctx, campaignID)
}

func (s *entityService) CompanionsOfHeroes(ctx context.Context, campaignID string, heroIDs []string, role int, userID string) (map[string][]Entity, error) {
	out := map[string][]Entity{}
	if s.companions == nil || len(heroIDs) == 0 {
		return out, nil
	}
	links, err := s.companions.Links(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if len(links) == 0 {
		return out, nil
	}
	wanted := map[string]bool{}
	for _, id := range heroIDs {
		wanted[id] = true
	}
	var ids []string
	for companion, hero := range links {
		if wanted[hero] {
			ids = append(ids, companion)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	viewable, err := s.entities.FilterViewableEntityIDs(ctx, campaignID, ids, role, userID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		e, err := s.entities.FindByID(ctx, id)
		if err != nil {
			continue
		}
		// A companion hidden after it was tied stays hidden, from its player too.
		if !viewable[id] {
			continue
		}
		out[links[id]] = append(out[links[id]], *e)
	}
	for hero := range out {
		list := out[hero]
		sort.SliceStable(list, func(i, j int) bool {
			return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name)
		})
	}
	return out, nil
}

// ReconcileCompanions is the idempotent catch-all every owner-moving path calls
// after it moves one. A failure is logged as well as returned, so a caller may
// ignore it: the move itself has succeeded, and the next reconcile repairs the
// companions.
func (s *entityService) ReconcileCompanions(ctx context.Context, campaignID string) error {
	if s.companions == nil {
		return nil
	}
	ids, err := s.companions.Reconcile(ctx, campaignID)
	if err != nil {
		slog.Error("reconciling companion owners failed",
			slog.String("campaign_id", campaignID), slog.Any("error", err))
		return err
	}
	for _, id := range ids {
		if e, err := s.entities.FindByID(ctx, id); err == nil {
			s.publishEntity(ctx, "updated", campaignID, id, e)
		}
	}
	return nil
}

// dropCompanions leaves companions out of a "the player's characters" list. The
// owner-based powers still work for them (they are owned); they just are not
// heroes. An unreadable tie list leaves the list whole, so a lookup failure
// shows an extra card rather than hiding a hero.
func (s *entityService) dropCompanions(ctx context.Context, campaignID string, list []Entity) []Entity {
	if s.companions == nil || len(list) == 0 {
		return list
	}
	links, err := s.companions.Links(ctx, campaignID)
	if err != nil {
		slog.Warn("companion filter skipped", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return list
	}
	return withoutCompanions(list, links)
}

// withoutCompanions is the pure filter behind dropCompanions.
func withoutCompanions(list []Entity, links map[string]string) []Entity {
	if len(links) == 0 {
		return list
	}
	out := make([]Entity, 0, len(list))
	for _, e := range list {
		if _, isCompanion := links[e.ID]; !isCompanion {
			out = append(out, e)
		}
	}
	return out
}

// refuseCompanionOwnerChange stops a direct owner or playable change on a
// companion: its owner is its hero's, so changing it would be undone by the next
// reconcile and the page would flicker between owners in the meantime.
func (s *entityService) refuseCompanionOwnerChange(ctx context.Context, entityID string) error {
	_, ok, err := s.CompanionHero(ctx, entityID)
	if err != nil {
		return apperror.NewInternal(err)
	}
	if ok {
		return apperror.NewConflict("this page is a companion and follows its hero's player; untie it first or change the hero's player")
	}
	return nil
}
