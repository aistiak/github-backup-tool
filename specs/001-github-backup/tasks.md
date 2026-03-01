# Tasks: GitHub Account Backup Tool

**Input**: Design documents from `/specs/001-github-backup/`
**Prerequisites**: plan.md ✓, spec.md ✓, research.md ✓, data-model.md ✓, contracts/cli-schema.md ✓

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story. No test tasks are included (not requested in spec).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel with other [P] tasks in the same phase (different files, no blocking dependencies)
- **[Story]**: Which user story this task belongs to (US1–US6)
- Exact file paths are included in every task description

---

## Phase 1: Setup

**Purpose**: Initialize the Go project, directory structure, dependencies, and vendored frontend assets.

- [x] T001 Create full directory structure: `cmd/backup/`, `internal/checker/`, `internal/config/`, `internal/setup/`, `internal/github/`, `internal/syncer/`, `internal/state/`, `internal/dashboard/`, `web/static/`, `web/templates/partials/`
- [x] T002 Initialize Go module `github.com/aistiak/github-backup-tool` in `go.mod` targeting Go 1.22
- [x] T003 [P] Add Go dependencies to `go.mod`: `github.com/spf13/cobra`, `github.com/rs/zerolog`, `github.com/BurntSushi/toml`; run `go mod tidy`
- [x] T004 [P] Download and place vendored frontend assets into `web/static/`: `htmx.min.js` (~14KB, HTMX v2), `htmx-ext-sse.js` (~3KB), `alpine.min.js` (~15KB, Alpine.js v3)
- [x] T005 [P] Create `config.toml.example` at repo root with all documented fields: `backup_dir`, `interval`, `web_port`, `[log].level`, `[log].file`, `max_history`

**Checkpoint**: Module compiles with `go build ./...`. All static assets present in `web/static/`.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core types, state persistence, logging, and Cobra command skeleton that every user story depends on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [x] T006 Define `BackupConfiguration` struct with all fields (`BackupDir`, `Interval`, `WebEnabled`, `WebPort`, `LogLevel`, `LogFile`, `MaxHistory`) and TOML unmarshal tags in `internal/config/config.go`; implement `Load(path string) (*BackupConfiguration, error)` using `BurntSushi/toml`; apply defaults (interval=30m, port=8080, max_history=20)
- [x] T007 [P] Define `RepositoryStatus` string enum (`pending`, `active`, `remote-deleted`, `error`, `auth-paused`), `Repository` struct (all fields from data-model.md), `SyncRecord` struct, and `SyncState` struct in `internal/state/state.go`
- [x] T008 Implement `SyncState` persistence in `internal/state/state.go`: `Load(backupDir string) (*SyncState, error)` reads `<backupDir>/state.json`; `Save(backupDir string) error` writes atomically via temp file + `os.Rename`; `sync.RWMutex` on `SyncState` struct for concurrent access
- [x] T009 Implement Cobra root command in `cmd/backup/root.go` with persistent global flags: `--config` (default `~/.config/github-backup/config.toml`), `--backup-dir`, `--log-level` (default `info`), `--web`, `--port` (default `8080`), `--version`; bind env vars `GITHUB_BACKUP_CONFIG`, `GITHUB_BACKUP_DIR`, `GITHUB_BACKUP_LOG_LEVEL`
- [x] T010 Set up zerolog in `cmd/backup/root.go`: `zerolog.ConsoleWriter` for terminal output; optional `zerolog.MultiWriter` adding a JSON file writer when `log.file` config is non-empty; log level from `--log-level` flag; initialize before any subcommand runs via `PersistentPreRunE`
- [x] T011 Create `start` subcommand skeleton in `cmd/backup/start.go` with flags: `--interval` (duration, default `30m`), `--once` (bool), `--workers` (int, default `4`), `--include-forks` (bool), `--ssh` (bool); body is a placeholder `return nil`
- [x] T012 [P] Create `status` subcommand skeleton in `cmd/backup/status.go` with flags: `--format` (string, default `table`), `--filter` (string, default `all`); body is a placeholder `return nil`

