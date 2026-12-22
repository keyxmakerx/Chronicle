package records

import (
	"context"
	"encoding/json"
	"github.com/keyxmakerx/chronicle/internal/widgets/relations"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
)

// fakeShopLooks keeps one saved room and storefront per shop; refuse makes
// every check fail with its words, as the armory's normalizers would.
type fakeShopLooks struct {
	rooms, fronts map[string]json.RawMessage
	refuse        string
}

func (f *fakeShopLooks) Room(_ context.Context, _, id string, _ Actor) (json.RawMessage, error) {
	return f.rooms[id], nil
}
func (f *fakeShopLooks) SaveRoom(_ context.Context, _, id string, _ Actor, layout json.RawMessage, check bool) error {
	if f.refuse != "" {
		return badRequestf("%s", f.refuse)
	}
	if !check {
		f.rooms[id] = layout
	}
	return nil
}
func (f *fakeShopLooks) CounterStarter(roomType string) json.RawMessage {
	if c, ok := map[string]string{"forge": smithyCounter, "library": arcaneCounter, "market": marketCounter}[roomType]; ok {
		return json.RawMessage(c)
	}
	return json.RawMessage(plainCounter)
}
func (f *fakeShopLooks) CounterStarterNamed(name string) json.RawMessage {
	if name == "The Taproom" {
		return json.RawMessage(taproomCounter)
	}
	return nil
}
func (f *fakeShopLooks) Front(_ context.Context, _, id string, _ Actor) (json.RawMessage, bool, error) {
	if fr, ok := f.fronts[id]; ok {
		return fr, true, nil
	}
	return json.RawMessage(`{"style":"timber","colour":"#d7b98f","awning":"stripe","sign":"hang","icon":"bread","wares":["bread","scroll"],"lamp":true,"closed":"shutters"}`), false, nil
}
func (f *fakeShopLooks) SaveFront(_ context.Context, _, id string, _ Actor, front json.RawMessage, check bool) error {
	if f.refuse != "" {
		return badRequestf("%s", f.refuse)
	}
	if !check {
		f.fronts[id] = front
	}
	return nil
}

const arrangedRoom = `{"version":1,"roomType":"forge","setting":"room","size":"m","furniture":"normal","decorations":"some","palette":"ember","look":"lit","mood":"cozy","effects":{"shadows":80},"seeds":{"room":3,"goods":1,"deco":1},"pieces":[{"id":1,"kind":"anvil","pinned":true}],"decor":[],"items":{},"portrait":null,"lines":["Mind the sparks."],"manner":"gruff","moments":{"bye":["Off with you."]}}`

func shopPages() fakeEntities {
	pages := fakeEntities{}
	for id, name := range map[string]string{"anchor": "The Rusty Anchor", "forge": "Ember Forge"} {
		e := page(id, name, "Shop", false)
		e.TypeSlug = "shop"
		pages[e.Slug] = &e
	}
	inn := page("inn", "The Inn", "Place", false)
	pages[inn.Slug] = &inn
	return pages
}

func shopKinds() (ShopRoomKind, StorefrontKind, *fakeShopLooks) {
	f := &fakeShopLooks{rooms: map[string]json.RawMessage{"forge": json.RawMessage(arrangedRoom)}, fronts: map[string]json.RawMessage{}}
	pages, owners := shopPages(), fakeOwners{"owner": true}
	return NewShopRoomKind(f, pages, owners), NewStorefrontKind(f, pages, owners), f
}

