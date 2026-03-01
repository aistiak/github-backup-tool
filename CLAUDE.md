# github-backup-tool Development Guidelines

Auto-generated from feature plans. Last updated: 2026-03-01

## Module

`github.com/aistiak/github-backup-tool` — Go 1.22+, single binary, no CGO

## Active Technologies

| Technology | Purpose |
|---|---|
| Go 1.22+ | Primary language |
| `github.com/spf13/cobra` | CLI framework (subcommands, persistent flags, auto-help) |
| `github.com/rs/zerolog` | Structured logging — ConsoleWriter for terminal, JSON file via MultiWriter |
| `github.com/BurntSushi/toml` | TOML config parsing and writing |
| HTMX v2 + Alpine.js v3 | Vendored frontend; no build step; embedded via embed.FS |
| `net/http` stdlib (Go 1.22+) | HTTP server with method+path routing |
| `gh` CLI subprocess | All GitHub interactions (repo list, auth check); JSON output via `--json` |
| `git` CLI subprocess | Mirror operations: `git clone --mirror`, `git remote update` |
| `embed.FS` | Embeds `web/static` and `web/templates` into the binary |
| JSON state file | `<backup_dir>/state.json`; atomic write via temp+rename; `sync.RWMutex` |

## Project Structure

```text
github-backup-tool/
├── main.go                         ← entry point; calls backup.Execute()
├── go.mod / go.sum
├── config.toml.example
├── cmd/backup/
│   ├── root.go                     ← Cobra root; global flags; zerolog setup
│   ├── start.go                    ← 'start': wizard → dep check → clone → daemon
│   ├── status.go                   ← 'status': table/JSON output from state.json
│   └── check.go                    ← 'check': prints ✓/✗ for git, gh, auth
├── internal/
│   ├── checker/checker.go          ← LookPath + gh auth; OS-specific install messages
│   ├── config/
│   │   ├── config.go               ← Load(), Exists(), defaults (30m/8080/20)
│   │   └── writer.go               ← Write() with atomic temp-rename
│   ├── setup/
│   │   ├── cli.go                  ← RunCLIWizard(); ValidatePath()
│   │   └── web.go                  ← SetupHandler(); SubmitHandler() with HX-Redirect
│   ├── github/client.go            ← ListRepos(); CloneURL(); CheckAuth()
│   ├── syncer/
│   │   ├── syncer.go               ← Syncer: InitialClone, RunCycle, Start (ticker+overlap guard)
│   │   └── git.go                  ← CloneMirror(); RemoteUpdate(); LocalPath()
│   ├── state/state.go              ← Repository, SyncState, Load(), Save() atomic
│   └── dashboard/
│       ├── embed.go                ← //go:embed web/static web/templates
│       ├── hub.go                  ← SSE Hub: Subscribe/Unsubscribe/Broadcast
│       ├── handlers.go             ← DashboardHandler, SSEHandler, ReposPartialHandler
│       └── server.go               ← Server: setupMode flag, registerRoutes(), Start()
└── internal/dashboard/web/         ← web assets (copied here for embed path compatibility)
    ├── static/                     ← htmx.min.js, htmx-ext-sse.js, alpine.min.js, style.css
    └── templates/                  ← index.html, setup.html, partials/
```

## Commands

```bash
go build -o github-backup .        # build binary
go run . check                     # verify git/gh/auth
go run . start                     # run daemon (prompts for config on first run)
go run . start --once              # single sync cycle then exit
go run . start --web               # with browser dashboard at :8080
go run . status                    # show sync state table
go run . status --format json      # JSON output
go run . status --filter remote-deleted
```

## Key Design Patterns

- **Startup flow**: config exists? → no → setup wizard → yes → dep check → load state → initial clone → ticker + optional HTTP server
- **Overlap guard**: `sync.Mutex`-guarded `busy bool` on Syncer; skips tick if cycle still running
- **SSE Hub**: `map[chan Event]struct{}`; non-blocking `select` send drops slow clients; 25s heartbeat
- **Web setup mode**: `setupMode bool` on Server; POST /setup flips to false and re-registers routes in-process
- **State persistence**: temp file → `os.Rename` (atomic on POSIX); `sync.RWMutex` for concurrent access
- **Auth failure**: `CheckAuth` pre-cycle; on failure broadcasts `auth-alert` SSE, sets `state.AuthOk=false`, skips cycle
- **Remote deletion**: repos absent from `gh repo list` are marked `remote-deleted`; local `.git` never deleted

## Code Style

- Follow standard Go conventions (gofmt, no CGO)
- All external subprocess calls use `exec.CommandContext(ctx, ...)` for cancellation
- Errors are wrapped with `fmt.Errorf("context: %w", err)`
- Log with `log.Info().Str("repo", name).Msg(...)` (zerolog chain style)

<!-- MANUAL ADDITIONS START -->
<!-- MANUAL ADDITIONS END -->
