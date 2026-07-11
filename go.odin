package main

import "base:runtime"

ENGINE_OK :: i32(0)
ENGINE_ERR_INVALID_ORDER_SIZE :: i32(1)
ENGINE_ERR_INVALID_ORDER_PRICE :: i32(2)
ENGINE_ERR_INVALID_ORDER_SIDE :: i32(3)
ENGINE_ERR_DUPLICATE_ORDER_ID :: i32(4)
ENGINE_ERR_ORDER_BOOK_FULL :: i32(5)
ENGINE_ERR_ORDER_NOT_FOUND :: i32(6)
ENGINE_ERR_BOOK_NOT_FOUND :: i32(7)
ENGINE_ERR_DUPLICATE_BOOK_ID :: i32(8)
ENGINE_ERR_INVALID_BOOK_ID :: i32(9)

TradeEvent :: struct {
	book_id:    u64,
	price:      i64,
	size:       u64,
	maker_user: u64,
	taker_user: u64,
	maker_oid:  u64,
	taker_oid:  u64,
}

engine_books: ^OB_Manager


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
	if engine_books == nil {
		engine_books = new_ob_manager()
		return
	}

	reset_books(engine_books)
}

@(export)
engine_reset :: proc "c" () {
	context = runtime.default_context()
	if engine_books == nil {
		engine_books = new_ob_manager()
		return
	}

	reset_books(engine_books)
}

@(export)
engine_create_book :: proc "c" (book_id: u64) -> i32 {
	context = runtime.default_context()

	if book_id == 0 {
		return ENGINE_ERR_INVALID_BOOK_ID
	}

	if engine_books == nil {
		engine_books = new_ob_manager()
	}

	if !create_book(engine_books, book_id) {
		return ENGINE_ERR_DUPLICATE_BOOK_ID
	}

	return ENGINE_OK
}

@(export)
engine_place_order :: proc "c" (
	book_id: u64,
	id: u64,
	user: u64,
	price: i64,
	size: u64,
	side: i32,
	binary_side: i32,
	order_type: i32,
) -> i32 {
	context = runtime.default_context()

	if engine_books == nil {
		return ENGINE_ERR_BOOK_NOT_FOUND
	}

	lob := book_at(engine_books, book_id)
	if lob == nil {
		return ENGINE_ERR_BOOK_NOT_FOUND
	}

	err := place_order(
		lob,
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
engine_cancel_order :: proc "c" (book_id: u64, id: u64) -> i32 {
	context = runtime.default_context()

	if engine_books == nil {
		return ENGINE_ERR_BOOK_NOT_FOUND
	}

	lob := book_at(engine_books, book_id)
	if lob == nil {
		return ENGINE_ERR_BOOK_NOT_FOUND
	}

	if cancel_order(lob, id) {
		return ENGINE_OK
	}

	return ENGINE_ERR_ORDER_NOT_FOUND
}

@(export)
engine_trade_event_size :: proc "c" () -> i32 {
	return i32(size_of(TradeEvent))
}
