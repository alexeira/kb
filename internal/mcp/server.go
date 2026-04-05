package mcp

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	mcpgo "github.com/mark3labs/mcp-go/server"

	"github.com/alexeira/kb/internal/config"
	"github.com/alexeira/kb/internal/llm"
	"github.com/alexeira/kb/internal/vault"
)

// Serve starts the MCP stdio server and blocks until the process receives SIGINT or SIGTERM.
// It reads configuration from ~/.config/kb/config.toml; if missing, it returns a structured
// error so that the calling LLM agent knows to run `kb config` first.
func Serve() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("cannot load config: %w\nRun `kb config` to create or repair the configuration", err)
	}

	provider, err := buildProvider(cfg)
	if err != nil {
		return fmt.Errorf("cannot initialise LLM provider: %w\nRun `kb config` to configure a provider", err)
	}

	vaultPath := vault.Resolve(cfg.Vault.Path)
	if vaultPath == "" {
		return fmt.Errorf("vault path is not configured\nRun `kb config` to set vault.path")
	}

	s := mcpgo.NewMCPServer("kb", "1.0.0")
	registerTools(s, vaultPath, provider)

	stdio := mcpgo.NewStdioServer(s)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := stdio.Listen(ctx, os.Stdin, os.Stdout); err != nil {
		return fmt.Errorf("MCP server error: %w", err)
	}
	return nil
}

// buildProvider constructs the LLM provider from the current config.
func buildProvider(cfg *config.Config) (llm.Provider, error) {
	switch cfg.Provider.Mode {
	case "cli":
		binary := cfg.Provider.CLI
		if binary == "" {
			binary = "claude"
		}
		opts := llm.RuntimeOptions{}
		switch binary {
		case "claude":
			opts.ReasoningEffort = cfg.Reasoning.Claude.Effort
		case "codex":
			opts.ReasoningEffort = cfg.Reasoning.Codex.Effort
		case "opencode":
			opts.ReasoningEffort = cfg.Reasoning.OpenCode.Effort
		}
		return llm.NewCLIProvider(binary, cfg.API.Model, opts)

	case "api":
		key, err := config.Decrypt(cfg.API.Key)
		if err != nil {
			return nil, err
		}
		opts := llm.RuntimeOptions{}
		switch cfg.API.Provider {
		case "openai":
			opts.ReasoningEffort = cfg.Reasoning.OpenAI.Effort
		case "anthropic":
			opts.ThinkingBudgetTokens = cfg.Reasoning.Anthropic.BudgetTokens
		}
		return llm.NewAPIProvider(cfg.API.Provider, key, cfg.API.Model, opts)

	default:
		return nil, fmt.Errorf("unknown provider mode %q: must be \"cli\" or \"api\"", cfg.Provider.Mode)
	}
}
