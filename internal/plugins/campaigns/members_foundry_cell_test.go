package campaigns

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/templates/layouts"
)

// Every member's "In Foundry" cell starts as the one mark for nothing here,
// the dash, so a member Foundry never mentions is not left looking like it is
// still loading; the header stays on one line.
func TestMemberRowFoundryCell(t *testing.T) {
	ctx := layouts.SetEnabledAddons(context.Background(), map[string]bool{"sync-api": true})
	cc := &CampaignContext{Campaign: &Campaign{ID: "c1"}, MemberRole: RoleOwner, IsMember: true}
	for _, role := range []Role{RoleOwner, RolePlayer} {
		var buf bytes.Buffer
		m := &CampaignMember{CampaignID: "c1", UserID: "u-" + role.String(), Role: role, DisplayName: "Pat"}
		if err := MemberRow(cc, m, "tok").Render(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		out := buf.String()
		dash := strings.Contains(out, "&mdash;</span>") || strings.Contains(out, "—</span>")
		if !strings.Contains(out, `id="foundry-status-u-`+role.String()+`"`) || !dash {
			t.Errorf("role %v: cell is not the dash:\n%s", role, out)
		}
		if strings.Contains(out, "…") || strings.Contains(out, "&hellip;") {
			t.Errorf("role %v: cell shows an ellipsis", role)
		}
	}
}
