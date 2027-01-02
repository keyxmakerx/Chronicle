// stash_view.go holds the small presentation helpers the stash templates use:
// plain-English history lines, relative times and URLs. They live in Go, not
// in the templates, so they can be tested and so no template needs a script.
package armory

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"

	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// thingText names what moved: "2 × Healing Potion" or "12 money".
func thingText(l MoveLine) string {
	if l.Kind == MoveKindMoney {
		return l.Amount.String() + " money"
	}
	return fmt.Sprintf("%d × %s", l.Quantity, l.ItemName)
}

// MoveSummary renders one history row as a sentence a player can read.
func MoveSummary(l MoveLine) string {
	if l.Summary != "" {
		return l.Summary
	}
	// A row from a character to itself is not a move: it records an edit of
	// the sheet, or materials used and an item made by crafting, and its stored
	// reason already reads as a sentence. A give stores no reason.
	if (l.IsMoneyEdit() || l.IsGive()) && l.Reason != "" {
		return l.Reason
	}
	if l.IsGive() {
		return giveSummary(l, true, false, "", l.RequesterName)
	}
	route := fmt.Sprintf("%s from %s to %s", thingText(l), l.FromName, l.ToName)
	switch l.Status {
	case MovePending:
		return fmt.Sprintf("%s asked to move %s. Waiting for the GM.", l.RequesterName, route)
	case MoveDeclined:
		return fmt.Sprintf("The GM turned down %s's request to move %s.", l.RequesterName, route)
	case MoveFailed:
		return fmt.Sprintf("%s's move of %s didn't go through. %s", l.RequesterName, route, l.Reason)
	default:
		switch {
		case l.Reason != "":
			return fmt.Sprintf("%s moved %s. %s", l.RequesterName, route, l.Reason)
		case l.DecidedBy != "" && l.DecidedBy != l.RequestedBy:
			return fmt.Sprintf("The GM approved %s's request to move %s.", l.RequesterName, route)
		}
		return fmt.Sprintf("%s moved %s.", l.RequesterName, route)
	}
}

// inGMTerm puts the campaign's own word for its game master into a history
// line. The lines are built, and some are stored, with "GM"; only the places
// those sentences name the role are touched, so an item called "GM" keeps its
// name.
func inGMTerm(line, gm string) string {
	if gm == layouts.DefaultGMTerm {
		return line
	}
	for _, lead := range []string{"The ", "Your ", "A "} {
		if rest, ok := strings.CutPrefix(line, lead+layouts.DefaultGMTerm+" "); ok {
			return lead + gm + " " + rest
		}
	}
	const wait = "Waiting for the "
	if rest, ok := strings.CutSuffix(line, wait+layouts.DefaultGMTerm+"."); ok {
		return rest + wait + gm + "."
	}
	return line
}

// agoText renders a past time as "5 minutes ago". now is a parameter so the
// output is testable.
func agoText(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute") + " ago"
	case d < 48*time.Hour:
		return plural(int(d/time.Hour), "hour") + " ago"
	case d < 60*24*time.Hour:
		return plural(int(d/(24*time.Hour)), "day") + " ago"
	}
	return t.Format("2 Jan 2006")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

func moveAgo(t time.Time) string { return agoText(t, time.Now()) }

func stashesURL(campaignID string) string {
	return "/campaigns/" + campaignID + "/armory/stashes"
}

func stashURL(campaignID string, stashID int) string {
	return stashesURL(campaignID) + "/" + strconv.Itoa(stashID)
}

func movesURL(campaignID string) string { return "/campaigns/" + campaignID + "/armory/moves" }

func purchaseRequestsURL(campaignID string) string {
	return "/campaigns/" + campaignID + "/armory/purchase-requests"
}

// purchaseRequestText is the tail of a waiting purchase row after the
// requester's name: "wants to buy 2 items at The Gilded Cup for 35 gp". The
// price is omitted when the basket can no longer be priced from the listings.
func purchaseRequestText(p PurchaseRequestLine) string {
	text := fmt.Sprintf("wants to buy %s at %s", plural(p.ItemCount(), "item"), p.ShopName)
	if price := purchasePrice(p); price != "" {
		text += " for " + price
		if p.PriceRose {
			text += ", but the price has gone up since they asked"
		}
	}
	return text
}

