// Package websocket provides a campaign-scoped WebSocket hub that pushes domain
// events (entity changes, map updates, calendar advances) from the server to
// browsers and external clients (Foundry VTT), so they stay live without
// polling. It is one-way: a client's own messages are read and discarded.
package websocket

import "encoding/json"

// MessageType identifies the kind of event being broadcast.
type MessageType string

// Entity sync messages.
const (
	MsgEntityCreated MessageType = "entity.created"
	MsgEntityUpdated MessageType = "entity.updated"
	MsgEntityDeleted MessageType = "entity.deleted"
)

// MsgPageChanged tells a reader's open page to fetch itself again. It carries
// no content, so it can go to every member, but only for pages everyone may
// read: a hidden page never announces itself to a player's socket.
const MsgPageChanged MessageType = "page.changed"

// MsgShopChanged tells an open shop room that the shop's wares changed: a
// purchase, a restock, a new price, a listing added or taken away. ResourceID
// is the shop's page and there is no payload, so it can reach every member of
// a shop page everyone may read; the room reads its wares again over HTTP,
// where what each viewer sees is decided. Not a change-feed type.
const MsgShopChanged MessageType = "shop.changed"

// Map sync messages.
const (
	MsgMapUpdated     MessageType = "map.updated"
	MsgDrawingCreated MessageType = "drawing.created"
	MsgDrawingUpdated MessageType = "drawing.updated"
	MsgDrawingDeleted MessageType = "drawing.deleted"
	MsgTokenCreated   MessageType = "token.created"
	MsgTokenMoved     MessageType = "token.moved"
	MsgTokenUpdated   MessageType = "token.updated"
	MsgTokenDeleted   MessageType = "token.deleted"
	MsgMarkerCreated  MessageType = "marker.created"
	MsgMarkerUpdated  MessageType = "marker.updated"
	MsgMarkerDeleted  MessageType = "marker.deleted"
	// Fog and layer messages have a type per lifecycle step so clients can
	// tell create, update and delete apart without re-fetching the full
	// sub-resource list.
	MsgFogCreated   MessageType = "fog.created"
	MsgFogUpdated   MessageType = "fog.updated"
	MsgFogDeleted   MessageType = "fog.deleted"
	MsgLayerCreated MessageType = "layer.created"
	MsgLayerUpdated MessageType = "layer.updated"
	MsgLayerDeleted MessageType = "layer.deleted"
)

// MsgHexChanged tells map viewers that a map's hex layer changed. The payload
// is {map_id, version, party_path?} and never cell contents: clients refetch
// the role-filtered read, so who may see what is decided in one place.
// party_path rides along only when every hex on it is explored. Not a
// change-feed type: the filtered read is the source of truth. Like every map
// message it reaches only those Players the map was given to.
const MsgHexChanged MessageType = "hex.changed"

// MsgMapItemsChanged tells map viewers that a map's pins, drawings or shadows
// changed. The payload is {map_id, kind} with kind one of "markers",
// "drawings" or "shadows", and never any item content: a viewer refetches the
// role-filtered read, so a player only ever learns what their own refetch
// returns. Making or deleting a hidden pin or drawing goes only to that item's
// audience, so players are not told that a hidden thing came or went. Not a
// change-feed type: the filtered read is the source of truth.
const MsgMapItemsChanged MessageType = "map.items.changed"

// Calendar sync messages.
const (
	MsgCalendarEventCreated     MessageType = "calendar.event.created"
	MsgCalendarEventUpdated     MessageType = "calendar.event.updated"
	MsgCalendarEventDeleted     MessageType = "calendar.event.deleted"
	MsgCalendarDateAdvanced     MessageType = "calendar.date.advanced"
	MsgCalendarSeasonChanged    MessageType = "calendar.season.changed"
	MsgCalendarMoonPhaseChanged MessageType = "calendar.moon.phase_changed"
	MsgCalendarWeatherChanged   MessageType = "calendar.weather.changed"
	MsgCalendarStructureUpdated MessageType = "calendar.structure.updated"
	MsgCalendarEraChanged       MessageType = "calendar.era.changed"
	// Cycle + festival mutations fan out a sub-resource event in addition
	// to the umbrella structure.updated, so a subscriber can act at the
	// granularity it needs.
	MsgCalendarCycleChanged        MessageType = "calendar.cycle.changed"
	MsgCalendarFestivalChanged     MessageType = "calendar.festival.changed"
	MsgCalendarWorldstateChanged   MessageType = "calendar.worldstate.changed"
	MsgCalendarWeatherZonesChanged MessageType = "calendar.weather.zones.changed"
)

