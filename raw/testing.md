# Testing

> Test your integration offline with the bundled mock — no network, token or money.

Package `github.com/on-org/onlineproxy-go-api/mock` is a fake of the OnlineProxy API that ships with the module. `mock.Mock` is an `http.RoundTripper` that answers like the real backend — same shapes, same statuses and messages, `Retry-After` on cooldowns — and keeps a balance, offers, orders and their rotation times. Your code talks to a normal `*onlineproxy.Client`, so nothing in it changes for tests. It is deterministic: ids, logins, ports and rotation tokens come from a counter, and time stands still until you call `AdvanceClock`. Standard library only; it is not linked into your binary unless you import it. A `Mock` is safe for concurrent use.

## Setup

```go
m := mock.New(mock.WithBalance("10.00"))
client := m.Client() // a *onlineproxy.Client wired to the mock, in-process

b, err := client.Client().Balance(ctx)
if err != nil {
    return err
}
fmt.Println(b.Balance) // 10.00
```

```go
func New(opts ...Option) *Mock

func WithAPIKey(key string) Option       // default "mock-key" (mock.DefaultAPIKey)
func WithBalance(amount string) Option   // USD, default "100.00"
func WithOffers(offers ...Offer) Option  // replaces the defaults
func WithClock(t time.Time) Option       // start time, default 2026-01-01T00:00:00Z
```

<table>
<thead>
  <tr>
    <th>
      Option
    </th>
    
    <th>
      Default
    </th>
    
    <th>
      Description
    </th>
  </tr>
</thead>

<tbody>
  <tr>
    <td>
      <code>
        WithAPIKey
      </code>
    </td>
    
    <td>
      <code>
        "mock-key"
      </code>
    </td>
    
    <td>
      Token the mock accepts. <code>
        m.Client()
      </code>
      
       uses it.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        WithBalance
      </code>
    </td>
    
    <td>
      <code>
        "100.00"
      </code>
    </td>
    
    <td>
      Starting balance, USD, a decimal string. <code>
        New
      </code>
      
       panics on anything else.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        WithOffers
      </code>
    </td>
    
    <td>
      DE private and US shared, see below
    </td>
    
    <td>
      What is on sale.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        WithClock
      </code>
    </td>
    
    <td>
      <code>
        2026-01-01T00:00:00Z
      </code>
    </td>
    
    <td>
      Start of the mock clock; it moves only with <code>
        AdvanceClock
      </code>
      
      .
    </td>
  </tr>
</tbody>
</table>

`mock.Offer`: `{Country, Type, Operator, City, Region string; Protocol []onlineproxy.Protocol; Prices map[int]string (period → "2.50"); Stock int; CityRotation *bool}`. Defaults:

<table>
<thead>
  <tr>
    <th>
      Country
    </th>
    
    <th>
      Type
    </th>
    
    <th>
      Operator / City
    </th>
    
    <th>
      Prices (1 / 7 / 30 days)
    </th>
    
    <th>
      Stock
    </th>
    
    <th>
      City rotation
    </th>
  </tr>
</thead>

<tbody>
  <tr>
    <td>
      <code>
        DE
      </code>
    </td>
    
    <td>
      <code>
        private
      </code>
    </td>
    
    <td>
      Vodafone / Berlin
    </td>
    
    <td>
      <code>
        2.50
      </code>
      
       / <code>
        12.00
      </code>
      
       / <code>
        40.00
      </code>
    </td>
    
    <td>
      5
    </td>
    
    <td>
      yes
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        US
      </code>
    </td>
    
    <td>
      <code>
        shared
      </code>
    </td>
    
    <td>
      Verizon / New York
    </td>
    
    <td>
      <code>
        0.90
      </code>
      
       / <code>
        5.00
      </code>
      
       / <code>
        18.00
      </code>
    </td>
    
    <td>
      5
    </td>
    
    <td>
      no
    </td>
  </tr>
</tbody>
</table>

