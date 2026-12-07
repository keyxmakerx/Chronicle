package dmscreen

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/patch"
)

// Level-up statuses. LevelUpWaiting is a player's checked picks waiting on
// the Director, who allows them (done) or asks for a change (open again).
const (
	LevelUpOpen      = "open"
	LevelUpWaiting   = "waiting"
	LevelUpDone      = "done"
	LevelUpWithdrawn = "withdrawn"
)

const (
	// maxReviewNote is the Director's note on a change, the same length as a
	// note on an armory request and the review_note column.
	maxReviewNote = 300
	// maxReviewBody leaves room for a note of four-byte characters, JSON
	// escaped, and no more.
	maxReviewBody = 8 << 10

	maxExtras        = 12
	maxExtraNameLen  = 80
	maxExtraDescLen  = 2000
	maxLevelUpTarget = 99
	audienceEveryone = "everyone"
	audiencePlayers  = "players"
	audienceGroup    = "group"

	noLevelStartsAtOne = 1
)

// ExtraAudience says who is offered an extra: everyone, named players, or a
// player group. A group is stored by id only and resolved to its members when
// read, so editing the group after a night starts changes who is offered the
// extra, and a deleted group offers it to nobody.
type ExtraAudience struct {
	Kind    string   `json:"kind"`
	UserIDs []string `json:"userIds,omitempty"`
	GroupID string   `json:"groupId,omitempty"`
}

// LevelUpExtra is something offered for one night on top of the level-up,
// such as a boon: a name, what it does, and who may take it.
type LevelUpExtra struct {
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Audience    ExtraAudience `json:"audience"`
}

// LevelUpHeroInput names one hero in a start and the level it goes to. A
// target left out (0) is the hero's own level plus one, so a hero ahead of
// the party can be levelled on its own.
type LevelUpHeroInput struct {
	ID     string `json:"id"`
	Target int    `json:"target"`
}

// StartLevelUpInput is the body that starts a level-up night. Switches left
// out keep their usual state: check picks is on, and the campaign's
// self-serve setting is left as it is.
type StartLevelUpInput struct {
	Heroes     []LevelUpHeroInput `json:"heroes"`
	Extras     []LevelUpExtra     `json:"extras"`
	CheckPicks patch.Field[bool]  `json:"checkPicks"`
	SelfServe  patch.Field[bool]  `json:"selfServe"`
}

// LevelUpItem is one hero's level-up row. From is 0 when the sheet had no
// level.
type LevelUpItem struct {
	ID       string
	EntityID string
	From, To int
	Status   string
}

// LevelUpNight is a started night with its rows.
type LevelUpNight struct {
	ID         string
	CampaignID string
	Extras     []LevelUpExtra
	CheckPicks bool
	CreatedBy  string
	Items      []LevelUpItem
}

// LevelUpRepository stores level-up nights. Start must, in one transaction,
// withdraw any open or waiting row of the heroes it names and write the new
// night, so a hero never has two live level-ups and a failed start changes
// nothing.
type LevelUpRepository interface {
	Start(ctx context.Context, n *LevelUpNight) error
	// Withdraw sets one live row aside, scoped to the campaign, and reports
	// whether there was one to withdraw.
	Withdraw(ctx context.Context, campaignID, id string) (bool, error)
	// Live lists the campaign's open or waiting rows, one query on
	// (campaign, status), so the party card can say a night is open.
	Live(ctx context.Context, campaignID string) ([]LevelUpItem, error)

	// Get reads one row with its night's extras and the player's picks, or
	// nil, nil when the campaign has no such row.
	Get(ctx context.Context, campaignID, id string) (*LevelUpRecord, error)
	// LiveForHero is the hero's open or waiting row, or nil, nil.
	LiveForHero(ctx context.Context, campaignID, entityID string) (*LevelUpRecord, error)
	// Settle moves a row from one status to another, storing picks when
	// given, only while it still has the status from, and says whether it did.
	// That compare-and-set is what makes a double submit write once.
	Settle(ctx context.Context, campaignID, id, from, to string, picks *LevelUpPicks) (bool, error)
	// MarkLater records that the player put the story away.
	MarkLater(ctx context.Context, campaignID, id string) error

	// Waiting lists the campaign's waiting rows with their picks, oldest
	// first, for the Director's "Waiting on you" block.
	Waiting(ctx context.Context, campaignID string) ([]LevelUpRecord, error)
	// DoneOnLatestNight lists the done rows of the campaign's most recent
	// night, so the party card can say what each hero took.
	DoneOnLatestNight(ctx context.Context, campaignID string) ([]LevelUpRecord, error)
	// Reopen moves a waiting row back to open with the Director's note,
	// keeping the picks, only while it is still waiting.
	Reopen(ctx context.Context, campaignID, id, note string) (bool, error)
}

// LevelUpMember is a campaign member an extra may be offered to.
type LevelUpMember struct {
	UserID string
	Name   string
}

