package journal

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/fsnotify/fsnotify"
)

type Handler func(record Record, pos Position) error

type replayHandler func(record Record, pos Position, nextOffset int64) error

type Tailer struct {
	dir        string
	filePrefix string
}

type TailerOptions struct {
	Dir        string
	FilePrefix string
}

func NewTailer(opts TailerOptions) (*Tailer, error) {
	if opts.Dir == "" {
		return nil, fmt.Errorf("journal dir is required")
	}

	prefix := opts.FilePrefix
	if prefix == "" {
		prefix = defaultFilePrefix
	}

	return &Tailer{
		dir:        opts.Dir,
		filePrefix: prefix,
	}, nil
}

func Replay(dir string, start Position, handle Handler) error {
	return ReplayWithPrefix(dir, defaultFilePrefix, start, handle)
}

func ReplayWithPrefix(dir string, prefix string, start Position, handle Handler) error {
	files, err := journalFiles(dir, prefix)
	if err != nil {
		return err
	}

	for _, file := range files {
		if start.File != "" && file < start.File {
			continue
		}

		offset := int64(0)
		if file == start.File {
			offset = start.Offset
		}

		if err := replayFile(filepath.Join(dir, file), offset, func(record Record, pos Position, nextOffset int64) error {
			return handle(record, pos)
		}); err != nil {
			return err
		}
	}

	return nil
}

func (t *Tailer) Tail(ctx context.Context, start Position, handle Handler) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("create journal watcher: %w", err)
	}
	defer watcher.Close()

	if err := watcher.Add(t.dir); err != nil {
		return fmt.Errorf("watch journal dir: %w", err)
	}

	pos, err := t.drain(start, handle)
	if err != nil {
		return err
	}

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-watcher.Errors:
			if err != nil {
				return fmt.Errorf("watch journal dir: %w", err)
			}
		case event := <-watcher.Events:
			if !t.isJournalEvent(event) {
				continue
			}
			next, err := t.drain(pos, handle)
			if err != nil {
				return err
			}
			pos = next
		case <-ticker.C:
			next, err := t.drain(pos, handle)
			if err != nil {
				return err
			}
			pos = next
		}
	}
}

func (t *Tailer) drain(start Position, handle Handler) (Position, error) {
	pos := start
	files, err := journalFiles(t.dir, t.filePrefix)
	if err != nil {
		return pos, err
	}

	for _, file := range files {
		if start.File != "" && file < start.File {
			continue
		}

		offset := int64(0)
		if file == start.File {
			offset = start.Offset
		}

		if err := replayFile(filepath.Join(t.dir, file), offset, func(record Record, recordPos Position, nextOffset int64) error {
			pos = Position{
				File:   recordPos.File,
				Offset: nextOffset,
				Seq:    recordPos.Seq,
			}
			return handle(record, recordPos)
		}); err != nil {
			return pos, err
		}
	}

	return pos, nil
}

func (t *Tailer) isJournalEvent(event fsnotify.Event) bool {
	if event.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Rename) == 0 {
		return false
	}

	_, ok := parseJournalIndex(filepath.Base(event.Name), t.filePrefix)
	return ok
}

func replayFile(path string, offset int64, handle replayHandler) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open journal for replay: %w", err)
	}
	defer file.Close()

	if offset > 0 {
		if _, err := file.Seek(offset, 0); err != nil {
			return fmt.Errorf("seek journal for replay: %w", err)
		}
	}

	reader := bufio.NewReader(file)
	currentOffset := offset
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			if line[len(line)-1] != '\n' {
				return nil
			}

			var record Record
			if err := json.Unmarshal(line, &record); err != nil {
				return fmt.Errorf("decode journal record %s:%d: %w", filepath.Base(path), currentOffset, err)
			}

			pos := Position{
				File:   filepath.Base(path),
				Offset: currentOffset,
				Seq:    record.Seq,
			}
			nextOffset := currentOffset + int64(len(line))
			if err := handle(record, pos, nextOffset); err != nil {
				return err
			}
			currentOffset = nextOffset
		}

		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read journal record: %w", err)
		}
	}
}

func journalFiles(dir string, prefix string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read journal dir: %w", err)
	}

	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if _, ok := parseJournalIndex(entry.Name(), prefix); ok {
			files = append(files, entry.Name())
		}
	}
	sort.Strings(files)
	return files, nil
}