**Checkpoint**: `go build ./...` succeeds. `github-backup --help` shows all subcommands and flags.

---

## Phase 3: User Story 5 — Prerequisite Check and Setup Guidance (Priority: P1)

**Goal**: Detect missing `git`/`gh` installations and unauthenticated `gh` sessions on startup; print OS-specific install instructions and the `check` subcommand.

**Independent Test**: Run `github-backup check` on a machine without `gh` installed → confirm it prints platform-specific install instructions and exits with code 1. Run with `gh` installed and authenticated → confirm it exits 0 with all-pass output.

- [x] T013 [US5] Implement `Check(ctx context.Context) (*CheckResult, error)` in `internal/checker/checker.go`: use `exec.LookPath("git")` and `exec.LookPath("gh")` to detect binaries; record found path or missing status for each
- [x] T014 [P] [US5] Implement `gh auth status` auth check in `internal/checker/checker.go`: run `exec.CommandContext(ctx, "gh", "auth", "status")`; treat exit code 0 as authenticated, non-zero as unauthenticated; capture stderr for the logged-in username if available
- [x] T015 [P] [US5] Implement OS-specific install message formatting in `internal/checker/checker.go`: switch on `runtime.GOOS` (`darwin` → `brew install`, `linux` → `sudo apt install` / `sudo dnf install` depending on distro hint, `windows` → `winget install`); return formatted multi-line string per missing dependency
- [x] T016 [US5] Wire `checker.Check()` into `cmd/backup/start.go` `PersistentPreRunE`: call after config load; on any failure print the formatted install message and `os.Exit(1)`; on success log at debug level "all prerequisites met"
- [x] T017 [P] [US5] Implement `check` subcommand in `cmd/backup/check.go`: call `checker.Check(ctx)`, print `✓`/`✗` lines with binary path or missing status, auth username or unauthenticated message; exit 0 if all pass, exit 1 if any fail

**Checkpoint**: `github-backup check` prints correct results. `github-backup start` exits with clear instructions when `gh` is missing.

---

## Phase 4: User Story 6 — First-Run Setup Wizard (Priority: P1)

**Goal**: When no config file exists, guide the user to choose a backup directory — via CLI prompt (no `--web`) or browser form (`--web`). Write `config.toml` and continue in-process without restart.

**Independent Test**: Delete `~/.config/github-backup/config.toml`, run `github-backup start` → confirm it prompts with cwd default, accepts a directory, writes the config file, and proceeds. Run with `--web` → confirm browser shows setup page, form submission writes config and redirects to dashboard.

- [x] T018 [US6] Implement config file existence check in `internal/config/config.go`: `Exists(configPath string) bool`; if `configPath` is empty, derive default path using `os.UserConfigDir()` + `/github-backup/config.toml` with `./config.toml` as fallback
- [x] T019 [US6] Implement CLI interactive prompt in `internal/setup/cli.go`: `RunCLIWizard(ctx context.Context) (*SetupInput, error)` — print `No configuration found.\nBackup directory [<cwd>]: `, read line via `bufio.NewReader(os.Stdin).ReadString('\n')`; use cwd on empty input; loop on invalid/unwritable path; handle `context.Done()` for Ctrl+C exit
- [x] T020 [US6] Implement `SetupInput` path validation in `internal/setup/cli.go`: `ValidatePath(path string) error` — call `os.MkdirAll(path, 0755)`; create and remove a temp file with `os.CreateTemp` to confirm write permission; return descriptive error on failure
- [x] T021 [US6] Implement `config.toml` writer in `internal/config/writer.go`: `Write(cfg *BackupConfiguration, configPath string) error` — marshal struct to TOML using `BurntSushi/toml`; create parent directories with `os.MkdirAll`; write via atomic temp-rename pattern
- [x] T022 [US6] Wire CLI wizard into `cmd/backup/start.go`: before dep check, call `config.Exists()`; if false and `--web` is not set, call `setup.RunCLIWizard()`, then `config.Write()`, then `config.Load()` to populate config struct; log "Configuration saved to <path>"
- [x] T023 [US6] Implement web setup handlers in `internal/setup/web.go`: `SetupHandler(tmpl, cfgPath string) http.Handler` for `GET /setup` — renders `setup.html` with cwd pre-filled; `SubmitHandler(tmpl, cfgPath string, onComplete func()) http.Handler` for `POST /setup` — validates `backup_dir` form field, writes config, calls `onComplete()`, returns `HX-Redirect: /` header on success or re-renders form with error message on failure
- [x] T024 [P] [US6] Create `web/templates/setup.html`: minimal page with `<form hx-post="/setup" hx-target="#error">` containing a text input for `backup_dir` pre-filled with cwd via Go template, a submit button, and an `<div id="error">` container for HTMX inline error swaps; include HTMX script tag from `/static/htmx.min.js`
- [x] T025 [US6] Wire web setup mode into `internal/dashboard/server.go`: add `setupMode bool` field; when `setupMode=true`, register only `GET /setup`, `POST /setup`, `GET /static/*`; all other routes return `http.Redirect` to `/setup`; `onComplete` callback sets `setupMode=false`, re-registers normal-mode routes, and starts the sync ticker goroutine

