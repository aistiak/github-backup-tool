# Implementation Plan: GitHub Account Backup Tool

**Branch**: `001-github-backup` | **Date**: 2026-03-01 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/001-github-backup/spec.md`

## Summary

A Go CLI tool that mirrors all branches of a user's GitHub repositories to a local directory, syncs changes on a configurable interval using `gh` as the sole GitHub interface, preserves local copies when remote repos are deleted, and optionally serves a real-time monitoring dashboard via an HTMX + Alpine.js web interface started with `--web`. On first run (no config file), the tool runs an interactive setup wizard — in the terminal if running headless, or as a browser setup page if `--web` is set — that collects the backup directory, writes the config, and immediately starts the sync without a restart. Dependency checks for `git` and `gh` (including auth status) run on every startup with OS-specific setup instructions on failure.

## Technical Context

**Language/Version**: Go 1.22+
**Primary Dependencies**:
- `github.com/spf13/cobra` — CLI framework
- `github.com/rs/zerolog` — structured logging (CLI pretty + JSON file)
- `github.com/BurntSushi/toml` — TOML config file parsing and writing
- `HTMX v2` + `Alpine.js` — vendored frontend JS (no npm, no build step)
- `gh` CLI — external subprocess for all GitHub interactions
- `git` CLI — external subprocess for clone/mirror operations

**Storage**: JSON state file (`state.json`) in the backup directory; atomic write-rename pattern
**Testing**: `go test` (stdlib); table-driven unit tests; integration tests with mock subprocess wrappers
**Target Platform**: macOS, Linux, Windows (cross-platform single binary)
**Project Type**: CLI tool with optional embedded web server
**Performance Goals**: Initial clone of 50 repos within 10 minutes; sync cycle completes within interval period
**Constraints**: < 100MB memory during sync; single binary; no CGO; no build step for operators
**Scale/Scope**: Personal use, up to ~500 repositories

## Constitution Check

*No constitution.md found — no gates to enforce. Standard complexity principles applied.*

- Single binary with embedded web UI: justified — the `--web` flag is an optional monitoring layer on top of the core CLI, not a separate service.
- External subprocess dependencies (`gh`, `git`): justified — delegating to `gh` eliminates OAuth token management and rate-limit tracking; delegating to `git` is the correct tool for mirroring.
- No CGO: enforced — pure-Go alternatives preferred throughout.
- First-run wizard in-process (no restart): justified — avoids a second launch step and keeps the UX to a single command; implemented via a `setupMode` flag on the server struct and the CLI prompt loop.

## Project Structure

### Documentation (this feature)

```text
specs/001-github-backup/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   └── cli-schema.md
└── tasks.md             # Phase 2 output (/speckit.tasks — not created here)
```

### Source Code (repository root)

```text
github-backup-tool/
├── main.go                         ← entry point; delegates to cobra root
├── go.mod                          ← module: github.com/aistiak/github-backup-tool
├── go.sum
├── config.toml.example             ← documented example config (for reference only)
├── cmd/
│   └── backup/
│       ├── root.go                 ← cobra root: --config, --web, --port, --log-level flags
│       ├── start.go                ← 'start' subcommand: first-run check → dep check → run daemon
│       └── status.go               ← 'status' subcommand: prints current sync state to stdout
├── internal/
│   ├── checker/
│   │   └── checker.go              ← checks git + gh installation and gh auth; OS-specific messages
│   ├── config/
│   │   ├── config.go               ← TOML load/validate; defaults (interval=30m, port=8080)
│   │   └── writer.go               ← writes config.toml on first-run wizard completion
│   ├── setup/
│   │   ├── cli.go                  ← bufio interactive prompt: "Backup directory [cwd]: "
│   │   └── web.go                  ← setup mode flag; POST /setup handler; mux transition
│   ├── github/
│   │   └── client.go               ← gh subprocess: repo list (JSON), auth status check
│   ├── syncer/
│   │   ├── syncer.go               ← ticker loop, overlap guard, per-repo sync dispatch
│   │   └── git.go                  ← git subprocess: clone --mirror, remote update
│   ├── state/
│   │   └── state.go                ← JSON state read/write (atomic temp-rename); repo status model
│   └── dashboard/
│       ├── server.go               ← http.Server wiring; mux; setup/normal mode routing; shutdown
│       ├── hub.go                  ← SSE hub: Subscribe/Unsubscribe/Broadcast; heartbeat ticker
│       ├── handlers.go             ← GET /, GET /events, GET /partials/repos
│       └── embed.go                ← //go:embed for web/static and web/templates
└── web/
    ├── static/
    │   ├── htmx.min.js             ← vendored ~14KB
    │   ├── htmx-ext-sse.js         ← vendored ~3KB
    │   ├── alpine.min.js           ← vendored ~15KB
    │   └── style.css
    └── templates/
        ├── index.html              ← full dashboard page (repo table + auth alert container)
        ├── setup.html              ← first-run setup wizard page (web mode only)
        └── partials/
            ├── repo-row.html       ← single table row; swapped by HTMX on SSE repo-update
            └── auth-alert.html     ← re-auth banner; driven by Alpine x-show on SSE auth-alert
```

**Structure Decision**: Single-project layout. The `internal/setup` package owns all first-run wizard logic for both CLI and web modes. The `internal/dashboard/server.go` starts in setup mode when no config is present and transitions in-process after wizard completion — no restart required. All other packages remain unchanged from the non-wizard path.

## Startup Flow

```
github-backup start [--web]
        │
        ▼
  config file exists?
   No → enter setup wizard
          │
          ├─ (no --web) internal/setup/cli.go
          │    prompt "Backup directory [cwd]: "
          │    loop until valid path
          │    write config.toml → continue
          │
          └─ (--web) internal/setup/web.go
               start HTTP server in setup mode
               all routes → GET /setup
               user submits form → POST /setup
               validate path, write config.toml
               HX-Redirect: / → switch to normal mode
               start sync ticker in-process
   Yes →
        ▼
  dependency check (git, gh, gh auth)
        ▼
  load state.json
        ▼
  initial clone pass (any new repos)
        ▼
  start sync ticker + HTTP server (if --web)
        ▼
  block on SIGINT/SIGTERM → graceful shutdown
```
