package mock

import (
	"net/http/httptest"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

// Server is a Mock served on a local listener (httptest), for code that needs a real URL: another process,
// a client you cannot inject an http.Client into. Every Mock helper works on it.
type Server struct {
	*Mock
	srv *httptest.Server
}

// Start starts a mock server on 127.0.0.1 with a random port. Close it when done.
func Start(opts ...Option) *Server {
	m := New(opts...)
	return &Server{Mock: m, srv: httptest.NewServer(m)}
}

// Close shuts the server down.
func (s *Server) Close() { s.srv.Close() }

// BaseURL returns the API root, e.g. http://127.0.0.1:1234/api/, for onlineproxy.WithBaseURL.
func (s *Server) BaseURL() string { return s.srv.URL + "/api/" }

// Client returns a client that talks to the server over HTTP with the mock's token; opts are applied after
// the base URL.
func (s *Server) Client(opts ...onlineproxy.Option) *onlineproxy.Client {
	s.mu.Lock()
	key := s.state.apiKey
	s.mu.Unlock()
	return onlineproxy.New(key, append([]onlineproxy.Option{onlineproxy.WithBaseURL(s.BaseURL())}, opts...)...)
}
