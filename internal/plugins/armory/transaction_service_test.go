package armory

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
)

// --- Mocks ---

type mockTransactionRepo struct {
	createFn         func(ctx context.Context, tx *Transaction) error
	listByCampaignFn func(ctx context.Context, campaignID string, opts TransactionListOptions) ([]Transaction, int, error)
	listByShopFn     func(ctx context.Context, campaignID, shopEntityID string, opts TransactionListOptions) ([]Transaction, int, error)
	listByBuyerFn    func(ctx context.Context, buyerEntityID string, opts TransactionListOptions) ([]Transaction, int, error)
}

func (m *mockTransactionRepo) Create(ctx context.Context, tx *Transaction) error {
	if m.createFn != nil {
		return m.createFn(ctx, tx)
	}
	tx.ID = 1
	return nil
}

func (m *mockTransactionRepo) ListByCampaign(ctx context.Context, campaignID string, opts TransactionListOptions) ([]Transaction, int, error) {
	if m.listByCampaignFn != nil {
		return m.listByCampaignFn(ctx, campaignID, opts)
	}
	return nil, 0, nil
}

func (m *mockTransactionRepo) ListByShop(ctx context.Context, campaignID, shopEntityID string, opts TransactionListOptions) ([]Transaction, int, error) {
	if m.listByShopFn != nil {
		return m.listByShopFn(ctx, campaignID, shopEntityID, opts)
	}
	return nil, 0, nil
}

func (m *mockTransactionRepo) ListByBuyer(ctx context.Context, buyerEntityID string, opts TransactionListOptions) ([]Transaction, int, error) {
	if m.listByBuyerFn != nil {
		return m.listByBuyerFn(ctx, buyerEntityID, opts)
	}
	return nil, 0, nil
}

type mockRelationFinder struct {
	getByIDFn func(ctx context.Context, id int) (*RelationInfo, error)
}

func (m *mockRelationFinder) GetByID(ctx context.Context, id int) (*RelationInfo, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

type mockMetadataUpdater struct {
	updateFn func(ctx context.Context, id int, metadata json.RawMessage) error
	// ifFn, when set, decides the conditional write; otherwise it always
	// lands and is reported through updateFn.
	ifFn func(ctx context.Context, id int, expected, metadata json.RawMessage) (bool, error)
}

func (m *mockMetadataUpdater) UpdateMetadataIf(ctx context.Context, id int, expected, metadata json.RawMessage) (bool, error) {
	if m.ifFn != nil {
		return m.ifFn(ctx, id, expected, metadata)
	}
	return true, m.UpdateMetadata(ctx, id, metadata)
}

func (m *mockMetadataUpdater) UpdateMetadata(ctx context.Context, id int, metadata json.RawMessage) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, metadata)
	}
	return nil
}

type mockBuyerAccess struct {
	canFn func(ctx context.Context, entityID, userID string, role int) (bool, error)
}

func (m *mockBuyerAccess) CanUserActAsBuyer(ctx context.Context, _, entityID, userID string, role int) (bool, error) {
	if m.canFn != nil {
		return m.canFn(ctx, entityID, userID, role)
	}
	return true, nil
}

// --- Tests ---

func TestPurchase_Success(t *testing.T) {
	repo := &mockTransactionRepo{}
	svc := NewTransactionService(repo)
	result, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, CreateTransactionInput{
		ShopEntityID: "shop-1",
		ItemEntityID: "item-1",
		Quantity:     1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Transaction.Currency != "gp" {
		t.Errorf("currency = %q, want %q", result.Transaction.Currency, "gp")
	}
	if result.Transaction.TransactionType != TxPurchase {
		t.Errorf("type = %q, want %q", result.Transaction.TransactionType, TxPurchase)
	}
}

func TestPurchase_ZeroQuantity(t *testing.T) {
	svc := NewTransactionService(&mockTransactionRepo{})
	_, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, CreateTransactionInput{
		ShopEntityID: "shop-1",
		ItemEntityID: "item-1",
		Quantity:     0,
	})
	if err == nil {
		t.Error("expected error for zero quantity")
	}
}

func TestPurchase_MissingEntityIDs(t *testing.T) {
	svc := NewTransactionService(&mockTransactionRepo{})
	_, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, CreateTransactionInput{
		Quantity: 1,
	})
	if err == nil {
		t.Error("expected error for missing entity IDs")
	}
}

