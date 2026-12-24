package dpay

import (
	"context"
	"strings"

	"github.com/dpayglobal/dpay-go-sdk/internal/wire"
)

// ConnectPaymentService registers payments on behalf of a seller.
type ConnectPaymentService struct {
	api *connectAPI
}

// Register registers a payment for the seller ref. The request is the same
// RegisterPaymentRequest as in Client, limited to PLN, TransactionTypeTransfers, BLIK
// and online transfers; ConnectFee sets your fee for this payment.
//
// The idempotency key (1-190 printable ASCII characters, per seller) decides whether
// the buyer is charged twice:
//   - after a TransportError or ErrServer repeat the call with the same key and the same
//     data - an already registered payment is returned with IsIdempotentReplay;
//   - an APIError with HTTPStatus 409 and ErrorCode PAYMENT_IN_PROGRESS or
//     PAYMENT_PENDING_RECONCILIATION means that the outcome is not known yet - check
//     the payment before you use another key;
//   - a declined payment (PaymentRejectedError) is replayed for the same key, so a new
//     attempt needs a new key.
//
// The SDK never repeats a request on its own.
func (s *ConnectPaymentService) Register(ctx context.Context, ref string, request *RegisterPaymentRequest, idempotencyKey string) (*RegisteredPayment, error) {
	if err := validateConnectPath(ref, "ref"); err != nil {
		return nil, err
	}
	key, err := connectRegistrationKey(idempotencyKey)
	if err != nil {
		return nil, err
	}
	body, err := request.toConnectBody()
	if err != nil {
		return nil, err
	}
	response, err := s.api.sendBody(ctx, "POST", hostAPIPayments, "/api/v1_0/payments/register", body,
		requestHeader{onBehalfOfHeader, ref}, requestHeader{idempotencyKeyHeader, key})
	if err != nil {
		return nil, err
	}
	if response.status >= 400 {
		return nil, mapAPIError(response)
	}
	data, err := decodeObjectOrFail(response)
	if err != nil {
		return nil, err
	}
	replay := strings.EqualFold(response.header("Idempotent-Replay"), "true")
	if isRejection(data) {
		rejection := paymentRejectedFromAPI(data)
		rejection.IdempotentReplay = replay
		return nil, rejection
	}
	payment := registeredPaymentFromAPI(data, CurrencyPLN)
	payment.replay = replay
	return payment, nil
}

// ConnectFee is the partner fee of one on-behalf payment
// (RegisterPaymentRequest.ConnectFee). It needs an amount or an allocation; both are in PLN.
type ConnectFee struct {
	// Amount is the gross fee charged to the seller instead of the agreed rate; nil
	// keeps the agreed rate, zero means no fee.
	Amount *Money
	// Allocation splits the payment and the fee between the items of the order. It is
	// needed when your terms refund the fee per item; the paid amounts must add up to
	// the payment and the fees to the gross fee.
	Allocation []ConnectFeeAllocation
}

// ConnectFeeAllocation is the part of a payment and of the fee that belongs to one item.
type ConnectFeeAllocation struct {
	// ItemRef is your reference of the item, unique in the payment.
	ItemRef string
	// PaidAmount is the part of the payment.
	PaidAmount Money
	// Fee is the part of the gross fee.
	Fee Money
}

// Validate checks the fee locally: it is not empty and all amounts are in PLN.
func (f *ConnectFee) Validate() error {
	if f.Amount == nil && len(f.Allocation) == 0 {
		return newValidationError("Connect fee needs an amount or an allocation")
	}
	if f.Amount != nil {
		if err := validateConnectMoney(*f.Amount, "Connect fee amount"); err != nil {
			return err
		}
	}
	for _, item := range f.Allocation {
		if err := validateConnectMoney(item.PaidAmount, "Allocated amount"); err != nil {
			return err
		}
		if err := validateConnectMoney(item.Fee, "Allocated fee"); err != nil {
			return err
		}
	}
	return nil
}

