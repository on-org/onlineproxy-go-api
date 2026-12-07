package mock_test

// The mock through the real client: every operation, every control helper, errors and cooldowns.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
	"github.com/on-org/onlineproxy-go-api/mock"
)

var ctx = context.Background()

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func get[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		must(t, err)
		return v
	}
}

func eq(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("\n got: %#v\nwant: %#v", got, want)
	}
}

// as asserts err is (or wraps) an E and returns it.
func as[E error](t *testing.T, err error) E {
	t.Helper()
	var e E
	if !errors.As(err, &e) {
		t.Fatalf("want %T, got %T %v", e, err, err)
	}
	return e
}

// status asserts err is an *APIError with status and returns its message.
func status(t *testing.T, err error, want int) string {
	t.Helper()
	e := as[*onlineproxy.APIError](t, err)
	if e.Status != want {
		t.Fatalf("want status %d, got %d (%v)", want, e.Status, err)
	}
	return e.Message
}

func ptr[T any](v T) *T { return &v }

func de() onlineproxy.OrderFilter {
	return onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}}
}

func us() onlineproxy.OrderFilter {
	return onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"US"}}}
}

// withProxy is a mock with one DE private proxy bought for a day.
func withProxy(t *testing.T, opts ...mock.Option) (*mock.Mock, *onlineproxy.Client, onlineproxy.Proxy) {
	t.Helper()
	m := mock.New(opts...)
	client := m.Client()
	proxy := get[onlineproxy.Proxy](t)(client.Client().Order(ctx, onlineproxy.OrderProxyParams{Filters: de(), Period: 1, Price: "2.50"}))
	return m, client, proxy
}

func buyShared(t *testing.T, client *onlineproxy.Client) onlineproxy.Proxy {
	t.Helper()
	return get[onlineproxy.Proxy](t)(client.Client().Order(ctx, onlineproxy.OrderProxyParams{Filters: us(), Period: 1, Price: "0.90"}))
}

// raw sends a request straight to the mock transport.
func raw(t *testing.T, m http.RoundTripper, method, url, body string) (int, http.Header, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	must(t, err)
	req.Header.Set("Authorization", "Bearer "+mock.DefaultAPIKey)
	res, err := m.RoundTrip(req)
	must(t, err)
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, string(b)
}

// ----- auth and transport -----

func TestMissingOrWrongTokenIs401(t *testing.T) {
	m := mock.New()
	for _, key := range []string{"nope", ""} {
		c := onlineproxy.New(key, onlineproxy.WithHTTPClient(&http.Client{Transport: m}))
		_, err := c.Client().Balance(ctx)
		eq(t, as[*onlineproxy.AuthError](t, err).Message, "Unauthenticated.")
		status(t, err, 401)
	}
}

func TestRotateCatalogCountriesNeedNoToken(t *testing.T) {
	m := mock.New()
	anon := onlineproxy.New("", onlineproxy.WithHTTPClient(&http.Client{Transport: m}))
	eq(t, len(get[[]onlineproxy.CatalogItem](t)(anon.Sale().Catalog(ctx))), 2)
	eq(t, get[[]string](t)(anon.Sale().Countries(ctx)), []string{"DE", "US"})
	status(t, anon.Client().Rotate(ctx, strings.Repeat("t", 64)), 400)
	_, err := anon.Sale().Pools(ctx, onlineproxy.ProxyFilter{}, onlineproxy.PoolsParams{})
	_ = as[*onlineproxy.AuthError](t, err)
}

func TestHandBuiltClientAnyBaseURLRequestLog(t *testing.T) {
	m := mock.New(mock.WithAPIKey("k"), mock.WithBalance("5.00"))
	c := onlineproxy.New("k", onlineproxy.WithLang("de"), onlineproxy.WithHTTPClient(&http.Client{Transport: m}))
	eq(t, get[onlineproxy.Balance](t)(c.Client().Balance(ctx)), onlineproxy.Balance{Balance: "5.00"})
	_ = get[[]onlineproxy.Tariff](t)(c.Client().Tariffs(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}))
	reqs := m.Requests()
	eq(t, len(reqs), 2)
	eq(t, [3]any{reqs[0].Method, reqs[0].Path, map[string][]string(reqs[0].Query)}, [3]any{"GET", "client/v1/balance", map[string][]string{"lang": {"de"}}})
	eq(t, [2]string{reqs[0].Header.Get("Authorization"), reqs[0].Header.Get("Accept")}, [2]string{"Bearer k", "application/json"})
	eq(t, reqs[0].Body, nil)
	eq(t, [2]any{reqs[1].Path, map[string][]string(reqs[1].Query)}, [2]any{"client/v1/tariffs", map[string][]string{"geo_country[]": {"DE"}, "lang": {"de"}}})
}

func TestUnknownRouteIsNonJSON404(t *testing.T) {
	m := mock.New()
	code, _, _ := raw(t, m, "GET", "https://x.test/api/nope", "")
	eq(t, code, 404)
	_, err := m.Client().Orders().Recovery(ctx, 1)
	_ = as[*onlineproxy.NotFoundError](t, err)
	code, _, _ = raw(t, m, "DELETE", "https://x.test/api/client/v1/balance", "")
	eq(t, code, 405)
}

