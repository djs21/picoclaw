package channels

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/sipeed/picoclaw/pkg/config"
)

func TestInboundRateLimiter_DisabledIsNoOp(t *testing.T) {
	rl := NewInboundRateLimiter(config.InboundRateLimitConfig{Enabled: false})
	now := time.Now()
	for i := 0; i < 100; i++ {
		assert.True(t, rl.Allow("user-1", now))
	}
}

func TestInboundRateLimiter_BurstAndRefill(t *testing.T) {
	rl := NewInboundRateLimiter(config.InboundRateLimitConfig{
		Enabled:           true,
		MessagesPerMinute: 6, // 1 token per 10s
		Burst:             2,
	})
	t0 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)

	// Burst of 2 allowed immediately
	assert.True(t, rl.Allow("alice", t0))
	assert.True(t, rl.Allow("alice", t0))
	// 3rd message dropped
	assert.False(t, rl.Allow("alice", t0))
	// Different sender has independent bucket
	assert.True(t, rl.Allow("bob", t0))

	// After 10 seconds, 1 token refilled
	assert.True(t, rl.Allow("alice", t0.Add(10*time.Second)))
	assert.False(t, rl.Allow("alice", t0.Add(10*time.Second)))
}
