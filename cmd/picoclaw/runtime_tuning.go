package main

import (
	"os"
	"runtime/debug"
	"strconv"
	"strings"
)

func parsePositiveIntEnv(key string) (int, bool) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0, false
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// applyRuntimeMemoryTuning applies optional Go runtime heap/GC limits from
// PICOCLAW_MEMORY_LIMIT_MB and PICOCLAW_GOGC when set to positive integers.
func applyRuntimeMemoryTuning() {
	if mb, ok := parsePositiveIntEnv("PICOCLAW_MEMORY_LIMIT_MB"); ok {
		debug.SetMemoryLimit(int64(mb) * 1024 * 1024)
	}
	if pct, ok := parsePositiveIntEnv("PICOCLAW_GOGC"); ok {
		debug.SetGCPercent(pct)
	}
}
