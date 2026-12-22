package armory

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

const bayRoomBase = `"version":1,"roomType":"general","setting":"room","size":"m","furniture":"normal","decorations":"some","palette":"oak","look":"counter","seeds":{"room":1,"goods":1,"deco":1}`

func bayRoom(bays string) []byte { return []byte(`{` + bayRoomBase + `,"bays":` + bays + `}`) }

func bays(list string) string {
	return `{"version":1,"floor":"boards","air":"dust","world":{"place":"city","weather":"rain","hour":"dusk","follow":false},"list":[` + list + `]}`
}

const doorAndKeeper = `{"id":1,"kind":"door"},{"id":2,"kind":"keeper"}`

func TestNormalizeShopRoomLayout_Bays(t *testing.T) {
	out, err := NormalizeShopRoomLayout(bayRoom(bays(doorAndKeeper + `,{"id":3,"kind":"window","view":"far","life":["tent","tent"],"props":["herbs","jars","herbs"],"moves":{"herbs":[9999,-2.5,9],"jars":[0,0,1],"anvil":[5,5,1]},"own":{"wall":"stone","wood":"#AABBCC"},"html":"<b>"}`)))
	if err != nil {
		t.Fatal(err)
	}
	var l ShopRoomLayout
	if err := json.Unmarshal(out, &l); err != nil {
		t.Fatal(err)
	}
	b := l.Bays.List[2]
	if len(b.Life) != 1 || len(b.Props) != 2 || b.Own["wood"] != "#aabbcc" || b.View != "far" {
		t.Errorf("bay not canonical: %+v", b)
	}
	if m := b.Moves; len(m) != 1 || m["herbs"][0] != 600 || m["herbs"][1] != -2 || m["herbs"][2] != 2 {
		t.Errorf("moves not canonical: %v", m)
	}
	kept, err := NormalizeShopRoomLayout(bayRoom(bays(doorAndKeeper + `,{"id":3,"kind":"rack","props":["barrel"],"goods":["7","12"]}`)))
	if err != nil || !strings.Contains(string(kept), `"goods":["7","12"]`) {
		t.Errorf("goods kept in a bay: %s, %v", kept, err)
	}
	if strings.Contains(string(out), "html") {
		t.Error("an unknown field was stored")
	}
	again, err := NormalizeShopRoomLayout(out)
	if err != nil || string(again) != string(out) {
		t.Errorf("not stable: %v", err)
	}
}

func TestNormalizeShopRoomLayout_NoBaysStaysAbsent(t *testing.T) {
	out, err := NormalizeShopRoomLayout([]byte(`{` + bayRoomBase + `}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"bays"`) {
		t.Error("a room without bays gained some")
	}
}

func TestNormalizeShopRoomLayout_BaysRejects(t *testing.T) {
	many := make([]string, 0, maxShopRoomBays+1)
	for i := range maxShopRoomBays - 1 {
		many = append(many, `{"id":`+strconv.Itoa(i+10)+`,"kind":"wall"}`)
	}
	for name, b := range map[string]string{
		"version":           strings.Replace(bays(doorAndKeeper), `"version":1`, `"version":2`, 1),
		"floor":             strings.Replace(bays(doorAndKeeper), `"boards"`, `"lava"`, 1),
		"air":               strings.Replace(bays(doorAndKeeper), `"dust"`, `"smog"`, 1),
		"place":             strings.Replace(bays(doorAndKeeper), `"city"`, `"moon"`, 1),
		"weather":           strings.Replace(bays(doorAndKeeper), `"rain"`, `"frogs"`, 1),
		"hour":              strings.Replace(bays(doorAndKeeper), `"dusk"`, `"noon"`, 1),
		"empty":             bays(``),
		"no keeper":         bays(`{"id":1,"kind":"door"}`),
		"two keepers":       bays(doorAndKeeper + `,{"id":3,"kind":"keeper"}`),
		"no door":           bays(`{"id":2,"kind":"keeper"}`),
		"same id":           bays(doorAndKeeper + `,{"id":2,"kind":"wall"}`),
		"id 0":              bays(doorAndKeeper + `,{"id":0,"kind":"wall"}`),
		"kind":              bays(doorAndKeeper + `,{"id":3,"kind":"pit"}`),
		"view":              bays(doorAndKeeper + `,{"id":3,"kind":"wall","view":"<x>"}`),
		"prop":              bays(doorAndKeeper + `,{"id":3,"kind":"wall","props":["bomb"]}`),
		"move":              bays(doorAndKeeper + `,{"id":3,"kind":"wall","props":["herbs"],"moves":{"herbs":[1]}}`),
		"life":              bays(doorAndKeeper + `,{"id":3,"kind":"wall","life":["cat"]}`),
		"own key":           bays(doorAndKeeper + `,{"id":3,"kind":"wall","own":{"name":"x"}}`),
		"own value":         bays(doorAndKeeper + `,{"id":3,"kind":"wall","own":{"wall":"jelly"}}`),
		"own colour":        bays(doorAndKeeper + `,{"id":3,"kind":"wall","own":{"wood":"red;}"}}`),
		"good key":          bays(doorAndKeeper + `,{"id":3,"kind":"table","goods":["x"]}`),
		"good kept twice":   bays(doorAndKeeper + `,{"id":3,"kind":"table","goods":["7"]},{"id":4,"kind":"rack","goods":["7"]}`),
		"too many in a row": bays(doorAndKeeper + `,` + strings.Join(many, ",")),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NormalizeShopRoomLayout(bayRoom(b)); err == nil {
				t.Error("accepted")
			}
		})
	}
}
