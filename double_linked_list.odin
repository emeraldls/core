package main

DoublyLL :: struct {
	head:   ^Node,
	tail:   ^Node,
	length: int,
}

new_d_linked_list :: proc() -> ^DoublyLL {
	ll := new(DoublyLL)
	ll.head = nil
	ll.tail = nil
	ll.length = 0

	return ll
}

append_node :: proc(ll: ^DoublyLL, node: ^Node) {
	node.prev = nil
	node.next = nil
	ll.length += 1
	if ll.tail == nil {
		ll.head = node
		ll.tail = node
		return
	}

	node.prev = ll.tail
	ll.tail.next = node
	ll.tail = node
}

detach_node :: proc(ll: ^DoublyLL, node: ^Node) {
	if node == nil {
		return
	}

	if node.prev != nil {
		node.prev.next = node.next
	} else {
		ll.head = node.next
	}

	if node.next != nil {
		node.next.prev = node.prev
	} else {
		ll.tail = node.prev
	}

	ll.length -= 1
	node.prev = nil
	node.next = nil
}

ll_pop_front :: proc(ll: ^DoublyLL) -> ^Node {
	if ll.head == nil {
		return nil
	}

	old_head := ll.head
	ll.head = old_head.next

	if ll.head != nil {
		ll.head.prev = nil
	} else {
		ll.tail = nil
	}

	ll.length -= 1

	old_head.prev = nil
	old_head.next = nil
	return old_head
}


Node :: struct {
	order:    Order,
	level:    ^PriceLevel,
	pool_idx: int,
	prev:     ^Node,
	next:     ^Node,
}
