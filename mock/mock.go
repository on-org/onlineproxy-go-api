package mock

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

// DefaultAPIKey is the token a mock accepts unless WithAPIKey sets another.
const DefaultAPIKey = "mock-key"

// BaseURL is the base URL of clients made by Mock.Client. Never contacted: the mock answers in-process.
const BaseURL = "https://mock.onlineproxy.invalid/api/"

// Mock is an in-process fake OnlineProxy API for tests: no network, no token, no money. Time stands still unless
// AdvanceClock moves it. It is an http.RoundTripper that answers like the real backend (and an http.Handler, which
// Start serves); Client returns a normal *onlineproxy.Client wired to it. Control helpers change stock, balance and
// time, queue failures and expose the state. A Mock is safe for concurrent use.
//
//	m := mock.New(mock.WithBalance("10.00"))
//	client := m.Client()
//	tariffs, _ := client.Client().Tariffs(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}})
//	proxy, _ := client.Client().Order(ctx, onlineproxy.OrderProxyParams{Period: tariffs[0].Period, Price: tariffs[0].Price})
//	_ = client.Client().Rotate(ctx, *proxy.RotateIPURL)
type Mock struct {
	mu    sync.Mutex
	state *state
}

type options struct {
	apiKey  string
	balance string
	offers  []Offer
	clock   time.Time
}

// Option configures New and Start.
type Option func(*options)

// WithAPIKey sets the token the mock accepts as `Authorization: Bearer <key>` (default DefaultAPIKey).
func WithAPIKey(key string) Option { return func(o *options) { o.apiKey = key } }

// WithBalance sets the starting balance, USD, a decimal string (default "100.00"). New panics on anything else.
func WithBalance(amount string) Option { return func(o *options) { o.balance = amount } }

// WithOffers replaces what is on sale (default: DE private and US shared, see the testing guide).
func WithOffers(offers ...Offer) Option {
	return func(o *options) {
		o.offers = nil
		for _, offer := range offers {
			o.offers = append(o.offers, offer.clone())
		}
	}
}

// WithClock sets the start of the mock clock (default 2026-01-01T00:00:00Z). It moves only with AdvanceClock.
func WithClock(t time.Time) Option { return func(o *options) { o.clock = t } }

// New returns a mock in its initial state. It panics on an invalid WithBalance amount or offer price.
func New(opts ...Option) *Mock {
	o := options{apiKey: DefaultAPIKey, balance: "100.00", offers: defaultOffers(), clock: epoch}
	for _, opt := range opts {
		opt(&o)
	}
	return &Mock{state: newState(o)}
}

// Client returns a normal client wired to the mock with the mock's token; opts are applied after the mock's
// (onlineproxy.WithLang etc.). To test a wrong token, build the client yourself:
// onlineproxy.New("wrong", onlineproxy.WithHTTPClient(&http.Client{Transport: m})). Any base URL works.
func (m *Mock) Client(opts ...onlineproxy.Option) *onlineproxy.Client {
	m.mu.Lock()
	key := m.state.apiKey
	m.mu.Unlock()
	base := []onlineproxy.Option{onlineproxy.WithBaseURL(BaseURL), onlineproxy.WithHTTPClient(&http.Client{Transport: m})}
	return onlineproxy.New(key, append(base, opts...)...)
}

// RoundTrip answers req in-process (http.RoundTripper).
func (m *Mock) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		var err error
		body, err = io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
	}
	status, header, payload := m.handle(req.Method, req.URL, req.Header, body)
	return &http.Response{
		Status:        fmt.Sprintf("%d %s", status, http.StatusText(status)),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader(payload)),
		ContentLength: int64(len(payload)),
		Request:       req,
	}, nil
}

