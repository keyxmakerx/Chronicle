package sessions

import "time"

// Availability state constants. A recurring block is stored only when a member
// is available or actively prefers a time; the ABSENCE of a row means
// "unavailable" (the default wash in the overlay). Exceptions may carry an
// explicit "unavailable" to punch a hole in the recurring pattern for one date.
const (
	AvailAvailable   = "available"
	AvailPreferred   = "preferred"
	AvailUnavailable = "unavailable"
)

// AvailabilityBlock is one stored recurring weekly block, expressed as a
// ZONE-LOCAL wall-clock (RC-12.5): a weekday plus a [start,end) minute range in
// the member's own IANA zone. Never a UTC instant.
type AvailabilityBlock struct {
	ID          string
	CampaignID  string
	UserID      string
	DayOfWeek   int // 0=Sun..6=Sat
	StartMinute int // minutes from local midnight
	EndMinute   int
	State       string // available | preferred
	TZ          string // IANA zone the wall-clock is in
	// WeekCadence is CadenceEveryWeek, CadenceWeekA/B, or a monthly
	// CadenceSkipWeek* (availability_cadence.go). Zero means every week.
	WeekCadence int
	UpdatedAt   time.Time
}

// MemberAvailabilityStatus records that a member ANSWERED the availability
// question for a campaign — not what they answered.
//
// It exists because absence of AvailabilityBlock rows means "unavailable", so
// without this a member who never opened the page and a member who is genuinely
// never free are the same row-count: zero. They are not the same fact, and the
// difference is the one the Director actually needs when a week looks empty.
// Answering with an EMPTY grid writes a row here, which is why this cannot be
// derived from the block tables.
type MemberAvailabilityStatus struct {
	CampaignID string
	UserID     string
	AnsweredAt time.Time
	TZ         string
}

// AvailabilityException overrides the recurring pattern for one real-world
// (Gregorian) date — e.g. "this week I'm away Thursday". When a member has any
// exception rows for a date, those rows REPLACE the recurring pattern for that
// date in the overlay projection.
type AvailabilityException struct {
	ID          string
	CampaignID  string
	UserID      string
	OnDate      string // YYYY-MM-DD
	StartMinute int
	EndMinute   int
	State       string // available | preferred | unavailable
	TZ          string
	UpdatedAt   time.Time
}

// --- API request DTOs (camelCase JSON, consumed by availability.js) ---

// SaveAvailabilityRequest is the bulk save of a member's recurring pattern.
// The whole pattern is replaced atomically (replace-all), so the client always
// sends the complete current grid.
type SaveAvailabilityRequest struct {
	TZ     string                 `json:"tz"`
	Blocks []AvailabilityBlockDTO `json:"blocks"`
}

// AvailabilityBlockDTO is one block in a save request or a "my availability"
// response.
type AvailabilityBlockDTO struct {
	DayOfWeek   int    `json:"dayOfWeek"`   // 0=Sun..6=Sat
	StartMinute int    `json:"startMinute"` // minutes from local midnight
	EndMinute   int    `json:"endMinute"`
	State       string `json:"state"` // available | preferred
	// WeekCadence is 0 every week / 1 week A / 2 week B / 11-15 every week
	// but one week of the month (availability_cadence.go). Omitted by a client
	// that predates alternating weeks, which decodes to 0 — every week — so an
	// old client keeps working and keeps meaning what it always meant.
	WeekCadence int `json:"weekCadence"`
}

// MyAvailabilityResponse is the current user's own recurring pattern, returned
// to seed the paint grid.
type MyAvailabilityResponse struct {
	TZ     string                 `json:"tz"`
	Blocks []AvailabilityBlockDTO `json:"blocks"`
	// Answered is false until the member has saved once. The grid uses it to
	// tell "you have not answered yet" apart from "you answered: never free",
	// which look identical in Blocks (both empty).
	Answered bool `json:"answered"`
	// AnsweredAt is when they last saved or confirmed (RFC3339), so a
	// "confirm your times" ask can tell whether they have answered it.
	AnsweredAt string `json:"answeredAt,omitempty"`
	// AccountTZ is the zone in the member's account settings, "" if none.
	// ZoneConfirmed is true once they answered the one-time question about
	// which zone their hours are in. Together with TZ they decide whether
	// the calendar asks it.
	AccountTZ     string `json:"accountTz,omitempty"`
	ZoneConfirmed bool   `json:"zoneConfirmed"`

	// WeekALabel/WeekBLabel are the YYYY-MM-DD Sundays that start the next week
	// of each alternating track, so the picker can offer two dates the member
	// can find on a calendar instead of the words "odd" and "even".
	WeekALabel string `json:"weekALabel"`
	WeekBLabel string `json:"weekBLabel"`

	// SkipWeeks names, for each one-week-a-month choice, the next real dates
	// it would leave out, so the picker shows "8 to 14 Jan" instead of making
	// the member work out what "the 2nd week" means.
	SkipWeeks []SkipWeekLabel `json:"skipWeeks"`
}

