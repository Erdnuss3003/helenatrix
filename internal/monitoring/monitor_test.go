package monitoring

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestMonitorCollectsNetworkRateAndHistory(t *testing.T) {
	var bytes atomic.Uint64
	monitor := New(bytes.Load)
	time.Sleep(20 * time.Millisecond)
	bytes.Store(2048)
	sample := monitor.Collect()
	if sample.MemoryBytes == 0 {
		t.Fatal("expected memory usage")
	}
	if sample.NetworkTotalBytes != 2048 || sample.NetworkBytesPerSecond <= 0 {
		t.Fatalf("unexpected network sample: %+v", sample)
	}
	if len(monitor.Snapshot()) != 2 {
		t.Fatalf("unexpected history length: %d", len(monitor.Snapshot()))
	}
}

func TestMonitorStopsWithContext(t *testing.T) {
	monitor := New(nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { monitor.Start(ctx); close(done) }()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("monitor did not stop")
	}
}