func TestPurchase_InsufficientStock(t *testing.T) {
	svc := NewTransactionService(&mockTransactionRepo{})
	svc.SetRelationFinder(&mockRelationFinder{
		getByIDFn: func(_ context.Context, _ int) (*RelationInfo, error) {
			meta := json.RawMessage(`{"quantity":2}`)
			return &RelationInfo{ID: 1, CampaignID: "camp-1", SourceEntityID: "shop-1", TargetEntityID: "item-1", Metadata: meta}, nil
		},
	})
	_, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, CreateTransactionInput{
		ShopEntityID: "shop-1",
		ItemEntityID: "item-1",
		RelationID:   1,
		Quantity:     5,
	})
	if err == nil {
		t.Error("expected insufficient stock error")
	}
}

func TestPurchase_StockDecrement(t *testing.T) {
	var updatedMeta json.RawMessage
	svc := NewTransactionService(&mockTransactionRepo{})
	svc.SetRelationFinder(&mockRelationFinder{
		getByIDFn: func(_ context.Context, _ int) (*RelationInfo, error) {
			meta := json.RawMessage(`{"quantity":10}`)
			return &RelationInfo{ID: 1, CampaignID: "camp-1", SourceEntityID: "shop-1", TargetEntityID: "item-1", Metadata: meta}, nil
		},
	})
	svc.SetRelationMetadataUpdater(&mockMetadataUpdater{
		updateFn: func(_ context.Context, _ int, meta json.RawMessage) error {
			updatedMeta = meta
			return nil
		},
	})
	result, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, CreateTransactionInput{
		ShopEntityID: "shop-1",
		ItemEntityID: "item-1",
		RelationID:   1,
		Quantity:     3,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StockRemaining != 7 {
		t.Errorf("stock remaining = %d, want 7", result.StockRemaining)
	}
	// Verify updated metadata.
	if m := parseShopMeta(updatedMeta); m.Quantity != 7 {
		t.Errorf("metadata quantity = %d, want 7", m.Quantity)
	}
}

func TestPurchase_WrongCampaign(t *testing.T) {
	svc := NewTransactionService(&mockTransactionRepo{})
	svc.SetRelationFinder(&mockRelationFinder{
		getByIDFn: func(_ context.Context, _ int) (*RelationInfo, error) {
			return &RelationInfo{ID: 1, CampaignID: "camp-other"}, nil
		},
	})
	_, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, CreateTransactionInput{
		ShopEntityID: "shop-1",
		ItemEntityID: "item-1",
		RelationID:   1,
		Quantity:     1,
	})
	if err == nil {
		t.Error("expected IDOR error for wrong campaign")
	}
}

