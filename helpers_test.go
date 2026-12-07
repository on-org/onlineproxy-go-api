package onlineproxy_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

var ctx = context.Background()

// reply is a canned answer of the fake transport: a body with a status (default 200) and headers, or a
// transport error.
type reply struct {
	status int
	body   string
	header http.Header
	err    error
}

func ok(body string) reply { return reply{body: body} }

// call is a recorded request.
type call struct {
	method string
	// path relative to the fake base https://api.test/api/.
	path string
	// query as `key=value` pairs in order (repeated keys stay).
	query  [][2]string
	header http.Header
	// body is the raw JSON body, "" without one.
	body string
}

// fake is an http.RoundTripper that answers replies in order and records every request.
type fake struct {
	t       *testing.T
	mu      sync.Mutex
	replies []reply
	calls   []call
}

func (f *fake) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	f.calls = append(f.calls, call{r.Method, strings.TrimPrefix(r.URL.Path, "/api/"), pairs(r.URL.RawQuery), r.Header.Clone(), string(body)})
	if len(f.replies) == 0 {
		f.t.Errorf("unexpected request %s", r.URL)
		return nil, errors.New("unexpected request")
	}
	rep := f.replies[0]
	f.replies = f.replies[1:]
	if rep.err != nil {
		return nil, rep.err
	}
	status := rep.status
	if status == 0 {
		status = http.StatusOK
	}
	header := rep.header
	if header == nil {
		header = http.Header{}
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(rep.body)), Header: header, Request: r}, nil
}

func pairs(raw string) [][2]string {
	out := [][2]string{}
	for _, part := range strings.Split(raw, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		k, _ = url.QueryUnescape(k)
		v, _ = url.QueryUnescape(v)
		out = append(out, [2]string{k, v})
	}
	return out
}

// last is the only request made; it fails the test when there were more or none.
func (f *fake) last() call {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 1 {
		f.t.Fatalf("expected 1 request, got %d", len(f.calls))
	}
	return f.calls[0]
}

// fakeClient is a client with token "test-key" on base https://api.test/api/ and a fake transport.
func fakeClient(t *testing.T, replies []reply, opts ...onlineproxy.Option) (*onlineproxy.Client, *fake) {
	t.Helper()
	f := &fake{t: t, replies: replies}
	base := []onlineproxy.Option{onlineproxy.WithBaseURL("https://api.test/api/"), onlineproxy.WithHTTPClient(&http.Client{Transport: f})}
	return onlineproxy.New("test-key", append(base, opts...)...), f
}

// fixture is a capture from `spec/captures/` (sanitized real answers), copied to testdata/.
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// decodeAs decodes raw into a T (what the client should return for it).
func decodeAs[T any](t *testing.T, raw string) T {
	t.Helper()
	var v T
	must(t, json.Unmarshal([]byte(raw), &v))
	return v
}

func eq[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("\n got: %#v\nwant: %#v", got, want)
	}
}

// jsonEq compares two JSON texts by value.
func jsonEq(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	must(t, json.Unmarshal([]byte(got), &g))
	must(t, json.Unmarshal([]byte(want), &w))
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("\n got: %s\nwant: %s", got, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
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

// apiErr asserts err is an *APIError (any status-specific type) with status and returns it.
func apiErr(t *testing.T, err error, status int) *onlineproxy.APIError {
	t.Helper()
	e := as[*onlineproxy.APIError](t, err)
	if e.Status != status {
		t.Fatalf("want status %d, got %d (%v)", status, e.Status, err)
	}
	return e
}

func q(kv ...string) [][2]string {
	out := [][2]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, [2]string{kv[i], kv[i+1]})
	}
	return out
}

func ptr[T any](v T) *T { return &v }
