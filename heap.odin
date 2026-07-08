package main

MinHeap :: struct {
	prices: [dynamic]^PriceLevel,
}

new_min_heap :: proc() -> ^MinHeap {
	heap := new(MinHeap)
	heap.prices = make([dynamic]^PriceLevel, 0, 10)
	return heap
}

add_ask_price :: proc(heap: ^MinHeap, level: ^PriceLevel) {
	append(&heap.prices, level)
	i := len(heap.prices) - 1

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

best_ask_level :: proc(h: ^MinHeap) -> ^PriceLevel {
	if len(h.prices) == 0 {
		return nil
	}

	return h.prices[0]
}

remove_best_ask :: proc(heap: ^MinHeap) {
	if len(heap.prices) == 0 {
		return
	}

	max_pricel := heap.prices[len(heap.prices) - 1]
	pop(&heap.prices)
	if len(heap.prices) == 0 {
		return
	}

	heap.prices[0] = max_pricel
	index := 0

	for {
		left := (index * 2) + 1
		right := (index * 2) + 2

		best := index

		if left < len(heap.prices) && heap.prices[left].price < heap.prices[best].price {
			best = left
		}

		if right < len(heap.prices) && heap.prices[right].price < heap.prices[best].price {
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
	prices: [dynamic]^PriceLevel,
}

new_max_heap :: proc() -> ^MaxHeap {
	heap := new(MaxHeap)
	heap.prices = make([dynamic]^PriceLevel, 0, 10)
	return heap
}

add_bid_price :: proc(heap: ^MaxHeap, level: ^PriceLevel) {
	append(&heap.prices, level)
	i := len(heap.prices) - 1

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

best_bid_level :: proc(h: ^MaxHeap) -> ^PriceLevel {
	if len(h.prices) == 0 {
		return nil
	}

	return h.prices[0]
}

remove_best_bid :: proc(heap: ^MaxHeap) {
	if len(heap.prices) == 0 {
		return
	}

	lowest_bid := heap.prices[len(heap.prices) - 1]
	pop(&heap.prices)
	if len(heap.prices) == 0 {
		return
	}

	heap.prices[0] = lowest_bid
	idx := 0
	for {
		left := (idx * 2) + 1
		right := (idx * 2) + 2

		biggest := idx

		if left < len(heap.prices) && heap.prices[left].price > heap.prices[biggest].price {
			biggest = left
		}

		if right < len(heap.prices) && heap.prices[right].price > heap.prices[biggest].price {
			biggest = right
		}

		if biggest == idx {
			break
		}

		heap.prices[idx], heap.prices[biggest] = heap.prices[biggest], heap.prices[idx]
		idx = biggest
	}
}
