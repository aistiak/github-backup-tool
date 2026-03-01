package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// tomlConfig is the on-disk representation (omits runtime-only fields).
type tomlConfig struct {
	BackupDir  string    `toml:"backup_dir"`
	Interval   string    `toml:"interval"`
	WebPort    int       `toml:"web_port"`
	MaxHistory int       `toml:"max_history"`
	Log        LogConfig `toml:"log"`
}

// Write marshals cfg to TOML and writes it atomically to configPath.
// Parent directories are created if they do not exist.
func Write(cfg *BackupConfiguration, configPath string) error {
	if configPath == "" {
		configPath = DefaultConfigPath()
	}

	tc := tomlConfig{
		BackupDir:  cfg.BackupDir,
		Interval:   cfg.Interval.String(),
		WebPort:    cfg.WebPort,
		MaxHistory: cfg.MaxHistory,
		Log:        cfg.Log,
	}
	if tc.Interval == "0s" {
		tc.Interval = "30m"
	}

	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(tc); err != nil {
		return fmt.Errorf("encoding config: %w", err)
	}

	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating config directory %s: %w", dir, err)
	}

	tmpPath := configPath + ".tmp"
	if err := os.WriteFile(tmpPath, buf.Bytes(), 0644); err != nil {
		return fmt.Errorf("writing config temp file: %w", err)
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		return fmt.Errorf("renaming config file: %w", err)
	}
	return nil
}
