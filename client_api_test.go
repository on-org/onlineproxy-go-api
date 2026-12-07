package onlineproxy_test

// client.Client() (Client API) through a fake transport with the captures as answers.

import (
	"strings"
	"testing"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

func TestClientBalance(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_client_v1_balance_200"))})
	b, err := c.Client().Balance(ctx)
	must(t, err)
	eq(t, b, onlineproxy.Balance{Balance: "97.50"})
	eq(t, [2]string{f.last().method, f.last().path}, [2]string{"GET", "client/v1/balance"})
}

func TestClientFiltersNormalizesObjectsWithNumericKeys(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_client_v1_filters_200"))})
	got, err := c.Client().Filters(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"US", "DE"}, Type: []onlineproxy.ProxyType{onlineproxy.Private}})
	must(t, err)
	eq(t, f.last().path, "client/v1/filters")
	eq(t, f.last().query, q("geo_country[]", "US", "geo_country[]", "DE", "type[]", "private"))
	eq(t, got, onlineproxy.AvailableFilters{
		GeoCountry: []*string{ptr("US"), ptr("DE"), ptr("GB")},
		GeoRegion:  []*string{ptr("New York"), ptr("Land Berlin"), ptr("England")},
		GeoCity: []onlineproxy.FilterCity{
			{GeoCity: "New York", GeoCountry: "US"}, {GeoCity: "Berlin", GeoCountry: "DE"}, {GeoCity: "London", GeoCountry: "GB"},
		},
		GeoOperator: []onlineproxy.FilterOperator{
			{GeoOperator: "Verizon", GeoCountry: "US"}, {GeoOperator: "Telekom", GeoCountry: "DE"}, {GeoOperator: "EE", GeoCountry: "GB"},
		},
		Type:     []onlineproxy.ProxyType{"private", "shared"},
		Protocol: []onlineproxy.Protocol{"http", "socks5"},
	})
}

func TestClientFiltersPlainArraysAndNullItems(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(`{"geo_country":["RU",null],"geo_region":[],"geo_city":[],"geo_operator":[],"type":["shared"],"protocol":["http"]}`)})
	got, err := c.Client().Filters(ctx, onlineproxy.ProxyFilter{})
	must(t, err)
	eq(t, got, onlineproxy.AvailableFilters{
		GeoCountry: []*string{ptr("RU"), nil}, GeoRegion: []*string{}, GeoCity: []onlineproxy.FilterCity{},
		GeoOperator: []onlineproxy.FilterOperator{}, Type: []onlineproxy.ProxyType{"shared"}, Protocol: []onlineproxy.Protocol{"http"},
	})
	eq(t, f.last().query, [][2]string{})
}

func TestClientTariffs(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_client_v1_tariffs_200"))})
	tariffs, err := c.Client().Tariffs(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"UA"}, Protocol: []onlineproxy.Protocol{"http", "socks5"}})
	must(t, err)
	eq(t, tariffs[1], onlineproxy.Tariff{Period: 7, Price: "3.25"})
	eq(t, f.last().query, q("geo_country[]", "UA", "protocol[]", "http", "protocol[]", "socks5"))
}

func TestClientOrderPostsJSONEmptyFiltersOmitted(t *testing.T) {
	proxy := fixture(t, "get_api_client_v1_proxies_order_flow_200")
	c, f := fakeClient(t, []reply{{status: 201, body: proxy}, {status: 201, body: proxy}})
	got, err := c.Client().Order(ctx, onlineproxy.OrderProxyParams{
		Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}, GeoCity: []string{}, Type: []onlineproxy.ProxyType{"private"}}},
		Period:  1, Price: "2.50",
	})
	must(t, err)
	eq(t, got, decodeAs[onlineproxy.Proxy](t, proxy))
	eq(t, got.ID, int64(3122))
	eq(t, *got.Login, "user123")
	call := f.calls[0]
	eq(t, [2]string{call.method, call.path}, [2]string{"POST", "client/v1/order"})
	eq(t, call.header.Get("Content-Type"), "application/json")
	jsonEq(t, call.body, `{"filters":{"geo_country":["DE"],"type":["private"]},"period":1,"price":"2.50"}`)

	_, err = c.Client().Order(ctx, onlineproxy.OrderProxyParams{Filters: onlineproxy.OrderFilter{CityRotation: true}, Period: 7, Price: "12.00"})
	must(t, err)
	jsonEq(t, f.calls[1].body, `{"filters":{"city_rotation":true},"period":7,"price":"12.00"}`)
}

func TestClientProxiesExpiredFlag(t *testing.T) {
	c, f := fakeClient(t, []reply{
		ok(fixture(t, "get_api_client_v1_proxies_flow_200")),
		ok(fixture(t, "get_api_client_v1_proxies_200")),
	})
	list, err := c.Client().Proxies(ctx, false)
	must(t, err)
	eq(t, [3]any{list[0].ID, list[0].RotateIPFreqOptions, list[0].Private}, [3]any{int64(3122), []int(nil), true})
	list, err = c.Client().Proxies(ctx, true)
	must(t, err)
	eq(t, list, []onlineproxy.Proxy{})
	eq(t, [2][][2]string{f.calls[0].query, f.calls[1].query}, [2][][2]string{{}, q("expired", "1")})
}

