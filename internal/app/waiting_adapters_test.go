package app

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/notifyprefs"
	"github.com/keyxmakerx/chronicle/internal/plugins/auth"
	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
	"github.com/keyxmakerx/chronicle/internal/plugins/entities"
	"github.com/keyxmakerx/chronicle/internal/plugins/waiting"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

// waitingWorld is one campaign with Quill, Devin's hero, who has neither
// Stamina nor a class. Stamina is for the Director's eyes.
type waitingWorld struct {
	closed bool // the page is hidden from its own player
	mails  []string
	bells  []string
	email  bool
}

func (w *waitingWorld) hero() entities.Entity {
	devin := "devin"
	return entities.Entity{ID: "quill", CampaignID: "c", Name: "Quill", EntityTypeID: 1, OwnerUserID: &devin,
		FieldsData: map[string]any{"stamina_max": 0.0, "class": ""}}
}
func (w *waitingWorld) KeptFromPlayers(context.Context, string, ...*entities.Entity) map[string]bool {
	return nil
}
func (w *waitingWorld) GetByID(context.Context, string) (*entities.Entity, error) {
	e := w.hero()
	return &e, nil
}
func (w *waitingWorld) GetEntityTypeByID(context.Context, int) (*entities.EntityType, error) {
	return &entities.EntityType{ID: 1, Fields: []entities.FieldDefinition{
		{Key: "stamina_max", Label: "Stamina", GMOnly: true}, {Key: "class", Label: "Class"}}}, nil
}
func (w *waitingWorld) ListByOwner(context.Context, string, string) ([]entities.Entity, error) {
	return []entities.Entity{w.hero()}, nil
}
func (w *waitingWorld) ListClaimed(context.Context, string, int, string) ([]entities.Entity, error) {
	return []entities.Entity{w.hero()}, nil
}
func (w *waitingWorld) CheckEntityAccess(context.Context, string, int, string) (*entities.EffectivePermission, error) {
	return &entities.EffectivePermission{CanView: !w.closed}, nil
}
func (w *waitingWorld) ListMembers(context.Context, string) ([]campaigns.CampaignMember, error) {
	return []campaigns.CampaignMember{{UserID: "devin", DisplayName: "Devin"}}, nil
}
func (w *waitingWorld) EnabledSystem(context.Context, string) systems.System {
	return fakeSystem{manifest: &systems.SystemManifest{DMScreen: &systems.DMScreenDef{Ready: &systems.ReadyDef{
		Hero: []systems.ReadyNeed{{Field: "stamina_max", Label: "Stamina"}, {Field: "class", Label: "class"}, {Field: "no_such_field", Label: "nothing"}}}}}}
}

func needWords(hs []waiting.Hero) []string {
	var out []string
	for _, h := range hs {
		for _, n := range h.Missing {
			out = append(out, n.Label)
		}
	}
	return out
}

func TestWaitingHeroesShowOnlyWhatTheReaderMaySee(t *testing.T) {
	ctx := context.Background()
	w := &waitingWorld{}
	a := &waitingHeroes{needs: waitingNeeds{sys: w}, pages: w, members: w}
	all, err := a.Unready(ctx, "c", waiting.Viewer{UserID: "dm", Director: true})
	if err != nil || !reflect.DeepEqual(needWords(all), []string{"Stamina", "class"}) {
		t.Errorf("the Director's: %v, %v", needWords(all), err)
	}
	if got, _ := a.Unready(ctx, "c", waiting.Viewer{UserID: "devin"}); len(got) != 0 {
		t.Errorf("a player read the Director's list: %v", got)
	}
	if mine, _ := a.Mine(ctx, "c", "devin"); !reflect.DeepEqual(needWords(mine), []string{"class"}) {
		t.Errorf("the player's own: %v, want the field only the Director sees left out", needWords(mine))
	}
	if other, _ := a.Mine(ctx, "c", "priya"); len(other) != 0 {
		t.Errorf("another player's: %v", other)
	}
	w.closed = true
	if mine, _ := a.Mine(ctx, "c", "devin"); len(mine) != 0 {
		t.Errorf("a hero whose page its player can't open is listed: %v", mine)
	}
}

func (w *waitingWorld) NotifyUsersWithAction(_ context.Context, ids []string, _, _, message, _, _, _ string) error {
	w.bells = append(w.bells, ids[0]+": "+message)
	return nil
}
func (w *waitingWorld) IsConfigured(context.Context) bool { return true }
func (w *waitingWorld) SendHTMLMail(_ context.Context, to []string, subject, plain, html string) error {
	w.mails = append(w.mails, strings.Join([]string{to[0], subject, plain, html}, "\n"))
	return nil
}
func (w *waitingWorld) AllowedRecipients(_ context.Context, ids []string, _ string, _ notifyprefs.Channel) []string {
	if w.email {
		return ids
	}
	return nil
}
func (w *waitingWorld) GetUser(_ context.Context, id string) (*auth.User, error) {
	return &auth.User{ID: id, Email: id + "@example.test"}, nil
}

type waitingCampaigns struct{}

