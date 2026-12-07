package onlineproxy

import (
	"context"
	"net/http"
)

// AccountAPI is the balances and configuration (v1/user, v1/config): client.Account().
type AccountAPI struct {
	c *Client
}

// Payment returns the money and bonus balances. The money amounts are JSON numbers here (json.Number).
func (a *AccountAPI) Payment(ctx context.Context) (Balances, error) {
	var out data[Balances]
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/user/payment"}, &out)
	return out.Data, err
}

// CheckBalance tells whether the balances cover count proxies at price each, and how the payment would be split.
func (a *AccountAPI) CheckBalance(ctx context.Context, price string, count int) (BalanceCheck, error) {
	q := params(nil).add("price", price).int("count", count)
	var out data[BalanceCheck]
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/user/payment/check-balance", query: q}, &out)
	return out.Data, err
}

// Periods returns the rental periods, days (deprecated by the server; prefer Sale().Pools).
func (a *AccountAPI) Periods(ctx context.Context) ([]int, error) {
	out := data[[]int]{Data: []int{}}
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/config/periods"}, &out)
	return out.Data, err
}

// Fee returns the service fee included in catalog prices.
func (a *AccountAPI) Fee(ctx context.Context) (Fee, error) {
	var out data[Fee]
	err := a.c.do(ctx, request{method: http.MethodGet, path: "v1/config/fee"}, &out)
	return out.Data, err
}
