#+build windows, linux, darwin

package main

import "core:testing"

@(test)
test_market_order_executes :: proc(t: ^testing.T) {
	lob := new_lob()
	defer free(lob)
	place_order(lob, 1, 1, 50_000, 10, .SELL, .YES, .GTC)
	ask_level := ask_level_at(lob, 50_000)

	place_order(lob, 2, 2, 50_000, 10, .BUY, .YES, .IOC)

	testing.expect_value(t, ask_level.volume, u64(0))
	testing.expect_value(t, ask_level.orders.length, 0)

	bid_level := bid_level_at(lob, 50_000)
	testing.expect(t, !bid_level.active, "market order should not rest on the bid book")
}

@(test)
test_limit_order_rests :: proc(t: ^testing.T) {
	lob := new_lob()
	defer free(lob)

	place_order(lob, 1, 2, 40_000, 7, .BUY, .YES, .GTC)

	bid_level := bid_level_at(lob, 40_000)
	testing.expect(t, bid_level.active, "limit order should rest when it does not cross")

	testing.expect_value(t, bid_level.price, i64(40_000))
	testing.expect_value(t, bid_level.volume, u64(7))
	testing.expect_value(t, bid_level.orders.length, 1)
}

@(test)
test_limit_order_executes_when_prices_hit :: proc(t: ^testing.T) {
	lob := new_lob()
	defer free(lob)
	place_order(lob, 1, 1, 45_000, 6, .SELL, .YES, .GTC)
	ask_level := ask_level_at(lob, 45_000)

	place_order(lob, 2, 2, 45_000, 6, .BUY, .YES, .GTC)

	testing.expect_value(t, ask_level.volume, u64(0))
	testing.expect_value(t, ask_level.orders.length, 0)

	bid_level := bid_level_at(lob, 45_000)
	testing.expect(t, !bid_level.active, "filled limit order should not rest")
}

@(test)
test_cancel_order_removes_resting_order :: proc(t: ^testing.T) {
	lob := new_lob()
	defer free(lob)

	place_order(lob, 1, 1, 50_000, 10, .SELL, .YES, .GTC)

	cancelled := cancel_order(lob, 1)
	testing.expect(t, cancelled, "cancel should find resting order")

	ask_level := ask_level_at(lob, 50_000)
	testing.expect_value(t, ask_level.volume, u64(0))
	testing.expect_value(t, ask_level.orders.length, 0)

	_, exists := order_index_get(lob, 1)
	testing.expect(t, !exists, "cancelled order should be removed from index")
}
