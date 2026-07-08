package main

// using slices as a start, later im gonna use a LL so deletion can be O(1)
//TODO: switch to using doubly linked list for order queue instead

FastOrdersQueue :: struct {
	orders: [dynamic]Order,
	head:   int,
	tail:   int,
	count:  int,
}


new_fast_orders_queue :: proc(capacity: int = 8) -> ^FastOrdersQueue {
	q := new(FastOrdersQueue)
	q.orders = make([dynamic]Order, 0, capacity)
	return q
}

destroy :: proc(q: ^FastOrdersQueue) {
	delete(q.orders)
}

enqueue :: proc(q: ^FastOrdersQueue, order: Order) {
	if len(q.orders) < cap(q.orders) {

		if q.tail >= cap(q.orders) && q.head > 0 {
			q.tail = 0
		}
		if len(q.orders) == 0 || q.tail >= len(q.orders) {
			append(&q.orders, order)
		} else {
			q.orders[q.tail] = order
		}
	} else {
		append(&q.orders, order)
	}
	q.tail += 1
	q.count += 1
}

dequeue :: proc(q: ^FastOrdersQueue) -> (Order, bool) {
	if q.count == 0 {
		return Order{}, false
	}

	val := q.orders[q.head]
	q.head += 1
	q.count -= 1

	if q.count == 0 {
		q.head = 0
		q.tail = 0
	}

	return val, true
}

remove_at_idx :: proc(q: ^FastOrdersQueue, idx: int) -> (Order, bool) {

	if q.count == 0 || idx > len(q.orders) - 1 {
		return Order{}, false
	}

	// TODO: fix this

	return Order{}, true
}