func TestServerOverHTTP(t *testing.T) {
	srv := mock.Start(mock.WithBalance("7.00"))
	defer srv.Close()
	eq(t, get[onlineproxy.Balance](t)(srv.Client().Client().Balance(ctx)).Balance, "7.00")
	c := onlineproxy.New(mock.DefaultAPIKey, onlineproxy.WithBaseURL(srv.BaseURL()))
	proxy := get[onlineproxy.Proxy](t)(c.Client().Order(ctx, onlineproxy.OrderProxyParams{Filters: de(), Period: 1, Price: "2.50"}))
	vpn := get[onlineproxy.VpnConfig](t)(c.Orders().VpnConfig(ctx, proxy.ID))
	eq(t, [2]string{vpn.ContentType, vpn.Filename}, [2]string{"text/plain", "config.ovpn"})
	must(t, c.Client().SetFingerprint(ctx, proxy.ID, ptr("Linux")))
	eq(t, srv.Balance(), "4.50")
}

// ----- client API -----

func TestFiltersObjectFormNormalized(t *testing.T) {
	m := mock.New()
	client := m.Client()
	eq(t, get[onlineproxy.AvailableFilters](t)(client.Client().Filters(ctx, onlineproxy.ProxyFilter{})), onlineproxy.AvailableFilters{
		GeoCountry:  []*string{ptr("DE"), ptr("US")},
		GeoRegion:   []*string{ptr("Land Berlin"), ptr("New York")},
		GeoCity:     []onlineproxy.FilterCity{{GeoCity: "Berlin", GeoCountry: "DE"}, {GeoCity: "New York", GeoCountry: "US"}},
		GeoOperator: []onlineproxy.FilterOperator{{GeoOperator: "Vodafone", GeoCountry: "DE"}, {GeoOperator: "Verizon", GeoCountry: "US"}},
		Type:        []onlineproxy.ProxyType{"private", "shared"},
		Protocol:    []onlineproxy.Protocol{"http", "socks5"},
	})
	m.AddOffer(mock.Offer{Country: "GB", Type: onlineproxy.Shared, Operator: "EE", City: "London", Protocol: []onlineproxy.Protocol{"http"}, Prices: map[int]string{1: "1.00"}, Stock: 1})
	_, _, body := raw(t, m, "GET", "https://x.test/api/client/v1/filters", "")
	var wire struct {
		GeoCountry json.RawMessage `json:"geo_country"`
	}
	must(t, json.Unmarshal([]byte(body), &wire))
	eq(t, string(wire.GeoCountry), `{"0":"DE","2":"US","4":"GB"}`)
	countries := func(f onlineproxy.ProxyFilter) []string {
		var out []string
		for _, c := range get[onlineproxy.AvailableFilters](t)(client.Client().Filters(ctx, f)).GeoCountry {
			out = append(out, *c)
		}
		return out
	}
	eq(t, countries(onlineproxy.ProxyFilter{}), []string{"DE", "US", "GB"})
	eq(t, countries(onlineproxy.ProxyFilter{Type: []onlineproxy.ProxyType{"shared"}, Protocol: []onlineproxy.Protocol{"socks5"}}), []string{"US"})
	must(t, m.SetStock("US", onlineproxy.Shared, 0))
	eq(t, countries(onlineproxy.ProxyFilter{Type: []onlineproxy.ProxyType{"shared"}}), []string{"GB"})
}

func TestTariffsMinimumPricePerPeriod(t *testing.T) {
	client := mock.New().Client()
	tariffs := func(f onlineproxy.ProxyFilter) []onlineproxy.Tariff {
		return get[[]onlineproxy.Tariff](t)(client.Client().Tariffs(ctx, f))
	}
	eq(t, tariffs(onlineproxy.ProxyFilter{}), []onlineproxy.Tariff{{Period: 1, Price: "0.90"}, {Period: 7, Price: "5.00"}, {Period: 30, Price: "18.00"}})
	eq(t, tariffs(onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}), []onlineproxy.Tariff{{Period: 1, Price: "2.50"}, {Period: 7, Price: "12.00"}, {Period: 30, Price: "40.00"}})
	eq(t, tariffs(onlineproxy.ProxyFilter{GeoCountry: []string{"FR"}}), []onlineproxy.Tariff{})
}

func TestOrderDeterministicProxyStockAndBalance(t *testing.T) {
	m, client, proxy := withProxy(t)
	eq(t, proxy, onlineproxy.Proxy{
		ID: 1, Login: ptr("user1"), Password: ptr("pass1"), Protocol: "http", Host: "proxy1.mock.invalid", Port: 10001,
		GeoCountry: "DE", GeoCity: ptr("Berlin"), GeoOperator: ptr("Vodafone"), Private: true,
		RotateIPURL:  ptr("https://onlineproxy.io/api/client/v1/rotate?token=t" + strings.Repeat("0", 62) + "1"),
		CityRotation: true, StartAt: "2026-01-01T00:00:00.000000Z", StopAt: "2026-01-02T00:00:00.000000Z",
	})
	eq(t, m.Balance(), "97.50")
	eq(t, get[onlineproxy.Balance](t)(client.Client().Balance(ctx)).Balance, "97.50")
	eq(t, len(m.Orders()), 1)
	socks := get[onlineproxy.Proxy](t)(client.Client().Order(ctx, onlineproxy.OrderProxyParams{
		Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"US"}, Protocol: []onlineproxy.Protocol{"socks5"}}},
		Period:  7, Price: "5.00",
	}))
	eq(t, [3]any{socks.Protocol, socks.Private, socks.CityRotation}, [3]any{onlineproxy.SOCKS5, false, false})
}

