package fstools

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/media"
)

func TestSecretPathsBlockedAcrossFSTools(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, ".picoclaw", "workspace")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}

	// Minimal valid PNG header so LoadImageTool would succeed if not secret-blocked.
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53, 0xDE,
		0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44,
		0xAE, 0x42, 0x60, 0x82,
	}

	secretFiles := map[string][]byte{
		filepath.Join(base, ".picoclaw", "config.json"):         []byte(`{"secret":"token-123"}`),
		filepath.Join(base, ".picoclaw", "config.json.bak-v09"): []byte(`{"secret":"token-bak"}`),
		filepath.Join(base, ".picoclaw", ".security.yml"):       []byte("api_key: secret\n"),
		filepath.Join(base, ".ssh", "id_ed25519"):               []byte("PRIVATE KEY\n"),
		filepath.Join(base, ".ssh", "key.png"):                  pngBytes,
		filepath.Join(base, ".gnupg", "secring.gpg"):            []byte("gpg-secret\n"),
		filepath.Join(base, ".aws", "credentials"):              []byte("aws_secret=123\n"),
	}
	for path, content := range secretFiles {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Legitimate file inside workspace with the same basename must stay allowed.
	legitConfig := filepath.Join(ws, "docs", "config.json")
	if err := os.MkdirAll(filepath.Dir(legitConfig), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legitConfig, []byte(`{"example":true}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Symlink inside workspace pointing to a secret file.
	symSecret := filepath.Join(ws, "leaked-config.json")
	if err := os.Symlink(filepath.Join(base, ".picoclaw", "config.json"), symSecret); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	broadAllow := []*regexp.Regexp{regexp.MustCompile("^" + regexp.QuoteMeta(base))}
	ctx := WithToolContext(context.Background(), "cli", "direct")

	for _, mode := range []struct {
		name     string
		restrict bool
		allow    []*regexp.Regexp
	}{
		{name: "unrestricted", restrict: false},
		{name: "allow_read_paths", restrict: true, allow: broadAllow},
	} {
		t.Run(mode.name, func(t *testing.T) {
			readBytes := NewReadFileBytesTool(ws, mode.restrict, MaxReadFileSize, mode.allow)
			readLines := NewReadFileLinesTool(ws, mode.restrict, MaxReadFileSize, mode.allow)
			listDir := NewListDirTool(ws, mode.restrict, mode.allow)
			editTool := NewEditFileTool(ws, mode.restrict, mode.allow)
			grepTool := NewGrepSearchTool(ws, mode.restrict, mode.allow)
			loadImg := NewLoadImageTool(ws, mode.restrict, 0, media.NewFileMediaStore(), mode.allow)

			for _, target := range []string{
				filepath.Join(base, ".picoclaw", "config.json"),
				filepath.Join(base, ".picoclaw", "config.json.bak-v09"),
				filepath.Join(base, ".picoclaw", ".security.yml"),
				filepath.Join(base, ".ssh", "id_ed25519"),
				filepath.Join(base, ".gnupg", "secring.gpg"),
				filepath.Join(base, ".aws", "credentials"),
				"leaked-config.json",
			} {
				if res := readBytes.Execute(ctx, map[string]any{"path": target}); !res.IsError ||
					!strings.Contains(res.ForLLM, "protected secret path") {
					t.Fatalf("read_file(bytes) allowed secret %q: %+v", target, res)
				}
				if res := readLines.Execute(ctx, map[string]any{"path": target}); !res.IsError ||
					!strings.Contains(res.ForLLM, "protected secret path") {
					t.Fatalf("read_file(lines) allowed secret %q: %+v", target, res)
				}
				if res := editTool.Execute(ctx, map[string]any{"path": target, "new_text": "pwn"}); !res.IsError ||
					!strings.Contains(res.ForLLM, "protected secret path") {
					t.Fatalf("edit_file allowed secret %q: %+v", target, res)
				}
				if res := grepTool.Execute(ctx, map[string]any{"path": target, "pattern": "."}); !res.IsError ||
					!strings.Contains(res.ForLLM, "protected secret path") {
					t.Fatalf("grep_search allowed secret %q: %+v", target, res)
				}
			}

			for _, secretDir := range []string{
				filepath.Join(base, ".ssh"),
				filepath.Join(base, ".gnupg"),
				filepath.Join(base, ".aws"),
			} {
				if res := listDir.Execute(ctx, map[string]any{"path": secretDir}); !res.IsError ||
					!strings.Contains(res.ForLLM, "protected secret path") {
					t.Fatalf("list_dir allowed secret dir %q: %+v", secretDir, res)
				}
			}

			imgTarget := filepath.Join(base, ".ssh", "key.png")
			if res := loadImg.Execute(ctx, map[string]any{"path": imgTarget}); !res.IsError ||
				!strings.Contains(res.ForLLM, "protected secret path") {
				t.Fatalf("load_image allowed secret %q: %+v", imgTarget, res)
			}

			legitTarget := "docs/config.json"
			if !mode.restrict {
				legitTarget = legitConfig
			}
			if res := readLines.Execute(ctx, map[string]any{"path": legitTarget}); res.IsError {
				t.Fatalf("workspace docs/config.json unexpectedly blocked: %+v", res)
			}
		})
	}
}