// Entity type sync messages.
const (
	MsgEntityTypeCreated MessageType = "entity_type.created"
	MsgEntityTypeUpdated MessageType = "entity_type.updated"
	MsgEntityTypeDeleted MessageType = "entity_type.deleted"
)

// Relation sync messages, one per relation row written. ResourceID is the
// row's source entity, so a client can follow one entity's relations (a
// character's inventory) and the change feed collapses them per entity.
const (
	MsgRelationCreated         MessageType = "relation.created"
	MsgRelationDeleted         MessageType = "relation.deleted"
	MsgRelationMetadataUpdated MessageType = "relation.metadata_updated"
)

// Note sync messages.
const (
	MsgNoteCreated MessageType = "note.created"
	MsgNoteUpdated MessageType = "note.updated"
	MsgNoteDeleted MessageType = "note.deleted"
)

// isNoteMessage reports whether t is one of the note.* events above.
func isNoteMessage(t MessageType) bool {
	return t == MsgNoteCreated || t == MsgNoteUpdated || t == MsgNoteDeleted
}

// isGrantMessage reports whether a notes-grant socket (an outside app's
// frame) may be sent t: the notes, and what the screens' Table follows (rolls,
// what was shown, card decks, homebrew asks, the crafting benches, the empty notes
// that a turn order or tracker moved). Every other gate in DeliversTo
// still applies, so the frame gets no more than its holder's browser would.
func isGrantMessage(t MessageType) bool {
	switch t {
	case MsgRollMade, MsgTableShown, MsgDecksChanged, MsgDecksMoment, MsgHomebrewAsk, MsgHomebrewAnswered, MsgCraftingBenches, MsgFightStale, MsgTrackersStale:
		return true
	case MsgEntityNoteCreated, MsgEntityNoteUpdated, MsgEntityNoteDeleted:
		// The notebook lists a page's Player Notes beside its jots.
		return true
	}
	return isNoteMessage(t)
}

// Entity notes sync messages (player-notes addon). Distinct from note.*
// because the data model + audience semantics are different — these
// fire from internal/widgets/entity_notes, those from internal/widgets/notes.
const (
	MsgEntityNoteCreated MessageType = "entity_note.created"
	MsgEntityNoteUpdated MessageType = "entity_note.updated"
	MsgEntityNoteDeleted MessageType = "entity_note.deleted"
)

// Stash and downtime messages. Payloads carry ids and statuses only.
const (
	MsgStashMoved        MessageType = "stash.moved"
	MsgStashRequested    MessageType = "stash.requested"
	MsgStashSettled      MessageType = "stash.settled"
	MsgStashMoneyChanged MessageType = "stash.money_changed"
	MsgDowntimeChanged   MessageType = "downtime.changed"
)

// Foundry table messages. Sent to the campaign's Foundry module only to
// act at the table; never recorded in the sync change feed.
const (
	// MsgNPCSpotlight asks Foundry to spotlight the NPC page's token.
	// ResourceID is the entity id; always published RequiresDM.
	MsgNPCSpotlight MessageType = "npc.spotlight"

	// MsgSystemStateUpdated tells the GM side that a page's per-system
	// state changed. ResourceID is the entity id; the payload names the
	// system and key only, never the state. Always published RequiresDM
	// and deliberately not a change-feed type: the state is read through
	// its own route, not replayed from the feed.
	MsgSystemStateUpdated MessageType = "system_state.updated"

	// MsgHeroLayersChanged tells the GM side that a layer was put on or
	// taken off a page. ResourceID is the entity id and there is no
	// payload; the layers are read through their own route. Always
	// published RequiresDM, and recorded in the change feed as
	// `hero_layers` so a reconnecting module re-reads only those heroes.
	MsgHeroLayersChanged MessageType = "hero_layers.changed"

	// MsgCreatureAddRequested asks Foundry to make the actor for a creature
	// page now, from the page's "Add to Foundry" button. ResourceID is the
	// entity id and there is no payload. Always published RequiresDM, and
	// recorded in the change feed as `creature_add` so a world that was
	// closed makes the actor when it next connects.
	MsgCreatureAddRequested MessageType = "creature_add.requested"
)

