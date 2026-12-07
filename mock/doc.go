// Package mock is a fake OnlineProxy API for testing integrations offline: no network, no token, no money. It
// answers every endpoint the SDK calls like the real backend (same shapes, statuses and messages, Retry-After on
// cooldowns) and keeps a balance, offers, orders and their rotation times. Deterministic: ids, logins, ports and
// rotation tokens come from a counter; time stands still until AdvanceClock moves it.
//
// In-process (no listener): Mock is an http.RoundTripper.
//
//	m := mock.New(mock.WithBalance("10.00"))
//	client := m.Client() // a normal *onlineproxy.Client wired to m
//
// Over HTTP, for code that needs a URL: Start serves the same mock on 127.0.0.1.
//
//	srv := mock.Start()
//	defer srv.Close()
//	client := onlineproxy.New(mock.DefaultAPIKey, onlineproxy.WithBaseURL(srv.BaseURL()))
//
// Control helpers: SetBalance, Balance, AddOffer, SetStock, AdvanceClock, Expire, FailNext, FailNextTransport,
// Orders, Requests, Reset.
package mock
