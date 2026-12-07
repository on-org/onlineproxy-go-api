# onlineproxy-go-api

[![CI](https://github.com/on-org/onlineproxy-go-api/actions/workflows/ci.yml/badge.svg)](https://github.com/on-org/onlineproxy-go-api/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/on-org/onlineproxy-go-api.svg)](https://pkg.go.dev/github.com/on-org/onlineproxy-go-api)

Typed Go client for the [OnlineProxy](https://onlineproxy.io) API: buy mobile proxies, manage and rotate them.
Standard library only, Go 1.22+, `context`-first methods, a built-in mock for tests.

```bash
go get github.com/on-org/onlineproxy-go-api
```

```go
client := onlineproxy.New(os.Getenv("ONLINEPROXY_KEY"))

b, err := client.Client().Balance(ctx)
if err != nil {
	return err
}
fmt.Println("balance:", b.Balance, "USD")

filter := onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}
tariffs, err := client.Client().Tariffs(ctx, filter)
if err != nil || len(tariffs) == 0 {
	return err
}
proxy, err := client.Client().Order(ctx, onlineproxy.OrderProxyParams{
	Filters: onlineproxy.OrderFilter{ProxyFilter: filter},
	Period:  tariffs[0].Period,
	Price:   tariffs[0].Price,
})
if err != nil {
	return err
}
fmt.Printf("%s://%s:%d\n", proxy.Protocol, proxy.Host, proxy.Port)
```

## Testing

Package `mock` is a built-in offline fake of the API: test your integration without network, token or money.
More in the [testing guide](https://on-org.github.io/onlineproxy-go-api/testing).

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
	"github.com/on-org/onlineproxy-go-api/mock"
)

func main() {
	ctx := context.Background()
	m := mock.New(mock.WithBalance("10.00"))
	client := m.Client()

	proxy, err := client.Client().Order(ctx, onlineproxy.OrderProxyParams{
		Filters: onlineproxy.OrderFilter{ProxyFilter: onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}}},
		Period:  1,
		Price:   "2.50",
	})
	if err != nil || m.Balance() != "7.50" {
		log.Fatalf("balance=%s err=%v", m.Balance(), err)
	}
	if err := client.Client().Rotate(ctx, *proxy.RotateIPURL); err != nil {
		log.Fatal(err)
	}
	var rateLimit *onlineproxy.RateLimitError
	if err := client.Client().Rotate(ctx, *proxy.RotateIPURL); !errors.As(err, &rateLimit) {
		log.Fatalf("want a cooldown, got %v", err)
	}
	m.AdvanceClock(120 * time.Second) // no sleeping: the cooldown follows the mock clock
	if err := client.Client().Rotate(ctx, *proxy.RotateIPURL); err != nil {
		log.Fatal(err)
	}
	fmt.Println("rotated", proxy.Host)
}
```

Documentation: **https://on-org.github.io/onlineproxy-go-api/** · Changes: [CHANGELOG.md](CHANGELOG.md) · License: Apache-2.0