// ServeHTTP answers r (http.Handler), for serving the mock on a real listener (see Start).
func (m *Mock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	status, header, payload := m.handle(r.Method, r.URL, r.Header, body)
	for k, v := range header {
		w.Header()[k] = v
	}
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

// handle: log the request → failure queue → unknown path 404 / wrong method 405 → token 401 → handler.
func (m *Mock) handle(method string, u *url.URL, header http.Header, body []byte) (int, http.Header, []byte) {
	path := strings.TrimPrefix(u.Path, "/")
	if at := strings.Index(u.Path, "/api/"); at >= 0 {
		path = u.Path[at+len("/api/"):]
	}
	req := Request{Method: strings.ToUpper(method), Path: path, Query: u.Query(), Header: header.Clone()}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &req.Body); err != nil {
			req.Body = string(body)
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.state
	s.requests = append(s.requests, req)

	if f, ok := s.takeFailure(path); ok {
		if f.transport {
			return html(f.status, "Mock transport failure")
		}
		r := reply{status: f.status, json: f.body}
		if r.json == nil {
			r.json = defaultBody(f.status)
		}
		if f.status == http.StatusTooManyRequests {
			r.header = http.Header{"Retry-After": {"60"}}
		}
		return write(r)
	}

	known := false
	for _, rt := range routes {
		match := rt.pattern.FindStringSubmatch(path)
		if match == nil {
			continue
		}
		known = true
		if !slices.Contains(rt.methods, req.Method) {
			continue
		}
		if !rt.public && header.Get("Authorization") != "Bearer "+s.apiKey {
			return write(fail(http.StatusUnauthorized, "Unauthenticated."))
		}
		var id int64
		if len(match) > 1 {
			id, _ = strconv.ParseInt(match[1], 10, 64)
		}
		return write(rt.handler(s, &req, id))
	}
	if known {
		return write(fail(http.StatusMethodNotAllowed, "The method is not supported for this route."))
	}
	return html(http.StatusNotFound, "Not Found")
}

func write(r reply) (int, http.Header, []byte) {
	header := http.Header{}
	for k, v := range r.header {
		header[k] = v
	}
	if r.status == http.StatusNoContent {
		return r.status, header, nil
	}
	if r.json == nil {
		return r.status, header, []byte(r.text)
	}
	raw, err := json.Marshal(r.json)
	if err != nil { // only plain maps, slices, strings and numbers go in: a bug in the mock
		panic("mock: encode response: " + err.Error())
	}
	header.Set("Content-Type", "application/json")
	return r.status, header, raw
}

func html(status int, msg string) (int, http.Header, []byte) {
	return status, http.Header{"Content-Type": {"text/html"}}, []byte("<html><body>" + strconv.Itoa(status) + " " + msg + "</body></html>")
}

// SetBalance sets the balance, USD, a decimal string ("5.00"). It panics on anything else.
func (m *Mock) SetBalance(amount string) {
	cents := mustCents("amount", amount)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.balance = cents
}

// Balance is the balance, USD, as Client().Balance reports it ("97.50").
func (m *Mock) Balance() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return fromCents(m.state.balance)
}

// AddOffer puts an offer on sale. It panics on an invalid price.
func (m *Mock) AddOffer(offer Offer) {
	for _, price := range offer.Prices {
		mustCents("offer price", price)
	}
	c := offer.clone()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.offers = append(m.state.offers, &c)
}

// SetStock sets the stock of the offer of country and typ. It fails when there is none.
func (m *Mock) SetStock(country string, typ onlineproxy.ProxyType, n int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o := m.state.findOffer(country, typ)
	if o == nil {
		return fmt.Errorf("mock: no offer %s/%s", country, typ)
	}
	o.Stock = n
	return nil
}

// AdvanceClock moves the clock forward (whole seconds): cooldowns run down and orders expire. It panics on a
// negative duration.
func (m *Mock) AdvanceClock(d time.Duration) {
	if d < 0 {
		panic("mock: AdvanceClock needs a duration >= 0")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.now = m.state.now.Add(d.Truncate(time.Second))
}

// Expire ends the order now: it moves to Proxies(expired) and its operations answer 400. It fails for an
// unknown order.
func (m *Mock) Expire(orderID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.state.orders[orderID]
	if !ok {
		return fmt.Errorf("mock: no order %d", orderID)
	}
	o.StopAt = m.state.now
	return nil
}

// FailOption configures FailNext and FailNextTransport.
type FailOption func(*failure)

// OnPath limits the failure to requests to path (relative to `/api/`, e.g. "client/v1/order", "v1/sale/order").
func OnPath(path string) FailOption { return func(f *failure) { f.path = path } }

// WithStatus sets the HTTP status of FailNextTransport (default 502).
func WithStatus(status int) FailOption { return func(f *failure) { f.status = status } }

// FailNext makes the next request (to one path only, with OnPath) answer status with body. A nil body is the
// server's default for the status: `{"message": …}` (`Unauthenticated.` for 401, `Too Many Attempts.` for 429,
// `Banned` for 456), `{message, errors: {}}` for 422; 429 adds `Retry-After: 60`.
// FailNext(200, map[string]any{"error": "WARNING_LOW_BALANCE"}) reproduces the billing quirk.
func (m *Mock) FailNext(status int, body any, opts ...FailOption) {
	m.queue(failure{status: status, body: body}, opts)
}

// FailNextTransport makes the next request (to one path only, with OnPath) fail at transport level: a non-JSON
// body with HTTP 502 (or WithStatus); the client returns *onlineproxy.TransportError.
func (m *Mock) FailNextTransport(opts ...FailOption) {
	m.queue(failure{status: http.StatusBadGateway, transport: true}, opts)
}

func (m *Mock) queue(f failure, opts []FailOption) {
	for _, opt := range opts {
		opt(&f)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.failures = append(m.state.failures, f)
}

// Orders returns copies of the bought orders, oldest first.
func (m *Mock) Orders() []Order {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Order{}
	for _, o := range m.state.sortedOrders() {
		out = append(out, o.clone())
	}
	return out
}

// Requests returns every request received, in order.
func (m *Mock) Requests() []Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Request{}, m.state.requests...)
}

// Reset returns to the initial state: balance, offers and clock of New; no orders, logs or failures.
func (m *Mock) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state.reset()
}
