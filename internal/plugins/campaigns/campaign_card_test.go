package campaigns

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"

	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

func renderCard(t *testing.T, c templ.Component) string {
	t.Helper()
	var sb strings.Builder
	if err := c.Render(context.Background(), &sb); err != nil {
		t.Fatalf("render: %v", err)
	}
	return sb.String()
}

// My campaigns draws the card Campaign settings previews, in the campaign's
// own colour and heading face, and says nothing about a member but a letter
// or a picture.
func TestCampaignCardOnMyCampaigns(t *testing.T) {
	desc, cover, face := "  A drowned city. ", "cover-1", "face-1"
	list := []Campaign{
		{ID: "c-1", Name: "Saltgrave", Description: &desc, BackdropPath: &cover,
			Settings: `{"accent_color":"#0f766e","brand_logo":"emblem-1","appearance":{"heading_font":"cinzel"}}`},
		{ID: "c-2", Name: "The Ember Coast", IsPublic: true, Settings: `{}`},
	}
	members := map[string][]CampaignMember{"c-1": {
		{UserID: "u-1", DisplayName: "Olive", AvatarPath: &face},
		{UserID: "u-2", DisplayName: "Pat Quill"},
	}}
	html := renderCard(t, CampaignListContent(list, 2, DefaultListOptions(), "tok", LeaveView{}, members))
	cut := strings.Index(html, `data-campaign-card="c-2"`)
	if cut < 0 {
		t.Fatal("the second campaign has no card")
	}
	first, second := html[:cut], html[cut:]

	for _, want := range []string{
		"/media/cover-1", "/media/emblem-1", "face-1", ">P</span>", ">A drowned city.<", "Private",
		"--color-accent:#0f766e;", "--annals-head:Cinzel, ",
		`role="heading" aria-level="2"`,
	} {
		if !strings.Contains(first, want) {
			t.Errorf("the first card lacks %q", want)
		}
	}
	for _, want := range []string{"stg-cover-drawn", ">T</span>", "Public", "--color-accent:#6366f1;"} {
		if !strings.Contains(second, want) {
			t.Errorf("the plain card lacks %q", want)
		}
	}
	for _, no := range []string{"Olive", "Pat Quill", "data-sb-bind", "data-settings-access"} {
		if strings.Contains(html, no) {
			t.Errorf("My campaigns carries %q, which belongs to the settings preview or to nobody", no)
		}
	}

	// The preview is the same card, with the fields' hooks.
	preview := renderCard(t, campaignCardFace(campaignCardOf(&list[0], members["c-1"]), true))
	for _, want := range []string{`class="sb-pcard-cover"`, `data-sb-bind="name"`, `data-sb-bind="description"`, "data-settings-access"} {
		if !strings.Contains(preview, want) {
			t.Errorf("the settings preview lacks %q", want)
		}
	}
}

// A card shows five faces at most, and a member with no name on file shows no
// letter of an address the viewer may not see.
func TestCampaignCardFaces(t *testing.T) {
	var many []CampaignMember
	for i := 0; i < 9; i++ {
		many = append(many, CampaignMember{UserID: "u", DisplayName: "Ada"})
	}
	if got := len(campaignCardOf(&Campaign{}, many).Faces); got != campaignCardFaces {
		t.Errorf("faces = %d, want %d", got, campaignCardFaces)
	}
	if got := campaignCardOf(&Campaign{}, []CampaignMember{{UserID: "u"}}).Faces[0].Initial(); got != "S" {
		t.Errorf("a member with no name shows %q, want the S of Someone", got)
	}
}

// A campaign's own word for its game master reaches a handler and, on My
// campaigns, its own Leave box; a page inside a campaign keeps the word it has.
func TestCampaignGMTerm(t *testing.T) {
	saved := GMTermFor
	defer func() { GMTermFor = saved }()
	calls := 0
	GMTermFor = func(_ context.Context, id string) string {
		calls++
		return map[string]string{"ds": "Director"}[id]
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	c := echo.New().NewContext(req, nil)
	setCampaignContext(c, &CampaignContext{Campaign: &Campaign{ID: "ds"}})
	if c.Request() != req {
		t.Error("the request was copied, so an upload's temporary files would stay on disk")
	}
	ctx := c.Request().Context()
	if calls != 0 {
		t.Error("the word was looked up before anyone asked for it")
	}
	if got := layouts.GMTerm(ctx); got != "Director" {
		t.Errorf("GMTerm in a handler = %q, want Director", got)
	}
	layouts.GMTerm(ctx)
	if calls != 1 {
		t.Errorf("the word was looked up %d times in one request, want once", calls)
	}

	if got := campaignGMTerm(context.Background(), "ds"); got != "Director" {
		t.Errorf("outside a campaign = %q, want its own word", got)
	}
	if got := campaignGMTerm(context.Background(), "other"); got != layouts.DefaultGMTerm {
		t.Errorf("a campaign with no word = %q, want the default", got)
	}
}
