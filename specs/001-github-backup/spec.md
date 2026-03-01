# Feature Specification: GitHub Account Backup Tool

**Feature Branch**: `001-github-backup`
**Created**: 2026-03-01
**Status**: Draft
**Input**: User description: "i want to make a tool that will backup personal github account locally, check remote repos on interval and pull if there was any latest change in the repo, but if any repo is deleted from remote git no need to remove it locally, it would be a cli tool with a web interface that can be started with flag"

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Initial Account Backup (Priority: P1)

A developer wants to create a local backup of all their GitHub repositories in one command. They run the CLI tool with their GitHub credentials/token and the tool automatically clones all repositories from their personal GitHub account to a local directory.

**Why this priority**: This is the foundational capability. Without it, no other feature can function. It delivers immediate value as a complete backup solution even without automation.

**Independent Test**: Can be fully tested by running the CLI with a GitHub token and verifying all remote repositories, including all their branches, are cloned locally. Delivers a complete point-in-time backup.

**Acceptance Scenarios**:

1. **Given** a user has a GitHub account with multiple repositories, **When** they run the tool with their GitHub token, **Then** all public and private repositories from their account are cloned into a designated local backup directory, with all branches tracked.
2. **Given** the backup directory already contains some cloned repositories, **When** the tool runs an initial backup, **Then** repositories already cloned locally are updated rather than re-cloned from scratch, and any new branches are fetched.
3. **Given** the tool encounters an individual repository it cannot access, **When** performing the initial backup, **Then** it skips that repository, logs a warning, and continues backing up the remaining repositories.

---

### User Story 2 - Automated Sync on Interval (Priority: P2)

A developer wants the tool to run continuously in the background and automatically detect when any of their GitHub repositories have new commits, then pull those changes locally to keep the backup current.

**Why this priority**: Automates the backup process so the developer does not need to manually trigger syncs. This is the core differentiating value over a simple clone script.

**Independent Test**: Can be tested by starting the tool in continuous watch mode, pushing a commit to a remote repository, and verifying the local backup is updated within the configured interval period.

**Acceptance Scenarios**:

1. **Given** the tool is running with a configured check interval, **When** a repository on GitHub receives new commits on any branch, **Then** the tool detects the change and pulls the latest commits for all branches to the local backup within the next interval cycle.
2. **Given** the tool is running, **When** a check interval completes with no changes on any repository or branch, **Then** the tool logs a "no changes" status and waits for the next interval without modifying local files.
3. **Given** the tool is running and a pull fails due to a network error, **When** the sync attempt occurs, **Then** the tool logs the error, leaves the local repository in its last known good state, and retries on the next interval.

---

### User Story 3 - Deleted Remote Repository Preservation (Priority: P2)

A developer deletes a repository from GitHub but wants to ensure the local backup copy is preserved and not automatically removed.

**Why this priority**: Data preservation is a core design requirement. Users explicitly want the local copy to outlive the remote, ensuring no data loss from accidental or intentional remote deletions.

**Independent Test**: Can be tested by deleting a repository from GitHub, waiting for the next sync cycle, and verifying the local copy still exists and is unchanged.

**Acceptance Scenarios**:

1. **Given** a repository exists locally and on GitHub, **When** the repository is deleted from GitHub, **Then** the local backup copy remains intact and is not deleted or modified by the tool.
2. **Given** a repository exists locally but no longer exists on GitHub, **When** the tool runs its sync check, **Then** it logs that the repository is no longer on the remote and marks it as "remote-deleted" without removing local files.
3. **Given** a repository was previously synced but is now absent from the remote, **When** the user views the tool status, **Then** they can distinguish between actively-synced repositories and locally-preserved (remote-deleted) repositories.

---

### User Story 4 - Web Interface for Monitoring (Priority: P3)

A developer wants to monitor the backup status of all repositories through a browser-based interface that can be started alongside the CLI tool using a flag.

**Why this priority**: Provides a user-friendly way to monitor backup health and history without needing to read log files. Lower priority as the CLI alone delivers full functionality.

**Independent Test**: Can be tested by starting the tool with the web interface flag, opening the browser to the local address, and verifying repository sync status, last sync times, and any errors are displayed.

**Acceptance Scenarios**:

1. **Given** the tool is started with the web interface flag, **When** a user opens the local web address in a browser, **Then** they see a dashboard listing all backed-up repositories with their last sync time and current status.
2. **Given** the web interface is running, **When** a repository sync completes (success or failure), **Then** the dashboard updates to reflect the latest status without requiring a manual page refresh.
3. **Given** the web interface is running, **When** a user views a specific repository entry, **Then** they can see whether the remote still exists, the last successful sync time, and any recent errors.
4. **Given** the tool is running in daemon mode and `gh` authentication expires or is revoked, **When** the next sync cycle detects the auth failure, **Then** the web interface displays a persistent banner or alert prompting the user to re-authenticate by running `gh auth login`, and all syncs are paused until authentication is restored.

