package onlineproxy_test

import (
	"bytes"
	"encoding/json"
	"testing"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

// strict decodes raw into a T and fails on any field the model does not describe.
func strict[T any](t *testing.T, name string) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader([]byte(fixture(t, name))))
	dec.DisallowUnknownFields()
	var v T
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

type wrapped[T any] struct {
	Data T `json:"data"`
}

// Every field of every successful capture has a field in its model.
func TestModelsDescribeEveryCapturedField(t *testing.T) {
	strict[onlineproxy.Balance](t, "get_api_client_v1_balance_200")
	strict[onlineproxy.Balance](t, "get_api_client_v1_balance_flow_200")
	strict[onlineproxy.AvailableFilters](t, "get_api_client_v1_filters_200")
	strict[onlineproxy.AvailableFilters](t, "get_api_client_v1_filters_flow_200")
	strict[[]onlineproxy.Tariff](t, "get_api_client_v1_tariffs_200")
	strict[[]onlineproxy.Proxy](t, "get_api_client_v1_proxies_200")
	strict[[]onlineproxy.Proxy](t, "get_api_client_v1_proxies_flow_200")
	strict[onlineproxy.Proxy](t, "get_api_client_v1_proxies_order_flow_200")
	strict[onlineproxy.Proxy](t, "put_api_client_v1_proxies_order_flow_200")
	strict[[]onlineproxy.CatalogItem](t, "get_api_v1_sale_catalog_anon_200")
	strict[wrapped[[]string]](t, "get_api_v1_sale_countries_anon_200")
	strict[wrapped[[]onlineproxy.Pool]](t, "get_api_v1_sale_pools_200")
	strict[onlineproxy.Offer](t, "get_api_v1_sale_offer_200")
	strict[wrapped[[]onlineproxy.DeferredOrder]](t, "get_api_v1_deferred-orders_200")
	strict[onlineproxy.Page[onlineproxy.BuyerOrder]](t, "get_api_v1_orders_buyer_200")
	strict[onlineproxy.Page[onlineproxy.BuyerOrder]](t, "get_api_v1_orders_buyer_flow_200")
	strict[wrapped[onlineproxy.Order]](t, "put_api_v1_orders_order_flow_200")
	strict[onlineproxy.OrderRotation](t, "post_api_v1_orders_order_rotate_flow_202")
	strict[wrapped[onlineproxy.Credentials]](t, "get_api_v1_orders_order_credentials_flow_200")
	strict[wrapped[onlineproxy.Balances]](t, "get_api_v1_user_payment_200")
	strict[wrapped[onlineproxy.Balances]](t, "get_api_v1_user_payment_flow_200")
	strict[wrapped[onlineproxy.BalanceCheck]](t, "get_api_v1_user_payment_check-balance_200")
	strict[wrapped[[]int]](t, "get_api_v1_config_periods_200")
	strict[wrapped[onlineproxy.Fee]](t, "get_api_v1_config_fee_200")
}
