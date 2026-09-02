package engine

import (
	"context"
	"path/filepath"
	"sort"
	"testing"
	// "time" // Used by commented latency benchmarks below.
)

const (
	benchmarkOrderSize      = 1
	benchmarkBookResetEvery = 200_000
	benchmarkWalkBasePrice  = 10_000
	benchmarkWalkPriceSpan  = 80_000
	benchmarkMarketID       = "benchmark-market"
)

func benchmarkWasmPath() string {
	return filepath.Join("..", "..", "prediction_engine.wasm")
}

func startBenchmarkEngine(b *testing.B, ctx context.Context, onTrade func(TradeEvent)) *Engine {
	b.Helper()
	b.Setenv(JournalDirEnv, b.TempDir())

	engine, err := Start(ctx, benchmarkWasmPath(), onTrade)
	if err != nil {
		b.Fatal(err)
	}
	if bookID, code, err := engine.CreateBook(ctx, benchmarkMarketID); err != nil {
		b.Fatal(err)
	} else if code != 0 {
		b.Fatalf("create benchmark book failed: %d", code)
	} else if bookID != 1 {
		b.Fatalf("unexpected benchmark book id: got %d want 1", bookID)
	}
	b.Cleanup(func() {
		if err := engine.Close(ctx); err != nil {
			b.Fatal(err)
		}
	})

	return engine
}

func resetBenchmarkEngine(b *testing.B, ctx context.Context, engine *Engine) {
	b.Helper()

	if err := engine.Reset(ctx); err != nil {
		b.Fatal(err)
	}
}

func benchmarkChunkSize(remaining int) int {
	if remaining < benchmarkBookResetEvery {
		return remaining
	}
	return benchmarkBookResetEvery
}

func benchmarkChunkIterations(remaining int, restingOrdersPerIteration int) int {
	if restingOrdersPerIteration <= 0 {
		return 0
	}

	limit := benchmarkBookResetEvery / restingOrdersPerIteration
	if limit < 1 {
		limit = 1
	}
	if remaining < limit {
		return remaining
	}
	return limit
}

func benchmarkWalkChunkIterations(remaining int, levels int) int {
	chunk := benchmarkChunkIterations(remaining, levels)
	priceLimit := benchmarkWalkPriceSpan / levels
	if priceLimit < 1 {
		priceLimit = 1
	}
	if chunk > priceLimit {
		chunk = priceLimit
	}
	return chunk
}

func preloadBenchmarkSells(
	b *testing.B,
	ctx context.Context,
	engine *Engine,
	nextID *uint64,
	count int,
	price int64,
) {
	b.Helper()

	for i := 0; i < count; i++ {
		id := *nextID
		placeBenchmarkOrder(b, ctx, engine, id, 1, price, benchmarkOrderSize, SideSell, BinarySideYes, OrderTypeGTC)
		*nextID = id + 1
	}
}

func preloadBenchmarkWalkSells(
	b *testing.B,
	ctx context.Context,
	engine *Engine,
	nextID *uint64,
	iterations int,
	levels int,
) {
	b.Helper()

	for i := 0; i < iterations; i++ {
		for level := 0; level < levels; level++ {
			id := *nextID
			price := int64(benchmarkWalkBasePrice + i*levels + level)
			placeBenchmarkOrder(b, ctx, engine, id, 1, price, benchmarkOrderSize, SideSell, BinarySideYes, OrderTypeGTC)
			*nextID = id + 1
		}
	}
}

func cancelBenchmarkOrder(b *testing.B, ctx context.Context, engine *Engine, id uint64) {
	b.Helper()

	code, err := engine.CancelOrder(ctx, 1, id)
	if err != nil {
		b.Fatal(err)
	}
	if code != 0 {
		b.Fatalf("cancel order failed: code=%d id=%d", code, id)
	}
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

	code, err := engine.PlaceOrder(ctx, 1, id, user, price, size, side, binarySide, orderType)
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
	// if trades > 0 {
	// 	b.ReportMetric(float64(trades)/elapsed, "trades/s")
	// }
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

	nextID := uint64(1)
	liveResting := 0
	for i := 0; i < b.N; i++ {
		if liveResting >= benchmarkBookResetEvery {
			b.StopTimer()
			resetBenchmarkEngine(b, ctx, engine)
			liveResting = 0
			b.StartTimer()
		}

		id := nextID
		nextID++
		price := int64(10_000 + (i % 80_000))
		placeBenchmarkOrder(b, ctx, engine, id, id, price, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeGTC)
		liveResting++
	}

	reportOrderThroughput(b, b.N, 0)
}