---

### User Story 5 - Prerequisite Check and Setup Guidance (Priority: P1)

A developer installs the backup tool on a machine where the GitHub CLI (`gh`) is not yet installed. On first run, the tool detects the missing dependency and displays clear, actionable instructions for how to install and authenticate `gh` before proceeding.

**Why this priority**: The tool depends entirely on `gh` to interact with GitHub. Without it, no operation is possible. Surfacing this early with guidance prevents a confusing failure experience and unblocks the user immediately.

**Independent Test**: Can be fully tested by running the tool on a system without `gh` installed and verifying it outputs installation instructions and exits cleanly without crashing.

**Acceptance Scenarios**:

1. **Given** `gh` is not installed on the system, **When** the user runs the backup tool, **Then** the tool detects the missing dependency, displays step-by-step instructions for installing `gh` on the user's operating system, and exits without performing any backup operations.
2. **Given** `gh` is installed but the user has not authenticated it, **When** the user runs the backup tool, **Then** the tool detects the unauthenticated state, displays instructions for running `gh auth login` in the CLI output, and exits with a clear message.
3. **Given** `gh` is installed and authenticated, **When** the user runs the backup tool, **Then** the prerequisite check passes silently and the tool proceeds with normal operation.

---

### User Story 6 - First-Run Setup Wizard (Priority: P1)

A developer runs the backup tool for the first time on a machine where no config file exists. Instead of crashing or showing an unhelpful error, the tool detects the missing configuration and guides the user through choosing a backup directory — either interactively in the terminal or through a setup page in the web interface if `--web` was passed.

**Why this priority**: Without a backup directory, nothing works. Blocking first-time users with an error and pointing them at a config file creates unnecessary friction. An interactive setup removes the need to read any documentation before getting value from the tool.

**Independent Test**: Can be fully tested by running the tool with no config file and verifying it prompts for a directory, accepts input, writes a config file, and proceeds to back up without manual config editing.

**Acceptance Scenarios**:

1. **Given** no config file exists and the CLI is run without `--web`, **When** the tool starts, **Then** it prints a first-run prompt asking whether the user wants to use the current directory or specify a different one, waits for input, and proceeds with the chosen directory.
2. **Given** no config file exists and the CLI is run with `--web`, **When** the user opens the browser, **Then** they see a setup wizard page (not the dashboard) that lets them type or browse a backup directory path and confirm, after which the tool writes the config and switches to the normal dashboard.
3. **Given** a backup directory is chosen during setup, **When** the user confirms, **Then** the tool writes a `config.toml` to the default config location, creates the backup directory if it does not already exist, and immediately begins the initial clone pass.
4. **Given** the user presses Enter without input during the CLI prompt, **When** no custom path is provided, **Then** the current working directory is used as the backup directory.
5. **Given** the user provides an invalid or unwritable path during setup, **When** the tool tries to create or access the directory, **Then** it displays a clear error and re-prompts without exiting.

---

### Edge Cases

- What happens when the GitHub API rate limit is reached during a sync cycle?
- How does the system handle a repository that is renamed on GitHub?
- What happens when local disk space runs out during a clone or pull operation?
- How does the tool behave if the GitHub token expires or is revoked mid-operation?
- What happens if two sync cycles overlap because a previous cycle takes longer than the configured interval?
- How does the system handle repositories that transition from public to private after initial backup?
- What happens if `gh` is uninstalled or de-authenticated while the tool is running in daemon mode? (see FR-015)

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The tool MUST authenticate with GitHub using a personal access token to access both public and private repositories belonging to the authenticated user.
- **FR-002**: The tool MUST clone all non-fork repositories from the authenticated user's GitHub account to a user-specified local backup directory on first run. Forked repositories are excluded by default; an `--include-forks` CLI flag enables their inclusion. Cloning uses HTTPS URLs by default (authenticated transparently via `gh`'s credential helper); a `--ssh` flag switches to SSH URLs for users who prefer that protocol.
- **FR-003**: The tool MUST check each remote repository for new changes at a user-configurable interval, with a default of 30 minutes. Within each sync cycle, repositories MUST be processed in parallel using a bounded worker pool; the worker count defaults to 4 and is configurable via `--workers N`.
- **FR-004**: The tool MUST pull the latest changes from the remote for any repository where new commits are detected since the last sync.
- **FR-005**: The tool MUST preserve local repository copies when the corresponding remote repository is deleted from GitHub; local copies MUST NOT be removed.
- **FR-006**: The tool MUST mark repositories whose remote has been deleted with a visible "remote-deleted" status in logs and the web interface.
- **FR-007**: The tool MUST operate as a CLI application, accepting configuration via command-line flags and optionally a configuration file.
- **FR-008**: The tool MUST start a local web-based monitoring interface when a dedicated CLI flag (e.g., `--web`) is provided.
- **FR-009**: The web interface MUST display all backed-up repositories with their sync status, last sync time, and remote availability.
- **FR-010**: The tool MUST log all sync operations, errors, and status changes to a persistent log file.
- **FR-011**: The tool MUST handle GitHub API rate limits gracefully by pausing sync operations and resuming when the rate limit resets, without crashing.
- **FR-012**: The tool MUST skip individual repositories that fail to sync and continue with remaining repositories, logging each failure.
- **FR-013**: The tool MUST support running as a persistent background process for continuous automated syncing.
- **FR-014**: The tool MUST check for `gh` installation and active authentication before performing any operation, displaying OS-appropriate installation or `gh auth login` instructions and exiting cleanly if either check fails.
- **FR-015**: When `gh` authentication expires or is revoked while the tool is running in daemon mode, the tool MUST log a prominent re-authentication warning in the CLI output (e.g., `[AUTH ERROR] GitHub session expired — run 'gh auth login' to reconnect`) and surface a persistent re-authentication alert in the web interface dashboard, without crashing or stopping the daemon process.
- **FR-016**: When no config file is detected at startup and the tool is run in CLI mode (without `--web`), the tool MUST interactively prompt the user to choose a backup directory (defaulting to the current working directory on empty input), then write a config file and continue without requiring a restart.
- **FR-017**: When no config file is detected at startup and the tool is run with `--web`, the tool MUST serve a setup wizard page in the browser instead of the dashboard, collect the backup directory from the user, write a config file, and transition to the normal dashboard without a restart.

