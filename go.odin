package main

import "base:runtime"

ENGINE_OK :: i32(0)
ENGINE_ERR_INVALID_ORDER_SIZE :: i32(1)
ENGINE_ERR_INVALID_ORDER_PRICE :: i32(2)
ENGINE_ERR_INVALID_ORDER_SIDE :: i32(3)

TradeEvent :: struct {
	price:      i64,
	size:       u64,
	maker_user: u64,
	taker_user: u64,
	maker_oid:  u64,
	taker_oid:  u64,
}

engine_lob: ^LOB

engine_emit_trade :: proc(trade: Trade) {
	event := TradeEvent {
		price      = trade.price,
		size       = trade.size,
		maker_user = trade.maker_user,
		taker_user = trade.taker_user,
		maker_oid  = trade.maker_oid,
		taker_oid  = trade.taker_oid,
	}

	go_handle_trade_executed(rawptr(&event), size_of(TradeEvent))
}

engine_error_code :: proc(err: ORDER_ERROR) -> i32 {
	if err == nil {
		return ENGINE_OK
	}

	switch err {
	case .INVALID_ORDER_SIZE:
		return ENGINE_ERR_INVALID_ORDER_SIZE
	case .INVALID_ORDER_PRICE:
		return ENGINE_ERR_INVALID_ORDER_PRICE
	case .INVALID_ORDER_SIDE:
		return ENGINE_ERR_INVALID_ORDER_SIDE
	}

	return ENGINE_ERR_INVALID_ORDER_SIDE
}

@(export)
engine_init :: proc "c" () {
	context = runtime.default_context()
	engine_lob = new_lob()
}

@(export)
engine_place_order :: proc "c" (
	id: u64,
	user: u64,
	price: i64,
	size: u64,
	side: i32,
	binary_side: i32,
	order_type: i32,
) -> i32 {
	context = runtime.default_context()

	err := place_order(
		engine_lob,
		id,
		user,
		price,
		size,
		BOOK_SIDE(side),
		BINARY_SIDE(binary_side),
		ORDER_TYPE(order_type),
	)
	if err != nil {
		return engine_error_code(err)
	}

	return ENGINE_OK
}

@(export)
engine_trade_event_size :: proc "c" () -> i32 {
	return i32(size_of(TradeEvent))
}
