package dpay

import (
	"context"
	"net/url"
	"regexp"
	"strconv"

	"github.com/dpayglobal/dpay-go-sdk/internal/php"
	"github.com/dpayglobal/dpay-go-sdk/internal/wire"
)

// ConnectClient is the client of dpay Connect: a platform (partner) onboards
// sellers and operates on their behalf with its own API key. It is separate from
// Client, because a partner has no service name and no secret hash. Its service
// fields are safe for concurrent use.
//
// Every seller is addressed by your own reference (ref): letters, digits, ".",
// "_" and "-". Keep references unique across all your channels. The mode
// (sandbox or live) follows the partner account, not the prefix of the key.
//
// The strings of a request are sent as given, without trimming; only
// RegisterPaymentRequest.Reference and the idempotency key of a registration lose
// the spaces around them.
type ConnectClient struct {
	// Consents lists the consents a new seller has to accept.
	Consents *ConsentService
	// Onboarding creates sellers and fills in their data.
	Onboarding *OnboardingService
	// Invitations invites the other representatives and beneficial owners of a company.
	Invitations *InvitationService
	// Activation runs the activation payment and the check of the account owner.
	Activation *ActivationService
	// Merchants reads the accounts of your sellers: balance, ledger, settlements.
	Merchants *MerchantService
	// Payments registers payments on behalf of a seller.
	Payments *ConnectPaymentService
	// Refunds refunds payments registered on behalf of a seller.
	Refunds *ConnectRefundService
	// Payouts pays out the balance of a seller.
	Payouts *ConnectPayoutService
}

// NewConnect returns a ConnectClient for a partner API key (dp_live_... or
// dp_test_...). It takes the same options as New.
func NewConnect(apiKey string, opts ...Option) (*ConnectClient, error) {
	key, err := newConnectAPIKey(apiKey)
	if err != nil {
		return nil, err
	}
	transport, err := newTransport(opts)
	if err != nil {
		return nil, err
	}
	transport.apiKey = key

	api := &connectAPI{transport: transport}
	return &ConnectClient{
		Consents:    &ConsentService{api: api},
		Onboarding:  &OnboardingService{api: api},
		Invitations: &InvitationService{api: api},
		Activation:  &ActivationService{api: api},
		Merchants:   &MerchantService{api: api},
		Payments:    &ConnectPaymentService{api: api},
		Refunds:     &ConnectRefundService{api: api},
		Payouts:     &ConnectPayoutService{api: api},
	}, nil
}

// connectAPIKey returns the partner API key. It is a closure, because fmt prints
// unexported string fields and ignores their String and GoString methods, while
// of a function it prints only the address.
type connectAPIKey func() string

var connectAPIKeyPattern = regexp.MustCompile(`^dp_(live|test)_[0-9A-Za-z]{36}$`)

func newConnectAPIKey(value string) (connectAPIKey, error) {
	if !connectAPIKeyPattern.MatchString(value) {
		return nil, newValidationError(`Option "api_key" is required and must be a dpay Connect API key (dp_live_... or dp_test_..., 44 characters)`)
	}
	return func() string { return value }, nil
}

const (
	connectPartnerAPI    = "/api/partner/v1"
	onBehalfOfHeader     = "On-Behalf-Of"
	idempotencyKeyHeader = "Idempotency-Key"
)

// connectAPI sends the requests of the Connect services: the partner key in
// Authorization, no service and no checksum.
type connectAPI struct {
	transport
}

// connectQuery holds query parameters; an empty value is left out.
type connectQuery map[string]string

func (a *connectAPI) get(ctx context.Context, path string, query connectQuery) (map[string]any, error) {
	values := url.Values{}
	for name, value := range query {
		if value != "" {
			values.Set(name, value)
		}
	}
	if len(values) > 0 {
		path += "?" + values.Encode()
	}
	return a.partner(ctx, "GET", path, nil)
}

// partner sends a partner API request and decodes its answer; a nil body sends none.
func (a *connectAPI) partner(ctx context.Context, method, path string, body *wire.Body) (map[string]any, error) {
	var response apiResponse
	var err error
	if body == nil {
		response, err = a.send(ctx, method, hostPanel, connectPartnerAPI+path, nil)
	} else {
		response, err = a.sendBody(ctx, method, hostPanel, connectPartnerAPI+path, body)
	}
	if err != nil {
		return nil, err
	}
	if response.status >= 400 {
		return nil, mapAPIError(response)
	}
	return decodeObjectOrFail(response)
}

// Local checks of Connect arguments - only those where the API would answer
// misleadingly or not at all. Everything else is validated by the API.

const (
	maxNewSellerRefLength    = 128
	maxRegistrationKeyLength = 190
)