func TestShopRoomKind(t *testing.T) {
	coDM := Actor{UserID: "codm", Role: 3}
	tests := []struct {
		name    string
		r       Record
		a       Actor
		summary string
		warn    bool
		err     string
	}{
		{"a room nobody arranged is set up", craftRec("shop-room", ActionCreate, "", map[string]any{"shop": "The Rusty Anchor", "type": "smithy", "mood": "haunted", "manner": "gruff",
			"says": map[string]any{"hello": []any{"Wipe your boots."}, "poor": "Coin first."}}), owner,
			"sets up The Rusty Anchor's room: type forge; mood haunted; manner gruff; the keeper says: hello 1 line, poor 1 line", true, ""},
		{"the keeper's lines only leave the furniture alone", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "says": map[string]any{"bye": "none", "hello": []any{"Hot iron!", "Mind your hands."}}, "chatter": "none"}), owner,
			"Ember Forge's room: the keeper says: bye back to the manner, hello 2 lines; 0 lines of chatter", false, ""},
		{"a new mood", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "mood": "dwarven", "look": "pop-up book"}), owner,
			"Ember Forge's room: look paper; mood dwarven", true, ""},
		{"what it already is changes nothing", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "type": "forge"}), owner,
			"changes nothing in Ember Forge's room", false, ""},
		{"an unknown type", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "type": "tavern"}), owner, "", false, `type: "tavern" is not one of apothecary, forge, general, jeweler, library, market`},
		{"an unknown moment", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "says": map[string]any{"haggle": "No."}}), owner, "", false, `"haggle" is not a moment`},
		{"the lit room is retired", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "look": "Lit room"}), owner, "", false, "lit room is retired"},
		{"not a shop page", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "The Inn", "mood": "cozy"}), owner, "", false, "is not a shop page"},
		{"no such page", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Nowhere", "mood": "cozy"}), owner, "", false, "no page called"},
		{"removing is refused", craftRec("shop-room", ActionDelete, "", map[string]any{"shop": "Ember Forge"}), owner, "", false, "can't be removed by a block"},
		{"a co-DM can't", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "mood": "cozy"}), coDM, "", false, "only the campaign's owner"},
		{"a player can't", craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "mood": "cozy"}), player, "", false, "only the campaign's owner"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k, _, _ := shopKinds()
			p := k.Plan(context.Background(), camp, tt.a, tt.r)
			if tt.err != "" {
				if !strings.Contains(p.Error, tt.err) {
					t.Fatalf("error = %q, want %q", p.Error, tt.err)
				}
				return
			}
			if p.Error != "" || p.Summary != tt.summary || (len(p.Warnings) > 0) != tt.warn {
				t.Fatalf("plan = %+v, want %q", p, tt.summary)
			}
		})
	}

	// Applying keeps everything the block doesn't name and marks what the
	// widget lays out again.
	k, _, f := shopKinds()
	ctx := context.Background()
	if err := k.Apply(ctx, camp, owner, craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "mood": "fey", "says": map[string]any{"hello": "Welcome."}})); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.Unmarshal(f.rooms["forge"], &got)
	if got["furnish"] != "mood" || got["effects"] != nil || got["palette"] != "ember" || len(got["pieces"].([]any)) != 1 || got["lines"].([]any)[0] != "Mind the sparks." {
		t.Fatalf("saved %v", got)
	}
	if m := got["moments"].(map[string]any); m["bye"] == nil || m["hello"].([]any)[0] != "Welcome." {
		t.Fatalf("moments %v", m)
	}
	if err := k.Apply(ctx, camp, owner, craftRec("shop-room", ActionCreate, "", map[string]any{"shop": "The Rusty Anchor", "palette": "moss"})); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(f.rooms["anchor"], &got)
	if got["furnish"] != "room" || got["roomType"] != "general" || got["palette"] != "moss" {
		t.Fatalf("a first room %v", got)
	}

	// The normalizer's refusal names the room.
	f.refuse = "too many lines for a moment"
	if p := k.Plan(ctx, camp, owner, craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "says": map[string]any{"hello": "Hi."}})); p.Error != "the room: too many lines for a moment" {
		t.Fatalf("refusal %q", p.Error)
	}
}