**Checkpoint**: First-run CLI prompt works and creates config. Web setup wizard redirects to dashboard after form submit. Second run skips wizard and proceeds directly.

---

## Phase 5: User Story 1 — Initial Account Backup (Priority: P1) 🎯 MVP

**Goal**: Clone all non-fork repositories (HTTPS by default, SSH with `--ssh`) from the authenticated GitHub account as bare mirrors, with all branches tracked.

**Independent Test**: Run `github-backup start --once` with a valid config → verify all non-fork repos are present in `backup_dir` as `.git` mirror directories, all branches visible via `git branch` inside each mirror, and `state.json` reflects status=active for each.

- [x] T026 [US1] Implement `ListRepos(ctx context.Context, includeForks bool) ([]RemoteRepo, error)` in `internal/github/client.go`: run `gh repo list --json name,url,sshUrl,isPrivate,isArchived,isFork --limit 1000`; parse JSON into `[]RemoteRepo` struct; filter out forks when `includeForks=false`
- [x] T027 [P] [US1] Implement clone URL selection in `internal/github/client.go`: `CloneURL(repo RemoteRepo, useSSH bool) string` — return `repo.SshUrl` when `useSSH=true`, otherwise return `repo.Url` (HTTPS); HTTPS URL is authenticated via `gh`'s credential helper automatically
- [x] T028 [P] [US1] Implement local path derivation in `internal/syncer/git.go`: `LocalPath(backupDir, repoName string) string` — return `filepath.Join(backupDir, repoName+".git")`
- [x] T029 [P] [US1] Implement `CloneMirror(ctx context.Context, cloneURL, localPath string) error` in `internal/syncer/git.go`: run `git clone --mirror <cloneURL> <localPath>` via `exec.CommandContext`; capture stderr; return wrapped error on non-zero exit
- [x] T030 [US1] Implement initial clone pass in `internal/syncer/syncer.go`: `InitialClone(ctx context.Context, repos []RemoteRepo, state *SyncState, cfg *BackupConfiguration) error` — for each repo not yet in state, call `git.CloneMirror`; on success add `Repository{status: active, first_cloned_at: now, local_path: ...}` to state; on failure log warning and continue; persist state after all repos processed
- [x] T031 [US1] Implement `--include-forks` and `--ssh` flag wiring in `cmd/backup/start.go`: pass flag values into `github.ListRepos(ctx, includeForks)` and `github.CloneURL(repo, useSSH)` calls
- [x] T032 [US1] Implement `github-backup status` table output in `cmd/backup/status.go`: load `state.json` from configured `backup_dir`; print aligned table with columns NAME, STATUS, LAST SYNC, REMOTE (✓/✗); support `--filter` to show subset; support `--format json` to print raw JSON array of Repository structs

**Checkpoint**: `github-backup start --once` clones all repos. `github-backup status` shows them as `active`. MVP is deliverable here.

