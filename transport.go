package dpay

import (
	"net/http"

	"github.com/dpayglobal/dpay-go-sdk/internal/wire"
)

// transport sends JSON over HTTP. Client and ConnectClient share it: base URLs,
// SDK headers, body encoding, response decoding and error mapping.
type transport struct {
	baseURLs   wire.BaseURLs
	httpClient HTTPDoer
	// apiKey is the partner key of dpay Connect, nil in a merchant client. The
	// key is added to a request only in send, so no caller handles it.
	apiKey connectAPIKey
}

func newTransport(opts []Option) (transport, error) {
	config := &clientConfig{timeout: defaultTimeout}
	for _, apply := range opts {
		apply(config)
	}
	if config.err != nil {
		return transport{}, config.err
	}

	httpClient := config.httpClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: config.timeout, CheckRedirect: doNotFollowRedirects}
	}
	return transport{
		baseURLs:   wire.NewBaseURLs(config.baseURLs.APIPayments, config.baseURLs.Panel, config.baseURLs.Gateway),
		httpClient: httpClient,
	}, nil
}
