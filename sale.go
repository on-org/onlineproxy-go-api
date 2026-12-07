package onlineproxy

import (
	"context"
	"net/http"
)

// SaleAPI is the catalog and purchases (v1/sale, v1/deferred-orders): client.Sale().
type SaleAPI struct {
	c *Client
}

// data unwraps the `{"data": …}` answers of the v1 API.
type data[T any] struct {
	Data T `json:"data"`
}

// saleBody is the JSON body of sale/order and deferred-orders.
type saleBody struct {
	Filters        *wireFilter `json:"filters,omitempty"`
	Period         int         `json:"period,omitempty"`
	Price          string      `json:"price,omitempty"`
	ProxyID        int64       `json:"proxy_id,omitempty"`
	ReferrerShopID string      `json:"referrer_shop_id,omitempty"`
}

func (p SaleOrderParams) body() saleBody {
	return saleBody{p.Filters.body(), p.Period, p.Price, p.ProxyID, p.ReferrerShopID}
}

// Catalog returns the public price overview per country (no token needed).
func (a *SaleAPI) Catalog(ctx context.Context) ([]CatalogItem, error) {
	out := []CatalogItem{}
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/sale/catalog", noAuth: true}, &out)
	return out, err
}

// Countries returns the country codes enabled for the catalog, sorted (no token needed). Not the countries in stock.
func (a *SaleAPI) Countries(ctx context.Context) ([]string, error) {
	out := data[[]string]{Data: []string{}}
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/sale/countries", noAuth: true}, &out)
	return out.Data, err
}

// Pools returns the sale pools: one item per period, country, type and price, with the stock at that price.
func (a *SaleAPI) Pools(ctx context.Context, filter ProxyFilter, p PoolsParams) ([]Pool, error) {
	q := filter.wire().query(nil, "").int("period", p.Period).flag("city_rotation", p.CityRotation)
	out := data[[]Pool]{Data: []Pool{}}
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/sale/pools", query: q}, &out)
	return out.Data, err
}

// Offer returns what Count purchases of the pool (Filters.Type, Period, Price) would get.
func (a *SaleAPI) Offer(ctx context.Context, p OfferParams) (Offer, error) {
	f := p.Filters
	w := wireFilter{
		GeoCountry: f.GeoCountry, GeoRegion: f.GeoRegion, GeoCity: f.GeoCity, GeoOperator: f.GeoOperator,
		Protocol: toStrings(f.Protocol), CityRotation: f.CityRotation,
	}
	q := w.query(nil, "filters").add("filters[type]", string(f.Type)).
		int("period", p.Period).add("price", p.Price).int("count", p.Count)
	var out Offer
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/sale/offer", query: q}, &out)
	return out, err
}

// OrderMany buys one proxy from the pool with this Period and Price (bonus balance first, then money). Showcase
// purchase: ProxyID with ReferrerShopID. 400 `Insufficient funds.` / `No proxies available to order`. (The name is
// kept for parity with the other SDKs.)
func (a *SaleAPI) OrderMany(ctx context.Context, p SaleOrderParams) (Order, error) {
	var out data[Order]
	err := a.c.do(ctx, request{method: http.MethodPost, path: "v1/sale/order", body: p.body()}, &out)
	return out.Data, err
}

// BatchOrder queues the purchase of Count (2–10) proxies from one pool; a background job buys them.
func (a *SaleAPI) BatchOrder(ctx context.Context, p BatchOrderParams) (BatchOrder, error) {
	body := struct {
		Filters *wireFilter `json:"filters,omitempty"`
		Period  int         `json:"period,omitempty"`
		Price   string      `json:"price,omitempty"`
		Count   int         `json:"count,omitempty"`
	}{p.Filters.body(), p.Period, p.Price, p.Count}
	var out data[BatchOrder]
	err := a.c.do(ctx, request{method: http.MethodPost, path: "v1/sale/batchOrder", body: body}, &out)
	return out.Data, err
}

// Subscribe asks for an e-mail once matching proxies are in stock. An identical open subscription is returned as is.
func (a *SaleAPI) Subscribe(ctx context.Context, p SubscribeParams) (Subscription, error) {
	body := struct {
		Filters *wireFilter `json:"filters,omitempty"`
		Period  int         `json:"period,omitempty"`
		Email   string      `json:"email,omitempty"`
	}{p.Filters.body(), p.Period, p.Email}
	var out data[Subscription]
	err := a.c.do(ctx, request{method: http.MethodPost, path: "v1/sale/order/subscriptions", body: body}, &out)
	return out.Data, err
}

// DeferredOrders returns your deferred orders (not paginated).
func (a *SaleAPI) DeferredOrders(ctx context.Context, p DeferredOrdersParams) ([]DeferredOrder, error) {
	q := params(nil).add("status", p.Status).flag("recent", p.Recent)
	out := data[[]DeferredOrder]{Data: []DeferredOrder{}}
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/deferred-orders", query: q}, &out)
	return out.Data, err
}

// CreateDeferredOrder saves a purchase to run after a balance top-up that references it. No debit now.
func (a *SaleAPI) CreateDeferredOrder(ctx context.Context, p SaleOrderParams) (DeferredOrder, error) {
	var out data[DeferredOrder]
	err := a.c.do(ctx, request{method: http.MethodPost, path: "v1/deferred-orders", body: p.body()}, &out)
	return out.Data, err
}