// SkipWeekLabel is one monthly cadence and the next stretch it leaves out,
// From..To inclusive, YYYY-MM-DD in the member's zone.
type SkipWeekLabel struct {
	Cadence int    `json:"cadence"`
	From    string `json:"from"`
	To      string `json:"to"`
}

// AvailabilityAnswerStatus is one member's answered-or-not state, as the
// Director's roster and the nudge action both need it.
type AvailabilityAnswerStatus struct {
	UserID     string `json:"userId"`
	Name       string `json:"name"`
	Answered   bool   `json:"answered"`
	AnsweredAt string `json:"answeredAt,omitempty"` // RFC3339, empty when never
}

// AwayRequest marks (or clears) a stretch of days a member can't play,
// From..To inclusive, as YYYY-MM-DD dates in TZ.
type AwayRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
	TZ   string `json:"tz"`
}

// NudgeResult reports what a nudge actually did — how many members were asked,
// and who. Returned so the Director sees the outcome rather than a silent
// success that may have notified nobody.
type NudgeResult struct {
	Notified []string `json:"notified"` // display names, in roster order
	Skipped  int      `json:"skipped"`  // members who had already answered
}

// AddExceptionRequest adds a per-date override to the current user's pattern.
type AddExceptionRequest struct {
	OnDate      string `json:"onDate"` // YYYY-MM-DD
	StartMinute int    `json:"startMinute"`
	EndMinute   int    `json:"endMinute"`
	State       string `json:"state"` // available | preferred | unavailable
	TZ          string `json:"tz"`
}

// ReplaceDayExceptionsRequest replaces ALL of a member's overrides for one date
// in a single atomic call — the storage side of the "compose the day" editor.
// The client pre-fills the editor with the effective day (recurring pattern)
// and sends the whole composed set back, so marking one hour busy re-sends
// the rest rather than erasing it. An empty Blocks reverts the day to the
// recurring pattern.
type ReplaceDayExceptionsRequest struct {
	OnDate string                    `json:"onDate"` // YYYY-MM-DD
	TZ     string                    `json:"tz"`
	Blocks []ExceptionBlockDTO       `json:"blocks"`
}

// AvailabilityWindowDTO is one TEMPORARY window a member offers for a specific
// real-world date — "I could actually do Tuesday 6–10pm".
//
// Distinct from ExceptionBlockDTO, which is a composed piece of a whole-day
// replacement: a window is an ADDITIVE offer, and the service composes the rest
// of the day around it so the offer can never reduce the member's availability.
type AvailabilityWindowDTO struct {
	OnDate      string `json:"onDate"` // YYYY-MM-DD
	StartMinute int    `json:"startMinute"`
	EndMinute   int    `json:"endMinute"`
}

// ExceptionBlockDTO is one composed block within a day-replace request.
type ExceptionBlockDTO struct {
	StartMinute int    `json:"startMinute"`
	EndMinute   int    `json:"endMinute"`
	State       string `json:"state"` // available | preferred | unavailable
}

// --- Overlay result types (the DM heatmap payload, projected to viewer zone) ---

// WeekOverlay is the heatmap payload for one week, already projected into the
// viewer's zone. Per-hour density (Free/Prefer counts) is visible to ALL
// members; per-member identity (Members[].Lanes and OverlayHour.FreeIDs/
// PreferIDs) is populated ONLY when IncludeDetail is true — owner / DM-granted
// (design §5 / Q1: members see the anonymous aggregate, the DM sees who).
type WeekOverlay struct {
	WeekStart     string          `json:"weekStart"` // YYYY-MM-DD, first column (viewer zone)
	ViewerTZ      string          `json:"viewerTz"`  // IANA label rendered on the grid
	TotalMembers  int             `json:"totalMembers"`
	IncludeDetail bool            `json:"includeDetail"`
	Days          []OverlayDay    `json:"days"`    // exactly 7 columns
	Members       []OverlayMember `json:"members"` // roster (colors/names) — detail only
}

// OverlayDay is one column: a real date and its 24 per-hour aggregate cells.
type OverlayDay struct {
	Date    string        `json:"date"`    // YYYY-MM-DD
	Weekday int           `json:"weekday"` // 0=Sun..6=Sat
	Hours   []OverlayHour `json:"hours"`   // 24 entries; index == hour 0..23
}

// OverlayHour is the aggregate for one hour cell in the viewer's zone. Free
// counts members available (preferred implies available); Prefer is the subset
// who actively prefer it. The client derives the ★ full-house-and-keen marker
// from Free==TotalMembers && Prefer==TotalMembers.
type OverlayHour struct {
	Free      int      `json:"free"`
	Prefer    int      `json:"prefer"`
	FreeIDs   []string `json:"freeIds,omitempty"`   // detail only
	PreferIDs []string `json:"preferIds,omitempty"` // detail only
}