func BenchmarkPlaceMarketOrderOneFill(b *testing.B) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	nextID := uint64(1)
	restingAvailable := benchmarkChunkSize(b.N)
	preloadBenchmarkSells(b, ctx, engine, &nextID, restingAvailable, 50_000)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if restingAvailable == 0 {
			b.StopTimer()
			resetBenchmarkEngine(b, ctx, engine)
			restingAvailable = benchmarkChunkSize(b.N - i)
			preloadBenchmarkSells(b, ctx, engine, &nextID, restingAvailable, 50_000)
			b.StartTimer()
		}

		id := nextID
		nextID++
		placeBenchmarkOrder(b, ctx, engine, id, 2, 50_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeIOC)
		restingAvailable--
	}

	reportOrderThroughput(b, b.N, trades)
}

func BenchmarkPlaceCrossingLimitOrderOneFill(b *testing.B) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	nextID := uint64(1)
	restingAvailable := benchmarkChunkSize(b.N)
	preloadBenchmarkSells(b, ctx, engine, &nextID, restingAvailable, 45_000)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if restingAvailable == 0 {
			b.StopTimer()
			resetBenchmarkEngine(b, ctx, engine)
			restingAvailable = benchmarkChunkSize(b.N - i)
			preloadBenchmarkSells(b, ctx, engine, &nextID, restingAvailable, 45_000)
			b.StartTimer()
		}

		id := nextID
		nextID++
		placeBenchmarkOrder(b, ctx, engine, id, 2, 45_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeGTC)
		restingAvailable--
	}

	reportOrderThroughput(b, b.N, trades)
}

func benchmarkMarketOrderFillsSamePrice(b *testing.B, fillCount int) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	nextID := uint64(1)
	iterationsAvailable := benchmarkChunkIterations(b.N, fillCount)
	preloadBenchmarkSells(b, ctx, engine, &nextID, iterationsAvailable*fillCount, 50_000)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if iterationsAvailable == 0 {
			b.StopTimer()
			resetBenchmarkEngine(b, ctx, engine)
			iterationsAvailable = benchmarkChunkIterations(b.N-i, fillCount)
			preloadBenchmarkSells(b, ctx, engine, &nextID, iterationsAvailable*fillCount, 50_000)
			b.StartTimer()
		}

		id := nextID
		nextID++
		placeBenchmarkOrder(b, ctx, engine, id, 2, 50_000, uint64(fillCount), SideBuy, BinarySideYes, OrderTypeIOC)
		iterationsAvailable--
	}

	reportOrderThroughput(b, b.N, trades)
}

// func BenchmarkMarketOrderFills10RestingOrdersSamePrice(b *testing.B) {
// 	benchmarkMarketOrderFillsSamePrice(b, 10)
// }
//
// func BenchmarkMarketOrderFills100RestingOrdersSamePrice(b *testing.B) {
// 	benchmarkMarketOrderFillsSamePrice(b, 100)
// }

func benchmarkMarketOrderWalksPriceLevels(b *testing.B, levels int) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	nextID := uint64(1)
	iterationsAvailable := benchmarkWalkChunkIterations(b.N, levels)
	preloadBenchmarkWalkSells(b, ctx, engine, &nextID, iterationsAvailable, levels)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if iterationsAvailable == 0 {
			b.StopTimer()
			resetBenchmarkEngine(b, ctx, engine)
			iterationsAvailable = benchmarkWalkChunkIterations(b.N-i, levels)
			preloadBenchmarkWalkSells(b, ctx, engine, &nextID, iterationsAvailable, levels)
			b.StartTimer()
		}

		id := nextID
		nextID++
		placeBenchmarkOrder(b, ctx, engine, id, 2, 99_999, uint64(levels), SideBuy, BinarySideYes, OrderTypeIOC)
		iterationsAvailable--
	}

	reportOrderThroughput(b, b.N, trades)
}

