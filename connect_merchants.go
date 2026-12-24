package dpay

import (
	"context"
	"strconv"
)

// MerchantService reads the accounts of your sellers: balance, ledger, settlements.
// It needs the authorization of the seller - without it the API answers with
// ErrAccessDenied.
type MerchantService struct {
	api *connectAPI
}

// List returns one page of the sellers you onboarded, newest first; nil params give
// the first page. Sellers linked with an existing dpay account are not listed.
func (s *MerchantService) List(ctx context.Context, params *CursorParams) (*CursorPage[Merchant], error) {
	return getCursorPage(ctx, s.api, "/merchants", params, newMerchant)
}

// Iterate walks all sellers page by page, newest first.
func (s *MerchantService) Iterate(ctx context.Context, params *CursorParams) *CursorIterator[Merchant] {
	return newCursorIterator(params, func(params *CursorParams) (*CursorPage[Merchant], error) {
		return s.List(ctx, params)
	})
}

// Get returns a seller with the balance.
func (s *MerchantService) Get(ctx context.Context, ref string) (*MerchantDetails, error) {
	data, err := s.get(ctx, ref, "", nil)
	if err != nil {
		return nil, err
	}
	return &MerchantDetails{Merchant{raw: data}}, nil
}

// Transactions returns one page of the ledger of a seller, newest first: payments
// and, for the sellers you onboarded, also refunds, captures and balance charges (see
// MerchantTransaction).
func (s *MerchantService) Transactions(ctx context.Context, ref string, params *CursorParams) (*CursorPage[MerchantTransaction], error) {
	return sellerPage(ctx, s.api, ref, "/transactions", params, newMerchantTransaction)
}

// IterateTransactions walks the whole ledger of a seller page by page, newest first.
func (s *MerchantService) IterateTransactions(ctx context.Context, ref string, params *CursorParams) *CursorIterator[MerchantTransaction] {
	return newCursorIterator(params, func(params *CursorParams) (*CursorPage[MerchantTransaction], error) {
		return s.Transactions(ctx, ref, params)
	})
}

// Settlements returns one page of settlements, newest first. For a linked seller
// Settlements, Settlement and AccountFrame return an APIError with HTTPStatus 409 and
// ErrorCode CONNECT_ACCOUNTING_NOT_READY.
func (s *MerchantService) Settlements(ctx context.Context, ref string, params *CursorParams) (*CursorPage[MerchantSettlement], error) {
	return sellerPage(ctx, s.api, ref, "/settlements", params, newMerchantSettlement)
}

// IterateSettlements walks all settlements of a seller page by page, newest first.
func (s *MerchantService) IterateSettlements(ctx context.Context, ref string, params *CursorParams) *CursorIterator[MerchantSettlement] {
	return newCursorIterator(params, func(params *CursorParams) (*CursorPage[MerchantSettlement], error) {
		return s.Settlements(ctx, ref, params)
	})
}

// SettlementParams selects a page of the payments of a settlement. Unlike the lists it
// is paged by number. Every nil field is omitted.
type SettlementParams struct {
	// Page is counted from 1.
	Page *int
	// PerPage is the page size, up to 500 (the API defaults to 100).
	PerPage *int
}

// Settlement returns one settlement with a page of its payments; nil params give the
// first page.
func (s *MerchantService) Settlement(ctx context.Context, ref string, id int64, params *SettlementParams) (*MerchantSettlementDetails, error) {
	segment, err := connectID(id, "id")
	if err != nil {
		return nil, err
	}
	query := connectQuery{}
	if params != nil && params.Page != nil {
		query["page"] = strconv.Itoa(*params.Page)
	}
	if params != nil && params.PerPage != nil {
		query["per_page"] = strconv.Itoa(*params.PerPage)
	}
	data, err := s.get(ctx, ref, "/settlements/"+segment, query)
	if err != nil {
		return nil, err
	}
	return &MerchantSettlementDetails{raw: data}, nil
}

// AccountFrame mints a new address of the embedded account view; call it each time you
// render the page.
func (s *MerchantService) AccountFrame(ctx context.Context, ref string) (*AccountFrame, error) {
	data, err := s.get(ctx, ref, "/account-frame", nil)
	if err != nil {
		return nil, err
	}
	return &AccountFrame{raw: data}, nil
}

func (s *MerchantService) get(ctx context.Context, ref, suffix string, query connectQuery) (map[string]any, error) {
	path, err := sellerPath("/merchants", ref, suffix)
	if err != nil {
		return nil, err
	}
	return s.api.get(ctx, path, query)
}

func sellerPage[T any](ctx context.Context, api *connectAPI, ref, suffix string, params *CursorParams, model func(map[string]any) *T) (*CursorPage[T], error) {
	path, err := sellerPath("/merchants", ref, suffix)
	if err != nil {
		return nil, err
	}
	return getCursorPage(ctx, api, path, params, model)
}