// MsgSystemEntryChanged tells the GM side that one of the campaign's own
// pick-list entries was made, saved or deleted. The payload names the field
// ("kit") only, never the entry, so a Directors-only entry's name never goes
// out; the module re-reads that field's entries through /system-entries and
// refreshes the items it made from them. Always published RequiresDM, and
// not a change-feed type: the module re-checks those items on every connect.
const MsgSystemEntryChanged MessageType = "system_entry.changed"

// Quest messages. They carry ids only (and a quest's version), so a page
// reading them fetches again through its own route; not change-feed types.
const (
	// MsgQuestUpdated says a quest sheet was saved. ResourceID is the page id.
	MsgQuestUpdated MessageType = "quest.updated"
	// MsgNoticeBoardsUpdated says a home's notice boards changed. ResourceID
	// is the page id, or the category id for a category's boards.
	MsgNoticeBoardsUpdated MessageType = "notice_boards.updated"
)

// MsgRollMade carries one roll of the campaign's roll log, already shaped for
// its audience (a blind roll's roller gets a copy without the result). Not a
// change-feed type: a reconnect never replays old rolls; the log is read
// through its own route.
const MsgRollMade MessageType = "roll.made"

// MsgTableShown carries one thing a running scene showed, to everyone or to
// one player (and the DM team). Not a change-feed type: a player who was
// offline reads the night's list through its own route.
const MsgTableShown MessageType = "table.shown"

// MsgDecksChanged tells a client that its own view of the card decks changed,
// so it fetches its hand again. It carries no payload and no id of any deck,
// card or copy, and its audience is decided only from facts the receiver could
// already read (see the decks plugin's audience rule), so receiving one says
// nothing about what moved. Not a change-feed type: the fragments are read
// through their own routes.
const MsgDecksChanged MessageType = "decks.changed"

// MsgDecksMoment tells the Directors that a card's moment opened, changed or
// closed, so their Table fetches the moments again. It carries no payload and
// no id: it is always published RequiresDM, because that a moment came, and for
// which card, is the Director's alone. Not a change-feed type.
const MsgDecksMoment MessageType = "decks.moment"

// MsgTablePause tells the Directors that someone asked to pause, or that a
// Director answered it, so their pages ask whether one is waiting. It carries
// nothing, and above all not who asked. Always published RequiresDM, to
// browsers only. Not a change-feed type.
const MsgTablePause MessageType = "table.pause"

// Homebrew ask messages: a rule stopped at an "Ask the Director" step or at
// a player's roll, or an ask was answered or taken back, or the roll was made
// or set aside. Payload is {"id": run id, "state": …} only (homebrew.ask:
// "waiting" for an answer, "roll" for a player's roll; homebrew.answered:
// "yes", "no", "other", "taken_back", "rolled", "missed" or
// "set_aside"), so a screen that hears one reads the asks again through its
// own route. Each goes to the Directors and the person who asked or rolls.
// Not change-feed types: the waiting asks are read through their own route.
const (
	MsgHomebrewAsk      MessageType = "homebrew.ask"
	MsgHomebrewAnswered MessageType = "homebrew.answered"
)

// MsgTrackersChanged tells the GM client that some tracker of the campaign
// changed. The payload is {"campaignId"} and never any tracker data: the module
// reads the board again with its own visibility. Always published RequiresDM,
// and not a change-feed type: a reconnecting module reads the board on connect.
const MsgTrackersChanged MessageType = "trackers.changed"

