package tftp

import (
	"sync"
	"time"
)

type bandwidthLimiter struct {
	mu     sync.Mutex
	rate   int64
	tokens float64
	last   time.Time
}

func newBandwidthLimiter(rate int64) *bandwidthLimiter {
	limiter := &bandwidthLimiter{last: time.Now()}
	limiter.setRate(rate)
	return limiter
}

func (limiter *bandwidthLimiter) setRate(rate int64) {
	if rate < 0 {
		rate = 0
	}
	limiter.mu.Lock()
	defer limiter.mu.Unlock()
	if limiter.rate == rate {
		return
	}
	limiter.rate = rate
	limiter.last = time.Now()
	limiter.tokens = limiter.burstLocked()
}

func (limiter *bandwidthLimiter) wait(bytes int) {
	if bytes <= 0 {
		return
	}
	limiter.mu.Lock()
	rate := limiter.rate
	if rate <= 0 {
		limiter.mu.Unlock()
		return
	}
	now := time.Now()
	elapsed := now.Sub(limiter.last).Seconds()
	limiter.last = now
	limiter.tokens += elapsed * float64(rate)
	burst := limiter.burstLocked()
	if limiter.tokens > burst {
		limiter.tokens = burst
	}
	missing := float64(bytes) - limiter.tokens
	limiter.tokens -= float64(bytes)
	if missing <= 0 {
		limiter.mu.Unlock()
		return
	}
	wait := time.Duration(missing / float64(rate) * float64(time.Second))
	limiter.mu.Unlock()
	if wait < time.Millisecond {
		wait = time.Millisecond
	}
	time.Sleep(wait)
}

func (limiter *bandwidthLimiter) burstLocked() float64 {
	if limiter.rate <= 0 {
		return 0
	}
	burst := float64(limiter.rate) / 10
	if burst < float64(maxBlockSize) {
		burst = float64(maxBlockSize)
	}
	return burst
}
