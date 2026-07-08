package main

PriceLevel :: struct {
	price:      i64,
	orders:     DoublyLL,
	oid_ll_idx: map[u64]^Node,
	volume:     u64,
	active:     bool,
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

	if pl.oid_ll_idx == nil {
		pl.oid_ll_idx = make(map[u64]^Node, 0)
	}
}

deactivate_price_level :: proc(pl: ^PriceLevel) {
	pl.active = false
	pl.volume = 0
	pl.orders = DoublyLL{}
}

add_order :: proc(pl: ^PriceLevel, id: u64, user: u64, size: u64, side: BOOK_SIDE) {
	order := new_order(id, pl.price, user, size, side)
	idx := append_node(&pl.orders, order)
	pl.oid_ll_idx[order.id] = idx
	pl.volume += size
}

cancel_order :: proc(pl: ^PriceLevel, oid: u64) -> bool {
	node, exists := pl.oid_ll_idx[oid]
	if !exists {
		return false
	}

	if node.order.size > pl.volume {
		pl.volume = 0
	} else {
		pl.volume -= node.order.size
	}

	delete_node(&pl.orders, node)

	delete_key(&pl.oid_ll_idx, oid)
	return true
}
