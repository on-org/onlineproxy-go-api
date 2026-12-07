package onlineproxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is the production API root; the client appends `client/v1/…` or `v1/…`.
const DefaultBaseURL = "https://onlineproxy.io/api/"

// Version is the package version, sent in `User-Agent: onlineproxy-go-api/<Version>`.
const Version = "1.0.0"

const (
	defaultTimeout = 30 * time.Second
	bodyExcerpt    = 500
	userAgent      = "onlineproxy-go-api/" + Version
)

// Client is the OnlineProxy API client. It is safe for concurrent use.
//
//	client := onlineproxy.New(os.Getenv("ONLINEPROXY_KEY"))
//	b, err := client.Client().Balance(ctx)
type Client struct {
	apiKey  string
	baseURL string
	lang    string
	timeout time.Duration
	http    *http.Client

	client  *ClientAPI
	sale    *SaleAPI
	orders  *OrdersAPI
	account *AccountAPI
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL sets the API root (default DefaultBaseURL); the trailing slash is optional.
func WithBaseURL(baseURL string) Option {
	return func(c *Client) { c.baseURL = baseURL }
}

// WithLang sets the language of server messages, the `lang` query parameter (not sent by default: the account
// language applies).
func WithLang(lang string) Option {
	return func(c *Client) { c.lang = lang }
}

// WithTimeout sets the per-request timeout (default 30 s). It applies to an injected *http.Client too.
// A timeout returns *TransportError.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.timeout = d }
}

// WithHTTPClient sets the transport: a proxy, a custom TLS setup, a rate-limiting RoundTripper, or a fake in
// tests (mock.Mock). Default: a plain &http.Client{}.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) { c.http = hc }
}

// New creates a client. apiKey (`<id>|<secret>`) is sent as `Authorization: Bearer <apiKey>`, never in the URL;
// it may be empty for the token-free calls (Client().Rotate, Sale().Catalog, Sale().Countries).
func New(apiKey string, opts ...Option) *Client {
	c := &Client{apiKey: apiKey, baseURL: DefaultBaseURL, timeout: defaultTimeout}
	for _, opt := range opts {
		opt(c)
	}
	if !strings.HasSuffix(c.baseURL, "/") {
		c.baseURL += "/"
	}
	if c.http == nil {
		c.http = &http.Client{}
	}
	c.client = &ClientAPI{c: c}
	c.sale = &SaleAPI{c: c}
	c.orders = &OrdersAPI{c: c}
	c.account = &AccountAPI{c: c}
	return c
}

// Client returns the Client API section (client/v1): balance, tariffs, buying one proxy, managing proxies, rotation.
func (c *Client) Client() *ClientAPI { return c.client }

// Sale returns the catalog and purchases section (v1/sale, v1/deferred-orders).
func (c *Client) Sale() *SaleAPI { return c.sale }

// Orders returns the bought orders section (v1/orders, v1/proxy-recoveries).
func (c *Client) Orders() *OrdersAPI { return c.orders }

// Account returns the balances and configuration section (v1/user, v1/config).
func (c *Client) Account() *AccountAPI { return c.account }

// request is one API call. path is relative to the base URL (`client/v1/balance`, `v1/sale/pools`).
type request struct {
	method string
	path   string
	query  params
	body   any  // JSON body when non-nil
	noAuth bool // send no bearer token (rotate, catalog, countries)
}

// do sends r and decodes the JSON answer into out (may be nil). 204 decodes nothing.
func (c *Client) do(ctx context.Context, r request, out any) error {
	status, header, raw, err := c.send(ctx, r)
	if err != nil {
		return err
	}
	if status == http.StatusNoContent {
		return nil
	}
	return decode(status, header, raw, out)
}

