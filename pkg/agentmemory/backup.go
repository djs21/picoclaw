package agentmemory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/sipeed/picoclaw/pkg/fileutil"
)

const (
	// AuditFileName is the append-only audit log stored beside MEMORY.md.
	AuditFileName = "memory_audit.jsonl"
)

// AuditRecord is one line of the memory audit log.
type AuditRecord struct {
	Timestamp   string         `json:"timestamp"`
	Target      string         `json:"target"`
	Operations  map[string]int `json:"operations"`
	CharsBefore int            `json:"chars_before"`
	CharsAfter  int            `json:"chars_after"`
	Backup      string         `json:"backup"`
}

func (s *Store) backupPath(target Target) string {
	return filepath.Join(s.workspace, filepath.FromSlash(target.BackupRelPath()))
}

func (s *Store) auditPath() string {
	return filepath.Join(s.workspace, "memory", AuditFileName)
}

// commit backs up the previous raw target content, writes the new target
// content atomically, and appends one audit record. Callers must hold s.mu.
func (s *Store) commit(doc, before *Document, counts map[string]int) error {
	previous, err := readRawFile(doc.Path)
	if err != nil {
		return newError("io", "read %s before backup: %v", doc.Target.RelPath(), err)
	}
	if err := fileutil.WriteFileAtomic(s.backupPath(doc.Target), previous, 0o600); err != nil {
		return newError("io", "write backup %s: %v", doc.Target.BackupRelPath(), err)
	}
	if err := s.saveLocked(doc); err != nil {
		return err
	}
	return s.appendAudit(AuditRecord{
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
		Target:      string(doc.Target),
		Operations:  counts,
		CharsBefore: before.Usage(),
		CharsAfter:  doc.Usage(),
		Backup:      doc.Target.BackupRelPath(),
	})
}

// restoreLocked swaps the target with its previous-version backup, so the
// restore itself becomes undoable, and records the restore in the audit log.
// Callers must hold s.mu.
func (s *Store) restoreLocked(doc *Document, maxChars int) (*Result, error) {
	backupPath := s.backupPath(doc.Target)
	backupRaw, err := os.ReadFile(backupPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, newError("restore_missing",
				"restore: no backup exists for %s; nothing to restore", doc.Target.RelPath())
		}
		return nil, newError("io", "read backup %s: %v", doc.Target.BackupRelPath(), err)
	}
	currentRaw, err := readRawFile(doc.Path)
	if err != nil {
		return nil, newError("io", "read %s before restore: %v", doc.Target.RelPath(), err)
	}
	if err := fileutil.WriteFileAtomic(backupPath, currentRaw, 0o600); err != nil {
		return nil, newError("io", "write backup %s: %v", doc.Target.BackupRelPath(), err)
	}
	if err := fileutil.WriteFileAtomic(doc.Path, backupRaw, 0o600); err != nil {
		return nil, newError("io", "write %s: %v", doc.Target.RelPath(), err)
	}

	entries, legacy := SplitEntries(string(backupRaw))
	after := &Document{
		Target:   doc.Target,
		Path:     doc.Path,
		Entries:  entries,
		MaxChars: maxChars,
		Legacy:   legacy,
		Existed:  true,
	}
	counts := map[string]int{"restore": 1}
	if err := s.appendAudit(AuditRecord{
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
		Target:      string(doc.Target),
		Operations:  counts,
		CharsBefore: doc.Usage(),
		CharsAfter:  after.Usage(),
		Backup:      doc.Target.BackupRelPath(),
	}); err != nil {
		return nil, err
	}
	return &Result{Doc: after, Before: doc, Counts: counts}, nil
}

func (s *Store) appendAudit(record AuditRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return newError("io", "encode audit record: %v", err)
	}
	path := s.auditPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return newError("io", "create memory dir: %v", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return newError("io", "open audit log: %v", err)
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		_ = f.Close()
		return newError("io", "append audit log: %v", err)
	}
	if err := f.Close(); err != nil {
		return newError("io", "close audit log: %v", err)
	}
	return nil
}

func readRawFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return data, nil
}
