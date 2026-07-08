package main

import "core:testing"

BINARY_SIDE :: enum {
	YES,
	NO,
}

BOOK_SIDE :: enum {
	BUY,
	SELL,
}

ORDER_TYPE :: enum {
	IOC,
	GTC,
	ALO,
}

// a single orderbok handles both YES & No, at each level, the equivalent now in uI is just 1-yes

LOB :: struct {
	ask_levels: [PRICE_LEVEL_COUNT]PriceLevel,
	bid_levels: [PRICE_LEVEL_COUNT]PriceLevel,

	//
	ask:        ^MinHeap,
	bid:        ^MaxHeap,
}

new_lob :: proc() -> ^LOB {
	lob := new(LOB)

	lob.ask = new_min_heap()
	lob.bid = new_max_heap()

	return lob
}

ask_level_at :: proc(lob: ^LOB, price: i64) -> ^PriceLevel {
	return &lob.ask_levels[int(price)]
}

bid_level_at :: proc(lob: ^LOB, price: i64) -> ^PriceLevel {
	return &lob.bid_levels[int(price)]
}

place_order :: proc(
	lob: ^LOB,
	id: u64,
	user: int,
	price: i64,
	size: u64,
	side: BOOK_SIDE,
	binary_side: BINARY_SIDE,
	type: ORDER_TYPE,
) -> ORDER_ERROR {
	if size == 0 {
		return .INVALID_ORDER_SIZE
	}

	main_order := Order {
		id = id,
		price = price,
		size = size,
		user = user,
		side = side,
	}
	order, err := normalize_order(main_order, binary_side)

	if err != nil {
		return err
	}

	#partial switch type {
	case .GTC:
		switch order.side {
		case .BUY:
			for order.size > 0 {
				best_ask := best_ask_level(lob.ask)
				if best_ask == nil {
					break
				}

				if best_ask.volume == 0 {
					deactivate_price_level(best_ask)
					remove_best_ask(lob.ask)
					continue
				}

				if best_ask.price > order.price {
					break
				}

				match_price_level(lob, &order, best_ask)

				if best_ask.volume == 0 {
					deactivate_price_level(best_ask)
					remove_best_ask(lob.ask)
				}
			}

			if order.size > 0 {
				level := bid_level_at(lob, order.price)
				if level.active {
					add_order(level, order.id, order.user, order.size, order.side)
					return nil
				}

				init_price_level(level, order.price)
				add_order(level, order.id, order.user, order.size, order.side)

				add_bid_price(lob.bid, level)
			}

		case .SELL:
			for order.size > 0 {
				best_bid := best_bid_level(lob.bid)
				if best_bid == nil {
					break
				}

				if best_bid.volume == 0 {
					deactivate_price_level(best_bid)
					remove_best_bid(lob.bid)
					continue
				}

				if order.price > best_bid.price {
					break
				}

				match_price_level(lob, &order, best_bid)

				if best_bid.volume == 0 {
					deactivate_price_level(best_bid)
					remove_best_bid(lob.bid)
				}
			}

			if order.size > 0 {
				level := ask_level_at(lob, order.price)
				if level.active {
					add_order(level, order.id, order.user, order.size, order.side)
					return nil
				}

				init_price_level(level, order.price)
				add_order(level, order.id, order.user, order.size, order.side)

				add_ask_price(lob.ask, level)
			}
		}
		break
	case .IOC:
		switch order.side {
		case .BUY:
			for order.size > 0 {
				best_ask := best_ask_level(lob.ask)
				if best_ask == nil {
					return nil
				}

				if best_ask.volume == 0 {
					deactivate_price_level(best_ask)
					remove_best_ask(lob.ask)
					continue
				}

				match_price_level(lob, &order, best_ask)

				if best_ask.volume == 0 {
					deactivate_price_level(best_ask)
					remove_best_ask(lob.ask)
				}
			}
		case .SELL:
			for order.size > 0 {
				best_bid := best_bid_level(lob.bid)
				if best_bid == nil {
					return nil
				}

				if best_bid.volume == 0 {
					deactivate_price_level(best_bid)
					remove_best_bid(lob.bid)
					continue
				}

				match_price_level(lob, &order, best_bid)

				if best_bid.volume == 0 {
					deactivate_price_level(best_bid)
					remove_best_bid(lob.bid)
				}
			}
		}
		break
	}

	return nil
}


match_price_level :: proc(lob: ^LOB, incoming: ^NormalizedOrder, level: ^PriceLevel) {
	for level.volume > 0 && incoming.size > 0 {
		resting_node := level.orders.head
		if resting_node == nil {
			break
		}

		resting := &resting_node.order

		fill_size := min(incoming.size, resting.size)

		maker_user := resting.user
		taker_user := incoming.user

		trade := Trade {
			price      = level.price,
			size       = fill_size,
			maker_user = maker_user,
			taker_user = taker_user,
			maker_oid  = resting.id,
			taker_oid  = incoming.id,
		}

		handle_trade_executed(trade)

		incoming.size -= fill_size
		resting.size -= fill_size
		level.volume -= fill_size

		if resting.size == 0 {
			delete_key(&level.oid_ll_idx, resting.id)
			ll_pop_front(&level.orders)
		}
	}
}

// push to relayer, execution engine
handle_trade_executed :: proc(trade: Trade) {}

@(test)
test_market_order_executes :: proc(t: ^testing.T) {
	lob := new_lob()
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
	place_order(lob, 1, 1, 45_000, 6, .SELL, .YES, .GTC)
	ask_level := ask_level_at(lob, 45_000)

	place_order(lob, 2, 2, 45_000, 6, .BUY, .YES, .GTC)

	testing.expect_value(t, ask_level.volume, u64(0))
	testing.expect_value(t, ask_level.orders.length, 0)

	bid_level := bid_level_at(lob, 45_000)
	testing.expect(t, !bid_level.active, "filled limit order should not rest")
}
