package main

import "core:testing"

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

append_node :: proc(ll: ^DoublyLL, o: Order) -> ^Node {
	node := new_node(o)
	ll.length += 1
	if ll.tail == nil {
		ll.head = node
		ll.tail = node
		return node
	}

	node.prev = ll.tail
	ll.tail.next = node
	ll.tail = node
	return node
}

delete_node :: proc(ll: ^DoublyLL, node: ^Node) {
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
	free(node)
}

ll_pop_front :: proc(ll: ^DoublyLL) {
	if ll.head == nil {
		return
	}

	old_head := ll.head
	ll.head = old_head.next

	if ll.head != nil {
		ll.head.prev = nil
	} else {
		ll.tail = nil
	}

	ll.length -= 1

	free(old_head)
}


Node :: struct {
	order: Order,
	prev:  ^Node,
	next:  ^Node,
}

new_node :: proc(order: Order) -> ^Node {
	node := new(Node)
	node.prev = nil
	node.next = nil
	node.order = order
	return node
}

@(test)
test_head_is_tail :: proc(t: ^testing.T) {
	ll := new_d_linked_list()
	defer free(ll)
	o1 := new_order(1, 100, 1, 20, .BUY)
	n1 := append_node(ll, o1)
	defer free(n1)

	testing.expect_value(t, ll.length, 1)
	testing.expect(t, ll.head == n1 && ll.tail == n1, "head & tail should be n1")

}


@(test)
test_append_node :: proc(t: ^testing.T) {
	ll := new_d_linked_list()
	o1 := new_order(1, 100, 1, 20, .BUY)
	o2 := new_order(2, 101, 1, 40, .BUY)
	o3 := new_order(3, 102, 3, 10, .BUY)

	n1 := append_node(ll, o1)
	n2 := append_node(ll, o2)
	n3 := append_node(ll, o3)

	testing.expect_value(t, ll.length, 3)
	testing.expect(t, ll.head == n1, "head should remain n1")
	testing.expect(t, ll.tail == n3, "tail should be n3")
	testing.expect(t, n2.prev == n1 && n2.next == n3, "Middle node pointers are wrong")

}

@(test)
test_delete_node :: proc(t: ^testing.T) {
	ll := new_d_linked_list()
	o1 := new_order(1, 100, 1, 20, .BUY)
	o2 := new_order(2, 101, 1, 40, .BUY)
	o3 := new_order(3, 102, 3, 10, .BUY)

	n1 := append_node(ll, o1)
	n2 := append_node(ll, o2)
	n3 := append_node(ll, o3)


	delete_node(ll, n3)
	testing.expect_value(t, ll.length, 2)
	testing.expect(t, ll.tail == n2, "Tail should update to n2")
	testing.expect(t, n2.next == nil, "n2's next should be nil")
}