func TestStorefrontKind(t *testing.T) {
	tests := []struct {
		name    string
		fields  map[string]any
		summary string
		err     string
	}{
		{"a front nobody dressed", map[string]any{"style": "stone", "colour": "#6B4F3A", "sign_picture": "hammer", "wares": []any{"hammer", "shield"}, "closed": "board", "closed_note": "Back at dusk", "lamp": false},
			"dresses The Rusty Anchor's storefront: style stone; sign picture hammer; closed board; colour #6b4f3a; closed note Back at dusk; wares hammer and shield; lamp false (the rest stays the street's default)", ""},
		{"color is read too, and none clears a trim", map[string]any{"color": "#000000", "trim": "none", "sign_picture": "none"},
			"dresses The Rusty Anchor's storefront: sign picture none; colour #000000; trim none (the rest stays the street's default)", ""},
		{"a colour by name is refused", map[string]any{"colour": "teal"}, "", "colour: write a colour as #rrggbb"},
		{"the walls need a colour", map[string]any{"colour": "none"}, "", "colour: write a colour as #rrggbb"},
		{"too many wares", map[string]any{"wares": []any{"gem", "gem", "gem", "gem"}}, "", "at most 3"},
		{"an unknown ware", map[string]any{"wares": []any{"cheese"}}, "", `wares: "cheese" is not one of`},
		{"an unknown style", map[string]any{"style": "glass"}, "", `style: "glass" is not one of painted, plaster, stone, timber`},
		{"a shape starts from its usual parts", map[string]any{"shape": "canal", "on_the_roof": "bell", "sign": "trade sign"},
			"dresses The Rusty Anchor's storefront: sign trade; shape canal; on the roof bell (the rest stays the street's default)", ""},
		{"a part needs a shape", map[string]any{"roof": "gable"}, "", "a classic front has no parts"},
		{"an unknown part", map[string]any{"shape": "corner", "walls": "glass"}, "", `walls: "glass" is not one of`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, k, _ := shopKinds()
			tt.fields["shop"] = "The Rusty Anchor"
			p := k.Plan(context.Background(), camp, owner, craftRec("storefront", ActionUpdate, "", tt.fields))
			if tt.err != "" {
				if !strings.Contains(p.Error, tt.err) {
					t.Fatalf("error = %q, want %q", p.Error, tt.err)
				}
				return
			}
			if p.Error != "" || p.Summary != tt.summary {
				t.Fatalf("plan = %+v\nwant %q", p, tt.summary)
			}
		})
	}

	_, k, f := shopKinds()
	if err := k.Apply(context.Background(), camp, owner, craftRec("storefront", ActionUpdate, "", map[string]any{"shop": "The Rusty Anchor", "sign_words": "Rope & Rum"})); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.Unmarshal(f.fronts["anchor"], &got)
	if got["words"] != "Rope & Rum" || got["style"] != "timber" || got["lamp"] != true {
		t.Fatalf("saved %v", got)
	}

	// A building made square by square is kept by a small edit and taken
	// down by one that would otherwise be hidden behind it.
	for _, tt := range []struct {
		key, val string
		kept     bool
	}{{"sign_words", "Knots", true}, {"facade", "quiet-foundry", false}, {"shape", "canal", false}} {
		got["building"] = map[string]any{"street": []any{"g_bread"}, "upper": []any{}, "roof": "r_slate", "top": []any{""}}
		f.fronts["anchor"], _ = json.Marshal(got)
		if err := k.Apply(context.Background(), camp, owner, craftRec("storefront", ActionUpdate, "", map[string]any{"shop": "The Rusty Anchor", tt.key: tt.val})); err != nil {
			t.Fatal(tt.key, err)
		}
		var after map[string]any
		_ = json.Unmarshal(f.fronts["anchor"], &after)
		if (after["building"] != nil) != tt.kept {
			t.Fatalf("%s: building %v", tt.key, after["building"])
		}
	}
}

