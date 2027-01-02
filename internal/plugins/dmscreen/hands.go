package dmscreen

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// A raised hand: a player asks for the Director's attention without speaking
// over the table. It may go up in Chronicle or in Foundry, and the Director is
// told in both. Hands live in memory only: one left up across a restart was
// answered long ago.

// handLasts is how long a hand stays up with nobody answering it, so one left
// up on a closed laptop is gone by the next game night.
const handLasts = 2 * time.Hour

// errHandToYourself answers someone who runs the game and is looking at the
// players' screen as a player.
var errHandToYourself = apperror.NewValidation("you run this game, so a raised hand would only reach you")

// Hand is one raised hand as the Director's screen shows it.
type Hand struct {
	UserID string `json:"userId"`
	// Name is the player's, Hero their character's; Hero is empty when they
	// have none.
	Name     string    `json:"name"`
	Hero     string    `json:"hero,omitempty"`
	HeroID   string    `json:"heroId,omitempty"`
	Portrait string    `json:"portrait,omitempty"`
	At       time.Time `json:"at"`
}

// HandOwner is one player who can raise a hand.
type HandOwner struct {
	Name, Hero, HeroID, Portrait string
}

// HandChange is the whole of what goes on the wire when a hand moves. Go is
// set when the Director answered it with "Go ahead".
type HandChange struct {
	UserID string `json:"userId"`
	Up     bool   `json:"up"`
	Go     bool   `json:"go,omitempty"`
}

// HandOwners names the campaign's players by user id, as the viewer may see
// them. The owner and co-DMs are never among them: a hand is raised to them.
type HandOwners interface {
	HandOwners(ctx context.Context, campaignID string, v Viewer) (map[string]HandOwner, error)
}

// HandPublisher tells the Directors, the player themselves and the Foundry
// module that a hand moved. Best effort: each reads the hands again when its
// page opens.
type HandPublisher interface {
	HandChanged(campaignID string, c HandChange)
}

// Hands keeps who has a hand up in each campaign.
type Hands struct {
	owners HandOwners
	pub    HandPublisher
	now    func() time.Time

	mu sync.Mutex
	up map[string]map[string]time.Time
}

// NewHands returns an empty set of hands. pub may be nil.
func NewHands(owners HandOwners, pub HandPublisher) *Hands {
	return &Hands{owners: owners, pub: pub, now: time.Now, up: map[string]map[string]time.Time{}}
}

// List is every hand up, oldest first, for the people running the campaign.
func (h *Hands) List(ctx context.Context, campaignID string, v Viewer) ([]Hand, error) {
	if !v.IsOwner() {
		return nil, apperror.NewForbidden("only the people running this campaign can see every raised hand")
	}
	h.mu.Lock()
	h.sweep(campaignID)
	out := make([]Hand, 0, len(h.up[campaignID]))
	for uid, at := range h.up[campaignID] {
		out = append(out, Hand{UserID: uid, At: at})
	}
	h.mu.Unlock()
	if len(out) == 0 {
		return out, nil
	}
	players, err := h.owners.HandOwners(ctx, campaignID, v)
	if err != nil {
		return nil, err
	}
	kept := out[:0]
	for _, x := range out {
		who, ok := players[x.UserID]
		if !ok {
			continue // left the campaign with a hand up
		}
		x.Name, x.Hero, x.HeroID, x.Portrait = who.Name, who.Hero, who.HeroID, who.Portrait
		kept = append(kept, x)
	}
	sort.Slice(kept, func(i, j int) bool {
		if kept[i].At.Equal(kept[j].At) {
			return kept[i].UserID < kept[j].UserID
		}
		return kept[i].At.Before(kept[j].At)
	})
	return kept, nil
}

// Mine is whether the viewer's own hand is up.
func (h *Hands) Mine(campaignID string, v Viewer) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sweep(campaignID)
	_, up := h.up[campaignID][v.UserID]
	return up
}

// SetMine raises or lowers the viewer's own hand.
func (h *Hands) SetMine(ctx context.Context, campaignID string, v Viewer, up bool) error {
	if !v.CanOpenPlayerScreen() {
		return errNotPlayer
	}
	if up {
		players, err := h.owners.HandOwners(ctx, campaignID, v)
		if err != nil {
			return err
		}
		if _, ok := players[v.UserID]; !ok {
			return errHandToYourself
		}
	}
	h.set(campaignID, v.UserID, up, false)
	return nil
}

// Set moves one player's hand for the people running the campaign: the
// Director's Go ahead and Lower it, and what the Foundry module saw.
func (h *Hands) Set(ctx context.Context, campaignID string, v Viewer, userID string, up, goAhead bool) error {
	if !v.IsOwner() {
		return apperror.NewForbidden("only the people running this campaign can answer a raised hand")
	}
	if up {
		players, err := h.owners.HandOwners(ctx, campaignID, v)
		if err != nil {
			return err
		}
		if _, ok := players[userID]; !ok {
			return apperror.NewNotFound("no such player in this campaign")
		}
	}
	h.set(campaignID, userID, up, goAhead && !up)
	return nil
}

// set says so only when something changed, so two sides repeating each
// other's news can never go round in a circle.
func (h *Hands) set(campaignID, userID string, up, goAhead bool) {
	h.mu.Lock()
	h.sweep(campaignID)
	_, was := h.up[campaignID][userID]
	if up && !was {
		if h.up[campaignID] == nil {
			h.up[campaignID] = map[string]time.Time{}
		}
		h.up[campaignID][userID] = h.now()
	}
	if !up && was {
		delete(h.up[campaignID], userID)
		if len(h.up[campaignID]) == 0 {
			delete(h.up, campaignID)
		}
	}
	h.mu.Unlock()
	if up != was && h.pub != nil {
		h.pub.HandChanged(campaignID, HandChange{UserID: userID, Up: up, Go: goAhead})
	}
}

// sweep drops hands nobody answered. The caller holds the lock.
func (h *Hands) sweep(campaignID string) {
	for uid, at := range h.up[campaignID] {
		if h.now().Sub(at) > handLasts {
			delete(h.up[campaignID], uid)
		}
	}
}
