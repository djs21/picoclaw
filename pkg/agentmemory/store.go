// Package agentmemory implements PicoClaw's bounded, curated workspace memory:
// the §-separated entry store, batch write operations, validation/screening,
// previous-version backups, audit logging, and prompt rendering helpers.
//
// It must not import pkg/agent or pkg/tools: both import this package.
package agentmemory

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/sipeed/picoclaw/pkg/fileutil"
)

const (
	// DefaultMaxChars is the default budget for memory/MEMORY.md (agent notes).
	DefaultMaxChars = 2200
	// DefaultUserMaxChars is the default budget for USER.md (user profile).
	DefaultUserMaxChars = 1375
	// EntrySeparator is the line that separates entries in a memory file.
	EntrySeparator = "§"
)

// Target identifies one managed memory store.
type Target string

const (
	// TargetMemory is the agent's long-term notes in <workspace>/memory/MEMORY.md.
	TargetMemory Target = "memory"
	// TargetUser is the user profile in <workspace>/USER.md.
	TargetUser Target = "user"
)

// Valid reports whether t is a known target.
func (t Target) Valid() bool {
	return t == TargetMemory || t == TargetUser
}

// RelPath returns the workspace-relative path of the target file.
func (t Target) RelPath() string {
	switch t {
	case TargetUser:
		return "USER.md"
	default:
		return filepath.ToSlash(filepath.Join("memory", "MEMORY.md"))
	}
}

// Title returns the human-readable section title used in prompts.
func (t Target) Title() string {
	switch t {
	case TargetUser:
		return "User Profile"
	default:
		return "Long-term Memory"
	}
}

// DefaultMaxChars returns the default character budget for the target.
func (t Target) DefaultMaxChars() int {
	if t == TargetUser {
		return DefaultUserMaxChars
	}
	return DefaultMaxChars
}

// BackupRelPath returns the workspace-relative path of the previous-version backup.
func (t Target) BackupRelPath() string {
	name := "MEMORY.md"
	if t == TargetUser {
		name = "USER.md"
	}
	return filepath.ToSlash(filepath.Join("memory", ".backups", name))
}

// Error is a structured memory write error. Kind classifies it
// (invalid_target, invalid_ops, no_match, ambiguous_match, duplicate,
// over_budget, screened, restore_missing, io). For over_budget, Used, Max,
// Free and Entries carry the actionable payload.
type Error struct {
	Kind    string
	Message string
	Used    int
	Max     int
	Free    int
	Entries []string
}

// Error implements the error interface.
func (e *Error) Error() string { return e.Message }