func (waitingCampaigns) GetByID(context.Context, string) (*campaigns.Campaign, error) {
	return &campaigns.Campaign{ID: "c", Name: "The Toll Road"}, nil
}
func (waitingCampaigns) GetMember(_ context.Context, _, userID string) (*campaigns.CampaignMember, error) {
	return &campaigns.CampaignMember{UserID: userID, IsGuest: userID == "guest"}, nil
}

func TestWaitingEmailHoldsANameAndALink(t *testing.T) {
	ctx := context.Background()
	ring := waiting.Ring{CampaignID: "c", UserID: "devin", Type: waiting.RingHeroUnready, Title: "Quill isn’t ready to play",
		Detail: "Stamina and class are missing.", Action: "Finish Quill", URL: "/campaigns/c/entities/quill"}
	w := &waitingWorld{}
	r := &waitingRinger{bell: w, mail: w, campaigns: waitingCampaigns{}, prefs: w, baseURL: "https://chronicle.example"}
	if err := r.Ring(ctx, ring); err != nil || len(w.bells) != 1 || len(w.mails) != 0 {
		t.Fatalf("with email off: bells %v, %d mails, %v", w.bells, len(w.mails), err)
	}
	w.email = true
	_ = r.Ring(ctx, ring)
	if len(w.mails) != 1 {
		t.Fatalf("%d mails", len(w.mails))
	}
	for _, want := range []string{"devin@example.test", "Quill", "https://chronicle.example/campaigns/c/entities/quill"} {
		if !strings.Contains(w.mails[0], want) {
			t.Errorf("the email lacks %q", want)
		}
	}
	lost := ring
	lost.UserID, lost.Type, lost.Title, lost.Mail = "dm", waiting.RingSheetEmptied, "A sync emptied Quill’s sheet", "Quill’s sheet needs a look"
	_ = r.Ring(ctx, lost)
	for _, m := range w.mails {
		for _, never := range []string{"Stamina", "missing", "emptied"} {
			if strings.Contains(m, never) {
				t.Errorf("the email says %q", never)
			}
		}
	}
	guest := ring
	guest.UserID = "guest"
	if _ = r.Ring(ctx, guest); len(w.mails) != 2 {
		t.Error("a guest was emailed")
	}
}

// Every bell type has a switch on the account page.
func TestWaitingRingsHaveASwitch(t *testing.T) {
	for _, ty := range []string{waiting.RingGameTomorrow, waiting.RingSheetEmptied, waiting.RingHeroUnready, waiting.RingAsked} {
		if notifyprefs.CategoryForBellType(ty) != notifyprefs.WaitingForYou {
			t.Errorf("%s has no switch", ty)
		}
	}
}

func TestWaitingRequestsLeaveNewsOut(t *testing.T) {
	a := waitingRequests{needs: func(context.Context, string, string) ([]campaigns.NeedsYouItem, error) {
		return []campaigns.NeedsYouItem{{ID: "ai", Rest: "1 request waiting for your answer", URL: "/x", Count: 1}, {ID: "changes", Count: 9}}, nil
	}}
	got, err := a.Requests(context.Background(), "c", "dm")
	if err != nil || len(got) != 1 || got[0].Title != "Your AI asks for a change" {
		t.Errorf("%+v, %v", got, err)
	}
}

// waitingMembersFake: dm owns the campaign, co is a co-Director, devin plays.
type waitingMembersFake struct{ campaigns.CampaignService }

func (waitingMembersFake) GetMember(_ context.Context, _, userID string) (*campaigns.CampaignMember, error) {
	r, ok := map[string]campaigns.Role{"dm": campaigns.RoleOwner, "co": campaigns.RolePlayer, "scribe": campaigns.RoleScribe, "devin": campaigns.RolePlayer}[userID]
	if !ok {
		return nil, apperror.NewNotFound("not a member")
	}
	return &campaigns.CampaignMember{UserID: userID, Role: r}, nil
}
func (waitingMembersFake) IsUserDmGranted(_ context.Context, _, userID string) (bool, error) {
	return userID == "co", nil
}

type waitingNoState struct{ waiting.Repository }

func (waitingNoState) States(context.Context, string) (map[string]map[string]waiting.State, error) {
	return nil, nil
}

// The module's door works out who asks from their membership, whatever role
// the request came with.
func TestWaitingFoundryDoor(t *testing.T) {
	ctx := context.Background()
	w := &waitingWorld{}
	reqs := waitingRequests{needs: func(context.Context, string, string) ([]campaigns.NeedsYouItem, error) {
		return []campaigns.NeedsYouItem{{ID: "ai", Rest: "1 request", Count: 1}}, nil
	}}
	a := &waitingSyncAPI{svc: waiting.NewService(waitingNoState{}, waiting.Sources{Requests: reqs}),
		folk: &waitingPeople{campaigns: waitingMembersFake{}, users: w}}
	for who, want := range map[string]int{"dm": 1, "co": 0, "scribe": -1, "devin": -1, "guest": -1} {
		got, err := a.Lines(ctx, "c", who)
		n := -1
		if err == nil {
			n = got.(map[string]any)["total"].(int)
		}
		if n != want {
			t.Errorf("%s: %d lines (%v), want %d", who, n, err, want)
		}
		if want < 0 && (a.Hide(ctx, "c", who, "request:ai") == nil || a.Remind(ctx, "c", who, "hero:quill") == nil) {
			t.Errorf("%s pressed a button", who)
		}
	}
}
