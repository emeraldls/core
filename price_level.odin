package main

PriceLevel :: struct {
	price:      i64,
	orders:     ^DoublyLL,
	oid_ll_idx: map[u64]^Node,
	volume:     u64,
}

reduce_volume :: proc(pl: ^PriceLevel, amount: u64) {
	if amount > pl.volume {
		pl.volume = 0
		return
	}

	pl.volume -= amount
}

new_price_level :: proc(price: i64) -> ^PriceLevel {
	pl := new(PriceLevel)
	pl.orders = new_d_linked_list()
	pl.price = price
	pl.oid_ll_idx = make(map[u64]^Node, 0)
	pl.volume = 0

	return pl
}

add_order :: proc(pl: ^PriceLevel, id: u64, user: int, size: u64, side: BOOK_SIDE) {
	order := new_order(id, pl.price, user, size, side)
	idx := append_node(pl.orders, order)
	pl.oid_ll_idx[order.id] = idx
	pl.volume += size
}

cancel_order :: proc(pl: ^PriceLevel, oid: u64) -> bool {
	node, exists := pl.oid_ll_idx[oid]
	if !exists {
		return false
	}

	delete_node(pl.orders, node)

	delete_key(&pl.oid_ll_idx, oid)
	return true
}
