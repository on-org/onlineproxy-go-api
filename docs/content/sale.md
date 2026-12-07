---
title: Sale
description: Catalog, pools, purchases, batch orders, stock subscriptions and deferred orders — client.Sale().
navigation:
  order: 2
---

The sale part of the cabinet API (`https://onlineproxy.io/api/v1`). Prices are grouped into pools: one per period, country, type and price. Buy at a pool `Price` exactly.

`OrderFilter`: `ProxyFilter` (slices, empty = any) plus `CityRotation bool`. The server echoes stored filters as `SaleFilters` (`{GeoCountry, GeoRegion, GeoCity, GeoOperator, Type, Protocol, CityRotation}`, every field present).

All methods except `Catalog` and `Countries` need a token and can return `*AuthError`, `*BannedError`, `*RateLimitError` (120 requests per minute) and `*TransportError`.

## Catalog

Public price overview per country. No token needed.

```go
func (a *SaleAPI) Catalog(ctx context.Context) ([]CatalogItem, error)
```

`CatalogItem`: `{Country, Types []CatalogTypePrice, Periods []CatalogPeriod}`; `CatalogTypePrice` is `{Type, Price *string}` (`nil` when not in stock), `CatalogPeriod` is `{Period, Types}`.

```go
catalog, err := client.Sale().Catalog(ctx)
if err != nil {
	return err
}
for _, item := range catalog {
	fmt.Println(item.Country, len(item.Periods))
}
```

## Countries

Country codes enabled for the catalog, sorted. No token needed. Not the list of countries in stock.

```go
func (a *SaleAPI) Countries(ctx context.Context) ([]string, error)
```

```go
codes, err := client.Sale().Countries(ctx)
if err != nil {
	return err
}
fmt.Println(codes) // [AD AE …]
```

## Pools

Sale pools with the stock at each price.

```go
func (a *SaleAPI) Pools(ctx context.Context, filter ProxyFilter, p PoolsParams) ([]Pool, error)
```

`PoolsParams`: `{Period int (1, 7, 14 or 30; 0 — any), CityRotation bool}`. `Pool`: `{Filters {GeoCountry, Type}, Count, Price, Period}`.

```go
pools, err := client.Sale().Pools(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}, onlineproxy.PoolsParams{Period: 7})
if err != nil {
	return err
}
for _, p := range pools {
	fmt.Println(p.Filters.GeoCountry, p.Filters.Type, p.Price, p.Count)
}
```

Errors: `*ValidationError`.

## Offer

What `Count` purchases of a pool would get. Here the type is a single value.

```go
func (a *SaleAPI) Offer(ctx context.Context, p OfferParams) (Offer, error)
```

| Field | Type | Description |
|---|---|---|
| `Filters` | `OfferFilter` | `OrderFilter` fields with a required single `Type ProxyType`. |
| `Period` | `int` | Days: 1, 7, 14 or 30. |
| `Price` | `string` | A pool price. |
| `Count` | `int` | 1–10. |

`Offer`: `{GeoCity, GeoOperator []string, Rotate *OfferRotate ({Configurable, Freq}), Network []string ("3g", "4g", "5g"), VPN, FingerprintSupported}`.

```go
offer, err := client.Sale().Offer(ctx, onlineproxy.OfferParams{
	Filters: onlineproxy.OfferFilter{Type: onlineproxy.Shared, GeoCountry: []string{"US"}},
	Period:  7,
	Price:   "5.00",
	Count:   2,
})
if err != nil {
	return err
}
fmt.Println(offer.GeoCity, offer.Network)
```

Errors: `*APIError` 400 `No proxies available to order` (no pool at this price or not enough stock), `*ValidationError`.

## OrderMany

Buys one proxy from a pool and debits the balance (bonus balance first, up to 30 % of the price). Synchronous: returns the created order.

```go
func (a *SaleAPI) OrderMany(ctx context.Context, p SaleOrderParams) (Order, error)
```

