package connector

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/records"
)

// memRepo is an in-memory Repository. disabled marks makers whose account is
// disabled, which FindByHash hides as the SQL does.
type memRepo struct {
	mu       sync.Mutex
	conns    []*Connection
	calls    []Call
	reqs     []*Request
	disabled map[string]bool
}

func (r *memRepo) Replace(_ context.Context, c *Connection) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c.PausedAt, c.PausedBy, c.PausedLevel = nil, "", ""
	for _, old := range r.conns {
		if old.CampaignID == c.CampaignID && old.UserID == c.UserID {
			c.PausedAt, c.PausedBy, c.PausedLevel = old.PausedAt, old.PausedBy, old.PausedLevel
		}
		if old.CampaignID == c.CampaignID && old.UserID == c.UserID && old.RevokedAt == nil {
			t := c.CreatedAt
			old.RevokedAt = &t
		}
	}
	cp := *c
	cp.ID = int64(len(r.conns) + 1)
	r.conns = append(r.conns, &cp)
	return cp.ID, nil
}

func (r *memRepo) RevokeAll(_ context.Context, campaignID string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		if c.CampaignID == campaignID && c.RevokedAt == nil {
			t := at
			c.RevokedAt = &t
		}
	}
	return nil
}

func (r *memRepo) RevokeMadeBy(_ context.Context, campaignID, userID string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		if c.CampaignID == campaignID && c.UserID == userID && c.RevokedAt == nil {
			t := at
			c.RevokedAt = &t
		}
	}
	return nil
}

func (r *memRepo) RevokeOne(_ context.Context, campaignID string, id int64, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		if c.CampaignID == campaignID && c.ID == id && c.RevokedAt == nil {
			t := at
			c.RevokedAt = &t
		}
	}
	return nil
}

func (r *memRepo) RevokeAllMadeBy(_ context.Context, userID string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		if c.UserID == userID && c.RevokedAt == nil {
			t := at
			c.RevokedAt = &t
		}
	}
	return nil
}

// RevokeGuestKeys ends the keys of the users listed in testGuests.
func (r *memRepo) RevokeGuestKeys(_ context.Context, at time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var n int64
	for _, c := range r.conns {
		if testGuests[c.UserID] && c.RevokedAt == nil {
			t := at
			c.RevokedAt = &t
			n++
		}
	}
	return n, nil
}

func (r *memRepo) SetPaused(_ context.Context, campaignID string, id int64, p *Pause) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		if c.CampaignID == campaignID && c.ID == id && c.RevokedAt == nil {
			c.PausedAt, c.PausedBy, c.PausedLevel = nil, "", ""
			if p != nil {
				at := p.At
				c.PausedAt, c.PausedBy, c.PausedLevel = &at, p.By, p.Level
			}
		}
	}
	return nil
}

func (r *memRepo) SetAccess(_ context.Context, campaignID string, id int64, privacy aiexport.PrivacyMode, canAsk bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		if c.CampaignID == campaignID && c.ID == id && c.RevokedAt == nil {
			c.Privacy, c.CanAsk = privacy, canAsk
		}
	}
	return nil
}

