package agentmemory_test

import (
	"os"
	"strings"
	"testing"

	"github.com/sipeed/picoclaw/pkg/agentmemory"
)

func TestApplyAddPatchRemove(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)

	res, err := store.Apply(agentmemory.TargetMemory, 0, []agentmemory.Op{
		{Action: "add", Content: "User prefers concise answers"},
		{Action: "add", Content: "Project uses Go 1.25"},
	})
	if err != nil {
		t.Fatalf("Apply add error = %v", err)
	}
	if len(res.Doc.Entries) != 2 {
		t.Fatalf("entries after add = %#v", res.Doc.Entries)
	}
	if res.Counts["add"] != 2 {
		t.Fatalf("counts = %#v, want add:2", res.Counts)
	}

	// Batch order: patch the first entry, then remove the second.
	res, err = store.Apply(agentmemory.TargetMemory, 0, []agentmemory.Op{
		{Action: "patch", OldText: "concise", Content: "short"},
		{Action: "remove", OldText: "Go 1.25"},
	})
	if err != nil {
		t.Fatalf("Apply patch/remove error = %v", err)
	}
	if len(res.Doc.Entries) != 1 || res.Doc.Entries[0] != "User prefers short answers" {
		t.Fatalf("entries after patch/remove = %#v", res.Doc.Entries)
	}

	// Reload from disk to confirm persistence.
	got, err := store.Load(agentmemory.TargetMemory, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 1 || got.Entries[0] != "User prefers short answers" {
		t.Fatalf("persisted entries = %#v", got.Entries)
	}

	// User target writes USER.md.
	if _, err := store.Apply(agentmemory.TargetUser, 0, []agentmemory.Op{
		{Action: "add", Content: "Calls me Kominfo"},
	}); err != nil {
		t.Fatalf("Apply user add error = %v", err)
	}
	userPath, _ := store.Path(agentmemory.TargetUser)
	data, err := os.ReadFile(userPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Calls me Kominfo") {
		t.Fatalf("USER.md = %q", string(data))
	}
}

func TestApplyPatchKeepsRestOfEntry(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)
	if _, err := store.Apply(agentmemory.TargetMemory, 0, []agentmemory.Op{
		{Action: "add", Content: "line one\nline two\nline three"},
	}); err != nil {
		t.Fatal(err)
	}
	res, err := store.Apply(agentmemory.TargetMemory, 0, []agentmemory.Op{
		{Action: "patch", OldText: "line two", Content: "LINE TWO"},
	})
	if err != nil {
		t.Fatalf("patch error = %v", err)
	}
	if got, want := res.Doc.Entries[0], "line one\nLINE TWO\nline three"; got != want {
		t.Fatalf("patched entry = %q, want %q", got, want)
	}
}

func TestApplyPatchToEmptyDropsEntry(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)
	if _, err := store.Apply(agentmemory.TargetMemory, 0, []agentmemory.Op{
		{Action: "add", Content: "temporary"},
		{Action: "add", Content: "kept"},
	}); err != nil {
		t.Fatal(err)
	}
	res, err := store.Apply(agentmemory.TargetMemory, 0, []agentmemory.Op{
		{Action: "patch", OldText: "temporary", Content: ""},
	})
	if err != nil {
		t.Fatalf("patch empty error = %v", err)
	}
	if len(res.Doc.Entries) != 1 || res.Doc.Entries[0] != "kept" {
		t.Fatalf("entries = %#v, want only kept", res.Doc.Entries)
	}
}

func TestApplyMatchErrorsListCurrentEntries(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)
	if _, err := store.Apply(agentmemory.TargetMemory, 0, []agentmemory.Op{
		{Action: "add", Content: "alpha fact"},
		{Action: "add", Content: "alpha fact two"},
	}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(mustPath(t, store, agentmemory.TargetMemory))

	cases := []struct {
		name string
		op   agentmemory.Op
		want []string
	}{
		{"patch zero match", agentmemory.Op{Action: "patch", OldText: "zzz", Content: "new"}, []string{"alpha fact", "alpha fact two"}},
		{"patch ambiguous", agentmemory.Op{Action: "patch", OldText: "alpha", Content: "new"}, []string{"alpha fact", "alpha fact two"}},
		{"remove zero match", agentmemory.Op{Action: "remove", OldText: "zzz"}, []string{"alpha fact", "alpha fact two"}},
		{"remove ambiguous", agentmemory.Op{Action: "remove", OldText: "alpha"}, []string{"alpha fact", "alpha fact two"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := store.Apply(agentmemory.TargetMemory, 0, []agentmemory.Op{tc.op})
			if err == nil {
				t.Fatalf("Apply error = nil, want match error")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Fatalf("error %q does not list entry %q", err.Error(), w)
				}
			}
			after, _ := os.ReadFile(mustPath(t, store, agentmemory.TargetMemory))
			if string(after) != string(before) {
				t.Fatalf("file changed after failed Apply")
			}
		})
	}
}

func TestApplyRejectsInvalidOps(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)
	cases := []struct {
		name string
		ops  []agentmemory.Op
	}{
		{"empty ops", nil},
		{"unknown action", []agentmemory.Op{{Action: "replace", Content: "x"}}},
		{"add empty", []agentmemory.Op{{Action: "add", Content: "   "}}},
		{"patch missing old_text", []agentmemory.Op{{Action: "patch", Content: "x"}}},
		{"remove missing old_text", []agentmemory.Op{{Action: "remove"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := store.Apply(agentmemory.TargetMemory, 0, tc.ops); err == nil {
				t.Fatalf("Apply = nil error, want error")
			}
		})
	}
	if _, err := store.Apply(agentmemory.Target("bogus"), 0, []agentmemory.Op{{Action: "add", Content: "x"}}); err == nil {
		t.Fatalf("Apply(bogus target) = nil error, want error")
	}
}

func TestApplyBatchOrder(t *testing.T) {
	ws := t.TempDir()
	store := agentmemory.NewStore(ws)
	res, err := store.Apply(agentmemory.TargetMemory, 0, []agentmemory.Op{
		{Action: "add", Content: "one"},
		{Action: "add", Content: "two"},
		{Action: "patch", OldText: "one", Content: "ONE"},
		{Action: "remove", OldText: "two"},
		{Action: "add", Content: "three"},
	})
	if err != nil {
		t.Fatalf("Apply error = %v", err)
	}
	want := []string{"ONE", "three"}
	if len(res.Doc.Entries) != len(want) {
		t.Fatalf("entries = %#v, want %#v", res.Doc.Entries, want)
	}
	for i := range want {
		if res.Doc.Entries[i] != want[i] {
			t.Fatalf("entry %d = %q, want %q", i, res.Doc.Entries[i], want[i])
		}
	}
}

func mustPath(t *testing.T, store *agentmemory.Store, target agentmemory.Target) string {
	t.Helper()
	p, err := store.Path(target)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