func TestOrderErrors(t *testing.T) {
	m := mock.New(mock.WithBalance("1.00"))
	client := m.Client()
	_, err := client.Client().Order(ctx, onlineproxy.OrderProxyParams{Period: 2, Price: "1"})
	eq(t, as[*onlineproxy.ValidationError](t, err).Errors, map[string][]string{"period": {"The selected period is invalid."}})
	_, err = client.Client().Order(ctx, onlineproxy.OrderProxyParams{})
	ve := as[*onlineproxy.ValidationError](t, err)
	eq(t, ve.Message, "The period field is required. (and 1 more error)")
	eq(t, len(ve.Errors), 2)
	_, err = client.Client().Order(ctx, onlineproxy.OrderProxyParams{Filters: de(), Period: 1, Price: "2.40"})
	eq(t, status(t, err, 400), "No proxies available to order")
	_, err = client.Client().Order(ctx, onlineproxy.OrderProxyParams{Filters: de(), Period: 1, Price: "2.50"})
	eq(t, status(t, err, 400), "Low Balance")
	m.SetBalance("100.00")
	must(t, m.SetStock("DE", onlineproxy.Private, 0))
	_, err = client.Client().Order(ctx, onlineproxy.OrderProxyParams{Filters: de(), Period: 1, Price: "2.50"})
	status(t, err, 400)
}

func ids(list []onlineproxy.Proxy) []int64 {
	out := []int64{}
	for _, p := range list {
		out = append(out, p.ID)
	}
	return out
}

func TestProxiesActiveVsFinished(t *testing.T) {
	m, client, proxy := withProxy(t)
	list := func(expired bool) []int64 {
		return ids(get[[]onlineproxy.Proxy](t)(client.Client().Proxies(ctx, expired)))
	}
	eq(t, list(false), []int64{proxy.ID})
	eq(t, list(true), []int64{})
	m.AdvanceClock(24 * time.Hour)
	eq(t, list(false), []int64{})
	eq(t, list(true), []int64{proxy.ID})
	eq(t, get[onlineproxy.Proxy](t)(client.Client().Proxy(ctx, proxy.ID)).ID, proxy.ID)
	_, err := client.Client().Proxy(ctx, 99)
	eq(t, as[*onlineproxy.NotFoundError](t, err).Message, "Order not found.")

	second := get[onlineproxy.Proxy](t)(client.Client().Order(ctx, onlineproxy.OrderProxyParams{Filters: de(), Period: 1, Price: "2.50"}))
	must(t, m.Expire(second.ID))
	eq(t, list(false), []int64{})
	if m.Expire(99) == nil {
		t.Fatal("Expire(99) must fail")
	}
}

func TestUpdateProxy(t *testing.T) {
	m, client, proxy := withProxy(t)
	got := get[onlineproxy.Proxy](t)(client.Client().UpdateProxy(ctx, proxy.ID, onlineproxy.UpdateProxyParams{RotateIPFreq: ptr(5), RotateCityFreq: ptr(2)}))
	eq(t, [2]int{got.RotateIPFreq, got.RotateCityFreq}, [2]int{5, 2})
	_, err := client.Client().UpdateProxy(ctx, proxy.ID, onlineproxy.UpdateProxyParams{RotateIPFreq: ptr(61)})
	eq(t, as[*onlineproxy.ValidationError](t, err).Errors, map[string][]string{"rotate_ip_freq": {"The rotate ip freq must not be greater than 60."}})
	shared := buyShared(t, client)
	_, err = client.Client().UpdateProxy(ctx, shared.ID, onlineproxy.UpdateProxyParams{RotateCityFreq: ptr(8)})
	_ = as[*onlineproxy.ValidationError](t, err)
	must(t, m.Expire(proxy.ID))
	_, err = client.Client().UpdateProxy(ctx, proxy.ID, onlineproxy.UpdateProxyParams{RotateIPFreq: ptr(0)})
	eq(t, status(t, err, 400), "Proxy expired.")
}

func TestRotateCityCooldown(t *testing.T) {
	m, client, proxy := withProxy(t)
	must(t, client.Client().RotateCity(ctx, proxy.ID))
	m.AdvanceClock(30 * time.Second)
	rl := as[*onlineproxy.RateLimitError](t, client.Client().RotateCity(ctx, proxy.ID))
	eq(t, [2]any{*rl.RetryAfter, rl.Message}, [2]any{150, "Too many attempts. Try again in 150 seconds."})
	m.AdvanceClock(150 * time.Second)
	must(t, client.Client().RotateCity(ctx, proxy.ID))
	shared := buyShared(t, client)
	status(t, client.Client().RotateCity(ctx, shared.ID), 400)
}

