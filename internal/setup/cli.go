package setup

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
)

// SetupInput holds the validated result from the first-run wizard.
type SetupInput struct {
	BackupDir       string
	IsValid         bool
	ValidationError string
}

// RunCLIWizard interactively prompts the user for a backup directory.
// It loops until the user provides a valid, writable path or cancels (Ctrl+C).
func RunCLIWizard(ctx context.Context) (*SetupInput, error) {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}

	reader := bufio.NewReader(os.Stdin)
	fmt.Println("No configuration found.")

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		fmt.Printf("Backup directory [%s]: ", cwd)
		line, err := reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("reading input: %w", err)
		}

		path := strings.TrimSpace(line)
		if path == "" {
			path = cwd
		}

		if validErr := ValidatePath(path); validErr != nil {
			fmt.Fprintf(os.Stderr, "Error: %v — please try again.\n", validErr)
			continue
		}

		return &SetupInput{BackupDir: path, IsValid: true}, nil
	}
}

// ValidatePath checks that path can be created and written to.
func ValidatePath(path string) error {
	if err := os.MkdirAll(path, 0755); err != nil {
		return fmt.Errorf("cannot create directory %s: %w", path, err)
	}

	// Confirm write permission with a temp file
	tmp, err := os.CreateTemp(path, ".github-backup-write-test-*")
	if err != nil {
		return fmt.Errorf("directory %s is not writable: %w", path, err)
	}
	tmp.Close()
	os.Remove(tmp.Name())
	return nil
}
