package main

OB_Manager :: struct {
	books:        [dynamic]^LOB,
	last_book_id: u64,
	last_book:    ^LOB,
}

new_ob_manager :: proc() -> ^OB_Manager {
	manager := new(OB_Manager)
	manager.books = make([dynamic]^LOB, 0, 8)
	return manager
}

book_index :: #force_inline proc(book_id: u64) -> (int, bool) {
	if book_id == 0 {
		return 0, false
	}

	return int(book_id - 1), true
}

create_book :: proc(manager: ^OB_Manager, book_id: u64) -> bool {
	idx, ok := book_index(book_id)
	if !ok {
		return false
	}

	for len(manager.books) <= idx {
		append(&manager.books, nil)
	}

	if manager.books[idx] != nil {
		return false
	}

	book := new_lob(book_id)
	manager.books[idx] = book
	manager.last_book_id = book_id
	manager.last_book = book
	return true
}

book_at :: #force_inline proc(manager: ^OB_Manager, book_id: u64) -> ^LOB #no_bounds_check {
	if manager.last_book_id == book_id {
		return manager.last_book
	}

	idx, ok := book_index(book_id)
	if !ok || idx >= len(manager.books) {
		return nil
	}

	book := manager.books[idx]
	if book != nil {
		manager.last_book_id = book_id
		manager.last_book = book
	}

	return book
}

reset_books :: proc(manager: ^OB_Manager) {
	for &book in manager.books {
		if book != nil {
			reset_lob(book)
		}
	}
}
