package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig_MemoryDefaults(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Memory.MaxChars != 2200 {
		t.Fatalf("Memory.MaxChars = %d, want 2200", cfg.Memory.MaxChars)
	}
	if cfg.Memory.UserMaxChars != 1375 {
		t.Fatalf("Memory.UserMaxChars = %d, want 1375", cfg.Memory.UserMaxChars)
	}
	if !cfg.Tools.Memory.Enabled {
		t.Fatal("Tools.Memory.Enabled = false, want true by default")
	}
	if !cfg.Tools.IsToolEnabled("memory") {
		t.Fatal("IsToolEnabled(memory) = false, want true")
	}
	cfg.Tools.Memory.Enabled = false
	if cfg.Tools.IsToolEnabled("memory") {
		t.Fatal("IsToolEnabled(memory) = true after disabling, want false")
	}
}

func TestConfigExample_MemoryBlocksParse(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "config.example.json"))
	if err != nil {
		t.Fatalf("ReadFile(config.example.json) error: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("Unmarshal raw error: %v", err)
	}
	if _, ok := raw["memory"]; !ok {
		t.Fatal("config.example.json missing top-level memory block")
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("Unmarshal(config.example.json) error: %v", err)
	}
	if cfg.Memory.MaxChars != 2200 || cfg.Memory.UserMaxChars != 1375 {
		t.Fatalf("example memory = %+v, want 2200/1375", cfg.Memory)
	}
	if !cfg.Tools.Memory.Enabled {
		t.Fatal("example tools.memory.enabled = false, want true")
	}
}