func TestFingerprint(t *testing.T) {
	_, client, proxy := withProxy(t)
	fp := get[onlineproxy.FingerprintProfiles](t)(client.Client().FingerprintProfiles(ctx, proxy.ID))
	eq(t, fp.Current, (*string)(nil))
	eq(t, fp.Profiles[2], "Linux")
	must(t, client.Client().SetFingerprint(ctx, proxy.ID, ptr("Linux")))
	eq(t, get[onlineproxy.FingerprintProfiles](t)(client.Client().FingerprintProfiles(ctx, proxy.ID)).Current, ptr("Linux"))
	err := client.Client().SetFingerprint(ctx, proxy.ID, ptr("BeOS"))
	eq(t, as[*onlineproxy.ValidationError](t, err).Errors, map[string][]string{"fingerprint": {"Invalid fingerprint value."}})
	must(t, client.Client().SetFingerprint(ctx, proxy.ID, nil))
	eq(t, get[onlineproxy.FingerprintProfiles](t)(client.Client().FingerprintProfiles(ctx, proxy.ID)).Current, (*string)(nil))
	shared := buyShared(t, client)
	_, err = client.Client().FingerprintProfiles(ctx, shared.ID)
	eq(t, status(t, err, 400), "Provider doesn't support fingerprint.")
	status(t, client.Client().SetFingerprint(ctx, shared.ID, nil), 400)
	status(t, client.Client().SetFingerprint(ctx, shared.ID, ptr("Linux")), 422)
}

func TestRotateByTokenCooldown(t *testing.T) {
	m, client, proxy := withProxy(t)
	url := *proxy.RotateIPURL
	must(t, client.Client().Rotate(ctx, url))
	reqs := m.Requests()
	eq(t, reqs[len(reqs)-1].Header.Get("Authorization"), "")
	m.AdvanceClock(119 * time.Second)
	rl := as[*onlineproxy.RateLimitError](t, client.Client().Rotate(ctx, url))
	eq(t, [2]any{*rl.RetryAfter, rl.Message}, [2]any{1, "Too many attempts. Try again in 1 seconds."})
	m.AdvanceClock(time.Second)
	must(t, client.Client().Rotate(ctx, url))
	eq(t, status(t, client.Client().Rotate(ctx, strings.Repeat("u", 64)), 400), "Proxy expired or doesn't exist.")
	err := client.Client().Rotate(ctx, "")
	eq(t, as[*onlineproxy.ValidationError](t, err).Errors, map[string][]string{"token": {"The token field is required."}})
	must(t, m.Expire(proxy.ID))
	m.AdvanceClock(200 * time.Second)
	status(t, client.Client().Rotate(ctx, url), 400)
}

// ----- sale -----

func TestCatalog(t *testing.T) {
	catalog := get[[]onlineproxy.CatalogItem](t)(mock.New().Client().Sale().Catalog(ctx))
	types := func(shared, private *string) []onlineproxy.CatalogTypePrice {
		return []onlineproxy.CatalogTypePrice{{Type: "shared", Price: shared}, {Type: "private", Price: private}}
	}
	eq(t, catalog[0], onlineproxy.CatalogItem{
		Country: "DE", Types: types(nil, ptr("2.50")),
		Periods: []onlineproxy.CatalogPeriod{
			{Period: 1, Types: types(nil, ptr("2.50"))},
			{Period: 7, Types: types(nil, ptr("12.00"))},
			{Period: 30, Types: types(nil, ptr("40.00"))},
		},
	})
	eq(t, catalog[1].Types, types(ptr("0.90"), nil))
}

func TestPools(t *testing.T) {
	client := mock.New().Client()
	pools := func(f onlineproxy.ProxyFilter, p onlineproxy.PoolsParams) []onlineproxy.Pool {
		return get[[]onlineproxy.Pool](t)(client.Sale().Pools(ctx, f, p))
	}
	eq(t, pools(onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}, onlineproxy.PoolsParams{Period: 7}), []onlineproxy.Pool{
		{Filters: onlineproxy.PoolFilters{GeoCountry: "DE", Type: "private"}, Count: 5, Price: "12.00", Period: 7},
	})
	eq(t, len(pools(onlineproxy.ProxyFilter{}, onlineproxy.PoolsParams{})), 6)
	eq(t, len(pools(onlineproxy.ProxyFilter{}, onlineproxy.PoolsParams{CityRotation: true})), 3)
}

func TestOffer(t *testing.T) {
	client := mock.New().Client()
	params := func(count int) onlineproxy.OfferParams {
		return onlineproxy.OfferParams{Filters: onlineproxy.OfferFilter{Type: onlineproxy.Private}, Period: 1, Price: "2.50", Count: count}
	}
	eq(t, get[onlineproxy.Offer](t)(client.Sale().Offer(ctx, params(5))), onlineproxy.Offer{
		GeoCity: []string{"Berlin"}, GeoOperator: []string{"Vodafone"}, Rotate: &onlineproxy.OfferRotate{Configurable: true},
		Network: []string{"4g"}, FingerprintSupported: true,
	})
	_, err := client.Sale().Offer(ctx, params(6))
	status(t, err, 400)
	_, err = client.Sale().Offer(ctx, params(11))
	if _, has := as[*onlineproxy.ValidationError](t, err).Errors["count"]; !has {
		t.Fatal(err)
	}
}

func TestOrderMany(t *testing.T) {
	m := mock.New(mock.WithBalance("3.00"))
	client := m.Client()
	order := get[onlineproxy.Order](t)(client.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{Filters: de(), Period: 1, Price: "2.50"}))
	eq(t, [6]any{order.ID, order.Price, order.Fee, order.Income, order.IPVersion, *order.GeoRegion}, [6]any{int64(1), "2.50", "0.75", "1.75", "IPv4", "Land Berlin"})
	eq(t, order.BatchOrderID, (*int64)(nil))
	eq(t, m.Balance(), "0.50")
	_, err := client.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{Period: 1, Price: "2.49"})
	eq(t, status(t, err, 400), "No proxies available to order")
	_, err = client.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{Period: 1, Price: "2.50"})
	eq(t, status(t, err, 400), "Insufficient funds.")
	_, err = client.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{Period: 1, Price: "2.50", ProxyID: 1, ReferrerShopID: "x"})
	eq(t, as[*onlineproxy.ValidationError](t, err).Errors, map[string][]string{"proxy_id": {"The proxy_id is invalid."}})
}

