package onlineproxy_test

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVersionHasAChangelogEntry(t *testing.T) {
	b, err := os.ReadFile("CHANGELOG.md")
	must(t, err)
	if !strings.Contains(string(b), "## ["+onlineproxy.Version+"]") {
		t.Fatalf("CHANGELOG.md has no ## [%s] section", onlineproxy.Version)
	}
}

func TestBearerAcceptUserAgentNoLangUnlessSet(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(fixture(t, "get_api_client_v1_balance_200"))})
	_, err := c.Client().Balance(ctx)
	must(t, err)
	call := f.last()
	eq(t, call.header.Get("Authorization"), "Bearer test-key")
	eq(t, call.header.Get("Accept"), "application/json")
	eq(t, call.header.Get("User-Agent"), "onlineproxy-go-api/"+onlineproxy.Version)
	eq(t, call.header.Get("Content-Type"), "")
	eq(t, call.query, [][2]string{})
}

func TestLangAndBaseWithoutSlash(t *testing.T) {
	f := &fake{t: t, replies: []reply{ok(`{"balance":"1.00"}`)}}
	var host string
	c := onlineproxy.New("k",
		onlineproxy.WithBaseURL("https://api.test/api"),
		onlineproxy.WithLang("ru"),
		onlineproxy.WithHTTPClient(&http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			host = r.URL.Host
			return f.RoundTrip(r)
		})}),
	)
	_, err := c.Client().Balance(ctx)
	must(t, err)
	eq(t, host+"/api/"+f.last().path, "api.test/api/client/v1/balance")
	eq(t, f.last().query, q("lang", "ru"))
}

func TestNoAuthorizationWithoutToken(t *testing.T) {
	f := &fake{t: t, replies: []reply{ok(`{"balance":"1.00"}`)}}
	c := onlineproxy.New("", onlineproxy.WithHTTPClient(&http.Client{Transport: f}))
	_, err := c.Client().Balance(ctx)
	must(t, err)
	eq(t, f.last().header.Get("Authorization"), "")
}

func TestDefaultBaseURL(t *testing.T) {
	var got string
	c := onlineproxy.New("k", onlineproxy.WithHTTPClient(&http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		got = r.URL.String()
		return (&fake{t: t, replies: []reply{ok(`{"balance":"1.00"}`)}}).RoundTrip(r)
	})}))
	_, err := c.Client().Balance(ctx)
	must(t, err)
	eq(t, got, "https://onlineproxy.io/api/client/v1/balance")
}

func TestQueryListsBracketsBooleansNestedFiltersEmptyOmitted(t *testing.T) {
	c, f := fakeClient(t, []reply{ok(`{"data":[]}`), ok(fixture(t, "get_api_v1_sale_offer_200"))})
	_, err := c.Sale().Pools(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"US", "DE"}, Type: []onlineproxy.ProxyType{}, Protocol: []onlineproxy.Protocol{onlineproxy.HTTP}}, onlineproxy.PoolsParams{CityRotation: true})
	must(t, err)
	_, err = c.Sale().Offer(ctx, onlineproxy.OfferParams{
		Filters: onlineproxy.OfferFilter{Type: onlineproxy.Shared, GeoCountry: []string{"US"}, CityRotation: true},
		Period:  7, Price: "1.50", Count: 3,
	})
	must(t, err)
	eq(t, f.calls[0].query, q("geo_country[]", "US", "geo_country[]", "DE", "protocol[]", "http", "city_rotation", "1"))
	eq(t, f.calls[1].query, q("filters[geo_country][]", "US", "filters[city_rotation]", "1", "filters[type]", "shared", "period", "7", "price", "1.50", "count", "3"))
	if !strings.Contains(f.calls[1].header.Get("Accept"), "json") || f.calls[1].method != "GET" {
		t.Fatal(f.calls[1])
	}
}

