# Client API

> Balance, tariffs, buying one proxy, managing and rotating proxies — client.Client().

The Client API (`https://onlineproxy.io/api/client/v1`) is the minimal integration: check prices, buy one proxy, manage it. A proxy here is the same object as an order in [`client.Orders()`](/orders): `proxy.ID` works there too.

`ProxyFilter`: `{GeoCountry, GeoRegion, GeoCity, GeoOperator []string; Type []ProxyType; Protocol []Protocol}` — empty = any value. `ProxyType` is `onlineproxy.Private` or `onlineproxy.Shared`, `Protocol` is `onlineproxy.HTTP` or `onlineproxy.SOCKS5`.

`Proxy`: `{ID, Login, Password, Protocol, Host, Port, GeoCountry, GeoCity, GeoOperator, Private, RotateIPURL, RotateIPFreq, RotateIPFreqOptions, CityRotation, RotateCityFreq, StartAt, StopAt}`. `Login`/`Password`/`GeoCity`/`GeoOperator` are `*string` (may be `nil`); `RotateIPURL` is `nil` when the IP cannot be rotated on demand.

All methods can return `*AuthError` (401), `*BannedError` (456), `*RateLimitError` (429, 60 requests per minute) and `*TransportError`.

## Balance

Account balance in USD.

```go
func (a *ClientAPI) Balance(ctx context.Context) (Balance, error)
```

`Balance.Balance` is a decimal string with 2 decimals, negative when below zero.

```go
b, err := client.Client().Balance(ctx)
if err != nil {
    return err
}
fmt.Println(b.Balance) // "97.50"
```

## Filters

Filter values of the proxies available for purchase under the given filters.

```go
func (a *ClientAPI) Filters(ctx context.Context, filter ProxyFilter) (AvailableFilters, error)
```

`AvailableFilters`: `{GeoCountry []*string, GeoRegion []*string, GeoCity []FilterCity, GeoOperator []FilterOperator, Type []ProxyType, Protocol []Protocol}`; `FilterCity` is `{GeoCity, GeoCountry}`, `FilterOperator` is `{GeoOperator, GeoCountry}`. The server may send any list as an object with numeric keys (`{"0": "RU", "2": "BG"}`); the client always returns slices, in order.

```go
f, err := client.Client().Filters(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}})
if err != nil {
    return err
}
for _, c := range f.GeoCity {
    fmt.Println(c.GeoCountry, c.GeoCity)
}
```

Errors: `*ValidationError` for malformed filters.

## Tariffs

Purchase periods under the filters with their current minimum price.

```go
func (a *ClientAPI) Tariffs(ctx context.Context, filter ProxyFilter) ([]Tariff, error)
```

`Tariff`: `{Period int, Price string}`. Empty when nothing is available. Pass `Period` and `Price` unchanged to `Order`.

```go
tariffs, err := client.Client().Tariffs(ctx, onlineproxy.ProxyFilter{
    GeoCountry: []string{"DE"},
    Type:       []onlineproxy.ProxyType{onlineproxy.Private},
})
if err != nil {
    return err
}
fmt.Println(tariffs)
```

## Order

Buys one proxy and charges the balance. Not idempotent: each call buys a new proxy.

```go
func (a *ClientAPI) Order(ctx context.Context, p OrderProxyParams) (Proxy, error)
```

<table>
<thead>
  <tr>
    <th>
      Field
    </th>
    
    <th>
      Type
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
        Filters
      </code>
    </td>
    
    <td>
      <code>
        OrderFilter
      </code>
    </td>
    
    <td>
      <code>
        ProxyFilter
      </code>
      
       plus <code>
        CityRotation bool
      </code>
      
       (<code>
        true
      </code>
      
       — only proxies with city rotation). Use the same filters as for <code>
        Tariffs
      </code>
      
      .
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        Period
      </code>
    </td>
    
    <td>
      <code>
        int
      </code>
    </td>
    
    <td>
      Days, a <code>
        Period
      </code>
      
       of <code>
        Tariffs
      </code>
      
      .
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        Price
      </code>
    </td>
    
    <td>
      <code>
        string
      </code>
    </td>
    
    <td>
      Must equal the current <code>
        Price
      </code>
      
       of that period for the same filters (higher too is refused).
    </td>
  </tr>
</tbody>
</table>

```go
proxy, err := client.Client().Order(ctx, onlineproxy.OrderProxyParams{
    Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}},
    Period:  1,
    Price:   "2.50",
})
if err != nil {
    return err
}
fmt.Println(proxy.ID, proxy.Host, proxy.Port)
```

Errors: `*APIError` 400 `No proxies available to order` (nothing matches, or the price is not the current one) or `Low Balance`; `*ValidationError` (a missing period or price).

