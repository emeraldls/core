package main

import "core:mem"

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
	book_id:           u64,
	ask_levels:        [PRICE_LEVEL_COUNT]PriceLevel,
	bid_levels:        [PRICE_LEVEL_COUNT]PriceLevel,
	ask:               MinHeap,
	bid:               MaxHeap,
	nodes:             [MAX_RESTING_ORDERS]Node,
	next_node_idx:     int,
	free_node_indices: [MAX_RESTING_ORDERS]int,
	free_node_count:   int,
	order_index:       [ORDER_INDEX_CAPACITY]OrderIndexEntry,
}

new_lob :: proc(book_id: u64 = 0) -> ^LOB {
	lob := new(LOB)
	lob.book_id = book_id

	return lob
}

reset_lob :: proc(lob: ^LOB) {
	if lob == nil {
		return
	}

	book_id := lob.book_id
	mem.zero_item(lob)
	lob.book_id = book_id
}

ask_level_at :: #force_inline proc(lob: ^LOB, price: i64) -> ^PriceLevel #no_bounds_check {
	return &lob.ask_levels[int(price)]
}

bid_level_at :: #force_inline proc(lob: ^LOB, price: i64) -> ^PriceLevel #no_bounds_check {
	return &lob.bid_levels[int(price)]
}

place_order :: proc(
	lob: ^LOB,
	id: u64,
	user: u64,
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
		id    = id,
		price = price,
		size  = size,
		user  = user,
		side  = side,
	}
	order, err := normalize_order(main_order, binary_side)

	if err != nil {
		return err
	}

	if _, exists := order_index_get(lob, order.id); exists {
		return .DUPLICATE_ORDER_ID
	}

	#partial switch type {
	case .GTC:
		switch order.side {
		case .BUY:
			for order.size > 0 {
				best_ask := best_ask_level(&lob.ask)
				if best_ask == nil {
					break
				}

				if best_ask.volume == 0 {
					deactivate_price_level(best_ask)
					remove_best_ask(&lob.ask)
					continue
				}

				if best_ask.price > order.price {
					break
				}

				match_price_level(lob, &order, best_ask)

				if best_ask.volume == 0 {
					deactivate_price_level(best_ask)
					remove_best_ask(&lob.ask)
				}
			}

			if order.size > 0 {
				level := bid_level_at(lob, order.price)
				if level.active {
					return add_order(lob, level, order.id, order.user, order.size, order.side)
				}

				init_price_level(level, order.price)
				err := add_order(lob, level, order.id, order.user, order.size, order.side)
				if err != nil {
					deactivate_price_level(level)
					return err
				}

				add_bid_price(&lob.bid, level)
			}

		case .SELL:
			for order.size > 0 {
				best_bid := best_bid_level(&lob.bid)
				if best_bid == nil {
					break
				}

				if best_bid.volume == 0 {
					deactivate_price_level(best_bid)
					remove_best_bid(&lob.bid)
					continue
				}

				if order.price > best_bid.price {
					break
				}

				match_price_level(lob, &order, best_bid)

				if best_bid.volume == 0 {
					deactivate_price_level(best_bid)
					remove_best_bid(&lob.bid)
				}
			}

			if order.size > 0 {
				level := ask_level_at(lob, order.price)
				if level.active {
					return add_order(lob, level, order.id, order.user, order.size, order.side)
				}

				init_price_level(level, order.price)
				err := add_order(lob, level, order.id, order.user, order.size, order.side)
				if err != nil {
					deactivate_price_level(level)
					return err
				}

				add_ask_price(&lob.ask, level)
			}
		}
		break
	case .IOC:
		switch order.side {
		case .BUY:
			for order.size > 0 {
				best_ask := best_ask_level(&lob.ask)
				if best_ask == nil {
					return nil
				}

				if best_ask.volume == 0 {
					deactivate_price_level(best_ask)
					remove_best_ask(&lob.ask)
					continue
				}

				match_price_level(lob, &order, best_ask)

				if best_ask.volume == 0 {
					deactivate_price_level(best_ask)
					remove_best_ask(&lob.ask)
				}
			}
		case .SELL:
			for order.size > 0 {
				best_bid := best_bid_level(&lob.bid)
				if best_bid == nil {
					return nil
				}

				if best_bid.volume == 0 {
					deactivate_price_level(best_bid)
					remove_best_bid(&lob.bid)
					continue
				}

				match_price_level(lob, &order, best_bid)

				if best_bid.volume == 0 {
					deactivate_price_level(best_bid)
					remove_best_bid(&lob.bid)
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

		event := TradeEvent {
			book_id    = lob.book_id,
			price      = level.price,
			size       = fill_size,
			maker_user = maker_user,
			taker_user = taker_user,
			maker_oid  = resting.id,
			taker_oid  = incoming.id,
		}

		handle_trade_executed(&event)

		incoming.size -= fill_size
		resting.size -= fill_size
		level.volume -= fill_size

		if resting.size == 0 {
			order_index_delete(lob, resting.id)
			node := ll_pop_front(&level.orders)
			release_order_node(lob, node)
		}
	}
}

// push to relayer, execution engine
//TODO: think -> should i produce fills for both legs(Buyer & Seller), or i produce matched trade instead
handle_trade_executed :: #force_inline proc(event: ^TradeEvent) {
	go_handle_trade_executed(rawptr(event), size_of(TradeEvent))
}
