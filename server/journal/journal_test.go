package journal

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWriterRotateAndReplay(t *testing.T) {
	dir := t.TempDir()

	writer, err := OpenWriter(WriterOptions{
		Dir:     dir,
		LastSeq: 40,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	if pos, err := writer.Append(Record{Type: RecordPlaceOrder, OrderID: 101, UserID: 1}); err != nil {
		t.Fatal(err)
	} else if pos.File != "journal-000001.ndjson" || pos.Offset != 0 || pos.Seq != 41 {
		t.Fatalf("unexpected first position: %+v", pos)
	}

	if _, err := writer.Append(Record{Type: RecordTrade, TradeID: 201, MakerOrderID: 101, TakerOrderID: 102}); err != nil {
		t.Fatal(err)
	}

	replayFrom := writer.Position()
	if file, err := writer.Rotate(); err != nil {
		t.Fatal(err)
	} else if file != "journal-000002.ndjson" {
		t.Fatalf("unexpected rotated file: %s", file)
	}

	if _, err := writer.Append(Record{Type: RecordCancelOrder, OrderID: 101, UserID: 1}); err != nil {
		t.Fatal(err)
	}

	var all []Record
	if err := Replay(dir, Position{}, func(record Record, pos Position) error {
		all = append(all, record)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 replayed records, got %d", len(all))
	}
	if all[0].Seq != 41 || all[1].Seq != 42 || all[2].Seq != 43 {
		t.Fatalf("unexpected replay sequence: %+v", all)
	}

	var afterSnapshot []Record
	if err := Replay(dir, replayFrom, func(record Record, pos Position) error {
		afterSnapshot = append(afterSnapshot, record)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(afterSnapshot) != 1 {
		t.Fatalf("expected 1 record after replay position, got %d", len(afterSnapshot))
	}
	if afterSnapshot[0].Type != RecordCancelOrder || afterSnapshot[0].Seq != 43 {
		t.Fatalf("unexpected replay-after-position record: %+v", afterSnapshot[0])
	}
}

func TestTailerReceivesAppendedRecord(t *testing.T) {
	dir := t.TempDir()

	writer, err := OpenWriter(WriterOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()

	tailer, err := NewTailer(TailerOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	records := make(chan Record, 1)
	errs := make(chan error, 1)
	go func() {
		errs <- tailer.Tail(ctx, writer.Position(), func(record Record, pos Position) error {
			records <- record
			cancel()
			return nil
		})
	}()

	time.Sleep(100 * time.Millisecond)

	if _, err := writer.Append(Record{Type: RecordPlaceOrder, OrderID: 101, UserID: 1}); err != nil {
		t.Fatal(err)
	}

	select {
	case record := <-records:
		if record.Type != RecordPlaceOrder || record.OrderID != 101 || record.Seq != 1 {
			t.Fatalf("unexpected tailed record: %+v", record)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for tailed record")
	}

	select {
	case err := <-errs:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected tail error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for tailer exit")
	}
}
