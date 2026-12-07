package onlineproxy_test

// client.Account() through a fake transport with the captures as answers.

import (
	"encoding/json"
	"testing"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

func TestAccountPaymentNumbersBonusNull(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_v1_user_payment_200"))})
	got, err := c.Account().Payment(ctx)
	must(t, err)
	p := got.Payment
	eq(t, [3]json.Number{p.Balance, p.Spent, p.IncomeUSD}, [3]json.Number{"97.5", "2.5", "0"})
	eq(t, got.Bonus, (*onlineproxy.Bonus)(nil))
	eq(t, f.last().path, "v1/user/payment")
}

func TestAccountCheckBalance(t *testing.T) {
	c, f := fakeClient(t, []reply{
		ok(fixture(t, "get_api_v1_user_payment_check-balance_200")),
		{status: 422, body: fixture(t, "get_api_v1_user_payment_check-balance_422")},
	})
	got, err := c.Account().CheckBalance(ctx, "1.00", 1)
	must(t, err)
	eq(t, [3]any{got.Enough, got.Lack, got.BalanceLeft}, [3]any{true, "0.00", "96.50"})
	eq(t, f.calls[0].path, "v1/user/payment/check-balance")
	eq(t, f.calls[0].query, q("price", "1.00", "count", "1"))
	_, err = c.Account().CheckBalance(ctx, "", 0)
	eq(t, as[*onlineproxy.ValidationError](t, err).Errors["count"], []string{"The count field is required."})
	eq(t, f.calls[1].query, [][2]string{})
}

func TestAccountPeriods(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_v1_config_periods_200"))})
	got, err := c.Account().Periods(ctx)
	must(t, err)
	eq(t, got, []int{1, 7, 14})
	eq(t, f.last().path, "v1/config/periods")
}

func TestAccountFee(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_v1_config_fee_200"))})
	got, err := c.Account().Fee(ctx)
	must(t, err)
	eq(t, got, onlineproxy.Fee{Percent: 30, Min: "0.30"})
	eq(t, f.last().path, "v1/config/fee")
}