// paintedFront is a front with a building put together square by square and a
// dealer beside another shop.
const paintedFront = `{"style":"stone","colour":"#333333","awning":"none","sign":"hang","wares":[],"lamp":true,"closed":"dark",
	"building":{"street":["g_bread","g_doorplain"],"upper":[["u_timber","w_brick"]],"roof":"","top":["x_chimney",""],"paint":"#112233","own":{"u0-1":{"wall":"#445566"}},"noSign":true},
	"dealer":{"figure":"coat","by":"anchor","when":"night"}}`

func TestStorefrontPaintedBuilding(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name, shop string
		fields     map[string]any
		summary    string
		err        string
	}{
		{"a first building", "The Rusty Anchor", map[string]any{"building": map[string]any{"street": []any{"bread window", "plank-door"}, "floors": []any{[]any{"low-timber", "wide-window"}}, "top": []any{"chimney", "nothing"}, "wall": "#AABBCC"}},
			"dresses The Rusty Anchor's storefront: building [bread-window, plank-door] with 1 floor above, slate roof with chimney, wall #aabbcc (the rest stays the street's default)", ""},
		{"one part of a building", "Ember Forge", map[string]any{"building": map[string]any{"roof": "battlements", "name_board": true, "squares": map[string]any{"u0-1": "none"}}},
			"Ember Forge's storefront: building [bread-window, plank-door] with 1 floor above, battlements roof with chimney, paint #112233", ""},
		{"a new width starts its floors again", "Ember Forge", map[string]any{"building": map[string]any{"street": []any{"double-doors"}}},
			"Ember Forge's storefront: building [double-doors] with no floor above, flat roof, paint #112233, no name board", ""},
		{"taking it down", "Ember Forge", map[string]any{"building": "none", "dealer": "none"},
			"Ember Forge's storefront: building none; a building again, not a dealer", ""},
		{"a small change keeps the building", "Ember Forge", map[string]any{"style": "stone", "awning": "plain"},
			"Ember Forge's storefront: awning plain", ""},
		{"a new style takes it down", "Ember Forge", map[string]any{"style": "timber"},
			"Ember Forge's storefront: style timber; in place of the building put together on the Shops street", ""},
		{"a dealer beside a shop", "The Rusty Anchor", map[string]any{"dealer": map[string]any{"figure": "goblin", "by": "Ember Forge", "when": "some"}},
			"dresses The Rusty Anchor's storefront: a dealer (goblin) beside Ember Forge, here one day in three (the rest stays the street's default)", ""},
		{"an unknown square", "Ember Forge", map[string]any{"building": map[string]any{"street": []any{"cheese"}}}, "", `building.street: "cheese" is not one of arched-door`},
		{"an unknown key", "Ember Forge", map[string]any{"building": map[string]any{"tower": true}}, "", `"tower" is not one of its keys`},
		{"a building needs a street", "The Rusty Anchor", map[string]any{"building": map[string]any{"roof": "slate"}}, "", "give `street`"},
		{"a dealer beside no shop", "Ember Forge", map[string]any{"dealer": map[string]any{"by": "The Inn"}}, "", "no shop called"},
		{"a dealer beside themselves", "Ember Forge", map[string]any{"dealer": map[string]any{"by": "Ember Forge"}}, "", "beside themselves"},
	}
	// A look sent back beside the building changes nothing anyone sees.
	_, k, f := shopKinds()
	f.fronts["forge"] = json.RawMessage(paintedFront)
	p := k.Plan(ctx, camp, owner, craftRec("storefront", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "style": "timber",
		"building": map[string]any{"street": []any{"bread-window", "plank-door"}}}))
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "`building: none`") {
		t.Errorf("a style behind the building: %+v", p)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, k, f := shopKinds()
			f.fronts["forge"] = json.RawMessage(paintedFront)
			tt.fields["shop"] = tt.shop
			p := k.Plan(ctx, camp, owner, craftRec("storefront", ActionUpdate, "", tt.fields))
			if tt.err != "" {
				if !strings.Contains(p.Error, tt.err) {
					t.Fatalf("error = %q, want %q", p.Error, tt.err)
				}
				return
			}
			if p.Error != "" || p.Summary != tt.summary {
				t.Fatalf("plan = %+v\nwant %q", p, tt.summary)
			}
		})
	}
}