---

## Phase 6: User Story 2 — Automated Sync on Interval (Priority: P2)

**Goal**: Keep local mirrors up to date by pulling changes from all active repositories on a configurable ticker, using a parallel worker pool, with graceful shutdown and overlap prevention.

**Independent Test**: Start `github-backup start --interval 1m`, push a commit to any tracked repo, wait one minute → verify the local mirror contains the new commit. Stop with Ctrl+C → verify clean exit with no goroutine leaks.

- [x] T033 [US2] Implement `RemoteUpdate(ctx context.Context, localPath string) (changed bool, err error)` in `internal/syncer/git.go`: run `git -C <localPath> remote update`; compare HEAD ref before/after using `git rev-parse HEAD` to detect changes; return `changed=true` if any ref moved
- [x] T034 [US2] Implement bounded worker pool in `internal/syncer/syncer.go`: `RunCycle(ctx context.Context, state *SyncState, cfg *BackupConfiguration, workers int) error` — create buffered job channel; spawn `workers` goroutines each reading from channel; send one job per `active`-status repo; collect results via error channel; wait for all workers to finish
- [x] T035 [US2] Implement overlap guard in `internal/syncer/syncer.go`: `sync.Mutex`-guarded `busy bool` field on the `Syncer` struct; if `busy=true` when ticker fires, log "previous cycle still running, skipping tick" and return; set `busy=false` in deferred unlock after cycle completes
- [x] T036 [US2] Implement per-repo sync job in `internal/syncer/syncer.go`: call `git.RemoteUpdate`; on success update `Repository.LastSyncAt`, append `SyncRecord{outcome: success/no-change}`; on error set `status=error`, append `SyncRecord{outcome: error, error: msg}`; cap `SyncHistory` at `cfg.MaxHistory`
- [x] T037 [US2] Implement `gh auth status` pre-cycle check in `internal/github/client.go`: `CheckAuth(ctx context.Context) error` — run `gh auth status`; return `ErrNotAuthenticated` sentinel error on non-zero exit; caller pauses sync and sets `state.AuthOk=false`
- [x] T038 [US2] Implement `time.Ticker` daemon loop in `internal/syncer/syncer.go`: `Start(ctx context.Context, cfg *BackupConfiguration) error` — create ticker at `cfg.Interval`; `select` on `ticker.C` (run `CheckAuth` then `RunCycle`) and `ctx.Done()` (return); call `ticker.Stop()` deferred
- [x] T039 [US2] Implement `signal.NotifyContext` graceful shutdown in `cmd/backup/start.go`: wrap `context.Background()` with `signal.NotifyContext(os.Interrupt, syscall.SIGTERM)`; pass ctx to `syncer.Start` and `dashboard.Server.ListenAndServe`; use `sync.WaitGroup` to wait for both goroutines before exiting
- [x] T040 [US2] Implement `--once` flag behaviour in `cmd/backup/start.go`: when `--once` is set, call `syncer.RunCycle` once directly (no ticker) then return; still respects `--workers` and auth check

**Checkpoint**: Daemon runs continuously. Commits pushed to GitHub appear in local mirror after next tick. Ctrl+C exits cleanly.

---

## Phase 7: User Story 3 — Deleted Remote Repository Preservation (Priority: P2)

**Goal**: When a repository disappears from GitHub, mark it `remote-deleted` in state, preserve the local mirror untouched, and skip it in future sync cycles.

**Independent Test**: Sync a repo, then simulate deletion (remove it from the `gh repo list` mock or actually delete a test repo), run next sync cycle → verify local `.git` directory is unchanged, `state.json` shows `status=remote-deleted`, and `github-backup status --filter remote-deleted` lists it.

