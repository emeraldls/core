#+build windows, linux, darwin

package main

import "core:testing"

@(test)
test_engine_emits_fixed_trade_events_to_go :: proc(t: ^testing.T) {
	test_trade_event_count = 0
	test_last_trade_event = TradeEvent{}

	engine_init()
	err := engine_create_book(1)
	testing.expect_value(t, err, ENGINE_OK)

	err = engine_place_order(1, 1, 1, 50_000, 10, 1, 0, 1)
	testing.expect_value(t, err, ENGINE_OK)
	testing.expect_value(t, test_trade_event_count, 0)

	err = engine_place_order(1, 2, 2, 50_000, 10, 0, 0, 0)
	testing.expect_value(t, err, ENGINE_OK)
	testing.expect_value(t, test_trade_event_count, 1)
	testing.expect_value(t, engine_trade_event_size(), i32(size_of(TradeEvent)))

	testing.expect_value(t, test_last_trade_event.book_id, u64(1))
	testing.expect_value(t, test_last_trade_event.price, i64(50_000))
	testing.expect_value(t, test_last_trade_event.size, u64(10))
	testing.expect_value(t, test_last_trade_event.maker_user, u64(1))
	testing.expect_value(t, test_last_trade_event.taker_user, u64(2))
	testing.expect_value(t, test_last_trade_event.maker_oid, u64(1))
	testing.expect_value(t, test_last_trade_event.taker_oid, u64(2))
}
