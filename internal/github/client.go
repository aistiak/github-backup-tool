package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
)

// ErrNotAuthenticated is returned when gh auth status fails.
var ErrNotAuthenticated = errors.New("gh is not authenticated — run: gh auth login")

// RemoteRepo represents a repository returned by gh repo list.
type RemoteRepo struct {
	Name       string `json:"name"`
	FullName   string `json:"nameWithOwner"`
	SSHURL     string `json:"sshUrl"`
	HTTPSURL   string `json:"url"`
	IsPrivate  bool   `json:"isPrivate"`
	IsFork     bool   `json:"isFork"`
	IsArchived bool   `json:"isArchived"`
}

// ListRepos lists all repositories for the authenticated user.
// Forks are excluded unless includeForks is true.
func ListRepos(ctx context.Context, includeForks bool) ([]RemoteRepo, error) {
	args := []string{
		"repo", "list",
		"--json", "name,nameWithOwner,sshUrl,url,isPrivate,isFork,isArchived",
		"--limit", "1000",
	}
	out, err := runGH(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("gh repo list: %w", err)
	}

	var repos []RemoteRepo
	if err := json.Unmarshal(out, &repos); err != nil {
		return nil, fmt.Errorf("parsing gh repo list output: %w", err)
	}

	if !includeForks {
		filtered := repos[:0]
		for _, r := range repos {
			if !r.IsFork {
				filtered = append(filtered, r)
			}
		}
		repos = filtered
	}

	return repos, nil
}

// CloneURL returns the appropriate clone URL for a repository.
// Returns SSH URL when useSSH is true, HTTPS URL otherwise.
func CloneURL(repo RemoteRepo, useSSH bool) string {
	if useSSH {
		return repo.SSHURL
	}
	return repo.HTTPSURL
}

// AuthenticatedUser returns the GitHub username from gh auth status.
func AuthenticatedUser(ctx context.Context) (string, error) {
	out, err := runGH(ctx, "api", "user", "--jq", ".login")
	if err != nil {
		return "", ErrNotAuthenticated
	}
	name := string(bytes.TrimSpace(out))
	if name == "" {
		return "", ErrNotAuthenticated
	}
	return name, nil
}

// CheckAuth verifies that gh is authenticated.
func CheckAuth(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, "gh", "auth", "status")
	if err := cmd.Run(); err != nil {
		return ErrNotAuthenticated
	}
	return nil
}

func runGH(ctx context.Context, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%w: %s", err, stderr.String())
	}
	return out, nil
}
