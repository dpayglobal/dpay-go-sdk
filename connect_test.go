package dpay

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const connectTestKey = "dp_test_EXAMPLE0000000000000000000Fake2z0WAs"

func scriptedConnect(t *testing.T, responses ...scriptedResponse) (*ConnectClient, *scriptedDoer) {
	t.Helper()
	doer := &scriptedDoer{responses: responses}
	client, err := NewConnect(connectTestKey, WithHTTPClient(doer))
	if err != nil {
		t.Fatal(err)
	}
	return client, doer
}

func connectPayment() *RegisterPaymentRequest {
	return &RegisterPaymentRequest{
		Amount:          PLN(14900),
		TransactionType: TransactionTypeTransfers,
		URLs:            ReturnURLs{Success: "https://platform.example/ok", Fail: "https://platform.example/fail"},
	}
}

func TestConnectKeyIsNeverPrinted(t *testing.T) {
	client, doer := scriptedConnect(t)
	if _, err := client.Merchants.Get(context.Background(), "shop-1001"); err != nil {
		t.Fatal(err)
	}
	if got := doer.requests[0].Header.Get("Authorization"); got != "Bearer "+connectTestKey {
		t.Fatalf("Authorization = %q", got)
	}

	unreachable, err := NewConnect(connectTestKey, WithBaseURLs(BaseURLs{Panel: "http://127.0.0.1:1", APIPayments: "http://127.0.0.1:1"}))
	if err != nil {
		t.Fatal(err)
	}
	_, transportErr := unreachable.Merchants.Get(context.Background(), "shop-1001")
	var netErr *net.OpError
	if !errors.Is(transportErr, ErrTransport) || !errors.As(transportErr, &netErr) {
		t.Fatalf("err = %v", transportErr)
	}
	_, keyErr := NewConnect(connectTestKey + "x")
	if !errors.Is(keyErr, ErrInvalidArgument) {
		t.Fatalf("err = %v", keyErr)
	}

	values := map[string]any{
		"client": client, "client value": *client, "api": client.Payments.api, "api value": *client.Payments.api,
		"transport": client.Payments.api.transport, "transport error": transportErr, "key error": keyErr,
	}
	services := reflect.ValueOf(*client)
	for index := 0; index < services.NumField(); index++ {
		values[services.Type().Field(index).Name] = services.Field(index).Interface()
	}
	secret := connectTestKey[8:]
	for name, value := range values {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
			if text := fmt.Sprintf(verb, value); strings.Contains(text, secret) || strings.Contains(text, fmt.Sprintf("%x", secret)) {
				t.Errorf("%s printed with %s contains the key", name, verb)
			}
		}
	}
	if encoded, err := json.Marshal(client); err != nil || strings.Contains(string(encoded), secret) {
		t.Errorf("JSON of the client = %s, %v", encoded, err)
	}
}

