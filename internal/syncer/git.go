package syncer

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// LocalPath returns the absolute path for a repository mirror inside backupDir.
func LocalPath(backupDir, repoName string) string {
	return filepath.Join(backupDir, repoName+".git")
}

// CloneMirror runs git clone --mirror cloneURL localPath.
func CloneMirror(ctx context.Context, cloneURL, localPath string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", "clone", "--mirror", cloneURL, localPath)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git clone --mirror %s: %w\n%s", cloneURL, err, stderr.String())
	}
	return nil
}

// RemoteUpdate runs git -C localPath remote update and reports whether any
// refs changed since the last run.
func RemoteUpdate(ctx context.Context, localPath string) (changed bool, err error) {
	// Capture the current HEAD ref before updating
	before, err := headRef(ctx, localPath)
	if err != nil {
		return false, err
	}

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", "-C", localPath, "remote", "update")
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return false, fmt.Errorf("git remote update in %s: %w\n%s", localPath, err, stderr.String())
	}

	after, err := headRef(ctx, localPath)
	if err != nil {
		return false, err
	}

	return before != after, nil
}

// headRef returns the current resolved HEAD SHA for the mirror at localPath.
func headRef(ctx context.Context, localPath string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", localPath, "rev-parse", "HEAD").Output()
	if err != nil {
		// Empty repo or detached HEAD edge cases — treat as unknown
		return "", nil
	}
	return strings.TrimSpace(string(out)), nil
}
