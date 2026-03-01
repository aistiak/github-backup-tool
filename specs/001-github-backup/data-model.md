# Data Model: GitHub Account Backup Tool

**Feature**: 001-github-backup
**Date**: 2026-03-01

---

## Entities

### Repository

Represents a GitHub repository being tracked by the backup tool. The primary entity.

| Field | Type | Description |
|---|---|---|
| `name` | string | Repository name as it appears on GitHub (e.g., `my-repo`) |
| `full_name` | string | `owner/repo` qualified name (e.g., `aistiak/my-repo`) |
| `local_path` | string | Absolute path to the local mirror directory (e.g., `/backups/my-repo.git`) |
| `ssh_url` | string | SSH clone URL (`git@github.com:owner/repo.git`) used for cloning |
| `https_url` | string | HTTPS URL (`https://github.com/owner/repo`) for display |
| `status` | RepositoryStatus | Current sync status (see enum below) |
| `is_private` | bool | Whether the remote repository is/was private |
| `is_fork` | bool | Whether the repository is/was a fork |
| `is_archived` | bool | Whether the remote repository is/was archived on GitHub |
| `remote_exists` | bool | Whether the repository still exists on GitHub at last check |
| `first_cloned_at` | timestamp | When the local mirror was first created |
| `last_sync_at` | timestamp | Timestamp of the last successful sync attempt |
| `last_sync_error` | string | Error message from the last failed sync attempt; empty on success |
| `sync_history` | []SyncRecord | Last N sync records for this repository (N configurable; default 20) |

### RepositoryStatus (enum)

| Value | Meaning |
|---|---|
| `pending` | Discovered from GitHub but not yet cloned locally |
| `active` | Cloned locally and remote still exists; normal sync in progress |
| `remote-deleted` | Remote no longer exists on GitHub; local copy preserved, sync skipped |
| `error` | Last sync attempt failed; will retry on next interval |
| `auth-paused` | All syncs paused due to `gh` authentication failure |

### SyncRecord

A log entry for a single sync attempt on a repository.

| Field | Type | Description |
|---|---|---|
| `timestamp` | timestamp | When this sync attempt started |
| `outcome` | string | `success`, `no-change`, `error`, `skipped` |
| `duration_ms` | int | How long the sync took in milliseconds |
| `error` | string | Error message; empty on success |
| `branches_updated` | []string | Branch names that received new commits; empty on no-change |

### BackupConfiguration

User-defined settings loaded at startup from the TOML config file and CLI flags. This entity is also produced by the first-run setup wizard and written to disk as `config.toml`.

| Field | Type | Default | Description |
|---|---|---|---|
| `backup_dir` | string | (from wizard) | Absolute path to the local backup root directory |
| `interval` | duration | `30m` | How often to check for remote changes |
| `web_enabled` | bool | `false` | Whether to start the web dashboard (`--web` flag) |
| `web_port` | int | `8080` | Port for the web dashboard |
| `log_level` | string | `info` | Logging verbosity (`debug`, `info`, `warn`, `error`) |
| `log_file` | string | `""` | Path to structured JSON log file; empty disables file logging |
| `max_history` | int | `20` | Max sync records retained per repository |

### SetupInput

Transient (in-memory only) data collected during the first-run wizard. Not persisted — used to construct a `BackupConfiguration` and write `config.toml`.

| Field | Type | Source | Description |
|---|---|---|---|
| `backup_dir` | string | CLI prompt or web form | Directory chosen by user; defaults to cwd if empty |
| `is_valid` | bool | validation | Whether the path is writable and can be created |
| `validation_error` | string | validation | Human-readable error if `is_valid` is false; empty otherwise |

### SyncState

The full persisted state written to `state.json` inside `backup_dir`.

| Field | Type | Description |
|---|---|---|
| `version` | int | State file format version (for future migrations) |
| `owner` | string | GitHub username whose repos are being backed up |
| `last_cycle_at` | timestamp | When the most recent sync cycle started |
| `repos` | []Repository | All tracked repositories with their full state |
| `auth_ok` | bool | Whether the last gh auth check succeeded |

---

## State Transitions

```
[discovered from gh repo list]
        ↓
    pending
        ↓ (git clone --mirror succeeds)
    active ←──────────────────────────────────┐
        │                                      │
        │ (remote absent from gh repo list)    │ (sync succeeds on next cycle)
        ↓                                      │
  remote-deleted                            error
        │                                      ↑
        │ (local copy preserved; no further    │ (sync fails)
        │  sync attempted)                     │
        └──────────────────────────────────────┘
                                               ↑
                                    auth-paused (all repos)
                                    (resumes when auth restored)
```

---

## Persistence

- **Location**: `<backup_dir>/state.json`
- **Write pattern**: Write to `<backup_dir>/.state.tmp`, then `os.Rename` to `state.json`. This is atomic on POSIX systems; prevents partial writes from corrupting state on crash.
- **Read pattern**: Load at startup; keep in memory; write after each sync cycle or status change.
- **Concurrent access**: The sync goroutine holds a `sync.RWMutex` — write lock during state updates, read lock during dashboard read requests.

---

## Application Mode

The tool operates in one of two runtime modes, determined at startup:

| Mode | Condition | Behaviour |
|---|---|---|
| `setup` | No config file found at startup | CLI prompt or web `/setup` page; no sync, no dashboard |
| `normal` | Config file found (or just written by wizard) | dep check → initial clone → sync ticker → dashboard |

Mode transitions from `setup` → `normal` happen in-process (no restart): the wizard writes `config.toml`, then calls the same startup path that a normal run would follow.

---

## Key Relationships

- One **SetupInput** → produces one **BackupConfiguration** → written as `config.toml`
- One **BackupConfiguration** → many **Repository** entries (all tracked repos for one GitHub account)
- One **Repository** → many **SyncRecord** entries (capped at `max_history`)
- One **SyncState** contains all **Repository** entities and the configuration-derived metadata needed to resume on restart