func newError(kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Document is one target's entry list together with its budget metadata.
type Document struct {
	Target   Target
	Path     string
	Entries  []string
	MaxChars int
	Legacy   bool
	Existed  bool
}

// Usage returns the rune count of the canonical serialized entries and
// separators (no trailing newline, no header).
func (d *Document) Usage() int {
	return utf8.RuneCountInString(strings.Join(d.Entries, "\n"+EntrySeparator+"\n"))
}

// Percent returns the integer percentage of the budget used.
func (d *Document) Percent() int {
	max := d.MaxChars
	if max <= 0 {
		max = d.Target.DefaultMaxChars()
	}
	return d.Usage() * 100 / max
}

// OverBudget reports whether the entries exceed the character budget.
func (d *Document) OverBudget() bool {
	max := d.MaxChars
	if max <= 0 {
		max = d.Target.DefaultMaxChars()
	}
	return d.Usage() > max
}

// Serialize returns the canonical file content for the entries.
func (d *Document) Serialize() string {
	return SerializeEntries(d.Entries)
}

// SerializeEntries joins entries into the canonical §-delimited file content.
func SerializeEntries(entries []string) string {
	cleaned := make([]string, 0, len(entries))
	for _, entry := range entries {
		entry = strings.TrimSpace(entry)
		if entry != "" {
			cleaned = append(cleaned, entry)
		}
	}
	if len(cleaned) == 0 {
		return ""
	}
	return strings.Join(cleaned, "\n"+EntrySeparator+"\n") + "\n"
}

// SplitEntries parses file content into entries. A line containing only § is
// the entry delimiter. Content without any delimiter line is one legacy entry.
// The bool result reports whether the content was legacy (no delimiter line).
func SplitEntries(content string) ([]string, bool) {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	hasDelimiter := false
	var entries []string
	var current []string
	flush := func() {
		if entry := strings.TrimSpace(strings.Join(current, "\n")); entry != "" {
			entries = append(entries, entry)
		}
		current = nil
	}
	for _, line := range lines {
		if strings.TrimSpace(line) == EntrySeparator {
			hasDelimiter = true
			flush()
			continue
		}
		current = append(current, line)
	}
	flush()
	if hasDelimiter {
		return entries, false
	}
	if len(entries) == 0 {
		return nil, false
	}
	return entries, true
}

// Store provides locked access to the workspace's managed memory files.
type Store struct {
	workspace string
	mu        sync.Mutex
}

// NewStore creates a Store rooted at a workspace directory.
func NewStore(workspace string) *Store {
	return &Store{workspace: workspace}
}

// Workspace returns the workspace root.
func (s *Store) Workspace() string { return s.workspace }

// Path returns the absolute path of a target file.
func (s *Store) Path(target Target) (string, error) {
	if !target.Valid() {
		return "", newError("invalid_target", "unknown memory target %q (want %q or %q)", target, TargetMemory, TargetUser)
	}
	return filepath.Join(s.workspace, filepath.FromSlash(target.RelPath())), nil
}

// ManagedPaths returns the absolute paths of both managed memory files.
func (s *Store) ManagedPaths() []string {
	paths := make([]string, 0, 2)
	for _, target := range []Target{TargetMemory, TargetUser} {
		if p, err := s.Path(target); err == nil {
			paths = append(paths, p)
		}
	}
	return paths
}

func resolveMaxChars(target Target, maxChars int) int {
	if maxChars > 0 {
		return maxChars
	}
	return target.DefaultMaxChars()
}

// Load reads a target file without modifying it. A missing file yields an
// empty document; a file without a § delimiter line loads as one legacy entry.
func (s *Store) Load(target Target, maxChars int) (*Document, error) {
	if !target.Valid() {
		return nil, newError("invalid_target", "unknown memory target %q (want %q or %q)", target, TargetMemory, TargetUser)
	}
	path, err := s.Path(target)
	if err != nil {
		return nil, err
	}
	maxChars = resolveMaxChars(target, maxChars)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Document{Target: target, Path: path, MaxChars: maxChars}, nil
		}
		return nil, newError("io", "read %s: %v", target.RelPath(), err)
	}
	entries, legacy := SplitEntries(string(data))
	return &Document{
		Target:   target,
		Path:     path,
		Entries:  entries,
		MaxChars: maxChars,
		Legacy:   legacy,
		Existed:  true,
	}, nil
}

// Save writes the document to its target path atomically.
func (s *Store) Save(doc *Document) error {
	if doc == nil || !doc.Target.Valid() {
		return newError("invalid_target", "cannot save invalid memory document")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path, err := s.Path(doc.Target)
	if err != nil {
		return err
	}
	doc.Path = path
	if doc.MaxChars <= 0 {
		doc.MaxChars = doc.Target.DefaultMaxChars()
	}
	return s.saveLocked(doc)
}

func (s *Store) saveLocked(doc *Document) error {
	if err := fileutil.WriteFileAtomic(doc.Path, []byte(doc.Serialize()), 0o600); err != nil {
		return newError("io", "write %s: %v", doc.Target.RelPath(), err)
	}
	return nil
}

func cloneDocument(doc *Document) *Document {
	cp := *doc
	cp.Entries = append([]string(nil), doc.Entries...)
	return &cp
}