// func BenchmarkMarketOrderWalks10PriceLevels(b *testing.B) {
// 	benchmarkMarketOrderWalksPriceLevels(b, 10)
// }
//
// func BenchmarkMarketOrderWalks100PriceLevels(b *testing.B) {
// 	benchmarkMarketOrderWalksPriceLevels(b, 100)
// }

func BenchmarkMixedOrders70Add30Take(b *testing.B) {
	ctx := context.Background()
	var trades uint64
	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
		trades++
	})

	nextID := uint64(1)
	chunkOrders := benchmarkChunkSize(b.N)
	preloadBenchmarkSells(b, ctx, engine, &nextID, chunkOrders/3+1024, 50_000)

	b.ReportAllocs()
	b.ResetTimer()

	ordersInChunk := 0
	for i := 0; i < b.N; i++ {
		if ordersInChunk >= benchmarkBookResetEvery {
			b.StopTimer()
			resetBenchmarkEngine(b, ctx, engine)
			chunkOrders = benchmarkChunkSize(b.N - i)
			preloadBenchmarkSells(b, ctx, engine, &nextID, chunkOrders/3+1024, 50_000)
			ordersInChunk = 0
			b.StartTimer()
		}

		if i%10 < 7 {
			price := int64(10_000 + (i % 30_000))
			placeBenchmarkOrder(b, ctx, engine, nextID, 2, price, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeGTC)
		} else {
			placeBenchmarkOrder(b, ctx, engine, nextID, 3, 50_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeIOC)
		}
		nextID++
		ordersInChunk++
	}

	reportOrderThroughput(b, b.N, trades)
}

type cancelBenchmarkMode uint8

const (
	cancelBenchmarkBest cancelBenchmarkMode = iota
	cancelBenchmarkWorst
	cancelBenchmarkRandom
)

func prepareBenchmarkCancelIDs(ids []uint64, baseID uint64, count int, mode cancelBenchmarkMode) {
	for i := 0; i < count; i++ {
		ids[i] = baseID + uint64(i)
	}

	switch mode {
	case cancelBenchmarkBest:
		return
	case cancelBenchmarkWorst:
		for left, right := 0, count-1; left < right; left, right = left+1, right-1 {
			ids[left], ids[right] = ids[right], ids[left]
		}
	case cancelBenchmarkRandom:
		seed := uint64(0x9e3779b97f4a7c15) ^ uint64(count)
		for i := count - 1; i > 0; i-- {
			seed ^= seed << 13
			seed ^= seed >> 7
			seed ^= seed << 17
			j := int(seed % uint64(i+1))
			ids[i], ids[j] = ids[j], ids[i]
		}
	}
}

func benchmarkCancelOrders(b *testing.B, mode cancelBenchmarkMode) {
	ctx := context.Background()
	engine := startBenchmarkEngine(b, ctx, nil)
	cancelIDs := make([]uint64, benchmarkBookResetEvery)

	nextID := uint64(1)
	chunkSize := benchmarkChunkSize(b.N)
	chunkBaseID := nextID
	preloadBenchmarkSells(b, ctx, engine, &nextID, chunkSize, 50_000)
	prepareBenchmarkCancelIDs(cancelIDs, chunkBaseID, chunkSize, mode)

	b.ReportAllocs()
	b.ResetTimer()

	cancelOffset := 0
	cancelAvailable := chunkSize
	for i := 0; i < b.N; i++ {
		if cancelAvailable == 0 {
			b.StopTimer()
			resetBenchmarkEngine(b, ctx, engine)
			chunkSize = benchmarkChunkSize(b.N - i)
			chunkBaseID = nextID
			preloadBenchmarkSells(b, ctx, engine, &nextID, chunkSize, 50_000)
			prepareBenchmarkCancelIDs(cancelIDs, chunkBaseID, chunkSize, mode)
			cancelOffset = 0
			cancelAvailable = chunkSize
			b.StartTimer()
		}

		cancelBenchmarkOrder(b, ctx, engine, cancelIDs[cancelOffset])
		cancelOffset++
		cancelAvailable--
	}

	reportOrderThroughput(b, b.N, 0)
}

