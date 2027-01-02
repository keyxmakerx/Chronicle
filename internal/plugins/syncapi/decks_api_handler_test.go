package syncapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

type fakeDecks struct {
	called string
	viewer BoardViewer
	move   DeckMove
	count  int
}

func (f *fakeDecks) Hand(_ context.Context, _ string, v BoardViewer) (any, error) {
	f.called, f.viewer = "hand", v
	return map[string]any{"mine": []any{}}, nil
}

func (f *fakeDecks) Screen(_ context.Context, _ string, v BoardViewer) (any, error) {
	f.called, f.viewer = "screen", v
	return map[string]any{"decks": []any{}}, nil
}

func (f *fakeDecks) Draw(_ context.Context, _, _ string, v BoardViewer, in DeckDraw) (any, error) {
	f.called, f.viewer, f.count = "draw", v, in.Count
	return map[string]any{"copyIds": []string{"c1"}}, nil
}

func (f *fakeDecks) Act(_ context.Context, _ string, v BoardViewer, m DeckMove) (any, error) {
	f.called, f.viewer, f.move = "act", v, m
	return map[string]any{"copyIds": []string{m.CopyID}}, nil
}

func (f *fakeDecks) Ask(_ context.Context, _, _ string, v BoardViewer, _, _ string, offer int) (any, error) {
	f.called, f.viewer, f.count = "ask", v, offer
	return map[string]any{"copyIds": []string{}}, nil
}

func (f *fakeDecks) TakeBackAsk(_ context.Context, _, _ string, v BoardViewer, _ string) (any, error) {
	f.called, f.viewer = "take-back-ask", v
	return map[string]any{"copyIds": []string{}}, nil
}

func (f *fakeDecks) Chooser(_ context.Context, _, _ string, v BoardViewer) (any, error) {
	f.called, f.viewer = "chooser", v
	return map[string]any{"cards": []any{}}, nil
}

func (f *fakeDecks) DealCard(_ context.Context, _, _ string, v BoardViewer, _, _, _ string) (any, error) {
	f.called, f.viewer = "deal-card", v
	return map[string]any{"copyIds": []string{}}, nil
}

func (f *fakeDecks) SetSameRoom(_ context.Context, _ string, v BoardViewer, _ bool) error {
	f.called, f.viewer = "room", v
	return nil
}

func (f *fakeDecks) Gather(_ context.Context, _, _ string, v BoardViewer) (any, error) {
	f.called, f.viewer = "gather", v
	return map[string]any{"copyIds": []string{}}, nil
}