// Merchant is a seller on the Merchants.List page.
type Merchant struct {
	raw map[string]any
}

func newMerchant(data map[string]any) *Merchant { return &Merchant{raw: data} }

// Ref returns your reference of the seller, empty for a seller without one - such a
// seller cannot be used in other operations.
func (m *Merchant) Ref() string { return stringOrInt(m.raw, "ref") }

// Channel returns the channel key, empty when the API sent none.
func (m *Merchant) Channel() string { return stringOrInt(m.raw, "channel") }

// Status returns the onboarding status, preserved verbatim even when unknown.
func (m *Merchant) Status() OnboardingStatus { return OnboardingStatus(stringOrInt(m.raw, "status")) }

// Raw returns the decoded response object.
func (m *Merchant) Raw() map[string]any { return m.raw }

// MerchantDetails is the result of Merchants.Get.
type MerchantDetails struct {
	Merchant
}

// Balance returns the balance, nil for a seller who already had a dpay account and was
// linked to you - see ConnectBalance.
func (m *MerchantDetails) Balance() *MerchantBalance {
	return model(m.raw, "balance", newMerchantBalance)
}

// BalanceStatus returns connect_accounting_not_ready when Balance is nil for a linked seller.
func (m *MerchantDetails) BalanceStatus() string { return stringOrInt(m.raw, "balance_status") }

// ConnectBalance returns the balance from on-behalf payments, nil when the channel has
// no Connect commercial terms.
func (m *MerchantDetails) ConnectBalance() *ConnectBalance {
	return model(m.raw, "connect_balance", func(data map[string]any) *ConnectBalance {
		return &ConnectBalance{raw: data}
	})
}

// MerchantBalance is the balance of a seller. Amounts may be zero or negative.
type MerchantBalance struct {
	raw map[string]any
}

func newMerchantBalance(data map[string]any) *MerchantBalance { return &MerchantBalance{raw: data} }

// Transfer returns the balance without paysafecard payments.
func (b *MerchantBalance) Transfer() Money { return decimalMoney(b.raw, "transfer") }

// Paysafecard returns the paysafecard balance.
func (b *MerchantBalance) Paysafecard() Money { return decimalMoney(b.raw, "paysafecard") }

// Total returns the sum.
func (b *MerchantBalance) Total() Money { return decimalMoney(b.raw, "total") }

// Currency returns the currency of the amounts.
func (b *MerchantBalance) Currency() Currency { return objectCurrency(b.raw) }

// Raw returns the object exactly as the API sent it.
func (b *MerchantBalance) Raw() map[string]any { return b.raw }

// ConnectBalance is the balance from on-behalf payments of a seller, separately for
// live and sandbox.
type ConnectBalance struct {
	raw map[string]any
}

// Status returns the state of the ledger.
func (b *ConnectBalance) Status() string { return stringOrInt(b.raw, "status") }

// Currency returns the currency of the ledger.
func (b *ConnectBalance) Currency() Currency { return objectCurrency(b.raw) }

// Live returns the live amounts, nil when the API sent none.
func (b *ConnectBalance) Live() *ConnectBalanceAmounts {
	return model(b.raw, "live", newConnectBalanceAmounts)
}

// Sandbox returns the sandbox amounts, nil when the API sent none.
func (b *ConnectBalance) Sandbox() *ConnectBalanceAmounts {
	return model(b.raw, "sandbox", newConnectBalanceAmounts)
}

// Raw returns the object exactly as the API sent it.
func (b *ConnectBalance) Raw() map[string]any { return b.raw }

// ConnectBalanceAmounts are the amounts of the Connect ledger in minor units (grosze).
type ConnectBalanceAmounts struct {
	raw map[string]any
}

func newConnectBalanceAmounts(data map[string]any) *ConnectBalanceAmounts {
	return &ConnectBalanceAmounts{raw: data}
}

// Currency returns the currency of the amounts.
func (a *ConnectBalanceAmounts) Currency() Currency { return objectCurrency(a.raw) }

// PendingMinor returns the pending_minor amount.
func (a *ConnectBalanceAmounts) PendingMinor() int64 { return jsonIntOrZero(a.raw, "pending_minor") }

// AvailableMinor returns the available_minor amount.
func (a *ConnectBalanceAmounts) AvailableMinor() int64 {
	return jsonIntOrZero(a.raw, "available_minor")
}

// DelayedMinor returns the delayed_minor amount.
func (a *ConnectBalanceAmounts) DelayedMinor() int64 { return jsonIntOrZero(a.raw, "delayed_minor") }

