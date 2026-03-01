# CLI Contract: github-backup-tool

**Feature**: 001-github-backup
**Date**: 2026-03-01

This document defines the complete CLI interface contract: all commands, flags, exit codes, environment variables, and config file schema that the tool exposes to users and scripts.

---

## Binary Name

```
github-backup
```

---

## Global Flags

These flags apply to all subcommands.

| Flag | Short | Type | Default | Description |
|---|---|---|---|---|
| `--config` | `-c` | path | `~/.config/github-backup/config.toml` | Path to TOML config file |
| `--backup-dir` | | path | (from config) | Override backup directory |
| `--log-level` | | string | `info` | Log verbosity: `debug`, `info`, `warn`, `error` |
| `--web` | | bool | `false` | Start the web monitoring dashboard |
| `--port` | | int | `8080` | Port for the web dashboard (only when `--web` is set) |
| `--version` | `-v` | | | Print version and exit |
| `--help` | `-h` | | | Show help |

---

## Subcommands

### `github-backup start`

Start the backup daemon. Runs the initial clone pass then begins the sync interval loop. Blocks until interrupted (SIGINT / SIGTERM).

```
github-backup start [flags]
```

**Flags** (in addition to global flags):

| Flag | Type | Default | Description |
|---|---|---|---|
| `--interval` | duration | `30m` | How often to check for remote changes (e.g., `5m`, `1h`) |
| `--once` | bool | `false` | Run one sync cycle then exit (useful for cron / scripts) |

**Startup sequence**:
1. Check for config file at `--config` path (or default location)
2. **If no config found** → enter first-run setup wizard:
   - Without `--web`: interactive CLI prompt (see "First-Run CLI Prompt" below)
   - With `--web`: start HTTP server in setup mode; open browser message printed; user completes form at `http://localhost:<port>/setup`
   - Wizard writes `config.toml` then continues to step 3 in-process (no restart)
3. Run dependency check (git, gh, gh auth) — exit 1 with instructions if any fail
4. Clone any repositories not yet present locally
5. Start interval ticker
6. If `--web`: serve HTTP dashboard on `--port` (switches from setup mode to normal mode if wizard just ran)
7. Block on SIGINT/SIGTERM → graceful shutdown

**First-Run CLI Prompt** (no `--web`, no config file):
```
No configuration found.
Backup directory [/current/working/dir]: _
```
- Empty input accepts the default (current working directory shown in brackets).
- Invalid/unwritable paths print an error and re-prompt.
- Ctrl+C cancels and exits with code 1.

**Example**:
```
github-backup start --interval 15m --web --port 9000
github-backup start --once   # single sync then exit
```

---

### `github-backup status`

Print the current backup state to stdout as a table. Reads from `state.json`; does not start the daemon.

```
github-backup status [flags]
```

**Flags**:

| Flag | Type | Default | Description |
|---|---|---|---|
| `--format` | string | `table` | Output format: `table`, `json` |
| `--filter` | string | `all` | Filter repos: `all`, `active`, `remote-deleted`, `error` |

**Output (table)**:
```
NAME              STATUS          LAST SYNC            REMOTE
my-repo           active          2026-03-01 07:00     ✓
old-project       remote-deleted  2026-02-28 12:00     ✗
broken-repo       error           2026-03-01 06:30     ✓
```

**Output (json)**: Array of Repository objects as defined in `data-model.md`.

---

### `github-backup check`

Run the dependency check only. Prints whether `git`, `gh`, and `gh auth` are ready. Exits 0 if all pass, 1 if any fail.

```
github-backup check
```

**Example output (all pass)**:
```
✓ git    found at /usr/bin/git (git version 2.43.0)
✓ gh     found at /usr/local/bin/gh (gh version 2.45.0)
✓ auth   logged in as aistiak (github.com)
All checks passed.
```

**Example output (gh not installed, macOS)**:
```
✗ gh     not found in PATH

To install the GitHub CLI on macOS:
  brew install gh

After installing, authenticate with:
  gh auth login

Then re-run: github-backup check
```

---

## Exit Codes

| Code | Meaning |
|---|---|
| `0` | Success |
| `1` | General error (config invalid, dependency missing, auth failed) |
| `2` | Usage error (unknown flag, invalid argument) |

---

## Environment Variables

| Variable | Description |
|---|---|
| `GITHUB_BACKUP_DIR` | Override backup directory (lower priority than `--backup-dir` flag) |
| `GITHUB_BACKUP_CONFIG` | Override config file path |
| `GITHUB_BACKUP_LOG_LEVEL` | Override log level |

---

## Config File Schema (TOML)

Default location: `~/.config/github-backup/config.toml`

```toml
# Required: path to the local backup directory
backup_dir = "/Users/username/github-backups"

# How often to check remote repos for changes (Go duration string)
# Examples: "15m", "1h", "2h30m"
interval = "30m"

# Web dashboard port (only used when --web flag is passed)
web_port = 8080

[log]
# Log level: debug, info, warn, error
level = "info"

# Path to structured JSON log file, relative to backup_dir.
# Leave empty to disable file logging.
file = "backup.log"

# Max number of sync records retained per repository
max_history = 20
```

---

## Web Dashboard Endpoints

These endpoints are available when the tool is started with `--web`.

### Setup Mode Endpoints

Active **only** when no config file exists at startup. All non-setup routes redirect to `/setup`.

| Method | Path | Description |
|---|---|---|
| `GET` | `/setup` | Setup wizard HTML page — text field pre-filled with cwd |
| `POST` | `/setup` | Submit backup directory; validates path, writes `config.toml`, responds with `HX-Redirect: /` |
| `GET` | `/static/*` | Embedded static assets (available in both modes) |

**`POST /setup` request body** (form-encoded):
```
backup_dir=/Users/username/my-backups
```

**`POST /setup` success response**:
- HTTP 200
- Header: `HX-Redirect: /`
- Body: empty (HTMX follows the redirect to the dashboard)

**`POST /setup` error response** (invalid path):
- HTTP 200 (HTMX inline swap)
- Body: HTML error message partial, swapped into the form's error container

### Normal Mode Endpoints

Active once config is loaded (either from file at startup or written by the wizard).

| Method | Path | Description |
|---|---|---|
| `GET` | `/` | Full dashboard HTML page (repo table, status, auth alert) |
| `GET` | `/events` | SSE stream (`text/event-stream`) — real-time updates |
| `GET` | `/partials/repos` | HTML partial of the full repo table (for HTMX polling fallback) |
| `GET` | `/static/*` | Embedded static assets (HTMX, Alpine.js, CSS) |

### SSE Event Types

All events are delivered on `GET /events`.

#### `repo-update`

Fired after each repository sync attempt.

```json
{
  "name": "my-repo",
  "status": "active",
  "last_sync": "2026-03-01T07:00:00Z",
  "remote_exists": true,
  "last_error": ""
}
```

#### `auth-alert`

Fired when `gh auth status` returns a non-zero exit code during a sync cycle. All syncs are paused.

```json
{
  "message": "GitHub authentication expired — run 'gh auth login' to reconnect"
}
```

#### `sync-cycle`

Fired when a full sync cycle completes.

```json
{
  "started_at": "2026-03-01T07:00:00Z",
  "duration_ms": 4200,
  "total": 42,
  "synced": 38,
  "skipped": 3,
  "errors": 1
}
```

#### `connected`

Fired immediately when a browser connects to the SSE stream. Payload is `{}`. Used by the frontend to confirm the connection is live before showing the real-time indicator.