const longRoom = `{"version":1,"roomType":"forge","look":"counter","counter":{"version":1,"name":"","skeleton":{"shape":"square","opening":"none","display":"shelves","counter":"straight"},"theme":{"wall":"stone","wood":"#4a3220","cloth":"#5a3a22","accent":"#ff9a50","trim":"#9aa0a8","light":"forge","warmth":0.9,"outside":"dusk"},"props":["anvil"]},
	"bays":{"version":1,"floor":"flagstones","air":"embers","world":{"place":"mountains","weather":"snow","hour":"night","follow":false},
		"list":[{"id":1,"kind":"door"},{"id":2,"kind":"keeper","props":["herbs"],"goods":["41"],"moves":{"herbs":[4,2,1]}},{"id":5,"kind":"window","life":["moths"],"view":"sea","own":{"wood":"#112233","light":"candles"}}]},
	"rolls":{"haggle":true,"look":false,"stubborn":"hard","haggleStat":"presence","lookStat":"","great":30,"middling":10,"poor":10}}`

func TestShopRoomBaysAndRolls(t *testing.T) {
	ctx := context.Background()
	bay := func(kind string, id int, more ...any) map[string]any {
		b := map[string]any{"kind": kind}
		if id > 0 {
			b["id"] = id
		}
		for i := 0; i+1 < len(more); i += 2 {
			b[more[i].(string)] = more[i+1]
		}
		return b
	}
	tests := []struct {
		name, shop string
		fields     map[string]any
		summary    string
		warn       string
		err        string
	}{
		{"a first wall", "The Rusty Anchor", map[string]any{"bays": map[string]any{"list": []any{"door", "keeper", "shelves"}, "place": "coast"}},
			"sets up The Rusty Anchor's room: the long room: place coast, the wall is now door, keeper and shelves", "", ""},
		{"only what lies outside", "Ember Forge", map[string]any{"bays": map[string]any{"follow_calendar": true, "air": "embers"}},
			"Ember Forge's room: the long room: follow the calendar true", "", ""},
		{"a bay dressed anew", "Ember Forge", map[string]any{"bays": map[string]any{"list": []any{bay("door", 1), bay("keeper", 2, "things", []any{"herb", "ladder"}), bay("window", 5, "life", []any{"moths"}, "view", "sea", "wood", "#112233", "light", "candles")}}},
			"Ember Forge's room: the long room: 1 bay dressed anew", "", ""},
		{"the wall as plain words keeps each bay", "Ember Forge", map[string]any{"bays": map[string]any{"list": []any{"door", "keeper", "window"}}},
			"changes nothing in Ember Forge's room", "", ""},
		{"a new order", "Ember Forge", map[string]any{"bays": map[string]any{"list": []any{bay("window", 5), "door", "keeper"}}},
			"Ember Forge's room: the long room: the wall is now window, door and keeper", "", ""},
		{"a bay back to the room's look", "Ember Forge", map[string]any{"bays": map[string]any{"list": []any{"door", "keeper", bay("window", 5, "life", "none", "view", "none", "wood", "room", "light", "room")}}},
			"Ember Forge's room: the long room: 1 bay dressed anew", "", ""},
		{"an arranged bay taken down", "Ember Forge", map[string]any{"bays": map[string]any{"list": []any{"door", "shelves"}}},
			"Ember Forge's room: the long room: the wall is now door and shelves, 1 bay the owner arranged by hand taken down", "", ""},
		{"rolls", "Ember Forge", map[string]any{"rolls": map[string]any{"haggle": false, "look": true, "stubborn": "easy", "haggle_stat": "none", "great": 25}},
			"Ember Forge's room: rolls at the counter: players may not haggle, players may look, the keeper is easy to move, haggle stat the game system's own, great haggle 25%", "", ""},
		{"counter props are not drawn any more", "Ember Forge", map[string]any{"counter": map[string]any{"add": []any{"sparks"}}},
			"Ember Forge's room: counter: +sparks", "put things in `bays` instead", ""},
		{"no wall yet", "The Rusty Anchor", map[string]any{"bays": map[string]any{"air": "dust"}}, "", "", "give the whole wall as `list`"},
		{"a bay that isn't there", "Ember Forge", map[string]any{"bays": map[string]any{"list": []any{bay("door", 9), "keeper"}}}, "", "", "id 9 is not a bay of this room"},
		{"an unknown bay", "Ember Forge", map[string]any{"bays": map[string]any{"list": []any{"throne"}}}, "", "", `bay 1: "throne" is not one of`},
		{"an unknown roll", "Ember Forge", map[string]any{"rolls": map[string]any{"bribe": true}}, "", "", `"bribe" is not one of its keys`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k, _, f := shopKinds()
			f.rooms["forge"] = json.RawMessage(longRoom)
			tt.fields["shop"] = tt.shop
			p := k.Plan(ctx, camp, owner, craftRec("shop-room", ActionUpdate, "", tt.fields))
			if tt.err != "" {
				if !strings.Contains(p.Error, tt.err) {
					t.Fatalf("error = %q, want %q", p.Error, tt.err)
				}
				return
			}
			warned := strings.Join(p.Warnings, " ")
			if p.Error != "" || p.Summary != tt.summary || !strings.Contains(warned, tt.warn) || (tt.warn == "") != (warned == "") {
				t.Fatalf("plan = %+v\nwant %q", p, tt.summary)
			}
		})
	}

	// A bay that stands keeps its goods, the moves of the things still in it
	// and what the block leaves out; a new bay gets an id no bay had.
	k, _, f := shopKinds()
	f.rooms["forge"] = json.RawMessage(longRoom)
	if err := k.Apply(ctx, camp, owner, craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge",
		"bays": map[string]any{"list": []any{bay("door", 1), "stove", bay("keeper", 2, "things", []any{"herbs", "ladder"}), "window"}}})); err != nil {
		t.Fatal(err)
	}
	var got struct{ Bays roomBays }
	if err := json.Unmarshal(f.rooms["forge"], &got); err != nil {
		t.Fatal(err)
	}
	l := got.Bays.List
	if len(l) != 4 || l[1].ID != 6 || l[2].Goods[0] != "41" || l[2].Moves["herbs"][0] != 4 || got.Bays.Floor != "flagstones" ||
		l[3].ID != 5 || l[3].View != "sea" || l[3].Own["wood"] != "#112233" {
		t.Fatalf("saved bays %+v", got.Bays)
	}
}

