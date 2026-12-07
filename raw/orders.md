# Orders

> Bought orders — list, settings, rotation, credentials, VPN config, protocol change, recovery, feedback — client.Orders().

An order is a bought proxy; its `ID` is the proxy `ID` of the [Client API](/client).

`Order`: `{ID, ProxyID, UserID, Login, Password, Protocol, Host, Port, IPVersion, Private, GeoCountry, GeoRegion, GeoCity, GeoOperator, RotateIPToken, RotateIPFreq, IPRotatedAt, CityRotation, RotateCityFreq, CityRotatedAt, CredentialsChangedAt, CredentialsChangeSeenAt, Fingerprint, Price, Fee, Income, Bonus, ProlongPeriod, ProlongStatus, ProlongOrderID, Period, BatchOrderID, StopAt, CreatedAt, UpdatedAt}`. Money fields are decimal strings; nullable fields are pointers.

All methods can return `*AuthError` (401, or 403 for another account's order), `*NotFoundError`, `*BannedError`, `*RateLimitError` and `*TransportError`.

## List

Your orders, newest first, 15 per page.

```go
func (a *OrdersAPI) List(ctx context.Context, p OrdersListParams) (Page[BuyerOrder], error)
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
        From
      </code>
      
      , <code>
        To
      </code>
    </td>
    
    <td>
      <code>
        string
      </code>
    </td>
    
    <td>
      Creation time bounds, inclusive. Prefer ISO-8601 with an offset: a value without one is read as UTC+3.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        Page
      </code>
    </td>
    
    <td>
      <code>
        int
      </code>
    </td>
    
    <td>
      From 1; <code>
        0
      </code>
      
       — the first.
    </td>
  </tr>
</tbody>
</table>

`Page[T]`: `{Data []T, Links {First, Last, Prev, Next}, Meta {CurrentPage, From, LastPage, Links, Path, PerPage, To, Total}}`. `BuyerOrder` is `Order` plus `Proxy`, `Cashback`, `DebitBonusTransaction`, `CreditBonusTransaction`.

```go
page, err := client.Orders().List(ctx, onlineproxy.OrdersListParams{Page: 1})
if err != nil {
    return err
}
fmt.Println(page.Meta.Total, "orders")
```

## Update

Changes rotation intervals and auto-renewal; `nil` fields keep their values.

```go
func (a *OrdersAPI) Update(ctx context.Context, id int64, p UpdateOrderParams) (Order, error)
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
      Minutes, 0–60; <code>
        0
      </code>
      
       — off.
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
      Hours: 0 (off), 2, 8, 12 or 24.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        ProlongPeriod
      </code>
    </td>
    
    <td>
      <code>
        *int
      </code>
    </td>
    
    <td>
      Auto-renewal period, days.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        ProlongOff
      </code>
    </td>
    
    <td>
      <code>
        bool
      </code>
    </td>
    
    <td>
      Turns auto-renewal off (sends <code>
        prolong_period: null
      </code>
      
      ); wins over <code>
        ProlongPeriod
      </code>
      
      .
    </td>
  </tr>
</tbody>
</table>

```go
order, err := client.Orders().Update(ctx, id, onlineproxy.UpdateOrderParams{ProlongPeriod: onlineproxy.Ptr(30)})
if err != nil {
    return err
}
fmt.Println(*order.ProlongPeriod) // 30

_, err = client.Orders().Update(ctx, id, onlineproxy.UpdateOrderParams{ProlongOff: true})
if err != nil {
    return err
}
```

Errors: `*ValidationError` (`The selected renewal period is not available.`, `Renewal is not available.`), `*APIError` 400 `Proxy expired.`.

## Rotate

Queues an IP rotation. Once per 60 s per order.

```go
func (a *OrdersAPI) Rotate(ctx context.Context, id int64) (OrderRotation, error)
```

```go
r, err := client.Orders().Rotate(ctx, id)
if err != nil {
    return err
}
fmt.Println("next rotation in", r.RotateIPAvailableIn, "s")
```

Errors: `*RateLimitError` (cooldown), `*APIError` 400 (no IP rotation, or not active).

## Credentials

Current connection settings of an active order. 10 requests per minute per user.

```go
func (a *OrdersAPI) Credentials(ctx context.Context, id int64) (Credentials, error)
```

`Credentials`: `{Protocol, Host, Port, Login, Password}`.

```go
c, err := client.Orders().Credentials(ctx, id)
if err != nil {
    return err
}
fmt.Printf("%s://%s:%s@%s:%d\n", c.Protocol, c.Login, c.Password, c.Host, c.Port)
```

Errors: `*APIError` 400 `Order is not on sale`.

## ExternalIP

The IP address seen through the proxy. Can take about 10 s.

```go
func (a *OrdersAPI) ExternalIP(ctx context.Context, id int64) (ExternalIP, error)
```

```go
ip, err := client.Orders().ExternalIP(ctx, id)
if err != nil {
    return err
}
fmt.Println(ip.IP)
```

Errors: `*APIError` 400 (not active, IP not determined).

## VpnConfig

Downloads the OpenVPN configuration of an active order whose provider supports it.

```go
func (a *OrdersAPI) VpnConfig(ctx context.Context, id int64) (VpnConfig, error)
```

`VpnConfig`: `{ContentType, Filename string, Bytes []byte}`. `ContentType` is `text/plain` (a `config.ovpn`) or `application/zip`, depending on the provider; `Filename` is `""` without a `Content-Disposition`.

```go
file, err := client.Orders().VpnConfig(ctx, id)
if err != nil {
    return err
}
name := file.Filename
if name == "" {
    name = "config.ovpn"
}
if err := os.WriteFile(name, file.Bytes, 0o600); err != nil {
    return err
}
```

Errors: `*APIError` 400 (not active, no VPN), `*APIError` 500 (invalid provider answer).

## ChangeProtocol

Switches the proxy to another protocol, at most twice per order. Credentials or even the proxy may change: apply the `To` values.

```go
func (a *OrdersAPI) ChangeProtocol(ctx context.Context, id int64, protocol Protocol) (ProtocolChange, error)
```

`ProtocolChange`: `{ID, OrderID, Changes, CreatedAt, UpdatedAt}`; `Changes` has `Protocol`, `Login`, `Password`, `Host`, `Port`, `ProxyID`, each a `*Change[T]` (`{From, To}`), `nil` when unchanged.

```go
change, err := client.Orders().ChangeProtocol(ctx, id, onlineproxy.SOCKS5)
if err != nil {
    return err
}
if p := change.Changes.Port; p != nil {
    fmt.Println("new port", p.To)
}
```

Errors: `*APIError` 400 `Protocol change is not available.`, `*RateLimitError` (a change in progress, `RetryAfter` `nil`), `*ValidationError`.

## Recover

Queues a recovery of a non-working private proxy: health check, reboot, check again and, with `replaceAllowed`, a replacement.

```go
func (a *OrdersAPI) Recover(ctx context.Context, id int64, replaceAllowed bool) (ProxyRecovery, error)
```

`ProxyRecovery`: `{ID, OrderID, ReplaceAllowed, State, Precheck, Reboot, Postcheck, Replace, ReplaceChanges, Status, TicketID, AvailableIn, CreatedAt, UpdatedAt}`. `Status` is `nil` while in progress.

```go
recovery, err := client.Orders().Recover(ctx, id, false)
if err != nil {
    return err
}
fmt.Println(recovery.ID, recovery.State)
```

Errors: `*APIError` 400 `Recovery is not supported.` / `Order is not on sale`, `*RateLimitError` (the previous recovery is not finished, or the reboot interval).

## Recovery

A recovery; poll it until `Status` is not `nil`.

```go
func (a *OrdersAPI) Recovery(ctx context.Context, recoveryID int64) (ProxyRecovery, error)
```

```go
r, err := client.Orders().Recovery(ctx, 7)
if err != nil {
    return err
}
if r.Status != nil {
    fmt.Println("finished:", *r.Status)
}
```

Errors: `*NotFoundError` `ProxyRecovery not found.`.

## Feedback

Creates the order feedback, or updates it; `nil` / `""` fields keep their values.

```go
func (a *OrdersAPI) Feedback(ctx context.Context, id int64, p FeedbackParams) (Feedback, error)
```

`FeedbackParams`: `{Rating *bool, Review string}`; `Review` is 4–255 characters. `Feedback`: `{ID, OrderID, Rating, Review, CreatedAt, UpdatedAt}`.

```go
fb, err := client.Orders().Feedback(ctx, id, onlineproxy.FeedbackParams{Rating: onlineproxy.Ptr(true), Review: "Stable and fast"})
if err != nil {
    return err
}
fmt.Println(fb.ID)
```

Errors: `*ValidationError`.
