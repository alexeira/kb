package tui

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alexeira/kb/internal/config"
	"github.com/alexeira/kb/internal/llm"
	"github.com/alexeira/kb/internal/obsidian"
	"github.com/alexeira/kb/internal/vault"
	"github.com/alexeira/kb/internal/wiki"
)

const dashboardRefreshInterval = 30 * time.Second

// ---- Custom message types ----
// All async operations return one of these via a tea.Cmd.

type vaultStatsMsg struct {
	wikiCount        int
	rawUnprocessed   int
	uncommittedCount int
	gitRepoDetected  bool
	gitRemoteReady   bool
	gitUpstreamReady bool
	gitCurrentBranch string
	gitUpstreamRef   string
}

type compileProgressMsg struct{ stage string }
type compileFinishedMsg struct {
	summary      string
	duration     string
	inputTokens  int
	outputTokens int
	costUSD      float64
}
type lintFinishedMsg struct{ issues []wiki.LintIssue }
type syncFinishedMsg struct{ result vault.SyncResult }
type saveConfigMsg struct {
	screen Screen
	cursor int
}
type spinnerTickMsg struct{}
type errMsg struct{ err error }
type dashboardRefreshMsg struct{}
type modelsLoadedMsg struct {
	provider string
	models   []llm.ModelInfo
}

// ---- Command constructors ----

// vaultStatsCmd loads vault statistics asynchronously at startup.
func vaultStatsCmd(cfg *config.Config) tea.Cmd {
	return func() tea.Msg {
		vaultPath := vault.Resolve(cfg.Vault.Path)
		stats := vault.Gather(vaultPath, cfg.Git.Remote, cfg.Git.Branch)
		return vaultStatsMsg{
			wikiCount:        stats.WikiCount,
			rawUnprocessed:   stats.RawUnprocessed,
			uncommittedCount: stats.UncommittedCount,
			gitRepoDetected:  stats.SyncSetup.RepoDetected,
			gitRemoteReady:   stats.SyncSetup.RemoteConfigured,
			gitUpstreamReady: stats.SyncSetup.UpstreamConfigured,
			gitCurrentBranch: stats.SyncSetup.CurrentBranch,
			gitUpstreamRef:   stats.SyncSetup.UpstreamBranch,
		}
	}
}

// compileCmd runs wiki.Compile in the background, streaming stage updates via
// progressCh. The channel is closed when compile finishes (success or error).
func compileCmd(cfg *config.Config, progressCh chan<- string) tea.Cmd {
	return func() tea.Msg {
		defer close(progressCh)
		provider, err := buildProvider(cfg)
		if err != nil {
			return errMsg{err}
		}
		vaultPath := vault.Resolve(cfg.Vault.Path)
		result, err := wiki.Compile(vaultPath, provider, cfg.API.Model, func(s string) {
			progressCh <- s
		})
		if err != nil {
			return errMsg{err}
		}
		dur := formatDuration(result.Duration)
		return compileFinishedMsg{
			summary:      result.Summary(),
			duration:     dur,
			inputTokens:  result.InputTokens,
			outputTokens: result.OutputTokens,
			costUSD:      result.CostUSD,
		}
	}
}

// listenCompileProgressCmd waits for the next stage message from progressCh.
// Returns nil (no message) when the channel is closed (compile done).
func listenCompileProgressCmd(ch <-chan string) tea.Cmd {
	return func() tea.Msg {
		stage, ok := <-ch
		if !ok {
			return nil
		}
		return compileProgressMsg{stage: stage}
	}
}

// lintCmd runs kb lint in the background and returns a lintFinishedMsg.
func lintCmd(cfg *config.Config) tea.Cmd {
	return func() tea.Msg {
		vaultPath := vault.Resolve(cfg.Vault.Path)
		result, err := wiki.Lint(vaultPath)
		if err != nil {
			return errMsg{err}
		}
		return lintFinishedMsg{issues: result.Issues}
	}
}

