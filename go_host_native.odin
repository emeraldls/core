#+build windows, linux, darwin

package main

test_trade_event_count: int
test_last_trade_event: TradeEvent

go_handle_trade_executed :: proc(data: rawptr, size: int) {
	if data == nil || size != size_of(TradeEvent) {
		return
	}

	test_last_trade_event = (^TradeEvent)(data)^
	test_trade_event_count += 1
}