// OverlayMember is one member's roster entry: a stable color for their lane
// plus, for the DM, their projected per-day availability lanes.
//
// Role carries campaigns.Role.DisplayName() (Owner / Scribe / Player),
// resolved by the handler from the campaign roster, never derived here from
// IsOwner alone — that would mislabel a co-DM as "player" on the one surface
// whose subject is who-may-see-what. IsCoDM carries the DM grant separately
// so a consumer can mark it without the role string encoding two facts.
type OverlayMember struct {
	UserID string        `json:"userId"`
	Name   string        `json:"name"`
	Color  string        `json:"color"`
	Avatar *string       `json:"avatar,omitempty"`
	Role   string        `json:"role"` // campaigns.Role.DisplayName(): Owner | Scribe | Player
	// IsCoDM is the DM grant (campaigns.CampaignContext.CanControlWorldState's
	// second clause). A co-DM is not a role — it is a capability laid over one —
	// so it rides beside Role rather than replacing it.
	IsCoDM bool `json:"isCoDm,omitempty"`
	// TZ is the member's stored IANA zone, EMPTY when they have not set one.
	// Empty is a first-class state and must stay one: users.timezone is
	// NULLABLE, and a clock rendered for a zone-less member as a UTC guess
	// would be a guess presented as fact. Consumers print a "zone not set"
	// repair and no clock.
	//
	// It is a DTO field and deliberately NOT a campaign_members column: zone
	// is a user-account fact, campaign-independent, and duplicating it per
	// membership would create a second copy that can go stale.
	TZ    string        `json:"tz,omitempty"`
	Lanes []LaneSegment `json:"lanes,omitempty"`
	// HasAnswered separates "answered: never free" from "has not answered" —
	// both of which render as empty Lanes and must not be presented as the
	// same fact.
	HasAnswered bool `json:"hasAnswered"`
	// OffDays are the columns (0..6) the member marked as a day they can't
	// play although their usual hours would have had them free, so the DM
	// can tell a change from a member who is never free that day.
	OffDays []int `json:"offDays,omitempty"`
}

// LaneSegment is one contiguous availability run for a member on one column,
// already converted to the viewer's zone.
type LaneSegment struct {
	DayIndex    int    `json:"day"`   // 0..6 (column offset from WeekStart)
	StartMinute int    `json:"start"` // viewer-zone minute-of-day
	EndMinute   int    `json:"end"`
	State       string `json:"state"` // available | preferred
}

// overlayMemberInput is the handler→service projection input, mapped from
// campaigns.CampaignMember so the pure builder stays free of the campaigns
// import and is trivially unit-testable.
//
// RoleLabel and IsCoDM are resolved by the HANDLER, from campaigns.Role
// .DisplayName() and the campaign's DmGrantIDs setting, rather than derived
// here — that keeps this file campaigns-free while still letting the overlay
// print the truth. IsOwner survives as the ORDERING key (owners first), a
// different question from what a row is labelled.
type overlayMemberInput struct {
	UserID string
	Name   string
	Avatar *string
	// IsOwner is the stable-order key, not the label.
	IsOwner bool
	// RoleLabel is campaigns.Role.DisplayName(); IsCoDM is the DM grant.
	RoleLabel string
	IsCoDM    bool
	// TZ is the member's stored IANA zone, "" when unset (see OverlayMember.TZ).
	TZ string
	// HasAnswered is the answered-or-not fact, resolved by the handler from the
	// status store and carried through so the pure builder stays store-free.
	HasAnswered bool
}

// availabilityPalette is a colorblind-friendly (CVD-checked) set of lane
// colors, assigned to members by stable index so a member keeps one color
// across renders. Mirrors the signed mockup's member palette intent; the
// per-campaign owner-editable colors of later phases can override these.
var availabilityPalette = []string{
	"#2a78d6", // blue
	"#e34948", // red
	"#eb6834", // orange
	"#e87ba4", // pink
	"#eda100", // amber
	"#3fa672", // green
	"#8b5cf6", // violet
	"#0891b2", // cyan
	"#b45309", // brown
	"#64748b", // slate
}

// paletteColor returns a stable lane color for the member at index i.
func paletteColor(i int) string {
	return availabilityPalette[i%len(availabilityPalette)]
}

// ConfirmZoneRequest answers the one-time question about which zone a
// member's weekly hours are in. Mode is "relabel" (keep the boxes, they were
// meant in TZ), "convert" (they really were in the saved zone; move them so
// the real times stay, now told in TZ) or "keep" (the saved zone is right).
type ConfirmZoneRequest struct {
	Mode string `json:"mode"`
	TZ   string `json:"tz"`
}