func TestBatchOrderAllOrNothing(t *testing.T) {
	m := mock.New()
	client := m.Client()
	batch := get[onlineproxy.BatchOrder](t)(client.Sale().BatchOrder(ctx, onlineproxy.BatchOrderParams{Filters: us(), Period: 1, Price: "0.90", Count: 3}))
	eq(t, [4]any{batch.ID, batch.Count, batch.Status, batch.Price}, [4]any{int64(1), 3, "new", "0.90"})
	eq(t, [3]any{batch.Filters.GeoCountry, batch.Filters.Type, batch.Filters.CityRotation}, [3]any{[]string{"US"}, []onlineproxy.ProxyType{}, false})
	var batchIDs []int64
	for _, o := range m.Orders() {
		batchIDs = append(batchIDs, *o.BatchOrderID)
	}
	eq(t, batchIDs, []int64{1, 1, 1})
	eq(t, m.Balance(), "97.30")
	_, err := client.Sale().BatchOrder(ctx, onlineproxy.BatchOrderParams{Period: 1, Price: "0.90", Count: 3})
	status(t, err, 400)
	eq(t, len(m.Orders()), 3)
	for _, o := range get[onlineproxy.Page[onlineproxy.BuyerOrder]](t)(client.Orders().List(ctx, onlineproxy.OrdersListParams{})).Data {
		eq(t, *o.BatchOrderID, int64(1))
	}
}

func TestSubscribe(t *testing.T) {
	m := mock.New()
	client := m.Client()
	_, err := client.Sale().Subscribe(ctx, onlineproxy.SubscribeParams{Filters: de(), Email: "me@example.com"})
	eq(t, status(t, err, 400), "Proxy in stock")
	must(t, m.SetStock("DE", onlineproxy.Private, 0))
	sub := get[onlineproxy.Subscription](t)(client.Sale().Subscribe(ctx, onlineproxy.SubscribeParams{Filters: de(), Period: 7, Email: "me@example.com"}))
	eq(t, [4]any{sub.Email, *sub.Period, sub.SatisfiedAt, sub.Filters.GeoCountry}, [4]any{"me@example.com", 7, (*string)(nil), []string{"DE"}})
	eq(t, get[onlineproxy.Subscription](t)(client.Sale().Subscribe(ctx, onlineproxy.SubscribeParams{Filters: de(), Period: 7, Email: "me@example.com"})), sub)
	for i := 1; i < 25; i++ {
		_ = get[onlineproxy.Subscription](t)(client.Sale().Subscribe(ctx, onlineproxy.SubscribeParams{Filters: de(), Email: "u" + string(rune('a'+i)) + "@example.com"}))
	}
	_, err = client.Sale().Subscribe(ctx, onlineproxy.SubscribeParams{Filters: de(), Email: "last@example.com"})
	eq(t, as[*onlineproxy.RateLimitError](t, err).RetryAfter, (*int)(nil))
	_, err = client.Sale().Subscribe(ctx, onlineproxy.SubscribeParams{Email: "not-an-email"})
	_ = as[*onlineproxy.ValidationError](t, err)
}

func TestDeferredOrders(t *testing.T) {
	m := mock.New(mock.WithBalance("0.00"))
	client := m.Client()
	d := get[onlineproxy.DeferredOrder](t)(client.Sale().CreateDeferredOrder(ctx, onlineproxy.SaleOrderParams{Filters: de(), Period: 1, Price: "2.50"}))
	eq(t, [4]any{d.Status, d.Price, d.OrderID, d.Filters.GeoCountry}, [4]any{"new", "2.50", (*int64)(nil), []string{"DE"}})
	eq(t, m.Balance(), "0.00")
	list := func(p onlineproxy.DeferredOrdersParams) []onlineproxy.DeferredOrder {
		return get[[]onlineproxy.DeferredOrder](t)(client.Sale().DeferredOrders(ctx, p))
	}
	eq(t, list(onlineproxy.DeferredOrdersParams{}), []onlineproxy.DeferredOrder{d})
	eq(t, list(onlineproxy.DeferredOrdersParams{Status: "success"}), []onlineproxy.DeferredOrder{})
	m.AdvanceClock(31 * time.Minute)
	eq(t, list(onlineproxy.DeferredOrdersParams{Recent: true}), []onlineproxy.DeferredOrder{})
	_, err := client.Sale().CreateDeferredOrder(ctx, onlineproxy.SaleOrderParams{Period: 1, Price: "9.99"})
	status(t, err, 400)
}

// ----- orders -----

