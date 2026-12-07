// Buys a proxy from the offline mock and rotates its IP through the cooldown: go run ./examples/mock_rotate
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
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("bought %s:%d, balance %s\n", proxy.Host, proxy.Port, m.Balance())

	if err := client.Client().Rotate(ctx, *proxy.RotateIPURL); err != nil {
		log.Fatal(err)
	}
	var rl *onlineproxy.RateLimitError
	if err := client.Client().Rotate(ctx, *proxy.RotateIPURL); errors.As(err, &rl) {
		fmt.Printf("cooldown: retry in %d s\n", *rl.RetryAfter)
	}
	m.AdvanceClock(120 * time.Second)
	fmt.Println("rotated again:", client.Client().Rotate(ctx, *proxy.RotateIPURL) == nil)
}
