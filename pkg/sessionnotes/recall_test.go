package sessionnotes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func recallFixture(t *testing.T, sourceIndices []int) (notebookPath, transcriptPath, id string) {
	t.Helper()
	dir := t.TempDir()
	notebookPath = filepath.Join(dir, "ws_1.notebook.jsonl")
	transcriptPath = filepath.Join(dir, "ws_1.jsonl")
	if err := os.WriteFile(transcriptPath, []byte(
		"{\"role\":\"user\",\"content\":\"first source text\"}\n"+
			"{\"role\":\"assistant\",\"content\":\"second source text\"}\n",
	), 0o600); err != nil {
		t.Fatal(err)
	}
	obs := Observation{Content: "recorded observation", SourceIndices: sourceIndices}
	pass := ObserverPass{CoveredThrough: 1, Observations: []Observation{obs}}
	if err := NewStore(notebookPath).Append("ws:1", pass); err != nil {
		t.Fatal(err)
	}
	proj, err := NewStore(notebookPath).Project()
	if err != nil || len(proj.Observations) != 1 {
		t.Fatalf("Project = %+v, %v", proj, err)
	}
	id = proj.Observations[0].ID
	return notebookPath, transcriptPath, id
}

func TestRecallObservationResolvesSourcesAndReportsMissing(t *testing.T) {
	notebookPath, transcriptPath, id := recallFixture(t, []int{0, 2})
	out, found, err := RecallObservation(notebookPath, transcriptPath, id)
	if err != nil || !found {
		t.Fatalf("RecallObservation = %q, %v, %v", out, found, err)
	}
	for _, want := range []string{
		id,
		"recorded observation",
		"#0,#2",
		"[#0] user: first source text",
		"[#2] unavailable",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "second source text") {
		t.Fatalf("output included an unsourced entry:\n%s", out)
	}
}

func TestRecallObservationInvalidAndUnknown(t *testing.T) {
	notebookPath, transcriptPath, id := recallFixture(t, []int{0})
	_ = id
	for _, invalid := range []string{"", "abc", "A1B2C3D4E5F6", "a1b2c3d4e5fg", "a1b2c3d4e5f67"} {
		if _, _, err := RecallObservation(notebookPath, transcriptPath, invalid); err == nil {
			t.Fatalf("RecallObservation(%q) expected invalid-id error", invalid)
		} else if !strings.Contains(err.Error(), "12 lowercase hex") {
			t.Fatalf("invalid id error = %v", err)
		}
	}
	out, found, err := RecallObservation(notebookPath, transcriptPath, "000000000000")
	if err != nil || found || out != "" {
		t.Fatalf("unknown id = %q, %v, %v", out, found, err)
	}
	out, found, err = RecallObservation(filepath.Join(t.TempDir(), "missing.notebook.jsonl"), transcriptPath, "000000000000")
	if err != nil || found || out != "" {
		t.Fatalf("missing sidecar = %q, %v, %v", out, found, err)
	}
}

func TestRecallObservationMissingTranscriptAndClip(t *testing.T) {
	notebookPath, _, id := recallFixture(t, []int{0})
	missingTranscript := filepath.Join(t.TempDir(), "none.jsonl")
	out, found, err := RecallObservation(notebookPath, missingTranscript, id)
	if err != nil || !found || !strings.Contains(out, "[#0] unavailable") {
		t.Fatalf("missing transcript = %q, %v, %v", out, found, err)
	}

	dir := t.TempDir()
	hugePath := filepath.Join(dir, "huge.jsonl")
	var hugeLines strings.Builder
	var hugeIndices []int
	huge := strings.Repeat("x", 400)
	for i := 0; i < 300; i++ {
		hugeLines.WriteString("{\"role\":\"user\",\"content\":\"" + huge + "\"}\n")
		hugeIndices = append(hugeIndices, i)
	}
	if err := os.WriteFile(hugePath, []byte(hugeLines.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := NewStore(notebookPath).Append("ws:1", ObserverPass{
		CoveredThrough: 299,
		Observations:   []Observation{{Content: "huge source", SourceIndices: hugeIndices}},
	}); err != nil {
		t.Fatal(err)
	}
	proj, err := NewStore(notebookPath).Project()
	if err != nil {
		t.Fatal(err)
	}
	var hugeID string
	for _, obs := range proj.Observations {
		if obs.Content == "huge source" {
			hugeID = obs.ID
		}
	}
	out, found, err = RecallObservation(notebookPath, hugePath, hugeID)
	if err != nil || !found {
		t.Fatalf("huge recall = %v, %v", found, err)
	}
	if len(out) > 50*1024 || !strings.Contains(out, "clipped to 50 KB") {
		t.Fatalf("huge output not clipped: len=%d", len(out))
	}
}
