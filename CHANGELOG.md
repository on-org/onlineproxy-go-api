# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.0] - 2026-12-07

First release, a port of `onlinesim-go-api` (tooling, CI, mock and docs structure) to the OnlineProxy API.

### Added

- `onlineproxy.New(apiKey, opts...)` with `WithBaseURL`, `WithLang`, `WithTimeout`, `WithHTTPClient`; bearer token,
  `Accept: application/json` and `User-Agent: onlineproxy-go-api/<version>` on every request; `context`-first methods.
- `Client()` (Client API): `Balance`, `Filters`, `Tariffs`, `Order`, `Proxies`, `Proxy`, `UpdateProxy`, `RotateCity`,
  `FingerprintProfiles`, `SetFingerprint`, `Rotate` (rotation token, no bearer).
- `Sale()`: `Catalog`, `Countries`, `Pools`, `Offer`, `OrderMany`, `BatchOrder`, `Subscribe`, `DeferredOrders`,
  `CreateDeferredOrder`.
- `Orders()`: `List`, `Update`, `Rotate`, `Credentials`, `ExternalIP`, `VpnConfig`, `ChangeProtocol`, `Recover`,
  `Recovery`, `Feedback`.
- `Account()`: `Payment`, `CheckBalance`, `Periods`, `Fee`.
- Types follow the OpenAPI specs; money is a decimal string; nullable fields are pointers; lists sent as objects with
  numeric keys are normalized to slices; the `{"data": …}` wrapper is removed except for the paginated `Orders().List`.
- Errors by HTTP status: `*APIError` (`Status`, `Message`, `Errors`, `Body`) with `*AuthError` (401/403),
  `*BannedError` (456), `*NotFoundError` (404), `*ValidationError` (422), `*RateLimitError` (429, `RetryAfter`);
  `*TransportError` for network errors, timeouts and non-JSON bodies; HTTP 200 `{"error"}` billing answers are
  `*APIError`; `ErrInvalidID` for a path id below 1.
- Package `mock`: an in-process fake of the API (`http.RoundTripper` / `http.Handler`, `mock.Start` over HTTP) with a
  balance, offers, orders, cooldowns on an injected clock, `FailNext`, `FailNextTransport` and a request log.
  See the [testing guide](https://on-org.github.io/onlineproxy-go-api/testing).
- Docs site, CI (Go 1.22 and stable, golangci-lint, staticcheck, govulncheck, README smoke run), release workflow.
