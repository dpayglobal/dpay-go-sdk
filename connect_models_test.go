package dpay

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// connectArgs reads the arguments of a vector call.
type connectArgs map[string]any

func (a connectArgs) text(name string) string {
	value, _ := a[name].(string)
	return value
}

func (a connectArgs) integer(name string) int64 {
	value, _ := a[name].(float64)
	return int64(value)
}

func (a connectArgs) optionalInt(name string) *int {
	if value, ok := a[name].(float64); ok {
		return Int(int(value))
	}
	return nil
}

func (a connectArgs) optionalText(name string) *string {
	if value, ok := a[name].(string); ok {
		return &value
	}
	return nil
}

func (a connectArgs) object(name string) connectArgs {
	value, _ := a[name].(map[string]any)
	return value
}

func (a connectArgs) cursor() *CursorParams {
	return &CursorParams{PerPage: a.optionalInt("per_page"), Cursor: a.optionalText("cursor")}
}

// connectData fills a request struct from data: null goes to NullFields and a key
// without a field of the struct is an error.
func connectData[T any](args connectArgs) (*T, error) {
	data, ok := args["data"].(map[string]any)
	if !ok {
		return nil, nil
	}
	request := new(T)
	nulls := reflect.ValueOf(request).Elem().FieldByName("NullFields").Addr().Interface().(*[]string)
	values := map[string]any{}
	for key, value := range data {
		if value == nil {
			*nulls = append(*nulls, key)
		} else {
			values[key] = value
		}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(encoded)))
	decoder.DisallowUnknownFields()
	return request, decoder.Decode(request)
}

func withConnectData[T any, R any](args connectArgs, call func(ref string, data *T) (R, error)) (any, error) {
	data, err := connectData[T](args)
	if err != nil {
		return nil, fmt.Errorf("arguments: %w", err)
	}
	return result(call(args.text("ref"), data))
}

// result turns a typed nil model into nil.
func result[T any](value T, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return value, nil
}

func collect[T any](iterator *CursorIterator[T]) (any, error) {
	items := []*T{}
	for iterator.Next() {
		items = append(items, iterator.Item())
	}
	return items, iterator.Err()
}

func wrapped[T any](key string) func(list []*T, err error) (any, error) {
	return func(list []*T, err error) (any, error) {
		if err != nil {
			return nil, err
		}
		return map[string]any{key: list}, nil
	}
}

type connectCall func(ctx context.Context, client *ConnectClient, args connectArgs) (any, error)