// MsgTrackersStale tells a browser page to read its trackers again. It carries
// nothing and goes only to those who can see the tracker that changed.
const MsgTrackersStale MessageType = "trackers.stale"

// MsgWorkedOutChanged tells the GM client that what players have worked out may
// read differently. The payload is {"campaignId"} and never a mystery's words:
// the module reads each player's block again. Always published RequiresDM, and
// not a change-feed type: an open panel reads the block when it connects.
const MsgWorkedOutChanged MessageType = "worked_out.changed"

// MsgFightChanged tells a DM's other screens to read the running fight again.
// It carries nothing and goes to DMs only.
const MsgFightChanged MessageType = "fight.changed"

// MsgFightStale tells players' open pages to read the turn order again. It
// carries nothing, so it says only that something about the fight moved.
const MsgFightStale MessageType = "fight.stale"

// Crafting turn messages. Both carry nothing, so a page reads its own view:
// MsgCraftingTurn tells one player that their hero's turn moved, and
// MsgCraftingBenches tells the Directors' screens. Not change-feed types.
const (
	MsgCraftingTurn    MessageType = "crafting.turn"
	MsgCraftingBenches MessageType = "crafting.benches"
)

// MsgEffectLooksChanged tells the GM client that the campaign's effect looks
// (Customize, "Tokens and effects") were saved. Payload {"campaignId"} only:
// the module reads the campaign again for the looks. RequiresDM, and not a
// change-feed type: a connecting module reads the looks on connect.
const MsgEffectLooksChanged MessageType = "effect_looks.changed"

// MsgTableRulesChanged tells the GM client that the campaign's table rules
// (Game & features, "Table rules") were saved in Chronicle. Payload
// {"campaignId"} only: the module reads the campaign again for the rules.
// RequiresDM, and not a change-feed type: a connecting module reads them.
const MsgTableRulesChanged MessageType = "table_rules.changed"

// MsgLevelUpReady tells one player that a level-up is ready for their hero.
// Payload {levelUpId, heroId, to, url} and nothing else; AllowedUsers is that
// one player with StrictAudience, so a Director's tab is never told someone
// else's. Not a change-feed type: its name does not end in a suffix
// classifyChange records, and a page that opens late asks
// GET /campaigns/:id/level-ups/mine instead.
const MsgLevelUpReady MessageType = "levelup.ready"

// MsgBellRang tells one person's open pages that their bell has a new row,
// whose id is the resource. It carries no words: AllowedUsers is that one
// person with StrictAudience, and the page reads the row through GET
// /notifications, which answers for the signed-in person only. Not a
// change-feed type; the bell's own minute check covers a closed socket.
const MsgBellRang MessageType = "bell.rang"

// MsgHandChanged says a player's hand went up or came down. Payload
// {userId, up, go}: go is the Director answering "Go ahead". AllowedUsers is
// that one player, without StrictAudience, so it reaches them, the Directors
// and the GM's Foundry module, which raises the same hand there. Not a
// change-feed type: a page or module that connects late reads the hands.
const MsgHandChanged MessageType = "hand.changed"

// MsgTalkChanged tells open pages that the talk with an NPC moved, so each
// asks GET /campaigns/:id/talk for what its own viewer may see. It carries
// nothing: not who the talk is with, and not what changed. RequiresDM when
// only the Directors' screens can differ; browsers only. Not a change-feed
// type.
const MsgTalkChanged MessageType = "talk.changed"

// MsgCalendarSkyChanged tells every member's open pages that the world's date
// or weather moved, or that the Director shows everyone another sky or stops, so each reads the calendar again for what its own viewer
// may see. The calendar.* messages above carry the stored row and reach the
// Director only; this one goes to players, so it carries nothing: not which
// calendar, which a player may not know of, and not what changed. Browsers
// only, and the Foundry module for a shown sky. Not a change-feed type.
const MsgCalendarSkyChanged MessageType = "calendar.sky.changed"

