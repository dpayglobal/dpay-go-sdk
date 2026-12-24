package dpay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// connect_vectors.json is shared by all dpay SDKs and byte-identical in every one of
// them; its format is described in the file under _format.

func loadConnectVectors(t *testing.T) map[string]any {
	t.Helper()
	return loadJSONObject(t, "testdata/connect_vectors.json")
}

func connectCases(vectors map[string]any) []map[string]any { return objects(vectors["cases"]) }

func objects(value any) []map[string]any {
	list, _ := value.([]any)
	result := make([]map[string]any, 0, len(list))
	for _, item := range list {
		result = append(result, item.(map[string]any))
	}
	return result
}

func TestConnectVectors(t *testing.T) {
	vectors := loadConnectVectors(t)
	apiKey := vectors["api_key"].(string)
	cases := connectCases(vectors)
	if len(cases) < 100 {
		t.Fatalf("only %d cases", len(cases))
	}
	for _, testCase := range cases {
		t.Run(testCase["name"].(string), func(t *testing.T) {
			if err := runConnectCase(apiKey, testCase); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConnectVectorAPIKeys(t *testing.T) {
	keys := loadConnectVectors(t)["api_keys"].(map[string]any)
	if len(toSlice(keys["valid"])) == 0 || len(toSlice(keys["invalid"])) == 0 {
		t.Fatal("no keys")
	}
	for _, key := range toSlice(keys["valid"]) {
		if _, err := NewConnect(key.(string)); err != nil {
			t.Errorf("%q: %v", key, err)
		}
	}
	for _, key := range toSlice(keys["invalid"]) {
		client, err := NewConnect(key.(string))
		if client != nil || !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("%q: err = %v", key, err)
		} else if trimmed := strings.TrimSpace(key.(string)); trimmed != "" && strings.Contains(err.Error(), trimmed) {
			t.Errorf("the key is in the message: %v", err)
		}
	}
}

func TestConnectVectorWebhooks(t *testing.T) {
	webhooks := loadConnectVectors(t)["webhooks"].(map[string]any)
	types := webhooks["event_types"].(map[string]any)
	for name, actual := range map[string][]WebhookEventType{"partner": PartnerEventTypes(), "merchant": MerchantEventTypes()} {
		if err := matchValue(name, types[name], modelToAPI(actual, moneyMajor)); err != nil {
			t.Error(err)
		}
	}
	deliveries := objects(webhooks["deliveries"])
	if len(deliveries) == 0 {
		t.Fatal("no deliveries")
	}
	for _, delivery := range deliveries {
		t.Run(delivery["name"].(string), func(t *testing.T) {
			if err := runConnectDelivery(webhooks["now"], delivery); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestConnectVectorRunnerDetectsEveryChange proves that the runner compares every value
// of the file: each request and expectation changed in one place must fail its case.
func TestConnectVectorRunnerDetectsEveryChange(t *testing.T) {
	vectors := loadConnectVectors(t)
	apiKey := vectors["api_key"].(string)
	changes := 0
	check := func(name string, root any, run func() error) {
		if err := run(); err != nil {
			t.Fatalf("%s fails before any change: %v", name, err)
		}
		mutateLeaves(root, "", func(path string) {
			changes++
			if run() == nil {
				t.Errorf("%s: a change of %s is not detected", name, path)
			}
		})
	}
	for _, testCase := range connectCases(vectors) {
		run := func() error { return runConnectCase(apiKey, testCase) }
		for index, exchange := range objects(testCase["exchanges"]) {
			check(fmt.Sprintf("%s request %d", testCase["name"], index), exchange["request"], run)
		}
		check(testCase["name"].(string)+" expect", testCase["expect"], run)
	}
	webhooks := vectors["webhooks"].(map[string]any)
	for _, delivery := range objects(webhooks["deliveries"]) {
		check(delivery["name"].(string), delivery["expect"], func() error { return runConnectDelivery(webhooks["now"], delivery) })
	}
	if changes < 1500 {
		t.Errorf("only %d changes were checked", changes)
	}
	t.Logf("%d changes, each detected", changes)
}

// mutateLeaves changes one value of a decoded JSON tree at a time, calls check and
// restores the value. An empty object or list gets an element.
func mutateLeaves(node any, path string, check func(path string)) {
	visit := func(value any, path string, set func(any)) {
		switch typed := value.(type) {
		case map[string]any:
			if len(typed) > 0 {
				mutateLeaves(typed, path, check)
				return
			}
			set(map[string]any{"changed": "x"})
		case []any:
			if len(typed) > 0 {
				mutateLeaves(typed, path, check)
				return
			}
			set([]any{"x"})
		case string:
			set(typed + "x")
		case float64:
			set(typed + 1)
		case bool:
			set(!typed)
		default:
			set("x")
		}
		check(path)
		set(value)
	}
	switch typed := node.(type) {
	case map[string]any:
		for key := range typed {
			visit(typed[key], path+"."+key, func(value any) { typed[key] = value })
		}
	case []any:
		for index := range typed {
			visit(typed[index], fmt.Sprintf("%s[%d]", path, index), func(value any) { typed[index] = value })
		}
	}
}

func runConnectCase(apiKey string, testCase map[string]any) error {
	exchanges := objects(testCase["exchanges"])
	doer := &scriptedDoer{}
	for _, exchange := range exchanges {
		answer := exchange["response"].(map[string]any)
		scripted := scriptedResponse{status: int(answer["status"].(float64)), headers: map[string]string{}}
		for name, value := range answer["headers"].(map[string]any) {
			scripted.headers[name] = value.(string)
		}
		if raw, ok := answer["raw_body"].(string); ok {
			scripted.body = raw
		} else {
			encoded, err := json.Marshal(answer["body"])
			if err != nil {
				return err
			}
			scripted.body = string(encoded)
		}
		doer.responses = append(doer.responses, scripted)
	}
	client, err := NewConnect(apiKey, WithHTTPClient(doer))
	if err != nil {
		return err
	}

	call := testCase["call"].(map[string]any)
	name := call["service"].(string) + "." + call["method"].(string)
	run := connectCalls[name]
	if run == nil {
		return fmt.Errorf("no call for %s", name)
	}
	result, callErr := run(context.Background(), client, connectArgs(call["args"].(map[string]any)))

	if len(doer.requests) != len(exchanges) {
		return fmt.Errorf("%d requests sent, want %d (error %v)", len(doer.requests), len(exchanges), callErr)
	}
	for index, exchange := range exchanges {
		if err := matchRequest(apiKey, exchange["request"].(map[string]any), doer.requests[index], doer.bodies[index]); err != nil {
			return fmt.Errorf("request %d: %w", index, err)
		}
	}

	expect := testCase["expect"].(map[string]any)
	for key := range expect {
		if key != "result" && key != "derived" && key != "error" {
			return fmt.Errorf("unknown expectation %s", key)
		}
	}
	if want, ok := expect["error"].(map[string]any); ok {
		if callErr == nil {
			return errors.New("no error")
		}
		return matchError(want, callErr)
	}
	if callErr != nil {
		return callErr
	}
	if err := matchValue("result", expect["result"], modelToAPI(result, moneyMajor)); err != nil {
		return err
	}
	derived, _ := expect["derived"].(map[string]any)
	for name, want := range derived {
		if err := matchValue("derived."+name, want, derivedValue(result, name)); err != nil {
			return err
		}
	}
	return nil
}

func matchRequest(apiKey string, want map[string]any, request *http.Request, body string) error {
	if request.URL.Scheme != "https" || request.URL.Fragment != "" || request.URL.User != nil {
		return fmt.Errorf("URL = %s", request.URL)
	}
	query := map[string]any{}
	for name, values := range request.URL.Query() {
		if len(values) != 1 {
			return fmt.Errorf("query %s = %v", name, values)
		}
		query[name] = values[0]
	}
	if len(query) == 0 && strings.Contains(request.URL.String(), "?") {
		return fmt.Errorf("empty query in %s", request.URL)
	}
	headers := map[string]any{}
	for _, name := range []string{"On-Behalf-Of", "Idempotency-Key"} {
		if values := request.Header.Values(name); len(values) > 0 {
			headers[name] = strings.Join(values, ", ")
		}
	}
	contentType := any(nil)
	if value := request.Header.Get("Content-Type"); value != "" {
		contentType = value
	}
	wantContentType := any(nil)
	if want["body"] != nil {
		wantContentType = "application/json"
	}
	var sent any
	if request.Body != nil {
		if err := json.Unmarshal([]byte(body), &sent); err != nil || sent == nil {
			return fmt.Errorf("body = %q", body)
		}
	}
	actual := map[string]any{
		"method": request.Method, "host": request.URL.Host, "path": request.URL.EscapedPath(),
		"query": query, "headers": headers, "body": sent,
	}
	if !reflect.DeepEqual(actual, want) {
		return fmt.Errorf("sent %v, want %v", actual, want)
	}
	if !reflect.DeepEqual(contentType, wantContentType) {
		return fmt.Errorf("Content-Type = %v", contentType)
	}
	if got := request.Header.Values("Authorization"); !reflect.DeepEqual(got, []string{"Bearer " + apiKey}) {
		return errors.New("wrong Authorization header")
	}
	if got := request.Header.Get("Accept"); got != "application/json" {
		return fmt.Errorf("Accept = %q", got)
	}
	return nil
}

func matchError(want map[string]any, err error) error {
	actual := map[string]any{"class": errorClass(err)}
	var apiError *APIError
	if errors.As(err, &apiError) {
		fields := map[string]any{}
		for field, messages := range apiError.FieldErrors {
			list := []any{}
			for _, message := range messages {
				list = append(list, message)
			}
			fields[field] = list
		}
		actual["status"] = float64(apiError.HTTPStatus)
		actual["code"] = apiError.ErrorCode
		actual["message"] = apiError.message
		actual["fields"] = fields
		actual["transaction_id"] = apiError.TransactionID
	}
	var rateLimit *RateLimitError
	if errors.As(err, &rateLimit) {
		actual["retry_after"] = nil
		if rateLimit.RetryAfter != nil {
			actual["retry_after"] = float64(*rateLimit.RetryAfter)
		}
	}
	var rejection *PaymentRejectedError
	if errors.As(err, &rejection) {
		actual["transaction_id"] = rejection.TransactionID
		actual["is_idempotent_replay"] = rejection.IdempotentReplay
	}
	return matchExact("error", want, actual)
}

// matchExact is matchValue that also compares the keys of nested objects as a whole.
func matchExact(path string, want, actual map[string]any) error {
	for key, value := range want {
		if _, isObject := value.(map[string]any); isObject {
			if !reflect.DeepEqual(value, actual[key]) {
				return fmt.Errorf("%s.%s = %v, want %v", path, key, actual[key], value)
			}
			continue
		}
		if err := matchKey(path, key, value, actual); err != nil {
			return err
		}
	}
	return nil
}

func errorClass(err error) string {
	classes := map[error]string{
		ErrInvalidArgument: "value_error", ErrAuthentication: "authentication_error", ErrAccessDenied: "access_denied_error",
		ErrNotFound: "not_found_error", ErrInvalidRequest: "invalid_request_error", ErrRateLimit: "rate_limit_error",
		ErrServer: "api_server_error", ErrPaymentRejected: "payment_rejected_error", ErrSignature: "signature_verification_error",
		ErrTransport: "transport_error", ErrCardPayment: "card_payment_error",
	}
	matched := []string{}
	for sentinel, class := range classes {
		if errors.Is(err, sentinel) {
			matched = append(matched, class)
		}
	}
	if len(matched) == 0 && errors.Is(err, ErrAPI) {
		return "api_error"
	}
	sort.Strings(matched)
	return strings.Join(matched, ",")
}

// matchValue compares the keys listed in want, recursively. null matches nil and an
// empty string, which is how the accessors of this SDK return a missing text.
func matchValue(path string, want, actual any) error {
	switch wanted := want.(type) {
	case nil:
		if actual != nil && actual != "" {
			return fmt.Errorf("%s = %v, want null", path, actual)
		}
	case map[string]any:
		object, ok := actual.(map[string]any)
		if !ok {
			return fmt.Errorf("%s = %v, want an object", path, actual)
		}
		for key, value := range wanted {
			if err := matchKey(path, key, value, object); err != nil {
				return err
			}
		}
	case []any:
		list, ok := actual.([]any)
		if !ok || len(list) != len(wanted) {
			return fmt.Errorf("%s = %v, want %v", path, actual, wanted)
		}
		for index := range wanted {
			if err := matchValue(fmt.Sprintf("%s[%d]", path, index), wanted[index], list[index]); err != nil {
				return err
			}
		}
	default:
		if !reflect.DeepEqual(want, actual) {
			return fmt.Errorf("%s = %#v, want %#v", path, actual, want)
		}
	}
	return nil
}

func matchKey(path, key string, want any, object map[string]any) error {
	value, exists := object[key]
	if !exists {
		return fmt.Errorf("%s.%s has no accessor", path, key)
	}
	return matchValue(path+"."+key, want, value)
}

func runConnectDelivery(now any, delivery map[string]any) error {
	verifier := WebhookVerifier{Now: func() time.Time { return time.Unix(int64(now.(float64)), 0) }}
	for _, secret := range toSlice(delivery["secrets"]) {
		verifier.Secrets = append(verifier.Secrets, secret.(string))
	}
	headers := http.Header{}
	for name, value := range delivery["headers"].(map[string]any) {
		headers.Set(name, value.(string))
	}
	want := delivery["expect"].(map[string]any)
	event, err := verifier.ConstructEvent([]byte(delivery["raw_body"].(string)), headers)
	if wantError, ok := want["error"].(map[string]any); ok {
		if err == nil {
			return errors.New("no error")
		}
		return matchError(wantError, err)
	}
	if err != nil {
		return err
	}
	if !event.Type().Valid() {
		return fmt.Errorf("type %s is unknown to the SDK", event.Type())
	}
	typed := map[string]any{
		"payment": event.Payment(), "refund": event.Refund(), "recurring_payment": event.RecurringPayment(), "payout": event.Payout(),
		"merchant": event.Merchant(), "reverification": event.Reverification(), "authorization": event.Authorization(),
		"connect_seller_agreement": event.ConnectSellerAgreement(), "invitation": event.Invitation(), "partner_payout": event.PartnerPayout(),
	}
	for objectType, object := range typed {
		if isNil := reflect.ValueOf(object).IsNil(); isNil == (objectType == event.ObjectType()) {
			return fmt.Errorf("%s object of a %s event: nil = %v", objectType, event.ObjectType(), isNil)
		}
	}
	return matchValue("event", want, map[string]any{
		"id": event.ID(), "type": string(event.Type()), "livemode": event.IsLivemode(), "service": event.Service(),
		"merchant_ref": event.MerchantRef(), "object_type": event.ObjectType(),
		"object": modelToAPI(typed[event.ObjectType()], moneyMinor),
	})
}
