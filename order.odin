package main

import "core:testing"

Order :: struct {
	price: i64,
	size:  u64,
	user:  int,
	id:    u64,
	side:  BOOK_SIDE,
}

new_order :: proc(id: u64, price: i64, user: int, size: u64, side: BOOK_SIDE) -> Order {
	return Order {
		id = id,
		price = price,
		size = size,
		user = user,
		side = side,
	}
}

NormalizedOrder :: struct {
	side:  BOOK_SIDE,
	price: i64,
	size:  u64,
	user:  int,
	id:    u64,
}

PRICE_SCALE :: i64(100000) // 1.0
PRICE_LEVEL_COUNT :: 100000
MIN_PRICE :: i64(1)
MAX_PRICE :: i64(PRICE_SCALE - 1)

ORDER_ERROR :: enum {
	INVALID_ORDER_SIZE,
	INVALID_ORDER_PRICE,
	INVALID_ORDER_SIDE,
}

/*
    if a user says buy NO @ 60c, it's automatically yes @ 40c

    if type == NO {
        yes = 1-no
    }
*/

normalize_order :: proc(
	order: Order,
	binary_side: BINARY_SIDE,
) -> (
	NormalizedOrder,
	ORDER_ERROR,
) {
	if order.price < MIN_PRICE || order.price > MAX_PRICE {
		return {}, .INVALID_ORDER_PRICE
	}

	switch binary_side {
	case .YES:
		return NormalizedOrder {
				id = order.id,
				user = order.user,
				price = order.price,
				size = order.size,
				side = order.side,
			},
			nil

	case .NO:
		yes_price := PRICE_SCALE - order.price

		switch order.side {
		case .BUY:
			return NormalizedOrder {
					id = order.id,
					user = order.user,
					price = yes_price,
					size = order.size,
					side = .SELL,
				},
				nil

		case .SELL:
			return NormalizedOrder {
					id = order.id,
					user = order.user,
					price = yes_price,
					size = order.size,
					side = .BUY,
				},
				nil
		}
	}

	return {}, .INVALID_ORDER_SIDE
}

@(test)
test_normalize_order :: proc(t: ^testing.T) {}

Trade :: struct {
	price:      i64,
	size:       u64,
	maker_user: int,
	taker_user: int,
	maker_oid:  u64,
	taker_oid:  u64,
}