func TestInvalidPathIDIsNeverSent(t *testing.T) {
	c, f := fakeClient(t, nil)
	_, err := c.Client().Proxy(ctx, 0)
	eq(t, errors.Is(err, onlineproxy.ErrInvalidID), true)
	_, err = c.Orders().Rotate(ctx, -1)
	eq(t, errors.Is(err, onlineproxy.ErrInvalidID), true)
	eq(t, len(f.calls), 0)
}

func TestHTTP401IsAuthErrorWithServerMessage(t *testing.T) {
	c, _ := fakeClient(t, []reply{{status: 401, body: fixture(t, "get_api_client_v1_balance_anon_401")}})
	_, err := c.Client().Balance(ctx)
	e := as[*onlineproxy.AuthError](t, err)
	eq(t, e.Message, "Unauthenticated.")
	eq(t, e.Errors, map[string][]string{})
	jsonEq(t, string(e.Body), `{"message":"Unauthenticated."}`)
	eq(t, apiErr(t, err, 401).Message, "Unauthenticated.")
	eq(t, err.Error(), "onlineproxy: HTTP 401: Unauthenticated.")
}

func TestHTTP403IsAuthError(t *testing.T) {
	c, _ := fakeClient(t, []reply{{status: 403, body: `{"message":"This action is unauthorized."}`}})
	_, err := c.Client().Proxy(ctx, 1)
	_ = as[*onlineproxy.AuthError](t, err)
}

func TestHTTP404IsNotFoundError(t *testing.T) {
	c, _ := fakeClient(t, []reply{{status: 404, body: fixture(t, "get_api_v1_proxy-recoveries_proxy_recovery_404")}})
	_, err := c.Orders().Recovery(ctx, 9)
	e := as[*onlineproxy.NotFoundError](t, err)
	eq(t, [2]any{e.Status, e.Message}, [2]any{404, "ProxyRecovery not found."})
}

func TestHTTP422IsValidationErrorWithErrors(t *testing.T) {
	c, _ := fakeClient(t, []reply{{status: 422, body: fixture(t, "get_api_v1_sale_offer_422")}})
	_, err := c.Sale().Offer(ctx, onlineproxy.OfferParams{Filters: onlineproxy.OfferFilter{Type: onlineproxy.Shared}, Period: 1, Price: "1.00", Count: 1})
	e := as[*onlineproxy.ValidationError](t, err)
	eq(t, e.Status, 422)
	eq(t, e.Errors["filters.type"], []string{"The filters.type field is required."})
	eq(t, len(e.Errors), 4)
}

func TestHTTP429IsRateLimitErrorWithRetryAfter(t *testing.T) {
	c, _ := fakeClient(t, []reply{
		{status: 429, body: fixture(t, "post_api_client_v1_rotate_flow_429"), header: http.Header{"Retry-After": {"120"}}},
		{status: 429, body: `{"message":"The limit of 25 active subscriptions has been reached"}`},
	})
	err := c.Client().Rotate(ctx, strings.Repeat("t", 64))
	e := as[*onlineproxy.RateLimitError](t, err)
	eq(t, e.RetryAfter, ptr(120))
	eq(t, e.Message, "Too many attempts. Try again in 120 seconds.")
	_, err = c.Sale().Subscribe(ctx, onlineproxy.SubscribeParams{Email: "a@b.c"})
	e = as[*onlineproxy.RateLimitError](t, err)
	eq(t, [2]any{e.Status, e.RetryAfter}, [2]any{429, (*int)(nil)})
}

func TestHTTP456IsBannedError(t *testing.T) {
	c, _ := fakeClient(t, []reply{{status: 456, body: `{"message":"Banned"}`}})
	_, err := c.Client().Balance(ctx)
	_ = as[*onlineproxy.BannedError](t, err)
	eq(t, apiErr(t, err, 456).Message, "Banned")
}