- [x] T041 [US3] Implement remote-vs-local diff in `internal/syncer/syncer.go`: after `github.ListRepos`, build a set of remote repo names; for each repo in `state.Repos` with `status=active`, check if its name exists in the remote set; if absent, transition to `status=remote-deleted`, set `remote_exists=false`, log "repo <name> no longer on remote — preserving local copy"
- [x] T042 [US3] Enforce no-delete invariant in `internal/syncer/syncer.go`: the `RunCycle` function MUST NOT call any file deletion or `os.RemoveAll` on repositories with `status=remote-deleted`; skip them in the worker pool job queue
- [x] T043 [US3] Persist `remote-deleted` status to `state.json` after each cycle in `internal/state/state.go`: `Save()` called after diff step so status survives restart
- [x] T044 [P] [US3] Add `--filter remote-deleted` output to `cmd/backup/status.go`: filter `state.Repos` by status before printing; ensure remote-deleted repos show `✗` in REMOTE column and `—` in LAST SYNC column

**Checkpoint**: `github-backup status --filter remote-deleted` lists repos whose remote was deleted. Their local `.git` directories are intact.

---

## Phase 8: User Story 4 — Web Interface for Monitoring (Priority: P3)

**Goal**: A real-time browser dashboard showing all repo statuses, live-updating via SSE, with a persistent re-auth alert when `gh` authentication fails.

**Independent Test**: Start `github-backup start --web`, open `http://localhost:8080` → confirm repo table loads. Trigger a sync → confirm table updates without page refresh. Simulate auth failure → confirm red re-auth banner appears. Re-authenticate → confirm banner clears on next cycle.

- [x] T045 [US4] Implement `//go:embed` directives in `internal/dashboard/embed.go`: embed `web/static` as `var StaticFiles embed.FS` and `web/templates` as `var TemplateFiles embed.FS`; implement `StaticFileServer() http.Handler` using `fs.Sub` + `http.FileServer(http.FS(...))`; implement `ParseTemplates() *template.Template` using `template.ParseFS`
- [x] T046 [P] [US4] Create `web/static/style.css`: styles for dashboard table (alternating rows, status badge colours: green=active, orange=error, grey=remote-deleted, red=auth-paused), re-auth alert banner (red background, full-width), and setup wizard form; clean minimal design
- [x] T047 [P] [US4] Create `web/templates/index.html`: full dashboard page including `<script>` tags for `htmx.min.js`, `htmx-ext-sse.js`, `alpine.min.js`; auth alert `<div>` wired with Alpine `x-data`/`x-show` and `@sse-auth-alert.window`; repo `<table>` wired with `hx-ext="sse"`, `sse-connect="/events"`, `sse-swap="repo-update"`; initial rows rendered server-side from Go template range over `.Repos`
- [x] T048 [P] [US4] Create `web/templates/partials/repo-row.html`: single `<tr id="repo-{{.Name}}">` with cells for Name, Status (with coloured badge), Last Sync (formatted timestamp), Remote (✓/✗); used by SSE out-of-band swaps and `GET /partials/repos`
- [x] T049 [P] [US4] Create `web/templates/partials/auth-alert.html`: dismissible banner partial with re-auth message and `gh auth login` command displayed; rendered by Go handler and swapped by Alpine on `auth-alert` SSE event
- [x] T050 [US4] Implement SSE Hub in `internal/dashboard/hub.go`: `Hub` struct with `sync.RWMutex`-protected `map[chan Event]struct{}`; `Subscribe() chan Event` (buffered size 16); `Unsubscribe(ch chan Event)` (delete + close); `Broadcast(e Event)` (RLock, non-blocking send to each client with `select`/`default` drop); `Event` struct with `Type string` and `Data any`
- [x] T051 [US4] Implement `GET /events` SSE handler in `internal/dashboard/handlers.go`: assert `http.Flusher`; set `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `X-Accel-Buffering: no`; send `event: connected\ndata: {}\n\n`; subscribe to Hub; 25-second heartbeat ticker; `select` on client channel (marshal+flush), heartbeat (`: heartbeat\n\n`), and `r.Context().Done()` (unsubscribe+return)
- [x] T052 [US4] Implement `GET /` dashboard handler in `internal/dashboard/handlers.go`: acquire `state.RLock()`; copy repo slice for template; release lock; execute `index.html` template with data struct containing `Repos []Repository` and `AuthOk bool`
- [x] T053 [P] [US4] Implement `GET /partials/repos` handler in `internal/dashboard/handlers.go`: same data as dashboard handler but executes `repo-row.html` partial in a loop; used as HTMX polling fallback
- [x] T054 [US4] Implement HTTP server in `internal/dashboard/server.go`: `Server` struct with `*http.Server`, `*Hub`, `setupMode bool`, `*template.Template`; `NewServer(cfg, state, hub, tmpl) *Server`; `Start(ctx context.Context) error` registers routes and calls `ListenAndServe`; `Shutdown(ctx)` for graceful stop; route registration extracted to `registerRoutes()` called both at start and after setup wizard completes
- [x] T055 [US4] Wire syncer to broadcast SSE events in `internal/syncer/syncer.go`: after each repo sync job completes, call `hub.Broadcast(Event{Type: "repo-update", Data: repoStatusPayload})`; after full cycle completes, broadcast `Event{Type: "sync-cycle", Data: cycleStats}`
- [x] T056 [US4] Implement auth-failure SSE broadcast and sync pause in `internal/syncer/syncer.go` + `internal/github/client.go`: when `CheckAuth` returns `ErrNotAuthenticated`, broadcast `Event{Type: "auth-alert", Data: ...}`, set `state.AuthOk=false`, skip `RunCycle`; on next cycle where `CheckAuth` succeeds, set `state.AuthOk=true` and resume normal cycle (auth-alert banner clears via next dashboard refresh)
- [x] T057 [US4] Wire `--web` flag into `cmd/backup/start.go`: when set, create Hub, parse templates via `embed.ParseTemplates()`, create `dashboard.Server`; start server goroutine; pass hub into syncer so it can broadcast; server and syncer share the same context for coordinated shutdown via `sync.WaitGroup`

**Checkpoint**: Dashboard loads at `http://localhost:8080`, updates in real time, shows auth alert when `gh` session expires.

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: Logging completeness, environment variable support, and end-to-end validation.

