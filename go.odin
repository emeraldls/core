package main

import "base:runtime"

ENGINE_OK :: i32(0)
ENGINE_ERR_INVALID_ORDER_SIZE :: i32(1)
ENGINE_ERR_INVALID_ORDER_PRICE :: i32(2)
ENGINE_ERR_INVALID_ORDER_SIDE :: i32(3)
ENGINE_ERR_DUPLICATE_ORDER_ID :: i32(4)
ENGINE_ERR_ORDER_BOOK_FULL :: i32(5)
ENGINE_ERR_ORDER_NOT_FOUND :: i32(6)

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
	case .DUPLICATE_ORDER_ID:
		return ENGINE_ERR_DUPLICATE_ORDER_ID
	case .ORDER_BOOK_FULL:
		return ENGINE_ERR_ORDER_BOOK_FULL
	}

	return ENGINE_ERR_INVALID_ORDER_SIDE
}

@(export)
engine_init :: proc "c" () {
	context = runtime.default_context()
	if engine_lob == nil {
		engine_lob = new_lob()
		return
	}

	reset_lob(engine_lob)
}

@(export)
engine_reset :: proc "c" () {
	context = runtime.default_context()
	if engine_lob == nil {
		engine_lob = new_lob()
		return
	}

	reset_lob(engine_lob)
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
engine_cancel_order :: proc "c" (id: u64) -> i32 {
	context = runtime.default_context()

	if engine_lob == nil {
		return ENGINE_ERR_ORDER_NOT_FOUND
	}

	if cancel_order(engine_lob, id) {
		return ENGINE_OK
	}

	return ENGINE_ERR_ORDER_NOT_FOUND
}

@(export)
engine_trade_event_size :: proc "c" () -> i32 {
	return i32(size_of(TradeEvent))
}