func TestOrdersListPagination(t *testing.T) {
	m := mock.New(mock.WithBalance("1000.00"), mock.WithOffers(mock.Offer{
		Country: "DE", Type: onlineproxy.Private, Operator: "O2", City: "Munich", Protocol: []onlineproxy.Protocol{"http"}, Prices: map[int]string{1: "1.00"}, Stock: 20,
	}))
	client := m.Client()
	for i := 0; i < 16; i++ {
		_ = get[onlineproxy.Proxy](t)(client.Client().Order(ctx, onlineproxy.OrderProxyParams{Period: 1, Price: "1.00"}))
		m.AdvanceClock(time.Minute)
	}
	list := func(p onlineproxy.OrdersListParams) onlineproxy.Page[onlineproxy.BuyerOrder] {
		return get[onlineproxy.Page[onlineproxy.BuyerOrder]](t)(client.Orders().List(ctx, p))
	}
	orderIDs := func(page onlineproxy.Page[onlineproxy.BuyerOrder]) []int64 {
		out := []int64{}
		for _, o := range page.Data {
			out = append(out, o.ID)
		}
		return out
	}
	first := list(onlineproxy.OrdersListParams{})
	eq(t, [2]any{len(first.Data), first.Data[0].ID}, [2]any{15, int64(16)})
	meta := first.Meta
	eq(t, [6]int{meta.CurrentPage, meta.LastPage, *meta.From, *meta.To, meta.Total, meta.PerPage}, [6]int{1, 2, 1, 15, 16, 15})
	eq(t, *first.Links.Next, "https://onlineproxy.io/api/v1/orders/buyer?page=2")
	eq(t, orderIDs(list(onlineproxy.OrdersListParams{Page: 2})), []int64{1})
	empty := list(onlineproxy.OrdersListParams{Page: 3})
	eq(t, [2]*int{empty.Meta.From, empty.Meta.To}, [2]*int{nil, nil})
	eq(t, orderIDs(list(onlineproxy.OrdersListParams{From: "2026-01-01T00:01:00Z", To: "2026-01-01T00:02:00Z"})), []int64{3, 2})
	eq(t, orderIDs(list(onlineproxy.OrdersListParams{From: "2026-01-01 03:15:00"})), []int64{16})
	_, err := client.Orders().List(ctx, onlineproxy.OrdersListParams{From: "yesterday"})
	_ = as[*onlineproxy.ValidationError](t, err)
}

func TestOrdersUpdate(t *testing.T) {
	m, client, proxy := withProxy(t)
	order := get[onlineproxy.Order](t)(client.Orders().Update(ctx, proxy.ID, onlineproxy.UpdateOrderParams{RotateIPFreq: ptr(10), ProlongPeriod: ptr(7)}))
	eq(t, [2]any{order.RotateIPFreq, *order.ProlongPeriod}, [2]any{10, 7})
	eq(t, get[onlineproxy.Order](t)(client.Orders().Update(ctx, proxy.ID, onlineproxy.UpdateOrderParams{ProlongOff: true})).ProlongPeriod, (*int)(nil))
	_, err := client.Orders().Update(ctx, proxy.ID, onlineproxy.UpdateOrderParams{ProlongPeriod: ptr(14)})
	eq(t, as[*onlineproxy.ValidationError](t, err).Errors, map[string][]string{"prolong_period": {"The selected renewal period is not available."}})
	must(t, m.Expire(proxy.ID))
	_, err = client.Orders().Update(ctx, proxy.ID, onlineproxy.UpdateOrderParams{})
	eq(t, status(t, err, 400), "Proxy expired.")
}

func TestOrdersRotateCooldown(t *testing.T) {
	m, client, proxy := withProxy(t)
	eq(t, get[onlineproxy.OrderRotation](t)(client.Orders().Rotate(ctx, proxy.ID)), onlineproxy.OrderRotation{RotateIPAvailableIn: 60})
	m.AdvanceClock(59 * time.Second)
	_, err := client.Orders().Rotate(ctx, proxy.ID)
	eq(t, *as[*onlineproxy.RateLimitError](t, err).RetryAfter, 1)
	m.AdvanceClock(time.Second)
	eq(t, get[onlineproxy.OrderRotation](t)(client.Orders().Rotate(ctx, proxy.ID)).RotateIPAvailableIn, 60)
	listed := get[onlineproxy.Page[onlineproxy.BuyerOrder]](t)(client.Orders().List(ctx, onlineproxy.OrdersListParams{})).Data[0]
	eq(t, *listed.IPRotatedAt, "2026-01-01T00:01:00.000000Z")
}

func TestCredentialsExternalIPVpnConfig(t *testing.T) {
	m, client, proxy := withProxy(t)
	eq(t, get[onlineproxy.Credentials](t)(client.Orders().Credentials(ctx, proxy.ID)), onlineproxy.Credentials{
		Protocol: "http", Host: "proxy1.mock.invalid", Port: 10001, Login: "user1", Password: "pass1",
	})
	eq(t, get[onlineproxy.ExternalIP](t)(client.Orders().ExternalIP(ctx, proxy.ID)), onlineproxy.ExternalIP{IP: "192.0.2.1"})
	vpn := get[onlineproxy.VpnConfig](t)(client.Orders().VpnConfig(ctx, proxy.ID))
	eq(t, [2]string{vpn.ContentType, vpn.Filename}, [2]string{"text/plain", "config.ovpn"})
	if !strings.Contains(string(vpn.Bytes), "remote proxy1.mock.invalid") {
		t.Fatal(string(vpn.Bytes))
	}
	must(t, m.Expire(proxy.ID))
	_, err := client.Orders().Credentials(ctx, proxy.ID)
	eq(t, status(t, err, 400), "Order is not on sale")
	_, err = client.Orders().ExternalIP(ctx, proxy.ID)
	eq(t, status(t, err, 400), "Order is not on sale")
	_, err = client.Orders().VpnConfig(ctx, proxy.ID)
	eq(t, status(t, err, 400), "Order is not on sale")
	_, err = client.Orders().VpnConfig(ctx, 99)
	_ = as[*onlineproxy.NotFoundError](t, err)
}

