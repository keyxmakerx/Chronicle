// shop_buy_service.go lets a player spend a character's coins on a shop's
// wares. One basket is applied as a unit under the same per-campaign lock the
// stash moves use, so a purchase and a move can never both spend the same
// coins. Stock, coins and items change in a fixed order and every step that
// already happened is undone if a later one fails, so a basket is never
// applied in part.
//
// Prices and currency come only from the shop's listing (the relation
// metadata); the client names goods and quantities, never amounts.
package armory

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/keyxmakerx/chronicle/internal/apperror"
	"github.com/keyxmakerx/chronicle/internal/changesource"
)

const (
	noCoinFieldMessage   = "This sheet has no coin field"
	priceWentUpMessage   = "The price went up since you asked."
	notEnoughCoinMessage = "Not enough coin"
	// needsWealthFormat takes the dearest unit price in cents, which prints
	// as the Wealth figure ("Needs Wealth 4").
	needsWealthFormat    = "Needs Wealth %s"
	mixedCurrencyMessage = "Items are priced in different currencies"
)

// ShopBuyService reads who can buy at a shop and applies a basket.
type ShopBuyService interface {
	// Buyers lists the characters the caller may buy for and whether a buy
	// would apply at once. A shop the caller cannot see is NotFound.
	Buyers(ctx context.Context, campaignID, shopEntityID string, a Actor) (*BuyersView, error)
	// Buy charges the buyer's coins, takes the stock, gives the items and
	// records the purchases. While downtime is closed a player's basket is
	// stored as a request instead (status "requested") and nothing is spent.
	Buy(ctx context.Context, campaignID, shopEntityID string, a Actor, in BuyInput) (*BuyResult, error)
}

// ShopRequestService is the buy flow plus the GM's answers to waiting
// purchase requests. It is separate so callers that only buy, like the sync
// API, depend on the smaller interface.
type ShopRequestService interface {
	ShopBuyService
	// ApproveRequest applies a waiting purchase request now. Owner visibility only.
	ApproveRequest(ctx context.Context, campaignID string, a Actor, requestID int64) (*PurchaseRequest, error)
	// DeclineRequest turns a waiting purchase request down. Owner visibility only.
	DeclineRequest(ctx context.Context, campaignID string, a Actor, requestID int64) (*PurchaseRequest, error)
	// WithdrawRequest deletes a waiting request on the requester's or the
	// Owner's say. A request that has been answered is a Conflict.
	WithdrawRequest(ctx context.Context, campaignID string, a Actor, requestID int64) error
}

type shopBuyService struct {
	stash    *stashService
	tx       *transactionService
	shops    ShopEntityChecker
	requests PurchaseRequestRepository
	// today refuses a good that only turns up on some days when it is not
	// out today; nil sells every listing as before.
	today ShopTodayService
	// haggles holds the price changes won at the counter; nil charges the
	// listed price. It needs today as well, for the shelf day a haggle holds on.
	haggles HaggleReader
}

// HaggleReader reads the price changes a character has won at a shop on one
// shelf day, in percent by relation id. Implemented by ShopRollRepository.
type HaggleReader interface {
	Haggles(ctx context.Context, campaignID, shopEntityID, characterID string, shelfDay int64) (map[int]int, error)
}

// ShopBuyOption adds an optional part to the buy flow.
type ShopBuyOption func(*shopBuyService)

// WithHaggles makes the buy flow charge a haggled price on the day it was won.
func WithHaggles(h HaggleReader) ShopBuyOption {
	return func(s *shopBuyService) { s.haggles = h }
}

// NewShopBuyService wires the buy flow. It takes the concrete stash and
// transaction services because it must share the stash service's campaign
// lock and its money and inventory helpers; a second copy of those would let
// the two paths drift apart.
//
// It also hands the stash service the two hooks that need purchase requests:
// the downtime-open sweep and the stashes page. Opening downtime lives in the
// stash service and runs under the campaign lock, so the sweep must be
// reachable from there without the stash service importing this one.
func NewShopBuyService(stash *stashService, tx *transactionService, shops ShopEntityChecker, requests PurchaseRequestRepository, today ShopTodayService, opts ...ShopBuyOption) ShopRequestService {
	s := &shopBuyService{stash: stash, tx: tx, shops: shops, requests: requests, today: today}
	for _, o := range opts {
		o(s)
	}
	stash.purchases = s
	return s
}

