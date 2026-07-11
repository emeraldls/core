package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/emeraldls/server/journal"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

const RawTradeEventSize = 48
const TradeEventSize = RawTradeEventSize
const JournalDirEnv = "JOURNAL_DIR"

var defaultJournalDir = filepath.Join("data", "journals")

var (
	ErrEmptyClOrdID     = errors.New("empty client order id")
	ErrDuplicateClOrdID = errors.New("duplicate client order id")
	ErrUnknownClOrdID   = errors.New("unknown client order id")
)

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

type RawTradeEvent struct {
	Price     int64
	Size      uint64
	MakerUser uint64
	TakerUser uint64
	MakerOID  uint64
	TakerOID  uint64
}

type TradeEvent struct {
	TradeID     uint64
	TrdMatchID  uint64
	MakerExecID uint64
	TakerExecID uint64

	Price        int64
	Size         uint64
	MakerUser    uint64
	TakerUser    uint64
	MakerOrderID uint64
	TakerOrderID uint64
}

type clientOrderKey struct {
	user    uint64
	clOrdID string
}

type Engine struct {
	runtime wazero.Runtime
	module  api.Module

	placeOrder     api.Function
	cancelOrder    api.Function
	tradeEventSize api.Function
	reset          api.Function
	callStack      [7]uint64

	ids                 *IDGenerator
	orderIDByClientKey  map[clientOrderKey]uint64
	journal             *journal.Writer
	journalCurrentMatch bool
	callbackErr         error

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
		runtime:            runtime,
		ids:                NewIDGenerator(IDSeeds{}),
		orderIDByClientKey: make(map[clientOrderKey]uint64),
		OnTrade:            onTrade,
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
	if size != RawTradeEventSize {
		_ = runtime.Close(ctx)
		return nil, fmt.Errorf("unexpected trade event size: got %d want %d", size, RawTradeEventSize)
	}

	journalWriter, err := journal.OpenWriter(journal.WriterOptions{
		Dir:  journalDir(),
		Sync: true,
	})
	if err != nil {
		_ = runtime.Close(ctx)
		return nil, err
	}
	e.journal = journalWriter

	return e, nil
}

func (e *Engine) Close(ctx context.Context) error {
	var journalErr error
	if e.journal != nil {
		journalErr = e.journal.Close()
	}

	runtimeErr := e.runtime.Close(ctx)
	if runtimeErr != nil {
		return runtimeErr
	}
	return journalErr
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
	e.callbackErr = nil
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
	if e.callbackErr != nil {
		return 0, e.callbackErr
	}
	return int32(stack[0]), nil
}

func (e *Engine) PlaceClientOrder(
	ctx context.Context,
	user uint64,
	clOrdID string,
	price int64,
	size uint64,
	side Side,
	binarySide BinarySide,
	orderType OrderType,
) (uint64, int32, error) {
	if clOrdID == "" {
		return 0, 0, ErrEmptyClOrdID
	}

	key := clientOrderKey{user: user, clOrdID: clOrdID}
	if _, exists := e.orderIDByClientKey[key]; exists {
		return 0, 0, ErrDuplicateClOrdID
	}

	orderID := e.ids.NewOrderID()
	if err := e.appendJournal(journal.Record{
		Type:       journal.RecordPlaceOrder,
		OrderID:    orderID,
		UserID:     user,
		ClOrdID:    clOrdID,
		Price:      price,
		Size:       size,
		Side:       side.String(),
		BinarySide: binarySide.String(),
		OrderType:  orderType.String(),
	}); err != nil {
		return orderID, 0, err
	}

	e.journalCurrentMatch = true
	code, err := e.PlaceOrder(ctx, orderID, user, price, size, side, binarySide, orderType)
	e.journalCurrentMatch = false
	if err != nil {
		return orderID, code, err
	}
	if code != 0 {
		return orderID, code, nil
	}

	e.orderIDByClientKey[key] = orderID
	return orderID, code, nil
}

func (e *Engine) OrderIDForClOrdID(user uint64, clOrdID string) (uint64, bool) {
	orderID, ok := e.orderIDByClientKey[clientOrderKey{user: user, clOrdID: clOrdID}]
	return orderID, ok
}

func (e *Engine) CancelOrder(ctx context.Context, id uint64) (int32, error) {
	stack := e.callStack[:1]
	stack[0] = id
	if err := e.cancelOrder.CallWithStack(ctx, stack); err != nil {
		return 0, fmt.Errorf("engine cancel order: %w", err)
	}
	return int32(stack[0]), nil
}

func (e *Engine) CancelClientOrder(ctx context.Context, user uint64, clOrdID string) (int32, error) {
	orderID, ok := e.OrderIDForClOrdID(user, clOrdID)
	if !ok {
		return 0, ErrUnknownClOrdID
	}

	if err := e.appendJournal(journal.Record{
		Type:    journal.RecordCancelOrder,
		OrderID: orderID,
		UserID:  user,
		ClOrdID: clOrdID,
	}); err != nil {
		return 0, err
	}

	return e.CancelOrder(ctx, orderID)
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

	if size != RawTradeEventSize {
		return
	}

	data, ok := module.Memory().Read(ptr, size)
	if !ok || len(data) != RawTradeEventSize {
		return
	}

	raw := RawTradeEvent{
		Price:     int64(binary.LittleEndian.Uint64(data[0:8])),
		Size:      binary.LittleEndian.Uint64(data[8:16]),
		MakerUser: binary.LittleEndian.Uint64(data[16:24]),
		TakerUser: binary.LittleEndian.Uint64(data[24:32]),
		MakerOID:  binary.LittleEndian.Uint64(data[32:40]),
		TakerOID:  binary.LittleEndian.Uint64(data[40:48]),
	}

	if e.OnTrade != nil || e.journalCurrentMatch {
		event := e.addEventIds(raw)
		if e.journalCurrentMatch {
			if err := e.appendJournal(journal.Record{
				Type:         journal.RecordTrade,
				TradeID:      event.TradeID,
				TrdMatchID:   event.TrdMatchID,
				MakerExecID:  event.MakerExecID,
				TakerExecID:  event.TakerExecID,
				Price:        event.Price,
				Size:         event.Size,
				MakerOrderID: event.MakerOrderID,
				TakerOrderID: event.TakerOrderID,
				MakerUserID:  event.MakerUser,
				TakerUserID:  event.TakerUser,
			}); err != nil {
				e.callbackErr = err
				return
			}
		}
		if e.OnTrade != nil {
			e.OnTrade(event)
		}
	}
}