func (f *ConnectFee) toBody() *wire.Body {
	body := wire.NewBody()
	if f.Amount != nil {
		body.Set("fee_amount_minor", f.Amount.Minor())
	}
	if len(f.Allocation) > 0 {
		allocation := make([]*wire.Body, 0, len(f.Allocation))
		for _, item := range f.Allocation {
			entry := wire.NewBody()
			entry.Set("item_ref", item.ItemRef)
			entry.Set("paid_amount_minor", item.PaidAmount.Minor())
			entry.Set("fee_gross_minor", item.Fee.Minor())
			allocation = append(allocation, entry)
		}
		body.Set("fee_allocation", allocation)
	}
	return body
}

// ConnectRefundService refunds payments registered on behalf of a seller. As of this
// version the API executes them only in the sandbox; for a live payment it answers with
// ErrInvalidRequest and the code CONNECT_LIVE_REFUND_NOT_READY.
type ConnectRefundService struct {
	api *connectAPI
}

// Create orders a refund for the seller ref, or returns the current state of the one
// ordered with this key.
//
// A failed refund is a result, not an error: check ConnectRefund.IsFailed. While it is
// pending, after a TransportError and after ErrServer repeat the call with the same key
// and the same request. A changed amount or reason under the same key is a conflict
// (REFUND_IDEMPOTENCY_CONFLICT), and leaving the amount out is not the same as giving the
// full amount. The SDK never repeats a request on its own.
//
// idempotencyKey has 1-100 characters: letters, digits, "_", ".", ":" and "-"; it is
// unique across all your sellers.
func (s *ConnectRefundService) Create(ctx context.Context, ref string, request *ConnectRefundRequest, idempotencyKey string) (*ConnectRefund, error) {
	if err := validateConnectOperationKey(idempotencyKey); err != nil {
		return nil, err
	}
	response, err := s.send(ctx, "/api/v1/pbl/refund", ref, request, requestHeader{idempotencyKeyHeader, idempotencyKey})
	if err != nil {
		return nil, err
	}
	// The outcome of a refund, also a failed one (409), has an object under "refund"; an
	// error has false there.
	data, _ := response.decodeJSONObject()
	if objectOrNil(data, "refund") != nil && (response.status < 300 || response.status == 409) {
		return &ConnectRefund{raw: data}, nil
	}
	if response.status >= 400 {
		return nil, mapAPIError(response)
	}
	return nil, unexpectedResponseError("Unexpected refund response", response)
}

// Preview shows how the refund would be financed, without ordering it.
func (s *ConnectRefundService) Preview(ctx context.Context, ref string, request *ConnectRefundRequest) (*ConnectRefundPreview, error) {
	response, err := s.send(ctx, "/api/v1/pbl/check-refund-availability", ref, request)
	if err != nil {
		return nil, err
	}
	if response.status >= 400 {
		return nil, mapAPIError(response)
	}
	data, err := decodeObjectOrFail(response)
	if err != nil {
		return nil, err
	}
	if objectOrNil(data, "preview") == nil {
		return nil, unexpectedResponseError("Unexpected refund preview response", response)
	}
	return &ConnectRefundPreview{raw: data}, nil
}

func (s *ConnectRefundService) send(ctx context.Context, path, ref string, request *ConnectRefundRequest, headers ...requestHeader) (apiResponse, error) {
	if err := validateConnectPath(ref, "ref"); err != nil {
		return apiResponse{}, err
	}
	body, err := request.toBody()
	if err != nil {
		return apiResponse{}, err
	}
	headers = append([]requestHeader{{onBehalfOfHeader, ref}}, headers...)
	return s.api.sendBody(ctx, "POST", hostPanel, path, body, headers...)
}

// ConnectRefundRequest describes a refund of an on-behalf payment, for Refunds.Create
// and Refunds.Preview.
type ConnectRefundRequest struct {
	// TransactionID is RegisteredPayment.TransactionID.
	TransactionID string
	// Amount is in PLN; nil refunds everything not refunded yet.
	Amount *Money
	Reason *string
	// ItemRefunds are the parts of the refund that belong to single items. Only for
	// payments registered with ConnectFee.Allocation; they must add up to the refund.
	ItemRefunds []ConnectItemRefund
}

