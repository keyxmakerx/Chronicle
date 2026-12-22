package armory

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestNormalizeShopFront(t *testing.T) {
	ok := `"style":"stone","colour":"#8D9098","awning":"none","sign":"board","wares":["sword"],"lamp":true,"closed":"board"`
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{"minimal, colour lowered", `{` + ok + `}`, `{"style":"stone","colour":"#8d9098","awning":"none","sign":"board","wares":["sword"],"lamp":true,"closed":"board"}`, false},
		{"text trimmed", `{` + ok + `,"words":"  Iron  ","closedNote":" At the forge "}`, `{"style":"stone","colour":"#8d9098","awning":"none","sign":"board","words":"Iron","wares":["sword"],"lamp":true,"closed":"board","closedNote":"At the forge"}`, false},
		{"no wares is an empty list", `{"style":"timber","colour":"#d7b98f","awning":"stripe","sign":"hang","closed":"dark"}`, `{"style":"timber","colour":"#d7b98f","awning":"stripe","sign":"hang","wares":[],"lamp":false,"closed":"dark"}`, false},
		{"drawn building", `{"facade":"quiet-foundry",` + ok + `}`, `{"facade":"quiet-foundry","style":"stone","colour":"#8d9098","awning":"none","sign":"board","wares":["sword"],"lamp":true,"closed":"board"}`, false},
		{"unknown building", `{"facade":"../x",` + ok + `}`, ``, true},
		{"unknown style", `{"style":"glass","colour":"#d7b98f","awning":"none","sign":"hang","closed":"dark"}`, ``, true},
		{"unknown awning", `{"style":"stone","colour":"#d7b98f","awning":"tent","sign":"hang","closed":"dark"}`, ``, true},
		{"unknown sign", `{"style":"stone","colour":"#d7b98f","awning":"none","sign":"neon","closed":"dark"}`, ``, true},
		{"unknown closed look", `{"style":"stone","colour":"#d7b98f","awning":"none","sign":"hang","closed":"bricked"}`, ``, true},
		{"unknown picture", `{` + ok + `,"icon":"skull"}`, ``, true},
		{"css in a colour", `{"style":"stone","colour":"red;x:url(y)","awning":"none","sign":"hang","closed":"dark"}`, ``, true},
		{"markup in a colour", `{` + ok + `,"trim":"\"/><script>"}`, ``, true},
		{"short colour", `{` + ok + `,"awningColour":"#fff"}`, ``, true},
		{"missing colour", `{"style":"stone","awning":"none","sign":"hang","closed":"dark"}`, ``, true},
		{"unknown ware", `{"style":"stone","colour":"#8d9098","awning":"none","sign":"hang","wares":["dragon"],"closed":"dark"}`, ``, true},
		{"four wares", `{"style":"stone","colour":"#8d9098","awning":"none","sign":"hang","wares":["gem","herb","bread","sword"],"closed":"dark"}`, ``, true},
		{"words too long", `{` + ok + `,"words":"` + strings.Repeat("é", 25) + `"}`, ``, true},
		{"note at the limit", `{` + ok + `,"closedNote":"` + strings.Repeat("é", 26) + `"}`, `{"style":"stone","colour":"#8d9098","awning":"none","sign":"board","wares":["sword"],"lamp":true,"closed":"board","closedNote":"` + strings.Repeat("é", 26) + `"}`, false},
		{"control characters", `{` + ok + `,"words":"a\u0007b"}`, ``, true},
		{"unknown field", `{` + ok + `,"script":"x"}`, ``, true},
		{"trailing data", `{` + ok + `}{}`, ``, true},
		{"too large", `{` + ok + `,"words":"` + strings.Repeat(" ", maxShopFrontBytes) + `"}`, ``, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeShopFront([]byte(tc.raw))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if tc.wantErr {
				if !isStatus(err, http.StatusBadRequest) {
					t.Fatalf("err = %v, want 400", err)
				}
				return
			}
			if string(got) != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

// The default storefront must pass the same checks a saved one does.
func TestDefaultShopFrontIsValid(t *testing.T) {
	raw, _ := json.Marshal(DefaultShopFront())
	if _, err := NormalizeShopFront(raw); err != nil {
		t.Fatal(err)
	}
}

type fakeFrontRepo struct {
	fronts  map[string]json.RawMessage
	looks   map[string]json.RawMessage
	asked   []string
	upserts int
}

func (f *fakeFrontRepo) Looks(context.Context, string) (map[string]json.RawMessage, error) {
	return f.looks, nil
}

func (f *fakeFrontRepo) SaveLook(_ context.Context, _, town, _ string, look json.RawMessage) error {
	f.looks[town] = look
	return nil
}

func (f *fakeFrontRepo) Get(_ context.Context, _, id string) (json.RawMessage, error) {
	return f.fronts[id], nil
}

func (f *fakeFrontRepo) ListFor(_ context.Context, _ string, ids []string) (map[string]json.RawMessage, error) {
	f.asked = ids
	out := map[string]json.RawMessage{}
	for _, id := range ids {
		if v, ok := f.fronts[id]; ok {
			out[id] = v
		}
	}
	return out, nil
}

func (f *fakeFrontRepo) Upsert(_ context.Context, _, id, _ string, front json.RawMessage) error {
	f.upserts++
	f.fronts[id] = front
	return nil
}

type fakeLister struct {
	shops     []StreetShop
	truncated bool
}

func (f fakeLister) ListShops(context.Context, string, int, string) ([]StreetShop, bool, error) {
	return f.shops, f.truncated, nil
}

type fakeDowntime bool

func (f fakeDowntime) IsDowntimeOpen(context.Context, string) (bool, error) { return bool(f), nil }

func TestShopStreetService(t *testing.T) {
	saved := json.RawMessage(`{"style":"stone"}`)
	repo := &fakeFrontRepo{fronts: map[string]json.RawMessage{"s2": saved}, looks: map[string]json.RawMessage{"t": json.RawMessage(`{"place":"sea"}`), "hidden": json.RawMessage(`{}`)}}
	lister := fakeLister{shops: []StreetShop{{ID: "s1", Name: "Lantern"}, {ID: "s2", Name: "Smithy", TownID: "t", TownName: "Thornbury"}}, truncated: true}
	svc := NewShopStreetService(repo, fakeShops{shops: map[string]string{"s1": "c1", "s2": "c1"}}, lister, fakeDowntime(false))

	t.Run("street pairs each listed shop with its storefront", func(t *testing.T) {
		v, err := svc.Street(context.Background(), "c1", 1, "u")
		if err != nil {
			t.Fatal(err)
		}
		if v.Open || !v.Truncated || len(v.Shops) != 2 {
			t.Fatalf("view = %+v", v)
		}
		if v.Shops[0].Saved || v.Shops[1].Saved != true || string(v.Shops[1].Front) != string(saved) {
			t.Fatalf("fronts = %+v", v.Shops)
		}
		var def ShopFront
		if err := json.Unmarshal(v.Shops[0].Front, &def); err != nil || def.Style != DefaultShopFront().Style {
			t.Fatalf("default front = %s", v.Shops[0].Front)
		}
		if strings.Join(repo.asked, ",") != "s1,s2" {
			t.Fatalf("read fronts for %v; only listed shops may be read", repo.asked)
		}
	})

	t.Run("one shop's own page gets that shop alone", func(t *testing.T) {
		v, err := svc.Street(context.Background(), "c1", 1, "u")
		if err != nil {
			t.Fatal(err)
		}
		one := v.only("s2")
		if len(one.Shops) != 1 || one.Shops[0].ID != "s2" || len(one.Looks) != 1 || one.Open != v.Open {
			t.Fatalf("only s2 = %+v", one)
		}
		if none := v.only("hidden"); len(none.Shops) != 0 || len(none.Looks) != 0 {
			t.Fatalf("a shop that is not listed = %+v", none)
		}
	})

	t.Run("a dealer: away for players, and no word of a hidden shop", func(t *testing.T) {
		front := func(by, when string) json.RawMessage {
			raw, err := NormalizeShopFront([]byte(`{"style":"stone","colour":"#8d9098","awning":"none","sign":"board","closed":"dark","dealer":{"figure":"pedlar","by":"` + by + `","when":"` + when + `"}}`))
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
		l := fakeLister{shops: []StreetShop{{ID: "s1"}, {ID: "d1"}, {ID: "d2"}, {ID: "d3"}}}
		s := NewShopStreetService(&fakeFrontRepo{fronts: map[string]json.RawMessage{"d1": front("s1", "night"), "d2": front("hidden", "always"), "d3": front("s1", "away")}}, fakeShops{}, l, nil)
		v, err := s.Street(context.Background(), "c1", 1, "u")
		if err != nil || len(v.Shops) != 3 || v.Shops[2].ID != "d2" {
			t.Fatalf("a player's street = %+v, %v", v, err)
		}
		if strings.Contains(string(v.Shops[2].Front), "hidden") {
			t.Errorf("the dealer names a shop the viewer isn't shown: %s", v.Shops[2].Front)
		}
		if one := v.only("s1"); len(one.Shops) != 2 || one.Shops[0].ID != "s1" || one.Shops[1].ID != "d1" {
			t.Errorf("s1's own page = %+v", one.Shops)
		}
		if v, err = s.Street(context.Background(), "c1", 3, "u"); err != nil || len(v.Shops) != 4 {
			t.Errorf("the Owner's street = %+v, %v", v, err)
		}
		for _, bad := range []string{`{"figure":"cat","when":"night"}`, `{"figure":"coat","when":"noon"}`, `{"figure":"coat","when":"night","by":"<b>"}`} {
			if _, err := NormalizeShopFront([]byte(`{"style":"stone","colour":"#8d9098","awning":"none","sign":"board","closed":"dark","dealer":` + bad + `}`)); err == nil {
				t.Errorf("accepted %s", bad)
			}
		}
	})

	t.Run("saving checks the shop and the storefront", func(t *testing.T) {
		good := []byte(`{"style":"stone","colour":"#8d9098","awning":"none","sign":"board","closed":"dark"}`)
		if _, err := svc.SaveFront(context.Background(), "c2", "s1", "u", good); !isStatus(err, http.StatusNotFound) {
			t.Fatalf("shop in another campaign: err = %v, want 404", err)
		}
		if _, err := svc.SaveFront(context.Background(), "c1", "s1", "u", []byte(`{"style":"x"}`)); !isStatus(err, http.StatusBadRequest) {
			t.Fatalf("bad front: err = %v, want 400", err)
		}
		if repo.upserts != 0 {
			t.Fatal("a refused save was stored")
		}
		if _, err := svc.SaveFront(context.Background(), "c1", "s1", "u", good); err != nil || repo.upserts != 1 {
			t.Fatalf("err = %v, upserts = %d", err, repo.upserts)
		}
	})

	t.Run("a street's look: only listed towns, only known words", func(t *testing.T) {
		v, err := svc.Street(context.Background(), "c1", 1, "u")
		if err != nil || len(v.Looks) != 1 || string(v.Looks["t"]) != `{"place":"sea"}` {
			t.Fatalf("looks = %v, %v; a town that is not listed must not show", v.Looks, err)
		}
		good := []byte(`{"place":"fey","weather":"snow","hour":"night","follow":false}`)
		if l, err := svc.SaveLook(context.Background(), "c1", "t", 3, "u", good); err != nil || l.Place != "fey" || !strings.Contains(string(repo.looks["t"]), "snow") {
			t.Fatalf("save: %v, %v, %s", l, err, repo.looks["t"])
		}
		if _, err := svc.SaveLook(context.Background(), "c1", "elsewhere", 3, "u", good); !isStatus(err, http.StatusNotFound) {
			t.Fatalf("a town with no shops: %v", err)
		}
		for _, bad := range []string{`{"place":"drawn","weather":"snow","hour":"night"}`, `{"place":"fey","weather":"frogs","hour":"night"}`, `{"place":"fey","html":"x"}`, `[]`} {
			if _, err := svc.SaveLook(context.Background(), "c1", "t", 3, "u", []byte(bad)); !isStatus(err, http.StatusBadRequest) {
				t.Errorf("%s: %v, want 400", bad, err)
			}
		}
		raw, _ := json.Marshal(DefaultStreetLook())
		if _, err := svc.SaveLook(context.Background(), "c1", "", 3, "u", raw); err != nil {
			t.Errorf("the default look must save: %v", err)
		}
	})

	t.Run("one shop's front, or the default while it has none", func(t *testing.T) {
		if f, ok, err := svc.Front(context.Background(), "c1", "s2"); err != nil || !ok || string(f) != string(saved) {
			t.Fatalf("saved front: %s, %v, %v", f, ok, err)
		}
		fresh := NewShopStreetService(&fakeFrontRepo{fronts: map[string]json.RawMessage{}}, fakeShops{shops: map[string]string{"s1": "c1"}}, lister, nil)
		f, ok, err := fresh.Front(context.Background(), "c1", "s1")
		var def ShopFront
		if err != nil || ok || json.Unmarshal(f, &def) != nil || def.Style != DefaultShopFront().Style {
			t.Fatalf("default front: %s, %v, %v", f, ok, err)
		}
		if _, _, err := svc.Front(context.Background(), "c2", "s1"); !isStatus(err, http.StatusNotFound) {
			t.Fatalf("a shop of another campaign: %v", err)
		}
	})
}

func TestShopFrontBuilding(t *testing.T) {
	front := func(b string) []byte {
		return []byte(`{"style":"stone","colour":"#8d9098","awning":"none","sign":"board","closed":"dark","building":` + b + `}`)
	}
	out, err := NormalizeShopFront(front(`{"street":["g_forge","w_brick"],"upper":[["u_bars","u_slit"]],"roof":"r_slate","top":["x_chimney",""],"wall":"#AABBCC","own":{"u0-1":{"wall":"#112233"},"g0":{}}}`))
	if err != nil {
		t.Fatal(err)
	}
	var f ShopFront
	if err := json.Unmarshal(out, &f); err != nil || f.Building.Wall != "#aabbcc" || len(f.Building.Own) != 1 {
		t.Fatalf("building = %+v, %v", f.Building, err)
	}
	for name, b := range map[string]string{
		"no bays":       `{"street":[],"upper":[],"roof":"","top":[]}`,
		"too wide":      `{"street":["w_brick","w_brick","w_brick","w_brick","w_brick","w_brick"],"upper":[],"roof":"","top":["","","","","",""]}`,
		"ragged floor":  `{"street":["w_brick","w_brick"],"upper":[["u_bars"]],"roof":"","top":["",""]}`,
		"unknown piece": `{"street":["<svg>"],"upper":[],"roof":"","top":[""]}`,
		"upper below":   `{"street":["u_bars"],"upper":[],"roof":"","top":[""]}`,
		"bad colour":    `{"street":["w_brick"],"upper":[],"roof":"","top":[""],"paint":"red"}`,
		"bad square":    `{"street":["w_brick"],"upper":[],"roof":"","top":[""],"own":{"g9":{"paint":"#112233"}}}`,
	} {
		if _, err := NormalizeShopFront(front(b)); !isStatus(err, http.StatusBadRequest) {
			t.Errorf("%s: err = %v, want 400", name, err)
		}
	}
}