// MoveRequestText is a waiting move as one line for a list that already names
// the requester: "move 2 × Healing potion from Bren to Party stash".
func MoveRequestText(l MoveLine) string {
	return fmt.Sprintf("move %s from %s to %s", thingText(l), l.FromName, l.ToName)
}

// PurchaseRequestSentence is a waiting purchase as one line that already names
// the requester: "buy 3 items at The Gilded Cup (12 gp)".
func PurchaseRequestSentence(p PurchaseRequestLine) string {
	text := fmt.Sprintf("buy %s at %s", plural(p.ItemCount(), "item"), p.ShopName)
	if price := purchasePrice(p); price != "" {
		text += " (" + price + ")"
	}
	return text
}

// purchasePrice is a waiting purchase's figure in the buyer's own terms:
// "Wealth 2" for a buyer who keeps Wealth, "35 gp" for coins, "" when the
// basket can no longer be priced.
func purchasePrice(p PurchaseRequestLine) string {
	if p.Wealth != nil {
		return "Wealth " + p.Wealth.String()
	}
	if p.Total != nil {
		return p.Total.String() + " " + p.Currency
	}
	return ""
}

func downtimeURL(campaignID string) string { return "/campaigns/" + campaignID + "/armory/downtime" }

func panelURL(campaignID, characterID string) string {
	return "/campaigns/" + campaignID + "/armory/characters/" + url.PathEscape(characterID) + "/panel"
}

// signpost is one quiet link in the hero panel's header.
type signpost struct{ Label, URL string }

// signposts lists the pages the Items tab points to. Every viewer of the panel
// has at least the Player role, which opens the stashes page and the Armory, so
// those always show; Crafting shows only when the crafting gate says it is on
// for this viewer (CanCraft), so a campaign without it never gets a dead link.
func signposts(campaignID string, canCraft bool) []signpost {
	base := "/campaigns/" + campaignID
	out := []signpost{{"Party stashes", base + "/armory/stashes"}, {"Armory", base + "/armory"}}
	if canCraft {
		out = append(out, signpost{"Crafting", base + "/crafting"})
	}
	return out
}

// benchPanelURL is the panel route for a page that carries the bench, so the
// panel's own reloads keep it.
func benchPanelURL(campaignID, characterID string) string {
	return panelURL(campaignID, characterID) + "?bench=1"
}

func characterHistoryURL(campaignID, characterID string) string {
	return "/campaigns/" + campaignID + "/armory/characters/" + url.PathEscape(characterID) + "/history"
}

// moveDialogURL is the GET that loads the move dialog for one holding.
func moveDialogURL(campaignID, kind string, from Endpoint, itemID string) string {
	q := url.Values{}
	q.Set("kind", kind)
	q.Set("from_kind", from.Kind)
	q.Set("from_id", from.ID)
	if itemID != "" {
		q.Set("item_id", itemID)
	}
	return "/campaigns/" + campaignID + "/armory/move?" + q.Encode()
}

// moveOpenOnClick opens (or shuts) the Move box under the line it belongs to,
// loading it from url the first time.
func moveOpenOnClick(url string) templ.ComponentScript {
	return inlineOnClick("armory_moveOpen",
		`(function(btn){if(window.Chronicle&&Chronicle.GiveBox)Chronicle.GiveBox.open(btn,`+jsStr(url)+`);})(this)`)
}

// moveEnter sends the Move box on Enter from its number or amount field.
func moveEnter() templ.ComponentScript {
	return inlineOnClick("armory_moveEnter",
		`(function(el,e){if(e.key==='Enter'&&window.Chronicle&&Chronicle.GiveBox){e.preventDefault();Chronicle.GiveBox.move(el);}})(this,event)`)
}

// moveGoLabel is the Move box's main button: a player outside downtime asks
// the GM instead of moving.
func moveGoLabel(immediate bool, gm string) string {
	if immediate {
		return "Move"
	}
	return "Ask the " + gm
}