// func BenchmarkCancelBestOrder(b *testing.B) {
// 	benchmarkCancelOrders(b, cancelBenchmarkBest)
// }
//
// func BenchmarkCancelWorstOrder(b *testing.B) {
// 	benchmarkCancelOrders(b, cancelBenchmarkWorst)
// }
//
// func BenchmarkCancelRandomOrderFromLevel(b *testing.B) {
// 	benchmarkCancelOrders(b, cancelBenchmarkRandom)
// }
//
// func BenchmarkLatencyMarketOrderOneFill(b *testing.B) {
// 	ctx := context.Background()
// 	var trades uint64
// 	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
// 		trades++
// 	})
//
// 	nextID := uint64(1)
// 	restingAvailable := benchmarkChunkSize(b.N)
// 	preloadBenchmarkSells(b, ctx, engine, &nextID, restingAvailable, 50_000)
//
// 	samples := make([]int64, b.N)
// 	b.ReportAllocs()
// 	b.ResetTimer()
//
// 	for i := 0; i < b.N; i++ {
// 		if restingAvailable == 0 {
// 			b.StopTimer()
// 			resetBenchmarkEngine(b, ctx, engine)
// 			restingAvailable = benchmarkChunkSize(b.N - i)
// 			preloadBenchmarkSells(b, ctx, engine, &nextID, restingAvailable, 50_000)
// 			b.StartTimer()
// 		}
//
// 		id := nextID
// 		nextID++
// 		start := time.Now()
// 		placeBenchmarkOrder(b, ctx, engine, id, 2, 50_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeIOC)
// 		samples[i] = time.Since(start).Nanoseconds()
// 		restingAvailable--
// 	}
//
// 	b.StopTimer()
// 	reportOrderThroughput(b, b.N, trades)
// 	reportLatencyPercentiles(b, samples)
// }
//
// func BenchmarkLatencyMixedOrders70Add30Take(b *testing.B) {
// 	ctx := context.Background()
// 	var trades uint64
// 	engine := startBenchmarkEngine(b, ctx, func(TradeEvent) {
// 		trades++
// 	})
//
// 	nextID := uint64(1)
// 	chunkOrders := benchmarkChunkSize(b.N)
// 	preloadBenchmarkSells(b, ctx, engine, &nextID, chunkOrders/3+1024, 50_000)
//
// 	samples := make([]int64, b.N)
// 	b.ReportAllocs()
// 	b.ResetTimer()
//
// 	ordersInChunk := 0
// 	for i := 0; i < b.N; i++ {
// 		if ordersInChunk >= benchmarkBookResetEvery {
// 			b.StopTimer()
// 			resetBenchmarkEngine(b, ctx, engine)
// 			chunkOrders = benchmarkChunkSize(b.N - i)
// 			preloadBenchmarkSells(b, ctx, engine, &nextID, chunkOrders/3+1024, 50_000)
// 			ordersInChunk = 0
// 			b.StartTimer()
// 		}
//
// 		start := time.Now()
// 		if i%10 < 7 {
// 			price := int64(10_000 + (i % 30_000))
// 			placeBenchmarkOrder(b, ctx, engine, nextID, 2, price, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeGTC)
// 		} else {
// 			placeBenchmarkOrder(b, ctx, engine, nextID, 3, 50_000, benchmarkOrderSize, SideBuy, BinarySideYes, OrderTypeIOC)
// 		}
// 		samples[i] = time.Since(start).Nanoseconds()
// 		nextID++
// 		ordersInChunk++
// 	}
//
// 	b.StopTimer()
// 	reportOrderThroughput(b, b.N, trades)
// 	reportLatencyPercentiles(b, samples)
// }
