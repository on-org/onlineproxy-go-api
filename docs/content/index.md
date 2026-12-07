---
title: onlineproxy-go-api
description: Typed, dependency-free Go client for the OnlineProxy API — buy mobile proxies, manage and rotate them.
---

## Install

Go 1.22 or newer. Standard library only, no third-party dependencies.

```bash
go get github.com/on-org/onlineproxy-go-api
```

## Quick start

Check the balance, pick a tariff, buy a proxy, rotate its IP.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

func main() {
	ctx := context.Background()
	client := onlineproxy.New(os.Getenv("ONLINEPROXY_KEY"))

	b, err := client.Client().Balance(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("balance:", b.Balance, "USD")

	filter := onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}, Type: []onlineproxy.ProxyType{onlineproxy.Private}}
	tariffs, err := client.Client().Tariffs(ctx, filter)
	if err != nil {
		log.Fatal(err)
	}
	if len(tariffs) == 0 {
		log.Fatal("nothing on sale")
	}

	// The price must be the current tariff price; the balance is charged.
	proxy, err := client.Client().Order(ctx, onlineproxy.OrderProxyParams{
		Filters: onlineproxy.OrderFilter{ProxyFilter: filter},
		Period:  tariffs[0].Period,
		Price:   tariffs[0].Price,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s://%s:%d\n", proxy.Protocol, proxy.Host, proxy.Port)

	if proxy.RotateIPURL != nil {
		if err := client.Client().Rotate(ctx, *proxy.RotateIPURL); err != nil {
			log.Fatal(err)
		}
	}
}
```

## Client options

```go
func New(apiKey string, opts ...Option) *Client
```

```go
client := onlineproxy.New("your-token",
	onlineproxy.WithLang("en"),
	onlineproxy.WithTimeout(15*time.Second),
)
fmt.Println(client.Client() != nil)
```

| Option | Default | Description |
|---|---|---|
| `apiKey` (argument) | — | API token (`<id>\|<secret>`), sent as `Authorization: Bearer <apiKey>`, never in the URL. May be `""` for `Client().Rotate`, `Sale().Catalog`, `Sale().Countries`. |
| `WithBaseURL(string)` | `https://onlineproxy.io/api/` | API root; the client appends `client/v1/…` or `v1/…`. Trailing slash optional. |
| `WithLang(string)` | — | Language of server messages (`lang` query parameter), e.g. `en`, `ru`. Unset: the account language. |
| `WithTimeout(time.Duration)` | `30 * time.Second` | Per-request timeout; applies to an injected client too. |
| `WithHTTPClient(*http.Client)` | `&http.Client{}` | Transport: a proxy, a custom TLS setup, or a fake in tests. |

Every request sends `Accept: application/json` and `User-Agent: onlineproxy-go-api/<version>`. Every method takes a `context.Context` first; the client is safe for concurrent use.

Sections: [`client.Client()`](/client) (Client API: buy one proxy, manage, rotate), [`client.Sale()`](/sale) (catalog, pools, batch and deferred purchases), [`client.Orders()`](/orders) (bought orders), [`client.Account()`](/account) (balances, config). Offline testing: [package `mock`](/testing).

Result structs keep the server's field set with Go names (`rotate_ip_url` → `RotateIPURL`). Money is a decimal `string` (`"2.50"`), never a float — except the `Account().Payment()` amounts (`json.Number`) and `Account().Fee().Percent` (`float64`), which the server sends as numbers; dates are ISO-8601 strings; fields the server may send as `null` are pointers. The `{"data": …}` wrapper of the `v1` API is removed, except for the paginated `Orders().List`. The lists of `Client().Filters` are always slices (the server may send objects with numeric keys).

Inputs are option structs: zero fields are not sent. Filters are `ProxyFilter{GeoCountry, GeoRegion, GeoCity, GeoOperator, Type, Protocol}` (slices; empty = any), plus `CityRotation` in `OrderFilter` for purchases. Use `onlineproxy.Ptr(v)` for the pointer fields of update parameters. A path id below 1 returns `onlineproxy.ErrInvalidID` without a request.

## Error handling

Branch on the type or `Status`, never on `Message`: it is localized.

| Error | When | Fields |
|---|---|---|
| `*APIError` | Any error answer: 400 business refusals, 500, and HTTP 200 `{"error": "…"}` (billing errors of `Sale().OrderMany`, `Sale().BatchOrder`, `Account().CheckBalance`). | `Status`, `Message`, `Errors`, `Body` |
| `*AuthError` | 401 (missing or wrong token, API access disabled, IP not allowed) or 403 (another account's resource). | embeds `APIError` |
| `*BannedError` | 456: the account is banned. | embeds `APIError` |
| `*NotFoundError` | 404: unknown id. | embeds `APIError` |
| `*ValidationError` | 422; `Errors` maps a field path (`filters.type`) to messages. | embeds `APIError` |
| `*RateLimitError` | 429: rate limit (60/min Client API, 120/min `v1`) or a per-proxy cooldown. | `RetryAfter *int` (seconds, `nil` without `Retry-After`) |
| `*TransportError` | Network error, request timeout, canceled context, or a body that is not JSON. | `Status` (`0` without a response), `Body` (first 500 bytes), `Err` |

The status errors unwrap to `*APIError`, so `errors.As(err, &apiErr)` matches all of them. `*TransportError` unwraps to its cause, so `errors.Is(err, context.Canceled)` works.

```go
_, err := client.Orders().Rotate(ctx, id)
var rateLimit *onlineproxy.RateLimitError
var invalid *onlineproxy.ValidationError
var apiErr *onlineproxy.APIError
switch {
case errors.As(err, &rateLimit):
	if rateLimit.RetryAfter != nil {
		fmt.Println("retry in", *rateLimit.RetryAfter, "s")
	}
case errors.As(err, &invalid):
	fmt.Println(invalid.Errors)
case errors.As(err, &apiErr):
	fmt.Println(apiErr.Status, apiErr.Message)
case err != nil:
	return err
}
```

The client does not throttle or retry.

## Testing

The bundled mock (`github.com/on-org/onlineproxy-go-api/mock`) answers like the real API in-process, so your tests need no network, token or money:

```go
m := mock.New(mock.WithBalance("10.00"))
client := m.Client()
proxy, err := client.Client().Order(ctx, onlineproxy.OrderProxyParams{
	Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}},
	Period:  1,
	Price:   "2.50",
})
if err != nil {
	return err
}
fmt.Println(proxy.Host, m.Balance()) // … 7.50
```

More in [Testing](/testing).