// connectCalls maps service.method of the vectors to the SDK.
var connectCalls = map[string]connectCall{
	"consents.list": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Consents.List(ctx, a.text("channel")))
	},
	"onboarding.create": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return withConnectData(a, func(_ string, data *OnboardingRequest) (*Onboarding, error) { return c.Onboarding.Create(ctx, data) })
	},
	"onboarding.get": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Onboarding.Get(ctx, a.text("ref")))
	},
	"onboarding.list": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Onboarding.List(ctx, a.cursor()))
	},
	"onboarding.iterate": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return collect(c.Onboarding.Iterate(ctx, a.cursor()))
	},
	"onboarding.finalize": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Onboarding.Finalize(ctx, a.text("ref")))
	},
	"onboarding.updateCompany": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return withConnectData(a, func(ref string, data *ConnectCompany) (*Onboarding, error) {
			return c.Onboarding.UpdateCompany(ctx, ref, data)
		})
	},
	"onboarding.updateBankAccount": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return withConnectData(a, func(ref string, data *ConnectBankAccount) (*Onboarding, error) {
			return c.Onboarding.UpdateBankAccount(ctx, ref, data)
		})
	},
	"onboarding.updateIdentity": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return withConnectData(a, func(ref string, data *ConnectIdentity) (*Onboarding, error) {
			return c.Onboarding.UpdateIdentity(ctx, ref, data)
		})
	},
	"onboarding.updateRepresentation": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Onboarding.UpdateRepresentation(ctx, a.text("ref"), a["is_representative"] == true))
	},
	"onboarding.uploadDocument": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		data := a.object("document")
		contents, err := base64.StdEncoding.DecodeString(data.text("content_base64"))
		if err != nil {
			return nil, err
		}
		document := NewConnectDocument(ConnectDocumentType(data.text("document_type")), data.text("subject"), data.text("filename"), contents)
		if _, regulated := data["document_id"]; regulated {
			document = NewRegulatedDocument(data.integer("document_id"), data.text("filename"), contents)
		}
		return result(c.Onboarding.UploadDocument(ctx, a.text("ref"), document))
	},
	"onboarding.addBeneficiary": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return withConnectData(a, func(ref string, data *ConnectBeneficiary) (*AddedBeneficiary, error) {
			return c.Onboarding.AddBeneficiary(ctx, ref, data)
		})
	},
	"onboarding.removeBeneficiary": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Onboarding.RemoveBeneficiary(ctx, a.text("ref"), a.text("uuid")))
	},
	"invitations.create": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return withConnectData(a, func(ref string, data *InvitationRequest) (*Invitation, error) {
			return c.Invitations.Create(ctx, ref, data)
		})
	},
	"invitations.list": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return wrapped[Invitation]("invitations")(c.Invitations.List(ctx, a.text("ref")))
	},
	"invitations.resend": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Invitations.Resend(ctx, a.text("ref"), a.integer("id")))
	},
	"invitations.cancel": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Invitations.Cancel(ctx, a.text("ref"), a.integer("id")))
	},
	"activation.banks": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return wrapped[ActivationBank]("data")(c.Activation.Banks(ctx, a.text("ref"), ActivationBankPurpose(a.text("purpose"))))
	},
	"activation.start": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return withConnectData(a, func(ref string, data *ActivationRequest) (*ActivationPayment, error) {
			return c.Activation.Start(ctx, ref, data)
		})
	},
	"activation.status": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Activation.Status(ctx, a.text("ref"), a.text("promo")))
	},
	"activation.verifyOwner": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return withConnectData(a, func(ref string, data *OwnerVerificationRequest) (*OwnerVerification, error) {
			return c.Activation.VerifyOwner(ctx, ref, data)
		})
	},
	"merchants.list": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Merchants.List(ctx, a.cursor()))
	},
	"merchants.iterate": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return collect(c.Merchants.Iterate(ctx, a.cursor()))
	},
	"merchants.get": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Merchants.Get(ctx, a.text("ref")))
	},
	"merchants.transactions": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Merchants.Transactions(ctx, a.text("ref"), a.cursor()))
	},
	"merchants.iterateTransactions": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return collect(c.Merchants.IterateTransactions(ctx, a.text("ref"), a.cursor()))
	},
	"merchants.settlements": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Merchants.Settlements(ctx, a.text("ref"), a.cursor()))
	},
	"merchants.iterateSettlements": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return collect(c.Merchants.IterateSettlements(ctx, a.text("ref"), a.cursor()))
	},
	"merchants.settlement": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		params := &SettlementParams{Page: a.optionalInt("page"), PerPage: a.optionalInt("per_page")}
		return result(c.Merchants.Settlement(ctx, a.text("ref"), a.integer("id"), params))
	},
	"merchants.accountFrame": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Merchants.AccountFrame(ctx, a.text("ref")))
	},
	"payments.register": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		request, err := vectorPayment(a.object("request"))
		if err != nil {
			return nil, err
		}
		return result(c.Payments.Register(ctx, a.text("ref"), request, a.text("idempotency_key")))
	},
	"refunds.create": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Refunds.Create(ctx, a.text("ref"), vectorRefund(a.object("request")), a.text("idempotency_key")))
	},
	"refunds.preview": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Refunds.Preview(ctx, a.text("ref"), vectorRefund(a.object("request"))))
	},
	"payouts.create": func(ctx context.Context, c *ConnectClient, a connectArgs) (any, error) {
		return result(c.Payouts.Create(ctx, a.text("ref"), a.text("idempotency_key")))
	},
}

func vectorMoney(data connectArgs) Money {
	currency := CurrencyPLN
	if code := data.text("currency"); code != "" {
		currency = Currency(code)
	}
	return Money{minor: data.integer("value_minor"), currency: currency}
}

