package engine

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/emeraldls/server/journal"
)

func TestEngineEmitsTrade(t *testing.T) {
	ctx := context.Background()
	wasmPath := filepath.Join("..", "..", "prediction_engine.wasm")
	t.Setenv(JournalDirEnv, t.TempDir())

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
		trade.MakerOrderID != 1 ||
		trade.TakerOrderID != 2 ||
		trade.TradeID != 1 ||
		trade.TrdMatchID != 1 ||
		trade.MakerExecID != 1 ||
		trade.TakerExecID != 2 {
		t.Fatalf("unexpected trade: %+v", trade)
	}
}

func TestEngineCancelOrder(t *testing.T) {
	ctx := context.Background()
	wasmPath := filepath.Join("..", "..", "prediction_engine.wasm")
	t.Setenv(JournalDirEnv, t.TempDir())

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

func TestEngineCancelClientOrder(t *testing.T) {
	ctx := context.Background()
	wasmPath := filepath.Join("..", "..", "prediction_engine.wasm")
	t.Setenv(JournalDirEnv, t.TempDir())

	var trades []TradeEvent
	engine, err := Start(ctx, wasmPath, func(trade TradeEvent) {
		trades = append(trades, trade)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close(ctx)

	orderID, code, err := engine.PlaceClientOrder(ctx, 1, "maker-cancel", 50_000, 10, SideSell, BinarySideYes, OrderTypeGTC)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("resting order failed: %d", code)
	}

	if mappedOrderID, ok := engine.OrderIDForClOrdID(1, "maker-cancel"); !ok || mappedOrderID != orderID {
		t.Fatalf("client order lookup failed: id=%d ok=%v", mappedOrderID, ok)
	}

	if code, err := engine.CancelClientOrder(ctx, 1, "maker-cancel"); err != nil {
		t.Fatal(err)
	} else if code != 0 {
		t.Fatalf("cancel client order failed: %d", code)
	}

	if code, err := engine.PlaceOrder(ctx, 99, 2, 50_000, 10, SideBuy, BinarySideYes, OrderTypeIOC); err != nil {
		t.Fatal(err)
	} else if code != 0 {
		t.Fatalf("market order failed: %d", code)
	}

	if len(trades) != 0 {
		t.Fatalf("expected no trades after cancel, got %d", len(trades))
	}
}

func TestEngineClientOrderIDLifecycle(t *testing.T) {
	ctx := context.Background()
	wasmPath := filepath.Join("..", "..", "prediction_engine.wasm")
	t.Setenv(JournalDirEnv, t.TempDir())

	var trades []TradeEvent
	engine, err := Start(ctx, wasmPath, func(trade TradeEvent) {
		trades = append(trades, trade)
	})

	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close(ctx)

	makerOrderID, code, err := engine.PlaceClientOrder(ctx, 1, "maker-1", 50_000, 10, SideSell, BinarySideYes, OrderTypeGTC)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("maker order failed: %d", code)
	}
	if makerOrderID != 1 {
		t.Fatalf("unexpected maker order id: got %d want 1", makerOrderID)
	}

	if orderID, ok := engine.OrderIDForClOrdID(1, "maker-1"); !ok || orderID != makerOrderID {
		t.Fatalf("client order lookup failed: id=%d ok=%v", orderID, ok)
	}

	if _, _, err := engine.PlaceClientOrder(ctx, 1, "maker-1", 50_000, 1, SideSell, BinarySideYes, OrderTypeGTC); !errors.Is(err, ErrDuplicateClOrdID) {
		t.Fatalf("expected duplicate client order id error, got %v", err)
	}

	takerOrderID, code, err := engine.PlaceClientOrder(ctx, 2, "taker-1", 50_000, 10, SideBuy, BinarySideYes, OrderTypeIOC)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("taker order failed: %d", code)
	}
	if takerOrderID != 2 {
		t.Fatalf("unexpected taker order id: got %d want 2", takerOrderID)
	}

	if len(trades) != 1 {
		t.Fatalf("expected 1 trade, got %d", len(trades))
	}

	trade := trades[0]
	if trade.TradeID != 1 ||
		trade.TrdMatchID != 1 ||
		trade.MakerExecID != 1 ||
		trade.TakerExecID != 2 ||
		trade.MakerOrderID != makerOrderID ||
		trade.TakerOrderID != takerOrderID {
		t.Fatalf("unexpected decorated trade: %+v", trade)
	}
}

func TestEngineJournalsClientOrderLifecycle(t *testing.T) {
	ctx := context.Background()
	wasmPath := filepath.Join("..", "..", "prediction_engine.wasm")
	journalDir := t.TempDir()
	t.Setenv(JournalDirEnv, journalDir)

	engine, err := Start(ctx, wasmPath, nil)
	if err != nil {
		t.Fatal(err)
	}

	makerOrderID, code, err := engine.PlaceClientOrder(ctx, 1, "maker-journal", 50_000, 10, SideSell, BinarySideYes, OrderTypeGTC)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("maker order failed: %d", code)
	}

	takerOrderID, code, err := engine.PlaceClientOrder(ctx, 2, "taker-journal", 50_000, 10, SideBuy, BinarySideYes, OrderTypeIOC)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("taker order failed: %d", code)
	}

	if err := engine.Close(ctx); err != nil {
		t.Fatal(err)
	}

	var records []journal.Record
	if err := journal.Replay(journalDir, journal.Position{}, func(record journal.Record, pos journal.Position) error {
		records = append(records, record)
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if len(records) != 3 {
		t.Fatalf("expected 3 journal records, got %d: %+v", len(records), records)
	}

	if records[0].Type != journal.RecordPlaceOrder ||
		records[0].OrderID != makerOrderID ||
		records[0].UserID != 1 ||
		records[0].ClOrdID != "maker-journal" ||
		records[0].Side != "SELL" ||
		records[0].BinarySide != "YES" ||
		records[0].OrderType != "GTC" {
		t.Fatalf("unexpected maker journal record: %+v", records[0])
	}

	if records[1].Type != journal.RecordPlaceOrder ||
		records[1].OrderID != takerOrderID ||
		records[1].UserID != 2 ||
		records[1].ClOrdID != "taker-journal" ||
		records[1].Side != "BUY" ||
		records[1].OrderType != "IOC" {
		t.Fatalf("unexpected taker journal record: %+v", records[1])
	}

	if records[2].Type != journal.RecordTrade ||
		records[2].TradeID != 1 ||
		records[2].TrdMatchID != 1 ||
		records[2].MakerExecID != 1 ||
		records[2].TakerExecID != 2 ||
		records[2].MakerOrderID != makerOrderID ||
		records[2].TakerOrderID != takerOrderID ||
		records[2].Price != 50_000 ||
		records[2].Size != 10 {
		t.Fatalf("unexpected trade journal record: %+v", records[2])
	}
}
