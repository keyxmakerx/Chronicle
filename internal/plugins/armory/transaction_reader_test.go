package armory

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

func readerFixture() []Transaction {
	buyer := "buyer-1"
	return []Transaction{
		{ID: 1, ShopEntityID: "shop-pub", ItemEntityID: "item-pub", BuyerEntityID: &buyer, ShopName: "Open Shop", ItemName: "Sword", BuyerName: "Ann"},
		{ID: 2, ShopEntityID: "shop-priv", ItemEntityID: "item-priv", ShopName: "Secret Shop", ItemName: "Wand"},
	}
}

// Rows whose shop or item the viewer cannot see are dropped, the buyer's name
// and id are cleared when they cannot see the buyer, and Owners see everything.
func TestTransactionReader_ListTransactions_Redaction(t *testing.T) {
	tests := []struct {
		name      string
		role      int
		vis       EntityVisibilityFilter
		wantIDs   []int
		wantRow1  [3]string // shop, item, buyer names of the first kept row
		wantBuyer bool      // first kept row still carries its buyer id
	}{
		{"owner sees all", permissions.RoleOwner, nil, []int{1, 2}, [3]string{"Open Shop", "Sword", "Ann"}, true},
		{"player partial", permissions.RolePlayer,
			&mockVisibilityFilter{viewable: map[string]bool{"shop-pub": true, "item-pub": true}},
			[]int{1}, [3]string{"Open Shop", "Sword", ""}, false},
		{"player all visible", permissions.RolePlayer,
			&mockVisibilityFilter{viewable: map[string]bool{"shop-pub": true, "item-pub": true, "buyer-1": true, "shop-priv": true, "item-priv": true}},
			[]int{1, 2}, [3]string{"Open Shop", "Sword", "Ann"}, true},
		{"visible shop, hidden item drops the row", permissions.RolePlayer,
			&mockVisibilityFilter{viewable: map[string]bool{"shop-pub": true, "shop-priv": true, "item-pub": true}},
			[]int{1}, [3]string{"Open Shop", "Sword", ""}, false},
		{"no filter fails closed", permissions.RolePlayer, nil, nil, [3]string{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockTransactionRepo{listByCampaignFn: func(context.Context, string, TransactionListOptions) ([]Transaction, int, error) {
				return readerFixture(), 2, nil
			}}
			r := NewTransactionReader(NewTransactionService(repo), tc.vis)
			txs, total, err := r.ListTransactions(context.Background(), "camp", tc.role, "u1", DefaultTransactionListOptions())
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if total != len(tc.wantIDs) || len(txs) != len(tc.wantIDs) {
				t.Fatalf("total=%d rows=%d, want %d", total, len(txs), len(tc.wantIDs))
			}
			for i, id := range tc.wantIDs {
				if txs[i].ID != id {
					t.Errorf("row %d id = %d, want %d", i, txs[i].ID, id)
				}
			}
			if len(txs) == 0 {
				return
			}
			if got := [3]string{txs[0].ShopName, txs[0].ItemName, txs[0].BuyerName}; got != tc.wantRow1 {
				t.Errorf("row1 names = %v, want %v", got, tc.wantRow1)
			}
			if (txs[0].BuyerEntityID != nil) != tc.wantBuyer {
				t.Errorf("buyer id present = %v, want %v", txs[0].BuyerEntityID != nil, tc.wantBuyer)
			}
		})
	}
}

// The Director's note is for Owners only, on both ledger routes.
func TestTransactionReader_NotesAreOwnerOnly(t *testing.T) {
	note := "gift from the vault"
	rows := func() []Transaction {
		return []Transaction{{ID: 1, ShopEntityID: "shop-pub", ItemEntityID: "item-pub", Notes: &note}}
	}
	vis := &mockVisibilityFilter{viewable: map[string]bool{"shop-pub": true, "item-pub": true}}
	repo := &mockTransactionRepo{
		listByCampaignFn: func(context.Context, string, TransactionListOptions) ([]Transaction, int, error) {
			return rows(), 1, nil
		},
		listByShopFn: func(context.Context, string, string, TransactionListOptions) ([]Transaction, int, error) {
			return rows(), 1, nil
		},
	}
	for _, tc := range []struct {
		name     string
		role     int
		wantNote bool
	}{
		{"player", permissions.RolePlayer, false},
		{"scribe", permissions.RoleScribe, false},
		{"owner", permissions.RoleOwner, true},
	} {
		r := NewTransactionReader(NewTransactionService(repo), vis)
		campaign, _, err := r.ListTransactions(context.Background(), "camp", tc.role, "u", DefaultTransactionListOptions())
		if err != nil {
			t.Fatal(err)
		}
		shop, _, err := r.ListShopTransactions(context.Background(), "camp", "shop-pub", tc.role, "u", DefaultTransactionListOptions())
		if err != nil {
			t.Fatal(err)
		}
		for name, got := range map[string][]Transaction{"campaign": campaign, "shop": shop} {
			if len(got) != 1 || (got[0].Notes != nil) != tc.wantNote {
				t.Errorf("%s/%s: notes present = %v, want %v", tc.name, name, len(got) == 1 && got[0].Notes != nil, tc.wantNote)
			}
		}
	}
}