// Cut scene messages. None is a change-feed type: a reconnecting screen asks
// GET /campaigns/:id/cutscenes/mine for what it may still play, so a scene is
// never replayed from the feed.
const (
	// MsgCutsceneShow puts a showing on its viewers' browser screens. Payload
	// {showingId, scene}; AllowedUsers is the viewers with StrictAudience, so
	// the Director's own tabs are taken over only when they picked
	// themselves, and Sources is the browser only.
	MsgCutsceneShow MessageType = "cutscene.show"
	// MsgCutsceneStop takes a showing off those screens. Payload {showingId};
	// the same audience as the show.
	MsgCutsceneStop MessageType = "cutscene.stop"
	// MsgCutsceneFoundry hands a showing to the campaign's Foundry module,
	// which plays it for the viewers' linked Foundry users. Payload
	// {showingId, viewers, scene, rewatchUntil}; RequiresDM and Sources the
	// module only, so no browser socket ever learns who else it was for.
	MsgCutsceneFoundry MessageType = "cutscene.foundry"
	// MsgCutsceneFoundryStop relays a stop to the module. Payload {showingId}.
	MsgCutsceneFoundryStop MessageType = "cutscene.foundry_stop"
	// MsgCutsceneFoundryPreview hands a Director's unsaved scene to the
	// module, which plays it on that Director's own GM screen and relays it
	// to no other client. Payload {previewId, director, scene}; the same
	// audience as MsgCutsceneFoundry. Nothing is stored.
	MsgCutsceneFoundryPreview MessageType = "cutscene.foundry_preview"
	// MsgCutsceneMomentAnswer tells the Director's browser screens that a
	// viewer answered a moment, so the scene's panel redraws. Payload
	// {showingId, sceneId, moment}, never the words; RequiresDM and Sources
	// the browser only.
	MsgCutsceneMomentAnswer MessageType = "cutscene.moment_answer"
	// MsgCutsceneMomentAnswering tells a showing's other viewers who is
	// adding to the story at a moment, so their screens say so. Payload
	// {showingId, moment, userId, name}, never the words; AllowedUsers is
	// the other viewers with StrictAudience, browser only.
	MsgCutsceneMomentAnswering MessageType = "cutscene.moment_answering"
	// MsgCutsceneMomentGo lets a held moment go on the viewers' screens.
	// Payload {showingId, moment, lines: [{line, from}]}, the lines that
	// joined the story there; the same audience as MsgCutsceneShow.
	MsgCutsceneMomentGo MessageType = "cutscene.moment_go"
	// MsgCutsceneFoundryAnswering and MsgCutsceneFoundryGo relay those two
	// to the module, which tells or plays them for the viewers' linked
	// Foundry users. Payloads as above plus viewers; the same audience as
	// MsgCutsceneFoundry.
	MsgCutsceneFoundryAnswering MessageType = "cutscene.foundry_answering"
	MsgCutsceneFoundryGo        MessageType = "cutscene.foundry_go"
)

// Sync control messages.
const (
	MsgSyncStatus   MessageType = "sync.status"
	MsgSyncError    MessageType = "sync.error"
	MsgSyncConflict MessageType = "sync.conflict"
)

