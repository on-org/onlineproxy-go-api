---
title: Changelog
description: Release notes of onlineproxy-go-api.
navigation:
  order: 6
---

The full history is in [CHANGELOG.md](https://github.com/on-org/onlineproxy-go-api/blob/main/CHANGELOG.md).

## 1.0.0

First release.

- One client, `onlineproxy.New(apiKey, opts...)`, with four sections: `Client()` (Client API), `Sale()`, `Orders()`, `Account()` — the whole buyer API.
- Money stays a decimal string; types follow the OpenAPI specs.
- Typed errors by HTTP status: `*APIError`, `*AuthError`, `*BannedError`, `*NotFoundError`, `*ValidationError`, `*RateLimitError` (`RetryAfter`), `*TransportError`.
- Standard library only, Go 1.22+, `context`-first methods.
- Package `mock`: an offline fake of the API for your tests — see [Testing](/testing).
