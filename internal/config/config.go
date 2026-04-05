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
	API       APIConfig       `toml:"api"`
	Git       GitConfig       `toml:"git"`
	Reasoning ReasoningConfig `toml:"reasoning"`
}

// VaultConfig holds the path to the active vault.
type VaultConfig struct {
	Path string `toml:"path"`
}

// ProviderConfig selects the LLM backend.
type ProviderConfig struct {
	Mode string `toml:"mode"` // "cli" | "api"
	CLI  string `toml:"cli"`  // "claude" | "opencode" | "codex"
}

// APIConfig holds credentials for direct API access.
// Key is stored encrypted with the "enc:" prefix (see crypto.go).
type APIConfig struct {
	Provider string `toml:"provider"` // "anthropic" | "openai"
	Key      string `toml:"key"`      // "enc:<base64>" or empty
	Model    string `toml:"model"`    // e.g. "claude-haiku-4-5-20251001"
}

// GitConfig controls automatic git operations.
type GitConfig struct {
	AutoSync bool   `toml:"auto_sync"`
	Remote   string `toml:"remote"`
	Branch   string `toml:"branch"`
}

// ReasoningConfig stores provider-specific reasoning controls.
type ReasoningConfig struct {
	OpenAI    EffortConfig         `toml:"openai"`
	OpenCode  EffortConfig         `toml:"opencode"`
	Codex     EffortConfig         `toml:"codex"`
	Anthropic ThinkingBudgetConfig `toml:"anthropic"`
	Claude    EffortConfig         `toml:"claude"`
}

type EffortConfig struct {
	Effort string `toml:"effort"`
}

type ThinkingBudgetConfig struct {
	BudgetTokens int `toml:"budget_tokens"`
}

// Default returns a Config with safe out-of-the-box values.
func Default() *Config {
	return &Config{
		Vault:    VaultConfig{Path: DefaultVaultPath()},
		Provider: ProviderConfig{Mode: "cli", CLI: "claude"},
		Git:      GitConfig{Remote: "origin", Branch: "main"},
		Reasoning: ReasoningConfig{
			OpenAI:    EffortConfig{Effort: "medium"},
			OpenCode:  EffortConfig{Effort: "medium"},
			Codex:     EffortConfig{Effort: "medium"},
			Anthropic: ThinkingBudgetConfig{BudgetTokens: 2048},
			Claude:    EffortConfig{Effort: "medium"},
		},
	}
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

// Load reads the config file. Returns Default() if the file does not exist.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	cfg := Default()
	if _, err := os.Stat(p); os.IsNotExist(err) {
		return cfg, nil
	}
	if _, err := toml.DecodeFile(p, cfg); err != nil {
		return nil, fmt.Errorf("parsing %s: %w\nRun `kb config` to repair the file", p, err)
	}
	if cfg.Reasoning.Claude.Effort == "" {
		cfg.Reasoning.Claude.Effort = "medium"
	}
	return cfg, nil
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