// Message is the JSON envelope of every event the server pushes.
type Message struct {
	Type       MessageType     `json:"type"`
	CampaignID string          `json:"campaignId"`
	ResourceID string          `json:"resourceId,omitempty"` // ID of the affected resource.
	SenderID   string          `json:"senderId,omitempty"`   // Connection ID of sender (for echo suppression).
	Payload    json.RawMessage `json:"payload,omitempty"`    // Type-specific data.

	// Seq is the change-feed sequence number, stamped by the recording bus for
	// allowlisted types. A client that tracks the highest seq it has seen can
	// resume from GET /sync/changes?since=<seq> after a dropped connection.
	Seq int64 `json:"seq,omitempty"`

	// RequiresDM marks a message that must only be delivered to clients
	// with DM-equivalent visibility (campaign Owner or IsDmGranted=true).
	// Set by emitters whose source row carries dm_only / hidden state (a
	// dm_only marker or drawing, a hidden token, any fog event). The hub's
	// broadcast loop drops the message for non-DM connections at delivery
	// time — see hub.go. JSON-omitted so unaffected payloads are unchanged.
	RequiresDM bool `json:"requiresDm,omitempty"`

	// AllowedUsers and DeniedUsers narrow a message's audience beyond the
	// binary RequiresDM gate: the per-user visibility_rules a map marker
	// or drawing can carry (ADR-055 rule 3 applied to this channel). A
	// "specific" visibility marker isn't dm_only — RequiresDM is false for
	// it — but it must still only reach the users its rules admit.
	//
	// Populated by the emitter that holds the source row (mapEventPublisherAdapter,
	// which parses maps.Marker/Drawing's VisibilityRules), consumed only by
	// the hub's broadcast loop, which drops the message per-recipient the
	// same way it does for RequiresDM. `json:"-"`: this is server-side
	// audience metadata, never client-facing — echoing back which user IDs
	// are denied would itself be evidence that hidden content exists. A
	// recipient outside the audience gets nothing: no message, no stub.
	AllowedUsers []string `json:"-"`
	DeniedUsers  []string `json:"-"`

	// StrictAudience makes AllowedUsers/DeniedUsers bind DM-equivalent
	// clients too, instead of letting them bypass. For content that is
	// private to named people — a player's private journal note — where "the
	// GM sees everything" does not hold. Set only with a non-empty
	// AllowedUsers: an empty allowlist still means everyone.
	StrictAudience bool `json:"-"`

	// AdmitScribes lets co-DMs (RoleScribe and up) past AllowedUsers the
	// way DM-equivalent clients already pass, for content written for
	// "the DM and co-DMs". Ignored under StrictAudience.
	AdmitScribes bool `json:"-"`

	// Public says the publisher checked that every member may receive this
	// message, still narrowed by AllowedUsers/DeniedUsers. A message that is
	// neither Public nor addressed to named users is treated as RequiresDM:
	// a publisher that forgets to choose an audience reaches the GM side
	// only, never players' sockets.
	Public bool `json:"-"`

	// Sources narrows delivery to sockets of these kinds (BrowserSource,
	// foundry_vtt.ModuleSource, ...): a cut scene is for a person's open
	// page, and its Foundry relay is for the module alone. Empty means every
	// kind. It narrows only; the audience gates above still apply.
	// `json:"-"`: server-side routing, never sent.
	Sources []string `json:"-"`

	// OnlyPlayers, when non-nil, admits only these users among clients below
	// Scribe; Scribes and DM-equivalent clients pass. News of a map goes only
	// to the Players it was given to (a map is hidden from the rest). An
	// empty, non-nil list admits no Player at all. `json:"-"` like the other
	// audience fields.
	OnlyPlayers []string `json:"-"`
}

// sourceAllowed reports whether a socket of this kind may receive m.
func (m *Message) sourceAllowed(source string) bool {
	if len(m.Sources) == 0 {
		return true
	}
	for _, s := range m.Sources {
		if s == source {
			return true
		}
	}
	return false
}

// dmOnlyByDefault reports whether m names no audience, so the hub treats it
// as RequiresDM.
func (m *Message) dmOnlyByDefault() bool {
	return !m.Public && len(m.AllowedUsers) == 0
}

// Encode serializes a Message to JSON bytes.
func (m *Message) Encode() ([]byte, error) {
	return json.Marshal(m)
}

// NewMessage creates a Message with the given type, campaign, and payload.
// The payload is marshaled to JSON. If marshaling fails, payload is set to null.
func NewMessage(msgType MessageType, campaignID, resourceID string, payload any) *Message {
	var raw json.RawMessage
	if payload != nil {
		data, err := json.Marshal(payload)
		if err == nil {
			raw = data
		}
	}
	return &Message{
		Type:       msgType,
		CampaignID: campaignID,
		ResourceID: resourceID,
		Payload:    raw,
	}
}
