#+build windows, linux, darwin

package main

import "core:testing"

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