// moveBusyLabel is what that button says while the answer is awaited.
func moveBusyLabel(immediate bool) string {
	if immediate {
		return "Moving…"
	}
	return "Asking…"
}

// giveDialogURL is the GET that loads the "Give to" dialog, opened for a
// character (pick an item or map) or for an item (pick a character).
func giveDialogURL(campaignID, param, id string) string {
	return "/campaigns/" + campaignID + "/armory/give?" + url.Values{param: {id}}.Encode()
}

func giveURL(campaignID string) string { return "/campaigns/" + campaignID + "/armory/give" }

func destValue(e Endpoint) string { return e.Kind + ":" + e.ID }

func moveStatusLabel(status string) string {
	switch status {
	case MovePending:
		return "Waiting"
	case MoveDeclined:
		return "Turned down"
	case MoveFailed:
		return "Failed"
	}
	return "Done"
}

func moveStatusClass(status string) string {
	switch status {
	case MovePending:
		return "badge-amber"
	case MoveDeclined:
		return "badge-gray"
	case MoveFailed:
		return "badge-red"
	}
	return "badge-green"
}

// giveBoxCall is the inline handler of a Give or Share box control: it hands
// the element to Chronicle.GiveBox's method of that name. The method name is
// one of a fixed set chosen here, never user text.
func giveBoxCall(method string) templ.ComponentScript {
	return inlineOnClick("armory_giveBox_"+method,
		`(function(el){if(window.Chronicle&&Chronicle.GiveBox)Chronicle.GiveBox.`+method+`(el);})(this)`)
}

// giveOpenOnClick opens (or shuts) the character panel's Give box, loading it
// from url the first time.
func giveOpenOnClick(url string) templ.ComponentScript {
	return inlineOnClick("armory_giveOpen",
		`(function(btn){if(window.Chronicle&&Chronicle.GiveBox)Chronicle.GiveBox.open(btn,`+jsStr(url)+`);})(this)`)
}

// itemPickHint is the line under the list once an item (or, on a card, a
// character) is picked. A hidden item becomes visible to the character's
// player, so that is what it says; otherwise it says who hears about it.
// With nobody playing the character there is nobody to tell.
func itemPickHint(restricted bool, character, player string) string {
	switch {
	case player == "":
		return "It shows on " + character + " in Foundry too."
	case restricted:
		return player + ", " + character + "’s player, will be able to see this item’s page. Nobody else will."
	default:
		return player + " gets a notification. It shows on " + character + " in Foundry too."
	}
}

// itemPickIcon is the Font Awesome icon in front of itemPickHint.
func itemPickIcon(restricted bool, player string) string {
	if restricted && player != "" {
		return "fa-eye"
	}
	return "fa-bell"
}

// mapPickHint says what a character gets for the picked map.
func mapPickHint(character, mapName string) string {
	return fmt.Sprintf("%s gets “%s”. Opening it shows the map. Only players holding it can see its page.", character, handoutName(mapName))
}

// shareURL is the Share box's address (GET) and where it saves (POST).
func shareURL(campaignID, characterID, itemID string) string {
	return "/campaigns/" + campaignID + "/armory/characters/" + url.PathEscape(characterID) + "/items/" + url.PathEscape(itemID) + "/share"
}

// shareOpenOnClick opens (or shuts) a panel line's Share box.
func shareOpenOnClick(url string) templ.ComponentScript {
	return inlineOnClick("armory_shareOpen",
		`(function(btn){if(window.Chronicle&&Chronicle.GiveBox)Chronicle.GiveBox.open(btn,`+jsStr(url)+`);})(this)`)
}

// openMapOnClick unfolds a held map over the sheet through the map focus
// view; if its script has not loaded yet the map's own page opens instead.
func openMapOnClick() templ.ComponentScript {
	return inlineOnClick("armory_openMap",
		`(function(btn){if(window.ChronicleMapFocus){window.ChronicleMapFocus.open(btn);}else if(btn.dataset.pageUrl){window.location.href=btn.dataset.pageUrl;}})(this)`)
}