func TestChangeProtocol(t *testing.T) {
	_, client, proxy := withProxy(t)
	change := get[onlineproxy.ProtocolChange](t)(client.Orders().ChangeProtocol(ctx, proxy.ID, onlineproxy.SOCKS5))
	eq(t, change.OrderID, proxy.ID)
	eq(t, change.Changes, onlineproxy.ProtocolChanges{
		Protocol: &onlineproxy.Change[onlineproxy.Protocol]{From: "http", To: "socks5"},
		Port:     &onlineproxy.Change[int]{From: 10001, To: 20001},
	})
	creds := get[onlineproxy.Credentials](t)(client.Orders().Credentials(ctx, proxy.ID))
	eq(t, [2]any{creds.Protocol, creds.Port}, [2]any{onlineproxy.SOCKS5, 20001})
	_, err := client.Orders().ChangeProtocol(ctx, proxy.ID, onlineproxy.SOCKS5)
	_ = as[*onlineproxy.ValidationError](t, err)
	_ = get[onlineproxy.ProtocolChange](t)(client.Orders().ChangeProtocol(ctx, proxy.ID, onlineproxy.HTTP))
	_, err = client.Orders().ChangeProtocol(ctx, proxy.ID, onlineproxy.SOCKS5)
	eq(t, status(t, err, 400), "Protocol change is not available.")
}

func TestRecoverAndRecovery(t *testing.T) {
	_, client, proxy := withProxy(t)
	rec := get[onlineproxy.ProxyRecovery](t)(client.Orders().Recover(ctx, proxy.ID, true))
	eq(t, [4]any{rec.OrderID, rec.ReplaceAllowed, *rec.Status, rec.AvailableIn}, [4]any{proxy.ID, true, "success", 0})
	eq(t, get[onlineproxy.ProxyRecovery](t)(client.Orders().Recovery(ctx, rec.ID)), rec)
	_, err := client.Orders().Recovery(ctx, 999)
	eq(t, as[*onlineproxy.NotFoundError](t, err).Message, "ProxyRecovery not found.")
	shared := buyShared(t, client)
	_, err = client.Orders().Recover(ctx, shared.ID, false)
	eq(t, status(t, err, 400), "Recovery is not supported.")
}

func TestFeedbackCreateThenUpdate(t *testing.T) {
	m, client, proxy := withProxy(t)
	created := get[onlineproxy.Feedback](t)(client.Orders().Feedback(ctx, proxy.ID, onlineproxy.FeedbackParams{Rating: ptr(true)}))
	eq(t, [3]any{created.OrderID, *created.Rating, created.Review}, [3]any{proxy.ID, true, (*string)(nil)})
	updated := get[onlineproxy.Feedback](t)(client.Orders().Feedback(ctx, proxy.ID, onlineproxy.FeedbackParams{Review: "Works fine"}))
	eq(t, [3]any{updated.ID, *updated.Rating, *updated.Review}, [3]any{created.ID, true, "Works fine"})
	code, _, _ := raw(t, m, "POST", "https://x.test/api/v1/orders/1/feedback", `{"rating":false}`)
	eq(t, code, 200)
	_, err := client.Orders().Feedback(ctx, proxy.ID, onlineproxy.FeedbackParams{Review: "no"})
	status(t, err, 422)
}

// ----- account -----

func TestAccount(t *testing.T) {
	_, client, _ := withProxy(t)
	balances := get[onlineproxy.Balances](t)(client.Account().Payment(ctx))
	eq(t, [3]any{balances.Payment.Balance, balances.Payment.Spent, balances.Bonus}, [3]any{json.Number("97.5"), json.Number("2.5"), (*onlineproxy.Bonus)(nil)})
	eq(t, get[onlineproxy.BalanceCheck](t)(client.Account().CheckBalance(ctx, "40.00", 3)), onlineproxy.BalanceCheck{
		Enough: false, Lack: "22.50", BonusUsage: "0.00", BonusLeft: "0.00", BonusCredit: "0.00", BalanceUsage: "97.50", BalanceLeft: "0.00",
	})
	check := get[onlineproxy.BalanceCheck](t)(client.Account().CheckBalance(ctx, "1.00", 2))
	eq(t, [3]any{check.Enough, check.BalanceUsage, check.BalanceLeft}, [3]any{true, "2.00", "95.50"})
	_, err := client.Account().CheckBalance(ctx, "1.00", 11)
	_ = as[*onlineproxy.ValidationError](t, err)
	eq(t, get[[]int](t)(client.Account().Periods(ctx)), []int{1, 7, 14, 30})
	eq(t, get[onlineproxy.Fee](t)(client.Account().Fee(ctx)), onlineproxy.Fee{Percent: 30, Min: "0.30"})
}

// ----- control API -----