func TestConnectOptions(t *testing.T) {
	doer := &scriptedDoer{}
	client, err := NewConnect(connectTestKey, WithHTTPClient(doer), WithBaseURLs(BaseURLs{Panel: "https://panel.example"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Consents.List(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if got := doer.requests[0].URL.String(); got != "https://panel.example/api/partner/v1/consents" {
		t.Errorf("URL = %s", got)
	}
	if _, err := client.Payments.Register(context.Background(), "shop-1001", connectPayment(), "order-1"); err != nil {
		t.Fatal(err)
	}
	if got := doer.requests[1].URL.String(); got != "https://api-payments.dpay.pl/api/v1_0/payments/register" {
		t.Errorf("URL = %s", got)
	}

	slow, err := NewConnect(connectTestKey, WithTimeout(3*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if got := slow.Refunds.api.httpClient.(*http.Client).Timeout; got != 3*time.Second {
		t.Errorf("timeout = %v", got)
	}
	if _, err := NewConnect(connectTestKey, WithHTTPClient(nil)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil HTTP client: err = %v", err)
	}
}

func TestMerchantClientSendsNoPartnerHeaders(t *testing.T) {
	client, doer := scriptedClient(t, okResponse(`{"error":false,"status":true,"msg":"https://gateway.example/1","transactionId":"1"}`))
	if _, err := client.Payments.Register(context.Background(), connectPayment()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Authorization", "On-Behalf-Of", "Idempotency-Key"} {
		if values := doer.requests[0].Header.Values(name); len(values) != 0 {
			t.Errorf("%s = %v", name, values)
		}
	}
	if doer.requests[0].GetBody == nil {
		t.Error("GetBody was removed from a request without an idempotency key")
	}

	request := connectPayment()
	request.ConnectFee = &ConnectFee{Amount: Ptr(PLN(100))}
	sent := len(doer.requests)
	_, err := client.Payments.Register(context.Background(), request)
	assertValidation(t, err, "A Connect fee can be used only with ConnectClient")
	if len(doer.requests) != sent {
		t.Error("the request was sent")
	}
}

// The body and the method of PATCH and DELETE reach a real server.
func TestConnectMethodsOverHTTP(t *testing.T) {
	received := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received = append(received, fmt.Sprintf("%s %s %s %s", r.Method, r.URL.Path, r.Header.Get("Content-Type"), body))
		_, _ = io.WriteString(w, `{"ref":"shop-1001"}`)
	}))
	defer server.Close()
	client, err := NewConnect(connectTestKey, WithBaseURLs(BaseURLs{Panel: server.URL}))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := client.Onboarding.UpdateCompany(ctx, "shop-1001", &ConnectCompany{HasNIP: Bool(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Onboarding.RemoveBeneficiary(ctx, "shop-1001", "uuid-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Onboarding.Finalize(ctx, "shop-1001"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`PATCH /api/partner/v1/onboarding/shop-1001/company application/json {"has_nip":false}`,
		`DELETE /api/partner/v1/onboarding/shop-1001/beneficiaries/uuid-1  `,
		`POST /api/partner/v1/onboarding/shop-1001/finalize application/json {}`,
	}
	if !reflect.DeepEqual(received, want) {
		t.Fatalf("received %q", received)
	}
}

// net/http repeats a request with an Idempotency-Key when a reused connection breaks
// before the response. The SDK switches it off: only the caller repeats a request.
func TestConnectRequestIsNeverRepeatedOnABrokenConnection(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var payouts, connections atomic.Int32
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			go func() {
				defer connection.Close()
				reader := bufio.NewReader(connection)
				for {
					request, err := http.ReadRequest(reader)
					if err != nil {
						return
					}
					_, _ = io.Copy(io.Discard, request.Body)
					if request.Method == http.MethodPost {
						payouts.Add(1)
						return // the server took the request and the connection broke
					}
					_, _ = io.WriteString(connection, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}")
				}
			}()
		}
	}()

	transport := &http.Transport{}
	defer transport.CloseIdleConnections()
	client, err := NewConnect(connectTestKey,
		WithHTTPClient(&http.Client{Transport: transport, Timeout: 5 * time.Second}),
		WithBaseURLs(BaseURLs{Panel: "http://" + listener.Addr().String()}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Merchants.Get(context.Background(), "shop-1001"); err != nil {
		t.Fatal(err)
	}
	_, err = client.Payouts.Create(context.Background(), "shop-1001", "payout-1")
	if !errors.Is(err, ErrTransport) {
		t.Fatalf("err = %v", err)
	}
	if payouts.Load() != 1 || connections.Load() != 1 {
		t.Fatalf("%d payout requests on %d connections, want 1 on the reused one", payouts.Load(), connections.Load())
	}
}

func TestConnectDataDistinguishesUnsetFalseEmptyAndNull(t *testing.T) {
	tests := map[string]struct {
		data any
		want string
	}{
		"nil request":    {(*OwnerVerificationRequest)(nil), `{}`},
		"empty request":  {&ConnectCompany{}, `{}`},
		"false and zero": {&ConnectCompany{HasNIP: Bool(false), RegistrationType: Int(0)}, `{"has_nip":false,"registration_type":0}`},
		"empty text":     {&ConnectCompany{ApartmentNumber: String("")}, `{"apartment_number":""}`},
		"null":           {&ConnectCompany{City: String("Łódź"), NullFields: []string{"apartment_number"}}, `{"apartment_number":null,"city":"\u0141\u00f3d\u017a"}`},
		"lists": {
			&ConnectBeneficiary{PEP: Bool(false), Citizenships: []string{"PL"}, WealthSources: []string{}, NullFields: []string{"control_rights"}},
			`{"pep":false,"citizenships":["PL"],"wealth_sources":[],"control_rights":null}`,
		},
		"numbers": {
			&ConnectBeneficiary{BOOwnershipPercent: Ptr(40.5), DocumentType: BeneficiaryDocumentTypePassport},
			`{"document_type":4,"bo_ownership_percent":40.5}`,
		},
		"identity passport": {&ConnectIdentity{DocumentType: IdentityDocumentTypePassport}, `{"document_type":3}`},
		"no trimming":       {&InvitationRequest{Role: InvitationRoleBeneficialOwner, FirstName: String(" A ")}, `{"role":"beneficial_owner","first_name":" A "}`},
	}
	for name, test := range tests {
		body, err := connectBody(test.data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var got, want any
		if err := json.Unmarshal([]byte(bodyJSON(t, body)), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(test.want), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %s, want %s", name, bodyJSON(t, body), test.want)
		}
	}
}

func TestConnectNullFieldsAreChecked(t *testing.T) {
	client, doer := scriptedConnect(t)
	_, err := client.Onboarding.UpdateCompany(context.Background(), "shop-1001", &ConnectCompany{NullFields: []string{"Voivodeship"}})
	assertValidation(t, err, `Unknown field "Voivodeship" in NullFields`)
	_, err = client.Onboarding.UpdateCompany(context.Background(), "shop-1001",
		&ConnectCompany{City: String("Warszawa"), NullFields: []string{"city"}})
	assertValidation(t, err, "Field city is both set and listed in NullFields")
	if len(doer.requests) != 0 {
		t.Fatalf("%d requests were sent", len(doer.requests))
	}
}

func TestConnectMissingArgumentsAreValidationErrors(t *testing.T) {
	client, doer := scriptedConnect(t)
	ctx := context.Background()
	_, err := client.Onboarding.Create(ctx, nil)
	assertValidation(t, err, "partner_external_ref must be non-empty")
	_, err = client.Onboarding.UploadDocument(ctx, "shop-1001", nil)
	assertValidation(t, err, "Document is required")
	_, err = client.Payments.Register(ctx, "shop-1001", nil, "order-1")
	assertValidation(t, err, "Payment request is required")
	_, err = client.Refunds.Create(ctx, "shop-1001", nil, "refund-1")
	assertValidation(t, err, "Refund request is required")
	_, err = client.Refunds.Create(ctx, "shop-1001", &ConnectRefundRequest{TransactionID: "1", Amount: &Money{}}, "refund-1")
	assertValidation(t, err, "Refund amount must be in PLN")
	_, err = client.Refunds.Preview(ctx, "shop-1001", &ConnectRefundRequest{TransactionID: "1", ItemRefunds: []ConnectItemRefund{{ItemRef: "a"}}})
	assertValidation(t, err, "Item refund amount must be in PLN")
	if len(doer.requests) != 0 {
		t.Fatalf("%d requests were sent", len(doer.requests))
	}
}

func TestConnectPaymentScope(t *testing.T) {
	euro := mustMoney(t, 100, CurrencyEUR)
	tests := map[string]struct {
		change  func(request *RegisterPaymentRequest)
		message string
	}{
		"currency":         {func(r *RegisterPaymentRequest) { r.Amount = euro }, "Payment amount must be in PLN"},
		"type":             {func(r *RegisterPaymentRequest) { r.TransactionType = TransactionTypeCardAuth }, `only transactionType "transfers"`},
		"payout":           {func(r *RegisterPaymentRequest) { r.Payout = &PayoutInstruction{} }, "payout is not supported"},
		"authorize only":   {func(r *RegisterPaymentRequest) { r.AuthorizeOnly = Bool(true) }, "authorize_only is not supported"},
		"recurring":        {func(r *RegisterPaymentRequest) { r.RecurringRegistration = &RecurringRegistration{} }, "recurring_registration is not supported"},
		"recurring charge": {func(r *RegisterPaymentRequest) { r.RecurringAlias = String("A") }, "recurring_alias is not supported"},
		"card recurring":   {func(r *RegisterPaymentRequest) { r.CardRecurring = &CardRecurringRegistration{} }, "register_card_recurring is not supported"},
		"card alias":       {func(r *RegisterPaymentRequest) { r.CardRecurringAlias = String("A") }, "card_recurring_alias is not supported"},
		"card operation":   {func(r *RegisterPaymentRequest) { r.CardRecurringOperation = "x" }, "card_recurring_operation is not supported"},
		"empty fee":        {func(r *RegisterPaymentRequest) { r.ConnectFee = &ConnectFee{} }, "Connect fee needs an amount or an allocation"},
		"fee currency":     {func(r *RegisterPaymentRequest) { r.ConnectFee = &ConnectFee{Amount: &euro} }, "Connect fee amount must be in PLN"},
		"allocated amount": {func(r *RegisterPaymentRequest) {
			r.ConnectFee = &ConnectFee{Allocation: []ConnectFeeAllocation{{Fee: PLN(1)}}}
		}, "Allocated amount must be in PLN"},
		"allocated fee": {func(r *RegisterPaymentRequest) {
			r.ConnectFee = &ConnectFee{Allocation: []ConnectFeeAllocation{{PaidAmount: PLN(1)}}}
		}, "Allocated fee must be in PLN"},
		"usual checks apply": {func(r *RegisterPaymentRequest) { r.BlikCode = String("12") }, "BLIK code must be exactly 6 digits"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			client, doer := scriptedConnect(t)
			request := connectPayment()
			test.change(request)
			_, err := client.Payments.Register(context.Background(), "shop-1001", request, "order-1")
			assertValidation(t, err, test.message)
			if len(doer.requests) != 0 {
				t.Fatal("the request was sent")
			}
		})
	}

	client, doer := scriptedConnect(t)
	request := connectPayment()
	request.AuthorizeOnly = Bool(false)
	if _, err := client.Payments.Register(context.Background(), "shop-1001", request, "order-1"); err != nil {
		t.Fatal(err)
	}
	if body := doer.lastBody(t); body["authorize_only"] != false || body["service"] != nil || body["checksum"] != nil {
		t.Fatalf("body = %v", body)
	}
}

func TestConnectIteratorIsLazyAndStopsAtAnError(t *testing.T) {
	client, doer := scriptedConnect(t,
		okResponse(`{"data":[{"ref":"a"},{"ref":"b"}],"next_cursor":"c1"}`),
		scriptedResponse{status: 500, body: `{"message":"Server Error"}`},
	)
	params := &CursorParams{PerPage: Int(2)}
	sellers := client.Merchants.Iterate(context.Background(), params)
	if len(doer.requests) != 0 {
		t.Fatal("a page was requested before Next")
	}
	for _, ref := range []string{"a", "b"} {
		if !sellers.Next() || sellers.Item().Ref() != ref || len(doer.requests) != 1 {
			t.Fatalf("%s: item %v after %d requests", ref, sellers.Item(), len(doer.requests))
		}
	}
	if sellers.Next() || sellers.Item() != nil || !errors.Is(sellers.Err(), ErrServer) {
		t.Fatalf("item %v, err = %v", sellers.Item(), sellers.Err())
	}
	if sellers.Next() || len(doer.requests) != 2 {
		t.Fatalf("Next after an error, %d requests", len(doer.requests))
	}
	if got := doer.requests[1].URL.Query().Get("cursor"); got != "c1" || params.Cursor != nil {
		t.Fatalf("cursor %q, params of the caller %v", got, params.Cursor)
	}

	invalid := client.Merchants.IterateTransactions(context.Background(), "a/b", nil)
	if invalid.Next() || !errors.Is(invalid.Err(), ErrInvalidArgument) {
		t.Fatalf("err = %v", invalid.Err())
	}
}

func TestConnectReplayHeaderValueIsCaseInsensitive(t *testing.T) {
	for value, want := range map[string]bool{"true": true, "True": true, "false": false, "1": false} {
		client, _ := scriptedConnect(t, scriptedResponse{status: 200, body: `{"error":false,"transactionId":"1","msg":"x"}`,
			headers: map[string]string{"idempotent-replay": value}})
		payment, err := client.Payments.Register(context.Background(), "shop-1001", connectPayment(), "order-1")
		if err != nil || payment.IsIdempotentReplay() != want {
			t.Errorf("%q: replay = %v, err = %v", value, payment.IsIdempotentReplay(), err)
		}
	}
}

func TestConnectUnusableAnswersAreServerErrors(t *testing.T) {
	ctx := context.Background()
	refund := &ConnectRefundRequest{TransactionID: "1"}
	calls := map[string]func(c *ConnectClient) error{
		"Unexpected refund response":         func(c *ConnectClient) error { _, err := c.Refunds.Create(ctx, "a", refund, "k"); return err },
		"Unexpected refund preview response": func(c *ConnectClient) error { _, err := c.Refunds.Preview(ctx, "a", refund); return err },
		"Unexpected payout response":         func(c *ConnectClient) error { _, err := c.Payouts.Create(ctx, "a", "k"); return err },
	}
	for message, call := range calls {
		client, _ := scriptedConnect(t, okResponse(`{"unexpected":1}`))
		if err := call(client); !errors.Is(err, ErrServer) || !strings.Contains(err.Error(), message) {
			t.Errorf("err = %v, want %s", err, message)
		}
	}
}

func TestNestedAPIErrorIsAFallback(t *testing.T) {
	tests := []struct{ body, message, code string }{
		{`{"error":{"code":"nested","message":"Nested"}}`, "Nested", "nested"},
		{`{"message":"Top","code":"top","error":{"code":"nested","message":"Nested"}}`, "Top", "top"},
		{`{"error":true,"msg":"Msg","errorcode":"old"}`, "Msg", "old"},
		{`{"error":["Nested"]}`, "Unexpected API error", ""},
	}
	for _, test := range tests {
		var apiError *APIError
		if err := mapAPIError(response(422, test.body, nil)); !errors.As(err, &apiError) || apiError.message != test.message || apiError.ErrorCode != test.code {
			t.Errorf("%s: %v, code %q", test.body, err, apiError.ErrorCode)
		}
	}
}

func TestPartnerEventTypesAreOnlyForWebhooks(t *testing.T) {
	merchant, registration := MerchantEventTypes(), PaymentRegistrationEventTypes()
	for _, eventType := range PartnerEventTypes() {
		if !eventType.Valid() {
			t.Errorf("%s must be valid", eventType)
		}
		if containsEventType(merchant, eventType) || containsEventType(registration, eventType) {
			t.Errorf("%s is not a merchant event", eventType)
		}
		if err := (WebhookTarget{URL: "https://platform.example/hook", Events: []WebhookEventType{eventType}}).Validate(); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%s in a webhook target: err = %v", eventType, err)
		}
	}
	client, doer := scriptedClient(t)
	_, err := client.Events.List(context.Background(), &EventListParams{Types: []WebhookEventType{WebhookEventTypeMerchantUpdated}})
	if !errors.Is(err, ErrInvalidArgument) || len(doer.requests) != 0 {
		t.Errorf("event list: err = %v", err)
	}
}

func TestPartnerPayoutAmountIsInMinorUnits(t *testing.T) {
	event := webhookEventWith(t, "partner_payout.paid", `{"object":"partner_payout","id":"500","amount":43000,"currency":"PLN","status":"paid"}`)
	payout := event.PartnerPayout()
	if payout == nil || !payout.Amount().Equal(PLN(43000)) || payout.Status() != PartnerPayoutObjectStatusPaid {
		t.Fatalf("payout = %v", payout)
	}
	if event.Payout() != nil || event.Merchant() != nil {
		t.Fatal("another object type must be nil")
	}
}
