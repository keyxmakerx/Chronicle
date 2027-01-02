package calendar

import (
	"context"
	"testing"
)

func TestLandForClimate(t *testing.T) {
	tests := map[string]string{
		"cold-coast": "coast", "mediterranean": "coast", "storm-isles": "coast",
		"desert": "desert", "savanna": "desert", "steppe": "desert", "ashlands": "desert",
		"bayou": "swamp", "gloomfen": "swamp", "rainforest": "swamp", "blightlands": "swamp",
		"highland": "mountains", "tundra": "mountains", "frostfell": "mountains",
		"temperate": "forest", "taiga": "forest", "fey-wilds": "forest", "leylands": "forest",
		"tropical": "forest", "duskmarch": "forest",
		"": "mountains", "lava-lake": "mountains",
	}
	for climate, want := range tests {
		if got := landForClimate(climate); got != want {
			t.Errorf("landForClimate(%q) = %q, want %q", climate, got, want)
		}
	}
	// A climate added to the list without a land would quietly fall back to
	// mountains; this makes the omission loud.
	for _, c := range WeatherClimates {
		if _, ok := skyLandOfClimate[c.ID]; !ok {
			t.Errorf("climate %q has no land", c.ID)
		}
	}
	for climate, land := range skyLandOfClimate {
		if !validSkyLand(land) {
			t.Errorf("climate %q maps to %q, which is not a sky land", climate, land)
		}
	}
}

func TestSkyLand(t *testing.T) {
	tundra := ClimatePlace{ID: "peaks", Name: "Frostpeaks", Climate: "tundra"}
	desert := ClimatePlace{ID: "hollow", Name: "The Hidden Hollow", Climate: "desert"}
	salt := ClimatePlace{ID: "salt", Name: "Saltreach", Climate: "cold-coast"}
	mark := func(place string) []PartyMark { return []PartyMark{{Year: 5, Month: 2, Day: 1, PlaceID: place}} }
	tests := []struct {
		name    string
		world   string // world climate, "" for the default
		marks   []PartyMark
		terrain map[string]string
		places  bool
		v       int // 0 player, 1 director
		want    string
	}{
		{"region climate gives the land", "temperate", mark("gull"), nil, true, 0, "coast"},
		{"world climate when the party was never placed", "desert", nil, nil, true, 0, "desert"},
		{"world climate when the party is nowhere with a climate", "tundra", mark(""), nil, true, 0, "mountains"},
		{"a mark after today is the Director's plan", "desert", []PartyMark{{Year: 5, Month: 2, Day: 20, PlaceID: "salt"}}, nil, true, 0, "desert"},
		{"the place's terrain beats its climate", "temperate", mark("gull"), map[string]string{"gull": "city"}, true, 0, "city"},
		{"the region's terrain when the place has none", "temperate", mark("gull"), map[string]string{"salt": "swamp"}, true, 0, "swamp"},
		{"the place's terrain beats the region's", "temperate", mark("gull"), map[string]string{"gull": "city", "salt": "swamp"}, true, 0, "city"},
		{"terrain on a page the player may not open is ignored", "temperate", mark("hollow"), map[string]string{"hollow": "city"}, true, 0, "desert"},
		{"the Director may use any page's terrain", "temperate", mark("hollow"), map[string]string{"hollow": "city"}, true, 1, "city"},
		{"a Director-only terrain field leaves players on the climate", "temperate", mark("secret"), map[string]string{"secret": "city"}, true, 0, "coast"},
		{"a Director-only terrain field counts for the Director", "temperate", mark("secret"), map[string]string{"secret": "city"}, true, 1, "city"},
		{"an unknown terrain is ignored", "temperate", mark("gull"), map[string]string{"gull": "lava"}, true, 0, "coast"},
		{"a place with no region keeps the world climate", "tundra", mark("plain"), nil, true, 0, "mountains"},
		{"places off: the world climate, terrain unused", "desert", mark("gull"), map[string]string{"gull": "city"}, false, 0, "desert"},
		{"a stored climate no longer listed falls back to the default climate", "lava-lake", nil, nil, true, 0, "forest"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestCalendarService(&fakeCalendarRepo{}, nil, nil, &fakeWeatherRepo{
				getSettingsFn: func(context.Context, string) (*WeatherSettings, error) {
					return &WeatherSettings{Climate: tt.world}, nil
				},
			}).(*calendarService)
			if tt.places {
				svc.SetPlaceWeather(&fakePlaceRepo{marks: tt.marks}, fakeDirectory{
					places:         []ClimatePlace{tundra, desert, salt},
					regionOf:       map[string]ClimatePlace{"salt": salt, "gull": salt, "secret": salt, "hollow": desert, "peaks": tundra},
					names:          map[string]string{"salt": "Saltreach", "gull": "Gull Rock", "hollow": "The Hidden Hollow", "plain": "Open Plain"},
					open:           map[string]bool{"salt": true, "gull": true, "plain": true, "secret": true},
					terrain:        tt.terrain,
					privateTerrain: map[string]bool{"secret": true},
				})
			}
			v := pwPlayer
			if tt.v == 1 {
				v = pwDirector
			}
			cal := &Calendar{ID: "cal", CampaignID: "camp", CurrentYear: 5, CurrentMonth: 2, CurrentDay: 10}
			if got, _ := svc.skyLand(context.Background(), cal, v); got != tt.want {
				t.Fatalf("skyLand = %q, want %q", got, tt.want)
			}
		})
	}
}
