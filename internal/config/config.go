package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config holds all kb configuration.
type Config struct {
	Vault     VaultConfig     `toml:"vault"`
	Provider  ProviderConfig  `toml:"provider"`
	Git       GitConfig       `toml:"git"`
	Reasoning ReasoningConfig `toml:"reasoning"`
}

// VaultConfig holds the path to the active vault.
type VaultConfig struct {
	Path string `toml:"path"`
}

// ProviderConfig selects the LLM backend.
type ProviderConfig struct {
	CLI   string `toml:"cli"`   // "claude" | "opencode" | "codex"
	Model string `toml:"model"` // e.g. "sonnet" | "gpt-5.4"
}

// GitConfig controls automatic git operations.
type GitConfig struct {
	AutoSync bool   `toml:"auto_sync"`
	Remote   string `toml:"remote"`
	Branch   string `toml:"branch"`
}

// ReasoningConfig stores provider-specific reasoning controls.
type ReasoningConfig struct {
	OpenCode EffortConfig `toml:"opencode"`
	Codex    EffortConfig `toml:"codex"`
	Claude   EffortConfig `toml:"claude"`
}

type EffortConfig struct {
	Effort string `toml:"effort"`
}

// Default returns a Config with safe out-of-the-box values.
func Default() *Config {
	return &Config{
		Vault:    VaultConfig{Path: DefaultVaultPath()},
		Provider: ProviderConfig{CLI: "claude"},
		Git:      GitConfig{Remote: "origin", Branch: "main"},
		Reasoning: ReasoningConfig{
			OpenCode: EffortConfig{Effort: "medium"},
			Codex:    EffortConfig{Effort: "medium"},
			Claude:   EffortConfig{Effort: "medium"},
		},
	}
}

// Empty returns an unconfigured Config.
func Empty() *Config {
	return &Config{}
}

// DefaultVaultPath returns the suggested first vault location for kb.
func DefaultVaultPath() string {
	return "~/kb"
}

// NormalizeVaultPath expands ~, resolves relative paths, and stores a
// home-relative form when possible so config stays portable and readable.
func NormalizeVaultPath(path string) string {
	if path == "" {
		return DefaultVaultPath()
	}

	expanded := path
	if strings.HasPrefix(expanded, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			expanded = filepath.Join(home, expanded[2:])
		}
	}

	if abs, err := filepath.Abs(expanded); err == nil {
		expanded = abs
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return expanded
	}
	if expanded == home {
		return "~"
	}

	homePrefix := home + string(filepath.Separator)
	if strings.HasPrefix(expanded, homePrefix) {
		return "~" + string(filepath.Separator) + strings.TrimPrefix(expanded, homePrefix)
	}

	return expanded
}

// Path returns the canonical config file location (~/.config/kb/config.toml).
func Path() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot locate home directory: %w", err)
	}
	return filepath.Join(home, ".config", "kb", "config.toml"), nil
}

// Load reads the config file. Returns an empty config if the file does not exist.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	cfg := Empty()
	if _, err := os.Stat(p); os.IsNotExist(err) {
		applyDefaults(cfg)
		return cfg, nil
	}
	if _, err := toml.DecodeFile(p, cfg); err != nil {
		return nil, fmt.Errorf("parsing %s: %w\nRun `kb config` to repair the file", p, err)
	}
	applyDefaults(cfg)
	return cfg, nil
}

func applyDefaults(cfg *Config) {
	if cfg.Reasoning.Claude.Effort == "" {
		cfg.Reasoning.Claude.Effort = "medium"
	}
	if cfg.Reasoning.Codex.Effort == "" {
		cfg.Reasoning.Codex.Effort = "medium"
	}
	if cfg.Reasoning.OpenCode.Effort == "" {
		cfg.Reasoning.OpenCode.Effort = "medium"
	}
}

// Save writes cfg to disk, creating the directory if needed.
func (c *Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}
	f, err := os.Create(p)
	if err != nil {
		return fmt.Errorf("writing %s: %w", p, err)
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(c)
}
