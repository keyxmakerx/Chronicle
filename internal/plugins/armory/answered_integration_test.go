package armory

import (
	"context"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/plugins/campaigns"
)

// A player's answered requests are read for that player alone, newest first,
// and a move nobody had to answer is not one of them.
func TestAnsweredReaderIntegration(t *testing.T) {
	db := newStashScratchDB(t)
	ctx := context.Background()
	camp := seedStashCampaign(t, db)
	shop := seedStashEntity(t, db, camp, "The Gilded Anchor")
	buyer := seedStashEntity(t, db, camp, "Thorin")
	rope := seedStashEntity(t, db, camp, "Rope (50 ft)")
	buys := NewPurchaseRequestRepository(db)
	moves := NewStashRepository(db)
	since := time.Now().UTC().Add(-time.Hour)

	basket := func(user string) int64 {
		r := &PurchaseRequest{CampaignID: camp, ShopEntityID: shop, BuyerEntityID: buyer, RequestedBy: user, QuotedTotal: 100, QuotedCurrency: "gp",
			Basket: []BuyItemInput{{RelationID: 1, Quantity: 1}}}
		if err := buys.Insert(ctx, r); err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	declined, waiting, others := basket("u1"), basket("u1"), basket("u2")
	if ok, err := buys.Settle(ctx, camp, declined, PurchasePending, PurchaseDeclined, "", "gm"); err != nil || !ok {
		t.Fatalf("settle: %v %v", ok, err)
	}
	if ok, err := buys.Settle(ctx, camp, others, PurchasePending, PurchaseApplied, "", "gm"); err != nil || !ok {
		t.Fatalf("settle: %v %v", ok, err)
	}
	_ = waiting

	move := func(status, decidedBy string) int64 {
		m := &Move{CampaignID: camp, Kind: MoveKindItem, ItemEntityID: rope, Quantity: 1,
			From: Endpoint{Kind: EndpointCharacter, ID: buyer}, To: Endpoint{Kind: EndpointCharacter, ID: buyer},
			Status: status, RequestedBy: "u1", DecidedBy: decidedBy}
		if err := moves.InsertMove(ctx, m); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	asked := move(MovePending, "")
	time.Sleep(1100 * time.Millisecond) // TIMESTAMP is to the second: the move is answered later
	if ok, err := moves.SettleMove(ctx, camp, asked, MoveApplied, "", "gm"); err != nil || !ok {
		t.Fatalf("settle move: %v %v", ok, err)
	}
	move(MoveApplied, "u1") // made without asking

	got, err := NewAnsweredReader(db).AnsweredSince(ctx, camp, "u1", since, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].What != "Rope (50 ft)" || got[0].Status != MoveApplied || got[1].What != "The Gilded Anchor" || got[1].Status != MoveDeclined {
		t.Fatalf("answered = %+v", got)
	}
	// The owner's Needs you counts what still waits: the one basket.
	f, err := NewDeskProvider(db, nil).Facts(ctx, campaigns.DeskRequest{CampaignID: camp})
	if err != nil || f.Armory == nil || f.Armory.Buys != 1 || f.Armory.Moves != 0 {
		t.Errorf("desk facts = %+v, %v", f.Armory, err)
	}
	off, _ := NewDeskProvider(db, func(context.Context, string) bool { return false }).Facts(ctx, campaigns.DeskRequest{CampaignID: camp})
	if off.Armory != nil {
		t.Errorf("an Armory switched off still counted: %+v", off.Armory)
	}
	if none, _ := NewAnsweredReader(db).AnsweredSince(ctx, camp, "u1", time.Now().UTC().Add(time.Minute), 10); len(none) != 0 {
		t.Errorf("nothing was answered after now: %+v", none)
	}
}
