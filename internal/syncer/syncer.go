package syncer

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/aistiak/github-backup-tool/internal/github"
	"github.com/aistiak/github-backup-tool/internal/config"
	"github.com/aistiak/github-backup-tool/internal/state"
	"github.com/rs/zerolog/log"
)

// EventBroadcaster is implemented by the dashboard Hub to receive sync events.
type EventBroadcaster interface {
	Broadcast(eventType string, data any)
}

// nopBroadcaster is used when --web is not set.
type nopBroadcaster struct{}

func (n *nopBroadcaster) Broadcast(string, any) {}

// Syncer orchestrates repo discovery, cloning, and periodic sync.
type Syncer struct {
	cfg  *config.BackupConfiguration
	st   *state.SyncState
	hub  EventBroadcaster
	mu   sync.Mutex
	busy bool
}

// New creates a Syncer. If hub is nil a no-op broadcaster is used.
func New(cfg *config.BackupConfiguration, st *state.SyncState, hub EventBroadcaster) *Syncer {
	if hub == nil {
		hub = &nopBroadcaster{}
	}
	return &Syncer{cfg: cfg, st: st, hub: hub}
}

// InitialClone clones any repositories that are not yet present locally.
func (s *Syncer) InitialClone(ctx context.Context) error {
	repos, err := github.ListRepos(ctx, s.cfg.IncludeForks)
	if err != nil {
		return err
	}

	owner := ""
	if len(repos) > 0 {
		parts := splitOwner(repos[0].FullName)
		owner = parts
	}

	s.st.Lock()
	s.st.Owner = owner
	s.st.Unlock()

	for _, remote := range repos {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		localPath := LocalPath(s.cfg.BackupDir, remote.Name)

		s.st.RLock()
		existing := s.st.FindRepo(remote.Name)
		alreadyCloned := existing != nil && existing.Status != state.StatusPending
		s.st.RUnlock()

		if alreadyCloned {
			// Check if directory actually exists (state might be stale)
			if _, err := os.Stat(localPath); err == nil {
				log.Debug().Str("repo", remote.Name).Msg("already cloned, skipping initial clone")
				continue
			}
		}

		cloneURL := github.CloneURL(remote, s.cfg.UseSSH)
		log.Info().Str("repo", remote.Name).Str("url", cloneURL).Msg("cloning")

		if err := CloneMirror(ctx, cloneURL, localPath); err != nil {
			log.Warn().Str("repo", remote.Name).Err(err).Msg("clone failed, skipping")
			s.st.Lock()
			s.st.UpsertRepo(state.Repository{
				Name:         remote.Name,
				FullName:     remote.FullName,
				LocalPath:    localPath,
				SSHURL:       remote.SSHURL,
				HTTPSURL:     remote.HTTPSURL,
				Status:       state.StatusError,
				IsPrivate:    remote.IsPrivate,
				IsFork:       remote.IsFork,
				IsArchived:   remote.IsArchived,
				RemoteExists: true,
				LastSyncError: err.Error(),
			})
			s.st.Unlock()
			continue
		}

		now := time.Now()
		s.st.Lock()
		s.st.UpsertRepo(state.Repository{
			Name:          remote.Name,
			FullName:      remote.FullName,
			LocalPath:     localPath,
			SSHURL:        remote.SSHURL,
			HTTPSURL:      remote.HTTPSURL,
			Status:        state.StatusActive,
			IsPrivate:     remote.IsPrivate,
			IsFork:        remote.IsFork,
			IsArchived:    remote.IsArchived,
			RemoteExists:  true,
			FirstClonedAt: now,
			LastSyncAt:    now,
		})
		s.st.Unlock()
		log.Info().Str("repo", remote.Name).Msg("cloned successfully")
	}

	if err := s.st.Save(s.cfg.BackupDir); err != nil {
		log.Error().Err(err).Msg("saving state after initial clone")
	}
	return nil
}

