package memory

import (
	"path/filepath"
	"testing"
)

func TestSessionNotebookPath(t *testing.T) {
	dir := filepath.Join("tmp", "sessions")
	if got, want := SessionNotebookPath(dir, "telegram:123"), filepath.Join(dir, "telegram_123.notebook.jsonl"); got != want {
		t.Fatalf("SessionNotebookPath = %q, want %q", got, want)
	}
	if got, want := SessionNotebookPath(dir, "slack/a\\b"), filepath.Join(dir, "slack_a_b.notebook.jsonl"); got != want {
		t.Fatalf("SessionNotebookPath composite = %q, want %q", got, want)
	}
}
