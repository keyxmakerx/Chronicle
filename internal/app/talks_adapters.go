package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/middleware"
	"github.com/keyxmakerx/chronicle/internal/permissions"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/media"
	"github.com/keyxmakerx/chronicle/internal/plugins/rolls"
	"github.com/keyxmakerx/chronicle/internal/plugins/systemstate"
	"github.com/keyxmakerx/chronicle/internal/plugins/talks"
	"github.com/keyxmakerx/chronicle/internal/systems"
	ws "github.com/keyxmakerx/chronicle/internal/websocket"
)

// The documents a talk lives in. negotiationKey is the one the game system's
// own negotiation box has always kept on the NPC's page.
const (
	negotiationKey = "negotiation"
	talkKey        = "talk"
	// negotiationCategory and skillsCategory are the system data a talk reads.
	negotiationCategory = "negotiation"
	skillsCategory      = "skills"
	// talkingSkills is the skill group offered first in a talk.
	talkingSkills = "interpersonal"
)

// talksStore implements talks.Store over the system state documents.
type talksStore struct{ svc systemstate.Service }

func (a talksStore) Sheet(ctx context.Context, campaignID, entityID, systemID string) (json.RawMessage, error) {
	st, err := a.svc.Get(ctx, campaignID, entityID, systemID, negotiationKey)
	return st.GM, err
}

func (a talksStore) ChangeSheet(ctx context.Context, campaignID, entityID, systemID, userID string, fn func(json.RawMessage) ([]byte, []byte, error)) error {
	return a.svc.Change(ctx, campaignID, entityID, systemID, negotiationKey, userID, func(cur systemstate.State) ([]byte, []byte, error) {
		return fn(cur.GM)
	})
}

// The live talk is kept in the Directors' half, so no one else can read which
// page it is through the system state routes.
func (a talksStore) Live(ctx context.Context, campaignID, systemID string) (json.RawMessage, error) {
	st, err := a.svc.GetCampaign(ctx, campaignID, systemID, talkKey)
	return st.GM, err
}

func (a talksStore) ChangeLive(ctx context.Context, campaignID, systemID, userID string, fn func(json.RawMessage) ([]byte, error)) error {
	return a.svc.Change(ctx, campaignID, "", systemID, talkKey, userID, func(cur systemstate.State) ([]byte, []byte, error) {
		gm, err := fn(cur.GM)
		return gm, nil, err
	})
}

// talksRules reads the enabled game system's negotiation: the numbers from its
// negotiation data, the dice and the skill bonus from its own test rules.
type talksRules struct{ sys enabledSystemResolver }

func (a talksRules) Rules(ctx context.Context, campaignID string) (*talks.Rules, bool) {
	s := a.sys.EnabledSystem(ctx, campaignID)
	if s == nil || s.Info() == nil || s.DataProvider() == nil {
		return nil, false
	}
	power, ok := s.Info().PowerRoll()
	if !ok {
		return nil, false
	}
	items, err := s.DataProvider().List(negotiationCategory)
	if err != nil || len(items) == 0 {
		return nil, false
	}
	entries := make([]talks.Entry, 0, len(items))
	for _, it := range items {
		entries = append(entries, talks.Entry{Slug: it.ID, Name: it.Name, Summary: it.Summary, Description: it.Description, Properties: it.Properties})
	}
	test := talks.Test{Tiers: power.Tiers}
	if t := s.Info().CraftingRules().Tests; t != nil {
		test.Critical, test.Skill = t.Critical, t.Skill
	}
	for _, c := range power.Characteristics {
		test.Stats = append(test.Stats, talks.Stat{Key: c.Key, Label: c.Label})
	}
	return talks.BuildRules(s.Info().ID, entries, test)
}

// systemHasTalks says, cheaply enough for every page, whether a system has the
// data a talk needs. The talk itself still checks it entry by entry.
func systemHasTalks(systemID string) bool {
	m := systems.Find(systemID)
	return m != nil && slices.ContainsFunc(m.Categories, func(c systems.CategoryDef) bool { return c.Slug == negotiationCategory })
}

// talksPages implements talks.Pages over the entities service.
type talksPages struct {
	svc interface {
		GetByID(ctx context.Context, id string) (*entities.Entity, error)
		FilterViewableEntityIDs(ctx context.Context, campaignID string, entityIDs []string, role int, userID string) (map[string]bool, error)
	}
}