// syncCmd runs kb sync in the background.
func syncCmd(cfg *config.Config) tea.Cmd {
	return func() tea.Msg {
		vaultPath := vault.Resolve(cfg.Vault.Path)
		result, err := vault.Sync(vaultPath, "")
		if err != nil {
			return errMsg{err}
		}
		return syncFinishedMsg{result: result}
	}
}

// openObsidianCmd opens the vault in Obsidian (fire-and-forget, errors surfaced).
func openObsidianCmd(cfg *config.Config) tea.Cmd {
	return func() tea.Msg {
		vaultPath := vault.Resolve(cfg.Vault.Path)
		if err := obsidian.Open(vaultPath, ""); err != nil {
			return errMsg{err}
		}
		return nil
	}
}

// saveProviderCmd persists the selected CLI provider, model, and effort to config.
func saveProviderCmd(cfg *config.Config, providerName, model, effort string, screen Screen, cursor int) tea.Cmd {
	return func() tea.Msg {
		cfg.Provider.Mode = "cli"
		cfg.Provider.CLI = providerName
		cfg.API.Model = model
		if effort != "" {
			switch providerName {
			case "claude":
				cfg.Reasoning.Claude.Effort = effort
			case "opencode":
				cfg.Reasoning.OpenCode.Effort = effort
			case "codex":
				cfg.Reasoning.Codex.Effort = effort
			}
		}
		if err := cfg.Save(); err != nil {
			return errMsg{err}
		}
		return saveConfigMsg{screen: screen, cursor: cursor}
	}
}

func saveModelCmd(cfg *config.Config, model, effort, provider string, screen Screen, cursor int) tea.Cmd {
	return func() tea.Msg {
		cfg.API.Model = model
		if effort != "" {
			switch provider {
			case "claude":
				cfg.Reasoning.Claude.Effort = effort
			case "opencode":
				cfg.Reasoning.OpenCode.Effort = effort
			case "codex":
				cfg.Reasoning.Codex.Effort = effort
			}
		}
		if err := cfg.Save(); err != nil {
			return errMsg{err}
		}
		return saveConfigMsg{screen: screen, cursor: cursor}
	}
}

func saveReasoningCmd(cfg *config.Config, provider, value string, screen Screen, cursor int) tea.Cmd {
	return func() tea.Msg {
		switch provider {
		case "openai":
			cfg.Reasoning.OpenAI.Effort = value
		case "codex":
			cfg.Reasoning.Codex.Effort = value
		case "opencode":
			cfg.Reasoning.OpenCode.Effort = value
		case "anthropic":
			cfg.Reasoning.Anthropic.BudgetTokens = parseThinkingBudget(value)
		case "claude":
			cfg.Reasoning.Claude.Effort = value
		}
		if err := cfg.Save(); err != nil {
			return errMsg{err}
		}
		return saveConfigMsg{screen: screen, cursor: cursor}
	}
}

// loadModelsCmd fetches models for a provider in a goroutine (never blocks TUI).
func loadModelsCmd(provider string) tea.Cmd {
	return func() tea.Msg {
		models := llm.ListAvailableModels(provider)
		return modelsLoadedMsg{provider: provider, models: models}
	}
}

// dashboardRefreshCmd schedules the next periodic stats refresh.
func dashboardRefreshCmd() tea.Cmd {
	return tea.Tick(dashboardRefreshInterval, func(_ time.Time) tea.Msg {
		return dashboardRefreshMsg{}
	})
}

// spinnerTickCmd fires at ~100ms intervals to advance the loading spinner.
func spinnerTickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(_ time.Time) tea.Msg {
		return spinnerTickMsg{}
	})
}

// buildProvider constructs the LLM provider from config (shared between commands).
func buildProvider(cfg *config.Config) (llm.Provider, error) {
	switch cfg.Provider.Mode {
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
	}
}

// formatDuration formats a time.Duration as a short human string (e.g. "1m23s", "42s").
func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	if m > 0 {
		return fmt.Sprintf("%dm%ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func parseThinkingBudget(value string) int {
	switch value {
	case "off":
		return 0
	case "low":
		return 1024
	case "medium":
		return 4096
	case "high":
		return 8192
	default:
		return 2048
	}
}