var (
	connectPathPattern            = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	connectRegistrationKeyPattern = regexp.MustCompile(`^[\x20-\x7E]+$`)
	connectOperationKeyPattern    = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,100}$`)
)

// validateConnectPath checks a seller reference or another value placed in the
// URL path. The API accepts other characters when it creates an onboarding, but
// cannot find such a seller later; "." and ".." would be removed from the path.
func validateConnectPath(value, field string) error {
	if !connectPathPattern.MatchString(value) || value == "." || value == ".." {
		return newValidationError(field + ` must be non-empty and contain only letters, digits, ".", "_" and "-"`)
	}
	return nil
}

// sellerPath returns collection/ref/suffix after checking the reference.
func sellerPath(collection, ref, suffix string) (string, error) {
	if err := validateConnectPath(ref, "ref"); err != nil {
		return "", err
	}
	return collection + "/" + ref + suffix, nil
}

func connectID(id int64, field string) (string, error) {
	if id < 1 {
		return "", newValidationError(field + " must be a positive integer")
	}
	return strconv.FormatInt(id, 10), nil
}

// connectRegistrationKey returns the idempotency key of a registration without
// the spaces around it, which the API removes as well.
func connectRegistrationKey(key string) (string, error) {
	key = php.Trim(key)
	if len(key) > maxRegistrationKeyLength || !connectRegistrationKeyPattern.MatchString(key) {
		return "", newValidationError("Idempotency key must be 1-190 printable ASCII characters")
	}
	return key, nil
}

// validateConnectOperationKey checks the idempotency key of a refund or a payout.
func validateConnectOperationKey(key string) error {
	if !connectOperationKeyPattern.MatchString(key) {
		return newValidationError(`Idempotency key must be 1-100 characters: letters, digits, "_", ".", ":" and "-"`)
	}
	return nil
}

func validateConnectMoney(amount Money, field string) error {
	if amount.Currency() != CurrencyPLN {
		return newValidationError(field + " must be in PLN - dpay Connect supports no other currency")
	}
	return nil
}

// CursorParams selects a page of a cursor list: onboardings, merchants, their
// transactions and settlements. Every nil field is omitted.
type CursorParams struct {
	// PerPage is the page size, up to 200 (the API defaults to 50).
	PerPage *int
	// Cursor is where the page starts, usually CursorPage.NextCursor of the
	// previous page; nil starts from the newest entry.
	Cursor *string
}

func (p *CursorParams) query() connectQuery {
	query := connectQuery{}
	if p == nil {
		return query
	}
	if p.PerPage != nil {
		query["per_page"] = strconv.Itoa(*p.PerPage)
	}
	if p.Cursor != nil {
		query["cursor"] = *p.Cursor
	}
	return query
}

// CursorPage is one page of a cursor list, newest first.
type CursorPage[T any] struct {
	raw        map[string]any
	items      []*T
	nextCursor string
}

// Items returns the entries of this page.
func (p *CursorPage[T]) Items() []*T { return p.items }

// NextCursor returns the CursorParams.Cursor of the next page, empty on the last page.
func (p *CursorPage[T]) NextCursor() string { return p.nextCursor }

// HasMore reports whether a next page exists.
func (p *CursorPage[T]) HasMore() bool { return p.nextCursor != "" }

// Raw returns the decoded response body.
func (p *CursorPage[T]) Raw() map[string]any { return p.raw }

func getCursorPage[T any](ctx context.Context, api *connectAPI, path string, params *CursorParams, model func(map[string]any) *T) (*CursorPage[T], error) {
	data, err := api.get(ctx, path, params.query())
	if err != nil {
		return nil, err
	}
	return &CursorPage[T]{raw: data, items: models(data, "data", model), nextCursor: strictString(data, "next_cursor")}, nil
}

// CursorIterator walks all entries of a cursor list, fetching the next page only
// when the current one is used up. It is not safe for concurrent use.
type CursorIterator[T any] struct {
	fetch   func(params *CursorParams) (*CursorPage[T], error)
	params  CursorParams
	page    []*T
	index   int
	current *T
	done    bool
	err     error
}

func newCursorIterator[T any](params *CursorParams, fetch func(params *CursorParams) (*CursorPage[T], error)) *CursorIterator[T] {
	iterator := &CursorIterator[T]{fetch: fetch}
	if params != nil {
		iterator.params = *params
	}
	return iterator
}

// Next advances to the next entry, fetching the next page when needed. It
// returns false at the end of the list or after an error (see Err).
func (it *CursorIterator[T]) Next() bool {
	for {
		if it.index < len(it.page) {
			it.current = it.page[it.index]
			it.index++
			return true
		}
		it.current = nil
		if it.done {
			return false
		}
		page, err := it.fetch(&it.params)
		if err != nil {
			it.err, it.done = err, true
			return false
		}
		it.page, it.index = page.items, 0
		it.params.Cursor = String(page.nextCursor)
		it.done = !page.HasMore()
	}
}

// Item returns the entry Next advanced to.
func (it *CursorIterator[T]) Item() *T { return it.current }

// Err returns the error that stopped the iteration, nil at a regular end.
func (it *CursorIterator[T]) Err() error { return it.err }
