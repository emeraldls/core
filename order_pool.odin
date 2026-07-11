package main

OrderIndexState :: enum {
	EMPTY,
	FULL,
	DELETED,
}

OrderIndexEntry :: struct {
	id:    u64,
	node:  ^Node,
	state: OrderIndexState,
}

order_index_hash :: #force_inline proc(id: u64) -> int {
	return int(id & u64(ORDER_INDEX_CAPACITY - 1))
}

order_index_get :: proc(lob: ^LOB, id: u64) -> (^Node, bool) #no_bounds_check {
	idx := order_index_hash(id)

	for probe := 0; probe < ORDER_INDEX_CAPACITY; probe += 1 {
		entry := &lob.order_index[idx]
		switch entry.state {
		case .EMPTY:
			return nil, false
		case .FULL:
			if entry.id == id {
				return entry.node, true
			}
		case .DELETED:
		}

		idx = (idx + 1) % ORDER_INDEX_CAPACITY
	}

	return nil, false
}

order_index_put :: proc(lob: ^LOB, id: u64, node: ^Node) -> bool #no_bounds_check {
	idx := order_index_hash(id)
	first_deleted := -1

	for probe := 0; probe < ORDER_INDEX_CAPACITY; probe += 1 {
		entry := &lob.order_index[idx]
		switch entry.state {
		case .EMPTY:
			if first_deleted >= 0 {
				entry = &lob.order_index[first_deleted]
			}

			entry.id = id
			entry.node = node
			entry.state = .FULL
			return true
		case .FULL:
			if entry.id == id {
				return false
			}
		case .DELETED:
			if first_deleted < 0 {
				first_deleted = idx
			}
		}

		idx = (idx + 1) % ORDER_INDEX_CAPACITY
	}

	if first_deleted >= 0 {
		entry := &lob.order_index[first_deleted]
		entry.id = id
		entry.node = node
		entry.state = .FULL
		return true
	}

	return false
}

order_index_delete :: proc(lob: ^LOB, id: u64) -> bool #no_bounds_check {
	idx := order_index_hash(id)

	for probe := 0; probe < ORDER_INDEX_CAPACITY; probe += 1 {
		entry := &lob.order_index[idx]
		switch entry.state {
		case .EMPTY:
			return false
		case .FULL:
			if entry.id == id {
				entry.node = nil
				entry.state = .DELETED
				return true
			}
		case .DELETED:
		}

		idx = (idx + 1) % ORDER_INDEX_CAPACITY
	}

	return false
}

alloc_order_node :: proc(lob: ^LOB, order: Order, level: ^PriceLevel) -> ^Node #no_bounds_check {
	idx := 0
	if lob.free_node_count > 0 {
		lob.free_node_count -= 1
		idx = lob.free_node_indices[lob.free_node_count]
	} else {
		if lob.next_node_idx >= MAX_RESTING_ORDERS {
			return nil
		}

		idx = lob.next_node_idx
		lob.next_node_idx += 1
	}

	node := &lob.nodes[idx]
	node.order = order
	node.level = level
	node.pool_idx = idx
	node.prev = nil
	node.next = nil
	return node
}

release_order_node :: proc(lob: ^LOB, node: ^Node) #no_bounds_check {
	if node == nil {
		return
	}

	idx := node.pool_idx
	node.order = Order{}
	node.level = nil
	node.prev = nil
	node.next = nil

	if lob.free_node_count < MAX_RESTING_ORDERS {
		lob.free_node_indices[lob.free_node_count] = idx
		lob.free_node_count += 1
	}
}