// LevelUpSettings is the slice of campaign settings and membership the
// level-up fold needs, reached through the campaigns service by the app's
// adapter so this plugin never touches that plugin's tables.
type LevelUpSettings interface {
	SelfServe(ctx context.Context, campaignID string) (bool, error)
	SetSelfServe(ctx context.Context, campaignID string, on bool) error
	Members(ctx context.Context, campaignID string) ([]LevelUpMember, error)
}

// LevelUpGroup is one of the campaign's player groups as the fold shows it.
// UserIDs are the members still in the campaign.
type LevelUpGroup struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	UserIDs []string `json:"userIds"`
}

// LevelUpGroups is the campaign's player groups, reached through the app's
// adapter so this plugin never touches the campaigns plugin's tables.
type LevelUpGroups interface {
	// List is the campaign's groups, for the picker.
	List(ctx context.Context, campaignID string) ([]LevelUpGroup, error)
	// Members is a group's members who are still in the campaign. found is
	// false for a group that does not exist in this campaign.
	Members(ctx context.Context, campaignID, groupID string) (userIDs []string, found bool, err error)
}

// LevelUpPick is a hero in the fold's tick list.
type LevelUpPick struct {
	ID     string
	Name   string
	Level  string
	Ticked bool
	// OfferedTo is the level this hero already has on offer, 0 when none.
	OfferedTo int
	// MinTarget is the lowest level this hero can go to, and where its
	// "To level" field starts: its own level plus one.
	MinTarget int
}

// LevelUpPlayer is a player an extra can be offered to by name.
type LevelUpPlayer struct {
	UserID string
	Name   string
}

// LevelUpView is what the party card's level-up control and fold draw. It is
// not on the wire: the sync contract is unchanged.
type LevelUpView struct {
	Target int
	Ready  int
	Total  int
	// Offered is how many heroes have a live level-up.
	Offered int
	Picks   []LevelUpPick
	// Players are the people whose heroes are in the party, once each.
	Players []LevelUpPlayer
	// Groups are the campaign's player groups, offered after the players.
	Groups []LevelUpGroup
	// GroupsOn is true when the fold may offer groups and edit them: the
	// groups are wired and the viewer runs the campaign.
	GroupsOn   bool
	CheckPicks bool
	SelfServe  bool
	// CanSetSelfServe is true for the owner alone, who alone may change
	// campaign settings; a co-DM sees the switch but cannot flip it.
	CanSetSelfServe bool
}

// Line is the sentence under the button. A hero with a level-up on offer is
// not counted as ready, so the two numbers never overlap.
func (v *LevelUpView) Line() string {
	if v.Offered > 0 {
		open := "Level-up night is open for " + plural(v.Offered, "hero", "heroes") + "."
		switch v.Ready {
		case 0:
			return open
		case 1:
			return fmt.Sprintf("%s 1 more is ready for level %d.", open, v.Target)
		}
		return fmt.Sprintf("%s %d more are ready for level %d.", open, v.Ready, v.Target)
	}
	if v.Ready == 0 {
		return "No hero has a level set yet."
	}
	if v.Total == 1 {
		return fmt.Sprintf("%d of 1 hero is ready for level %d.", v.Ready, v.Target)
	}
	return fmt.Sprintf("%d of %d heroes are ready for level %d.", v.Ready, v.Total, v.Target)
}

// heroLevelNum reads a sheet's level text as a number; 0 means not set or
// not a level.
func heroLevelNum(s string) int {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimSpace(strings.TrimPrefix(s, "level"))
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0
	}
	return n
}

// ownTarget is the lowest level a hero can level up to: one above its own,
// or 2 when its sheet has no level.
func ownTarget(level string) int {
	if n := heroLevelNum(level); n > 0 {
		return n + 1
	}
	return noLevelStartsAtOne + 1
}

// defaultTarget is the highest level an open night offers, or else one above
// the lowest known level, so the least advanced hero is ready. With no level
// known anywhere the party is taken to be at level 1.
func defaultTarget(heroes []HeroView) int {
	// While a night is open, its highest offered level is the bar: a hero
	// already there has caught up, which is the case the Director named
	// ("they may have already leveled up").
	offered := 0
	for _, h := range heroes {
		if h.OfferedTo > offered {
			offered = h.OfferedTo
		}
	}
	if offered > 0 {
		return offered
	}
	low := 0
	for _, h := range heroes {
		if n := heroLevelNum(h.Level); n > 0 && (low == 0 || n < low) {
			low = n
		}
	}
	if low == 0 {
		low = noLevelStartsAtOne
	}
	return low + 1
}

// defaultPicks ticks every hero below the target and every hero whose level
// is not set (the Director knows better than the sheet); a hero already at
// or above the target starts unticked, and so does one with a level-up on
// offer, since ticking it again is a deliberate replacement.
func defaultPicks(heroes []HeroView, target int) []LevelUpPick {
	out := make([]LevelUpPick, 0, len(heroes))
	for _, h := range heroes {
		n := heroLevelNum(h.Level)
		out = append(out, LevelUpPick{ID: h.ID, Name: h.Name, Level: h.Level, Ticked: h.OfferedTo == 0 && (n == 0 || n < target), OfferedTo: h.OfferedTo, MinTarget: ownTarget(h.Level)})
	}
	return out
}