// ReservedMinor returns the reserved_minor amount.
func (a *ConnectBalanceAmounts) ReservedMinor() int64 { return jsonIntOrZero(a.raw, "reserved_minor") }

// RefundReservedMinor returns the amount reserved for refunds.
func (a *ConnectBalanceAmounts) RefundReservedMinor() int64 {
	return jsonIntOrZero(a.raw, "refund_reserved_minor")
}

// PayoutReservedMinor returns the amount reserved for payouts.
func (a *ConnectBalanceAmounts) PayoutReservedMinor() int64 {
	return jsonIntOrZero(a.raw, "payout_reserved_minor")
}

// IsSimulated reports whether these are sandbox amounts.
func (a *ConnectBalanceAmounts) IsSimulated() bool { return isTrue(a.raw, "is_simulated") }

// Raw returns the object exactly as the API sent it.
func (a *ConnectBalanceAmounts) Raw() map[string]any { return a.raw }

// MerchantTransaction is a ledger row of a seller. For a seller you onboarded the list
// also holds refunds, captures and balance charges: their PaymentID has a prefix (e.g.
// ZWROT-, CAPTURE-, CHARGE-) and the value can be negative, so the sum of the values
// is the net movement, not the sales. A refund of a Connect payment adds no row, it only
// raises RefundedAmountMinor.
type MerchantTransaction struct {
	raw map[string]any
}

func newMerchantTransaction(data map[string]any) *MerchantTransaction {
	return &MerchantTransaction{raw: data}
}

// PaymentID returns the UUID of a payment, or a prefixed id of another row.
func (t *MerchantTransaction) PaymentID() string { return stringOrInt(t.raw, "payment_id") }

// Value returns a decimal string in major units, e.g. 149.00; it can be negative. The
// API does not report the currency.
func (t *MerchantTransaction) Value() string { return decimalString(t.raw, "value") }

// Status returns the status code.
func (t *MerchantTransaction) Status() MerchantTransactionStatus {
	return MerchantTransactionStatus(jsonIntOrZero(t.raw, "status"))
}

// PaymentMethod returns free text, 0 when no method was chosen.
func (t *MerchantTransaction) PaymentMethod() string { return stringOrInt(t.raw, "payment_method") }

// RefundedAmountMinor returns the refunded amount in minor units (grosze), unlike Value.
func (t *MerchantTransaction) RefundedAmountMinor() int64 {
	return jsonIntOrZero(t.raw, "refunded_amount")
}

// CreatedAt returns "Y-m-d H:i:s" in Polish time.
func (t *MerchantTransaction) CreatedAt() string { return stringOrInt(t.raw, "created_at") }

// PaidAt returns "Y-m-d H:i:s" in Polish time, empty when not paid.
func (t *MerchantTransaction) PaidAt() string { return stringOrInt(t.raw, "paid_at") }

// Raw returns the object exactly as the API sent it.
func (t *MerchantTransaction) Raw() map[string]any { return t.raw }

// MerchantSettlement is a settlement of a seller. Amounts are decimal strings in major
// units, e.g. 120.00.
type MerchantSettlement struct {
	raw map[string]any
}

func newMerchantSettlement(data map[string]any) *MerchantSettlement {
	return &MerchantSettlement{raw: data}
}

// ID returns the settlement id.
func (s *MerchantSettlement) ID() int64 { return jsonIntOrZero(s.raw, "id") }

// State returns whether the settlement waits, was processed or failed.
func (s *MerchantSettlement) State() PayoutState { return PayoutState(jsonIntOrZero(s.raw, "state")) }

// Net returns the amount paid out.
func (s *MerchantSettlement) Net() string { return decimalString(s.raw, "net") }

// Fee returns the fee.
func (s *MerchantSettlement) Fee() string { return decimalString(s.raw, "fee") }

// Gross returns the amount before the fee.
func (s *MerchantSettlement) Gross() string { return decimalString(s.raw, "gross") }

// Currency returns the currency of the amounts.
func (s *MerchantSettlement) Currency() Currency { return objectCurrency(s.raw) }

// CreatedAt returns "Y-m-d H:i:s" in Polish time.
func (s *MerchantSettlement) CreatedAt() string { return stringOrInt(s.raw, "created_at") }

// ExportedAt returns when the transfer was sent to the bank, empty until then.
func (s *MerchantSettlement) ExportedAt() string { return stringOrInt(s.raw, "exported_at") }

// Type returns the type of the settlement; only in Merchants.Settlement, empty on the list.
func (s *MerchantSettlement) Type() PayoutType { return PayoutType(stringOrInt(s.raw, "type")) }

// IsDeclined reports whether the settlement was declined; only in Merchants.Settlement,
// nil on the list.
func (s *MerchantSettlement) IsDeclined() *bool {
	declined, ok := jsonInt(s.raw["declined"])
	if !ok {
		return nil
	}
	return Bool(declined == 1)
}