func TestFailNext(t *testing.T) {
	m := mock.New()
	client := m.Client()
	balance := func() error { _, err := client.Client().Balance(ctx); return err }
	m.FailNext(401, nil)
	eq(t, as[*onlineproxy.AuthError](t, balance()).Message, "Unauthenticated.")
	m.FailNext(404, nil)
	_ = as[*onlineproxy.NotFoundError](t, balance())
	m.FailNext(422, map[string]any{"message": "Bad.", "errors": map[string][]string{"period": {"Bad."}}})
	eq(t, as[*onlineproxy.ValidationError](t, balance()).Errors, map[string][]string{"period": {"Bad."}})
	m.FailNext(429, nil)
	rl := as[*onlineproxy.RateLimitError](t, balance())
	eq(t, [2]any{*rl.RetryAfter, rl.Message}, [2]any{60, "Too Many Attempts."})
	m.FailNext(456, nil)
	_ = as[*onlineproxy.BannedError](t, balance())
	m.FailNext(400, map[string]any{"message": "Nope"})
	eq(t, status(t, balance(), 400), "Nope")

	m.FailNext(200, map[string]any{"error": "WARNING_LOW_BALANCE"}, mock.OnPath("v1/sale/order"))
	eq(t, get[onlineproxy.Balance](t)(client.Client().Balance(ctx)).Balance, "100.00")
	_, err := client.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{Period: 1, Price: "2.50"})
	eq(t, status(t, err, 200), "WARNING_LOW_BALANCE")
	eq(t, m.Orders(), []mock.Order{})
}

func TestFailNextTransportOnce(t *testing.T) {
	m := mock.New()
	client := m.Client()
	m.FailNextTransport()
	_, err := client.Client().Balance(ctx)
	eq(t, as[*onlineproxy.TransportError](t, err).Status, 502)
	m.FailNextTransport(mock.WithStatus(503), mock.OnPath("v1/config/fee"))
	_ = get[onlineproxy.Balance](t)(client.Client().Balance(ctx))
	_, err = client.Account().Fee(ctx)
	eq(t, as[*onlineproxy.TransportError](t, err).Status, 503)
	_ = get[onlineproxy.Fee](t)(client.Account().Fee(ctx))
}

func panics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic")
		}
	}()
	fn()
}

func TestBalanceOffersStockValidation(t *testing.T) {
	m := mock.New()
	m.SetBalance("0.50")
	eq(t, m.Balance(), "0.50")
	panics(t, func() { m.SetBalance("1.234") })
	panics(t, func() { m.AdvanceClock(-time.Second) })
	panics(t, func() { mock.New(mock.WithBalance("x")) })
	if m.SetStock("FR", onlineproxy.Private, 1) == nil {
		t.Fatal("SetStock of an unknown offer must fail")
	}
	m.AddOffer(mock.Offer{Country: "FR", Type: onlineproxy.Shared, Operator: "Orange", City: "Paris", Protocol: []onlineproxy.Protocol{"http"}, Prices: map[int]string{14: "0.40"}, Stock: 1})
	eq(t, get[[]onlineproxy.Tariff](t)(m.Client().Client().Tariffs(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"FR"}})), []onlineproxy.Tariff{{Period: 14, Price: "0.40"}})
}

func TestClockOptionAndReset(t *testing.T) {
	m := mock.New(mock.WithClock(time.Date(2030, 5, 1, 12, 0, 0, 0, time.UTC)))
	client := m.Client()
	buy := func() onlineproxy.Proxy {
		return get[onlineproxy.Proxy](t)(client.Client().Order(ctx, onlineproxy.OrderProxyParams{Filters: de(), Period: 7, Price: "12.00"}))
	}
	p := buy()
	eq(t, [2]string{p.StartAt, p.StopAt}, [2]string{"2030-05-01T12:00:00.000000Z", "2030-05-08T12:00:00.000000Z"})
	m.AdvanceClock(100 * time.Second)
	m.FailNext(500, nil)
	m.Reset()
	eq(t, m.Orders(), []mock.Order{})
	eq(t, m.Requests(), []mock.Request{})
	eq(t, m.Balance(), "100.00")
	eq(t, get[onlineproxy.Balance](t)(client.Client().Balance(ctx)).Balance, "100.00")
	again := buy()
	eq(t, [2]any{again.ID, again.StartAt}, [2]any{int64(1), "2030-05-01T12:00:00.000000Z"})
}

func TestOrdersReturnsCopies(t *testing.T) {
	m, _, proxy := withProxy(t)
	orders := m.Orders()
	orders[0].StopAt = time.Time{}
	orders[0].Protocols[0] = "x"
	if m.Orders()[0].StopAt.IsZero() || m.Orders()[0].Protocols[0] == "x" {
		t.Fatal("Orders must return copies")
	}
	eq(t, orders[0].ID, proxy.ID)
}

func TestConcurrentClients(t *testing.T) {
	m := mock.New(mock.WithBalance("1000.00"), mock.WithOffers(mock.Offer{
		Country: "DE", Type: onlineproxy.Private, Operator: "O2", City: "Munich", Protocol: []onlineproxy.Protocol{"http"}, Prices: map[int]string{1: "1.00"}, Stock: 100,
	}))
	client := m.Client()
	done := make(chan error)
	for i := 0; i < 20; i++ {
		go func() {
			_, err := client.Client().Order(ctx, onlineproxy.OrderProxyParams{Period: 1, Price: "1.00"})
			done <- err
		}()
	}
	for i := 0; i < 20; i++ {
		must(t, <-done)
	}
	eq(t, [2]any{len(m.Orders()), m.Balance()}, [2]any{20, "980.00"})
}