## Proxies

Your proxies, without pagination, in no guaranteed order.

```go
func (a *ClientAPI) Proxies(ctx context.Context, expired bool) ([]Proxy, error)
```

`false`: active proxies. `true`: only finished ones (expired or refunded). Proxies of auto-renewal orders that have not started are in neither list.

```go
active, err := client.Client().Proxies(ctx, false)
if err != nil {
    return err
}
finished, err := client.Client().Proxies(ctx, true)
if err != nil {
    return err
}
fmt.Println(len(active), len(finished))
```

## Proxy

One proxy, in any state.

```go
func (a *ClientAPI) Proxy(ctx context.Context, id int64) (Proxy, error)
```

```go
proxy, err := client.Client().Proxy(ctx, id)
if err != nil {
    return err
}
fmt.Println(proxy.StopAt)
```

Errors: `*NotFoundError`, `*AuthError` 403 (another account's proxy).

## UpdateProxy

Changes the automatic IP and city rotation frequency. `0` disables it; `nil` fields are not sent.

```go
func (a *ClientAPI) UpdateProxy(ctx context.Context, id int64, p UpdateProxyParams) (Proxy, error)
```

<table>
<thead>
  <tr>
    <th>
      Field
    </th>
    
    <th>
      Type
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
        RotateIPFreq
      </code>
    </td>
    
    <td>
      <code>
        *int
      </code>
    </td>
    
    <td>
      Minutes, 0–60. Non-zero needs <code>
        RotateIPURL
      </code>
      
      .
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        RotateCityFreq
      </code>
    </td>
    
    <td>
      <code>
        *int
      </code>
    </td>
    
    <td>
      Hours: 0, 2, 8, 12 or 24. Non-zero needs <code>
        CityRotation
      </code>
      
      .
    </td>
  </tr>
</tbody>
</table>

```go
proxy, err := client.Client().UpdateProxy(ctx, id, onlineproxy.UpdateProxyParams{RotateIPFreq: onlineproxy.Ptr(5)})
if err != nil {
    return err
}
fmt.Println(proxy.RotateIPFreq) // 5
```

Errors: `*ValidationError` (out of range, unsupported rotation), `*APIError` 400 `Proxy expired.`, `*NotFoundError`.

## RotateCity

Queues a change of the proxy server within the same city. Once per 180 s per proxy.

```go
func (a *ClientAPI) RotateCity(ctx context.Context, id int64) error
```

```go
if err := client.Client().RotateCity(ctx, id); err != nil {
    return err
}
```

Errors: `*RateLimitError` (cooldown; `RetryAfter` holds the seconds left), `*APIError` 400 (no city rotation, or not active).

## FingerprintProfiles

TCP-fingerprint profiles a private proxy supports, and the current one.

```go
func (a *ClientAPI) FingerprintProfiles(ctx context.Context, id int64) (FingerprintProfiles, error)
```

`FingerprintProfiles`: `{Profiles []string, Current *string}`.

```go
fp, err := client.Client().FingerprintProfiles(ctx, id)
if err != nil {
    return err
}
fmt.Println(fp.Profiles, fp.Current)
```

Errors: `*APIError` 400 `Provider doesn't support fingerprint.` (shared proxy or provider without fingerprints).

## SetFingerprint

Sets the TCP-fingerprint profile, or resets it to the provider default with `nil`.

```go
func (a *ClientAPI) SetFingerprint(ctx context.Context, id int64, value *string) error
```

```go
if err := client.Client().SetFingerprint(ctx, id, onlineproxy.Ptr("Windows 7")); err != nil {
    return err
}
if err := client.Client().SetFingerprint(ctx, id, nil); err != nil { // provider default
    return err
}
```

Errors: `*ValidationError` (`Invalid fingerprint value.`), `*APIError` 400 (not active, provider error).

## Rotate

Queues an IP rotation of the proxy. Once per 120 s per proxy. Authorized by the proxy's rotation token, not by the API token: no `Authorization` header is sent.

```go
func (a *ClientAPI) Rotate(ctx context.Context, tokenOrURL string) error
```

Pass the whole `RotateIPURL` or its `token` value. Anyone with that URL can rotate the IP: keep it secret.

```go
proxy, err := client.Client().Proxy(ctx, id)
if err != nil {
    return err
}
if proxy.RotateIPURL != nil {
    if err := client.Client().Rotate(ctx, *proxy.RotateIPURL); err != nil {
        return err
    }
}
```

`nil` means the rotation is queued, not done. Errors: `*RateLimitError` (cooldown), `*APIError` 400 `Proxy expired or doesn't exist.`, `*ValidationError` (a missing or malformed token).
