package checker

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// CheckResult holds the result of a dependency check.
type CheckResult struct {
	GitFound   bool
	GitPath    string
	GitVersion string

	GhFound   bool
	GhPath    string
	GhVersion string

	Authenticated bool
	GhUsername    string

	GitInstallMsg string
	GhInstallMsg  string
	AuthMsg       string
}

// AllPassed returns true when git, gh, and gh auth are all good.
func (r *CheckResult) AllPassed() bool {
	return r.GitFound && r.GhFound && r.Authenticated
}

// Check runs all prerequisite checks and returns a CheckResult.
func Check(ctx context.Context) (*CheckResult, error) {
	result := &CheckResult{}

	// Check git
	if path, err := exec.LookPath("git"); err == nil {
		result.GitFound = true
		result.GitPath = path
		result.GitVersion = binaryVersion(ctx, "git", "--version")
	} else {
		result.GitInstallMsg = installMsg("git")
	}

	// Check gh
	if path, err := exec.LookPath("gh"); err == nil {
		result.GhFound = true
		result.GhPath = path
		result.GhVersion = binaryVersion(ctx, "gh", "--version")
	} else {
		result.GhInstallMsg = installMsg("gh")
	}

	// Check gh auth (only if gh exists)
	if result.GhFound {
		username, ok := checkGhAuth(ctx)
		result.Authenticated = ok
		result.GhUsername = username
		if !ok {
			result.AuthMsg = "Run 'gh auth login' to authenticate with GitHub."
		}
	}

	return result, nil
}

func binaryVersion(ctx context.Context, name string, args ...string) string {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	// Return first line only
	lines := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)
	return lines[0]
}

func checkGhAuth(ctx context.Context) (username string, ok bool) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "gh", "auth", "status")
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		return "", false
	}
	// Parse username from stderr output: "Logged in to github.com account <name> (...)"
	for _, line := range strings.Split(stderr.String(), "\n") {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "Logged in to") || strings.Contains(line, "account") {
			parts := strings.Fields(line)
			for i, p := range parts {
				if p == "account" && i+1 < len(parts) {
					return parts[i+1], true
				}
			}
		}
	}
	return "", true // authenticated but couldn't parse username
}

func installMsg(dep string) string {
	var b strings.Builder

	switch runtime.GOOS {
	case "darwin":
		fmt.Fprintf(&b, "To install %s on macOS:\n  brew install %s\n", dep, dep)
	case "linux":
		fmt.Fprintf(&b, "To install %s on Linux:\n", dep)
		fmt.Fprintf(&b, "  Debian/Ubuntu:  sudo apt install %s\n", dep)
		fmt.Fprintf(&b, "  Fedora/RHEL:    sudo dnf install %s\n", dep)
	case "windows":
		fmt.Fprintf(&b, "To install %s on Windows:\n  winget install %s\n", dep, dep)
	default:
		fmt.Fprintf(&b, "Install %s from your system package manager or https://cli.github.com/\n", dep)
	}

	if dep == "gh" {
		b.WriteString("\nAfter installing, authenticate with:\n  gh auth login\n")
	}
	fmt.Fprintf(&b, "\nThen re-run: github-backup check\n")
	return b.String()
}
