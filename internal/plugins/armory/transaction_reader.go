// transaction_reader.go is the viewer-aware read path for transaction lists.
// The repository joins entity names for display without any visibility check,
// so this layer drops the rows whose shop or item the viewer may not see,
// blanks a hidden buyer and removes the notes before a list leaves the plugin.
package armory

import (
	"context"
	"fmt"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/permissions"
)

// TransactionReader lists transactions for a specific viewer. role must be the
// visibility role (a co-DM already promoted), as the gallery uses.
type TransactionReader interface {
	// ListTransactions returns the campaign's transactions the viewer may see.
	ListTransactions(ctx context.Context, campaignID string, role int, userID string, opts TransactionListOptions) ([]Transaction, int, error)

	// ListShopTransactions returns a shop's transactions the viewer may see,
	// or a not-found error when the viewer cannot see the shop itself, so a
	// private shop's existence is not confirmed to them.
	ListShopTransactions(ctx context.Context, campaignID, shopEntityID string, role int, userID string, opts TransactionListOptions) ([]Transaction, int, error)
}

// transactionReader implements TransactionReader over the raw
// TransactionService list methods plus the canonical visibility filter.
type transactionReader struct {
	svc TransactionService
	vis EntityVisibilityFilter
}

// NewTransactionReader creates a reader. With a nil filter every non-Owner
// viewer is treated as unable to see any entity (fail closed).
func NewTransactionReader(svc TransactionService, vis EntityVisibilityFilter) TransactionReader {
	return &transactionReader{svc: svc, vis: vis}
}

// ledgerWalkPage is the page size used when a non-Owner's ledger is read
// whole to drop rows they may not see.
const ledgerWalkPage = 100

// ListTransactions lists what the viewer may see. A filter naming a shop, item
// or buyer the viewer cannot see answers not found, as the shop ledger does.
func (r *transactionReader) ListTransactions(ctx context.Context, campaignID string, role int, userID string, opts TransactionListOptions) ([]Transaction, int, error) {
	if role < permissions.RoleOwner {
		var named []string
		for _, id := range []string{opts.ShopEntityID, opts.ItemEntityID, opts.BuyerEntityID} {
			if id != "" {
				named = append(named, id)
			}
		}
		viewable, err := r.viewable(ctx, campaignID, named, role, userID)
		if err != nil {
			return nil, 0, err
		}
		for _, id := range named {
			if !viewable[id] {
				return nil, 0, apperror.NewNotFound("shop")
			}
		}
	}
	return r.read(ctx, campaignID, role, userID, opts, func(o TransactionListOptions) ([]Transaction, int, error) {
		return r.svc.ListTransactions(ctx, campaignID, o)
	})
}

// ListShopTransactions checks the viewer can see the shop, then lists what they may see.
func (r *transactionReader) ListShopTransactions(ctx context.Context, campaignID, shopEntityID string, role int, userID string, opts TransactionListOptions) ([]Transaction, int, error) {
	if role < permissions.RoleOwner {
		viewable, err := r.viewable(ctx, campaignID, []string{shopEntityID}, role, userID)
		if err != nil {
			return nil, 0, err
		}
		if !viewable[shopEntityID] {
			return nil, 0, apperror.NewNotFound("shop")
		}
	}
	return r.read(ctx, campaignID, role, userID, opts, func(o TransactionListOptions) ([]Transaction, int, error) {
		return r.svc.ListShopTransactions(ctx, campaignID, shopEntityID, o)
	})
}

// read runs fetch for the viewer. Owners get the page as stored. Anyone else
// gets only rows whose shop and item they may see, without the Director's
// notes; visibility is decided by the entities plugin, not SQL, so their
// ledger is read whole, filtered, then paged, and the total counts only what
// they may see.
func (r *transactionReader) read(ctx context.Context, campaignID string, role int, userID string, opts TransactionListOptions, fetch func(TransactionListOptions) ([]Transaction, int, error)) ([]Transaction, int, error) {
	if role >= permissions.RoleOwner {
		return fetch(opts)
	}
	walk := opts
	walk.PerPage = ledgerWalkPage
	var kept []Transaction
	for page := 1; ; page++ {
		walk.Page = page
		rows, total, err := fetch(walk)
		if err != nil {
			return nil, 0, err
		}
		visible, err := r.restrict(ctx, campaignID, role, userID, rows)
		if err != nil {
			return nil, 0, err
		}
		kept = append(kept, visible...)
		if len(rows) == 0 || page*ledgerWalkPage >= total {
			break
		}
	}
	for i := range kept {
		kept[i].Notes = nil
	}
	total := len(kept)
	perPage := opts.PerPage
	if perPage < 1 {
		perPage = DefaultTransactionListOptions().PerPage
	}
	start := opts.Offset()
	if start > total {
		start = total
	}
	end := start + perPage
	if end > total {
		end = total
	}
	return kept[start:end], total, nil
}

// viewable resolves which ids the viewer may see, failing closed without a filter.
func (r *transactionReader) viewable(ctx context.Context, campaignID string, ids []string, role int, userID string) (map[string]bool, error) {
	if r.vis == nil || len(ids) == 0 {
		return map[string]bool{}, nil
	}
	v, err := r.vis.FilterViewableEntityIDs(ctx, campaignID, ids, role, userID)
	if err != nil {
		return nil, fmt.Errorf("filtering transaction visibility: %w", err)
	}
	return v, nil
}

// restrict returns the rows whose shop and item the viewer may see, with the
// buyer's name and id cleared when they may not see the buyer. Failing closed
// without a filter leaves no rows.
func (r *transactionReader) restrict(ctx context.Context, campaignID string, role int, userID string, txs []Transaction) ([]Transaction, error) {
	if len(txs) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool)
	var ids []string
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for i := range txs {
		add(txs[i].ShopEntityID)
		add(txs[i].ItemEntityID)
		if txs[i].BuyerEntityID != nil {
			add(*txs[i].BuyerEntityID)
		}
	}
	viewable, err := r.viewable(ctx, campaignID, ids, role, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Transaction, 0, len(txs))
	for _, t := range txs {
		if !viewable[t.ShopEntityID] || !viewable[t.ItemEntityID] {
			continue
		}
		if t.BuyerEntityID != nil && !viewable[*t.BuyerEntityID] {
			t.BuyerEntityID = nil
			t.BuyerName = ""
		}
		out = append(out, t)
	}
	return out, nil
}
