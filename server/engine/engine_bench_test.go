package engine

import (
	"context"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

const benchmarkOrderSize uint64 = 1

func benchmarkWasmPath() string {
	return filepath.Join("..", "..", "prediction_engine.wasm")
}

func startBenchmarkEngine(b *testing.B, ctx context.Context, onTrade func(TradeEvent)) *Engine {
	b.Helper()

	engine, err := Start(ctx, benchmarkWasmPath(), onTrade)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := engine.Close(ctx); err != nil {
			b.Fatal(err)
		}
	})

	return engine
}

func placeBenchmarkOrder(
	b *testing.B,
	ctx context.Context,
	engine *Engine,
	id uint64,
	user uint64,
	price int64,
	size uint64,
	side Side,
	binarySide BinarySide,
	orderType OrderType,
) {
	b.Helper()

	code, err := engine.PlaceOrder(ctx, id, user, price, size, side, binarySide, orderType)
	if err != nil {
		b.Fatal(err)
	}
	if code != 0 {
		b.Fatalf("place order failed: code=%d id=%d price=%d size=%d", code, id, price, size)
	}
}

func reportOrderThroughput(b *testing.B, orders int, trades uint64) {
	elapsed := b.Elapsed().Seconds()
	ordersPerSecond := float64(orders) / elapsed

	b.ReportMetric(ordersPerSecond, "orders/s")
	if trades > 0 {
		b.ReportMetric(float64(trades)/elapsed, "trades/s")
	}
}

func reportLatencyPercentiles(b *testing.B, samples []int64) {
	if len(samples) == 0 {
		return
	}

	sort.Slice(samples, func(i, j int) bool {
		return samples[i] < samples[j]
	})

	percentile := func(p int) float64 {
		idx := (len(samples)*p + 99) / 100
		if idx <= 0 {
			idx = 1
		}
		if idx > len(samples) {
			idx = len(samples)
		}
		return float64(samples[idx-1])
	}

	b.ReportMetric(percentile(50), "p50-ns")
	b.ReportMetric(percentile(95), "p95-ns")
	b.ReportMetric(percentile(99), "p99-ns")
}

func BenchmarkPlaceRestingLimitOrder(b *testing.B) {
	ctx := context.Background()
	engine := startBenchmarkEngine(b, ctx, nil)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		id := uint64(i + 1)
		price := int64(10_000 + (i % 80_000))
		placeBenchmarkOrder(b, ctx, engine, id, id, price, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeGTC)
	}

	reportOrderThroughput(b, b.N, 0)
}

func BenchmarkPlaceMarketOrderOneFill(b *testing.B) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	for i := 0; i < b.N; i++ {
		id := uint64(i + 1)
		placeBenchmarkOrder(b, ctx, engine, id, 1, 50_000, benchmarkOrderSize, SideSell, BinarySideYes, OrderTypeGTC)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		id := uint64(b.N + i + 1)
		placeBenchmarkOrder(b, ctx, engine, id, 2, 50_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeIOC)
	}

	reportOrderThroughput(b, b.N, trades)
}

func BenchmarkPlaceCrossingLimitOrderOneFill(b *testing.B) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	for i := 0; i < b.N; i++ {
		id := uint64(i + 1)
		placeBenchmarkOrder(b, ctx, engine, id, 1, 45_000, benchmarkOrderSize, SideSell, BinarySideYes, OrderTypeGTC)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		id := uint64(b.N + i + 1)
		placeBenchmarkOrder(b, ctx, engine, id, 2, 45_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeGTC)
	}

	reportOrderThroughput(b, b.N, trades)
}

func BenchmarkMixedOrders70Add30Take(b *testing.B) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	preload := b.N/3 + 1024
	for i := 0; i < preload; i++ {
		id := uint64(i + 1)
		placeBenchmarkOrder(b, ctx, engine, id, 1, 50_000, benchmarkOrderSize, SideSell, BinarySideYes, OrderTypeGTC)
	}

	b.ReportAllocs()
	b.ResetTimer()

	nextID := uint64(preload + 1)
	for i := 0; i < b.N; i++ {
		if i%10 < 7 {
			price := int64(10_000 + (i % 30_000))
			placeBenchmarkOrder(b, ctx, engine, nextID, 2, price, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeGTC)
		} else {
			placeBenchmarkOrder(b, ctx, engine, nextID, 3, 50_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeIOC)
		}
		nextID++
	}

	reportOrderThroughput(b, b.N, trades)
}

func BenchmarkLatencyMarketOrderOneFill(b *testing.B) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	for i := 0; i < b.N; i++ {
		id := uint64(i + 1)
		placeBenchmarkOrder(b, ctx, engine, id, 1, 50_000, benchmarkOrderSize, SideSell, BinarySideYes, OrderTypeGTC)
	}

	samples := make([]int64, b.N)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		id := uint64(b.N + i + 1)
		start := time.Now()
		placeBenchmarkOrder(b, ctx, engine, id, 2, 50_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeIOC)
		samples[i] = time.Since(start).Nanoseconds()
	}

	b.StopTimer()
	reportOrderThroughput(b, b.N, trades)
	reportLatencyPercentiles(b, samples)
}

func BenchmarkLatencyMixedOrders70Add30Take(b *testing.B) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	preload := b.N/3 + 1024
	for i := 0; i < preload; i++ {
		id := uint64(i + 1)
		placeBenchmarkOrder(b, ctx, engine, id, 1, 50_000, benchmarkOrderSize, SideSell, BinarySideYes, OrderTypeGTC)
	}

	samples := make([]int64, b.N)
	b.ReportAllocs()
	b.ResetTimer()

	nextID := uint64(preload + 1)
	for i := 0; i < b.N; i++ {
		start := time.Now()
		if i%10 < 7 {
			price := int64(10_000 + (i % 30_000))
			placeBenchmarkOrder(b, ctx, engine, nextID, 2, price, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeGTC)
		} else {
			placeBenchmarkOrder(b, ctx, engine, nextID, 3, 50_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeIOC)
		}
		samples[i] = time.Since(start).Nanoseconds()
		nextID++
	}

	b.StopTimer()
	reportOrderThroughput(b, b.N, trades)
	reportLatencyPercentiles(b, samples)
}