// A filter naming a page the viewer cannot see answers not found and reads nothing.
func TestTransactionReader_ListTransactions_HiddenFilterIsNotFound(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts TransactionListOptions
	}{
		{"shop", TransactionListOptions{Page: 1, PerPage: 20, ShopEntityID: "shop-priv"}},
		{"item", TransactionListOptions{Page: 1, PerPage: 20, ItemEntityID: "item-priv"}},
		{"buyer", TransactionListOptions{Page: 1, PerPage: 20, BuyerEntityID: "buyer-priv"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			read := false
			repo := &mockTransactionRepo{listByCampaignFn: func(context.Context, string, TransactionListOptions) ([]Transaction, int, error) {
				read = true
				return nil, 0, nil
			}}
			r := NewTransactionReader(NewTransactionService(repo), &mockVisibilityFilter{viewable: map[string]bool{"shop-pub": true}})
			_, _, err := r.ListTransactions(context.Background(), "camp", permissions.RolePlayer, "u", tc.opts)
			var ae *apperror.AppError
			if !errors.As(err, &ae) || ae.Code != http.StatusNotFound {
				t.Fatalf("err = %v, want 404", err)
			}
			if read {
				t.Error("the ledger was read for a hidden filter")
			}
			// An Owner is not limited.
			if _, _, err := NewTransactionReader(NewTransactionService(repo), nil).ListTransactions(context.Background(), "camp", permissions.RoleOwner, "u", tc.opts); err != nil {
				t.Errorf("owner: %v", err)
			}
		})
	}
}

// Paging is over what the viewer may see: hidden rows neither leave gaps nor
// count toward the total.
func TestTransactionReader_PagesOverVisibleRows(t *testing.T) {
	var all []Transaction
	for i := 1; i <= 250; i++ {
		shop := "shop-pub"
		if i%2 == 0 {
			shop = "shop-priv"
		}
		all = append(all, Transaction{ID: i, ShopEntityID: shop, ItemEntityID: "item-pub"})
	}
	repo := &mockTransactionRepo{listByCampaignFn: func(_ context.Context, _ string, o TransactionListOptions) ([]Transaction, int, error) {
		start := o.Offset()
		if start > len(all) {
			start = len(all)
		}
		end := start + o.PerPage
		if end > len(all) {
			end = len(all)
		}
		return append([]Transaction(nil), all[start:end]...), len(all), nil
	}}
	r := NewTransactionReader(NewTransactionService(repo), &mockVisibilityFilter{viewable: map[string]bool{"shop-pub": true, "item-pub": true}})
	opts := TransactionListOptions{Page: 3, PerPage: 20}
	got, total, err := r.ListTransactions(context.Background(), "camp", permissions.RolePlayer, "u", opts)
	if err != nil {
		t.Fatal(err)
	}
	if total != 125 || len(got) != 20 {
		t.Fatalf("total=%d rows=%d, want 125/20", total, len(got))
	}
	if got[0].ID != 81 { // odd ids only: page 3 starts at the 41st visible row
		t.Errorf("first row id = %d, want 81", got[0].ID)
	}
}

// A shop the viewer cannot see is a 404, and its transactions are never read.
func TestTransactionReader_ListShopTransactions(t *testing.T) {
	tests := []struct {
		name     string
		role     int
		vis      EntityVisibilityFilter
		wantCode int
		wantRead bool
	}{
		{"visible shop", permissions.RolePlayer, &mockVisibilityFilter{viewable: map[string]bool{"shop-pub": true}}, 0, true},
		{"hidden shop", permissions.RolePlayer, &mockVisibilityFilter{viewable: map[string]bool{}}, http.StatusNotFound, false},
		{"no filter fails closed", permissions.RolePlayer, nil, http.StatusNotFound, false},
		{"owner bypasses filter", permissions.RoleOwner, nil, 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			read := false
			repo := &mockTransactionRepo{listByShopFn: func(context.Context, string, string, TransactionListOptions) ([]Transaction, int, error) {
				read = true
				return nil, 0, nil
			}}
			r := NewTransactionReader(NewTransactionService(repo), tc.vis)
			_, _, err := r.ListShopTransactions(context.Background(), "camp", "shop-pub", tc.role, "u1", DefaultTransactionListOptions())
			if tc.wantCode == 0 && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantCode != 0 {
				var ae *apperror.AppError
				if !errors.As(err, &ae) || ae.Code != tc.wantCode {
					t.Fatalf("err = %v, want app error %d", err, tc.wantCode)
				}
			}
			if read != tc.wantRead {
				t.Errorf("repo read = %v, want %v", read, tc.wantRead)
			}
		})
	}
}
