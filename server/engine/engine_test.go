package engine

import (
	"context"
	"path/filepath"
	"testing"
)

func TestEngineEmitsTrade(t *testing.T) {
	ctx := context.Background()
	wasmPath := filepath.Join("..", "..", "prediction_engine.wasm")

	var trades []TradeEvent
	engine, err := Start(ctx, wasmPath, func(trade TradeEvent) {
		trades = append(trades, trade)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close(ctx)

	if code, err := engine.PlaceOrder(ctx, 1, 1, 50_000, 10, SideSell, BinarySideYes, OrderTypeGTC); err != nil {
		t.Fatal(err)
	} else if code != 0 {
		t.Fatalf("resting order failed: %d", code)
	}

	if code, err := engine.PlaceOrder(ctx, 2, 2, 50_000, 10, SideBuy, BinarySideYes, OrderTypeIOC); err != nil {
		t.Fatal(err)
	} else if code != 0 {
		t.Fatalf("market order failed: %d", code)
	}

	if len(trades) != 1 {
		t.Fatalf("expected 1 trade, got %d", len(trades))
	}

	trade := trades[0]
	if trade.Price != 50_000 ||
		trade.Size != 10 ||
		trade.MakerUser != 1 ||
		trade.TakerUser != 2 ||
		trade.MakerOID != 1 ||
		trade.TakerOID != 2 {
		t.Fatalf("unexpected trade: %+v", trade)
	}
}

func TestEngineCancelOrder(t *testing.T) {
	ctx := context.Background()
	wasmPath := filepath.Join("..", "..", "prediction_engine.wasm")

	var trades []TradeEvent
	engine, err := Start(ctx, wasmPath, func(trade TradeEvent) {
		trades = append(trades, trade)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close(ctx)

	if code, err := engine.PlaceOrder(ctx, 1, 1, 50_000, 10, SideSell, BinarySideYes, OrderTypeGTC); err != nil {
		t.Fatal(err)
	} else if code != 0 {
		t.Fatalf("resting order failed: %d", code)
	}

	if code, err := engine.CancelOrder(ctx, 1); err != nil {
		t.Fatal(err)
	} else if code != 0 {
		t.Fatalf("cancel order failed: %d", code)
	}

	if code, err := engine.PlaceOrder(ctx, 2, 2, 50_000, 10, SideBuy, BinarySideYes, OrderTypeIOC); err != nil {
		t.Fatal(err)
	} else if code != 0 {
		t.Fatalf("market order failed: %d", code)
	}

	if len(trades) != 0 {
		t.Fatalf("expected no trades after cancel, got %d", len(trades))
	}
}