func TestDecksAPI(t *testing.T) {
	members := func() *boardCampaigns {
		return &boardCampaigns{
			roles:  map[string]campaigns.Role{"user-1": campaigns.RoleOwner, "jo": campaigns.RolePlayer, "pk": campaigns.RolePlayer},
			grants: map[string]bool{},
		}
	}
	tests := []struct {
		name    string
		keyUser string
		call    string
		query   string
		verb    string
		body    string
		want    int
		reach   string
		asUser  string
		count   int
	}{
		{name: "a player's key cannot read a hand", keyUser: "pk", call: "hand", want: http.StatusForbidden},
		{name: "a player's key cannot act as someone else", keyUser: "pk", call: "act", query: "user=user-1", verb: "deal", want: http.StatusForbidden},
		{name: "the GM reads a player's hand", keyUser: "user-1", call: "hand", query: "user=jo", want: 200, reach: "hand", asUser: "jo"},
		{name: "a stranger's hand is not found", keyUser: "user-1", call: "hand", query: "user=stranger", want: http.StatusNotFound},
		{name: "the GM reads the screen", keyUser: "user-1", call: "screen", want: 200, reach: "screen", asUser: "user-1"},
		{name: "the screen is never read as a player", keyUser: "user-1", call: "screen", query: "user=jo", want: http.StatusBadRequest},
		{name: "a player plays", keyUser: "user-1", call: "act", query: "user=jo", verb: "play", want: 200, reach: "act", asUser: "jo"},
		{name: "a player cannot deal", keyUser: "user-1", call: "act", query: "user=jo", verb: "deal", want: http.StatusNotFound},
		{name: "a player cannot take a card back", keyUser: "user-1", call: "act", query: "user=jo", verb: "take-back", want: http.StatusNotFound},
		{name: "the GM deals", keyUser: "user-1", call: "act", verb: "deal", body: `{"to":"hand","heroId":"h1"}`, want: 200, reach: "act", asUser: "user-1"},
		{name: "an unknown verb", keyUser: "user-1", call: "act", verb: "burn", want: http.StatusNotFound},
		{name: "a player draws one, whatever the count asked", keyUser: "user-1", call: "draw", query: "user=jo", body: `{"heroId":"h1","count":5}`, want: 200, reach: "draw", asUser: "jo", count: 0},
		{name: "the GM asks a player to draw", keyUser: "user-1", call: "ask", body: `{"heroId":"h1","cardId":"k1"}`, want: 200, reach: "ask", asUser: "user-1"},
		{name: "an ask is never made as a player", keyUser: "user-1", call: "ask", query: "user=jo", want: http.StatusBadRequest},
		{name: "a player's key cannot ask", keyUser: "pk", call: "ask", want: http.StatusForbidden},
		{name: "the GM takes an ask back", keyUser: "user-1", call: "take-back-ask", want: 200, reach: "take-back-ask", asUser: "user-1"},
		{name: "a take-back is never made as a player", keyUser: "user-1", call: "take-back-ask", query: "user=jo", want: http.StatusBadRequest},
		{name: "the GM lays three in front of a player", keyUser: "user-1", call: "ask", body: `{"heroId":"h1","offer":3}`, want: 200, reach: "ask", asUser: "user-1", count: 3},
		{name: "the GM turns a card over for everyone", keyUser: "user-1", call: "act", verb: "reveal", want: 200, reach: "act", asUser: "user-1"},
		{name: "a player cannot", keyUser: "user-1", call: "act", query: "user=jo", verb: "reveal", want: http.StatusNotFound},
		{name: "the GM reads a whole deck", keyUser: "user-1", call: "chooser", want: 200, reach: "chooser", asUser: "user-1"},
		{name: "a whole deck is never read as a player", keyUser: "user-1", call: "chooser", query: "user=jo", want: http.StatusBadRequest},
		{name: "a player's key cannot read a whole deck", keyUser: "pk", call: "chooser", want: http.StatusForbidden},
		{name: "the GM gives a chosen card", keyUser: "user-1", call: "deal-card", body: `{"cardId":"k1","to":"me"}`, want: 200, reach: "deal-card", asUser: "user-1"},
		{name: "a chosen card is never given as a player", keyUser: "user-1", call: "deal-card", query: "user=jo", want: http.StatusBadRequest},
		{name: "a player peeks at their own card", keyUser: "user-1", call: "act", query: "user=jo", verb: "peek", want: 200, reach: "act", asUser: "jo"},
		{name: "the GM does not peek", keyUser: "user-1", call: "act", verb: "peek", want: http.StatusNotFound},
		{name: "the GM says everyone is in one room", keyUser: "user-1", call: "room", body: `{"sameRoom":true}`, want: http.StatusNoContent, reach: "room", asUser: "user-1"},
		{name: "a player does not", keyUser: "user-1", call: "room", query: "user=jo", want: http.StatusBadRequest},
		{name: "the GM takes them all back", keyUser: "user-1", call: "gather", want: 200, reach: "gather", asUser: "user-1"},
		{name: "never as a player", keyUser: "user-1", call: "gather", query: "user=jo", want: http.StatusBadRequest},
		{name: "the GM draws three", keyUser: "user-1", call: "draw", body: `{"count":3}`, want: 200, reach: "draw", asUser: "user-1", count: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeDecks{}
			h := NewDecksAPIHandler(svc, members())
			method := http.MethodPost
			if tt.call == "hand" || tt.call == "screen" || tt.call == "chooser" {
				method = http.MethodGet
			}
			body := tt.body
			if body == "" && method == http.MethodPost {
				body = "{}"
			}
			c, rec := dmScreenContext(method, body, 1, "deckID", "d1", "copyID", "c9", "verb", tt.verb)
			GetAPIKey(c).UserID = tt.keyUser
			c.Request().URL.RawQuery = tt.query
			var err error
			switch tt.call {
			case "hand":
				err = h.Hand(c)
			case "screen":
				err = h.Screen(c)
			case "draw":
				err = h.Draw(c)
			case "ask":
				err = h.Ask(c)
			case "take-back-ask":
				err = h.TakeBackAsk(c)
			case "chooser":
				err = h.Chooser(c)
			case "deal-card":
				err = h.DealCard(c)
			case "room":
				err = h.SetSameRoom(c)
			case "gather":
				err = h.Gather(c)
			default:
				err = h.Act(c)
			}
			got := rec.Code
			if err != nil {
				got = dmStatusOf(t, err)
			}
			if got != tt.want {
				t.Fatalf("status %d, want %d", got, tt.want)
			}
			if svc.called != tt.reach {
				t.Fatalf("reached %q, want %q", svc.called, tt.reach)
			}
			if tt.reach == "" {
				return
			}
			if svc.viewer.UserID != tt.asUser {
				t.Errorf("ran as %q, want %q", svc.viewer.UserID, tt.asUser)
			}
			if (tt.reach == "draw" || tt.reach == "ask") && svc.count != tt.count {
				t.Errorf("count %d, want %d", svc.count, tt.count)
			}
			if tt.reach == "act" && (svc.move.DeckID != "d1" || svc.move.CopyID != "c9" || svc.move.Verb != tt.verb) {
				t.Errorf("move = %+v", svc.move)
			}
		})
	}
}
