build-wasm:
	odin build . -target=wasi_wasm32 -out:prediction_engine.wasm -o:speed
