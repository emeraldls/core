package main

MinHeap :: struct {
	prices: [PRICE_LEVEL_COUNT]^PriceLevel,
	length: int,
}

add_ask_price :: proc(heap: ^MinHeap, level: ^PriceLevel) #no_bounds_check {
	if heap.length >= PRICE_LEVEL_COUNT {
		return
	}

	i := heap.length
	heap.prices[i] = level
	heap.length += 1

	for i > 0 {
		parent := (i - 1) / 2
		if heap.prices[parent].price <= heap.prices[i].price {
			break
		}

		heap.prices[parent], heap.prices[i] =
			heap.prices[i], heap.prices[parent]

		i = parent
	}
}

best_ask_level :: #force_inline proc(h: ^MinHeap) -> ^PriceLevel #no_bounds_check {
	if h.length == 0 {
		return nil
	}

	return h.prices[0]
}

remove_best_ask :: proc(heap: ^MinHeap) #no_bounds_check {
	if heap.length == 0 {
		return
	}

	max_pricel := heap.prices[heap.length - 1]
	heap.prices[heap.length - 1] = nil
	heap.length -= 1
	if heap.length == 0 {
		return
	}

	heap.prices[0] = max_pricel
	index := 0

	for {
		left := (index * 2) + 1
		right := (index * 2) + 2

		best := index

		if left < heap.length && heap.prices[left].price < heap.prices[best].price {
			best = left
		}

		if right < heap.length && heap.prices[right].price < heap.prices[best].price {
			best = right
		}

		if best == index {
			break
		}

		heap.prices[index], heap.prices[best] = heap.prices[best], heap.prices[index]
		index = best
	}
}

MaxHeap :: struct {
	prices: [PRICE_LEVEL_COUNT]^PriceLevel,
	length: int,
}

add_bid_price :: proc(heap: ^MaxHeap, level: ^PriceLevel) #no_bounds_check {
	if heap.length >= PRICE_LEVEL_COUNT {
		return
	}

	i := heap.length
	heap.prices[i] = level
	heap.length += 1

	for i > 0 {
		parent := (i - 1) / 2
		if heap.prices[parent].price >= heap.prices[i].price {
			break
		}

		heap.prices[parent], heap.prices[i] =
			heap.prices[i], heap.prices[parent]
		i = parent
	}

}

best_bid_level :: #force_inline proc(h: ^MaxHeap) -> ^PriceLevel #no_bounds_check {
	if h.length == 0 {
		return nil
	}

	return h.prices[0]
}

remove_best_bid :: proc(heap: ^MaxHeap) #no_bounds_check {
	if heap.length == 0 {
		return
	}

	lowest_bid := heap.prices[heap.length - 1]
	heap.prices[heap.length - 1] = nil
	heap.length -= 1
	if heap.length == 0 {
		return
	}

	heap.prices[0] = lowest_bid
	idx := 0
	for {
		left := (idx * 2) + 1
		right := (idx * 2) + 2

		biggest := idx

		if left < heap.length && heap.prices[left].price > heap.prices[biggest].price {
			biggest = left
		}

		if right < heap.length && heap.prices[right].price > heap.prices[biggest].price {
			biggest = right
		}

		if biggest == idx {
			break
		}

		heap.prices[idx], heap.prices[biggest] = heap.prices[biggest], heap.prices[idx]
		idx = biggest
	}
}
