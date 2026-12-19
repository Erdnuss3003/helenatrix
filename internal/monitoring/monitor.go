package monitoring

import (
	"context"
	"runtime/metrics"
	"sync"
	"time"
)

const historyLimit = 300

type Sample struct {
	Timestamp             time.Time `json:"timestamp"`
	CPUPercent            float64   `json:"cpuPercent"`
	MemoryBytes           uint64    `json:"memoryBytes"`
	NetworkBytesPerSecond float64   `json:"networkBytesPerSecond"`
	NetworkTotalBytes     uint64    `json:"networkTotalBytes"`
}

type Monitor struct {
	mu            sync.RWMutex
	history       []Sample
	readNetBytes  func() uint64
	lastTimestamp time.Time
	lastCPUTotal  float64
	lastCPUIdle   float64
	lastNetBytes  uint64
}

func New(readNetBytes func() uint64) *Monitor {
	if readNetBytes == nil {
		readNetBytes = func() uint64 { return 0 }
	}
	monitor := &Monitor{readNetBytes: readNetBytes, history: make([]Sample, 0, historyLimit)}
	monitor.Collect()
	return monitor
}

func (m *Monitor) Start(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.Collect()
		}
	}
}

func (m *Monitor) Collect() Sample {
	runtimeSamples := []metrics.Sample{
		{Name: "/cpu/classes/total:cpu-seconds"},
		{Name: "/cpu/classes/idle:cpu-seconds"},
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
	}
	metrics.Read(runtimeSamples)
	now := time.Now().UTC()
	cpuTotal := runtimeSamples[0].Value.Float64()
	cpuIdle := runtimeSamples[1].Value.Float64()
	memoryTotal := runtimeSamples[2].Value.Uint64()
	memoryReleased := runtimeSamples[3].Value.Uint64()
	networkTotal := m.readNetBytes()

	m.mu.Lock()
	defer m.mu.Unlock()
	sample := Sample{Timestamp: now, NetworkTotalBytes: networkTotal}
	if memoryTotal >= memoryReleased {
		sample.MemoryBytes = memoryTotal - memoryReleased
	}
	if !m.lastTimestamp.IsZero() {
		elapsed := now.Sub(m.lastTimestamp).Seconds()
		cpuAvailable := cpuTotal - m.lastCPUTotal
		cpuUsed := cpuAvailable - (cpuIdle - m.lastCPUIdle)
		if cpuAvailable > 0 && cpuUsed > 0 {
			sample.CPUPercent = clamp(cpuUsed/cpuAvailable*100, 0, 100)
		}
		if elapsed > 0 && networkTotal >= m.lastNetBytes {
			sample.NetworkBytesPerSecond = float64(networkTotal-m.lastNetBytes) / elapsed
		}
	}
	m.lastTimestamp = now
	m.lastCPUTotal = cpuTotal
	m.lastCPUIdle = cpuIdle
	m.lastNetBytes = networkTotal
	if len(m.history) == historyLimit {
		copy(m.history, m.history[1:])
		m.history[len(m.history)-1] = sample
	} else {
		m.history = append(m.history, sample)
	}
	return sample
}

func (m *Monitor) Snapshot() []Sample {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]Sample, len(m.history))
	copy(result, m.history)
	return result
}

func (m *Monitor) Current() Sample {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.history) == 0 {
		return Sample{}
	}
	return m.history[len(m.history)-1]
}

func clamp(value, minimum, maximum float64) float64 {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}