// The stock lookup shows the room and storefront as blocks that plan back
// to "changes nothing".
func TestStockLookupShowsTheShopsLooks(t *testing.T) {
	room, front, f := shopKinds()
	f.fronts["forge"] = json.RawMessage(`{"style":"stone","colour":"#333333","awning":"none","sign":"carved","words":"Ember & Son","wares":["sword"],"lamp":false,"closed":"dark","architecture":{"layout":"corner","roof":"gable","windows":"plate","entry":"double","masonry":"brick","feature":"chimney"}}`)
	pages := []entities.Entity{}
	for _, e := range shopPages() {
		pages = append(pages, *e)
	}
	l := &Lookups{Pages: &fakePages{all: pages}, Rels: &fakeRels{}, Shops: f}
	ans := l.Answer(context.Background(), camp, owner, []Record{lookup("stock", map[string]any{"shop": "Ember Forge"}), lookup("stock", map[string]any{"shop": "The Rusty Anchor"})})
	if ans[0].Error != "" || !strings.Contains(ans[0].Text, "says:\n  bye: [\"Off with you.\"]\nchatter: [\"Mind the sparks.\"]") || !strings.Contains(ans[0].Text, "sign_words: \"Ember & Son\"") || !strings.Contains(ans[0].Text, "shape: corner\nroof: gable") {
		t.Fatalf("stock with looks:\n%s", ans[0].Text)
	}
	if !strings.Contains(ans[1].Text, "Nobody has arranged it yet") || !strings.Contains(ans[1].Text, "Not dressed yet") {
		t.Fatalf("an undressed shop:\n%s", ans[1].Text)
	}
	f.rooms["anchor"], f.fronts["anchor"] = json.RawMessage(longRoom), json.RawMessage(strings.Replace(paintedFront, `"by":"anchor"`, `"by":"forge"`, 1))
	painted := l.Answer(context.Background(), camp, owner, []Record{lookup("stock", map[string]any{"shop": "The Rusty Anchor"})})[0]
	for _, want := range []string{"building:\n  street: [bread-window, plank-door]\n  floors: [[low-timber, brick-wall]]\n  roof: flat", "name_board: false", "by: \"Ember Forge\"\n  when: night",
		"- {kind: window, id: 5, life: [moths], view: sea, light: \"candles\", wood: \"#112233\"}", "stubborn: hard\n  haggle_stat: \"presence\""} {
		if !strings.Contains(painted.Text, want) {
			t.Errorf("a painted shop's looks lack %q:\n%s", want, painted.Text)
		}
	}
	// A neighbour whose name leads to another page is left for the owner to
	// name, so the block can't move the dealer.
	twin := append([]entities.Entity{}, pages...)
	for i := range twin {
		if twin[i].ID == "forge" {
			twin[i].Slug = "ember-forge-2"
		}
	}
	lt := &Lookups{Pages: &fakePages{all: twin}, Rels: &fakeRels{}, Shops: f}
	unnamed := lt.Answer(context.Background(), camp, owner, []Record{lookup("stock", map[string]any{"shop": "The Rusty Anchor"})})[0]
	if !strings.Contains(unnamed.Text, "figure: coat\n  # by: ") {
		t.Errorf("a neighbour no name leads to:\n%s", unnamed.Text)
	}
	painted.Text += unnamed.Text
	// A player's street leaves out a dealer who is away, so the lookup doesn't tell either.
	if ans := l.Answer(context.Background(), camp, player, []Record{lookup("stock", map[string]any{"shop": "The Rusty Anchor"})})[0]; !strings.Contains(ans.Text, "building:") || strings.Contains(ans.Text, "dealer:") {
		t.Errorf("a player's answer:\n%s", ans.Text)
	}
	for _, part := range append(strings.Split(ans[0].Text, "```\n")[1:], strings.Split(painted.Text, "```\n")[1:]...) {
		if !strings.HasPrefix(part, "---\n") {
			continue
		}
		r := blockRecord(t, part[:strings.LastIndex(part, "---")+3], ActionUpdate)
		var p Plan
		if r.Kind == "shop-room" {
			p = room.Plan(context.Background(), camp, owner, r)
		} else {
			p = front.Plan(context.Background(), camp, owner, r)
		}
		if p.Error != "" || !strings.HasPrefix(p.Summary, "changes nothing") {
			t.Errorf("%s read back as %+v", r.Kind, p)
		}
	}
}

