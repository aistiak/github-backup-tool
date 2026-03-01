package backup

import (
	"fmt"
	"os"

	"github.com/aistiak/github-backup-tool/internal/checker"
	"github.com/spf13/cobra"
)

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Run the dependency check",
	Long: `Check that git and gh are installed and gh is authenticated.
Exits 0 if all checks pass, 1 if any fail.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runCheck(cmd)
	},
}

func runCheck(cmd *cobra.Command) error {
	result, err := checker.Check(cmd.Context())
	if err != nil {
		return err
	}

	printCheck(result.GitFound, "git", result.GitPath, result.GitVersion)
	printCheck(result.GhFound, "gh", result.GhPath, result.GhVersion)
	printAuthCheck(result.Authenticated, result.GhUsername)

	if result.AllPassed() {
		fmt.Println("All checks passed.")
		return nil
	}

	// Print install/auth instructions
	if !result.GitFound {
		fmt.Fprintln(os.Stderr, "\n"+result.GitInstallMsg)
	}
	if !result.GhFound {
		fmt.Fprintln(os.Stderr, "\n"+result.GhInstallMsg)
	}
	if result.GhFound && !result.Authenticated {
		fmt.Fprintln(os.Stderr, "\n"+result.AuthMsg)
	}

	os.Exit(1)
	return nil
}

func printCheck(found bool, name, path, version string) {
	if found {
		fmt.Printf("✓ %-6s found at %s (%s)\n", name, path, version)
	} else {
		fmt.Printf("✗ %-6s not found in PATH\n", name)
	}
}

func printAuthCheck(ok bool, username string) {
	if ok {
		if username != "" {
			fmt.Printf("✓ %-6s logged in as %s (github.com)\n", "auth", username)
		} else {
			fmt.Printf("✓ %-6s authenticated (github.com)\n", "auth")
		}
	} else {
		fmt.Printf("✗ %-6s not authenticated — run: gh auth login\n", "auth")
	}
}