### Key Entities

- **Repository**: A GitHub repository being tracked; has a remote URL, local path, last sync time, sync status (active, remote-deleted, error), and sync history.
- **Backup Configuration**: User-defined settings including GitHub token, local backup directory path, sync interval, and web interface preferences.
- **Sync Record**: A log entry capturing the outcome of a sync attempt for a repository, including timestamp, status, and any error details.
- **User Account**: The authenticated GitHub user whose repositories are being backed up; determines the scope of repositories to track.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A user can back up all their GitHub repositories with a single command, completing the initial clone of up to 50 repositories within 10 minutes on a standard internet connection.
- **SC-002**: The tool detects and pulls remote changes within one sync interval of a commit being pushed to GitHub, ensuring backups are never more than one interval out of date.
- **SC-003**: Zero local repositories are deleted or modified by the tool when their corresponding remote repositories are removed from GitHub.
- **SC-004**: The tool recovers automatically from transient errors (network timeouts, API rate limits) without user intervention, resuming normal sync operations on the next scheduled cycle.
- **SC-005**: The web interface loads and displays up-to-date repository status within 3 seconds of being opened in a browser.
- **SC-006**: The tool consumes no more than 100MB of memory during routine sync operations regardless of the number of repositories being monitored.

## Assumptions

- The tool targets personal GitHub accounts (not GitHub organizations) as the primary use case.
- Forked repositories are excluded from backup by default; users who want forks included must pass `--include-forks`.
- HTTPS is the default clone protocol, authenticated via `gh`'s credential helper (no SSH key setup required). Users may opt into SSH with `--ssh`.
- The GitHub CLI (`gh`) must be installed and authenticated on the host machine; it is the sole mechanism for interacting with GitHub. The tool checks for this on startup and provides setup instructions if missing.
- Git must be installed and available on the host machine for clone, fetch, and pull operations.
- All branches of each repository are tracked and synced, not just the default branch.
- The sync interval defaults to 30 minutes as a balance between backup freshness and GitHub API rate limits.
- Within each sync cycle, repositories are synced in parallel using a bounded goroutine worker pool (default 4 workers, configurable via `--workers N`). Setting `--workers 1` gives sequential behaviour.
- The web interface runs on localhost only and does not require external access or authentication, as it is intended for single-user personal use.
- Configuration (backup path, interval) can be provided via CLI flags, a config file, or the first-run setup wizard; authentication is handled entirely through `gh`'s existing session.
- If no config file is found, the tool enters a first-run setup wizard rather than exiting with an error; this wizard creates the config file so subsequent runs load it normally.
- A repository renamed on GitHub is treated as a new repository (re-cloned under the new name); the old local copy is preserved as if its remote were deleted.
- When `gh` authentication fails at runtime, syncs are paused and the user is alerted in both the CLI logs and the web interface; the daemon does not exit.

## Clarifications

### Session 2026-03-01

- Q: Should forked repositories be included in the backup? → A: Exclude forks by default; add `--include-forks` CLI flag to opt in.
- Q: Which protocol should be used for `git clone --mirror`? → A: HTTPS by default via `gh` credential helper; `--ssh` flag to opt into SSH URLs.
- Q: Should repositories be synced in parallel within a single cycle? → A: Parallel with configurable worker count (default 4, `--workers N` flag); `--workers 1` gives sequential behaviour.