func (r *memRepo) Current(_ context.Context, campaignID, userID string) (*Connection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.conns) - 1; i >= 0; i-- {
		if c := r.conns[i]; c.CampaignID == campaignID && c.UserID == userID && c.RevokedAt == nil {
			cp := *c
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memRepo) PlayerKeys(_ context.Context, campaignID string, now, _ time.Time) ([]KeyRow, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []KeyRow
	for i := len(r.conns) - 1; i >= 0; i-- {
		if c := r.conns[i]; c.CampaignID == campaignID && c.ForPlayer && c.Live(now) {
			k := KeyRow{Connection: *c, PersonName: c.UserID}
			k.KeyHash = ""
			out = append(out, k)
		}
	}
	return out, nil
}

// userOf is who made the connection id; requests and calls belong to them.
func (r *memRepo) userOf(id int64) string {
	for _, c := range r.conns {
		if c.ID == id {
			return c.UserID
		}
	}
	return ""
}

func (r *memRepo) FindByHash(_ context.Context, hash string) (*Connection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		if c.KeyHash == hash && !r.disabled[c.UserID] {
			cp := *c
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memRepo) MarkUsed(_ context.Context, id int64, at time.Time, name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.conns {
		if c.ID == id {
			t := at
			c.LastUsedAt = &t
			if name != "" {
				c.ClientName = name
			}
		}
	}
	return nil
}

func (r *memRepo) AddCall(_ context.Context, call *Call) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *call
	cp.ID = int64(len(r.calls) + 1)
	r.calls = append(r.calls, cp)
	return nil
}

func (r *memRepo) RecentCalls(_ context.Context, campaignID, userID string, limit int) ([]Call, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Call
	for i := len(r.calls) - 1; i >= 0 && len(out) < limit; i-- {
		if r.calls[i].CampaignID == campaignID && r.userOf(r.calls[i].ConnectionID) == userID {
			out = append(out, r.calls[i])
		}
	}
	return out, nil
}

func (r *memRepo) PruneCalls(context.Context, string, string, int) error { return nil }

func (r *memRepo) AddRequest(_ context.Context, q *Request, max int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	waiting := 0
	who := r.userOf(q.ConnectionID)
	for _, x := range r.reqs {
		if x.CampaignID == q.CampaignID && x.Status == RequestWaiting && r.userOf(x.ConnectionID) == who {
			if x.Body == q.Body {
				return 0, ErrAlreadyWaiting
			}
			waiting++
		}
	}
	if waiting >= max {
		return 0, ErrTooManyWaiting
	}
	cp := *q
	cp.ID = int64(len(r.reqs) + 1)
	r.reqs = append(r.reqs, &cp)
	return cp.ID, nil
}

func (r *memRepo) Requests(_ context.Context, campaignID, userID, status string, limit int) ([]Request, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Request
	for i := len(r.reqs) - 1; i >= 0 && len(out) < limit; i-- {
		if q := r.reqs[i]; q.CampaignID == campaignID && q.Status == status && r.userOf(q.ConnectionID) == userID {
			cp := *q
			cp.Body = ""
			out = append(out, cp)
		}
	}
	return out, nil
}

func (r *memRepo) DecidedRequests(_ context.Context, campaignID, userID string, from, to time.Time, limit int) ([]Request, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Request
	for _, q := range r.reqs {
		if q.CampaignID != campaignID || r.userOf(q.ConnectionID) != userID || (q.Status != RequestAnswered && q.Status != RequestTurnedDown && q.Status != RequestWithdrawn) {
			continue
		}
		at := q.CreatedAt
		if q.DecidedAt != nil {
			at = *q.DecidedAt
		}
		if at.Before(from) || !at.Before(to) {
			continue
		}
		cp := *q
		cp.Body = ""
		out = append(out, cp)
	}
	sort.SliceStable(out, func(i, j int) bool { return answerTime(out[i]).After(answerTime(out[j])) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func answerTime(q Request) time.Time {
	if q.DecidedAt != nil {
		return *q.DecidedAt
	}
	return q.CreatedAt
}

func (r *memRepo) Request(_ context.Context, campaignID, userID string, id int64) (*Request, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, q := range r.reqs {
		if q.ID == id && q.CampaignID == campaignID && r.userOf(q.ConnectionID) == userID {
			cp := *q
			return &cp, nil
		}
	}
	return nil, nil
}

func (r *memRepo) MoveRequest(_ context.Context, campaignID, userID string, id int64, from, to, outcome string, at time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, q := range r.reqs {
		if q.ID == id && q.CampaignID == campaignID && r.userOf(q.ConnectionID) == userID && q.Status == from {
			t := at
			q.Status, q.Outcome, q.DecidedAt = to, outcome, &t
			return true, nil
		}
	}
	return false, nil
}

func (r *memRepo) PruneRequests(context.Context, string, string, int) error { return nil }

// owners says who owns which campaign; a campaign missing from the map is
// deleted or in the Trash. Members are listed in testMembers.
type owners map[string]string

// testMembers is who else is in each campaign, for player keys.
var testMembers = map[string][]string{"camp-1": {"player-1", "player-2"}}

// testGuests is the members who joined with a guest code.
var testGuests = map[string]bool{}

func (o owners) Check(_ context.Context, campaignID, userID string) (string, error) {
	if owner, ok := o[campaignID]; ok && owner == userID {
		return "Ashfall", nil
	}
	return "", ErrNotOwner
}

func (o owners) CheckMember(ctx context.Context, campaignID, userID string) (string, error) {
	if name, err := o.Check(ctx, campaignID, userID); err == nil {
		return name, nil
	}
	if _, ok := o[campaignID]; !ok {
		return "", ErrNotMember
	}
	for _, m := range testMembers[campaignID] {
		if m == userID {
			if testGuests[userID] {
				return "", ErrGuest
			}
			return "Ashfall", nil
		}
	}
	return "", ErrNotMember
}

// memTables is a rolling-tables store that fails the test's read-only
// promise if anything writes to it.
type memTables struct {
	doc    records.TableDoc
	writes int
}

func (m *memTables) Get(context.Context, string) (records.TableDoc, error) { return m.doc, nil }
func (m *memTables) Put(context.Context, string, records.TableDoc, string) error {
	m.writes++
	return nil
}

func lootTables() *memTables {
	return &memTables{doc: records.TableDoc{Tables: []records.Table{{ID: "loot", Name: "Loot", Entries: []records.Entry{{Name: "Gem", Weight: 1}}}}}}
}
