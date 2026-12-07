package onlineproxy_test

// Opt-in integration test against a LOCAL backend, read-only calls only. Skipped unless both are set:
//
//	ONLINEPROXY_IT_BASE=http://onlinesim-mobile-proxy-reseller.test/api/ ONLINEPROXY_IT_KEY=<token> go test -run Integration ./...
//
// A non-local host is refused.

import (
	"crypto/tls"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

// itClient returns a client for the local backend with key (the IT key when ""), or skips the test.
func itClient(t *testing.T, key string) (*onlineproxy.Client, func(key string) *onlineproxy.Client) {
	t.Helper()
	base, itKey := os.Getenv("ONLINEPROXY_IT_BASE"), os.Getenv("ONLINEPROXY_IT_KEY")
	if base == "" || itKey == "" {
		t.Skip("set ONLINEPROXY_IT_BASE and ONLINEPROXY_IT_KEY to run")
	}
	u, err := url.Parse(base)
	must(t, err)
	host := u.Hostname()
	local := host == "localhost" || host == "127.0.0.1" || strings.HasSuffix(host, ".test") || strings.HasSuffix(host, ".localhost")
	if !local {
		t.Fatalf("refusing non-local integration host %s", host)
	}
	if key == "" {
		key = itKey
	}
	// Test-only transport: local backends use a self-signed certificate. Not part of the SDK API.
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // local test host only
	with := func(key string) *onlineproxy.Client {
		return onlineproxy.New(key, onlineproxy.WithBaseURL(base), onlineproxy.WithHTTPClient(hc))
	}
	return with(key), with
}

func TestIntegrationReadOnly(t *testing.T) {
	c, with := itClient(t, "")
	money := regexp.MustCompile(`^-?\d+\.\d{2}$`)

	t.Run("client.Balance", func(t *testing.T) {
		b, err := c.Client().Balance(ctx)
		must(t, err)
		if !money.MatchString(b.Balance) {
			t.Fatal(b.Balance)
		}
	})
	t.Run("client.Filters", func(t *testing.T) {
		f, err := c.Client().Filters(ctx, onlineproxy.ProxyFilter{})
		must(t, err)
		if f.GeoCountry == nil || f.Type == nil || f.Protocol == nil {
			t.Fatalf("%+v", f)
		}
	})
	t.Run("client.Tariffs", func(t *testing.T) {
		list, err := c.Client().Tariffs(ctx, onlineproxy.ProxyFilter{})
		must(t, err)
		for _, tariff := range list {
			if !money.MatchString(tariff.Price) {
				t.Fatal(tariff)
			}
		}
	})
	t.Run("client.Proxies", func(t *testing.T) {
		_, err := c.Client().Proxies(ctx, false)
		must(t, err)
	})
	t.Run("orders.List", func(t *testing.T) {
		page, err := c.Orders().List(ctx, onlineproxy.OrdersListParams{})
		must(t, err)
		eq(t, page.Meta.PerPage, 15)
	})
	t.Run("account.Payment, Periods, Fee", func(t *testing.T) {
		_, err := c.Account().Payment(ctx)
		must(t, err)
		_, err = c.Account().Periods(ctx)
		must(t, err)
		_, err = c.Account().Fee(ctx)
		must(t, err)
	})
	t.Run("sale.Catalog and Countries without a token", func(t *testing.T) {
		anon := with("")
		_, err := anon.Sale().Catalog(ctx)
		must(t, err)
		_, err = anon.Sale().Countries(ctx)
		must(t, err)
	})
	t.Run("a wrong token is AuthError", func(t *testing.T) {
		_, err := with("0|wrong").Client().Balance(ctx)
		_ = as[*onlineproxy.AuthError](t, err)
	})
}
