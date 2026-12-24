package dpay

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/dpayglobal/dpay-go-sdk/internal/php"
	"github.com/dpayglobal/dpay-go-sdk/internal/wire"
)

// HTTPDoer is the transport the client sends requests through. *http.Client
// satisfies it, which is the point: retries, proxies and instrumentation are
// configured with a custom http.Client or RoundTripper. Requests of a
// ConnectClient carry the partner API key in the Authorization header: do not log
// their headers.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type apiResponse struct {
	status  int
	headers map[string]string
	body    []byte
}

func (r apiResponse) header(name string) string {
	return r.headers[lowercase(name)]
}

func (r apiResponse) decodeJSONObject() (map[string]any, bool) {
	var decoded any
	if err := json.Unmarshal(r.body, &decoded); err != nil {
		return nil, false
	}
	object, ok := decoded.(map[string]any)
	return object, ok
}

func (r apiResponse) decodeJSONArray() ([]any, bool) {
	var decoded any
	if err := json.Unmarshal(r.body, &decoded); err != nil {
		return nil, false
	}
	array, ok := decoded.([]any)
	return array, ok
}

func lowercase(value string) string {
	return strings.ToLower(value)
}

// requestHeader is an extra request header, e.g. DigitalPayments-PSP-Message-ID.
type requestHeader struct {
	name  string
	value string
}

var headerNamePattern = regexp.MustCompile(`^[A-Za-z0-9-]+$`)

// send performs the request. Extra headers go after Accept and User-Agent; a
// name outside [A-Za-z0-9-] or a value with a control character (header
// injection) is rejected before anything is sent.
func (t *transport) send(ctx context.Context, method, host, path string, body []byte, extraHeaders ...requestHeader) (apiResponse, error) {
	base := t.baseURLs.Resolve(host)
	if base == "" {
		return apiResponse{}, newValidationError(`Unknown API host "` + host + `"`)
	}
	for _, header := range extraHeaders {
		if !headerNamePattern.MatchString(header.name) || controlCharacterPattern.MatchString(header.value) {
			return apiResponse{}, newValidationError(`Invalid request header "` + header.name + `"`)
		}
	}

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, method, base+path, reader)
	if err != nil {
		return apiResponse{}, newTransportError("unable to build request", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", userAgent())
	for _, header := range extraHeaders {
		// assigned directly so the name goes on the wire exactly as given, like in the PHP SDK
		request.Header[header.name] = []string{header.value}
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if t.apiKey != nil {
		request.Header.Set("Authorization", "Bearer "+t.apiKey())
	}
	if request.Header.Get(idempotencyKeyHeader) != "" {
		// net/http repeats a request with this header on its own when a reused
		// connection breaks. A request that moves money is repeated only by the
		// caller; without GetBody the transport cannot do it.
		request.GetBody = nil
	}

	response, err := t.httpClient.Do(request)
	if err != nil {
		return apiResponse{}, newTransportError("request failed", err)
	}
	defer response.Body.Close()

	payload, err := io.ReadAll(response.Body)
	if err != nil {
		return apiResponse{}, newTransportError("unable to read response body", err)
	}

	headers := make(map[string]string, len(response.Header))
	for name, values := range response.Header {
		if len(values) > 0 {
			headers[lowercase(name)] = values[0]
		}
	}
	return apiResponse{status: response.StatusCode, headers: headers, body: payload}, nil
}

func (t *transport) sendBody(ctx context.Context, method, host, path string, body *wire.Body, extraHeaders ...requestHeader) (apiResponse, error) {
	encoded, err := php.Encode(body, false)
	if err != nil {
		return apiResponse{}, newTransportError("Unable to encode request body as JSON", err)
	}
	return t.send(ctx, method, host, path, encoded, extraHeaders...)
}

func (t *transport) postJSONObject(ctx context.Context, host, path string, body *wire.Body, extraHeaders ...requestHeader) (map[string]any, error) {
	response, err := t.sendBody(ctx, "POST", host, path, body, extraHeaders...)
	if err != nil {
		return nil, err
	}
	if response.status >= 400 {
		return nil, mapAPIError(response)
	}
	return decodeObjectOrFail(response)
}

func (t *transport) postJSONArray(ctx context.Context, host, path string, body *wire.Body) ([]any, error) {
	response, err := t.sendBody(ctx, "POST", host, path, body)
	if err != nil {
		return nil, err
	}
	if response.status >= 400 {
		return nil, mapAPIError(response)
	}
	return decodeArrayOrFail(response)
}

func (t *transport) getJSONArray(ctx context.Context, host, path string) ([]any, error) {
	response, err := t.send(ctx, "GET", host, path, nil)
	if err != nil {
		return nil, err
	}
	if response.status >= 400 {
		return nil, mapAPIError(response)
	}
	return decodeArrayOrFail(response)
}

func (t *transport) getText(ctx context.Context, host, path string) (string, error) {
	response, err := t.send(ctx, "GET", host, path, nil)
	if err != nil {
		return "", err
	}
	if response.status >= 400 {
		return "", mapAPIError(response)
	}
	return string(response.body), nil
}

func decodeObjectOrFail(response apiResponse) (map[string]any, error) {
	data, ok := response.decodeJSONObject()
	if !ok {
		return nil, invalidJSONError(response)
	}
	return data, nil
}

func decodeArrayOrFail(response apiResponse) ([]any, error) {
	data, ok := response.decodeJSONArray()
	if !ok {
		return nil, invalidJSONError(response)
	}
	return data, nil
}

func invalidJSONError(response apiResponse) *APIError {
	return unexpectedResponseError("Invalid JSON in API response", response)
}

// unexpectedResponseError reports a response the SDK cannot use although its
// status is not an error: the outcome of the request is unknown.
func unexpectedResponseError(message string, response apiResponse) *APIError {
	return &APIError{
		kind:        ErrServer,
		message:     message,
		HTTPStatus:  response.status,
		FieldErrors: map[string][]string{},
		RawBody:     string(response.body),
	}
}
