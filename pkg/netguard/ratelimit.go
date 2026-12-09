package netguard

import (
	"io"
	"sync"
	"time"
)

// TokenBucket implements a lightweight thread-safe byte-rate limiter.
type TokenBucket struct {
	mu       sync.Mutex
	rateBps  float64
	capacity float64
	tokens   float64
	last     time.Time
}

// NewTokenBucket creates a limiter for the given kilobits/sec (kbps <= 0 disables limiting).
func NewTokenBucket(kbps int64) *TokenBucket {
	if kbps <= 0 {
		return nil
	}
	bps := float64(kbps) * 1000.0 / 8.0
	capBytes := bps
	if capBytes < 32*1024 {
		capBytes = 32 * 1024
	}
	return &TokenBucket{
		rateBps:  bps,
		capacity: capBytes,
		tokens:   capBytes,
		last:     time.Now(),
	}
}

// Wait blocks until n bytes are permitted.
func (tb *TokenBucket) Wait(n int) {
	if tb == nil || n <= 0 {
		return
	}
	tb.mu.Lock()
	now := time.Now()
	elapsed := now.Sub(tb.last).Seconds()
	tb.last = now
	tb.tokens += elapsed * tb.rateBps
	if tb.tokens > tb.capacity {
		tb.tokens = tb.capacity
	}
	tb.tokens -= float64(n)
	var sleepDur time.Duration
	if tb.tokens < 0 {
		sleepDur = time.Duration((-tb.tokens / tb.rateBps) * float64(time.Second))
	}
	tb.mu.Unlock()
	if sleepDur > 0 {
		time.Sleep(sleepDur)
	}
}

// CountingReader wraps an io.Reader with an atomic callback and optional rate limiter.
type CountingReader struct {
	R       io.Reader
	OnBytes func(n int64)
	Limiter *TokenBucket
}

func (c *CountingReader) Read(p []byte) (int, error) {
	n, err := c.R.Read(p)
	if n > 0 {
		if c.Limiter != nil {
			c.Limiter.Wait(n)
		}
		if c.OnBytes != nil {
			c.OnBytes(int64(n))
		}
	}
	return n, err
}
