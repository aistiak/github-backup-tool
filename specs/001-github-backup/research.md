# Research: GitHub Account Backup Tool

**Feature**: 001-github-backup
**Date**: 2026-03-01
**Status**: Complete — all decisions resolved

---

## 1. CLI Framework

**Decision**: Cobra (`github.com/spf13/cobra`)

**Rationale**: Cobra is the de-facto standard for Go CLI tools (used by kubectl, gh itself, Hugo, Docker). It provides automatic `--help` generation, subcommand routing, persistent flags, and shell completion generation. For this tool's command surface (`backup start`, `backup status`, `backup config`) Cobra's subcommand model is ideal. It also integrates cleanly with Viper for config file binding.

**Alternatives Considered**:
- `urfave/cli`: Simpler API, but weaker on subcommand composition and less community adoption.
- `flag` (stdlib): Too primitive; no subcommands, no persistent flags, no help generation.

---

## 2. gh CLI Integration

**Decision**: Invoke `gh` as a subprocess via `exec.CommandContext` and parse JSON output.

**Rationale**: `gh` exposes machine-readable JSON output via the `--json` flag on most commands. This is more stable than screen-scraping and avoids the need to manage OAuth tokens manually. The `go-gh` library (GitHub's own Go wrapper for `gh`) is also available but adds a dependency; since our needs are limited to a few commands, raw subprocess invocation is simpler and more transparent.

**Key Commands**:

| Purpose | Command |
|---|---|
| List all user repos | `gh repo list --json name,sshUrl,url,isPrivate,isArchived,isFork --limit 1000` |
| Check auth status | `gh auth status` (exit code 0 = authenticated, non-zero = not authenticated) |
| Check installation | `exec.LookPath("gh")` — returns path or error |

**JSON fields from `gh repo list`**:
- `name` — repository name
- `sshUrl` — SSH clone URL (preferred for auth'd access)
- `url` — HTTPS URL
- `isPrivate` — boolean
- `isArchived` — boolean
- `isFork` — boolean

**Auth detection at runtime (daemon mode)**:
- Run `gh auth status` before each sync cycle; if exit code is non-zero, pause syncs and emit `AUTH_ERROR` event.
- The tool does not manage tokens directly; `gh`'s own credential store handles authentication.

**Alternatives Considered**:
- `go-gh` library (`github.com/cli/go-gh/v2`): Provides `gh.Exec()` wrapper. Eliminated because it adds a dependency and does not simplify usage meaningfully for the 3 commands needed.
- GitHub REST API directly: Would require token management, OAuth flow, and pagination handling. `gh` already solves all of this.

---

## 3. Git Operations for All-Branch Backup

**Decision**: `git clone --mirror` for initial clone; `git remote update` for subsequent syncs.

**Rationale**: `git clone --mirror` creates a bare repository that captures all refs: all branches, all tags, notes, and remote-tracking refs. This is the correct choice for a backup tool because it ensures nothing is omitted. `git remote update` on a mirror refreshes all refs from the remote. This is more correct than `git fetch --all` which has subtleties with mirrored refs.

**Clone command**: `git clone --mirror <sshUrl> <localPath>`
**Update command**: `git -C <localPath> remote update`
**Check for remote existence**: Parse `gh repo list` output; a repo absent from the current listing is marked `remote-deleted`.

**Note on storage**: Mirror repos are bare (no working tree). They consume less disk space than a regular clone since there is no working directory checkout. All branches are visible via `git branch` when inside the mirror directory.

**Alternatives Considered**:
- `git clone --bare`: Captures branches but does not set up the mirror refspec, so `git remote update` does not update remote-tracking refs. Less complete than `--mirror`.
- Regular `git clone` + `git fetch --all --prune`: Would require tracking all branches explicitly and managing a working tree. More complex and larger on disk.

---

## 4. Dependency Detection and OS-Specific Instructions

**Decision**: `exec.LookPath("gh")` and `exec.LookPath("git")` for detection; `runtime.GOOS` for platform-specific install instructions.

**Rationale**: `exec.LookPath` checks PATH for the binary and returns the full path or an error. This is the idiomatic Go approach. `runtime.GOOS` returns `"darwin"`, `"linux"`, or `"windows"` at compile time, allowing the tool to print the correct package manager command.

**Install instruction matrix**:

| Dependency | macOS | Linux (Debian/Ubuntu) | Linux (Fedora/RHEL) | Windows |
|---|---|---|---|---|
| `gh` | `brew install gh` | `sudo apt install gh` | `sudo dnf install gh` | `winget install gh` |
| `git` | `brew install git` | `sudo apt install git` | `sudo dnf install git` | `winget install git` |

**Auth check sequence on startup**:
1. `exec.LookPath("git")` → if missing, print install instructions, exit 1
2. `exec.LookPath("gh")` → if missing, print install instructions, exit 1
3. `exec.CommandContext(ctx, "gh", "auth", "status").Run()` → if non-zero exit, print `gh auth login` instructions, exit 1
4. All checks pass → proceed

**Alternatives Considered**:
- Checking `PATH` manually via `os.Getenv("PATH")`: More fragile than `exec.LookPath`.
- Using `os/exec.Command("gh", "version").Run()`: Equivalent but `LookPath` is more direct.

---

## 5. Periodic Sync Daemon

**Decision**: `time.Ticker` goroutine with `signal.NotifyContext` for graceful shutdown, coordinated via `sync.WaitGroup`.

**Rationale**: `time.NewTicker(interval)` fires on a channel at each interval. Combined with `context.WithCancel` (or `signal.NotifyContext` for SIGINT/SIGTERM handling), the sync loop blocks on a `select` between the tick channel and the context's Done channel. This allows clean shutdown without goroutine leaks. A `sync.WaitGroup` ensures the HTTP server and sync goroutine both complete before the process exits.

**Pattern**:
```
main goroutine: signal.NotifyContext → starts sync goroutine + http server goroutine → waits on ctx.Done()
sync goroutine: ticker loop → runs sync cycle on each tick → checks ctx.Done() between cycles
http goroutine: http.Server.Serve → calls server.Shutdown(ctx) on context cancellation
```

**Overlap prevention**: Sync cycles should use a mutex or a `sync.Mutex`-guarded boolean flag so that if one cycle is still running when the next tick fires, the second tick is skipped rather than launching a concurrent sync.

**Alternatives Considered**:
- Cron-style library (`robfig/cron`): Adds dependency, overkill for a single recurring job.
- Manual `time.Sleep` loop: Does not handle drift; imprecise timing; harder to cancel.

---

## 6. Frontend: HTMX + Alpine.js

**Decision**: HTMX (v2, ~14KB) + Alpine.js (~15KB) vendored into embedded FS. No build step.

**Rationale**:
- **HTMX** drives the repository list updates via Server-Sent Events (SSE). The HTMX SSE extension handles stream connection and DOM patching automatically, requiring no JavaScript for repo list updates. Go handlers return HTML partials; HTMX swaps them into the table.
- **Alpine.js** manages client-side UI state: the re-auth alert banner (FR-015), any filter/toggle interactions. It listens for custom SSE events dispatched by HTMX and toggles element visibility with `x-show`.
- **No build step**: Both libraries are single JS files vendored into `web/static/`. They are compiled into the Go binary via `embed.FS`. Operators install one binary; no Node.js, npm, or bundler needed.
- **Combined size**: ~29KB total. Well under the 100MB memory constraint (SC-006).

**Alternatives Considered**:
- Vue.js / React / Svelte: All require a build step or large CDN bundle. Eliminated.
- Vanilla JS + SSE: Viable but requires more handwritten DOM manipulation code than HTMX for no meaningful size reduction (HTMX is only 14KB).
- Templ (Go typed templates): Architecturally excellent but adds a code generation build step. Use `html/template` stdlib instead for this scope.

---

## 7. Templating

**Decision**: Go stdlib `html/template` loaded via `template.ParseFS()` from `embed.FS`.

**Rationale**: Safe (auto-escapes HTML), built-in (no dependency), loads from embedded FS at startup with `template.ParseFS(templateFiles, "templates/*.html", "templates/partials/*.html")`. Templates are compiled to memory once at startup; zero filesystem I/O at runtime.

**Alternatives Considered**:
- Templ: Type-safe, component model, but requires `templ generate` build step. Not needed for ~5 templates.
- `text/template`: Not safe for HTML output (no auto-escaping). Rejected.

---

## 8. Web Framework / HTTP Server

**Decision**: `net/http` stdlib (Go 1.22+ with method+path routing).

**Rationale**: Go 1.22's `net/http.ServeMux` supports method routing (`"GET /repos/{name}"`) and path parameters natively. For this dashboard's 5-10 endpoints, no external router is needed. `net/http` has zero dependencies, produces the smallest binary, and is stable across Go versions.

**If a middleware stack is needed later** (request logging, panic recovery), `chi` is the first choice — it wraps `net/http` directly, all standard `http.Handler` middleware works, and it is a single lightweight dependency.

**Alternatives Considered**:
- Gin: Custom `gin.Context` breaks standard `http.Handler` middleware interoperability. Performance advantage irrelevant for a local dashboard with < 10 requests/sec. Rejected.
- Echo: Similar concerns to Gin. Rejected.

---

## 9. Real-Time Updates: Server-Sent Events (SSE)

**Decision**: SSE with a Hub fan-out pattern; heartbeat ticker every 25 seconds.

**Rationale**: Updates are strictly server-to-client (repo sync status, auth alerts). SSE is simpler than WebSockets for this case: works over HTTP/1.1, auto-reconnects in the browser, and requires no protocol upgrade. The Hub pattern (`Subscribe() chan Event` / `Unsubscribe(ch)` / `Broadcast(event)`) supports multiple simultaneous browser tabs cleanly with buffered channels. Heartbeat pings every 25 seconds prevent proxy/load-balancer timeouts on long-lived connections.

**Event types**:
- `repo-update` — a repository's sync status, last sync time, or remote existence changed
- `auth-alert` — gh authentication failed; syncs paused
- `sync-cycle` — a full sync cycle completed (summary stats)

**Alternatives Considered**:
- WebSockets: Bidirectional, more complex, no advantage here since no client→server messages needed.
- Long polling: Higher latency, wastes resources. Eliminated.

---

## 10. State Persistence

**Decision**: JSON file (`state.json`) in the backup directory.

**Rationale**: For a personal tool backing up < 500 repos, a JSON file is sufficient, has zero dependencies, is human-readable and inspectable, and avoids CGO (which SQLite drivers traditionally require). The state file tracks: repository list with status, last sync times, and sync history (last N records per repo). File writes are atomic using a write-to-temp-then-rename pattern to prevent corruption on crash.

**State file structure** (conceptual):
```json
{
  "repos": [
    {
      "name": "my-repo",
      "local_path": "/backups/my-repo.git",
      "ssh_url": "git@github.com:user/my-repo.git",
      "status": "active",
      "last_sync": "2026-03-01T07:00:00Z",
      "remote_exists": true
    }
  ],
  "last_cycle": "2026-03-01T07:00:00Z"
}
```

**Alternatives Considered**:
- SQLite (`modernc/sqlite`, CGO-free): Good choice if query complexity grows. Can migrate from JSON if needed.
- BoltDB/bbolt: Embedded key-value store, CGO-free. Overkill for this data shape.
- No persistence (memory only): Lose all sync history on restart. Rejected.

---

## 11. Logging

**Decision**: `zerolog` (`github.com/rs/zerolog`)

**Rationale**: zerolog offers:
- **CLI mode**: `zerolog.ConsoleWriter` emits colored human-readable output (`3:04PM INF synced repo=my-repo`).
- **File/JSON mode**: Raw JSON output suitable for log file storage and potential future dashboard parsing.
- **Performance**: Near-zero allocations; irrelevant for this tool's throughput but pleasant.
- **Small API surface**: Chain-style `log.Info().Str("repo", name).Msg("synced")` is readable and consistent.

Both output modes can be active simultaneously (MultiWriter) so the terminal shows pretty logs and the log file stores JSON.

**Alternatives Considered**:
- `slog` (stdlib, Go 1.21+): Good choice, but lacks out-of-box `ConsoleWriter` for CLI-friendly output without custom handler implementation.
- `zap` (Uber): More complex API, overkill for this tool's throughput requirements. Performance advantage does not matter here.
- `logrus`: Older, slower, effectively in maintenance mode. Rejected.

---

## 12. Configuration

**Decision**: TOML config file (`~/.config/github-backup/config.toml` or `./config.toml`) parsed with `BurntSushi/toml`.

**Rationale**: TOML is designed for hand-edited configuration files. It is more readable than JSON (comments supported), less ambiguous than YAML (no indentation sensitivity), and has excellent Go support. Configuration keys map to a Go struct via struct tags.

**Config schema** (conceptual):
```toml
backup_dir = "/Users/user/github-backups"
interval   = "30m"      # Go duration string
web_port   = 8080       # only used when --web flag is set

[log]
level = "info"           # debug, info, warn, error
file  = "backup.log"     # path relative to backup_dir; empty = no file log
```

**Alternatives Considered**:
- YAML (`gopkg.in/yaml.v3`): Whitespace-sensitive, notorious for edge cases. Rejected.
- JSON: No comments, harder to hand-edit. Rejected.
- `.env` / environment variables only: No hierarchy, hard to document. Rejected.

---

## 13. Project Module Name

**Decision**: `github.com/aistiak/github-backup-tool`

**Rationale**: Follows Go convention of using the repository path as the module name. Enables `go install github.com/aistiak/github-backup-tool@latest` once published.

---

## 14. Project Layout

**Decision**: Standard Go project layout with `cmd/`, `internal/`, and `web/`.

```
github-backup-tool/
├── main.go                        ← entry point; wires everything together
├── go.mod
├── go.sum
├── config.toml.example
├── cmd/
│   └── backup/
│       ├── root.go                ← cobra root command, --web, --config flags
│       ├── start.go               ← 'start' subcommand (runs daemon)
│       └── status.go              ← 'status' subcommand (prints sync state)
├── internal/
│   ├── checker/
│   │   └── checker.go             ← dependency check (gh, git, auth)
│   ├── config/
│   │   └── config.go              ← TOML loading, validation, defaults
│   ├── syncer/
│   │   ├── syncer.go              ← sync orchestrator, interval ticker
│   │   └── git.go                 ← git subprocess wrappers (clone, update)
│   ├── github/
│   │   └── client.go              ← gh subprocess wrappers (repo list, auth check)
│   ├── state/
│   │   └── state.go               ← JSON state file read/write (atomic)
│   └── dashboard/
│       ├── server.go              ← http.Server setup, mux wiring
│       ├── hub.go                 ← SSE hub (Subscribe/Broadcast/Unsubscribe)
│       ├── handlers.go            ← HTTP handlers (dashboard, partials, SSE)
│       └── embed.go               ← //go:embed directives for web assets
└── web/
    ├── static/
    │   ├── htmx.min.js            ← vendored, ~14KB
    │   ├── htmx-ext-sse.js        ← vendored, ~3KB
    │   ├── alpine.min.js          ← vendored, ~15KB
    │   └── style.css
    └── templates/
        ├── index.html             ← full dashboard page
        ├── setup.html             ← first-run setup wizard page (web mode)
        └── partials/
            ├── repo-row.html      ← single repo table row (for HTMX swaps)
            └── auth-alert.html    ← re-auth banner partial
```

---

## 15. First-Run Setup Wizard

**Decision**: Detect missing config at startup; branch into CLI prompt or web wizard depending on `--web` flag.

**CLI mode** — `bufio.NewReader(os.Stdin)` interactive prompt:

```
No configuration found.
Backup directory [/current/working/dir]: _
```

- Prompt shows the current working directory as the default in brackets.
- If the user presses Enter with no input, the default is used.
- Invalid/unwritable paths re-prompt in a loop until a valid path is given or the user exits with Ctrl+C.
- Implementation: `bufio.NewReader(os.Stdin).ReadString('\n')` inside a `for` loop. Validate with `os.MkdirAll` and a write-permission test (`os.CreateTemp`).

**Web mode** — `GET /setup` wizard page:

- When no config is found and `--web` is set, the HTTP server starts but all routes except `/setup`, `/static/*`, and `POST /setup` redirect to `/setup`.
- The `/setup` page renders `setup.html`: a minimal form with a single text field for the backup directory (pre-filled with the current working directory).
- `POST /setup` handler: validates the path, calls `os.MkdirAll`, writes `config.toml`, then responds with an HTMX redirect header (`HX-Redirect: /`) to send the browser to the dashboard. The server switches from setup mode to normal mode in-process (no restart needed) by replacing the mux or flipping a mode flag.
- HTMX form submission pattern: the form uses `hx-post="/setup"` so the transition happens without a full page reload.

**Config file write location**:
- Primary: `~/.config/github-backup/config.toml` (XDG-style; use `os.UserConfigDir()`)
- Fallback: `./config.toml` if the home config directory cannot be determined
- The directory is created with `os.MkdirAll` if it does not exist.

**Mode detection flag**: A `setupMode bool` field on the server struct (or a channel signal) controls whether the mux routes to the setup handler or the dashboard handler. After `POST /setup` succeeds, `setupMode` is set to `false` and the ticker-based sync loop is started — all without process restart.

**Alternatives Considered**:
- Require users to create the config file manually: Poor first-run UX, contradicts the single-command value proposition. Rejected.
- `survey` library (interactive CLI prompts with arrow keys): More polished UI but adds a dependency for a single question. `bufio` is sufficient. Rejected.
- Redirect to a setup URL only in web mode; exit with instructions in CLI mode: Inconsistent — the spec requires both modes to complete setup in-process without a restart. Rejected.