// Raw returns the object exactly as the API sent it.
func (s *MerchantSettlement) Raw() map[string]any { return s.raw }

// MerchantSettlementDetails is the result of Merchants.Settlement: the header, the
// totals and one page of payments.
type MerchantSettlementDetails struct {
	raw map[string]any
}

// Settlement returns the header.
func (d *MerchantSettlementDetails) Settlement() *MerchantSettlement {
	return newMerchantSettlement(phpObject(d.raw["settlement"]))
}

// Summary returns the totals of the whole settlement.
func (d *MerchantSettlementDetails) Summary() *MerchantSettlementSummary {
	return &MerchantSettlementSummary{raw: phpObject(d.raw["summary"])}
}

// Transactions returns the payments of this page, empty on a page past the end.
func (d *MerchantSettlementDetails) Transactions() []*MerchantSettlementTransaction {
	return models(d.raw, "transactions", newMerchantSettlementTransaction)
}

// Meta returns the pagination of the payments; the next page exists when Meta().HasMore().
func (d *MerchantSettlementDetails) Meta() *PageMeta {
	return pageMetaFromAPI(phpObject(d.raw["meta"]))
}

// Raw returns the decoded response body.
func (d *MerchantSettlementDetails) Raw() map[string]any { return d.raw }

// MerchantSettlementSummary holds the totals of a whole settlement, not of the returned
// page. Amounts are decimal strings in major units.
type MerchantSettlementSummary struct {
	raw map[string]any
}

// Net returns the amount paid out.
func (s *MerchantSettlementSummary) Net() string { return decimalString(s.raw, "net") }

// Fee returns the fee.
func (s *MerchantSettlementSummary) Fee() string { return decimalString(s.raw, "fee") }

// Gross returns the amount before the fee.
func (s *MerchantSettlementSummary) Gross() string { return decimalString(s.raw, "gross") }

// Count returns the number of payments.
func (s *MerchantSettlementSummary) Count() int64 { return jsonIntOrZero(s.raw, "count") }

// Raw returns the object exactly as the API sent it.
func (s *MerchantSettlementSummary) Raw() map[string]any { return s.raw }

// MerchantSettlementTransaction is a payment in a settlement. Amounts are decimal
// strings in major units.
type MerchantSettlementTransaction struct {
	raw map[string]any
}

func newMerchantSettlementTransaction(data map[string]any) *MerchantSettlementTransaction {
	return &MerchantSettlementTransaction{raw: data}
}

// PaymentID returns the transaction id.
func (t *MerchantSettlementTransaction) PaymentID() string { return stringOrInt(t.raw, "payment_id") }

// Date returns "Y-m-d H:i:s" in Polish time.
func (t *MerchantSettlementTransaction) Date() string { return stringOrInt(t.raw, "date") }

// Net returns the amount paid out.
func (t *MerchantSettlementTransaction) Net() string { return decimalString(t.raw, "net") }

// Fee returns the fee.
func (t *MerchantSettlementTransaction) Fee() string { return decimalString(t.raw, "fee") }

// Gross returns the amount before the fee.
func (t *MerchantSettlementTransaction) Gross() string { return decimalString(t.raw, "gross") }

// ServiceID returns the id of the payment point, nil when the API sent none.
func (t *MerchantSettlementTransaction) ServiceID() *int64 {
	return optionalJSONInt(t.raw, "service_id")
}

// ServiceName returns the name of the payment point.
func (t *MerchantSettlementTransaction) ServiceName() string {
	return stringOrInt(t.raw, "service_name")
}

// Custom returns the custom field of the payment.
func (t *MerchantSettlementTransaction) Custom() string { return stringOrInt(t.raw, "custom") }

// IPKSeF returns the KSeF payment identifier, empty when the payment has none.
func (t *MerchantSettlementTransaction) IPKSeF() string { return stringOrInt(t.raw, "ipksef") }

// Raw returns the object exactly as the API sent it.
func (t *MerchantSettlementTransaction) Raw() map[string]any { return t.raw }

// AccountFrame is the address of the seller account view to embed in an iframe on your
// registered domain.
type AccountFrame struct {
	raw map[string]any
}

// EmbedURL returns the address. It contains a secret token and works for a short time;
// every call returns a new one - do not store or log it.
func (f *AccountFrame) EmbedURL() string { return stringOrInt(f.raw, "embed_url") }

// ExpiresAt returns the expiry in ISO 8601.
func (f *AccountFrame) ExpiresAt() string { return stringOrInt(f.raw, "expires_at") }

// Raw returns the decoded response body.
func (f *AccountFrame) Raw() map[string]any { return f.raw }
