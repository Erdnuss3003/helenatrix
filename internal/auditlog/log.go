package auditlog

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const defaultLimit = 5000
const defaultByteLimit int64 = 50 << 20
const maxEntryBytes = 64 << 10

type Entry struct {
	ID        string         `json:"id"`
	CreatedAt time.Time      `json:"createdAt"`
	Username  string         `json:"username,omitempty"`
	Action    string         `json:"action"`
	Target    string         `json:"target,omitempty"`
	IPAddress string         `json:"ipAddress,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
}

type Log struct {
	mu        sync.Mutex
	path      string
	limit     int
	entries   []Entry
	byteLimit int64
}

func Open(path string, limit int) (*Log, error) {
	if path == "" {
		return nil, errors.New("audit log path is required")
	}
	if limit < 1 {
		limit = defaultLimit
	}
	l := &Log{path: path, limit: limit, byteLimit: defaultByteLimit}
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return l, nil
		}
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		var entry Entry
		if json.Unmarshal(scanner.Bytes(), &entry) == nil && entry.Action != "" {
			l.entries = append(l.entries, entry)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(l.entries) > limit {
		l.entries = l.entries[len(l.entries)-limit:]
	}
	return l, nil
}

func (l *Log) Append(entry Entry) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	if entry.ID == "" {
		entry.ID = entry.CreatedAt.Format("20060102T150405.000000000")
	}
	if entry.Action == "" {
		return errors.New("audit action is required")
	}
	if err := os.MkdirAll(filepath.Dir(l.path), 0o750); err != nil {
		return err
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if len(encoded) > maxEntryBytes {
		return errors.New("audit entry exceeds 64 KiB limit")
	}
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(append(encoded, '\n'))
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	l.entries = append(l.entries, entry)
	info, statErr := os.Stat(l.path)
	if len(l.entries) > l.limit || (statErr == nil && info.Size() > l.byteLimit) {
		if len(l.entries) > l.limit {
			l.entries = l.entries[len(l.entries)-l.limit:]
		}
		return l.rewriteLocked()
	}
	return nil
}

func (l *Log) Recent(limit int) []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if limit < 1 || limit > len(l.entries) {
		limit = len(l.entries)
	}
	result := make([]Entry, 0, limit)
	for index := len(l.entries) - 1; index >= len(l.entries)-limit; index-- {
		result = append(result, l.entries[index])
	}
	return result
}

func (l *Log) rewriteLocked() error {
	for len(l.entries) > 1 && encodedSize(l.entries) > l.byteLimit {
		l.entries = l.entries[1:]
	}
	temporary := l.path + ".tmp"
	file, err := os.OpenFile(temporary, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	for _, entry := range l.entries {
		if err := encoder.Encode(entry); err != nil {
			_ = file.Close()
			_ = os.Remove(temporary)
			return err
		}
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, l.path)
}

func encodedSize(entries []Entry) int64 {
	var size int64
	for _, entry := range entries {
		if encoded, err := json.Marshal(entry); err == nil {
			size += int64(len(encoded) + 1)
		}
	}
	return size
}
