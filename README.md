# Core

Core is a low-latency prediction-market matching engine written in Odin, compiled to WebAssembly, and embedded in Go.

It matches YES/NO orders, emits fixed-size trade events across the WASM boundary, assigns execution identifiers in Go, and journals client-facing order flow as append-only NDJSON. The design keeps the hot matching path small while leaving market routing, persistence, and settlement integration at the host boundary.

## Why it stands out

- **Fast inner loop:** fixed-size book storage, pooled order nodes, heap-backed best-price lookup, and no per-operation allocations in the benchmarked paths.
- **Prediction-market semantics:** a NO order is normalized into the equivalent YES-side price and direction before matching.
- **Clear runtime boundary:** Odin owns matching state; Go owns the WASM runtime, identifiers, client-order mapping, callbacks, and journaling.
- **Multiple books:** one WASM instance can route orders across many market books.
- **Operational trail:** client order and trade records are written to a replayable NDJSON journal.

## Architecture

```text
                         Go host
  client order ──▶ Engine ──▶ wazero ──▶ WASM exports
      │              │                         │
      │              ├─ client/order IDs       │
      │              ├─ market → book routing  │
      │              └─ NDJSON journal         ▼
      │                                  Odin matching core
      │                                  ├─ book manager
      │                                  ├─ price levels
      │                                  ├─ bid/ask heaps
      │                                  ├─ FIFO order queues
      │                                  └─ order index
      │                                         │
      └──────────── trade callback ◀────────────┘
```

### Odin matching core

The core is split across the root `.odin` files:

- `ob_manager.odin` routes book IDs to `LOB` instances and caches the last accessed book.
- `ob.odin` validates, normalizes, matches, and rests orders.
- `heap.odin` stores active ask levels in a min-heap and bid levels in a max-heap.
- `double_linked_list.odin` keeps FIFO order within each price level.
- `order_pool.odin` reuses a fixed pool of resting-order nodes and maintains an open-addressed order index.
- `price_level.odin` tracks level volume and handles insertion and cancellation.

Each book owns fixed-size price-level storage (`PRICE_LEVEL_COUNT = 100,000`), a node pool (`2^18` resting orders), and an order index with twice the node capacity. Prices use integer fixed-point units: `50_000` represents `0.50`, with valid prices from `1` through `99_999`.

### Go host and persistence

`server/engine/engine.go` embeds the generated module with [wazero](https://github.com/tetratelabs/wazero). The host:

1. Instantiates WASI and the `env` callback module.
2. Calls the exported `engine_*` functions through a reused eight-word call stack.
3. Reads the 56-byte little-endian trade payload from WASM memory.
4. Adds `TradeID`, `TrdMatchID`, `MakerExecID`, and `TakerExecID` using the ID generator.
5. Delivers the decorated event to `OnTrade` and/or the journal.

`server/journal` writes `create_book`, `place_order`, `cancel_order`, and `trade` records as append-only NDJSON. It also supports replay from a file/byte offset and tailing new records.

The Solidity contract in `smart-contract/src/PredictionMarket.sol` is a separate settlement surface for markets, outcome tokens, redemption, and batch settlement. It is not called directly by the current Go engine.

## Odin → WASM → Go execution path

The path for a client order is:

```text
PlaceClientOrder
  └─ Go maps market ID + client order ID to numeric IDs
     └─ wazero calls engine_place_order(book, order, user, price, size, ...)
        └─ Odin place_order
           ├─ validate size and price
           ├─ normalize YES/NO into the internal YES book
           ├─ scan the best opposing price
           ├─ match FIFO orders and emit TradeEvent for each fill
           └─ rest any GTC remainder; discard any IOC remainder
              └─ imported go_handle_trade_executed(ptr, 56)
                 └─ Go decodes WASM memory, adds execution IDs,
                    journals the fill, and invokes OnTrade
```

The boundary is deliberately narrow. Odin exports `engine_init`, `engine_reset`, `engine_create_book`, `engine_place_order`, `engine_cancel_order`, and `engine_trade_event_size`. Go imports one callback, `go_handle_trade_executed`, so the core never depends on Go data structures.

## Matching algorithm

Core uses one internal YES book for each market:

1. **Normalize the order.** YES orders keep their price and direction. A NO order at price `p` becomes a YES order at `100_000 - p`; BUY NO becomes SELL YES, and SELL NO becomes BUY YES.
2. **Find the opposite best level.** BUY orders inspect the minimum ask; SELL orders inspect the maximum bid.
3. **Apply price crossing.** A GTC BUY crosses while `best ask <= limit`; a GTC SELL crosses while `best bid >= limit`. IOC orders use the same match rules without a resting remainder.
4. **Match FIFO.** At the best price, the head order supplies `min(incoming size, resting size)`. The level volume and both order sizes are reduced together.
5. **Remove completed state.** Filled orders leave the hash index and node pool. When a matched level reaches zero volume, it is deactivated and removed from the heap. A partially filled incoming GTC order is appended to its price level.

The order index gives expected O(1) lookup and cancellation with linear probing. Adding a new price level or removing an empty best level costs O(log L), where `L` is the number of active levels. Matching itself is O(F) across `F` filled resting orders, plus heap maintenance when levels are added or exhausted.

The matching implementation currently has executable GTC and IOC paths. `ALO` is defined in the shared order-type enum as an extension point, but does not yet have a matching branch.

## Benchmark results

Fresh run on **5 December 2026**:

- Apple M1 Pro, macOS, `darwin/arm64`
- Go `1.26.4`
- Odin `dev-2025-11:1fb95dade`
- WASM rebuilt from the current checkout
- `-benchtime=1s`, `-count=1`, `-benchmem`
- Setup, preload, and reset work is excluded from the timed sections

| Benchmark | Throughput | Time/op | Allocs/op |
| --- | ---: | ---: | ---: |
| Resting GTC limit order | 5,104,673 orders/s | 195.9 ns | 0 |
| IOC market order, one fill | 3,721,600 orders/s | 268.7 ns | 0 |
| Crossing GTC limit order, one fill | 3,528,587 orders/s | 283.4 ns | 0 |
| Mixed workload, 70% add / 30% take | 4,855,622 orders/s | 205.9 ns | 0 |

These numbers include the Go-to-WASM call. Fill benchmarks also include the Go callback and event decoration; they call `PlaceOrder` directly, so client-order journaling and synchronous journal I/O are not part of the measured hot path.

Reproduce the run:

```sh
make build-wasm
cd server
GOCACHE=/tmp/core-go-build go test ./engine -run '^$' -bench '^Benchmark' -benchmem -benchtime=1s -count=1
```

## Build and test

Build the WASM module:

```sh
make build-wasm
```

Run Odin tests:

```sh
odin test . -o:speed
```

Run Go tests:

```sh
cd server
GOCACHE=/tmp/core-go-build go test ./...
```

The Go tests expect `prediction_engine.wasm` at the repository root. `make build-wasm` creates it from the Odin sources.

## Repository map

```text
.
├── *.odin                         Matching core and WASM exports
├── Makefile                       WASI build command
├── server/engine                  Go host, IDs, adapter, and benchmarks
├── server/journal                 NDJSON writer, replay, and tailer
└── smart-contract                 Solidity market and settlement prototype
```

## Identifier reference

Book, order, trade, and execution identifiers follow the FIX naming model. See [FIX tag 37: OrderID](https://www.onixs.biz/fix-dictionary/4.4/tagnum_37.html) for the original order identifier reference.
