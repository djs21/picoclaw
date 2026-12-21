package channels

import (
	"strings"
	"sync"
	"time"

	"github.com/sipeed/picoclaw/pkg/config"
)

// InboundRateLimiter enforces an opt-in per-sender token-bucket limit before
// inbound messages enter the agent loop.
type InboundRateLimiter struct {
	enabled           bool
	tokensPerSecond   float64
	burst             float64
	mu                sync.Mutex
	buckets           map[string]*senderBucket
}

type senderBucket struct {
	tokens   float64
	lastFill time.Time
}

// NewInboundRateLimiter constructs a limiter from channel configuration.
// When disabled or non-positive rate is configured, Allow always returns true.
func NewInboundRateLimiter(cfg config.InboundRateLimitConfig) *InboundRateLimiter {
	if !cfg.Enabled || cfg.MessagesPerMinute <= 0 {
		return &InboundRateLimiter{enabled: false}
	}
	burst := cfg.Burst
	if burst <= 0 {
		burst = cfg.MessagesPerMinute
	}
	return &InboundRateLimiter{
		enabled:         true,
		tokensPerSecond: float64(cfg.MessagesPerMinute) / 60.0,
		burst:           float64(burst),
		buckets:         make(map[string]*senderBucket),
	}
}

// Allow reports whether a message from senderID at time now is within quota.
func (rl *InboundRateLimiter) Allow(senderID string, now time.Time) bool {
	if rl == nil || !rl.enabled {
		return true
	}
	key := strings.TrimSpace(senderID)
	if key == "" {
		key = "__anonymous__"
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, ok := rl.buckets[key]
	if !ok {
		b = &senderBucket{tokens: rl.burst, lastFill: now}
		rl.buckets[key] = b
	} else {
		elapsed := now.Sub(b.lastFill).Seconds()
		if elapsed > 0 {
			b.tokens += elapsed * rl.tokensPerSecond
			if b.tokens > rl.burst {
				b.tokens = rl.burst
			}
			b.lastFill = now
		}
	}

	if b.tokens < 1.0 {
		return false
	}
	b.tokens -= 1.0
	return true
}