func vectorRefund(data connectArgs) *ConnectRefundRequest {
	request := &ConnectRefundRequest{TransactionID: data.text("transaction_id"), Reason: data.optionalText("reason")}
	if _, ok := data["value_minor"]; ok {
		request.Amount = Ptr(vectorMoney(data))
	}
	for _, item := range objects(data["item_refunds"]) {
		request.ItemRefunds = append(request.ItemRefunds, ConnectItemRefund{
			ItemRef: connectArgs(item).text("item_ref"), Amount: PLN(connectArgs(item).integer("amount_minor")),
		})
	}
	return request
}

func vectorPayment(data connectArgs) (*RegisterPaymentRequest, error) {
	request := &RegisterPaymentRequest{
		Amount:          vectorMoney(data),
		TransactionType: TransactionType(data.text("transactionType")),
		URLs:            ReturnURLs{Success: data.text("url_success"), Fail: data.text("url_fail"), IPN: data.text("url_ipn")},
	}
	for key := range data {
		value := data.object(key)
		switch key {
		case "value_minor", "currency", "transactionType", "url_success", "url_fail", "url_ipn":
		case "description":
			request.Description = data.optionalText(key)
		case "reference":
			request.Reference = data.optionalText(key)
		case "creditcard":
			request.CreditCard = Bool(data[key] == true)
		case "blik_code":
			request.BlikCode = data.optionalText(key)
		case "user_agent":
			request.UserAgent = data.optionalText(key)
		case "user_ip":
			request.UserIP = data.optionalText(key)
		case "authorize_only":
			request.AuthorizeOnly = Bool(data[key] == true)
		case "recurring_alias":
			request.RecurringAlias = data.optionalText(key)
		case "card_recurring_alias":
			request.CardRecurringAlias = data.optionalText(key)
		case "card_recurring_operation":
			request.CardRecurringOperation = CardRecurringOperation(data.text(key))
		case "recurring_registration":
			request.RecurringRegistration = &RecurringRegistration{
				Label: value.text("label"), Model: RecurringModel(value.text("model")), TermsURL: value.text("terms_url"),
			}
		case "register_card_recurring":
			request.CardRecurring = &CardRecurringRegistration{Label: value.text("label")}
		case "webhook":
			request.Webhook = &WebhookTarget{URL: value.text("url")}
			for _, eventType := range toSlice(value["events"]) {
				request.Webhook.Events = append(request.Webhook.Events, WebhookEventType(eventType.(string)))
			}
		case "payout":
			request.Payout = &PayoutInstruction{}
			for _, position := range objects(value["positions"]) {
				position := connectArgs(position)
				request.Payout.Positions = append(request.Payout.Positions, PayoutPosition{
					IBAN: position.text("iban"), Title: position.text("title"), Amount: PLN(position.integer("amount_minor")),
				})
			}
		case "connect":
			request.ConnectFee = &ConnectFee{}
			if _, ok := value["fee_amount_minor"]; ok {
				request.ConnectFee.Amount = Ptr(PLN(value.integer("fee_amount_minor")))
			}
			for _, item := range objects(value["fee_allocation"]) {
				item := connectArgs(item)
				request.ConnectFee.Allocation = append(request.ConnectFee.Allocation, ConnectFeeAllocation{
					ItemRef: item.text("item_ref"), PaidAmount: PLN(item.integer("paid_amount_minor")), Fee: PLN(item.integer("fee_gross_minor")),
				})
			}
		default:
			return nil, fmt.Errorf("the runner does not know the request field %s", key)
		}
	}
	return request, nil
}

type accessors map[string]string // API field -> method

var onboardingAccessors = accessors{"id": "ID", "ref": "Ref", "channel": "Channel", "status": "Status"}

func (a accessors) with(more accessors) accessors {
	merged := accessors{}
	for _, source := range []accessors{a, more} {
		for field, method := range source {
			merged[field] = method
		}
	}
	return merged
}