// A room saved with no mood or manner leaves those fields out, so "none" on
// them is no change, and the furniture isn't laid out again.
func TestShopRoomKindNoneOnAMissingField(t *testing.T) {
	k, _, f := shopKinds()
	f.rooms["forge"] = json.RawMessage(`{"version":1,"roomType":"forge","setting":"room","size":"m","furniture":"normal","decorations":"some","palette":"ember","look":"lit","seeds":{"room":3,"goods":1,"deco":1},"pieces":[],"decor":[],"items":{}}`)
	p := k.Plan(context.Background(), camp, owner, craftRec("shop-room", ActionUpdate, "", map[string]any{"shop": "Ember Forge", "mood": "none", "manner": "none"}))
	if p.Error != "" || !strings.HasPrefix(p.Summary, "changes nothing") || len(p.Warnings) > 0 {
		t.Fatalf("plan = %+v", p)
	}
}

// shelfShops is the shop looks with today's shelf: of the forge's two
// some-days goods (sells 2 and 3), only 2 is out today.
type shelfShops struct{ *fakeShopLooks }

func (shelfShops) Shelf(context.Context, string, string, Actor) (*ShopShelf, error) {
	return &ShopShelf{Places: 1, HoursToDawn: 5, Pool: map[int]bool{2: true, 3: true}, Today: map[int]bool{2: true}}, nil
}

