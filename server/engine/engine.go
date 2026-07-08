package engine

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

const TradeEventSize = 48

type Side int32

const (
	SideBuy Side = iota
	SideSell
)

type BinarySide int32

const (
	BinarySideYes BinarySide = iota
	BinarySideNo
)

type OrderType int32

const (
	OrderTypeIOC OrderType = iota
	OrderTypeGTC
	OrderTypeALO
)

type TradeEvent struct {
	Price     int64
	Size      uint64
	MakerUser uint64
	TakerUser uint64
	MakerOID  uint64
	TakerOID  uint64
}

type Engine struct {
	runtime wazero.Runtime
	module  api.Module

	placeOrder     api.Function
	cancelOrder    api.Function
	tradeEventSize api.Function
	reset          api.Function
	callStack      [7]uint64

	OnTrade func(TradeEvent)
}

func Start(ctx context.Context, wasmPath string, onTrade func(TradeEvent)) (*Engine, error) {
	wasmBytes, err := os.ReadFile(wasmPath)
	if err != nil {
		return nil, fmt.Errorf("read engine wasm: %w", err)
	}

	runtime := wazero.NewRuntime(ctx)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, runtime); err != nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("instantiate wasi: %w", err)
	}

	e := &Engine{
		runtime: runtime,
		OnTrade: onTrade,
	}

	if _, err := runtime.NewHostModuleBuilder("env").
		NewFunctionBuilder().
		WithGoModuleFunction(
			api.GoModuleFunc(e.goHandleTradeExecutedStack),
			[]api.ValueType{api.ValueTypeI32, api.ValueTypeI32},
			nil,
		).
		Export("go_handle_trade_executed").
		Instantiate(ctx); err != nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("instantiate engine host functions: %w", err)
	}

	module, err := runtime.Instantiate(ctx, wasmBytes)
	if err != nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("instantiate engine wasm: %w", err)
	}

	e.module = module
	e.placeOrder = module.ExportedFunction("engine_place_order")
	e.cancelOrder = module.ExportedFunction("engine_cancel_order")
	e.tradeEventSize = module.ExportedFunction("engine_trade_event_size")
	e.reset = module.ExportedFunction("engine_reset")

	if e.placeOrder == nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("missing wasm export: engine_place_order")
	}
	if e.cancelOrder == nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("missing wasm export: engine_cancel_order")
	}
	if e.tradeEventSize == nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("missing wasm export: engine_trade_event_size")
	}
	if e.reset == nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("missing wasm export: engine_reset")
	}

	initFn := module.ExportedFunction("engine_init")
	if initFn == nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("missing wasm export: engine_init")
	}
	if err := initFn.CallWithStack(ctx, nil); err != nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("engine init: %w", err)
	}

	size, err := e.TradeEventSize(ctx)
	if err != nil {
		_ = runtime.Close(ctx)
		return nil, err
	}
	if size != TradeEventSize {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("unexpected trade event size: got %d want %d", size, TradeEventSize)
	}

	return e, nil
}

func (e *Engine) Close(ctx context.Context) error {
	return e.runtime.Close(ctx)
}

func (e *Engine) Reset(ctx context.Context) error {
	if err := e.reset.CallWithStack(ctx, nil); err != nil {
		return fmt.Errorf("engine reset: %w", err)
	}
	return nil
}

func (e *Engine) PlaceOrder(
	ctx context.Context,
	id uint64,
	user uint64,
	price int64,
	size uint64,
	side Side,
	binarySide BinarySide,
	orderType OrderType,
) (int32, error) {
	stack := e.callStack[:]
	stack[0] = id
	stack[1] = user
	stack[2] = uint64(price)
	stack[3] = size
	stack[4] = uint64(side)
	stack[5] = uint64(binarySide)
	stack[6] = uint64(orderType)
	if err := e.placeOrder.CallWithStack(ctx, stack); err != nil {
		return 0, fmt.Errorf("engine place order: %w", err)
	}
	return int32(stack[0]), nil
}

func (e *Engine) CancelOrder(ctx context.Context, id uint64) (int32, error) {
	stack := e.callStack[:1]
	stack[0] = id
	if err := e.cancelOrder.CallWithStack(ctx, stack); err != nil {
		return 0, fmt.Errorf("engine cancel order: %w", err)
	}
	return int32(stack[0]), nil
}

func (e *Engine) TradeEventSize(ctx context.Context) (int32, error) {
	stack := e.callStack[:1]
	stack[0] = 0
	if err := e.tradeEventSize.CallWithStack(ctx, stack); err != nil {
		return 0, fmt.Errorf("engine trade event size: %w", err)
	}
	return int32(stack[0]), nil
}

func (e *Engine) goHandleTradeExecutedStack(ctx context.Context, module api.Module, stack []uint64) {
	ptr := api.DecodeU32(stack[0])
	size := api.DecodeU32(stack[1])

	if size != TradeEventSize {
		return
	}

	data, ok := module.Memory().Read(ptr, size)
	if !ok || len(data) != TradeEventSize {
		return
	}

	event := TradeEvent{
		Price:     int64(binary.LittleEndian.Uint64(data[0:8])),
		Size:      binary.LittleEndian.Uint64(data[8:16]),
		MakerUser: binary.LittleEndian.Uint64(data[16:24]),
		TakerUser: binary.LittleEndian.Uint64(data[24:32]),
		MakerOID:  binary.LittleEndian.Uint64(data[32:40]),
		TakerOID:  binary.LittleEndian.Uint64(data[40:48]),
	}

	if e.OnTrade != nil {
		e.OnTrade(event)
	}
}