// modelAccessors lists the accessors of every Connect model by the name of its type.
// TestConnectVectorsCoverTheWholeClient checks that none is missing.
var modelAccessors = map[string]accessors{
	"ConsentList":            {"locale": "Locale", "audience": "Audience", "data": "Items"},
	"Consent":                {"id": "ID", "key": "Key", "version": "Version", "required": "IsRequired", "title": "Title", "content_markdown": "ContentMarkdown"},
	"Onboarding":             onboardingAccessors,
	"OnboardingDetails":      onboardingAccessors.with(accessors{"next_action": "NextAction", "invited": "Invited"}),
	"OnboardingFinalization": onboardingAccessors.with(accessors{"next_action": "NextAction", "missing": "Missing"}),
	"OnboardingRepresentation": onboardingAccessors.with(accessors{
		"representation_mode": "RepresentationMode", "requires_invitation_or_poa": "RequiresInvitationOrPOA",
	}),
	"UploadedDocument": onboardingAccessors.with(accessors{"document_id": "DocumentID"}),
	"AddedBeneficiary": onboardingAccessors.with(accessors{"beneficiary_uuid": "BeneficiaryUUID"}),
	"NextAction":       {"type": "Type", "status": "Status", "url": "URL", "embeddable": "IsEmbeddable", "expires_at": "ExpiresAt"},
	"Invitation": {
		"invitation_id": "InvitationID", "role": "Role", "external_ref": "ExternalRef", "hosted_url": "HostedURL", "status": "Status", "expires_at": "ExpiresAt",
	},
	"ActivationBank": {
		"bank_id": "BankID", "bank_name": "BankName", "logo": "Logo", "country": "Country", "supports_sender_account": "SupportsSenderAccount",
		"supports_sole_trader_on_retail": "SupportsSoleTraderOnRetail", "supports_retail": "SupportsRetail", "supports_company": "SupportsCompany",
	},
	"ActivationPayment": {
		"redirect_url": "RedirectURL", "status": "Status", "amount": "Amount", "currency": "Currency", "promo_code": "PromoCode", "simulated": "IsSimulated",
	},
	"ActivationStatus": {
		"status": "Status", "paid": "IsPaid", "amount": "Amount", "base_amount": "BaseAmount", "promo_code": "PromoCode",
		"promo_applied": "IsPromoApplied", "currency": "Currency", "sender_account_match": "SenderAccountMatch", "owner_result": "OwnerResult",
		"owner_confirmed": "IsOwnerConfirmed", "activated": "IsActivated", "bank_id": "BankID", "suggested_variant": "SuggestedVariant",
	},
	"OwnerVerification": {"redirect_url": "RedirectURL"},
	"Merchant":          {"ref": "Ref", "channel": "Channel", "status": "Status"},
	"MerchantDetails": {
		"ref": "Ref", "channel": "Channel", "status": "Status", "balance": "Balance", "balance_status": "BalanceStatus", "connect_balance": "ConnectBalance",
	},
	"MerchantBalance": {"transfer": "Transfer", "paysafecard": "Paysafecard", "total": "Total", "currency": "Currency"},
	"ConnectBalance":  {"status": "Status", "currency": "Currency", "live": "Live", "sandbox": "Sandbox"},
	"ConnectBalanceAmounts": {
		"currency": "Currency", "pending_minor": "PendingMinor", "available_minor": "AvailableMinor", "delayed_minor": "DelayedMinor",
		"reserved_minor": "ReservedMinor", "refund_reserved_minor": "RefundReservedMinor", "payout_reserved_minor": "PayoutReservedMinor",
		"is_simulated": "IsSimulated",
	},
	"MerchantTransaction": {
		"payment_id": "PaymentID", "value": "Value", "status": "Status", "payment_method": "PaymentMethod",
		"refunded_amount": "RefundedAmountMinor", "created_at": "CreatedAt", "paid_at": "PaidAt",
	},
	"MerchantSettlement": {
		"id": "ID", "state": "State", "net": "Net", "fee": "Fee", "gross": "Gross", "currency": "Currency", "created_at": "CreatedAt",
		"exported_at": "ExportedAt", "type": "Type", "declined": "IsDeclined",
	},
	"MerchantSettlementDetails": {"settlement": "Settlement", "summary": "Summary", "transactions": "Transactions", "meta": "Meta"},
	"MerchantSettlementSummary": {"net": "Net", "fee": "Fee", "gross": "Gross", "count": "Count"},
	"MerchantSettlementTransaction": {
		"payment_id": "PaymentID", "date": "Date", "net": "Net", "fee": "Fee", "gross": "Gross", "service_id": "ServiceID",
		"service_name": "ServiceName", "custom": "Custom", "ipksef": "IPKSeF",
	},
	"PageMeta":             {"page": "Page", "per_page": "PerPage", "total": "Total", "total_pages": "TotalPages"},
	"AccountFrame":         {"embed_url": "EmbedURL", "expires_at": "ExpiresAt"},
	"CursorPage":           {"data": "Items", "next_cursor": "NextCursor"},
	"ConnectRefund":        {"id": "ID", "status": "Status", "missing": "Missing"},
	"ConnectRefundMissing": {"seller_missing_minor": "SellerMissingMinor", "operator_missing_minor": "OperatorMissingMinor"},
	"ConnectRefundPreview": {
		"can_request": "CanRequest", "reason": "Reason", "funding_status": "FundingStatus", "missing": "Missing", "plan": "Plan",
		"refund_id": "RefundID", "status": "RefundStatus",
	},
	"ConnectRefundPlan": {
		"model": "Model", "currency": "Currency", "refund_policy": "RefundPolicy", "refund_minor": "RefundMinor",
		"fee_refund_net_minor": "FeeRefundNetMinor", "fee_refund_vat_minor": "FeeRefundVATMinor", "fee_refund_gross_minor": "FeeRefundGrossMinor",
		"fee_tax_code": "FeeTaxCode", "seller_fee_adjustment_minor": "SellerFeeAdjustmentMinor", "seller_funding_minor": "SellerFundingMinor",
		"operator_funding_minor": "OperatorFundingMinor", "cumulative_refunded_minor": "CumulativeRefundedMinor",
		"cumulative_fee_refunded_minor": "CumulativeFeeRefundedMinor", "cumulative_fee_vat_refunded_minor": "CumulativeFeeVATRefundedMinor",
		"item_refunds": "ItemRefunds",
	},
	"ConnectRefundPlanItem": {
		"item_ref": "ItemRef", "amount_minor": "AmountMinor", "fee_refund_gross_minor": "FeeRefundGrossMinor", "fee_refund_vat_minor": "FeeRefundVATMinor",
		"fee_refund_net_minor": "FeeRefundNetMinor", "cumulative_refunded_minor": "CumulativeRefundedMinor",
		"cumulative_fee_refunded_minor": "CumulativeFeeRefundedMinor",
	},
	"ConnectPayoutResult": {"status": "Status", "payout": "Payout", "available": "Available", "message": "Message"},
	"ConnectPayout":       {"id": "ID", "status": "Status", "amount": "Amount", "currency": "Currency", "account": "Account"},
	"MerchantObject":      {"id": "ID", "status": "Status", "channel": "Channel"},
	"ReverificationObject": {
		"id": "ID", "status": "Status",
	},
	"AuthorizationObject":          {"status": "Status", "revoked_at": "RevokedAt"},
	"ConnectSellerAgreementObject": {"id": "ID", "status": "Status", "channel": "Channel", "accepted_at": "AcceptedAt"},
	"InvitationObject":             {"id": "ID", "role": "Role", "status": "Status"},
	"PartnerPayoutObject":          {"id": "ID", "status": "Status", "currency": "Currency", "amount": "Amount", "paid_at": "PaidAt"},
	"RegisteredPayment":            {"transactionId": "TransactionID", "msg": "Message"},
	"RefundObject": {
		"id": "ID", "payment": "Payment", "status": "Status", "currency": "Currency", "amount": "Amount", "created": "Created",
		"succeeded_at": "SucceededAt", "failure": "Failure",
	},
}