// The stock answer says which goods only turn up some days and whether each
// is out today, so the AI never offers one that can't be bought today.
func TestStockLookupShowsTodaysShelf(t *testing.T) {
	_, _, f := shopKinds()
	pages := []entities.Entity{}
	for _, e := range shopPages() {
		pages = append(pages, *e)
	}
	rels := &fakeRels{rels: []relations.Relation{
		{ID: 1, SourceEntityID: "forge", TargetEntityID: "inn", TargetEntityName: "Nails", RelationType: "sells"},
		{ID: 2, SourceEntityID: "forge", TargetEntityID: "inn", TargetEntityName: "Star-iron", RelationType: "sells", Metadata: json.RawMessage(`{"today":true}`)},
		{ID: 3, SourceEntityID: "forge", TargetEntityID: "inn", TargetEntityName: "Dragon scale", RelationType: "sells", Metadata: json.RawMessage(`{"today":true}`)},
	}}
	l := &Lookups{Pages: &fakePages{all: pages}, Rels: rels, Shops: shelfShops{f}}
	got := l.Answer(context.Background(), camp, owner, []Record{lookup("stock", map[string]any{"shop": "Ember Forge"})})[0]
	for _, w := range []string{"1 of them at a time, and change at dawn (in 5 hours)", "- Nails: unlimited\n", "- Star-iron: unlimited · some days: out today", "- Dragon scale: unlimited · some days: not out today"} {
		if !strings.Contains(got.Text, w) {
			t.Errorf("stock lacks %q:\n%s", w, got.Text)
		}
	}
	// A shop without a shelf to read says nothing about one.
	l.Shops = f
	if got := l.Answer(context.Background(), camp, owner, []Record{lookup("stock", map[string]any{"shop": "Ember Forge"})})[0]; strings.Contains(got.Text, "some days") {
		t.Errorf("no shelf, yet:\n%s", got.Text)
	}
}

// `today` writes the flag the shelf reads, and false takes it away while
// keeping the rest of the listing.
func TestShopStockTodayFlag(t *testing.T) {
	k := ShopStockKind(nil, nil, nil).(*linkKind)
	tests := []struct {
		name, existing string
		today          any
		want           string
	}{
		{"on", `{"price":3,"currency":"gp"}`, true, `{"currency":"gp","price":3,"today":true}`},
		{"off", `{"price":3,"currency":"gp","today":true}`, false, `{"currency":"gp","price":3}`},
		{"left out keeps it", `{"price":3,"currency":"gp","today":true}`, nil, `{"currency":"gp","price":3,"today":true}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := map[string]any{"shop": "Ember Forge", "item": "Star-iron"}
			if tt.today != nil {
				f["today"] = tt.today
			}
			m, err := k.meta(json.RawMessage(tt.existing), rec("shop-stock", ActionUpdate, "", f, ""))
			if err != nil || string(m) != tt.want {
				t.Errorf("meta = %s (%v), want %s", m, err, tt.want)
			}
		})
	}
}