`m.Client(opts...)` takes the usual [client options](/#client-options) (`WithLang`, `WithTimeout`, …). To build the client yourself — for example to test a wrong token — pass the mock as the transport; any base URL works:

```go
m := mock.New()
client := onlineproxy.New("wrong-token", onlineproxy.WithHTTPClient(&http.Client{Transport: m}))
_, err := client.Client().Balance(ctx) // *AuthError 401 Unauthenticated.
fmt.Println(err)
```

Code that needs a real URL (another process, a client you cannot inject an `http.Client` into) can serve the same mock on `127.0.0.1`. `mock.Start` takes the same options and every helper below works on the returned `*mock.Server`:

```go
srv := mock.Start()
defer srv.Close()
client := onlineproxy.New(mock.DefaultAPIKey, onlineproxy.WithBaseURL(srv.BaseURL())) // or srv.Client()
fmt.Println(client.Client().Balance(ctx))
```

## A full example

Buy a proxy, rotate its IP, hit the 120-second cooldown, move the clock, rotate again. No sleeping: the cooldown follows the mock clock.

```go
// rotate_test.go
package myapp

import (
    "context"
    "errors"
    "testing"
    "time"

    onlineproxy "github.com/on-org/onlineproxy-go-api"
    "github.com/on-org/onlineproxy-go-api/mock"
)

func TestRotatesWaitsOutTheCooldown(t *testing.T) {
    ctx := context.Background()
    m := mock.New(mock.WithBalance("10.00"))
    client := m.Client()

    filter := onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}
    tariffs, err := client.Client().Tariffs(ctx, filter)
    if err != nil {
        t.Fatal(err)
    }
    proxy, err := client.Client().Order(ctx, onlineproxy.OrderProxyParams{
        Filters: onlineproxy.OrderFilter{ProxyFilter: filter},
        Period:  tariffs[0].Period,
        Price:   tariffs[0].Price,
    })
    if err != nil {
        t.Fatal(err)
    }
    if m.Balance() != "7.50" {
        t.Fatalf("balance %s", m.Balance())
    }

    if err := client.Client().Rotate(ctx, *proxy.RotateIPURL); err != nil {
        t.Fatal(err)
    }
    var rateLimit *onlineproxy.RateLimitError
    err = client.Client().Rotate(ctx, *proxy.RotateIPURL)
    if !errors.As(err, &rateLimit) || rateLimit.RetryAfter == nil || *rateLimit.RetryAfter != 120 {
        t.Fatalf("want a 120 s cooldown, got %v", err)
    }

    m.AdvanceClock(120 * time.Second)
    if err := client.Client().Rotate(ctx, *proxy.RotateIPURL); err != nil {
        t.Fatal(err)
    }
}
```

## Errors

`FailNext(status, body, opts...)` makes the next request (or, with `mock.OnPath(path)`, the next one to `path`, relative to `/api/`) answer that status. A `nil` body is the server's default: `{"message": "Unauthenticated."}` for 401, `Too Many Attempts.` plus `Retry-After: 60` for 429, `Banned` for 456, `{message, errors: {}}` for 422. `FailNext(200, map[string]any{"error": "WARNING_LOW_BALANCE"})` reproduces the billing answer the server sends with HTTP 200. `FailNextTransport(opts...)` makes the next request fail with a non-JSON body (`*TransportError`, default HTTP 502, or `mock.WithStatus(n)`).

```go
// failures_test.go
package myapp

import (
    "context"
    "errors"
    "testing"

    onlineproxy "github.com/on-org/onlineproxy-go-api"
    "github.com/on-org/onlineproxy-go-api/mock"
)

func TestMapsServerFailures(t *testing.T) {
    ctx := context.Background()
    m := mock.New()
    client := m.Client()

    m.FailNext(456, nil)
    var banned *onlineproxy.BannedError
    if _, err := client.Client().Balance(ctx); !errors.As(err, &banned) {
        t.Fatalf("want BannedError, got %v", err)
    }

    m.FailNext(200, map[string]any{"error": "WARNING_LOW_BALANCE"}, mock.OnPath("v1/sale/order"))
    var apiErr *onlineproxy.APIError
    _, err := client.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{Period: 1, Price: "2.50"})
    if !errors.As(err, &apiErr) || apiErr.Status != 200 || apiErr.Message != "WARNING_LOW_BALANCE" {
        t.Fatalf("want the billing error, got %v", err)
    }

    m.FailNextTransport(mock.WithStatus(503))
    var transport *onlineproxy.TransportError
    if _, err := client.Client().Balance(ctx); !errors.As(err, &transport) || transport.Status != 503 {
        t.Fatalf("want TransportError 503, got %v", err)
    }

    b, err := client.Client().Balance(ctx) // failures are one-shot
    if err != nil || b.Balance != "100.00" {
        t.Fatalf("balance %v, %v", b, err)
    }
}
```

The state produces the real errors too: 401 `Unauthenticated.` without a valid token, 404 `Order not found.` for an unknown id, 422 with `Errors` for invalid parameters, 400 `No proxies available to order` for a wrong price or no stock, `Low Balance` / `Insufficient funds.` when the balance is short, `Order is not on sale` / `Proxy expired.` for an expired order, 429 with `Retry-After` on the rotation cooldowns (token 120 s, order 60 s, city 180 s).

## Inspecting requests

`m.Requests()` lists every request received: `mock.Request{Method, Path, Query url.Values, Body any, Header http.Header}`, `Path` relative to `/api/`, `Body` the decoded JSON.

```go
// requests_test.go
package myapp

import (
    "context"
    "slices"
    "testing"

    onlineproxy "github.com/on-org/onlineproxy-go-api"
    "github.com/on-org/onlineproxy-go-api/mock"
)

func TestSendsFiltersWithBrackets(t *testing.T) {
    m := mock.New()
    if _, err := m.Client().Client().Tariffs(context.Background(), onlineproxy.ProxyFilter{GeoCountry: []string{"DE", "US"}}); err != nil {
        t.Fatal(err)
    }

    r := m.Requests()[0]
    if r.Method != "GET" || r.Path != "client/v1/tariffs" || !slices.Equal(r.Query["geo_country[]"], []string{"DE", "US"}) {
        t.Fatalf("%+v", r)
    }
    if r.Header.Get("Authorization") != "Bearer mock-key" {
        t.Fatal(r.Header)
    }
}
```

## Control API

<table>
<thead>
  <tr>
    <th>
      Member
    </th>
    
    <th>
      Description
    </th>
  </tr>
</thead>

<tbody>
  <tr>
    <td>
      <code>
        Client(opts...)
      </code>
    </td>
    
    <td>
      A normal <code>
        *onlineproxy.Client
      </code>
      
       wired to the mock.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        RoundTrip
      </code>
      
      , <code>
        ServeHTTP
      </code>
    </td>
    
    <td>
      The mock as <code>
        http.RoundTripper
      </code>
      
       and <code>
        http.Handler
      </code>
      
      .
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        SetBalance(amount)
      </code>
      
       / <code>
        Balance()
      </code>
    </td>
    
    <td>
      Set / read the balance, a decimal string. <code>
        SetBalance
      </code>
      
       panics on an invalid amount.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        AddOffer(offer)
      </code>
    </td>
    
    <td>
      Put an offer on sale.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        SetStock(country, typ, n)
      </code>
    </td>
    
    <td>
      Set the stock of an offer; an error for an unknown one.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        AdvanceClock(d)
      </code>
    </td>
    
    <td>
      Move time forward (whole seconds): cooldowns run down, orders expire.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        Expire(orderID)
      </code>
    </td>
    
    <td>
      The order ends now; an error for an unknown one.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        FailNext(status, body, opts...)
      </code>
    </td>
    
    <td>
      The next request answers that status and body (<code>
        OnPath
      </code>
      
       limits it to one path).
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        FailNextTransport(opts...)
      </code>
    </td>
    
    <td>
      The next request fails with a non-JSON body (<code>
        OnPath
      </code>
      
      , <code>
        WithStatus
      </code>
      
      ).
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        Orders()
      </code>
    </td>
    
    <td>
      Copies of the bought orders (<code>
        mock.Order
      </code>
      
      , price in cents), oldest first.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        Requests()
      </code>
    </td>
    
    <td>
      Log of the requests received.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        Reset()
      </code>
    </td>
    
    <td>
      Back to the state of <code>
        New
      </code>
      
       (balance, offers, clock).
    </td>
  </tr>
</tbody>
</table>

## What the mock does

- **Client API**: `Filters` lists the values of offers in stock (`geo_country` arrives as an object with numeric keys when there are more than two countries, as on the server — the client normalizes it); `Tariffs` gives the minimum price per period; `Order` takes the exact minimum price, charges the balance and lowers the stock; `Proxies` splits active and expired by the clock; `UpdateProxy` validates the frequencies; fingerprints work on private proxies only.
- **Sale**: `Catalog`, `Countries`, `Pools` and `Offer` are derived from the offers; `OrderMany` buys at an exact pool price; `BatchOrder` buys all `Count` at once or answers 400; showcase purchases (`ProxyID`) are not modelled (422 `The proxy_id is invalid.`); subscriptions and deferred orders are stored (deferred ones stay `new`: nothing links them to a top-up).
- **Orders**: paginated 15 per page with `Links`/`Meta`; `ExternalIP` is `192.0.2.<id mod 256>`; `VpnConfig` is a `text/plain` `config.ovpn`; `ChangeProtocol` switches protocol and port (at most twice); `Recover` succeeds at once; `Feedback` answers 201, then 200.
- **Account**: `Payment` amounts are numbers, bonus `nil`; `CheckBalance` uses the money balance only; `Periods` `[1 7 14 30]`; `Fee` 30 % / `0.30`.
- Not imitated: the global rate limits (60/120 per minute), bonuses, reboot intervals of recoveries, another account's resources (403).
