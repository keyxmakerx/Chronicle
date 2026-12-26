package extensions

import (
	"context"
	"testing"
)

// A plugin-to-plugin message runs for the same member as the call that sent it
// and reaches only an extension switched on for that campaign.
func TestMessageContext(t *testing.T) {
	h := NewHostEnvironment(nil, nil, nil, nil)
	h.SetCampaignExtensions(fakeCampaignExts{byCampaign: map[string][]CampaignExtension{
		"camp": {{ExtID: "on", Enabled: true}, {ExtID: "off", Enabled: false}},
	}})
	player := Caller{UserID: "user-1", VisibilityRole: 1}
	from := WithCaller(WithCampaignID(context.Background(), "camp"), player)

	got, ok := h.messageContext(from, "on")
	if !ok {
		t.Fatal("an enabled target was skipped")
	}
	if c, has := CallerFrom(got); !has || c != player {
		t.Errorf("caller = %+v (%v), want %+v", c, has, player)
	}
	if h.getCampaignIDFromContext(got) != "camp" {
		t.Error("campaign lost")
	}
	// What the receiver stores is kept under its own name.
	if id := h.getExtensionIDFromContext(got); id != "on" {
		t.Errorf("the receiver runs as %q, want on", id)
	}
	// A server-fired hook has no caller, and its messages have none either.
	got, ok = h.messageContext(WithCampaignID(context.Background(), "camp"), "on")
	if _, has := CallerFrom(got); !ok || has {
		t.Errorf("hook message: delivered %v, has caller %v", ok, has)
	}
	for _, target := range []string{"off", "absent"} {
		if _, ok := h.messageContext(from, target); ok {
			t.Errorf("target %q is not enabled but was delivered", target)
		}
	}
}
