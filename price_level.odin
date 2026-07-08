package main

PriceLevel :: struct {
	price:  i64,
	orders: DoublyLL,
	volume: u64,
	active: bool,
}

reduce_volume :: proc(pl: ^PriceLevel, amount: u64) {
	if amount > pl.volume {
		pl.volume = 0
		return
	}

	pl.volume -= amount
}

init_price_level :: proc(pl: ^PriceLevel, price: i64) {
	pl.price = price
	pl.orders = DoublyLL{}
	pl.volume = 0
	pl.active = true
}

deactivate_price_level :: proc(pl: ^PriceLevel) {
	pl.active = false
	pl.volume = 0
	pl.orders = DoublyLL{}
}

add_order :: proc(lob: ^LOB, pl: ^PriceLevel, id: u64, user: u64, size: u64, side: BOOK_SIDE) -> ORDER_ERROR {
	order := new_order(id, pl.price, user, size, side)
	node := alloc_order_node(lob, order, pl)
	if node == nil {
		return .ORDER_BOOK_FULL
	}

	if !order_index_put(lob, order.id, node) {
		release_order_node(lob, node)
		return .DUPLICATE_ORDER_ID
	}

	append_node(&pl.orders, node)
	pl.volume += size
	return nil
}

cancel_order :: proc(lob: ^LOB, oid: u64) -> bool {
	node, exists := order_index_get(lob, oid)
	if !exists {
		return false
	}

	pl := node.level
	if pl == nil {
		return false
	}

	if node.order.size > pl.volume {
		pl.volume = 0
	} else {
		pl.volume -= node.order.size
	}

	detach_node(&pl.orders, node)

	order_index_delete(lob, oid)
	release_order_node(lob, node)
	return true
}
