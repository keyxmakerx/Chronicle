package calendar

import (
	"context"
	"slices"
	"testing"
)

func TestSkyPlace(t *testing.T) {
	mark := func(place string) []PartyMark { return []PartyMark{{Year: 5, Month: 2, Day: 1, PlaceID: place}} }
	over := map[string][]PlaceSkyAt{
		"town":   {{"town", "endless-night"}, {"land", "northern-lights"}},
		"hidden": {{"hidden", "burning-sky"}, {"land", "northern-lights"}},
		"cave":   {{"hidden", "burning-sky"}},
		"odd":    {{"odd", "no-such-sky"}},
	}
	tests := []struct {
		name     string
		marks    []PartyMark
		places   bool
		director bool
		want     string
	}{
		{"the place's own sky comes before its land's", mark("town"), true, false, "endless-night"},
		{"a page the player may not open is passed over", mark("hidden"), true, false, "northern-lights"},
		{"the Director sees the hidden place's sky", mark("hidden"), true, true, "burning-sky"},
		{"inside a place the player may not open: the world's sky", mark("cave"), true, false, ""},
		{"a sky no longer on the list", mark("odd"), true, true, ""},
		{"a place with none", mark("plain"), true, true, ""},
		{"the party was never placed", nil, true, true, ""},
		{"a mark after today is the Director's plan", []PartyMark{{Year: 5, Month: 2, Day: 20, PlaceID: "town"}}, true, true, ""},
		{"places off", mark("town"), false, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestCalendarService(&fakeCalendarRepo{}, nil, nil, &fakeWeatherRepo{}).(*calendarService)
			if tt.places {
				svc.SetPlaceWeather(&fakePlaceRepo{marks: tt.marks}, fakeDirectory{skies: over, open: map[string]bool{"town": true, "land": true, "cave": true, "odd": true}})
			}
			v := pwPlayer
			if tt.director {
				v = pwDirector
			}
			got := svc.skyPlace(context.Background(), &Calendar{ID: "cal", CampaignID: "camp", CurrentYear: 5, CurrentMonth: 2, CurrentDay: 10}, v)
			id := ""
			if got != nil {
				id = got.ID
			}
			if id != tt.want {
				t.Fatalf("skyPlace = %q, want %q", id, tt.want)
			}
		})
	}
	for _, p := range PlaceSkies {
		if p.Weather != "" {
			if _, ok := weatherPresetLabel(p.Weather); !ok {
				t.Errorf("%s wears weather %q, which is not built in", p.ID, p.Weather)
			}
		}
		if p.Event != "" && !slices.Contains(skyEventTypes, p.Event) {
			t.Errorf("%s has event %q, which the sky does not know", p.ID, p.Event)
		}
	}
}
