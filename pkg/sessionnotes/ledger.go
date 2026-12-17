package sessionnotes

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

// ObserverPassType is the JSONL record type for one observer pass.
const ObserverPassType = "observer_pass"

const storeLockShards = 64

var storeLocks [storeLockShards]sync.Mutex

// Observation is one validated notebook record with provenance.
type Observation struct {
	ID            string `json:"id"`
	Content       string `json:"content"`
	SourceIndices []int  `json:"source_indices"`
}

// ObserverPass is one append-only ledger line covering a source chunk.
type ObserverPass struct {
	Type           string        `json:"type"`
	CoveredThrough int           `json:"covered_through"`
	CreatedAt      time.Time     `json:"created_at"`
	Observations   []Observation `json:"observations"`
}

// Projection is the deduplicated view of all loaded passes.
type Projection struct {
	Observations []Observation
	Coverage     int
}

// Store manages one session's notebook sidecar file.
type Store struct {
	path string
}

// NewStore creates a notebook store for the given sidecar path.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// Path returns the sidecar path.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func lockForPath(path string) *sync.Mutex {
	h := fnv.New32a()
	_, _ = h.Write([]byte(path))
	return &storeLocks[h.Sum32()%storeLockShards]
}

// ObservationID derives the deterministic 12-hex id for an observation.
func ObservationID(sessionKey, content string, sourceIndices []int) string {
	indices := normalizeIndices(sourceIndices)
	h := sha256.New()
	_, _ = h.Write([]byte(sessionKey))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(content))
	_, _ = h.Write([]byte{0})
	for i, idx := range indices {
		if i > 0 {
			_, _ = h.Write([]byte(","))
		}
		_, _ = h.Write([]byte(strconv.Itoa(idx)))
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// ValidObservationID reports whether id is 12 lowercase hex characters.
func ValidObservationID(id string) bool {
	if len(id) != 12 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func normalizeIndices(indices []int) []int {
	if len(indices) == 0 {
		return nil
	}
	out := append([]int(nil), indices...)
	sort.Ints(out)
	n := 0
	for _, idx := range out {
		if n > 0 && out[n-1] == idx {
			continue
		}
		out[n] = idx
		n++
	}
	return out[:n]
}

// Append writes one observer pass as a single JSONL line. Empty pass type and
// zero creation time are filled in; missing observation ids are derived.
func (s *Store) Append(sessionKey string, pass ObserverPass) error {
	if s == nil || s.path == "" {
		return nil
	}
	mu := lockForPath(s.path)
	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	if pass.Type == "" {
		pass.Type = ObserverPassType
	}
	if pass.CreatedAt.IsZero() {
		pass.CreatedAt = time.Now().UTC()
	}
	if pass.Observations == nil {
		pass.Observations = []Observation{}
	}
	for i := range pass.Observations {
		obs := &pass.Observations[i]
		obs.SourceIndices = normalizeIndices(obs.SourceIndices)
		if obs.ID == "" {
			obs.ID = ObservationID(sessionKey, obs.Content, obs.SourceIndices)
		}
	}
	line, err := json.Marshal(pass)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(line)
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	return cerr
}

// Load reads valid observer passes, skipping malformed and unknown lines.
func (s *Store) Load() ([]ObserverPass, error) {
	if s == nil || s.path == "" {
		return nil, nil
	}
	mu := lockForPath(s.path)
	mu.Lock()
	defer mu.Unlock()
	return s.loadLocked()
}

func (s *Store) loadLocked() ([]ObserverPass, error) {
	f, err := os.Open(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var passes []ObserverPass
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var pass ObserverPass
		if err := json.Unmarshal(line, &pass); err != nil {
			continue
		}
		if pass.Type != ObserverPassType {
			continue
		}
		passes = append(passes, pass)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return passes, nil
}

// Project returns the deduplicated observation list and coverage frontier.
func (s *Store) Project() (Projection, error) {
	if s == nil || s.path == "" {
		return Projection{Observations: []Observation{}, Coverage: -1}, nil
	}
	mu := lockForPath(s.path)
	mu.Lock()
	defer mu.Unlock()
	passes, err := s.loadLocked()
	if err != nil {
		return Projection{}, err
	}
	seen := make(map[string]struct{})
	proj := Projection{Observations: []Observation{}, Coverage: -1}
	for _, pass := range passes {
		if pass.CoveredThrough > proj.Coverage {
			proj.Coverage = pass.CoveredThrough
		}
		for _, obs := range pass.Observations {
			if obs.ID == "" {
				continue
			}
			if _, ok := seen[obs.ID]; ok {
				continue
			}
			seen[obs.ID] = struct{}{}
			proj.Observations = append(proj.Observations, obs)
		}
	}
	return proj, nil
}

// Lookup finds an observation by id in the current projection.
func (s *Store) Lookup(id string) (Observation, bool, error) {
	proj, err := s.Project()
	if err != nil {
		return Observation{}, false, err
	}
	for _, obs := range proj.Observations {
		if obs.ID == id {
			return obs, true, nil
		}
	}
	return Observation{}, false, nil
}

// Remove deletes the sidecar file if present.
func (s *Store) Remove() error {
	if s == nil || s.path == "" {
		return nil
	}
	mu := lockForPath(s.path)
	mu.Lock()
	defer mu.Unlock()
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