func TestCreateTransaction_Success(t *testing.T) {
	svc := NewTransactionService(&mockTransactionRepo{})
	tx, err := svc.CreateTransaction(context.Background(), "camp-1", "user-1", CreateTransactionInput{
		TransactionType: TxGift,
		ShopEntityID:    "shop-1",
		ItemEntityID:    "item-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tx.Currency != "gp" {
		t.Errorf("currency = %q, want default %q", tx.Currency, "gp")
	}
	if tx.Quantity != 1 {
		t.Errorf("quantity = %d, want default 1", tx.Quantity)
	}
}

func TestCreateTransaction_MissingType(t *testing.T) {
	svc := NewTransactionService(&mockTransactionRepo{})
	_, err := svc.CreateTransaction(context.Background(), "camp-1", "user-1", CreateTransactionInput{})
	if err == nil {
		t.Error("expected error for missing transaction type")
	}
}

func TestCreateTransaction_RepoError(t *testing.T) {
	repo := &mockTransactionRepo{
		createFn: func(_ context.Context, _ *Transaction) error {
			return errors.New("db error")
		},
	}
	svc := NewTransactionService(repo)
	_, err := svc.CreateTransaction(context.Background(), "camp-1", "user-1", CreateTransactionInput{
		TransactionType: TxGift,
	})
	if err == nil {
		t.Error("expected repo error to propagate")
	}
}

func TestListTransactions(t *testing.T) {
	repo := &mockTransactionRepo{
		listByCampaignFn: func(_ context.Context, _ string, _ TransactionListOptions) ([]Transaction, int, error) {
			return []Transaction{{ID: 1}}, 1, nil
		},
	}
	svc := NewTransactionService(repo)
	txs, total, err := svc.ListTransactions(context.Background(), "camp-1", DefaultTransactionListOptions())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 || len(txs) != 1 {
		t.Errorf("expected 1 transaction, got %d (total=%d)", len(txs), total)
	}
}

// TestListShopTransactions_CampaignScoped pins SEC-IDOR-3: the shop-transactions
// list is scoped to the caller's campaign. The repo mock models the DB campaign
// predicate (rows live only under camp-1); a caller scoped to camp-2 asking for
// camp-1's shop id gets nothing, while the legitimate camp-1 caller gets the row.
func TestListShopTransactions_CampaignScoped(t *testing.T) {
	var seenCampaign string
	repo := &mockTransactionRepo{
		listByShopFn: func(_ context.Context, campaignID, shopEntityID string, _ TransactionListOptions) ([]Transaction, int, error) {
			seenCampaign = campaignID
			if campaignID == "camp-1" && shopEntityID == "shop-1" {
				return []Transaction{{ID: 1, CampaignID: "camp-1", ShopEntityID: "shop-1"}}, 1, nil
			}
			return nil, 0, nil // campaign predicate matches nothing cross-tenant
		},
	}
	svc := NewTransactionService(repo)

	// Legit: the owning campaign sees the shop's transactions.
	txs, total, err := svc.ListShopTransactions(context.Background(), "camp-1", "shop-1", DefaultTransactionListOptions())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 || len(txs) != 1 {
		t.Fatalf("owning campaign should see 1 transaction, got %d (total=%d)", len(txs), total)
	}

	// IDOR: a caller in another campaign asking for camp-1's shop id gets nothing.
	txs, total, err = svc.ListShopTransactions(context.Background(), "camp-2", "shop-1", DefaultTransactionListOptions())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 0 || len(txs) != 0 {
		t.Errorf("cross-campaign shop id must leak no transactions, got %d (total=%d)", len(txs), total)
	}
	// The service must thread the caller's campaign to the repo — the seam the
	// DB campaign predicate depends on.
	if seenCampaign != "camp-2" {
		t.Errorf("service must pass the caller's campaign to the repo; got %q", seenCampaign)
	}
}

func TestParseShopMeta(t *testing.T) {
	tests := []struct {
		name     string
		input    json.RawMessage
		expected int // quantity
	}{
		{"with quantity", json.RawMessage(`{"quantity":5}`), 5},
		{"absent is unlimited", json.RawMessage(`{}`), -1},
		{"null is unlimited", json.RawMessage(`{"quantity":null}`), -1},
		{"zero is sold out, not unlimited", json.RawMessage(`{"quantity":0}`), 0},
		{"explicit unlimited", json.RawMessage(`{"quantity":-1}`), -1},
		{"legacy unlimited flag", json.RawMessage(`{"quantity":0,"unlimited":true}`), -1},
		{"numeric price alongside", json.RawMessage(`{"price":15,"quantity":3}`), 3},
		{"nil input", nil, -1},
		{"invalid json", json.RawMessage(`{bad`), -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := parseShopMeta(tt.input)
			if m.Quantity != tt.expected {
				t.Errorf("quantity = %d, want %d", m.Quantity, tt.expected)
			}
		})
	}
}

