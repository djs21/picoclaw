package agentmemory_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/agentmemory"
)

func TestTargetPaths(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)

	p, err := store.Path(agentmemory.TargetMemory)
	if err != nil {
		t.Fatalf("Path(memory) error = %v", err)
	}
	if want := filepath.Join(ws, "memory", "MEMORY.md"); p != want {
		t.Fatalf("Path(memory) = %q, want %q", p, want)
	}
	p, err = store.Path(agentmemory.TargetUser)
	if err != nil {
		t.Fatalf("Path(user) error = %v", err)
	}
	if want := filepath.Join(ws, "USER.md"); p != want {
		t.Fatalf("Path(user) = %q, want %q", p, want)
	}
	if _, err := store.Path(agentmemory.Target("bogus")); err == nil {
		t.Fatalf("Path(bogus) error = nil, want error")
	}

	managed := store.ManagedPaths()
	if len(managed) != 2 {
		t.Fatalf("ManagedPaths() len = %d, want 2 (%v)", len(managed), managed)
	}
}

func TestParseSerializeRoundTrip(t *testing.T) {
	entries := []string{"first note", "multi\nline\n§ inside? no", "third"}
	serialized := agentmemory.SerializeEntries(entries)
	got, legacy := agentmemory.SplitEntries(serialized)
	if legacy {
		t.Fatalf("SplitEntries(serialized) legacy = true, want false")
	}
	if len(got) != len(entries) {
		t.Fatalf("entries = %#v, want %#v", got, entries)
	}
	for i := range entries {
		if got[i] != entries[i] {
			t.Fatalf("entry %d = %q, want %q", i, got[i], entries[i])
		}
	}
}

func TestSerializeEmpty(t *testing.T) {
	if got := agentmemory.SerializeEntries(nil); got != "" {
		t.Fatalf("SerializeEntries(nil) = %q, want empty", got)
	}
}

func TestLegacyLoadDoesNotRewrite(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)
	path, _ := store.Path(agentmemory.TargetMemory)
	legacy := "# Long-term Memory\n\nUser prefers concise answers.\n\n- item one\n- item two\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	doc, err := store.Load(agentmemory.TargetMemory, agentmemory.DefaultMaxChars)
	if err != nil {
		t.Fatalf("Load error = %v", err)
	}
	if !doc.Legacy {
		t.Fatalf("doc.Legacy = false, want true")
	}
	if len(doc.Entries) != 1 {
		t.Fatalf("entries = %#v, want one legacy entry", doc.Entries)
	}
	if doc.Entries[0] != strings.TrimSpace(legacy) {
		t.Fatalf("legacy entry = %q, want trimmed original", doc.Entries[0])
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != legacy {
		t.Fatalf("legacy file was rewritten on load")
	}
}

func TestLoadMissingAndEmpty(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)

	doc, err := store.Load(agentmemory.TargetMemory, 0)
	if err != nil {
		t.Fatalf("Load missing error = %v", err)
	}
	if doc.Existed || len(doc.Entries) != 0 {
		t.Fatalf("missing doc = %#v, want empty nonexistent", doc)
	}
	if doc.MaxChars != agentmemory.DefaultMaxChars {
		t.Fatalf("default MaxChars = %d, want %d", doc.MaxChars, agentmemory.DefaultMaxChars)
	}

	udoc, err := store.Load(agentmemory.TargetUser, 0)
	if err != nil {
		t.Fatalf("Load user error = %v", err)
	}
	if udoc.MaxChars != agentmemory.DefaultUserMaxChars {
		t.Fatalf("default UserMaxChars = %d, want %d", udoc.MaxChars, agentmemory.DefaultUserMaxChars)
	}
}

func TestUsageCountsMultibyteRunes(t *testing.T) {
	entries := []string{"héllo", "世界"}
	doc := &agentmemory.Document{Entries: entries, MaxChars: 100}
	if got := doc.Usage(); got != 10 {
		t.Fatalf("Usage() = %d, want 10 (runes: 5 + 3 separator + 2)", got)
	}
	if got := doc.Percent(); got != 10 {
		t.Fatalf("Percent() = %d, want 10", got)
	}
}

func TestUsageErrorWhenUnauthorized(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)
	path, _ := store.Path(agentmemory.TargetMemory)
	if err := store.Save(&agentmemory.Document{
		Target:  agentmemory.TargetMemory,
		Path:    path,
		Entries: []string{"prior"},
	}); err != nil {
		t.Fatalf("Save error = %v", err)
	}
	// Break the target path so the atomic rewrite fails while the prior file
	// remains in place.
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	if err := os.Chmod(filepath.Dir(path), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(path), 0o755) })

	err := store.Save(&agentmemory.Document{
		Target:  agentmemory.TargetMemory,
		Path:    path,
		Entries: []string{"changed"},
	})
	if err == nil {
		t.Fatalf("Save error = nil, want permission failure")
	}
	_ = os.Chmod(filepath.Dir(path), 0o755)
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if strings.TrimSpace(string(data)) != "prior" {
		t.Fatalf("prior content = %q, want %q", string(data), "prior")
	}
}