// basketQuote is the total a queued request was asked at.
type basketQuote struct {
	total    Cents
	currency string
}

// buyLine is one priced basket line.
type buyLine struct {
	relationID int
	itemID     string
	quantity   int
	// unit is what one is charged: the listed price after any haggle. listed
	// is the price the shop's listing states, which the stock step reads back.
	unit   Cents
	listed Cents
	// stock is what the listing has left (-1 is unlimited) and inStock is
	// false when it was marked out, both as read while pricing.
	stock   int
	inStock bool
	input   CreateTransactionInput
}

func (s *shopBuyService) Buyers(ctx context.Context, campaignID, shopEntityID string, a Actor) (*BuyersView, error) {
	if err := requireViewableShop(ctx, s.shops, s.stash.Visibility, campaignID, shopEntityID, a.Role, a.UserID); err != nil {
		return nil, err
	}
	open, err := s.stash.IsDowntimeOpen(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	refs, err := s.candidates(ctx, campaignID, a)
	if err != nil {
		return nil, err
	}
	// Every candidate of a non-Owner is already claimed by the caller; the
	// Owner's list is every character, so ask which of them are theirs.
	var claimed map[string]bool
	if a.IsOwner() {
		if claimed, err = s.stash.Directory.OwnedCharacterIDs(ctx, campaignID, a.UserID); err != nil {
			return nil, err
		}
	}
	view := &BuyersView{DowntimeOpen: open, CanBuyNow: open || a.IsOwner(), Buyers: []Buyer{}}
	for i := range refs {
		b := s.describeBuyer(ctx, &refs[i])
		b.Own = !a.IsOwner() || claimed[refs[i].ID]
		view.Buyers = append(view.Buyers, b)
	}
	return view, nil
}

// describeBuyer reads one character's purchasing power. A sheet whose coin
// field isn't a number reads as "no figure" rather than failing the whole list.
func (s *shopBuyService) describeBuyer(ctx context.Context, ref *EntityRef) Buyer {
	b := Buyer{ID: ref.ID, Name: ref.Name, MoneyKey: ref.MoneyKey, Kind: buyKind(ref)}
	if ref.MoneyKey == "" {
		return b
	}
	if b.Kind == BuyKindPurse {
		counts, err := s.stash.purseCounts(ctx, ref)
		if err != nil {
			return b
		}
		b.Purse = make(map[string]float64, len(counts))
		for coin, n := range counts {
			b.Purse[coin] = float64(n)
		}
		cp := purseValueCp(counts)
		v := float64(cp) / 100
		b.Money, b.MoneyCp = &v, &cp
		return b
	}
	c, err := s.stash.characterMoney(ctx, ref)
	if err != nil {
		return b
	}
	v := centsToFloat(c)
	b.Money = &v
	if ref.MoneyKey == "gp" {
		// gp-cents are copper, so a gold-only sheet compares against the same
		// copper figure a purse does.
		cp := int64(c)
		b.MoneyCp = &cp
	}
	return b
}

// MoneyKeyWealth is the money field key of a sheet that keeps Wealth, the one
// the shop treats as a threshold. It is exported so callers that need the same
// test do not repeat the literal.
const MoneyKeyWealth = "wealth"

// buyKind says how a character pays: Wealth is a threshold, several coin
// fields are a purse, anything else is one number.
func buyKind(ref *EntityRef) string {
	switch {
	case ref.MoneyKey == "":
		return ""
	case ref.MoneyKey == MoneyKeyWealth:
		return BuyKindWealth
	case ref.MoneyKey == "gp" && len(ref.Purse) > 0:
		return BuyKindPurse
	}
	return BuyKindCoins
}

// candidates are the characters the caller may buy for: the Owner every
// character, anyone else only the characters they have claimed.
func (s *shopBuyService) candidates(ctx context.Context, campaignID string, a Actor) ([]EntityRef, error) {
	var out []EntityRef
	if a.IsOwner() {
		all, err := s.stash.Directory.ListCharacters(ctx, campaignID, a.Role, a.UserID)
		if err != nil {
			return nil, err
		}
		out = all
	} else {
		owned, err := s.stash.Directory.OwnedCharacterIDs(ctx, campaignID, a.UserID)
		if err != nil {
			return nil, err
		}
		for id := range owned {
			ref, err := s.stash.Directory.GetEntity(ctx, campaignID, id)
			if err != nil {
				return nil, err
			}
			if ref != nil && ref.IsCharacter {
				out = append(out, *ref)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ni, nj := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name)
		if ni != nj {
			return ni < nj
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// authorizeBuyer lets the Owner buy for any character and everyone else only
// for a character they have claimed and may act as. A Scribe's wider edit
// rights deliberately do not extend to spending another player's coins.
func (s *shopBuyService) authorizeBuyer(ctx context.Context, campaignID string, a Actor, characterID string) error {
	return authorizeBuyerFor(ctx, s.stash, campaignID, a, characterID)
}

// authorizeBuyerFor is the buyers rule, shared by buying and the counter
// rolls so a player can roll only for a character they could pay with.
func authorizeBuyerFor(ctx context.Context, stash *stashService, campaignID string, a Actor, characterID string) error {
	if a.IsOwner() {
		return nil
	}
	deny := apperror.NewForbidden("You can only buy for your own character.")
	owned, err := stash.Directory.OwnedCharacterIDs(ctx, campaignID, a.UserID)
	if err != nil {
		return err
	}
	if !owned[characterID] || stash.Actor == nil {
		return deny
	}
	ok, err := stash.Actor.CanUserActAsBuyer(ctx, campaignID, characterID, a.UserID, a.Role)
	if err != nil {
		return err
	}
	if !ok {
		return deny
	}
	return nil
}

// checkBuyInput validates the request shape before any lookup.
func checkBuyInput(in BuyInput) error {
	if strings.TrimSpace(in.BuyerEntityID) == "" {
		return apperror.NewBadRequest("Choose who is buying.")
	}
	if len(in.Items) == 0 {
		return apperror.NewBadRequest("Your basket is empty.")
	}
	if len(in.Items) > maxBuyItems {
		return apperror.NewBadRequest("That is too many items in one purchase.")
	}
	seen := make(map[RelationRef]bool, len(in.Items))
	for _, it := range in.Items {
		if it.RelationID <= 0 {
			return apperror.NewBadRequest("An item in your basket is not valid.")
		}
		if it.Quantity < 1 || it.Quantity > maxBuyQuantity {
			return apperror.NewBadRequest("Choose a quantity between 1 and 99.")
		}
		if seen[it.RelationID] {
			return apperror.NewBadRequest("Each item can only appear once in a purchase.")
		}
		seen[it.RelationID] = true
	}
	return nil
}

func (s *shopBuyService) Buy(ctx context.Context, campaignID, shopEntityID string, a Actor, in BuyInput) (*BuyResult, error) {
	if err := checkBuyInput(in); err != nil {
		return nil, err
	}
	if err := requireViewableShop(ctx, s.shops, s.stash.Visibility, campaignID, shopEntityID, a.Role, a.UserID); err != nil {
		return nil, err
	}
	buyer, err := s.stash.loadCharacter(ctx, campaignID, strings.TrimSpace(in.BuyerEntityID))
	if err != nil {
		return nil, err
	}
	if err := s.authorizeBuyer(ctx, campaignID, a, buyer.ID); err != nil {
		return nil, err
	}
	if err := checkBuyerSheet(buyer); err != nil {
		return nil, err
	}

	unlock := s.stash.locks.lock(campaignID)
	defer unlock()

	// The switch is read under the lock, like a stash move, so a basket cannot
	// be judged against a downtime state that has since changed. Opening
	// downtime sweeps the queue under the same lock, so a request stored here
	// can never miss that sweep.
	open, err := s.stash.IsDowntimeOpen(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	if !open && !a.IsOwner() {
		return s.queueRequest(ctx, campaignID, shopEntityID, a, buyer, in)
	}
	return s.applyBasket(ctx, campaignID, shopEntityID, a, buyer, in, nil)
}

// checkBuyerSheet refuses a character that has nothing to pay with. Wealth
// counts: a Draw Steel hero buys by having enough of it.
func checkBuyerSheet(buyer *EntityRef) error {
	if buyer.MoneyKey == "" {
		return apperror.NewBadRequest(noCoinFieldMessage)
	}
	return nil
}

// chargeCents is what a gp (or other single-field) sheet pays for a basket
// totalled in the listing currency. On a gp sheet a 5e coin currency is
// converted through copper, because gp-cents are copper; any other currency or
// money field is charged at face value, as before.
func chargeCents(buyer *EntityRef, total Cents, currency string) Cents {
	if buyer.MoneyKey != "gp" {
		return total
	}
	if cp, ok := toCp(total, currency); ok {
		return Cents(cp)
	}
	return total
}

// highestUnit is the dearest single price in the basket: the Wealth a hero
// needs, since Wealth gates a purchase rather than paying for it.
func highestUnit(lines []buyLine) Cents {
	var top Cents
	for _, l := range lines {
		if l.unit > top {
			top = l.unit
		}
	}
	return top
}

// applyBasket prices the basket from the listings, then charges, takes stock
// and gives the items. The caller holds the campaign lock and has already
// decided that buying is allowed now (downtime open, the Owner, or a request
// the Owner approved), so this never looks at the downtime switch.
func (s *shopBuyService) applyBasket(ctx context.Context, campaignID, shopEntityID string, a Actor, buyer *EntityRef, in BuyInput, quote *basketQuote) (*BuyResult, error) {
	// A request the GM approves was asked for while its goods were out, so it
	// is honoured after the shelf has changed.
	lines, currency, total, err := s.priceBasket(ctx, campaignID, shopEntityID, a, buyer.ID, in, quote == nil)
	if err != nil {
		return nil, err
	}
	// A request is honoured only at or below the total the player saw: a
	// higher or differently-denominated price is refused, never charged.
	if quote != nil && (currency != quote.currency || total > quote.total) {
		return nil, apperror.NewConflict(priceWentUpMessage)
	}
	// Read the coins under the lock so two baskets can't both spend them.
	kind := buyKind(buyer)
	var (
		have, charge Cents            // single-number sheets: balance and amount due
		deltas       map[string]int64 // purse sheets: net coin changes
		change       map[string]int64
		purseNow     map[string]int64
	)
	switch kind {
	case BuyKindWealth:
		// Wealth is a threshold: the dearest unit price must not exceed it.
		wealth, err := s.stash.characterMoney(ctx, buyer)
		if err != nil {
			return nil, err
		}
		if need := highestUnit(lines); wealth < need {
			return nil, apperror.NewBadRequest(fmt.Sprintf(needsWealthFormat, need))
		}
		have = wealth
	case BuyKindPurse:
		var err error
		if purseNow, err = s.stash.purseCounts(ctx, buyer); err != nil {
			return nil, err
		}
		priceCp := int64(chargeCents(buyer, total, currency))
		var ok bool
		if deltas, change, ok = payFromPurse(purseNow, priceCp); !ok {
			return nil, apperror.NewBadRequest(notEnoughCoinMessage)
		}
	default:
		var err error
		if have, err = s.stash.characterMoney(ctx, buyer); err != nil {
			return nil, err
		}
		charge = chargeCents(buyer, total, currency)
		if have < charge {
			return nil, apperror.NewBadRequest(notEnoughCoinMessage)
		}
	}

	// From here on the basket is applied even if the client disconnects: a
	// cancelled request must not strand a half-applied purchase.
	mctx := context.WithoutCancel(ctx)
	// The coin change reads "at a shop" in the character's money history,
	// unless a caller (the Foundry route) already labelled it as a purchase.
	if src, ok := changesource.From(mctx); !ok || src.Kind != changesource.KindShop {
		mctx = ShopPurchaseSource(mctx, a.UserID, "")
	}
	var undo []func()
	rollback := func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}

	for i := range lines {
		l := &lines[i]
		l.input = CreateTransactionInput{
			ShopEntityID:    shopEntityID,
			ItemEntityID:    l.itemID,
			BuyerEntityID:   buyer.ID,
			RelationID:      l.relationID,
			Quantity:        l.quantity,
			TransactionType: TxPurchase,
		}
		remaining, err := s.tx.reserveStock(mctx, campaignID, &l.input, true)
		if err != nil {
			rollback()
			return nil, asAppError(err)
		}
		if remaining >= 0 {
			rid, qty := l.relationID, l.quantity
			undo = append(undo, func() {
				if err := s.tx.releaseStock(mctx, rid, qty); err != nil {
					slog.Error("shop buy: could not give stock back", slog.Int("relation_id", rid),
						slog.Int("quantity", qty), slog.String("campaign_id", campaignID), slog.Any("error", err))
				}
			})
		}
		// The listing may have been edited between pricing and reserving;
		// never charge a figure other than the one the coins were checked for.
		// Compare unit prices: a sub-cent price times a quantity rounds differently
		// from the rounded unit price times that quantity. The listing's own
		// price is read back, not the haggled one the coins were checked for.
		if Cents(math.Round(l.input.PriceNumeric/float64(l.quantity)*100)) != l.listed || normCurrency(l.input.Currency) != currency {
			rollback()
			return nil, apperror.NewConflict("The shop changed its prices. Try again.")
		}
		if l.unit != l.listed {
			// The purchase is logged at what was charged, not the shelf price.
			l.input.PriceNumeric = float64(l.unit*Cents(l.quantity)) / 100
			l.input.PricePaid = strconv.FormatFloat(l.input.PriceNumeric, 'f', -1, 64) + " " + l.input.Currency
		}
	}

	switch kind {
	case BuyKindWealth:
		// Nothing is taken and nothing needs undoing.
	case BuyKindPurse:
		ok, err := s.stash.adjustPurse(mctx, buyer, deltas)
		if err != nil {
			rollback()
			return nil, asAppError(err)
		}
		if !ok {
			rollback()
			return nil, apperror.NewBadRequest(notEnoughCoinMessage)
		}
		undo = append(undo, func() {
			inverse := make(map[string]int64, len(deltas))
			for coin, d := range deltas {
				inverse[coin] = -d
			}
			ok, err := s.stash.adjustPurse(mctx, buyer, inverse)
			if err == nil && !ok {
				// The change was spent or edited away meanwhile, so taking it
				// back would go below zero. Return the coins paid at least:
				// the buyer is never out of pocket for a failed purchase.
				refund := make(map[string]int64, len(inverse))
				for coin, d := range inverse {
					if d > 0 {
						refund[coin] = d
					}
				}
				ok, err = s.stash.adjustPurse(mctx, buyer, refund)
			}
			if err != nil || !ok {
				slog.Error("shop buy: RESTORE FAILED, character's purse is short",
					slog.String("character_id", buyer.ID), slog.String("campaign_id", campaignID), slog.Any("error", err))
			}
		})
	default:
		ok, err := s.stash.adjustCharacterMoney(mctx, buyer, -charge)
		if err != nil {
			rollback()
			return nil, asAppError(err)
		}
		if !ok {
			rollback()
			return nil, apperror.NewBadRequest(notEnoughCoinMessage)
		}
		undo = append(undo, func() {
			if _, err := s.stash.adjustCharacterMoney(mctx, buyer, charge); err != nil {
				slog.Error("shop buy: RESTORE FAILED, character is short",
					slog.String("character_id", buyer.ID), slog.String("campaign_id", campaignID), slog.Any("error", err))
			}
		})
	}

	for i := range lines {
		l := lines[i]
		ok, err := s.stash.adjustCarried(mctx, campaignID, buyer.ID, l.itemID, a.UserID, l.quantity, a.SeesDmOnly(), false)
		if err != nil || !ok {
			rollback()
			if err == nil {
				err = apperror.NewConflict("Could not add the item to that character. Try again.")
			}
			return nil, asAppError(err)
		}
		itemID, qty := l.itemID, l.quantity
		undo = append(undo, func() {
			if _, err := s.stash.adjustCarried(mctx, campaignID, buyer.ID, itemID, a.UserID, -qty, a.SeesDmOnly(), false); err != nil {
				slog.Error("shop buy: could not take a credited item back",
					slog.String("character_id", buyer.ID), slog.String("item_id", itemID), slog.Any("error", err))
			}
		})
	}

	// The log comes last because rows cannot be withdrawn. By now the goods
	// and the charge are done, so a failed row is reported loudly instead of
	// turning a completed purchase into an error the player would retry.
	for i := range lines {
		if err := s.tx.recordPurchase(mctx, campaignID, a.UserID, lines[i].input); err != nil {
			slog.Error("shop buy: APPLIED BUT NOT RECORDED",
				slog.String("campaign_id", campaignID), slog.String("shop_id", shopEntityID),
				slog.String("buyer_id", buyer.ID), slog.Int("relation_id", lines[i].relationID), slog.Any("error", err))
		}
	}

	switch kind {
	case BuyKindWealth:
		left := centsToFloat(have)
		return &BuyResult{Status: BuyStatusBought, MoneyLeft: &left}, nil
	case BuyKindPurse:
		after := make(map[string]int64, len(purseNow))
		for coin, n := range purseNow {
			after[coin] = n + deltas[coin]
		}
		spent, left := centsToFloat(total), float64(purseValueCp(after))/100
		res := &BuyResult{Status: BuyStatusBought, Spent: &spent, Currency: currency, MoneyLeft: &left, PurseLeft: formatPurse(after)}
		if len(change) > 0 {
			res.Change = formatPurse(change)
		}
		return res, nil
	}
	spent, left := centsToFloat(total), centsToFloat(have-charge)
	return &BuyResult{Status: BuyStatusBought, Spent: &spent, Currency: currency, MoneyLeft: &left}, nil
}

// priceBasket validates every line against the shop's listings and totals
// them. It changes nothing. A relation that is not one of this shop's
// "sells" listings in this campaign, a hidden listing, or a good the caller
// cannot see all read as not found. With checkShelf, a good that only turns
// up on some days is refused when it is not out today. A price the buyer won
// by haggling today replaces the listed one for that good.
func (s *shopBuyService) priceBasket(ctx context.Context, campaignID, shopEntityID string, a Actor, buyerID string, in BuyInput, checkShelf bool) ([]buyLine, string, Cents, error) {
	if s.tx.relationFinder == nil {
		return nil, "", 0, apperror.NewInternal(errors.New("shop relations are not wired"))
	}
	haggles, err := s.todaysHaggles(ctx, campaignID, shopEntityID, buyerID)
	if err != nil {
		return nil, "", 0, err
	}
	lines := make([]buyLine, 0, len(in.Items))
	itemIDs := make([]string, 0, len(in.Items))
	var total Cents
	currency := ""
	for _, it := range in.Items {
		rel, err := findShopListing(ctx, s.tx.relationFinder, campaignID, shopEntityID, a, int(it.RelationID))
		if err != nil {
			return nil, "", 0, err
		}
		meta := parseShopMeta(rel.Metadata)
		if checkShelf && s.today != nil {
			on, err := s.today.OnShelf(ctx, campaignID, shopEntityID, int(it.RelationID), meta)
			if err != nil {
				return nil, "", 0, err
			}
			if !on {
				return nil, "", 0, apperror.NewBadRequest(notOnShelfMessage)
			}
		}
		listed, err := unitPriceCents(meta.Price)
		if err != nil {
			return nil, "", 0, err
		}
		unit := listed
		if pct, ok := haggles[int(it.RelationID)]; ok {
			unit = haggledUnit(listed, pct)
		}
		cur := normCurrency(meta.Currency)
		if currency == "" {
			currency = cur
		} else if cur != currency {
			return nil, "", 0, apperror.NewBadRequest(mixedCurrencyMessage)
		}
		total += unit * Cents(it.Quantity)
		itemIDs = append(itemIDs, rel.TargetEntityID)
		lines = append(lines, buyLine{relationID: int(it.RelationID), itemID: rel.TargetEntityID, quantity: it.Quantity, unit: unit, listed: listed, stock: meta.Quantity, inStock: meta.InStock})
	}
	// Owner visibility sees every entity, so only others are filtered.
	if !a.IsOwner() {
		if s.stash.Visibility == nil {
			return nil, "", 0, notFound("shop item")
		}
		viewable, err := s.stash.Visibility.FilterViewableEntityIDs(ctx, campaignID, itemIDs, a.Role, a.UserID)
		if err != nil {
			return nil, "", 0, apperror.NewInternal(err)
		}
		for _, id := range itemIDs {
			if !viewable[id] {
				return nil, "", 0, notFound("shop item")
			}
		}
	}
	return lines, currency, total, nil
}

// todaysHaggles is the buyer's haggled price changes for today's shelf day, by
// relation id; nil when nothing is wired or there is no buyer to look up. The
// shelf day is the one the haggle row was written under, so a price won
// yesterday no longer applies once the shelf has changed.
func (s *shopBuyService) todaysHaggles(ctx context.Context, campaignID, shopEntityID, buyerID string) (map[int]int, error) {
	if s.haggles == nil || s.today == nil || buyerID == "" {
		return nil, nil
	}
	day, err := s.today.ShelfDayIndex(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	h, err := s.haggles.Haggles(ctx, campaignID, shopEntityID, buyerID, day)
	if err != nil {
		return nil, apperror.NewInternal(err)
	}
	return h, nil
}

// haggledUnit applies a haggle's percentage change to a unit price in cents,
// rounding to the nearest cent and never going below one: a great haggle
// cannot make a good free.
func haggledUnit(unit Cents, pct int) Cents {
	c := (int64(unit)*int64(100+pct) + 50) / 100
	if c < 1 {
		c = 1
	}
	return Cents(c)
}

// findShopListing loads one relation and confirms it is a "sells" listing of
// this shop in this campaign that the caller may see. Anything else, including
// a hidden listing, reads as not found so a listing is never confirmed.
func findShopListing(ctx context.Context, finder RelationFinder, campaignID, shopEntityID string, a Actor, relationID int) (*RelationInfo, error) {
	rel, err := finder.GetByID(ctx, relationID)
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) && ae.Code == 404 {
			return nil, notFound("shop item")
		}
		return nil, apperror.NewInternal(err)
	}
	if rel == nil || rel.CampaignID != campaignID || rel.SourceEntityID != shopEntityID ||
		rel.RelationType != shopSellsRelation || (rel.DmOnly && !a.SeesDmOnly()) {
		return nil, notFound("shop item")
	}
	return rel, nil
}

// unitPriceCents turns a listed price into cents. A listing with no usable
// price is refused rather than sold for nothing: an unpriced good would
// otherwise be free to any player.
func unitPriceCents(price float64) (Cents, error) {
	if math.IsNaN(price) || math.IsInf(price, 0) || price <= 0 {
		return 0, apperror.NewBadRequest("An item in your basket has no price.")
	}
	c := Cents(math.Round(price * 100))
	if c <= 0 || c > maxUnitPriceCents {
		return 0, apperror.NewBadRequest("An item in your basket has no valid price.")
	}
	return c, nil
}

// normCurrency matches reserveStock's default and ignores case and spacing,
// so "GP" and "gp " price the same coin.
func normCurrency(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "" {
		return "gp"
	}
	return c
}

func centsToFloat(c Cents) float64 { return float64(c) / 100 }

// asAppError keeps a domain error as it is and hides any other error behind a
// generic internal one, so a raw database error never reaches the client.
func asAppError(err error) error {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	return apperror.NewInternal(err)
}
