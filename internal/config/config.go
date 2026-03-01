package config

import (
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

// BackupConfiguration holds all user-defined settings.
type BackupConfiguration struct {
	BackupDir   string        `toml:"backup_dir"`
	Interval    time.Duration `toml:"interval"`
	WebEnabled  bool          `toml:"-"` // set by --web flag, not config file
	WebPort     int           `toml:"web_port"`
	IncludeForks bool         `toml:"-"` // set by --include-forks flag
	UseSSH      bool          `toml:"-"` // set by --ssh flag
	Workers     int           `toml:"-"` // set by --workers flag
	Log         LogConfig     `toml:"log"`
	MaxHistory  int           `toml:"max_history"`
}

// LogConfig holds logging settings.
type LogConfig struct {
	Level string `toml:"level"`
	File  string `toml:"file"`
}

// DefaultConfigPath returns the platform config path for github-backup.
// Primary: ~/.config/github-backup/config.toml
// Fallback: ./config.toml
func DefaultConfigPath() string {
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "github-backup", "config.toml")
	}
	return "config.toml"
}

// Exists reports whether a config file exists at the given path.
// If path is empty, DefaultConfigPath() is used.
func Exists(configPath string) bool {
	if configPath == "" {
		configPath = DefaultConfigPath()
	}
	_, err := os.Stat(configPath)
	return err == nil
}

// Load reads and parses the TOML config at path, applying defaults for
// any fields not set in the file.
func Load(path string) (*BackupConfiguration, error) {
	cfg := defaults()
	if _, err := toml.DecodeFile(path, cfg); err != nil {
		return nil, err
	}
	applyDefaults(cfg)
	return cfg, nil
}

func defaults() *BackupConfiguration {
	return &BackupConfiguration{
		Interval:   30 * time.Minute,
		WebPort:    8080,
		Workers:    4,
		MaxHistory: 20,
		Log: LogConfig{
			Level: "info",
		},
	}
}

func applyDefaults(cfg *BackupConfiguration) {
	if cfg.Interval == 0 {
		cfg.Interval = 30 * time.Minute
	}
	if cfg.WebPort == 0 {
		cfg.WebPort = 8080
	}
	if cfg.MaxHistory == 0 {
		cfg.MaxHistory = 20
	}
	if cfg.Log.Level == "" {
		cfg.Log.Level = "info"
	}
	if cfg.Workers == 0 {
		cfg.Workers = 4
	}
}