func TestClientProxyAndNotFound(t *testing.T) {
	proxy := fixture(t, "get_api_client_v1_proxies_order_flow_200")
	c, f := fakeClient(t, []reply{ok(proxy), {status: 404, body: fixture(t, "get_api_client_v1_proxies_order_404")}})
	got, err := c.Client().Proxy(ctx, 3122)
	must(t, err)
	eq(t, got, decodeAs[onlineproxy.Proxy](t, proxy))
	eq(t, f.calls[0].path, "client/v1/proxies/3122")
	_, err = c.Client().Proxy(ctx, 1)
	eq(t, as[*onlineproxy.NotFoundError](t, err).Message, "Order not found.")
}

func TestClientUpdateProxy(t *testing.T) {
	c, f := fakeClient(t, []reply{
		ok(fixture(t, "put_api_client_v1_proxies_order_flow_200")),
		{status: 422, body: fixture(t, "put_api_client_v1_proxies_order_flow_422")},
	})
	got, err := c.Client().UpdateProxy(ctx, 3122, onlineproxy.UpdateProxyParams{RotateIPFreq: onlineproxy.Ptr(0), RotateCityFreq: onlineproxy.Ptr(2)})
	must(t, err)
	eq(t, got.ID, int64(3122))
	eq(t, f.calls[0].method, "PUT")
	jsonEq(t, f.calls[0].body, `{"rotate_ip_freq":0,"rotate_city_freq":2}`)
	_, err = c.Client().UpdateProxy(ctx, 3122, onlineproxy.UpdateProxyParams{RotateIPFreq: onlineproxy.Ptr(61)})
	eq(t, as[*onlineproxy.ValidationError](t, err).Errors, map[string][]string{"rotate_ip_freq": {"The rotate ip freq must not be greater than 60."}})
	jsonEq(t, f.calls[1].body, `{"rotate_ip_freq":61}`)
}

func TestClientRotateCity(t *testing.T) {
	c, f := fakeClient(t, []reply{{status: 202, body: `{"message":"Proxy server within the city will be changed soon."}`}})
	must(t, c.Client().RotateCity(ctx, 3122))
	call := f.last()
	eq(t, [3]string{call.method, call.path, call.body}, [3]string{"POST", "client/v1/proxies/3122/rotate-city", ""})
}

func TestClientFingerprintProfiles(t *testing.T) {
	c, f := fakeClient(t, []reply{
		ok(`{"profiles":["Windows 7","Linux"],"current":null}`),
		{status: 400, body: fixture(t, "get_api_client_v1_proxies_order_fingerprint-profiles_flow_400")},
	})
	got, err := c.Client().FingerprintProfiles(ctx, 5)
	must(t, err)
	eq(t, got, onlineproxy.FingerprintProfiles{Profiles: []string{"Windows 7", "Linux"}})
	eq(t, f.calls[0].path, "client/v1/proxies/5/fingerprint-profiles")
	_, err = c.Client().FingerprintProfiles(ctx, 5)
	eq(t, apiErr(t, err, 400).Message, "Provider doesn't support fingerprint.")
}

func TestClientSetFingerprintValueOrNull(t *testing.T) {
	c, f := fakeClient(t, []reply{{status: 204}, {status: 204}})
	must(t, c.Client().SetFingerprint(ctx, 5, onlineproxy.Ptr("Linux")))
	must(t, c.Client().SetFingerprint(ctx, 5, nil))
	for i, want := range []string{`{"fingerprint":"Linux"}`, `{"fingerprint":null}`} {
		eq(t, [2]string{f.calls[i].method, f.calls[i].path}, [2]string{"PUT", "client/v1/proxies/5/fingerprint"})
		jsonEq(t, f.calls[i].body, want)
	}
}

func TestClientRotateByTokenOrURLWithoutBearer(t *testing.T) {
	token := strings.Repeat("x", 64)
	url := *decodeAs[onlineproxy.Proxy](t, fixture(t, "get_api_client_v1_proxies_order_flow_200")).RotateIPURL
	c, f := fakeClient(t, []reply{
		{status: 202, body: fixture(t, "get_api_client_v1_rotate_flow_202")},
		{status: 202, body: fixture(t, "get_api_client_v1_rotate_flow_202")},
		{status: 422, body: fixture(t, "get_api_client_v1_rotate_anon_422")},
	})
	must(t, c.Client().Rotate(ctx, token))
	must(t, c.Client().Rotate(ctx, url))
	for _, call := range f.calls {
		eq(t, [2]string{call.method, call.path}, [2]string{"GET", "client/v1/rotate"})
		eq(t, call.query, q("token", token))
		eq(t, call.header.Get("Authorization"), "")
	}
	err := c.Client().Rotate(ctx, "")
	eq(t, as[*onlineproxy.ValidationError](t, err).Status, 422)
	eq(t, f.calls[2].query, [][2]string{})
}
