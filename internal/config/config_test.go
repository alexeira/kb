package config

import (
	"path/filepath"
	"testing"
)

func TestDefaultUsesKBVaultPath(t *testing.T) {
	cfg := Default()
	if cfg.Vault.Path != DefaultVaultPath() {
		t.Fatalf("expected default vault path %q, got %q", DefaultVaultPath(), cfg.Vault.Path)
	}
}

func TestNormalizeVaultPathEmptyUsesDefault(t *testing.T) {
	if got := NormalizeVaultPath(""); got != DefaultVaultPath() {
		t.Fatalf("expected default vault path for empty input, got %q", got)
	}
}

func TestDefaultClaudeEffortIsMedium(t *testing.T) {
	cfg := Default()
	if cfg.Reasoning.Claude.Effort != "medium" {
		t.Fatalf("expected default Claude effort medium, got %q", cfg.Reasoning.Claude.Effort)
	}
}

func TestLoadWithoutConfigReturnsUnconfiguredValues(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load returned error: %v", err)
	}
	if cfg.Vault.Path != "" {
		t.Fatalf("expected empty vault path without config file, got %q", cfg.Vault.Path)
	}
	if cfg.Provider.CLI != "" {
		t.Fatalf("expected empty provider without config file, got %q", cfg.Provider.CLI)
	}
	if cfg.Provider.Model != "" {
		t.Fatalf("expected empty model without config file, got %q", cfg.Provider.Model)
	}
	if got, err := Path(); err != nil || got != filepath.Join(home, ".config", "kb", "config.toml") {
		t.Fatalf("unexpected config path: %q err=%v", got, err)
	}
}