// RunCycle performs one full sync cycle: discover remote repos, update
// remote-deleted status, then sync all active repos with a worker pool.
func (s *Syncer) RunCycle(ctx context.Context) error {
	started := time.Now()

	remotes, err := github.ListRepos(ctx, s.cfg.IncludeForks)
	if err != nil {
		return err
	}

	// Build set of remote repo names
	remoteSet := make(map[string]struct{}, len(remotes))
	for _, r := range remotes {
		remoteSet[r.Name] = struct{}{}
	}

	// Mark remote-deleted repos
	s.st.Lock()
	for i := range s.st.Repos {
		r := &s.st.Repos[i]
		if r.Status == state.StatusActive {
			if _, ok := remoteSet[r.Name]; !ok {
				log.Info().Str("repo", r.Name).Msg("no longer on remote — preserving local copy")
				r.Status = state.StatusRemoteDeleted
				r.RemoteExists = false
			}
		}
	}
	s.st.Unlock()

	// Collect repos to sync
	s.st.RLock()
	var toSync []state.Repository
	for _, r := range s.st.Repos {
		if r.Status == state.StatusActive || r.Status == state.StatusError {
			toSync = append(toSync, r)
		}
	}
	s.st.RUnlock()

	workers := s.cfg.Workers
	if workers < 1 {
		workers = 4
	}

	type result struct {
		name    string
		changed bool
		err     error
		dur     time.Duration
	}

	jobs := make(chan state.Repository, len(toSync))
	results := make(chan result, len(toSync))

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for repo := range jobs {
				start := time.Now()
				changed, err := RemoteUpdate(ctx, repo.LocalPath)
				results <- result{
					name:    repo.Name,
					changed: changed,
					err:     err,
					dur:     time.Since(start),
				}
			}
		}()
	}

	for _, r := range toSync {
		jobs <- r
	}
	close(jobs)

	go func() {
		wg.Wait()
		close(results)
	}()

	var synced, noChange, errors int
	for res := range results {
		now := time.Now()
		durationMs := res.dur.Milliseconds()

		s.st.Lock()
		repo := s.st.FindRepo(res.name)
		if repo == nil {
			s.st.Unlock()
			continue
		}

		rec := state.SyncRecord{
			Timestamp:  now,
			DurationMs: durationMs,
		}

		if res.err != nil {
			repo.Status = state.StatusError
			repo.LastSyncError = res.err.Error()
			rec.Outcome = "error"
			rec.Error = res.err.Error()
			errors++
			log.Error().Str("repo", res.name).Err(res.err).Msg("sync failed")
		} else if res.changed {
			repo.Status = state.StatusActive
			repo.LastSyncAt = now
			repo.LastSyncError = ""
			rec.Outcome = "success"
			synced++
			log.Info().Str("repo", res.name).Msg("synced")
		} else {
			repo.Status = state.StatusActive
			repo.LastSyncAt = now
			repo.LastSyncError = ""
			rec.Outcome = "no-change"
			noChange++
			log.Debug().Str("repo", res.name).Msg("no change")
		}

		// Cap sync history
		repo.SyncHistory = append([]state.SyncRecord{rec}, repo.SyncHistory...)
		if len(repo.SyncHistory) > s.cfg.MaxHistory {
			repo.SyncHistory = repo.SyncHistory[:s.cfg.MaxHistory]
		}
		s.st.Unlock()

		// Broadcast individual repo update
		s.hub.Broadcast("repo-update", map[string]any{
			"name":          res.name,
			"status":        string(s.st.FindRepo(res.name).Status),
			"last_sync":     now,
			"remote_exists": true,
			"last_error":    repo.LastSyncError,
		})
	}

	s.st.LastCycleAt = time.Now()
	if err := s.st.Save(s.cfg.BackupDir); err != nil {
		log.Error().Err(err).Msg("saving state after sync cycle")
	}

	dur := time.Since(started)
	log.Info().
		Int("synced", synced).
		Int("no_change", noChange).
		Int("errors", errors).
		Dur("duration", dur).
		Msg("sync cycle complete")

	s.hub.Broadcast("sync-cycle", map[string]any{
		"started_at":  started,
		"duration_ms": dur.Milliseconds(),
		"total":       len(toSync),
		"synced":      synced,
		"skipped":     noChange,
		"errors":      errors,
	})

	return nil
}

// Start runs the initial clone pass then the interval sync loop.
// It returns when ctx is cancelled.
func (s *Syncer) Start(ctx context.Context) error {
	if err := s.InitialClone(ctx); err != nil {
		log.Error().Err(err).Msg("initial clone failed")
	}

	ticker := time.NewTicker(s.cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			s.mu.Lock()
			if s.busy {
				s.mu.Unlock()
				log.Warn().Msg("previous sync cycle still running, skipping tick")
				continue
			}
			s.busy = true
			s.mu.Unlock()

			// Check auth before every cycle
			if err := github.CheckAuth(ctx); err != nil {
				log.Error().Msg("[AUTH ERROR] GitHub session expired — run 'gh auth login' to reconnect")
				s.st.Lock()
				s.st.AuthOk = false
				s.st.Unlock()
				s.hub.Broadcast("auth-alert", map[string]string{
					"message": "GitHub authentication expired — run 'gh auth login' to reconnect",
				})
				s.mu.Lock()
				s.busy = false
				s.mu.Unlock()
				continue
			}

			s.st.Lock()
			s.st.AuthOk = true
			s.st.Unlock()

			go func() {
				defer func() {
					s.mu.Lock()
					s.busy = false
					s.mu.Unlock()
				}()
				if err := s.RunCycle(ctx); err != nil {
					log.Error().Err(err).Msg("sync cycle error")
				}
			}()
		}
	}
}

// splitOwner returns the owner portion of a "owner/repo" full name.
func splitOwner(fullName string) string {
	for i, c := range fullName {
		if c == '/' {
			return fullName[:i]
		}
	}
	return fullName
}
