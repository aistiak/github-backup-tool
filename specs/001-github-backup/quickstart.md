# Quickstart Guide: GitHub Account Backup Tool

**Feature**: 001-github-backup
**Date**: 2026-03-01

---

## Prerequisites

The tool requires two external programs. It will check for both on startup and print instructions if either is missing.

| Dependency | Minimum version | Install |
|---|---|---|
| `git` | 2.x | See below |
| `gh` (GitHub CLI) | 2.x | See below |

### Install git

**macOS**:
```bash
brew install git
```

**Linux (Debian/Ubuntu)**:
```bash
sudo apt install git
```

**Linux (Fedora/RHEL)**:
```bash
sudo dnf install git
```

**Windows**:
```powershell
winget install git
```

### Install gh (GitHub CLI)

**macOS**:
```bash
brew install gh
```

**Linux (Debian/Ubuntu)**:
```bash
sudo apt install gh
```

**Linux (Fedora/RHEL)**:
```bash
sudo dnf install gh
```

**Windows**:
```powershell
winget install gh
```

### Authenticate gh

After installing `gh`, log in once:

```bash
gh auth login
```

Follow the prompts to authenticate with your GitHub account. The tool uses `gh`'s existing session — you never need to provide a token to the backup tool directly.

---

## Installation

### From source

```bash
go install github.com/aistiak/github-backup-tool@latest
```

This places the `github-backup` binary in `$(go env GOPATH)/bin`. Ensure that directory is in your PATH.

### Verify installation

```bash
github-backup --version
```

---

## First run — no config needed

There is no manual config file creation step. On the first run, the tool detects the missing configuration and walks you through setup.

### CLI mode (no `--web`)

```bash
github-backup start
```

You will see:

```
No configuration found.
Backup directory [/current/working/dir]: _
```

- Press **Enter** to accept the current directory shown in brackets.
- Or type a different absolute path (e.g., `/Users/yourname/github-backups`) and press Enter.
- If the directory does not exist, the tool creates it.
- If the path is invalid or not writable, you will be re-prompted.

After you confirm a directory, the tool writes `~/.config/github-backup/config.toml` and immediately begins the initial clone — no restart needed.

### Web mode (`--web`)

```bash
github-backup start --web
```

You will see:

```
No configuration found. Open http://localhost:8080 to complete setup.
```

Open your browser to `http://localhost:8080`. You will land on the setup wizard page:

- A text field pre-filled with the current working directory
- A **Start backup** button

Submit the form and the tool writes the config, then redirects you to the live dashboard automatically — no restart, no terminal interaction needed.

---

## Run a dependency check (optional)

To verify prerequisites before the first run:

```bash
github-backup check
```

Expected output:
```
✓ git    found at /usr/bin/git (git version 2.43.0)
✓ gh     found at /usr/local/bin/gh (gh version 2.45.0)
✓ auth   logged in as yourname (github.com)
All checks passed.
```

If any check fails, the tool prints the specific install or auth command needed. The `start` command also runs this check automatically.

---

## Run an initial backup (one-shot)

To perform a single sync and exit (useful for cron jobs or scripts after first-run setup is complete):

```bash
github-backup start --once
```

This will:
1. Fetch the list of all your GitHub repositories (public and private)
2. Clone each one as a full mirror (`git clone --mirror`) into the configured `backup_dir`
3. Print progress to the terminal
4. Exit when complete

For 50 repositories this typically takes 2–8 minutes depending on repo sizes and connection speed.

---

## Run the sync daemon

Keep the backup continuously up to date:

```bash
github-backup start
```

The daemon runs indefinitely, checking for new commits every 30 minutes (or whatever `interval` is set to). Stop it with `Ctrl+C` or send `SIGTERM`.

To change the interval without editing the config file:

```bash
github-backup start --interval 15m
```

---

## Run with the web dashboard

Start the daemon with the monitoring dashboard:

```bash
github-backup start --web
```

Then open your browser to: `http://localhost:8080`

The dashboard shows:
- All backed-up repositories with their last sync time and status
- A real-time indicator that updates as each sync completes
- A re-authentication alert banner if your `gh` session expires

To use a different port:

```bash
github-backup start --web --port 9000
```

---

## Check current status

At any time, see the status of all repositories without starting the daemon:

```bash
github-backup status
```

Output as JSON:

```bash
github-backup status --format json
```

Filter to only show errors:

```bash
github-backup status --filter error
```

---

## What happens when a repository is deleted on GitHub

If you delete a repository from GitHub, the local mirror is **preserved and never removed**. On the next sync cycle, the tool detects it is no longer in your GitHub repo list, marks it `remote-deleted` in `state.json`, and skips it in future sync cycles. The local `.git` mirror directory remains untouched.

You can see all remote-deleted repos:

```bash
github-backup status --filter remote-deleted
```

---

## What happens if gh authentication expires

If your `gh` session expires while the daemon is running:

1. **Terminal**: The log prints `[AUTH ERROR] GitHub session expired — run 'gh auth login' to reconnect`
2. **Web dashboard** (if running): A persistent red banner appears at the top of the page with the same message
3. **Sync**: All sync cycles are paused
4. **Recovery**: Run `gh auth login` in another terminal. On the next sync cycle, the tool detects the restored session, clears the alert, and resumes normal operation

---

## Directory structure after first backup

```
/Users/yourname/github-backups/
├── state.json              ← sync state (do not delete)
├── backup.log              ← structured JSON log (if configured)
├── my-repo.git/            ← bare mirror of github.com/you/my-repo
├── another-repo.git/       ← bare mirror of github.com/you/another-repo
└── old-deleted-repo.git/   ← preserved mirror (remote-deleted; safe to keep)
```

Each `.git` directory is a complete bare mirror. You can clone from it locally:

```bash
git clone /Users/yourname/github-backups/my-repo.git ./restored-my-repo
```
