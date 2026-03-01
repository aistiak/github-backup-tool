package backup

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/aistiak/github-backup-tool/internal/config"
	"github.com/aistiak/github-backup-tool/internal/state"
	"github.com/spf13/cobra"
)

var (
	formatFlag string
	filterFlag string
)

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Print current backup state",
	Long: `Print the current backup state to stdout as a table (or JSON).
Reads from state.json in the backup directory; does not start the daemon.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runStatus(cmd)
	},
}

func runStatus(cmd *cobra.Command) error {
	// Resolve backup dir
	dir := backupDir
	if dir == "" {
		resolvedCfgPath := cfgPath
		if resolvedCfgPath == "" {
			resolvedCfgPath = config.DefaultConfigPath()
		}
		if config.Exists(resolvedCfgPath) {
			cfg, err := config.Load(resolvedCfgPath)
			if err != nil {
				return fmt.Errorf("loading config: %w", err)
			}
			dir = cfg.BackupDir
		}
	}

	if dir == "" {
		return fmt.Errorf("no backup directory configured — run 'github-backup start' first")
	}

	st, err := state.Load(dir)
	if err != nil {
		return fmt.Errorf("loading state: %w", err)
	}

	// Apply filter
	repos := filterRepos(st.Repos, filterFlag)

	if formatFlag == "json" {
		out, err := json.MarshalIndent(repos, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(out))
		return nil
	}

	// Table output
	if len(repos) == 0 {
		fmt.Println("No repositories found.")
		return nil
	}

	fmt.Fprintf(os.Stdout, "%-30s %-16s %-22s %s\n", "NAME", "STATUS", "LAST SYNC", "REMOTE")
	fmt.Fprintf(os.Stdout, "%-30s %-16s %-22s %s\n",
		repeat("-", 29), repeat("-", 15), repeat("-", 21), repeat("-", 6))

	for _, r := range repos {
		lastSync := "—"
		if !r.LastSyncAt.IsZero() {
			lastSync = r.LastSyncAt.Format("2006-01-02 15:04")
		}
		remote := "✓"
		if !r.RemoteExists {
			remote = "✗"
		}
		fmt.Fprintf(os.Stdout, "%-30s %-16s %-22s %s\n",
			r.Name, string(r.Status), lastSync, remote)
	}
	return nil
}

func filterRepos(repos []state.Repository, filter string) []state.Repository {
	if filter == "all" || filter == "" {
		return repos
	}
	var out []state.Repository
	for _, r := range repos {
		switch filter {
		case "active":
			if r.Status == state.StatusActive {
				out = append(out, r)
			}
		case "remote-deleted":
			if r.Status == state.StatusRemoteDeleted {
				out = append(out, r)
			}
		case "error":
			if r.Status == state.StatusError {
				out = append(out, r)
			}
		}
	}
	return out
}

func repeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}

func init() {
	statusCmd.Flags().StringVar(&formatFlag, "format", "table", "Output format: table, json")
	statusCmd.Flags().StringVar(&filterFlag, "filter", "all", "Filter: all, active, remote-deleted, error")
}
