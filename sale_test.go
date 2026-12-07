package onlineproxy_test

// client.Sale() through a fake transport with the captures as answers.

import (
	"testing"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

const saleFilters = `{"geo_country":["DE"],"geo_region":[],"geo_city":[],"geo_operator":[],"type":["private"],"protocol":[],"city_rotation":false}`

func TestSaleCatalogWithoutTokenNoDataWrapper(t *testing.T) {
	body := fixture(t, "get_api_v1_sale_catalog_anon_200")
	c, f := fakeClient(t, []reply{ok(body)})
	catalog, err := c.Sale().Catalog(ctx)
	must(t, err)
	eq(t, catalog, decodeAs[[]onlineproxy.CatalogItem](t, body))
	periods := []int{}
	for _, p := range catalog[0].Periods {
		periods = append(periods, p.Period)
	}
	eq(t, periods, []int{1, 7, 30})
	eq(t, *catalog[0].Types[0].Price, "0.54")
	eq(t, f.last().path, "v1/sale/catalog")
	eq(t, f.last().header.Get("Authorization"), "")
}

func TestSaleCountriesWithoutTokenUnwrapped(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_v1_sale_countries_anon_200"))})
	got, err := c.Sale().Countries(ctx)
	must(t, err)
	eq(t, got, []string{"AD", "AE", "AF"})
	eq(t, f.last().path, "v1/sale/countries")
	eq(t, f.last().header.Get("Authorization"), "")
}

func TestSalePools(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_v1_sale_pools_200"))})
	pools, err := c.Sale().Pools(ctx, onlineproxy.ProxyFilter{Type: []onlineproxy.ProxyType{onlineproxy.Shared, onlineproxy.Private}}, onlineproxy.PoolsParams{Period: 1, CityRotation: true})
	must(t, err)
	eq(t, pools[2], onlineproxy.Pool{Filters: onlineproxy.PoolFilters{GeoCountry: "US", Type: "private"}, Count: 2, Price: "4.00", Period: 1})
	eq(t, f.last().header.Get("Authorization"), "Bearer test-key")
	eq(t, f.last().query, q("type[]", "shared", "type[]", "private", "period", "1", "city_rotation", "1"))
}

func TestSaleOffer(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_v1_sale_offer_200"))})
	offer, err := c.Sale().Offer(ctx, onlineproxy.OfferParams{Filters: onlineproxy.OfferFilter{Type: onlineproxy.Shared, GeoCity: []string{"Kyiv"}}, Period: 7, Price: "3.25", Count: 1})
	must(t, err)
	eq(t, offer.GeoCity, []string{"Kyiv"})
	eq(t, *offer.Rotate, onlineproxy.OfferRotate{Configurable: false, Freq: []int{3}})
	eq(t, offer.VPN, false)
	eq(t, f.last().path, "v1/sale/offer")
	eq(t, f.last().query, q("filters[geo_city][]", "Kyiv", "filters[type]", "shared", "period", "7", "price", "3.25", "count", "1"))
}

func TestSaleOrderManyUnwrapsOrder(t *testing.T) {
	body := fixture(t, "put_api_v1_orders_order_flow_200")
	order := decodeAs[struct{ Data onlineproxy.Order }](t, body).Data
	c, f := fakeClient(t, []reply{{status: 201, body: body}, {status: 201, body: body}})
	got, err := c.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}}, Period: 1, Price: "2.50"})
	must(t, err)
	eq(t, got, order)
	eq(t, [2]string{f.calls[0].method, f.calls[0].path}, [2]string{"POST", "v1/sale/order"})
	jsonEq(t, f.calls[0].body, `{"filters":{"geo_country":["DE"]},"period":1,"price":"2.50"}`)
	_, err = c.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{
		Period: 7, Price: "1.00", ProxyID: 9, ReferrerShopID: "shop1",
		Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{Type: []onlineproxy.ProxyType{"private"}}},
	})
	must(t, err)
	jsonEq(t, f.calls[1].body, `{"filters":{"type":["private"]},"period":7,"price":"1.00","proxy_id":9,"referrer_shop_id":"shop1"}`)
}

func TestSaleBatchOrder(t *testing.T) {
	batch := `{"id":4,"user_id":1,"filters":` + saleFilters + `,"period":7,"price":"12.00","count":3,"status":"new","created_at":"x","updated_at":"x"}`
	c, f := fakeClient(t, []reply{{status: 201, body: `{"data":` + batch + `}`}})
	got, err := c.Sale().BatchOrder(ctx, onlineproxy.BatchOrderParams{Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}}, Period: 7, Price: "12.00", Count: 3})
	must(t, err)
	eq(t, got, decodeAs[onlineproxy.BatchOrder](t, batch))
	eq(t, got.Filters.Type, []onlineproxy.ProxyType{"private"})
	eq(t, f.last().path, "v1/sale/batchOrder")
	jsonEq(t, f.last().body, `{"filters":{"geo_country":["DE"]},"period":7,"price":"12.00","count":3}`)
}

func TestSaleSubscribe(t *testing.T) {
	sub := `{"id":2,"user_id":1,"email":"me@example.com","filters":` + saleFilters + `,"period":null,"check_at":null,"satisfied_at":null,"created_at":"x","updated_at":"x"}`
	c, f := fakeClient(t, []reply{{status: 201, body: `{"data":` + sub + `}`}})
	got, err := c.Sale().Subscribe(ctx, onlineproxy.SubscribeParams{Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}}, Email: "me@example.com"})
	must(t, err)
	eq(t, got, decodeAs[onlineproxy.Subscription](t, sub))
	eq(t, got.Period, (*int)(nil))
	eq(t, f.last().path, "v1/sale/order/subscriptions")
	jsonEq(t, f.last().body, `{"filters":{"geo_country":["DE"]},"email":"me@example.com"}`)
}

func TestSaleDeferredOrders(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_v1_deferred-orders_200")), ok(`{"data":[]}`)})
	got, err := c.Sale().DeferredOrders(ctx, onlineproxy.DeferredOrdersParams{})
	must(t, err)
	eq(t, got, []onlineproxy.DeferredOrder{})
	_, err = c.Sale().DeferredOrders(ctx, onlineproxy.DeferredOrdersParams{Status: "pending", Recent: true})
	must(t, err)
	eq(t, f.calls[0].path, "v1/deferred-orders")
	eq(t, [2][][2]string{f.calls[0].query, f.calls[1].query}, [2][][2]string{{}, q("status", "pending", "recent", "1")})
}

func TestSaleCreateDeferredOrder(t *testing.T) {
	c, f := fakeClient(t, []reply{{status: 201, body: `{"data":{"id":3,"status":"new","price":"2.50"}}`}})
	got, err := c.Sale().CreateDeferredOrder(ctx, onlineproxy.SaleOrderParams{Period: 1, Price: "2.50"})
	must(t, err)
	eq(t, [3]any{got.ID, got.Status, got.Price}, [3]any{int64(3), "new", "2.50"})
	eq(t, [2]string{f.last().method, f.last().path}, [2]string{"POST", "v1/deferred-orders"})
	jsonEq(t, f.last().body, `{"period":1,"price":"2.50"}`)
}