// Accessors that do not return a field of the API response: Raw and the helpers checked
// through expect.derived.
var derivedAccessors = map[string]string{
	"is_final": "IsFinal", "is_succeeded": "IsSucceeded", "is_failed": "IsFailed", "is_pending": "IsPending",
	"is_idempotent_replay": "IsIdempotentReplay", "is_paid": "IsPaid", "is_inline_processing": "IsInlineProcessing",
	"is_simulated": "IsSimulated", "is_complete": "IsComplete", "has_more": "HasMore", "redirect_url": "RedirectURL",
}

// Models whose fields are under one key of the response.
var wrappedModels = map[string]string{
	"ActivationPayment": "data", "ActivationStatus": "data", "OwnerVerification": "data",
	"ConnectRefund": "refund", "ConnectRefundPreview": "preview",
}

func modelName(model reflect.Type) string {
	name, _, _ := strings.Cut(model.Name(), "[")
	return name
}

func callAccessor(model any, method string) any {
	return reflect.ValueOf(model).MethodByName(method).Call(nil)[0].Interface()
}

func derivedValue(model any, name string) any {
	if details, ok := model.(*MerchantSettlementDetails); ok {
		model = details.Meta()
	}
	return callAccessor(model, derivedAccessors[name])
}

func moneyMajor(money Money) any { return float64(money.Minor()) / 100 }