func TestHTTP400And500AreAPIErrorReasonWithoutMessage(t *testing.T) {
	c, _ := fakeClient(t, []reply{
		{status: 400, body: fixture(t, "get_api_client_v1_rotate_anon_400")},
		{status: 500, body: `{}`},
	})
	err := c.Client().Rotate(ctx, strings.Repeat("t", 64))
	var nf *onlineproxy.NotFoundError
	var ve *onlineproxy.ValidationError
	eq(t, errors.As(err, &nf) || errors.As(err, &ve), false)
	eq(t, apiErr(t, err, 400).Message, "Proxy expired or doesn't exist.")
	_, err = c.Client().Balance(ctx)
	eq(t, apiErr(t, err, 500).Message, "Internal Server Error")
}

func TestBillingQuirkHTTP200ErrorIsAPIError(t *testing.T) {
	c, _ := fakeClient(t, []reply{ok(`{"error":"Payment not found!"}`), ok(`{"error":"WARNING_LOW_BALANCE"}`)})
	_, err := c.Sale().OrderMany(ctx, onlineproxy.SaleOrderParams{Period: 1, Price: "1.00"})
	e := apiErr(t, err, 200)
	eq(t, e.Message, "Payment not found!")
	eq(t, e.Errors, map[string][]string{})
	jsonEq(t, string(e.Body), `{"error":"Payment not found!"}`)
	_, err = c.Account().CheckBalance(ctx, "1.00", 1)
	eq(t, apiErr(t, err, 200).Message, "WARNING_LOW_BALANCE")
}

func TestNonJSONIsTransportErrorWithStatusAndExcerpt(t *testing.T) {
	html := "<html>" + strings.Repeat("x", 600) + "</html>"
	c, _ := fakeClient(t, []reply{{status: 502, body: html}, {status: 200, body: "<html>ok</html>"}})
	_, err := c.Client().Balance(ctx)
	te := as[*onlineproxy.TransportError](t, err)
	eq(t, [2]any{te.Status, te.Body}, [2]any{502, html[:500]})
	var ae *onlineproxy.APIError
	eq(t, errors.As(err, &ae), false)
	_, err = c.Client().Balance(ctx)
	eq(t, as[*onlineproxy.TransportError](t, err).Status, 200)
}

func TestNetworkFailureIsTransportErrorWithoutStatus(t *testing.T) {
	cause := errors.New("connection reset")
	c, _ := fakeClient(t, []reply{{err: cause}})
	_, err := c.Client().Balance(ctx)
	te := as[*onlineproxy.TransportError](t, err)
	eq(t, te.Status, 0)
	eq(t, errors.Is(err, cause), true)
}

// The transport blocks until the request context ends: the per-request timeout is the only way out.
func TestRequestTimeoutIsTransportError(t *testing.T) {
	block := roundTrip(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	c := onlineproxy.New("k", onlineproxy.WithTimeout(time.Millisecond), onlineproxy.WithHTTPClient(&http.Client{Transport: block}))
	_, err := c.Client().Balance(ctx)
	te := as[*onlineproxy.TransportError](t, err)
	eq(t, errors.Is(err, context.DeadlineExceeded), true)
	eq(t, te.Error(), "onlineproxy: request timed out after 1ms")
}

func TestCanceledContextIsTransportErrorWrappingCanceled(t *testing.T) {
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	block := roundTrip(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	c := onlineproxy.New("k", onlineproxy.WithHTTPClient(&http.Client{Transport: block}))
	_, err := c.Client().Balance(canceled)
	_ = as[*onlineproxy.TransportError](t, err)
	eq(t, errors.Is(err, context.Canceled), true)
}

func TestNoContentDecodesNothing(t *testing.T) {
	c, f := fakeClient(t, []reply{{status: 204}})
	must(t, c.Client().SetFingerprint(ctx, 5, nil))
	eq(t, f.last().path, "client/v1/proxies/5/fingerprint")
}