| Field | Type | Description |
|---|---|---|
| `Filters` | `OrderFilter` | Pool filters. |
| `Period`, `Price` | `int`, `string` | The pool's period and exact price. |
| `ProxyID`, `ReferrerShopID` | `int64`, `string` | Showcase purchase of a seller's proxy: both together. |

```go
order, err := client.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{
	Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}},
	Period:  1,
	Price:   "2.50",
})
if err != nil {
	return err
}
fmt.Println(order.ID, order.Host, order.Port)
```

Errors: `*APIError` 400 `Insufficient funds.` / `No proxies available to order`, `*APIError` with `Status` 200 for a billing error (`Payment not found!`), `*ValidationError`.

## BatchOrder

Queues the purchase of 2–10 proxies from one pool. A background job buys them; the created orders carry `BatchOrderID`.

```go
func (a *SaleAPI) BatchOrder(ctx context.Context, p BatchOrderParams) (BatchOrder, error)
```

`BatchOrderParams`: `{Filters OrderFilter, Period int, Price string, Count int}`. `BatchOrder`: `{ID, UserID, Filters, Period, Price, Count, Status, CreatedAt, UpdatedAt}`; `Status` is `new` in this answer.

```go
batch, err := client.Sale().BatchOrder(ctx, onlineproxy.BatchOrderParams{
	Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"US"}}},
	Period:  7,
	Price:   "5.00",
	Count:   3,
})
if err != nil {
	return err
}
fmt.Println(batch.ID, batch.Status)
```

Errors: `*APIError` 400 `Insufficient funds.` / `No proxies available to order`, `*APIError` status 200 (billing), `*ValidationError`.

## Subscribe

E-mail notification once matching proxies are in stock.

```go
func (a *SaleAPI) Subscribe(ctx context.Context, p SubscribeParams) (Subscription, error)
```

`SubscribeParams`: `{Filters OrderFilter, Period int (0 — any), Email string}`. An identical open subscription is returned unchanged. `Subscription`: `{ID, UserID, Email, Filters, Period *int, CheckAt, SatisfiedAt *string, CreatedAt, UpdatedAt}`.

```go
sub, err := client.Sale().Subscribe(ctx, onlineproxy.SubscribeParams{
	Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"FR"}}},
	Email:   "me@example.com",
})
if err != nil {
	return err
}
fmt.Println(sub.ID)
```

Errors: `*APIError` 400 `Proxy in stock` (buy instead), `*RateLimitError` with `RetryAfter` `nil` at 25 subscriptions, `*ValidationError`.

## DeferredOrders

Your deferred orders, not paginated.

```go
func (a *SaleAPI) DeferredOrders(ctx context.Context, p DeferredOrdersParams) ([]DeferredOrder, error)
```

`DeferredOrdersParams`: `{Status string, Recent bool}`. `Recent` — only those updated within 30 minutes. `Status`: `new`, `pending`, `success`, `missing`, `low_balance`, `failed`, `expired`; `""` — any.

```go
pending, err := client.Sale().DeferredOrders(ctx, onlineproxy.DeferredOrdersParams{Status: "pending"})
if err != nil {
	return err
}
fmt.Println(len(pending))
```

## CreateDeferredOrder

Saves a purchase to run after a balance top-up that references its id. No balance check, no debit now.

```go
func (a *SaleAPI) CreateDeferredOrder(ctx context.Context, p SaleOrderParams) (DeferredOrder, error)
```

`DeferredOrder`: `{ID, UserID, PaymentOrderID, ShopUserID, ProxyID, Filters, Period, Price, TestAllowReal, Status, OrderID, CreatedAt, UpdatedAt}`.

```go
deferred, err := client.Sale().CreateDeferredOrder(ctx, onlineproxy.SaleOrderParams{
	Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}},
	Period:  30,
	Price:   "40.00",
})
if err != nil {
	return err
}
fmt.Println(deferred.ID, deferred.Status)
```

Errors: `*APIError` 400 `No proxies available to order` (no pool at this price), `*ValidationError`.
