package config

import "testing"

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