// ConnectItemRefund is the part of a refund that belongs to one item.
type ConnectItemRefund struct {
	// ItemRef is ConnectFeeAllocation.ItemRef of the item.
	ItemRef string
	Amount  Money
}

func (r *ConnectRefundRequest) toBody() (*wire.Body, error) {
	if r == nil {
		return nil, newValidationError("Refund request is required")
	}
	body := wire.NewBody()
	body.Set("transaction_id", r.TransactionID)
	if r.Amount != nil {
		if err := validateConnectMoney(*r.Amount, "Refund amount"); err != nil {
			return nil, err
		}
		body.Set("value", r.Amount.String())
	}
	body.SetIfNotNil("reason", r.Reason)
	if len(r.ItemRefunds) > 0 {
		items := make([]*wire.Body, 0, len(r.ItemRefunds))
		for _, item := range r.ItemRefunds {
			if err := validateConnectMoney(item.Amount, "Item refund amount"); err != nil {
				return nil, err
			}
			entry := wire.NewBody()
			entry.Set("item_ref", item.ItemRef)
			entry.Set("amount_minor", item.Amount.Minor())
			items = append(items, entry)
		}
		body.Set("item_refunds", items)
	}
	return body, nil
}

// ConnectPayoutService pays out the balance of a seller.
type ConnectPayoutService struct {
	api *connectAPI
}

// Create orders a payout of the whole available balance to the seller's account on file.
//
// A failed payout is a result, not an error: check ConnectPayoutResult.IsFailed. After a
// TransportError or ErrServer repeat the call with the same key: when the seller's channel
// has Connect terms, the same payout is returned with its current status. Other sellers
// have no such protection - the API ignores the key there, and a repeat after the first
// payout has finished orders another one. A new attempt after a failed payout needs a new
// key. The SDK never repeats a request on its own.
//
// idempotencyKey has 1-100 characters: letters, digits, "_", ".", ":" and "-"; it is
// unique across all your sellers.
func (s *ConnectPayoutService) Create(ctx context.Context, ref, idempotencyKey string) (*ConnectPayoutResult, error) {
	path, err := sellerPath("/merchants", ref, "/payouts")
	if err != nil {
		return nil, err
	}
	if err := validateConnectOperationKey(idempotencyKey); err != nil {
		return nil, err
	}
	response, err := s.api.sendBody(ctx, "POST", hostPanel, connectPartnerAPI+path, wire.NewBody(),
		requestHeader{idempotencyKeyHeader, idempotencyKey})
	if err != nil {
		return nil, err
	}
	// A failed payout (409) has an object under "payout"; an error has false there, or no
	// such key.
	data, _ := response.decodeJSONObject()
	failedPayout := response.status == 409 && objectOrNil(data, "payout") != nil
	if response.status >= 400 && !failedPayout {
		return nil, mapAPIError(response)
	}
	if _, ok := data["status"].(string); !ok {
		return nil, unexpectedResponseError("Unexpected payout response", response)
	}
	return &ConnectPayoutResult{raw: data}, nil
}

// ConnectRefund is the result of Refunds.Create. A failed refund is a result too, not an
// error: check IsFailed. While IsPending, repeat the identical request with the same key to
// refresh the status, or wait for the refund.succeeded or refund.failed event.
type ConnectRefund struct {
	raw map[string]any
}

func (r *ConnectRefund) refund() map[string]any { return phpObject(r.raw["refund"]) }

// ID returns the refund id, equal to RefundObject.ID in refund.* events.
func (r *ConnectRefund) ID() string { return stringOrInt(r.refund(), "id") }

// Status returns the refund status, preserved verbatim even when unknown.
func (r *ConnectRefund) Status() ConnectRefundStatus {
	return ConnectRefundStatus(stringOrInt(r.refund(), "status"))
}

// Missing returns what is missing while the status is pending_funding, nil when the API
// sent nothing.
func (r *ConnectRefund) Missing() *ConnectRefundMissing {
	return model(r.refund(), "missing", newConnectRefundMissing)
}

// IsSucceeded reports whether the refund was executed.
func (r *ConnectRefund) IsSucceeded() bool { return r.Status() == ConnectRefundStatusSucceeded }

