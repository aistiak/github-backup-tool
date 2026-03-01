package backup

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/aistiak/github-backup-tool/internal/checker"
	"github.com/aistiak/github-backup-tool/internal/config"
	"github.com/aistiak/github-backup-tool/internal/dashboard"
	"github.com/aistiak/github-backup-tool/internal/setup"
	"github.com/aistiak/github-backup-tool/internal/state"
	"github.com/aistiak/github-backup-tool/internal/syncer"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	intervalFlag     string
	onceFlag         bool
	workersFlag      int
	includeForksFlag bool
	sshFlag          bool
)

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the backup daemon",
	Long: `Start the backup daemon. Runs the initial clone pass then begins the sync
interval loop. Blocks until interrupted (Ctrl+C / SIGTERM).

On first run (no config file), the tool will prompt for a backup directory.
With --web, a setup wizard is served at http://localhost:<port>/setup instead.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if workersFlag <= 0 || workersFlag > 20 {
			return fmt.Errorf("--workers must be between 1 and 20 (got %d)", workersFlag)
		}
		return runStart(cmd)
	},
}

func runStart(cmd *cobra.Command) error {
	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ── Step 1: resolve config path ──────────────────────────────────────────
	resolvedCfgPath := cfgPath
	if resolvedCfgPath == "" {
		resolvedCfgPath = config.DefaultConfigPath()
	}

	// ── Step 2: first-run setup wizard ───────────────────────────────────────
	if !config.Exists(resolvedCfgPath) {
		if webFlag {
			// Web setup: start server in setup mode, parse templates first
			tmpl, err := dashboard.ParseTemplates()
			if err != nil {
				return fmt.Errorf("parsing templates: %w", err)
			}

			hub := dashboard.NewHub()
			srv := dashboard.NewServer(webPort, nil, hub, tmpl, resolvedCfgPath, true)

			fmt.Printf("No configuration found. Open http://localhost:%d to complete setup.\n", webPort)

			// Block until setup completes or ctx is cancelled
			var setupErr error
			var wg sync.WaitGroup
			wg.Add(1)
			go func() {
				defer wg.Done()
				setupErr = srv.Start(ctx)
			}()

			// Wait for config to be written (poll)
			for !config.Exists(resolvedCfgPath) {
				select {
				case <-ctx.Done():
					wg.Wait()
					return nil
				case <-time.After(500 * time.Millisecond):
				}
			}
			// Config written — continue to normal startup (server keeps running)
			_ = setupErr
		} else {
			input, err := setup.RunCLIWizard(ctx)
			if err != nil {
				return err
			}

			cfg := &config.BackupConfiguration{
				BackupDir:  input.BackupDir,
				Interval:   30 * time.Minute,
				WebPort:    webPort,
				MaxHistory: 20,
				Log:        config.LogConfig{Level: "info"},
			}

			if err := config.Write(cfg, resolvedCfgPath); err != nil {
				return fmt.Errorf("writing config: %w", err)
			}
			log.Info().Str("path", resolvedCfgPath).Msg("Configuration saved")
		}
	}

	// ── Step 3: load config ──────────────────────────────────────────────────
	cfg, err := config.Load(resolvedCfgPath)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	// Override config fields from flags
	if backupDir != "" {
		cfg.BackupDir = backupDir
	}
	cfg.WebEnabled = webFlag
	cfg.WebPort = webPort
	cfg.IncludeForks = includeForksFlag
	cfg.UseSSH = sshFlag
	cfg.Workers = workersFlag

	// Parse interval flag
	if intervalFlag != "30m" {
		dur, err := time.ParseDuration(intervalFlag)
		if err != nil {
			return fmt.Errorf("invalid --interval: %w", err)
		}
		cfg.Interval = dur
	}

	if cfg.BackupDir == "" {
		return fmt.Errorf("backup_dir is not set — run 'github-backup start' to configure")
	}

	if err := os.MkdirAll(cfg.BackupDir, 0755); err != nil {
		return fmt.Errorf("creating backup dir: %w", err)
	}

	// Attach file logger if configured
	if err := AttachFileLogger(cfg); err != nil {
		log.Warn().Err(err).Msg("could not open log file")
	}

	// ── Step 4: dependency check ─────────────────────────────────────────────
	result, err := checker.Check(ctx)
	if err != nil {
		return err
	}
	if !result.AllPassed() {
		if !result.GitFound {
			fmt.Fprintln(os.Stderr, result.GitInstallMsg)
		}
		if !result.GhFound {
			fmt.Fprintln(os.Stderr, result.GhInstallMsg)
		}
		if result.GhFound && !result.Authenticated {
			fmt.Fprintln(os.Stderr, result.AuthMsg)
		}
		os.Exit(1)
	}
	log.Debug().Msg("all prerequisites met")

	// ── Step 5: load state ───────────────────────────────────────────────────
	st, err := state.Load(cfg.BackupDir)
	if err != nil {
		return fmt.Errorf("loading state: %w", err)
	}

	// ── Step 6: start web dashboard (if --web) ───────────────────────────────
	var hub *dashboard.Hub
	var wg sync.WaitGroup

	if cfg.WebEnabled {
		tmpl, err := dashboard.ParseTemplates()
		if err != nil {
			return fmt.Errorf("parsing templates: %w", err)
		}
		hub = dashboard.NewHub()
		srv := dashboard.NewServer(cfg.WebPort, st, hub, tmpl, resolvedCfgPath, false)

		log.Info().Str("addr", fmt.Sprintf("http://localhost%s", srv.Addr())).Msg("web dashboard started")

		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := srv.Start(ctx); err != nil {
				log.Error().Err(err).Msg("web server error")
			}
		}()
	}

	// ── Step 7: run sync ─────────────────────────────────────────────────────
	s := syncer.New(cfg, st, hub)

	wg.Add(1)
	go func() {
		defer wg.Done()
		if onceFlag {
			if err := s.InitialClone(ctx); err != nil {
				log.Error().Err(err).Msg("initial clone error")
			}
			if err := s.RunCycle(ctx); err != nil {
				log.Error().Err(err).Msg("sync cycle error")
			}
			stop()
			return
		}
		if err := s.Start(ctx); err != nil {
			log.Error().Err(err).Msg("sync daemon error")
		}
	}()

	wg.Wait()
	log.Info().Msg("shutdown complete")
	return nil
}

func init() {
	startCmd.Flags().StringVar(&intervalFlag, "interval", "30m", "Sync interval (e.g. 5m, 1h)")
	startCmd.Flags().BoolVar(&onceFlag, "once", false, "Run one sync cycle then exit")
	startCmd.Flags().IntVar(&workersFlag, "workers", 4, "Parallel worker count (1–20)")
	startCmd.Flags().BoolVar(&includeForksFlag, "include-forks", false, "Include forked repositories in backup")
	startCmd.Flags().BoolVar(&sshFlag, "ssh", false, "Use SSH URLs instead of HTTPS for cloning")
}

// statusOutput formats status for --format json (used by status command)
func reposToJSON(repos []state.Repository) ([]byte, error) {
	return json.MarshalIndent(repos, "", "  ")
}