// shareHint says what sharing lets the others do. A map shows only to the
// players of a character the GM gave it to, so sharing its handout opens the
// page but not the map.
func shareHint(v *ShareBoxView) string {
	if v.IsMap {
		return "They can open its page, but the map opens only for whoever carries it. It stays on " + v.Character.Name + "."
	}
	return "They can open its page. It stays on " + v.Character.Name + "."
}

// placeURLBase is where the hero page posts an item's new container; the
// item id and "/place" follow.
func placeURLBase(campaignID, characterID string) string {
	return "/campaigns/" + campaignID + "/armory/characters/" + url.PathEscape(characterID) + "/items/"
}

// placeIcon is a container's icon.
func placeIcon(p Place) string {
	switch p {
	case PlaceHand:
		return "fa-hand"
	case PlaceWorn:
		return "fa-shirt"
	case PlaceBelt:
		return "fa-wallet"
	}
	return "fa-suitcase"
}

// itemCount reads "1 item" or "N items".
func itemCount(n int) string {
	if n == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}

// boolStr is an aria value.
func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func logURL(campaignID, characterID string) string {
	return "/campaigns/" + campaignID + "/armory/characters/" + url.PathEscape(characterID) + "/log"
}

func logDeleteURL(campaignID, characterID, id string) string {
	return logURL(campaignID, characterID) + "/" + url.PathEscape(id) + "/delete"
}

// logEntryClass marks a written line.
func logEntryClass(e LogEntry) string {
	if e.Note {
		return "hl-ev hl-note"
	}
	return "hl-ev"
}

// logReaders says who reads a written line that not everyone does, in the
// campaign's word for its game master.
func logReaders(e LogEntry, seesDM bool, gm string) string {
	switch {
	case e.DirectorOnly:
		return gm + " only"
	case e.Audience == "me":
		return "only you"
	case e.Audience == "gm" && e.Mine && !seesDM:
		return "you and " + gm
	case e.Audience != "":
		return gm + " only"
	}
	return ""
}

// logPlaceholder is the box's words: "tonight" only while a night is on.
func logPlaceholder(w HeroWrite) string {
	if w.Night != nil && w.Night.On {
		return "Write a line about " + w.First + " tonight…"
	}
	return "Write a line about " + w.First + "…"
}

// logHelp says where the line goes, under the box.
func logHelp(w HeroWrite) string {
	if w.Night == nil {
		return "It stays in this log."
	}
	where := "It goes in the logbook too, under tonight."
	if !w.Night.On {
		name := w.Night.Name
		if d, err := time.Parse("2006-01-02", w.Night.Date); err == nil {
			name += ", " + d.Format("Mon 2 Jan")
		}
		where = "It goes in the logbook too, under " + name + "."
	}
	return where + " Lines there that name " + w.Named + " show here."
}

// mapShareURL is the map page's share list for one map.
func mapShareURL(campaignID, mapID string) string {
	return "/campaigns/" + campaignID + "/armory/maps/" + url.PathEscape(mapID) + "/share"
}

// mapShareVals is what one tick posts: the character and whether it should
// now hold the map.
func mapShareVals(characterID string, on bool) string {
	b, _ := json.Marshal(map[string]string{"character_id": characterID, "on": boolDigitStr(on)})
	return string(b)
}

func boolDigitStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// mapShareLabel names a tick for a screen reader: the character, their
// player, and what pressing it does.
func mapShareLabel(r MapShareRow) string {
	who := r.Name
	if r.Player != "" {
		who += " (" + r.Player + ")"
	}
	if r.Holds {
		return who + " has this map. Untick to take it back."
	}
	return "Give this map to " + who
}

// unclaimedLine explains the characters the share list leaves out.
func unclaimedLine(n int) string {
	if n == 1 {
		return "1 character has no player, so it isn't listed: a map given to it would show to nobody."
	}
	return fmt.Sprintf("%d characters have no player, so they aren't listed: a map given to them would show to nobody.", n)
}

// mapShareDone shuts the share list.
func mapShareDone() templ.ComponentScript {
	return inlineOnClick("armory_mapShareDone", `(function(b){var d=b.closest('details');if(d){d.open=false;var s=d.querySelector('summary');if(s)s.focus();}})(this)`)
}