func (a talksPages) Page(ctx context.Context, campaignID, entityID string) (talks.Page, error) {
	e, err := a.svc.GetByID(ctx, entityID)
	if err != nil {
		return talks.Page{}, err
	}
	if e == nil || e.CampaignID != campaignID {
		return talks.Page{}, apperror.NewNotFound("page not found")
	}
	p := talks.Page{ID: e.ID, Name: e.Name, Players: a.sees(ctx, campaignID, e.ID, permissions.RolePlayer, "")}
	if e.ImagePath != nil {
		// Older pages keep the stored file's path rather than its id.
		p.Picture = strings.TrimSuffix(path.Base(*e.ImagePath), path.Ext(*e.ImagePath))
		if *e.ImagePath == "" {
			p.Picture = ""
		}
	}
	return p, nil
}

func (a talksPages) MayOpen(ctx context.Context, campaignID, entityID string, v talks.Viewer) bool {
	role := permissions.RolePlayer
	if v.Director {
		role = permissions.RoleOwner
	}
	return a.sees(ctx, campaignID, entityID, role, v.UserID)
}

// sees is false when it cannot tell.
func (a talksPages) sees(ctx context.Context, campaignID, entityID string, role int, userID string) bool {
	seen, err := a.svc.FilterViewableEntityIDs(ctx, campaignID, []string{entityID}, role, userID)
	if err != nil {
		slog.Warn("talks: cannot tell who sees a page", slog.String("campaign_id", campaignID), slog.Any("error", err))
		return false
	}
	return seen[entityID]
}

// talksHeroes implements talks.Heroes: the pages of a character type that a
// member owns. power is bound once the roll log exists.
type talksHeroes struct {
	members interface {
		GetByID(ctx context.Context, id string) (*campaigns.Campaign, error)
		ListMembers(ctx context.Context, campaignID string) ([]campaigns.CampaignMember, error)
	}
	entities interface {
		ListByOwner(ctx context.Context, campaignID, userID string) ([]entities.Entity, error)
		GetByID(ctx context.Context, id string) (*entities.Entity, error)
	}
	characters interface {
		CharacterTypeIDs(ctx context.Context, campaignID string) ([]int, error)
	}
	sys   enabledSystemResolver
	power rollFirstStats
}

