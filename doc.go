// Package onlineproxy is a typed, dependency-free Go client for the OnlineProxy API
// (https://onlineproxy.io): buy mobile proxies, manage and rotate them.
//
//	client := onlineproxy.New(os.Getenv("ONLINEPROXY_KEY"))
//	tariffs, err := client.Client().Tariffs(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}})
//	proxy, err := client.Client().Order(ctx, onlineproxy.OrderProxyParams{Period: tariffs[0].Period, Price: tariffs[0].Price})
//
// Sections: Client() (Client API, client/v1), Sale(), Orders(), Account() (cabinet API, v1).
// Errors are *APIError (with *AuthError, *BannedError, *NotFoundError, *ValidationError, *RateLimitError) and
// *TransportError. An offline mock for tests (in-process http.RoundTripper, or an HTTP server) lives in
// github.com/on-org/onlineproxy-go-api/mock.
//
// Documentation: https://on-org.github.io/onlineproxy-go-api/
package onlineproxy
