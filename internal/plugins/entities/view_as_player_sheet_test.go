package entities

import (
	"context"
	"html"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// A sheet mounted for another player carries no GM or owner flags, and the
// Director's "view as player" preview draws that same sheet: no GM Lore, no
// Background, no edit chips. Without it the preview showed the Director's own
// sheet and read as a leak.
func TestWidgetMount_PlayerAndPreviewGetNoGMOrOwnerFlags(t *testing.T) {
	renderer := MakeWidgetMountRenderer("character-sheet")
	gm := "u-gm"
	hero := &Entity{ID: "e1", CampaignID: "c1", OwnerUserID: &gm}

	render := func(ctx context.Context, cc *campaigns.CampaignContext, user string) string {
		t.Helper()
		buf := &bytesBufferLike{}
		if err := renderer(EntityShowRenderContext{CC: cc, Entity: hero, UserID: user}).Render(ctx, buf); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	camp := &campaigns.Campaign{ID: "c1"}
	owner := &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RoleOwner, IsMember: true}
	player := &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RolePlayer, IsMember: true}
	scribe := &campaigns.CampaignContext{Campaign: camp, MemberRole: campaigns.RoleScribe, IsMember: true}

	sheetOn := withSheetHistoryOn(context.Background(), true)
	if got := render(sheetOn, owner, gm); !strings.Contains(got, `data-is-gm="true"`) || !strings.Contains(got, `data-is-owner="true"`) {
		t.Fatalf("the Director's own view should keep the flags: %s", got)
	}
	closed := []string{`data-is-gm="false"`, `data-is-owner="false"`, `data-can-edit-identity="false"`, `data-can-change-image="false"`}
	for name, got := range map[string]string{
		"another player": render(context.Background(), player, "u-other"),
		"preview":        render(layouts.SetViewingAsPlayer(sheetOn, true), owner, gm),
	} {
		for _, w := range closed {
			if !strings.Contains(got, w) {
				t.Errorf("%s: missing %s in %s", name, w, got)
			}
		}
	}
	if got := render(layouts.SetViewingAsPlayer(sheetOn, true), owner, gm); !strings.Contains(got, `data-sheet-history="false"`) {
		t.Errorf("preview offers no quick sheet changes: %s", got)
	}
	if got := render(context.Background(), scribe, "u-scribe"); !strings.Contains(got, `data-is-gm="false"`) {
		t.Errorf("a Scribe edits but does not read GM-only content: %s", got)
	}
}

// The character surface seeds field values into the page, so the preview's
// copy must leave GM-only and owner-only values out, as a player's does.
func TestCharacterSurfaceBlock_PreviewLeavesOutHiddenValues(t *testing.T) {
	gm := "u-gm"
	et := &EntityType{ID: 1, Fields: []FieldDefinition{
		{Key: "might", Label: "Might", Type: "number"},
		{Key: "gm_notes", Label: "GM notes", Type: "text", GMOnly: true},
		{Key: "backstory", Label: "Backstory", Type: "text", OwnerOnly: true},
	}}
	hero := &Entity{ID: "e1", CampaignID: "c1", EntityTypeID: 1, OwnerUserID: &gm, FieldsData: map[string]any{
		"might": 2, "gm_notes": "TRAITOR-SECRET", "backstory": "OWNER-PRIVATE",
	}}
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner, IsMember: true}

	render := func(ctx context.Context) string {
		t.Helper()
		var b strings.Builder
		if err := blockCharacterSurface(cc, hero, et, "tok", gm).Render(ctx, &b); err != nil {
			t.Fatal(err)
		}
		return html.UnescapeString(b.String())
	}
	if own := render(context.Background()); !strings.Contains(own, "TRAITOR-SECRET") {
		t.Fatalf("the Director's own view keeps GM notes; got %s", own)
	}
	prev := render(layouts.SetViewingAsPlayer(context.Background(), true))
	for _, leak := range []string{"TRAITOR-SECRET", "OWNER-PRIVATE"} {
		if strings.Contains(prev, leak) {
			t.Errorf("preview seeds %s: %s", leak, prev)
		}
	}
}

// System panels on the same page follow the preview too.
func TestSystemPanels_PreviewMountsWithoutGMFlag(t *testing.T) {
	cc := &campaigns.CampaignContext{Campaign: &campaigns.Campaign{ID: "c1"}, MemberRole: campaigns.RoleOwner, IsMember: true}
	render := func(ctx context.Context) string {
		t.Helper()
		var b strings.Builder
		ctx = withSystemPanels(ctx, []SystemPanel{{Widget: "panel", SystemID: "drawsteel"}})
		if err := entitySystemPanels(cc, &Entity{ID: "e1"}).Render(ctx, &b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if got := render(context.Background()); !strings.Contains(got, `data-is-gm="true"`) {
		t.Fatalf("the Director's own view keeps the flag: %s", got)
	}
	if got := render(layouts.SetViewingAsPlayer(context.Background(), true)); !strings.Contains(got, `data-is-gm="false"`) {
		t.Errorf("preview mounts panels as a player: %s", got)
	}

	directorOnly := func(ctx context.Context) string {
		t.Helper()
		var b strings.Builder
		ctx = withSystemPanels(ctx, []SystemPanel{{Widget: "dm-panel", SystemID: "drawsteel", DirectorOnly: true}})
		if err := entitySystemPanels(cc, &Entity{ID: "e1"}).Render(ctx, &b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if !strings.Contains(directorOnly(context.Background()), "dm-panel") {
		t.Fatal("the Director's own view mounts a Director-only panel")
	}
	if got := directorOnly(layouts.SetViewingAsPlayer(context.Background(), true)); strings.Contains(got, "dm-panel") {
		t.Errorf("preview leaves out a Director-only panel: %s", got)
	}
}
