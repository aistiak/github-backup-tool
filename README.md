# github-backup

A CLI tool that mirrors all your GitHub repositories to a local directory and keeps them up to date automatically. Local copies are never deleted — even if you remove a repository from GitHub.

## Features

- Clones all repositories (public and private) as full mirrors with all branches
- Syncs changes on a configurable interval (default: 30 minutes)
- Preserves local copies when remote repositories are deleted
- Interactive first-run setup — no manual config editing needed
- Optional browser dashboard (`--web`) with real-time sync status
- Re-authentication alerts when your GitHub session expires

## Prerequisites

You need `git` and the [GitHub CLI (`gh`)](https://cli.github.com/) installed and authenticated.

**macOS**
```bash
brew install git gh
gh auth login
```

**Linux (Debian/Ubuntu)**
```bash
sudo apt install git gh
gh auth login
```

**Linux (Fedora/RHEL)**
```bash
sudo dnf install git gh
gh auth login
```

**Windows**
```powershell
winget install git
winget install gh
gh auth login
```

Verify everything is ready:
```bash
github-backup check
```

---

## Installation

### From source (recommended for now)

Requires [Go 1.22+](https://go.dev/dl/).

```bash
git clone https://github.com/aistiak/github-backup-tool.git
cd github-backup-tool
go install ./cmd/github-backup
```

This places the `github-backup` binary in `$(go env GOPATH)/bin`.

Add that directory to your `PATH` if it isn't already:

```bash
# bash / zsh — add to ~/.bashrc or ~/.zshrc
export PATH="$PATH:$(go env GOPATH)/bin"
```

Then reload your shell (`source ~/.zshrc`) and confirm:

```bash
github-backup --version
```

### go install (once published)

```bash
go install github.com/aistiak/github-backup-tool/cmd/github-backup@latest
```

---

## Quick start

Run the tool for the first time — it will ask where to save your backups:

```bash
github-backup start
```

```
No configuration found.
Backup directory [/Users/yourname]: /Users/yourname/github-backups
```

Press **Enter** to accept the default, or type a path. The tool creates the directory, writes a config file to `~/.config/github-backup/config.toml`, and immediately starts cloning all your repositories.

---

## Usage

### Start the sync daemon

```bash
github-backup start
```

Runs the initial clone pass, then checks for changes every 30 minutes. Stop with `Ctrl+C`.

### Run a one-time backup (no daemon)

```bash
github-backup start --once
```

Useful for cron jobs or scripts.

### Change the sync interval

```bash
github-backup start --interval 15m
```

### Start with the web dashboard

```bash
github-backup start --web
```

Then open [http://localhost:8080](http://localhost:8080). The dashboard shows all repositories with their sync status and updates in real time.

```bash
github-backup start --web --port 9000   # use a different port
```

### Check current status

```bash
github-backup status                        # table view
github-backup status --format json          # JSON output
github-backup status --filter remote-deleted  # repos deleted from GitHub but kept locally
github-backup status --filter error          # repos that failed to sync
```

### Include forked repositories

Forks are excluded by default:
```bash
github-backup start --include-forks
```

### Use SSH instead of HTTPS

```bash
github-backup start --ssh
```

### Control parallel workers

```bash
github-backup start --workers 8   # default is 4
```

### Run the dependency check

```bash
github-backup check
```

---

## Configuration

The config file is created automatically on first run at:
- **macOS/Linux**: `~/.config/github-backup/config.toml`
- **Windows**: `%APPDATA%\github-backup\config.toml`

You can also copy `config.toml.example` and pass a custom path:

```bash
github-backup start --config /path/to/config.toml
```

**Full config reference** (`config.toml.example`):
```toml
backup_dir = "/Users/yourname/github-backups"
interval   = "30m"    # e.g. "15m", "1h", "2h30m"
web_port   = 8080

[log]
level = "info"        # debug, info, warn, error
file  = "backup.log"  # relative to backup_dir; leave empty to disable
```

All options can also be set via flags or environment variables:

| Flag | Env var | Description |
|---|---|---|
| `--config` | `GITHUB_BACKUP_CONFIG` | Config file path |
| `--backup-dir` | `GITHUB_BACKUP_DIR` | Override backup directory |
| `--log-level` | `GITHUB_BACKUP_LOG_LEVEL` | Log verbosity |

---

## Backup directory layout

```
/Users/yourname/github-backups/
├── state.json              ← sync state (do not delete)
├── backup.log              ← JSON log (if configured)
├── my-repo.git/            ← bare mirror of github.com/you/my-repo
├── another-repo.git/       ← bare mirror of another repo
└── old-deleted-repo.git/   ← preserved mirror (remote was deleted)
```

Each `.git` directory is a complete bare mirror. You can clone from it locally:

```bash
git clone /Users/yourname/github-backups/my-repo.git ./restored-repo
```

---

## Development

### Prerequisites

- Go 1.22+
- `git` and `gh` (authenticated) for integration testing

### Run from source

```bash
# Clone the repo
git clone https://github.com/aistiak/github-backup-tool.git
cd github-backup-tool

# Run directly without building (recompiles on each run)
go run ./cmd/github-backup check
go run ./cmd/github-backup start --once --backup-dir /tmp/test-backup
go run ./cmd/github-backup start --web --log-level debug
```

### Build the binary

```bash
go build -o github-backup ./cmd/github-backup
./github-backup --version
```

### Build with version tag

```bash
go build -ldflags "-X main.version=0.1.0" -o github-backup ./cmd/github-backup
./github-backup --version
# github-backup 0.1.0
```

### Run tests

```bash
go test ./...
```

### Project structure

```
cmd/github-backup/   ← entry point (produces the github-backup binary)
cmd/backup/          ← CLI subcommands (root, start, status, check)
internal/checker/    ← dependency detection + OS-specific install messages
internal/config/     ← TOML load/write, defaults, Exists()
internal/setup/      ← first-run wizard: CLI prompt + web form handler
internal/github/     ← gh subprocess wrappers (repo list, auth check)
internal/syncer/     ← git clone/update, worker pool, ticker daemon
internal/state/      ← JSON state file, atomic persistence, RWMutex
internal/dashboard/  ← HTTP server, SSE hub, HTMX+Alpine templates
```

### Linting

```bash
go vet ./...
```

---

## Behaviour notes

**Deleted repositories**: If you delete a repo from GitHub, the local mirror is kept. On the next sync the tool marks it `remote-deleted` in `state.json` and skips it in future cycles.

**Renamed repositories**: Treated as a new repository (re-cloned under the new name). The old local copy is preserved as if its remote were deleted.

**Auth expiry**: If your `gh` session expires while the daemon is running, sync cycles are paused and a `[AUTH ERROR]` message is printed. Run `gh auth login` in another terminal — the daemon resumes on the next cycle automatically.

**Rate limits**: If the GitHub API rate limit is hit, the current cycle fails gracefully and retries on the next interval.
