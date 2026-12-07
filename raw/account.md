# Account

> Money and bonus balances, purchase check, rental periods and the service fee — client.Account().

All methods can return `*AuthError`, `*BannedError`, `*RateLimitError` and `*TransportError`.

## Payment

Money and bonus balances.

```go
func (a *AccountAPI) Payment(ctx context.Context) (Balances, error)
```

`Balances`: `{Payment *Payment, Bonus *Bonus}`. `Payment`: `{ID, IDUser, Spent, IncomeUSD, IncomeNow, CreatedAt, UpdatedAt, Balance}` — the amounts are JSON **numbers** here, unlike everywhere else, kept as `json.Number` so no precision is lost. `Bonus`: `{ID, UserID, Balance, CreatedAt, UpdatedAt}` with `Balance` a decimal string; `nil` until the first bonus. For the money balance as a string use [`Client().Balance`](/client#balance).

```go
b, err := client.Account().Payment(ctx)
if err != nil {
    return err
}
if b.Payment != nil {
    fmt.Println("balance", b.Payment.Balance.String())
}
if b.Bonus != nil {
    fmt.Println("bonus", b.Bonus.Balance)
}
```

## CheckBalance

Whether the balances cover `count` proxies at `price` each, and how the payment would be split (bonus balance first).

```go
func (a *AccountAPI) CheckBalance(ctx context.Context, price string, count int) (BalanceCheck, error)
```

<table>
<thead>
  <tr>
    <th>
      Param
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
        price
      </code>
    </td>
    
    <td>
      <code>
        string
      </code>
    </td>
    
    <td>
      Price of one proxy, USD.
    </td>
  </tr>
  
  <tr>
    <td>
      <code>
        count
      </code>
    </td>
    
    <td>
      <code>
        int
      </code>
    </td>
    
    <td>
      1–10.
    </td>
  </tr>
</tbody>
</table>

`BalanceCheck`: `{Enough bool, Lack, BonusUsage, BonusLeft, BonusCredit, BalanceUsage, BalanceLeft string}`, amounts as decimal strings.

```go
check, err := client.Account().CheckBalance(ctx, "2.50", 3)
if err != nil {
    return err
}
if !check.Enough {
    fmt.Println("top up", check.Lack, "USD")
}
```

Errors: `*ValidationError`, `*APIError` with `Status` 200 for a billing error (`Payment not found!`).

## Periods

Rental periods in days. Deprecated by the server: prefer [`Sale().Pools`](/sale#pools).

```go
func (a *AccountAPI) Periods(ctx context.Context) ([]int, error)
```

```go
periods, err := client.Account().Periods(ctx)
if err != nil {
    return err
}
fmt.Println(periods) // [1 7 14 30]
```

## Fee

The service fee included in catalog prices: `Percent` of the price, at least `Min`. Purchases below `Min` are refused.

```go
func (a *AccountAPI) Fee(ctx context.Context) (Fee, error)
```

`Fee`: `{Percent float64, Min string}`.

```go
fee, err := client.Account().Fee(ctx)
if err != nil {
    return err
}
fmt.Println(fee.Percent, fee.Min)
```