- [x] T058 [P] Add structured zerolog fields to all sync operations in `internal/syncer/syncer.go` and `internal/syncer/git.go`: include `repo`, `duration_ms`, `outcome`, `error` fields on every log event; use `log.Info()` for success, `log.Warn()` for skips, `log.Error()` for failures
- [x] T059 [P] Implement JSON file logging in `cmd/backup/root.go`: when `cfg.LogFile` is non-empty, open/create the file in `backup_dir`, create `zerolog.MultiWriter(consoleWriter, fileWriter)`, assign to `zerolog.DefaultLogger`
- [x] T060 [P] Add `--workers` flag default and validation in `cmd/backup/start.go`: reject `--workers 0` or negative with a usage error; cap at 20 with a warning log; document in `--help` text
- [x] T061 Validate `quickstart.md` end-to-end: follow every step in `specs/001-github-backup/quickstart.md` against the implemented binary; note any discrepancies and update `quickstart.md` to match actual behaviour
- [x] T062 [P] Update `CLAUDE.md` agent context: add final tech stack summary (all packages used, Go version, module name, key internal package responsibilities)

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: No dependencies — start immediately
- **Phase 2 (Foundational)**: Depends on Phase 1 — blocks all user story phases
- **Phase 3 (US5)**: Depends on Phase 2 — checker uses types from config/state
- **Phase 4 (US6)**: Depends on Phase 2 — setup wizard writes BackupConfiguration
- **Phase 5 (US1)**: Depends on Phase 3 and Phase 4 — startup gate and config required
- **Phase 6 (US2)**: Depends on Phase 5 — sync loop extends the initial clone pass
- **Phase 7 (US3)**: Depends on Phase 6 — remote-deletion detection is part of sync cycle
- **Phase 8 (US4)**: Depends on Phase 6 — dashboard broadcasts sync events; setup wizard (Phase 4) already added `server.go` skeleton
- **Phase 9 (Polish)**: Depends on all user story phases

### User Story Dependencies

