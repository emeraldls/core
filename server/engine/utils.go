package engine

import (
	"fmt"
	"os"

	"github.com/emeraldls/server/journal"
)

func (e *Engine) addEventIds(raw RawTradeEvent) TradeEvent {
	tradeID := e.ids.NewTradeID()
	return TradeEvent{
		BookID:       raw.BookID,
		TradeID:      tradeID,
		TrdMatchID:   tradeID,
		MakerExecID:  e.ids.NewExecID(),
		TakerExecID:  e.ids.NewExecID(),
		Price:        raw.Price,
		Size:         raw.Size,
		MakerUser:    raw.MakerUser,
		TakerUser:    raw.TakerUser,
		MakerOrderID: raw.MakerOID,
		TakerOrderID: raw.TakerOID,
	}
}

func (e *Engine) appendJournal(record journal.Record) error {
	if _, err := e.journal.Append(record); err != nil {
		return fmt.Errorf("append journal: %w", err)
	}
	return nil
}

func journalDir() string {
	if dir := os.Getenv(JournalDirEnv); dir != "" {
		return dir
	}
	return defaultJournalDir
}

func (s Side) String() string {
	switch s {
	case SideBuy:
		return "BUY"
	case SideSell:
		return "SELL"
	default:
		return "UNKNOWN"
	}
}

func (s BinarySide) String() string {
	switch s {
	case BinarySideYes:
		return "YES"
	case BinarySideNo:
		return "NO"
	default:
		return "UNKNOWN"
	}
}

func (t OrderType) String() string {
	switch t {
	case OrderTypeIOC:
		return "IOC"
	case OrderTypeGTC:
		return "GTC"
	case OrderTypeALO:
		return "ALO"
	default:
		return "UNKNOWN"
	}
}
