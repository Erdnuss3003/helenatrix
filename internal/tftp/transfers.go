package tftp

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const defaultHistoryLimit = 200

type Transfer struct {
	ID               string    `json:"id"`
	Protocol         string    `json:"protocol"`
	Client           string    `json:"client"`
	File             string    `json:"file"`
	Direction        string    `json:"direction"`
	Size             int64     `json:"size"`
	TransferredBytes int64     `json:"transferredBytes"`
	Progress         float64   `json:"progress"`
	SpeedBytesSecond float64   `json:"speedBytesPerSecond"`
	Status           string    `json:"status"`
	Error            string    `json:"error,omitempty"`
	StartedAt        time.Time `json:"startedAt"`
	FinishedAt       time.Time `json:"finishedAt,omitempty"`
}

type TransferEvent struct {
	Type     string   `json:"type"`
	Transfer Transfer `json:"transfer"`
}

type transferState struct {
	transfer     Transfer
	lastEventAt  time.Time
	lastEventBty int64
}

type TransferRegistry struct {
	mu           sync.RWMutex
	active       map[string]*transferState
	history      []Transfer
	historyLimit int
	subscribers  map[chan TransferEvent]struct{}
}

func NewTransferRegistry(historyLimit int) *TransferRegistry {
	if historyLimit < 1 {
		historyLimit = defaultHistoryLimit
	}
	return &TransferRegistry{
		active:       make(map[string]*transferState),
		historyLimit: historyLimit,
		subscribers:  make(map[chan TransferEvent]struct{}),
	}
}

func (r *TransferRegistry) Start(client, filename string, size int64) string {
	return r.StartDirection(client, filename, size, "download")
}

func (r *TransferRegistry) StartDirection(client, filename string, size int64, direction string) string {
	id := newTransferID()
	r.StartWithID(id, client, filename, size, direction, "tftp", time.Now().UTC())
	return id
}

// StartWithID registers a transfer started by another managed protocol.
func (r *TransferRegistry) StartWithID(id, client, filename string, size int64, direction, protocol string, startedAt time.Time) {
	if id == "" {
		id = newTransferID()
	}
	if protocol == "" {
		protocol = "tftp"
	}
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}
	now := time.Now().UTC()
	state := &transferState{transfer: Transfer{
		ID:        id,
		Protocol:  protocol,
		Client:    client,
		File:      filename,
		Direction: direction,
		Size:      size,
		Status:    "running",
		StartedAt: startedAt,
	}, lastEventAt: now}

	r.mu.Lock()
	r.active[id] = state
	event := TransferEvent{Type: "started", Transfer: state.transfer}
	r.publishLocked(event)
	r.mu.Unlock()
}

func (r *TransferRegistry) Progress(id string, transferred int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.active[id]
	if !ok {
		return
	}
	if transferred < state.transfer.TransferredBytes {
		return
	}
	now := time.Now().UTC()
	state.transfer.TransferredBytes = transferred
	state.transfer.Progress = percentage(transferred, state.transfer.Size)
	elapsed := now.Sub(state.transfer.StartedAt).Seconds()
	if elapsed > 0 {
		state.transfer.SpeedBytesSecond = float64(transferred) / elapsed
	}
	if now.Sub(state.lastEventAt) >= 200*time.Millisecond || transferred == state.transfer.Size {
		state.lastEventAt = now
		state.lastEventBty = transferred
		r.publishLocked(TransferEvent{Type: "progress", Transfer: state.transfer})
	}
}

func (r *TransferRegistry) Finish(id string, transferErr error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.active[id]
	if !ok {
		return
	}
	delete(r.active, id)
	now := time.Now().UTC()
	state.transfer.FinishedAt = now
	if transferErr != nil {
		state.transfer.Status = "failed"
		state.transfer.Error = transferErr.Error()
	} else {
		state.transfer.Status = "completed"
		if state.transfer.Size < 0 {
			state.transfer.Size = state.transfer.TransferredBytes
		} else {
			state.transfer.TransferredBytes = state.transfer.Size
		}
		state.transfer.Progress = 100
	}
	elapsed := now.Sub(state.transfer.StartedAt).Seconds()
	if elapsed > 0 {
		state.transfer.SpeedBytesSecond = float64(state.transfer.TransferredBytes) / elapsed
	}
	r.history = append([]Transfer{state.transfer}, r.history...)
	if len(r.history) > r.historyLimit {
		r.history = r.history[:r.historyLimit]
	}
	r.publishLocked(TransferEvent{Type: state.transfer.Status, Transfer: state.transfer})
}

func (r *TransferRegistry) Snapshot(activeOnly bool) []Transfer {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Transfer, 0, len(r.active)+len(r.history))
	for _, state := range r.active {
		result = append(result, state.transfer)
	}
	if !activeOnly {
		result = append(result, r.history...)
	}
	return result
}

func (r *TransferRegistry) Counts() (active, completed, failed int) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	active = len(r.active)
	for _, transfer := range r.history {
		switch transfer.Status {
		case "completed":
			completed++
		case "failed":
			failed++
		}
	}
	return
}

func (r *TransferRegistry) Subscribe() (<-chan TransferEvent, func()) {
	channel := make(chan TransferEvent, 32)
	r.mu.Lock()
	r.subscribers[channel] = struct{}{}
	r.mu.Unlock()
	return channel, func() {
		r.mu.Lock()
		if _, ok := r.subscribers[channel]; ok {
			delete(r.subscribers, channel)
			close(channel)
		}
		r.mu.Unlock()
	}
}

func (r *TransferRegistry) publishLocked(event TransferEvent) {
	for subscriber := range r.subscribers {
		select {
		case subscriber <- event:
		default:
		}
	}
}

func percentage(transferred, size int64) float64 {
	if size == 0 {
		return 100
	}
	if size < 0 {
		return 0
	}
	value := float64(transferred) / float64(size) * 100
	if value > 100 {
		return 100
	}
	return value
}

func newTransferID() string {
	buffer := make([]byte, 8)
	if _, err := rand.Read(buffer); err == nil {
		return hex.EncodeToString(buffer)
	}
	return hex.EncodeToString([]byte(time.Now().UTC().Format("150405.000000")))
}