// readyCount is how many heroes without a level-up on offer are known to be
// below the target.
func readyCount(heroes []HeroView, target int) int {
	n := 0
	for _, h := range heroes {
		if l := heroLevelNum(h.Level); h.OfferedTo == 0 && l > 0 && l < target {
			n++
		}
	}
	return n
}

// markOffered sets OfferedTo and OfferID on the heroes that have a live
// level-up, which draws their pill and their "Take it back". Should a hero
// somehow have two live rows, the higher level shows.
func markOffered(heroes []HeroView, live []LevelUpItem) []HeroView {
	byHero := map[string]LevelUpItem{}
	for _, it := range live {
		if old, ok := byHero[it.EntityID]; !ok || it.To > old.To {
			byHero[it.EntityID] = it
		}
	}
	for i := range heroes {
		if it, ok := byHero[heroes[i].ID]; ok {
			heroes[i].OfferedTo, heroes[i].OfferID = it.To, it.ID
		}
	}
	return heroes
}

// markReady sets ReadyFor on the heroes below the target that have no
// level-up on offer, which draws their pill.
func markReady(heroes []HeroView, target int) []HeroView {
	for i := range heroes {
		if l := heroLevelNum(heroes[i].Level); heroes[i].OfferedTo == 0 && l > 0 && l < target {
			heroes[i].ReadyFor = target
		}
	}
	return heroes
}

// buildLevelUpView is nil with no heroes, since there is nobody to level.
func buildLevelUpView(heroes []HeroView, canSetSelfServe, selfServe bool) *LevelUpView {
	if len(heroes) == 0 {
		return nil
	}
	target := defaultTarget(heroes)
	offered := 0
	for _, h := range heroes {
		if h.OfferedTo > 0 {
			offered++
		}
	}
	v := &LevelUpView{
		Target: target, Ready: readyCount(heroes, target), Total: len(heroes), Offered: offered,
		Picks: defaultPicks(heroes, target), CheckPicks: true,
		SelfServe: selfServe, CanSetSelfServe: canSetSelfServe,
	}
	seen := map[string]bool{}
	for _, h := range heroes {
		if h.PlayerUserID == "" || seen[h.PlayerUserID] {
			continue
		}
		seen[h.PlayerUserID] = true
		name := h.Name
		v.Players = append(v.Players, LevelUpPlayer{UserID: h.PlayerUserID, Name: name})
	}
	return v
}

// validateExtras trims and checks tonight's extras. Named players must be
// members of the campaign, and a group one of this campaign's own (groups is
// the set of ids that exist here), so an extra can never be aimed at a
// stranger or another campaign's group.
func validateExtras(in []LevelUpExtra, members, groups map[string]bool) ([]LevelUpExtra, error) {
	if len(in) > maxExtras {
		return nil, apperror.NewBadRequest(fmt.Sprintf("a night can have at most %d extras", maxExtras))
	}
	out := make([]LevelUpExtra, 0, len(in))
	for _, e := range in {
		name := strings.TrimSpace(e.Name)
		desc := strings.TrimSpace(e.Description)
		if name == "" {
			return nil, apperror.NewBadRequest("every extra needs a name")
		}
		if utf8.RuneCountInString(name) > maxExtraNameLen {
			return nil, apperror.NewBadRequest(fmt.Sprintf("an extra's name can be at most %d characters", maxExtraNameLen))
		}
		if utf8.RuneCountInString(desc) > maxExtraDescLen {
			return nil, apperror.NewBadRequest(fmt.Sprintf("an extra's description can be at most %d characters", maxExtraDescLen))
		}
		aud := ExtraAudience{Kind: audienceEveryone}
		switch e.Audience.Kind {
		case "", audienceEveryone:
		case audiencePlayers:
			seen := map[string]bool{}
			for _, id := range e.Audience.UserIDs {
				if !members[id] {
					return nil, apperror.NewBadRequest("an extra can only be offered to a member of this campaign")
				}
				if !seen[id] {
					seen[id] = true
					aud.UserIDs = append(aud.UserIDs, id)
				}
			}
			if len(aud.UserIDs) == 0 {
				return nil, apperror.NewBadRequest("say who each extra is offered to")
			}
			aud.Kind = audiencePlayers
		case audienceGroup:
			if !groups[e.Audience.GroupID] {
				return nil, apperror.NewBadRequest("that group does not exist in this campaign")
			}
			aud = ExtraAudience{Kind: audienceGroup, GroupID: e.Audience.GroupID}
		default:
			return nil, apperror.NewBadRequest("an extra's audience is everyone, named players or a group")
		}
		out = append(out, LevelUpExtra{Name: name, Description: desc, Audience: aud})
	}
	return out, nil
}
