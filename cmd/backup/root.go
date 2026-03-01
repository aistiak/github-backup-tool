package backup

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/aistiak/github-backup-tool/internal/config"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

var (
	cfgPath   string
	backupDir string
	logLevel  string
	webFlag   bool
	webPort   int
	showVer   bool
)

// version is set at build time via -ldflags.
var version = "dev"

var rootCmd = &cobra.Command{
	Use:   "github-backup",
	Short: "Backup your GitHub repositories locally",
	Long: `github-backup mirrors all your GitHub repositories to a local directory,
keeps them up to date on a configurable interval, and preserves local copies
even when remote repositories are deleted.`,
	SilenceErrors: true,
	SilenceUsage:  true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if showVer {
			fmt.Println("github-backup " + version)
			return nil
		}
		return cmd.Help()
	},
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Skip logger setup for version/help
		if cmd.Name() == "help" {
			return nil
		}
		return setupLogger(cmd)
	},
}

func setupLogger(cmd *cobra.Command) error {
	level, err := zerolog.ParseLevel(logLevel)
	if err != nil {
		level = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(level)
	zerolog.TimeFieldFormat = time.RFC3339

	consoleWriter := zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: "15:04:05"}
	var writers []io.Writer
	writers = append(writers, consoleWriter)

	// Attach JSON file writer if config is loaded and log.file is set.
	// At root-level PersistentPreRunE, config may not be loaded yet;
	// subcommands that load config will call attachFileLogger themselves.
	log.Logger = zerolog.New(zerolog.MultiLevelWriter(writers...)).With().Timestamp().Logger()
	return nil
}

// AttachFileLogger opens the log file and adds it as a JSON writer. Called by
// subcommands after loading config.
func AttachFileLogger(cfg *config.BackupConfiguration) error {
	if cfg.Log.File == "" {
		return nil
	}
	logPath := cfg.Log.File
	if !isAbsPath(logPath) && cfg.BackupDir != "" {
		logPath = cfg.BackupDir + "/" + logPath
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("opening log file %s: %w", logPath, err)
	}
	consoleWriter := zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: "15:04:05"}
	log.Logger = zerolog.New(zerolog.MultiLevelWriter(consoleWriter, f)).With().Timestamp().Logger()
	return nil
}

func isAbsPath(p string) bool {
	return len(p) > 0 && (p[0] == '/' || p[0] == '\\' || (len(p) > 2 && p[1] == ':'))
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&cfgPath, "config", "c", "", "Config file path (default: ~/.config/github-backup/config.toml)")
	rootCmd.PersistentFlags().StringVar(&backupDir, "backup-dir", "", "Override backup directory")
	rootCmd.PersistentFlags().StringVar(&logLevel, "log-level", "info", "Log verbosity: debug, info, warn, error")
	rootCmd.PersistentFlags().BoolVar(&webFlag, "web", false, "Start the web monitoring dashboard")
	rootCmd.PersistentFlags().IntVar(&webPort, "port", 8080, "Port for the web dashboard")
	rootCmd.PersistentFlags().BoolVarP(&showVer, "version", "v", false, "Print version and exit")

	// Bind environment variables
	if v := os.Getenv("GITHUB_BACKUP_CONFIG"); v != "" && cfgPath == "" {
		cfgPath = v
	}
	if v := os.Getenv("GITHUB_BACKUP_DIR"); v != "" && backupDir == "" {
		backupDir = v
	}
	if v := os.Getenv("GITHUB_BACKUP_LOG_LEVEL"); v != "" {
		logLevel = v
	}

	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(checkCmd)
}