// TestPurchase_BuyerAccessAllowed pins the happy path for the buyer
// cross-check: when the access checker returns true, Purchase succeeds and
// the transaction record carries the buyer entity ID through unchanged.
func TestPurchase_BuyerAccessAllowed(t *testing.T) {
	var checkedID, checkedUser string
	svc := NewTransactionService(&mockTransactionRepo{})
	svc.SetBuyerAccessChecker(&mockBuyerAccess{
		canFn: func(_ context.Context, entityID, userID string, _ int) (bool, error) {
			checkedID = entityID
			checkedUser = userID
			return true, nil
		},
	})
	result, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, CreateTransactionInput{
		ShopEntityID:  "shop-1",
		ItemEntityID:  "item-1",
		BuyerEntityID: "buyer-1",
		Quantity:      1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if checkedID != "buyer-1" {
		t.Errorf("checker called with entityID=%q, want %q", checkedID, "buyer-1")
	}
	if checkedUser != "user-1" {
		t.Errorf("checker called with userID=%q, want %q", checkedUser, "user-1")
	}
	if result.Transaction.BuyerEntityID == nil || *result.Transaction.BuyerEntityID != "buyer-1" {
		t.Errorf("transaction did not preserve buyer entity ID")
	}
}

// TestPurchase_BuyerAccessDenied pins the spoofing-defence path: the
// transaction service must reject Purchase when the access checker says
// no, without writing a transaction or decrementing stock.
func TestPurchase_BuyerAccessDenied(t *testing.T) {
	createCalled := false
	repo := &mockTransactionRepo{createFn: func(_ context.Context, _ *Transaction) error {
		createCalled = true
		return nil
	}}
	stockUpdated := false
	svc := NewTransactionService(repo)
	svc.SetRelationFinder(&mockRelationFinder{
		getByIDFn: func(_ context.Context, _ int) (*RelationInfo, error) {
			meta := json.RawMessage(`{"quantity":5}`)
			return &RelationInfo{ID: 1, CampaignID: "camp-1", SourceEntityID: "shop-1", TargetEntityID: "item-1", Metadata: meta}, nil
		},
	})
	svc.SetRelationMetadataUpdater(&mockMetadataUpdater{
		updateFn: func(_ context.Context, _ int, _ json.RawMessage) error {
			stockUpdated = true
			return nil
		},
	})
	svc.SetBuyerAccessChecker(&mockBuyerAccess{
		canFn: func(_ context.Context, _, _ string, _ int) (bool, error) {
			return false, nil
		},
	})

	_, err := svc.Purchase(context.Background(), "camp-1", "user-attacker", 1, CreateTransactionInput{
		ShopEntityID:  "shop-1",
		ItemEntityID:  "item-1",
		BuyerEntityID: "victim-character",
		RelationID:    1,
		Quantity:      1,
	})
	if err == nil {
		t.Fatal("expected forbidden error for buyer the user cannot act as")
	}
	if createCalled {
		t.Error("transaction was created despite access denial")
	}
	// NOTE: stock-decrement happens BEFORE the buyer check today only because
	// stock is keyed off the relation, not the buyer. The buyer check is
	// the first thing executed in Purchase(), so stock must NOT be touched.
	if stockUpdated {
		t.Error("shop stock was decremented despite access denial")
	}
}

// TestPurchase_BuyerAccessSkippedWhenNoBuyer pins that the cross-check is
// only invoked when a buyer entity is named — purchases without a buyer
// (e.g. GM-mediated cash sale) must not trip the check.
func TestPurchase_BuyerAccessSkippedWhenNoBuyer(t *testing.T) {
	checkerCalled := false
	svc := NewTransactionService(&mockTransactionRepo{})
	svc.SetBuyerAccessChecker(&mockBuyerAccess{
		canFn: func(_ context.Context, _, _ string, _ int) (bool, error) {
			checkerCalled = true
			return false, nil // would fail if invoked
		},
	})

	_, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, CreateTransactionInput{
		ShopEntityID: "shop-1",
		ItemEntityID: "item-1",
		// BuyerEntityID intentionally empty.
		Quantity: 1,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if checkerCalled {
		t.Error("access checker was invoked for a no-buyer purchase")
	}
}

// shopRelation builds a finder returning shop-1's listing of item-1 with the
// given metadata.
func shopRelation(meta string) *mockRelationFinder {
	return &mockRelationFinder{getByIDFn: func(_ context.Context, _ int) (*RelationInfo, error) {
		return &RelationInfo{ID: 1, CampaignID: "camp-1", SourceEntityID: "shop-1", TargetEntityID: "item-1", Metadata: json.RawMessage(meta)}, nil
	}}
}

func buyOne() CreateTransactionInput {
	return CreateTransactionInput{ShopEntityID: "shop-1", ItemEntityID: "item-1", RelationID: 1, Quantity: 1}
}

// TestPurchase_KeepsOtherMetadata pins that a purchase rewrites only the
// quantity: the shop widget's price and stock flag must survive it.
func TestPurchase_KeepsOtherMetadata(t *testing.T) {
	var updated json.RawMessage
	svc := NewTransactionService(&mockTransactionRepo{})
	svc.SetRelationFinder(shopRelation(`{"price":15,"quantity":2,"in_stock":true,"custom":"x"}`))
	svc.SetRelationMetadataUpdater(&mockMetadataUpdater{updateFn: func(_ context.Context, _ int, m json.RawMessage) error {
		updated = m
		return nil
	}})
	if _, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, buyOne()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(updated, &got); err != nil {
		t.Fatalf("bad metadata: %v", err)
	}
	want := map[string]any{"price": float64(15), "quantity": float64(1), "in_stock": true, "custom": "x"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v (full: %s)", k, got[k], v, updated)
		}
	}
}

// TestPurchase_StockRules pins which listings can be bought: sold-out (0)
// and out-of-stock items refuse, and a relation that isn't this shop's
// listing of this item is not found.
func TestPurchase_StockRules(t *testing.T) {
	tests := []struct {
		name    string
		rel     *RelationInfo
		wantErr bool
	}{
		{"last unit sells", &RelationInfo{SourceEntityID: "shop-1", TargetEntityID: "item-1", Metadata: json.RawMessage(`{"quantity":1}`)}, false},
		{"sold out refuses", &RelationInfo{SourceEntityID: "shop-1", TargetEntityID: "item-1", Metadata: json.RawMessage(`{"quantity":0}`)}, true},
		{"unlimited sells", &RelationInfo{SourceEntityID: "shop-1", TargetEntityID: "item-1", Metadata: json.RawMessage(`{"quantity":null}`)}, false},
		{"marked out of stock refuses", &RelationInfo{SourceEntityID: "shop-1", TargetEntityID: "item-1", Metadata: json.RawMessage(`{"in_stock":false}`)}, true},
		{"other shop's relation refuses", &RelationInfo{SourceEntityID: "shop-2", TargetEntityID: "item-1", Metadata: json.RawMessage(`{"quantity":5}`)}, true},
		{"other item's relation refuses", &RelationInfo{SourceEntityID: "shop-1", TargetEntityID: "item-2", Metadata: json.RawMessage(`{"quantity":5}`)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.rel.ID, tt.rel.CampaignID = 1, "camp-1"
			updated := false
			svc := NewTransactionService(&mockTransactionRepo{})
			svc.SetRelationFinder(&mockRelationFinder{getByIDFn: func(_ context.Context, _ int) (*RelationInfo, error) { return tt.rel, nil }})
			svc.SetRelationMetadataUpdater(&mockMetadataUpdater{updateFn: func(_ context.Context, _ int, _ json.RawMessage) error {
				updated = true
				return nil
			}})
			_, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, buyOne())
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && updated {
				t.Error("stock was rewritten on a refused purchase")
			}
		})
	}
}