// IsFailed reports whether the refund failed for good.
func (r *ConnectRefund) IsFailed() bool { return r.Status() == ConnectRefundStatusFailed }

// IsFinal reports whether the status will not change any more.
func (r *ConnectRefund) IsFinal() bool { return r.IsSucceeded() || r.IsFailed() }

// IsPending reports that the outcome is not known yet - also for a status this SDK
// version does not know.
func (r *ConnectRefund) IsPending() bool { return !r.IsFinal() }

// Raw returns the decoded response body.
func (r *ConnectRefund) Raw() map[string]any { return r.raw }

// ConnectRefundMissing is the money missing to execute a refund, in minor units
// (grosze). Zeros when nothing is missing.
type ConnectRefundMissing struct {
	raw map[string]any
}

func newConnectRefundMissing(data map[string]any) *ConnectRefundMissing {
	return &ConnectRefundMissing{raw: data}
}

// SellerMissingMinor returns the part missing on the seller's side.
func (m *ConnectRefundMissing) SellerMissingMinor() int64 {
	return jsonIntOrZero(m.raw, "seller_missing_minor")
}

// OperatorMissingMinor returns the part missing on the partner's side.
func (m *ConnectRefundMissing) OperatorMissingMinor() int64 {
	return jsonIntOrZero(m.raw, "operator_missing_minor")
}

// Raw returns the object exactly as the API sent it.
func (m *ConnectRefundMissing) Raw() map[string]any { return m.raw }

// ConnectRefundPreview is the result of Refunds.Preview. Nothing is ordered or reserved.
type ConnectRefundPreview struct {
	raw map[string]any
}

func (p *ConnectRefundPreview) preview() map[string]any { return phpObject(p.raw["preview"]) }

// CanRequest reports whether the refund can be ordered now.
func (p *ConnectRefundPreview) CanRequest() bool { return isTrue(p.preview(), "can_request") }

// Reason returns why the refund cannot be ordered now, e.g. REFUND_IN_PROGRESS; the list
// is open.
func (p *ConnectRefundPreview) Reason() string { return stringOrInt(p.preview(), "reason") }

// FundingStatus returns sufficient, or pending_funding when the refund would wait for
// money - see Missing.
func (p *ConnectRefundPreview) FundingStatus() string {
	return stringOrInt(p.preview(), "funding_status")
}

// Missing returns the missing money, nil when the API sent nothing.
func (p *ConnectRefundPreview) Missing() *ConnectRefundMissing {
	return model(p.preview(), "missing", newConnectRefundMissing)
}

// Plan returns how the refund would be financed, nil when CanRequest is false.
func (p *ConnectRefundPreview) Plan() *ConnectRefundPlan {
	return model(p.preview(), "plan", func(data map[string]any) *ConnectRefundPlan {
		return &ConnectRefundPlan{raw: data}
	})
}

// RefundID returns the id of the refund already in progress, empty when there is none.
func (p *ConnectRefundPreview) RefundID() string { return stringOrInt(p.preview(), "refund_id") }

// RefundStatus returns the status of the refund already in progress, empty when there is none.
func (p *ConnectRefundPreview) RefundStatus() ConnectRefundStatus {
	return ConnectRefundStatus(stringOrInt(p.preview(), "status"))
}

// Raw returns the decoded response body.
func (p *ConnectRefundPreview) Raw() map[string]any { return p.raw }

// ConnectRefundPlan is how a refund would be financed. Amounts are in minor units
// (grosze); further fields are in Raw.
type ConnectRefundPlan struct {
	raw map[string]any
}

// Model returns marketplace or isv.
func (p *ConnectRefundPlan) Model() string { return stringOrInt(p.raw, "model") }

// Currency returns the currency of the amounts.
func (p *ConnectRefundPlan) Currency() Currency { return objectCurrency(p.raw) }

// RefundPolicy returns retain, proportional or item_allocated.
func (p *ConnectRefundPlan) RefundPolicy() string { return stringOrInt(p.raw, "refund_policy") }

// RefundMinor returns the amount of this refund.
func (p *ConnectRefundPlan) RefundMinor() int64 { return jsonIntOrZero(p.raw, "refund_minor") }

