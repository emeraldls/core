package main

import (
	"context"
	"fmt"
	"log"

	"github.com/emeraldls/server/engine"
)

func main() {
	ctx := context.Background()

	matchingEngine, err := engine.Start(ctx, "../prediction_engine.wasm", func(trade engine.TradeEvent) {
		fmt.Printf("trade executed: %+v\n", trade)
	})
	if err != nil {
		log.Fatal(err)
	}
	defer matchingEngine.Close(ctx)

	fmt.Println("prediction market engine started")
}
