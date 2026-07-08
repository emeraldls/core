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
	tradeEventSize api.Function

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
		WithFunc(e.goHandleTradeExecuted).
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
	e.tradeEventSize = module.ExportedFunction("engine_trade_event_size")

	if e.placeOrder == nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("missing wasm export: engine_place_order")
	}
	if e.tradeEventSize == nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("missing wasm export: engine_trade_event_size")
	}

	initFn := module.ExportedFunction("engine_init")
	if initFn == nil {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("missing wasm export: engine_init")
	}
	if _, err := initFn.Call(ctx); err != nil {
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
	results, err := e.placeOrder.Call(
		ctx,
		id,
		user,
		uint64(price),
		size,
		uint64(side),
		uint64(binarySide),
		uint64(orderType),
	)
	if err != nil {
		return 0, fmt.Errorf("engine place order: %w", err)
	}
	return int32(results[0]), nil
}

func (e *Engine) TradeEventSize(ctx context.Context) (int32, error) {
	results, err := e.tradeEventSize.Call(ctx)
	if err != nil {
		return 0, fmt.Errorf("engine trade event size: %w", err)
	}
	return int32(results[0]), nil
}

func (e *Engine) goHandleTradeExecuted(ctx context.Context, module api.Module, ptr uint32, size uint32) {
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