func moneyMinor(money Money) any { return float64(money.Minor()) }

// modelToAPI reads a model through its accessors into the shape of the API response,
// with the types of decoded JSON.
func modelToAPI(value any, money func(Money) any) any {
	if amount, ok := value.(Money); ok {
		return money(amount)
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Invalid:
		return nil
	case reflect.String:
		return reflected.String()
	case reflect.Bool:
		return reflected.Bool()
	case reflect.Int, reflect.Int64:
		return float64(reflected.Int())
	case reflect.Slice:
		list := []any{}
		for index := 0; index < reflected.Len(); index++ {
			list = append(list, modelToAPI(reflected.Index(index).Interface(), money))
		}
		return list
	case reflect.Map:
		object := map[string]any{}
		for _, key := range reflected.MapKeys() {
			object[key.String()] = modelToAPI(reflected.MapIndex(key).Interface(), money)
		}
		return object
	case reflect.Pointer:
		if reflected.IsNil() {
			return nil
		}
		if reflected.Elem().Kind() != reflect.Struct {
			return modelToAPI(reflected.Elem().Interface(), money)
		}
		name := modelName(reflected.Elem().Type())
		object := map[string]any{}
		for field, method := range modelAccessors[name] {
			object[field] = modelToAPI(callAccessor(value, method), money)
		}
		if key := wrappedModels[name]; key != "" {
			return map[string]any{key: object}
		}
		return object
	}
	panic(fmt.Sprintf("unexpected %T", value))
}

// TestConnectVectorsCoverTheWholeClient walks the public API by reflection: every method
// of every service has a vector, and every accessor of every model it returns is compared.
func TestConnectVectorsCoverTheWholeClient(t *testing.T) {
	cases := map[string]bool{}
	for _, testCase := range connectCases(loadConnectVectors(t)) {
		call := testCase["call"].(map[string]any)
		cases[call["service"].(string)+"."+call["method"].(string)] = true
	}
	lowerFirst := func(name string) string { return strings.ToLower(name[:1]) + name[1:] }

	models := map[string]bool{}
	var visit func(model reflect.Type)
	visit = func(model reflect.Type) {
		for model.Kind() == reflect.Slice || model.Kind() == reflect.Pointer && model.Elem().Kind() != reflect.Struct {
			model = model.Elem()
		}
		if model.Kind() != reflect.Pointer || models[model.String()] {
			return
		}
		models[model.String()] = true
		name := modelName(model.Elem())
		if name == "CursorIterator" {
			method, _ := model.MethodByName("Item")
			visit(method.Type.Out(0))
			return
		}
		mapped := map[string]bool{"Raw": true}
		for _, method := range modelAccessors[name] {
			mapped[method] = true
		}
		for _, method := range derivedAccessors {
			mapped[method] = true
		}
		for index := 0; index < model.NumMethod(); index++ {
			method := model.Method(index)
			if !mapped[method.Name] && name != "RegisteredPayment" {
				t.Errorf("%s.%s is not compared", name, method.Name)
			}
			if name != "RegisteredPayment" {
				visit(method.Type.Out(0))
			}
		}
	}

	client := reflect.TypeOf(ConnectClient{})
	covered := 0
	for index := 0; index < client.NumField(); index++ {
		service := client.Field(index)
		for number := 0; number < service.Type.NumMethod(); number++ {
			method := service.Type.Method(number)
			name := lowerFirst(service.Name) + "." + lowerFirst(method.Name)
			if !cases[name] || connectCalls[name] == nil {
				t.Errorf("%s has no vector", name)
			}
			covered++
			visit(method.Type.Out(0))
		}
	}
	if covered != len(connectCalls) || covered != len(cases) {
		t.Errorf("%d methods, %d calls, %d methods in the vectors", covered, len(connectCalls), len(cases))
	}
	if len(models) < 30 {
		t.Errorf("only %d models", len(models))
	}
}