// TestPurchase_ChargesListedPrice pins that the transaction records the
// shop's listed price, whatever the client claims, and that a purchase
// naming no listing is refused.
func TestPurchase_ChargesListedPrice(t *testing.T) {
	var got *Transaction
	svc := NewTransactionService(&mockTransactionRepo{createFn: func(_ context.Context, tx *Transaction) error {
		got = tx
		return nil
	}})
	svc.SetRelationFinder(shopRelation(`{"price":15,"currency":"sp","quantity":null}`))
	in := buyOne()
	in.Quantity = 2
	in.PriceNumeric, in.PricePaid, in.Currency = 0, "0 gp", "gp"
	if _, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, in); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.PriceNumeric == nil || *got.PriceNumeric != 30 || got.Currency != "sp" || got.PricePaid == nil || *got.PricePaid != "30 sp" {
		t.Errorf("recorded %v %q %v, want 30 sp", got.PriceNumeric, got.Currency, got.PricePaid)
	}

	in = buyOne()
	in.RelationID = 0
	if _, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, in); err == nil {
		t.Error("a purchase naming no shop listing must be refused")
	}
}

// TestPurchase_LastUnitRace pins that a purchase whose stock write loses to
// another buyer re-reads the listing: here the other buyer took the last
// unit, so this purchase must be refused, not oversold.
func TestPurchase_LastUnitRace(t *testing.T) {
	stored := json.RawMessage(`{"price":5,"quantity":1}`)
	reads := 0
	svc := NewTransactionService(&mockTransactionRepo{})
	svc.SetRelationFinder(&mockRelationFinder{getByIDFn: func(_ context.Context, _ int) (*RelationInfo, error) {
		reads++
		return &RelationInfo{ID: 1, CampaignID: "camp-1", SourceEntityID: "shop-1", TargetEntityID: "item-1", Metadata: stored}, nil
	}})
	svc.SetRelationMetadataUpdater(&mockMetadataUpdater{ifFn: func(_ context.Context, _ int, expected, m json.RawMessage) (bool, error) {
		if reads == 1 {
			// Another buyer's write lands between this read and this write.
			stored = json.RawMessage(`{"price":5,"quantity":0}`)
		}
		if string(expected) != string(stored) {
			return false, nil
		}
		stored = m
		return true, nil
	}})
	if _, err := svc.Purchase(context.Background(), "camp-1", "user-1", 1, buyOne()); err == nil {
		t.Fatal("the last unit was sold twice")
	}
	if reads != 2 {
		t.Errorf("reads = %d, want 2 (one retry after the lost write)", reads)
	}
}

