package journal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	defaultFilePrefix = "journal"
	fileExt           = ".ndjson"
)

type RecordType string

const (
	RecordCreateBook  RecordType = "create_book"
	RecordPlaceOrder  RecordType = "place_order"
	RecordCancelOrder RecordType = "cancel_order"
	RecordTrade       RecordType = "trade"
)

type Record struct {
	Seq       uint64     `json:"seq"`
	Timestamp int64      `json:"ts"`
	Type      RecordType `json:"type"`

	BookID     uint64 `json:"book_id,omitempty"`
	MarketID   string `json:"market_id,omitempty"`
	OrderID    uint64 `json:"order_id,omitempty"`
	UserID     uint64 `json:"user_id,omitempty"`
	ClOrdID    string `json:"cl_ord_id,omitempty"`
	Price      int64  `json:"price,omitempty"`
	Size       uint64 `json:"size,omitempty"`
	Side       string `json:"side,omitempty"`
	BinarySide string `json:"binary_side,omitempty"`
	OrderType  string `json:"order_type,omitempty"`

	TradeID      uint64 `json:"trade_id,omitempty"`
	TrdMatchID   uint64 `json:"trd_match_id,omitempty"`
	MakerExecID  uint64 `json:"maker_exec_id,omitempty"`
	TakerExecID  uint64 `json:"taker_exec_id,omitempty"`
	MakerOrderID uint64 `json:"maker_order_id,omitempty"`
	TakerOrderID uint64 `json:"taker_order_id,omitempty"`
	MakerUserID  uint64 `json:"maker_user_id,omitempty"`
	TakerUserID  uint64 `json:"taker_user_id,omitempty"`
}

type Position struct {
	File   string `json:"file"`
	Offset int64  `json:"offset"`
	Seq    uint64 `json:"seq"`
}

type Writer struct {
	dir        string
	filePrefix string
	fileIndex  uint64
	file       *os.File
	offset     int64
	nextSeq    uint64
	sync       bool
}

type WriterOptions struct {
	Dir        string
	FilePrefix string
	LastSeq    uint64
	Sync       bool
}

func OpenWriter(opts WriterOptions) (*Writer, error) {
	if opts.Dir == "" {
		return nil, fmt.Errorf("journal dir is required")
	}

	prefix := opts.FilePrefix
	if prefix == "" {
		prefix = defaultFilePrefix
	}

	if err := os.MkdirAll(opts.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("create journal dir: %w", err)
	}

	index, err := latestJournalIndex(opts.Dir, prefix)
	if err != nil {
		return nil, err
	}
	if index == 0 {
		index = 1
	}

	w := &Writer{
		dir:        opts.Dir,
		filePrefix: prefix,
		fileIndex:  index,
		nextSeq:    opts.LastSeq + 1,
		sync:       opts.Sync,
	}
	if err := w.openCurrentFile(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *Writer) Append(record Record) (Position, error) {
	if w.file == nil {
		return Position{}, fmt.Errorf("journal writer is closed")
	}
	if record.Type == "" {
		return Position{}, fmt.Errorf("journal record type is required")
	}

	record.Seq = w.nextSeq
	w.nextSeq++
	if record.Timestamp == 0 {
		record.Timestamp = time.Now().UnixNano()
	}

	line, err := json.Marshal(record)
	if err != nil {
		return Position{}, fmt.Errorf("marshal journal record: %w", err)
	}

	pos := Position{
		File:   filepath.Base(w.file.Name()),
		Offset: w.offset,
		Seq:    record.Seq,
	}

	n, err := w.file.Write(append(line, '\n'))
	if err != nil {
		return Position{}, fmt.Errorf("append journal record: %w", err)
	}
	w.offset += int64(n)

	if w.sync {
		if err := w.file.Sync(); err != nil {
			return Position{}, fmt.Errorf("sync journal record: %w", err)
		}
	}

	return pos, nil
}

func (w *Writer) Rotate() (string, error) {
	if w.file != nil {
		if err := w.file.Sync(); err != nil {
			return "", fmt.Errorf("sync journal before rotate: %w", err)
		}
		if err := w.file.Close(); err != nil {
			return "", fmt.Errorf("close journal before rotate: %w", err)
		}
		w.file = nil
	}

	w.fileIndex++
	if err := w.openCurrentFile(); err != nil {
		return "", err
	}

	return filepath.Base(w.file.Name()), nil
}

func (w *Writer) Position() Position {
	if w.file == nil {
		return Position{Seq: w.nextSeq - 1}
	}
	return Position{
		File:   filepath.Base(w.file.Name()),
		Offset: w.offset,
		Seq:    w.nextSeq - 1,
	}
}

func (w *Writer) Close() error {
	if w.file == nil {
		return nil
	}

	err := w.file.Close()
	w.file = nil
	if err != nil {
		return fmt.Errorf("close journal: %w", err)
	}
	return nil
}

func (w *Writer) openCurrentFile() error {
	path := filepath.Join(w.dir, journalFileName(w.filePrefix, w.fileIndex))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open journal file: %w", err)
	}

	offset, err := file.Seek(0, 2)
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("seek journal file: %w", err)
	}

	w.file = file
	w.offset = offset
	return nil
}

func journalFileName(prefix string, index uint64) string {
	return fmt.Sprintf("%s-%06d%s", prefix, index, fileExt)
}

func latestJournalIndex(dir string, prefix string) (uint64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, fmt.Errorf("read journal dir: %w", err)
	}

	var latest uint64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		index, ok := parseJournalIndex(entry.Name(), prefix)
		if ok && index > latest {
			latest = index
		}
	}

	return latest, nil
}

func parseJournalIndex(name string, prefix string) (uint64, bool) {
	if !strings.HasPrefix(name, prefix+"-") || !strings.HasSuffix(name, fileExt) {
		return 0, false
	}

	raw := strings.TrimSuffix(strings.TrimPrefix(name, prefix+"-"), fileExt)
	index, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, false
	}
	return index, true
}