// FeeRefundNetMinor returns the net part of FeeRefundGrossMinor.
func (p *ConnectRefundPlan) FeeRefundNetMinor() int64 {
	return jsonIntOrZero(p.raw, "fee_refund_net_minor")
}

// FeeRefundVATMinor returns the VAT part of FeeRefundGrossMinor.
func (p *ConnectRefundPlan) FeeRefundVATMinor() int64 {
	return jsonIntOrZero(p.raw, "fee_refund_vat_minor")
}

// FeeRefundGrossMinor returns the part of the seller fee returned with this refund.
func (p *ConnectRefundPlan) FeeRefundGrossMinor() int64 {
	return jsonIntOrZero(p.raw, "fee_refund_gross_minor")
}

// FeeTaxCode returns the tax code of the fee, empty when the API sent none.
func (p *ConnectRefundPlan) FeeTaxCode() string { return stringOrInt(p.raw, "fee_tax_code") }

// SellerFeeAdjustmentMinor is zero or negative.
func (p *ConnectRefundPlan) SellerFeeAdjustmentMinor() int64 {
	return jsonIntOrZero(p.raw, "seller_fee_adjustment_minor")
}

// SellerFundingMinor returns the part paid by the seller; with OperatorFundingMinor it
// adds up to RefundMinor.
func (p *ConnectRefundPlan) SellerFundingMinor() int64 {
	return jsonIntOrZero(p.raw, "seller_funding_minor")
}

// OperatorFundingMinor returns the part paid by the partner.
func (p *ConnectRefundPlan) OperatorFundingMinor() int64 {
	return jsonIntOrZero(p.raw, "operator_funding_minor")
}

// CumulativeRefundedMinor returns the amount refunded so far, this refund included.
func (p *ConnectRefundPlan) CumulativeRefundedMinor() int64 {
	return jsonIntOrZero(p.raw, "cumulative_refunded_minor")
}

// CumulativeFeeRefundedMinor returns the fee refunded so far, this refund included.
func (p *ConnectRefundPlan) CumulativeFeeRefundedMinor() int64 {
	return jsonIntOrZero(p.raw, "cumulative_fee_refunded_minor")
}

// CumulativeFeeVATRefundedMinor returns the VAT part of CumulativeFeeRefundedMinor.
func (p *ConnectRefundPlan) CumulativeFeeVATRefundedMinor() int64 {
	return jsonIntOrZero(p.raw, "cumulative_fee_vat_refunded_minor")
}

// ItemRefunds returns the items, empty outside the item_allocated policy.
func (p *ConnectRefundPlan) ItemRefunds() []*ConnectRefundPlanItem {
	return models(p.raw, "item_refunds", func(data map[string]any) *ConnectRefundPlanItem {
		return &ConnectRefundPlanItem{raw: data}
	})
}

// Raw returns the object exactly as the API sent it.
func (p *ConnectRefundPlan) Raw() map[string]any { return p.raw }

// ConnectRefundPlanItem is an item of a refund plan (only with the item_allocated
// policy). Amounts are in minor units (grosze).
type ConnectRefundPlanItem struct {
	raw map[string]any
}

// ItemRef returns your reference of the item.
func (i *ConnectRefundPlanItem) ItemRef() string { return stringOrInt(i.raw, "item_ref") }

// AmountMinor returns the refunded amount of the item.
func (i *ConnectRefundPlanItem) AmountMinor() int64 { return jsonIntOrZero(i.raw, "amount_minor") }

// FeeRefundGrossMinor returns the returned part of the fee of the item.
func (i *ConnectRefundPlanItem) FeeRefundGrossMinor() int64 {
	return jsonIntOrZero(i.raw, "fee_refund_gross_minor")
}

// FeeRefundVATMinor returns the VAT part of FeeRefundGrossMinor.
func (i *ConnectRefundPlanItem) FeeRefundVATMinor() int64 {
	return jsonIntOrZero(i.raw, "fee_refund_vat_minor")
}

