#+build wasm32, wasm64p32

package main

@(default_calling_convention = "c")
foreign _ {
	@(link_name = "go_handle_trade_executed")
	go_handle_trade_executed :: proc(data: rawptr, size: int) ---
}
