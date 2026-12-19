package tftp

import (
	"testing"
	"time"
)

func TestBandwidthLimiterThrottlesAndCanBeDisabled(t *testing.T) {
	limiter := newBandwidthLimiter(1 << 20)
	started := time.Now()
	limiter.wait(256 << 10)
	if elapsed := time.Since(started); elapsed < 120*time.Millisecond {
		t.Fatalf("limiter returned too quickly: %s", elapsed)
	}

	limiter.setRate(0)
	started = time.Now()
	limiter.wait(10 << 20)
	if elapsed := time.Since(started); elapsed > 50*time.Millisecond {
		t.Fatalf("disabled limiter was unexpectedly slow: %s", elapsed)
	}
}
