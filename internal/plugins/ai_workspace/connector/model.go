// Package connector lets an AI app (Claude, ChatGPT, Open WebUI, LM Studio)
// connect straight to one campaign over the Model Context Protocol, look
// things up and ask for changes, with nothing to copy and paste. No tool
// changes a page: a request for changes waits until the key's maker reviews
// it in Chronicle, so an AI app set to allow everything still can't apply
// anything.
//
// A connection is a key the campaign's owner, or a player the owner lets use
// AI, makes for themselves. The key is shown once, sent by the AI app as a
// request header, kept only as its SHA-256, expires on its own and can be
// revoked. It is scoped to one person, one campaign. What it may see and its
// Change setting are kept with it and read on every call, so its maker can
// change them, or pause the key, without making a new one. An owner's key
// dies as soon as its maker no longer owns the campaign, a player's as soon
// as they leave it.
// Every tool call is logged for the key's maker as "What it did".
package connector

import (
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/ai_workspace/aiexport"
)

// Connection is one key a person made for their AI app.
type Connection struct {
	ID         int64
	CampaignID string
	// UserID is who made the key: the owner, or a player (ForPlayer).
	// Answers are read as them.
	UserID string
	// KeyHash is the hex SHA-256 of the key; the key itself is never kept.
	KeyHash string
	// KeyHint is the key's last four characters, to tell keys apart.
	KeyHint string
	// Privacy is what the AI may see. The owner may change it later on their
	// own key; a player's key is always Safe.
	Privacy aiexport.PrivacyMode
	// CanAsk is the Change setting: true lets the AI ask for changes, false
	// ("Only look") only lets it read. The key's maker may change it later.
	CanAsk bool
	// ClientName is what the AI app called itself when it connected
	// (untrusted, cleaned and cut to clientNameMax).
	ClientName string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
	// PausedAt is set while the key is paused; it is refused until someone
	// who may lift the pause (PausedLevel) resumes it.
	PausedAt *time.Time
	// PausedBy and PausedLevel say who paused the key and from what standing,
	// so a resume can be refused to anyone below them. Both are empty on a
	// pause made before they were kept, and while the key is not paused.
	PausedBy    string
	PausedLevel PauseLevel
	// ForPlayer marks a key a player made: it reads as that player, works
	// only while players may use AI, and its requests wait for the player.
	ForPlayer bool
}

// PauseLevel is the standing a pause was made from. A pause can be lifted only
// from the same standing or a higher one, so an owner cannot undo a site
// admin's pause and a player cannot undo their owner's.
type PauseLevel string

const (
	// PauseSelf: the key's holder paused their own key.
	PauseSelf PauseLevel = "self"
	// PauseOwner: the campaign's owner paused someone else's key.
	PauseOwner PauseLevel = "owner"
	// PauseAdmin: a site admin paused the key.
	PauseAdmin PauseLevel = "admin"
)

// rank orders the levels. An unknown or empty level (a pause made before the
// level was kept) ranks as the owner's: the owner or an admin may lift it, the
// key's holder may not, since we can't tell they paused it themselves.
func (l PauseLevel) rank() int {
	switch l {
	case PauseSelf:
		return 1
	case PauseAdmin:
		return 3
	}
	return 2
}

// CanLift reports whether someone standing at by may resume a pause made at l.
func (l PauseLevel) CanLift(by PauseLevel) bool { return by.rank() >= l.rank() }

// Pause is one pause being recorded: when, by whom and from what standing.
type Pause struct {
	At    time.Time
	By    string
	Level PauseLevel
}

// ResumableBy reports whether someone standing at by may resume the key. A key
// that is not paused has nothing to lift.
func (c *Connection) ResumableBy(by PauseLevel) bool {
	return c.PausedAt == nil || c.PausedLevel.CanLift(by)
}

// Expired reports whether the key has run out at now.
func (c *Connection) Expired(now time.Time) bool { return !now.Before(c.ExpiresAt) }

// Live reports whether the key still opens the campaign at now.
func (c *Connection) Live(now time.Time) bool { return c.RevokedAt == nil && !c.Expired(now) }

// Call is one tool call, as "What it did" lists it.
type Call struct {
	ID           int64
	ConnectionID int64
	CampaignID   string
	At           time.Time
	// Tool is the tool's name; Summary says in plain words what was asked.
	Tool    string
	Summary string
	// Note is the answer's size ("3 pages") or why it wasn't answered.
	Note string
	OK   bool
}

// Request is what an AI asked for, waiting for its key's maker to review.
type Request struct {
	ID           int64
	CampaignID   string
	ConnectionID int64
	// AppName is the connected app's name when it asked (untrusted, cleaned).
	AppName string
	// Summary is the AI's own one line about the request (untrusted, shown
	// in quotes); Counts is Chronicle's ("2 to add, 1 to change").
	Summary string
	Counts  string
	Blocks  int
	// Body is the blocks, in the copy-and-paste format. Only Request reads
	// it; lists leave it empty.
	Body string
	// Notes is what Ask noticed about a request it kept, for the AI that
	// sent it. It is told once with the answer and never stored.
	Notes     []string
	Status    string
	Outcome   string
	CreatedAt time.Time
	DecidedAt *time.Time
}

// A request's status.
const (
	RequestWaiting = "waiting"
	// RequestApplying is held while an Apply writes, so a second Apply of
	// the same request finds it taken instead of writing it twice.
	RequestApplying   = "applying"
	RequestAnswered   = "answered"
	RequestTurnedDown = "turned_down"
	// RequestWithdrawn: the AI that asked took the request back before it
	// was answered; Outcome holds the reason it gave, for the owner.
	RequestWithdrawn = "withdrawn"
)

// Limits on what a connection may do and keep.
const (
	// KeyLifetime is how long a new key works before it runs out.
	KeyLifetime = 90 * 24 * time.Hour
	// A connection's tool calls come from a bucket of callsBurst that
	// refills one call each callRefill, so an AI can run a burst of lookups
	// and then keeps a steady pace; callsPerDay caps a day. A call over the
	// pace is answered with how long to wait, as a tool result the AI reads.
	callsBurst  = 30
	callRefill  = time.Second
	callsPerDay = 2000
	// Every request, handshakes and tool lists included, has a looser
	// bucket in front, answered 429 with Retry-After when it runs dry: it
	// only stops a flood, never a steady AI.
	requestsBurst  = 120
	requestsRefill = 500 * time.Millisecond
	// CallsKept is how many calls per person and campaign "What it did" keeps.
	CallsKept = 500
	// clientNameMax caps the name an AI app gives itself.
	clientNameMax = 64
	// summaryMax and noteMax match the call log's columns.
	summaryMax = 200
	noteMax    = 120
	// outcomeMax matches ai_connection_requests.outcome: the counts and each
	// failed change's reason.
	outcomeMax = 1000
	// withdrawReasonMax caps the reason an AI gives for withdrawing a
	// request, which is kept as the request's outcome.
	withdrawReasonMax = 300
	// changesMax caps one request's size and blocksMax its blocks, which
	// keeps what checking it costs small; requestsWaiting caps how many
	// wait for the owner at once, so an AI can't bury them; requestsKept
	// is how many answered ones are kept for the page.
	changesMax      = 256 * 1024
	blocksMax       = 200
	requestsWaiting = 20
	requestsKept    = 100
)