type mockEntityCampaign struct{ in map[string]bool }

func (m mockEntityCampaign) EntityBelongsToCampaign(_ context.Context, entityID, _ string) (bool, error) {
	return m.in[entityID], nil
}

// A manual transaction names only this campaign's pages; nothing is written
// otherwise.
func TestCreateTransaction_RefusesPagesFromAnotherCampaign(t *testing.T) {
	for _, tc := range []struct {
		name    string
		in      CreateTransactionInput
		wantErr bool
	}{
		{"all in campaign", CreateTransactionInput{TransactionType: TxGift, ShopEntityID: "shop", ItemEntityID: "item", BuyerEntityID: "buyer"}, false},
		{"foreign shop", CreateTransactionInput{TransactionType: TxGift, ShopEntityID: "other-shop", ItemEntityID: "item"}, true},
		{"foreign item", CreateTransactionInput{TransactionType: TxGift, ShopEntityID: "shop", ItemEntityID: "other-item"}, true},
		{"foreign buyer", CreateTransactionInput{TransactionType: TxGift, ShopEntityID: "shop", ItemEntityID: "item", BuyerEntityID: "other-buyer"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wrote := false
			svc := NewTransactionService(&mockTransactionRepo{createFn: func(context.Context, *Transaction) error { wrote = true; return nil }})
			svc.SetEntityCampaignChecker(mockEntityCampaign{in: map[string]bool{"shop": true, "item": true, "buyer": true}})
			_, err := svc.CreateTransaction(context.Background(), "camp-1", "u", tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if tc.wantErr && wrote {
				t.Error("a refused transaction was written")
			}
		})
	}
}

// The name joins stay inside the transaction's own campaign, so a page id from
// elsewhere never gets its name displayed.
func TestTxFromJoins_ScopedToCampaign(t *testing.T) {
	for _, alias := range []string{"es", "ei", "eb"} {
		if !strings.Contains(txFromJoins, alias+".campaign_id = t.campaign_id") {
			t.Errorf("join %s is not scoped to the transaction's campaign:\n%s", alias, txFromJoins)
		}
	}
}

// TestCreateTransaction_RefusesWhatTheColumnsCannotHold pins that a manual
// transaction too large for its columns is a 400 before the insert, never a
// failed insert answered as a server error.
func TestCreateTransaction_RefusesWhatTheColumnsCannotHold(t *testing.T) {
	cases := []struct {
		name string
		in   CreateTransactionInput
		ok   bool
	}{
		{"quantity past the cap", CreateTransactionInput{Quantity: 3_000_000_000}, false},
		{"price past DECIMAL(12,2)", CreateTransactionInput{PriceNumeric: 1e300}, false},
		{"negative price past DECIMAL(12,2)", CreateTransactionInput{PriceNumeric: -1e11}, false},
		{"notes past TEXT", CreateTransactionInput{Notes: strings.Repeat("x", 65536)}, false},
		{"largest allowed", CreateTransactionInput{Quantity: maxMoveQuantity, PriceNumeric: maxTxPrice, Notes: strings.Repeat("x", 65535)}, true},
	}
	for _, tc := range cases {
		inserted := false
		svc := NewTransactionService(&mockTransactionRepo{createFn: func(context.Context, *Transaction) error { inserted = true; return nil }})
		tc.in.TransactionType, tc.in.ShopEntityID, tc.in.ItemEntityID = TxGift, "shop-1", "item-1"
		_, err := svc.CreateTransaction(context.Background(), "camp-1", "user-1", tc.in)
		if tc.ok {
			if err != nil || !inserted {
				t.Errorf("%s: err = %v, inserted = %v; want it recorded", tc.name, err, inserted)
			}
			continue
		}
		if apperror.SafeCode(err) != 400 || inserted {
			t.Errorf("%s: err = %v, inserted = %v; want a 400 and no insert", tc.name, err, inserted)
		}
	}
}