// FeeRefundNetMinor returns the net part of FeeRefundGrossMinor.
func (i *ConnectRefundPlanItem) FeeRefundNetMinor() int64 {
	return jsonIntOrZero(i.raw, "fee_refund_net_minor")
}

// CumulativeRefundedMinor returns the amount of the item refunded so far.
func (i *ConnectRefundPlanItem) CumulativeRefundedMinor() int64 {
	return jsonIntOrZero(i.raw, "cumulative_refunded_minor")
}

// CumulativeFeeRefundedMinor returns the fee of the item refunded so far.
func (i *ConnectRefundPlanItem) CumulativeFeeRefundedMinor() int64 {
	return jsonIntOrZero(i.raw, "cumulative_fee_refunded_minor")
}

// Raw returns the object exactly as the API sent it.
func (i *ConnectRefundPlanItem) Raw() map[string]any { return i.raw }

// ConnectPayoutResult is the result of Payouts.Create. The API has two answers, depending
// on the terms of the seller's channel:
//   - with a payout object: Payout is not nil, and a failed payout is a result too, not an
//     error - check IsFailed;
//   - without it: Status is queued or in_progress, with Message and (when queued)
//     Available. Such a payout is not protected by the idempotency key.
type ConnectPayoutResult struct {
	raw map[string]any
}

// Status returns success, pending, error, queued or in_progress; the list is open. For a
// payout object see its own status.
func (r *ConnectPayoutResult) Status() string { return stringOrInt(r.raw, "status") }

// Payout returns the payout object, nil when the API sent none.
func (r *ConnectPayoutResult) Payout() *ConnectPayout {
	return model(r.raw, "payout", func(data map[string]any) *ConnectPayout { return &ConnectPayout{raw: data} })
}

// Available returns the balance ordered for payout; only in the answer without a payout
// object, else nil.
func (r *ConnectPayoutResult) Available() *MerchantBalance {
	return model(r.raw, "available", newMerchantBalance)
}

// Message returns the message of the answer without a payout object.
func (r *ConnectPayoutResult) Message() string { return stringOrInt(r.raw, "message") }

// IsSimulated is true in the sandbox answer without a payout object: no transfer is made.
func (r *ConnectPayoutResult) IsSimulated() bool { return isTrue(r.raw, "simulated") }

// IsSucceeded reports whether the payout was executed.
func (r *ConnectPayoutResult) IsSucceeded() bool {
	payout := r.Payout()
	return payout != nil && payout.Status() == ConnectPayoutStatusSucceeded
}

// IsFailed reports whether the payout failed for good.
func (r *ConnectPayoutResult) IsFailed() bool {
	payout := r.Payout()
	return payout != nil && payout.Status() == ConnectPayoutStatusFailed
}

// IsFinal reports whether the status will not change any more.
func (r *ConnectPayoutResult) IsFinal() bool { return r.IsSucceeded() || r.IsFailed() }

// IsPending reports that the payout was accepted and its outcome is not known yet - also
// for a status this SDK version does not know.
func (r *ConnectPayoutResult) IsPending() bool { return !r.IsFinal() }

// Raw returns the decoded response body.
func (r *ConnectPayoutResult) Raw() map[string]any { return r.raw }

// ConnectPayout is a payout ordered with an idempotency key.
type ConnectPayout struct {
	raw map[string]any
}

// ID returns the payout id.
func (p *ConnectPayout) ID() string { return stringOrInt(p.raw, "id") }

// Status returns the payout status, preserved verbatim even when unknown.
func (p *ConnectPayout) Status() ConnectPayoutStatus {
	return ConnectPayoutStatus(stringOrInt(p.raw, "status"))
}

// Amount returns a decimal string in major units, e.g. 90.00.
func (p *ConnectPayout) Amount() string { return decimalString(p.raw, "amount") }

// Currency returns the currency of the amount.
func (p *ConnectPayout) Currency() Currency { return objectCurrency(p.raw) }

// Account returns the masked account number of the seller, empty when the API sent none.
func (p *ConnectPayout) Account() string { return stringOrInt(p.raw, "account") }

// Raw returns the object exactly as the API sent it.
func (p *ConnectPayout) Raw() map[string]any { return p.raw }
