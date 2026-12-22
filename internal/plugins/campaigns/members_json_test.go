package campaigns

import (
	"encoding/json"
	"testing"
)

// The groups page's member list keeps a guest's made-up address to itself and
// stays readable whatever a name holds.
func TestMembersJSON(t *testing.T) {
	out := membersJSON([]CampaignMember{
		{UserID: "u1", DisplayName: "Pat \"Quill\" \U000E0067", Email: "pat@example.test", Role: RolePlayer},
		{UserID: "u2", DisplayName: "Tavi", Email: "guest+u2@guest.invalid", Role: RolePlayer, IsGuest: true},
	})
	var got []struct {
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
		RoleLevel   int    `json:"role_level"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %v in %s", err, out)
	}
	if len(got) != 2 || got[0].DisplayName != "Pat \"Quill\" \U000E0067" || got[0].Email != "pat@example.test" || got[0].RoleLevel != int(RolePlayer) {
		t.Errorf("member = %+v", got)
	}
	if got[1].Email != "" {
		t.Errorf("a guest's stand-in address is shown: %q", got[1].Email)
	}
	if membersJSON(nil) != "[]" {
		t.Error("no members should be an empty list")
	}
}
