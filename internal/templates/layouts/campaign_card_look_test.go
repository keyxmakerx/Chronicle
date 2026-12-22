package layouts

import (
	"strings"
	"testing"
)

// A campaign's card outside the campaign wears the colour and heading face its
// own pages would: the owner's face first, then Material's capitals, then the
// text face for a style kit, and Chronicle's colour when none was picked.
func TestCampaignCardLook(t *testing.T) {
	tests := []struct {
		name, accent string
		look         *AppearanceData
		want         []string
	}{
		{"nothing chosen", "", nil, []string{"--color-accent:" + czDefaultAccent + ";", "--annals-head:Inter,", "--annals-hcase:none;"}},
		{"a colour that is not one", "red;}", nil, []string{"--color-accent:" + czDefaultAccent + ";"}},
		{"its own colour", "#0f766e", nil, []string{"--color-accent:#0f766e;", "--color-accent-rgb:15 118 110;", "--card-link-light:", "--card-link-dark:"}},
		{"Material", "", &AppearanceData{PageLook: "annals"}, []string{"--annals-head:Oswald,", "--annals-hcase:uppercase;"}},
		{"its own face", "", &AppearanceData{PageLook: "annals", HeadingFont: "cinzel"}, []string{"--annals-head:Cinzel,", "--annals-hcase:none;"}},
		{"a style kit", "", &AppearanceData{PageLook: "annals", StyleKit: "ornate"}, []string{"--annals-head:Inter,", "--annals-hcase:none;"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := string(CampaignCardLook(tc.accent, tc.look))
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in %s", w, got)
				}
			}
			if strings.ContainsAny(got, `{}<>"'`) {
				t.Errorf("the style breaks out of its attribute: %s", got)
			}
		})
	}
}

// Each face's rules are written once, and none for a card set in the text face.
func TestCampaignCardFontsCSS(t *testing.T) {
	withTestFonts(t)
	css := CampaignCardFontsCSS([]*AppearanceData{
		nil,
		{PageLook: "annals"},
		{PageLook: "annals"},
		{HeadingFont: "cinzel"},
		{PageLook: "annals", StyleKit: "ornate"},
	})
	if want := fontFaceCSS("oswald") + fontFaceCSS("cinzel"); want == "" || css != want {
		t.Errorf("faces = %s", css)
	}
}