```
Phase 1 (Setup)
    └── Phase 2 (Foundational)
            ├── Phase 3 (US5: dep check) ──────────┐
            └── Phase 4 (US6: setup wizard) ────────┤
                                                     ▼
                                          Phase 5 (US1: initial backup) 🎯 MVP
                                                     │
                                          Phase 6 (US2: sync daemon)
                                                     │
                                          ┌──────────┤
                                          ▼          ▼
                                    Phase 7 (US3)  Phase 8 (US4)
                                    remote delete  web dashboard
                                          └──────────┤
                                                     ▼
                                          Phase 9 (Polish)
```

### Within Each Phase

- Models/types before services that use them
- Services before commands that call them
- Templates before handlers that render them
- Hub before SSE handler that uses it

### Parallel Opportunities Per Phase

**Phase 1**: T003, T004, T005 all run in parallel after T001+T002

**Phase 2**: T006 and T007 in parallel → T008 after T007 → T009 → T010, T011, T012 in parallel after T009

**Phase 3 (US5)**: T013 and T014 in parallel (both in checker.go but different functions); T015 in parallel with T013/T014; T016 after all three; T017 in parallel with T016

**Phase 4 (US6)**: T018 → T019 and T023 in parallel (CLI wizard vs web handler); T020 in parallel with T023; T021 in parallel with T023; T024 in parallel with T019/T023; T022 after T019+T021; T025 after T023

**Phase 5 (US1)**: T026, T027, T028, T029 all in parallel (different files/functions); T030 after T026+T028+T029; T031 after T026+T027; T032 after T030

**Phase 6 (US2)**: T033 in parallel with T034; T035 in parallel with T034; T036 after T033+T034; T037 after T036; T038 after T037; T039 after T038; T040 in parallel with T039

**Phase 8 (US4)**: T045 first; T046, T047, T048, T049 all in parallel after T045; T050 after T045; T051 after T050; T052, T053 in parallel after T045; T054 after T051+T052+T053; T055 after T050; T056 in parallel with T055; T057 after T054+T055+T056

---

## Parallel Execution Examples

### Phase 1 Parallel Launch

```
T001 → T002 → [T003 | T004 | T005]
```

### Phase 5 (US1) Parallel Launch

```
[T026 | T027 | T028 | T029] → T030 → T031 → T032
```

### Phase 8 (US4) Parallel Launch

```
T045 → [T046 | T047 | T048 | T049 | T050 | T052 | T053]
     → T050 → T051
     → T054 (after T051+T052+T053)
     → [T055 | T056] → T057
```

---

## Implementation Strategy

### MVP First (Phase 1–5: US5, US6, US1)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational
3. Complete Phase 3: US5 — `github-backup check` works
4. Complete Phase 4: US6 — first-run wizard writes config
5. Complete Phase 5: US1 — **`github-backup start --once` clones all repos**
6. **STOP and VALIDATE**: Test that all repos appear as mirrors in backup dir
7. **MVP is deliverable** — the tool provides real backup value at this point

### Incremental Delivery

1. Setup + Foundational → foundation compiles
2. + US5 → `github-backup check` usable as standalone tool
3. + US6 → zero-friction first run, no manual config editing
4. + US1 → **MVP**: full point-in-time backup in one command
5. + US2 → automated keeps backups current
6. + US3 → data safety guarantee (deletions preserved)
7. + US4 → browser monitoring dashboard
8. Each phase adds value without breaking previous phases

---

## Notes

- `[P]` tasks touch different files or independent functions — safe to run concurrently
- `[USN]` label maps every task to its user story for traceability
- Each phase ends with a **Checkpoint** — stop and manually verify before proceeding
- The `--once` flag (T040) is essential for cron and CI validation scenarios
- `git clone --mirror` produces bare repos — normal `git log` won't work inside them without `--git-dir`; document this in quickstart if needed
- State file is the source of truth; if it is deleted, the tool treats all repos as new on next run (safe — it will re-clone or re-detect)
- Worker pool size (`--workers`) applies only within one sync cycle, not across cycles
