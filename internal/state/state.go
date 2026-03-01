package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// RepositoryStatus represents the sync state of a repository.
type RepositoryStatus string

const (
	StatusPending       RepositoryStatus = "pending"
	StatusActive        RepositoryStatus = "active"
	StatusRemoteDeleted RepositoryStatus = "remote-deleted"
	StatusError         RepositoryStatus = "error"
	StatusAuthPaused    RepositoryStatus = "auth-paused"
)

// SyncRecord captures the outcome of a single sync attempt.
type SyncRecord struct {
	Timestamp       time.Time `json:"timestamp"`
	Outcome         string    `json:"outcome"` // success, no-change, error, skipped
	DurationMs      int64     `json:"duration_ms"`
	Error           string    `json:"error,omitempty"`
	BranchesUpdated []string  `json:"branches_updated,omitempty"`
}

// Repository represents a tracked GitHub repository.
type Repository struct {
	Name          string           `json:"name"`
	FullName      string           `json:"full_name"`
	LocalPath     string           `json:"local_path"`
	SSHURL        string           `json:"ssh_url"`
	HTTPSURL      string           `json:"https_url"`
	Status        RepositoryStatus `json:"status"`
	IsPrivate     bool             `json:"is_private"`
	IsFork        bool             `json:"is_fork"`
	IsArchived    bool             `json:"is_archived"`
	RemoteExists  bool             `json:"remote_exists"`
	FirstClonedAt time.Time        `json:"first_cloned_at,omitempty"`
	LastSyncAt    time.Time        `json:"last_sync_at,omitempty"`
	LastSyncError string           `json:"last_sync_error,omitempty"`
	SyncHistory   []SyncRecord     `json:"sync_history,omitempty"`
}

// SyncState is the full persisted state written to state.json.
type SyncState struct {
	mu          sync.RWMutex `json:"-"`
	Version     int          `json:"version"`
	Owner       string       `json:"owner"`
	LastCycleAt time.Time    `json:"last_cycle_at,omitempty"`
	Repos       []Repository `json:"repos"`
	AuthOk      bool         `json:"auth_ok"`
}

// RLock acquires a read lock on the state.
func (s *SyncState) RLock() { s.mu.RLock() }

// RUnlock releases a read lock on the state.
func (s *SyncState) RUnlock() { s.mu.RUnlock() }

// Lock acquires a write lock on the state.
func (s *SyncState) Lock() { s.mu.Lock() }

// Unlock releases a write lock on the state.
func (s *SyncState) Unlock() { s.mu.Unlock() }

// statePath returns the path to state.json inside backupDir.
func statePath(backupDir string) string {
	return filepath.Join(backupDir, "state.json")
}

// Load reads state.json from backupDir. Returns an empty SyncState if the file
// does not exist (first run).
func Load(backupDir string) (*SyncState, error) {
	path := statePath(backupDir)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &SyncState{Version: 1, AuthOk: true}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading state file: %w", err)
	}
	var s SyncState
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parsing state file: %w", err)
	}
	s.AuthOk = true // reset auth on load; will be checked at first cycle
	return &s, nil
}

// Save atomically writes the state to <backupDir>/state.json using a
// temp-file + rename pattern to prevent partial writes on crash.
func (s *SyncState) Save(backupDir string) error {
	s.mu.RLock()
	data, err := json.MarshalIndent(s, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return fmt.Errorf("marshalling state: %w", err)
	}

	tmpPath := filepath.Join(backupDir, ".state.tmp")
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return fmt.Errorf("writing temp state file: %w", err)
	}
	if err := os.Rename(tmpPath, statePath(backupDir)); err != nil {
		return fmt.Errorf("renaming state file: %w", err)
	}
	return nil
}

// FindRepo returns a pointer to the repo with the given name, or nil.
// Caller must hold at least an RLock.
func (s *SyncState) FindRepo(name string) *Repository {
	for i := range s.Repos {
		if s.Repos[i].Name == name {
			return &s.Repos[i]
		}
	}
	return nil
}

// UpsertRepo adds the repo if not present, or updates it in place.
// Caller must hold a write Lock.
func (s *SyncState) UpsertRepo(r Repository) {
	for i := range s.Repos {
		if s.Repos[i].Name == r.Name {
			s.Repos[i] = r
			return
		}
	}
	s.Repos = append(s.Repos, r)
}
