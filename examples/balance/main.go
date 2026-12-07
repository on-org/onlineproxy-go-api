// Prints the balance and the tariffs of German proxies: ONLINEPROXY_KEY=... go run ./examples/balance
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	onlineproxy "github.com/on-org/onlineproxy-go-api"
)

func main() {
	ctx := context.Background()
	client := onlineproxy.New(os.Getenv("ONLINEPROXY_KEY"))
	b, err := client.Client().Balance(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("balance:", b.Balance, "USD")
	tariffs, err := client.Client().Tariffs(ctx, onlineproxy.ProxyFilter{GeoCountry: []string{"DE"}})
	if err != nil {
		log.Fatal(err)
	}
	for _, t := range tariffs {
		fmt.Printf("%d days: %s USD\n", t.Period, t.Price)
	}
}