func (a *talksHeroes) List(ctx context.Context, campaignID string) ([]talks.Hero, error) {
	c, err := a.members.GetByID(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	list, err := a.members.ListMembers(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	types, err := a.characters.CharacterTypeIDs(ctx, campaignID)
	if err != nil {
		return nil, apperror.NewInternal(fmt.Errorf("talks: reading the character types: %w", err))
	}
	grants := c.ParseSettings().DmGrantIDs
	out := []talks.Hero{}
	for _, m := range list {
		mine, err := a.entities.ListByOwner(ctx, campaignID, m.UserID)
		if err != nil {
			return nil, apperror.NewInternal(fmt.Errorf("talks: reading the heroes: %w", err))
		}
		for i := range mine {
			if slices.Contains(types, mine[i].EntityTypeID) {
				out = append(out, talks.Hero{ID: mine[i].ID, Name: mine[i].Name, Owner: m.UserID,
					Directs: m.Role >= campaigns.RoleOwner || slices.Contains(grants, m.UserID)})
			}
		}
	}
	slices.SortFunc(out, func(x, y talks.Hero) int {
		return strings.Compare(strings.ToLower(x.Name)+x.ID, strings.ToLower(y.Name)+y.ID)
	})
	return out, nil
}

func (a *talksHeroes) Sheet(ctx context.Context, campaignID, ownerID, heroID string) ([]talks.HeroStat, []talks.HeroSkill, error) {
	e, err := a.entities.GetByID(ctx, heroID)
	if err != nil {
		return nil, nil, err
	}
	if e.CampaignID != campaignID || !e.IsOwnedBy(ownerID) {
		return nil, nil, apperror.NewNotFound("hero not found")
	}
	var stats []talks.HeroStat
	if a.power != nil {
		line, err := a.power.PowerRollOn(ctx, campaignID, ownerID, heroID, false)
		if err != nil {
			return nil, nil, apperror.NewInternal(fmt.Errorf("talks: reading the hero: %w", err))
		}
		if line.HeroID == heroID {
			for _, c := range line.Characteristics {
				stats = append(stats, talks.HeroStat{Key: c.Key, Label: c.Label, Value: c.Value})
			}
		}
	}
	names, _, err := sheetSkills(e.FieldsData)
	if err != nil {
		return nil, nil, err
	}
	return stats, a.skills(ctx, campaignID, names), nil
}

// skills names the sheet's skills as the system does ("readPerson" is Read
// Person), those made for talking first.
func (a *talksHeroes) skills(ctx context.Context, campaignID string, names []string) []talks.HeroSkill {
	type known struct {
		name    string
		talking bool
	}
	book := map[string]known{}
	if s := a.sys.EnabledSystem(ctx, campaignID); s != nil && s.DataProvider() != nil {
		if items, err := s.DataProvider().List(skillsCategory); err == nil {
			for _, it := range items {
				group, _ := it.Properties["group"].(string)
				book[lettersOnly(it.Name)] = known{it.Name, strings.EqualFold(group, talkingSkills)}
			}
		}
	}
	out := []talks.HeroSkill{}
	seen := map[string]bool{}
	for _, n := range names {
		k := lettersOnly(n)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		sk := talks.HeroSkill{Name: n}
		if b, ok := book[k]; ok {
			sk = talks.HeroSkill{Name: b.name, Talking: b.talking}
		}
		out = append(out, sk)
	}
	slices.SortStableFunc(out, func(x, y talks.HeroSkill) int {
		if x.Talking != y.Talking {
			if x.Talking {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Name, y.Name)
	})
	return out
}

func lettersOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// talksRoller makes a hero's roll the way the Table does, as a public roll by
// their player. rolls and power are bound once the roll log is built.
type talksRoller struct {
	rolls rollTable
	power rollFirstStats
}

func (a *talksRoller) Roll(ctx context.Context, campaignID string, v talks.Viewer, heroID, stat string, bonus int) (talks.Made, error) {
	if a.rolls == nil || a.power == nil {
		return talks.Made{}, apperror.NewConflict("Rolling isn't available in this campaign right now.")
	}
	line, err := a.power.PowerRollOn(ctx, campaignID, v.UserID, heroID, false)
	if err != nil {
		return talks.Made{}, apperror.NewInternal(fmt.Errorf("talk roll: reading the hero: %w", err))
	}
	// Without this page PowerRollOn answers with the player's first hero.
	if !line.Declared || line.HeroID != heroID {
		return talks.Made{}, apperror.NewForbidden("You can only roll for your own hero.")
	}
	i := slices.IndexFunc(line.Characteristics, func(c rolls.PowerStat) bool { return c.Key == stat })
	if i < 0 {
		return talks.Made{}, apperror.NewValidation("Pick how your hero argues.")
	}
	c := line.Characteristics[i]
	if c.Value == nil {
		return talks.Made{}, apperror.NewConflict(fmt.Sprintf("Your hero's page has no %s number. Pick another way to argue.", c.Label))
	}
	formula, ok := rolls.CheckFormula(withBonus(line.Dice, *c.Value+bonus))
	if !ok {
		return talks.Made{}, apperror.NewInternal(fmt.Errorf("talk roll: %q can't be rolled", line.Dice))
	}
	// The label is in everyone's roll log, so it never says who they talked to
	// or what about.
	made, err := a.rolls.Table(ctx, campaignID, rolls.Viewer{UserID: v.UserID, Name: v.Name, Director: v.Director},
		rolls.TableInput{Formula: formula, Label: "A talk, " + c.Label, Mode: rolls.ModePublic, CharacterID: heroID})
	if err != nil {
		return talks.Made{}, err
	}
	if made == nil || made.Total == nil {
		return talks.Made{}, apperror.NewInternal(fmt.Errorf("talk roll: the roll log gave no total"))
	}
	out := talks.Made{StatLabel: c.Label, StatValue: *c.Value, Total: *made.Total}
	for _, d := range made.Dice {
		out.Dice = append(out.Dice, d.Value)
		out.Natural += d.Value
	}
	return out, nil
}

// talksPublisher tells browsers to read the talk again.
type talksPublisher struct{ bus ws.EventBus }

func (p talksPublisher) Changed(campaignID string, everyone bool) {
	msg := ws.NewMessage(ws.MsgTalkChanged, campaignID, "", nil)
	msg.RequiresDM, msg.Public = !everyone, everyone
	msg.Sources = []string{ws.BrowserSource}
	p.bus.Publish(msg)
}

// talksPictures sends the talk's picture. The talks service has already said
// that this picture is the one on players' screens, which is why a page's own
// visibility is not asked again here.
type talksPictures struct {
	svc interface {
		GetByID(ctx context.Context, id string) (*media.MediaFile, error)
		FilePath(file *media.MediaFile) string
	}
}

func (a talksPictures) ServePicture(c *echo.Context, campaignID, mediaID string) error {
	f, err := a.svc.GetByID(c.Request().Context(), mediaID)
	if err != nil {
		return err
	}
	if f.CampaignID == nil || *f.CampaignID != campaignID || f.IsPageFile() || f.IsTokenLoop() || !strings.HasPrefix(f.MimeType, "image/") {
		return apperror.NewNotFound("picture not found")
	}
	h := c.Response().Header()
	h.Set("Content-Type", f.MimeType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'none'; script-src 'none'")
	h.Set("Content-Disposition", "inline")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "private, max-age=600")
	return middleware.ServeFile(c, a.svc.FilePath(f))
}