func (c *Client) send(ctx context.Context, r request) (int, http.Header, []byte, error) {
	q := append(params(nil), r.query...)
	if c.lang != "" {
		q = q.add("lang", c.lang)
	}
	u := c.baseURL + r.path
	if len(q) > 0 {
		u += "?" + q.encode()
	}

	var reader io.Reader
	if r.body != nil {
		raw, err := json.Marshal(r.body)
		if err != nil {
			return 0, nil, nil, fmt.Errorf("onlineproxy: encode body: %w", err)
		}
		reader = bytes.NewReader(raw)
	}

	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, r.method, u, reader)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("onlineproxy: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)
	if r.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.apiKey != "" && !r.noAuth {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return 0, nil, nil, c.networkError(ctx, err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, nil, nil, c.networkError(ctx, err)
	}
	return res.StatusCode, res.Header, raw, nil
}

// download is a GET whose 2xx answer is a file (vpn-config); an error answer is JSON as usual.
func (c *Client) download(ctx context.Context, path string) (VpnConfig, error) {
	status, header, raw, err := c.send(ctx, request{method: http.MethodGet, path: path})
	if err != nil {
		return VpnConfig{}, err
	}
	if status < 200 || status >= 300 {
		return VpnConfig{}, decode(status, header, raw, nil)
	}
	contentType, _, err := mime.ParseMediaType(header.Get("Content-Type"))
	if err != nil {
		contentType = "application/octet-stream"
	}
	var filename string
	if m := filenameRe.FindStringSubmatch(header.Get("Content-Disposition")); m != nil {
		filename = m[1]
	}
	return VpnConfig{ContentType: contentType, Filename: filename, Bytes: raw}, nil
}

var filenameRe = regexp.MustCompile(`(?i)filename\*?=(?:UTF-8'')?"?([^";]+)"?`)

func (c *Client) networkError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &TransportError{Err: context.DeadlineExceeded, msg: fmt.Sprintf("request timed out after %s", c.timeout)}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return &TransportError{Err: ctxErr, msg: "request canceled: " + ctxErr.Error()}
	}
	return &TransportError{Err: err, msg: "network error: " + err.Error()}
}

// decode applies the response rules: non-JSON → TransportError; non-2xx → the error type of the status;
// 2xx `{"error": "..."}` (billing quirk) → APIError; else the body into out.
func decode(status int, header http.Header, body []byte, out any) error {
	excerpt := string(body)
	if len(excerpt) > bodyExcerpt {
		excerpt = excerpt[:bodyExcerpt]
	}
	if !json.Valid(body) {
		return &TransportError{Status: status, Body: excerpt, msg: fmt.Sprintf("HTTP %d: response is not JSON", status)}
	}
	var top map[string]json.RawMessage
	isObject := json.Unmarshal(body, &top) == nil && top != nil
	if status < 200 || status >= 300 {
		return statusError(status, header, body, top)
	}
	if isObject {
		var msg string
		if json.Unmarshal(top["error"], &msg) == nil && onlyKeys(top, "error", "message") {
			return &APIError{Status: status, Message: msg, Errors: map[string][]string{}, Body: body}
		}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return &TransportError{Status: status, Body: excerpt, Err: err, msg: "unexpected response shape: " + err.Error()}
	}
	return nil
}

func onlyKeys(m map[string]json.RawMessage, keys ...string) bool {
	for k := range m {
		if k != keys[0] && k != keys[1] {
			return false
		}
	}
	return true
}

// statusError maps a non-2xx JSON answer to the error type of its status.
func statusError(status int, header http.Header, body []byte, top map[string]json.RawMessage) error {
	e := APIError{Status: status, Errors: map[string][]string{}, Body: body}
	if json.Unmarshal(top["message"], &e.Message) != nil || e.Message == "" {
		e.Message = reason(status)
	}
	var fields map[string][]string
	if json.Unmarshal(top["errors"], &fields) == nil && fields != nil {
		e.Errors = fields
	}
	switch status {
	case 401, 403:
		return &AuthError{e}
	case 456:
		return &BannedError{e}
	case 404:
		return &NotFoundError{e}
	case 422:
		return &ValidationError{e}
	case 429:
		rl := &RateLimitError{APIError: e}
		if n, err := strconv.Atoi(strings.TrimSpace(header.Get("Retry-After"))); err == nil && n >= 0 {
			rl.RetryAfter = &n
		}
		return rl
	}
	return &e
}

func reason(status int) string {
	if status == 456 {
		return "Banned"
	}
	if text := http.StatusText(status); text != "" {
		return text
	}
	return "HTTP " + strconv.Itoa(status)
}

// params is an ordered query: `key=value` pairs in the order they are added.
type params [][2]string

func (p params) add(key, value string) params {
	if value == "" {
		return p
	}
	return append(p, [2]string{key, value})
}

// list adds `key[]=v` for each value.
func (p params) list(key string, values []string) params {
	for _, v := range values {
		p = p.add(key+"[]", v)
	}
	return p
}

func (p params) flag(key string, on bool) params {
	if !on {
		return p
	}
	return p.add(key, "1")
}

func (p params) int(key string, n int) params {
	if n == 0 {
		return p
	}
	return p.add(key, strconv.Itoa(n))
}

func (p params) encode() string {
	var b strings.Builder
	for i, kv := range p {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(url.QueryEscape(kv[0]))
		b.WriteByte('=')
		b.WriteString(url.QueryEscape(kv[1]))
	}
	return b.String()
}
