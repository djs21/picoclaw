package sessionnotes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestObservationIDDeterministic(t *testing.T) {
	a := ObservationID("ws:1", "goal is green tests", []int{12, 15})
	b := ObservationID("ws:1", "goal is green tests", []int{15, 12})
	if a != b {
		t.Fatalf("ObservationID order-sensitive: %s != %s", a, b)
	}
	if len(a) != 12 {
		t.Fatalf("ObservationID len = %d, want 12 (%q)", len(a), a)
	}
	for _, r := range a {
		if !strings.ContainsRune("0123456789abcdef", r) {
			t.Fatalf("ObservationID not lowercase hex: %q", a)
		}
	}
	if got := ObservationID("ws:2", "goal is green tests", []int{12, 15}); got == a {
		t.Fatal("ObservationID did not change with session key")
	}
	if got := ObservationID("ws:1", "other content", []int{12, 15}); got == a {
		t.Fatal("ObservationID did not change with content")
	}
	if got := ObservationID("ws:1", "goal is green tests", []int{12, 16}); got == a {
		t.Fatal("ObservationID did not change with source indices")
	}
}

func TestStoreAppendProjectAndSkipCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telegram_123.notebook.jsonl")
	store := NewStore(path)
	if p, err := store.Project(); err != nil || p.Coverage != -1 || len(p.Observations) != 0 {
		t.Fatalf("empty Project = %+v, %v", p, err)
	}

	pass1 := ObserverPass{
		CoveredThrough: 3,
		CreatedAt:      time.Unix(100, 0).UTC(),
		Observations: []Observation{
			{Content: "first note", SourceIndices: []int{1, 2}},
			{Content: "second note", SourceIndices: []int{3}},
		},
	}
	if err := store.Append("ws:1", pass1); err != nil {
		t.Fatalf("Append pass1: %v", err)
	}
	pass2 := ObserverPass{
		CoveredThrough: 7,
		CreatedAt:      time.Unix(200, 0).UTC(),
		Observations:   []Observation{{Content: "third note", SourceIndices: []int{5}}},
	}
	if err := store.Append("ws:1", pass2); err != nil {
		t.Fatalf("Append pass2: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(strings.TrimSpace(string(raw)), "\n"); got != 1 {
		t.Fatalf("expected 2 JSONL lines, got %d content=%q", got+1, raw)
	}

	// Simulate malformed and unknown records on disk.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{not json}\n{\"type\":\"future_record\"}\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()

	passes, err := store.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(passes) != 2 {
		t.Fatalf("Load passes = %d, want 2", len(passes))
	}
	if passes[0].Type != ObserverPassType || passes[0].CoveredThrough != 3 {
		t.Fatalf("pass1 = %+v", passes[0])
	}

	proj, err := store.Project()
	if err != nil {
		t.Fatalf("Project: %v", err)
	}
	if proj.Coverage != 7 {
		t.Fatalf("Coverage = %d, want 7", proj.Coverage)
	}
	if len(proj.Observations) != 3 {
		t.Fatalf("Observations = %d, want 3: %+v", len(proj.Observations), proj.Observations)
	}
	if proj.Observations[0].ID != ObservationID("ws:1", "first note", []int{1, 2}) {
		t.Fatalf("unexpected id: %+v", proj.Observations[0])
	}
	if proj.Observations[2].SourceIndices[0] != 5 {
		t.Fatalf("source indices not preserved: %+v", proj.Observations[2])
	}

	// Duplicate observation ids are deduped keeping first occurrence.
	pass3 := ObserverPass{CoveredThrough: 9, Observations: []Observation{
		{ID: proj.Observations[0].ID, Content: "first note dup", SourceIndices: []int{1, 2}},
		{ID: ObservationID("ws:1", "new note", []int{8}), Content: "new note", SourceIndices: []int{8}},
	}}
	if err := store.Append("ws:1", pass3); err != nil {
		t.Fatal(err)
	}
	proj, err = store.Project()
	if err != nil {
		t.Fatal(err)
	}
	if len(proj.Observations) != 4 {
		t.Fatalf("dedupe Observations = %d, want 4: %+v", len(proj.Observations), proj.Observations)
	}
	if proj.Observations[0].Content != "first note" {
		t.Fatalf("dedupe kept wrong occurrence: %+v", proj.Observations[0])
	}
	if proj.Coverage != 9 {
		t.Fatalf("Coverage = %d, want 9", proj.Coverage)
	}

	obs, ok, err := store.Lookup(proj.Observations[1].ID)
	if err != nil || !ok || obs.Content != "second note" {
		t.Fatalf("Lookup = %+v, %v, %v", obs, ok, err)
	}
	if _, ok, _ := store.Lookup("000000000000"); ok {
		t.Fatal("Lookup unknown id returned ok")
	}
}

func TestStoreAppendEmptyObservationsAndRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.notebook.jsonl")
	store := NewStore(path)
	if err := store.Append("s", ObserverPass{CoveredThrough: 2}); err != nil {
		t.Fatalf("Append empty pass: %v", err)
	}
	p, err := store.Project()
	if err != nil {
		t.Fatal(err)
	}
	if p.Coverage != 2 || len(p.Observations) != 0 {
		t.Fatalf("Project = %+v", p)
	}
	if err := store.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("Remove left file: %v", err)
	}
	if err := store.Remove(); err != nil {
		t.Fatalf("Remove missing should be nil: %v", err)
	}
}
