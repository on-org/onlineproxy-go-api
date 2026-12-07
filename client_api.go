package onlineproxy

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// ClientAPI is the Client API (client/v1): client.Client().
type ClientAPI struct {
	c *Client
}

// Balance returns the account balance in USD.
func (a *ClientAPI) Balance(ctx context.Context) (Balance, error) {
	var out Balance
	err := a.c.do(ctx, request{method: http.MethodGet, path: "client/v1/balance"}, &out)
	return out, err
}

// Filters returns the filter values of proxies available for purchase under filter. Lists are normalized to slices.
func (a *ClientAPI) Filters(ctx context.Context, filter ProxyFilter) (AvailableFilters, error) {
	var out AvailableFilters
	err := a.c.do(ctx, request{method: http.MethodGet, path: "client/v1/filters", query: filter.wire().query(nil, "")}, &out)
	return out, err
}

// Tariffs returns the periods available under filter with their current minimum price; empty when nothing is
// available.
func (a *ClientAPI) Tariffs(ctx context.Context, filter ProxyFilter) ([]Tariff, error) {
	out := []Tariff{}
	err := a.c.do(ctx, request{method: http.MethodGet, path: "client/v1/tariffs", query: filter.wire().query(nil, "")}, &out)
	return out, err
}

// Order buys one proxy and charges the balance. Price must equal the current tariff price for Period and the same
// filters. Not idempotent. 400 (*APIError) when nothing matches, the price differs, or the balance is low.
func (a *ClientAPI) Order(ctx context.Context, p OrderProxyParams) (Proxy, error) {
	body := struct {
		Filters *wireFilter `json:"filters,omitempty"`
		Period  int         `json:"period,omitempty"`
		Price   string      `json:"price,omitempty"`
	}{p.Filters.body(), p.Period, p.Price}
	var out Proxy
	err := a.c.do(ctx, request{method: http.MethodPost, path: "client/v1/order", body: body}, &out)
	return out, err
}

// Proxies returns your active proxies, or with expired the finished ones. No pagination, no guaranteed order.
func (a *ClientAPI) Proxies(ctx context.Context, expired bool) ([]Proxy, error) {
	out := []Proxy{}
	err := a.c.do(ctx, request{method: http.MethodGet, path: "client/v1/proxies", query: params(nil).flag("expired", expired)}, &out)
	return out, err
}

// Proxy returns one proxy, in any state.
func (a *ClientAPI) Proxy(ctx context.Context, id int64) (Proxy, error) {
	var out Proxy
	path, err := pathID("client/v1/proxies/", id, "")
	if err != nil {
		return out, err
	}
	err = a.c.do(ctx, request{method: http.MethodGet, path: path}, &out)
	return out, err
}

// UpdateProxy changes the automatic IP / city rotation frequency; 0 disables it. Returns the updated proxy.
func (a *ClientAPI) UpdateProxy(ctx context.Context, id int64, p UpdateProxyParams) (Proxy, error) {
	var out Proxy
	path, err := pathID("client/v1/proxies/", id, "")
	if err != nil {
		return out, err
	}
	body := struct {
		RotateIPFreq   *int `json:"rotate_ip_freq,omitempty"`
		RotateCityFreq *int `json:"rotate_city_freq,omitempty"`
	}{p.RotateIPFreq, p.RotateCityFreq}
	err = a.c.do(ctx, request{method: http.MethodPut, path: path, body: body}, &out)
	return out, err
}

// RotateCity queues a change of the proxy server within the city (once per 180 s per proxy).
func (a *ClientAPI) RotateCity(ctx context.Context, id int64) error {
	path, err := pathID("client/v1/proxies/", id, "/rotate-city")
	if err != nil {
		return err
	}
	return a.c.do(ctx, request{method: http.MethodPost, path: path}, nil)
}

// FingerprintProfiles returns the TCP-fingerprint profiles of a private proxy and the current one.
func (a *ClientAPI) FingerprintProfiles(ctx context.Context, id int64) (FingerprintProfiles, error) {
	var out FingerprintProfiles
	path, err := pathID("client/v1/proxies/", id, "/fingerprint-profiles")
	if err != nil {
		return out, err
	}
	err = a.c.do(ctx, request{method: http.MethodGet, path: path}, &out)
	return out, err
}

// SetFingerprint sets the TCP-fingerprint profile (one of FingerprintProfiles().Profiles), or resets it to the
// provider default with nil.
func (a *ClientAPI) SetFingerprint(ctx context.Context, id int64, value *string) error {
	path, err := pathID("client/v1/proxies/", id, "/fingerprint")
	if err != nil {
		return err
	}
	body := map[string]*string{"fingerprint": value}
	return a.c.do(ctx, request{method: http.MethodPut, path: path, body: body}, nil)
}

// Rotate queues an IP rotation by the proxy's rotation token, once per 120 s per proxy. Pass the `token` of
// RotateIPURL or the whole RotateIPURL. Sends no bearer token. Success means queued, not done.
func (a *ClientAPI) Rotate(ctx context.Context, tokenOrURL string) error {
	token := tokenOrURL
	if lower := strings.ToLower(tokenOrURL); strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		token = ""
		if u, err := url.Parse(tokenOrURL); err == nil {
			token = u.Query().Get("token")
		}
	}
	q := params(nil).add("token", token)
	return a.c.do(ctx, request{method: http.MethodGet, path: "client/v1/rotate", query: q, noAuth: true}, nil)
}
