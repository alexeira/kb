package tui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alexeira/kb/internal/config"
	"github.com/alexeira/kb/internal/llm"
	"github.com/alexeira/kb/internal/vault"
)

// Update is the central Bubbletea update function. It dispatches on message
// type and delegates keyboard input to per-screen handlers.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m.handleKeyPress(msg)

	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		return m, nil

	case vaultStatsMsg:
		m.WikiCount = msg.wikiCount
		m.RawUnprocessed = msg.rawUnprocessed
		m.UncommittedCount = msg.uncommittedCount
		m.GitRepoDetected = msg.gitRepoDetected
		m.GitRemoteReady = msg.gitRemoteReady
		m.GitUpstreamReady = msg.gitUpstreamReady
		m.GitCurrentBranch = msg.gitCurrentBranch
		m.GitUpstreamRef = msg.gitUpstreamRef
		m.Loading = false
		return m, dashboardRefreshCmd()

	case dashboardRefreshMsg:
		// Only refresh stats when on dashboard and not in the middle of an operation.
		if m.Screen == ScreenDashboard && !m.Loading {
			return m, vaultStatsCmd(m.Config)
		}
		return m, dashboardRefreshCmd()

	case compileProgressMsg:
		m.CompileSteps = append(m.CompileSteps, msg.stage)
		return m, listenCompileProgressCmd(m.ProgressCh)

	case compileFinishedMsg:
		m.ProgressCh = nil
		m.CompileSummary = msg.summary
		m.CompileDuration = msg.duration
		m.CompileInputTokens = msg.inputTokens
		m.CompileOutputTokens = msg.outputTokens
		m.CompileCostUSD = msg.costUSD
		m.Loading = false
		// If user navigated away while compiling, refresh dashboard stats silently.
		if m.Screen != ScreenCompiling {
			return m, vaultStatsCmd(m.Config)
		}
		// Stay on ScreenCompiling so user can see completed steps + stats.
		// Auto-sync in background — result will arrive as syncFinishedMsg.
		return m, syncCmd(m.Config)

	case lintFinishedMsg:
		m.Loading = false
		m.LintIssues = msg.issues
		m.LintScroll = 0
		m.Screen = ScreenLintReport
		return m, nil

	case syncFinishedMsg:
		switch {
		case msg.result.Conflicts:
			m.ErrorMsg = "sync: conflicts detected — resolve them then run kb sync again"
		case msg.result.Pushed:
			m.InfoMsg = "sync: pushed"
		case msg.result.Committed:
			m.InfoMsg = "sync: committed"
		default:
			m.InfoMsg = "sync: nothing to commit"
		}
		// If we came from compile, stay on compile screen so user sees the full result.
		// Otherwise go to dashboard.
		if m.Screen == ScreenCompiling {
			m.Loading = false
			return m, nil
		}
		m.Loading = true
		m.Screen = ScreenDashboard
		return m, vaultStatsCmd(m.Config)

	case modelsLoadedMsg:
		m.ModelsCache[msg.provider] = msg.models
		m.ModelsLoading = false
		return m, nil

	case saveConfigMsg:
		m.Screen = msg.screen
		m.Cursor = msg.cursor
		m.Loading = true
		return m, vaultStatsCmd(m.Config)

	case spinnerTickMsg:
		if m.Loading {
			m.SpinnerFrame++
			return m, spinnerTickCmd()
		}
		return m, nil

	case errMsg:
		m.Loading = false
		if isEmptyCompileState(msg.err) {
			m.WarningMsg = "No files are ready to compile yet. Add files to raw/ or Clippings/."
			m.ErrorMsg = ""
		} else {
			m.ErrorMsg = msg.err.Error()
		}
		m.Screen = ScreenDashboard
		return m, nil
	}

	return m, nil
}

// handleKeyPress routes keyboard events to the appropriate screen handler.
func (m Model) handleKeyPress(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.Screen {
	case ScreenDashboard:
		return m.handleDashboardKeys(key.String())
	case ScreenSetupProvider:
		return m.handleSetupProviderKeys(key.String())
	case ScreenSetupModel:
		return m.handleSetupModelKeys(key.String())
	case ScreenReasoningConfig:
		return m.handleReasoningConfigKeys(key.String())
	case ScreenSettings:
		return m.handleSettingsKeys(key.String())
	case ScreenSyncSetup:
		return m.handleSyncSetupKeys(key.String())
	case ScreenQuery:
		return m.handleQueryKeys(key.String())
	case ScreenLintReport:
		return m.handleLintReportKeys(key.String())
	case ScreenSyncing:
		if key.String() == "ctrl+c" {
			return m, tea.Quit
		}
		return m, nil
	case ScreenCompiling:
		switch key.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "esc", "q":
			// Allow navigating back at any time — compile keeps running in background.
			m.Screen = ScreenDashboard
			m.CompileSteps = nil
			if !m.Loading {
				m.Loading = true
				return m, vaultStatsCmd(m.Config)
			}
			return m, nil
		case "enter":
			// Enter only navigates away once compile (and auto-sync) are done.
			if !m.Loading && m.CompileSummary != "" {
				m.Screen = ScreenDashboard
				m.Loading = true
				m.CompileSteps = nil
				return m, vaultStatsCmd(m.Config)
			}
		}
	}
	return m, nil
}

// ---- Per-screen key handlers ----

// dashboardActions is the ordered list of actions in the dashboard menu.
// Index must stay in sync with the switch in executeDashboardAction.
var dashboardActions = []struct{ label string }{
	{"Compile raw → wiki"},
	{"Query wiki"},
	{"Lint wiki"},
	{"Sync (git push)"},
	{"Open in Obsidian"},
	{"Settings"},
}

func (m Model) handleDashboardKeys(key string) (tea.Model, tea.Cmd) {
	// Clear old messages on navigation.
	switch key {
	case "up", "k":
		if m.Cursor > 0 {
			m.Cursor--
		}
	case "down", "j":
		if m.Cursor < len(dashboardActions)-1 {
			m.Cursor++
		}
	case "enter":
		m.ErrorMsg = ""
		m.WarningMsg = ""
		m.InfoMsg = ""
		return m.executeDashboardAction(m.Cursor)
	case "q", "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func isEmptyCompileState(err error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), "no unprocessed files found")
}

func (m Model) executeDashboardAction(idx int) (tea.Model, tea.Cmd) {
	if blockedReason := m.dashboardActionBlockedReason(idx); blockedReason != "" {
		m.WarningMsg = blockedReason
		return m, nil
	}

	switch idx {
	case 0: // Compile
		m.Screen = ScreenCompiling
		m.Loading = true
		m.CompileSteps = nil
		m.CompileSummary = ""
		m.CompileDuration = ""
		m.CompileInputTokens = 0
		m.CompileOutputTokens = 0
		m.CompileCostUSD = 0
		progressCh := make(chan string, 8)
		m.ProgressCh = progressCh
		return m, tea.Batch(compileCmd(m.Config, progressCh), listenCompileProgressCmd(progressCh), spinnerTickCmd())
	case 1: // Query
		m.Screen = ScreenQuery
		return m, nil
	case 2: // Lint
		m.Loading = true
		return m, tea.Batch(lintCmd(m.Config), spinnerTickCmd())
	case 3: // Sync
		m.Screen = ScreenSyncing
		m.Loading = true
		return m, tea.Batch(syncCmd(m.Config), spinnerTickCmd())
	case 4: // Open in Obsidian
		return m, openObsidianCmd(m.Config)
	case 5: // Settings
		m.PrevScreen = ScreenDashboard
		m.PrevCursor = m.Cursor
		m.Screen = ScreenSettings
		m.Cursor = 0
		return m, nil
	}
	return m, nil
}

func (m Model) handleSetupProviderKeys(key string) (tea.Model, tea.Cmd) {
	options := m.DetectedCLIs

	switch key {
	case "up", "k":
		if m.Cursor > 0 {
			m.Cursor--
		}
	case "down", "j":
		if m.Cursor < len(options)-1 {
			m.Cursor++
		}
	case "enter":
		if len(options) == 0 {
			m.WarningMsg = "Install Claude Code, OpenCode, or Codex first, then reopen setup."
			return m, nil
		}
		m.SelectedProvider = llm.NormalizeCLIName(options[m.Cursor])
		m.PrevScreen = ScreenSetupProvider
		m.Screen = ScreenSetupModel
		m.ModelIndex = modelIndexFor(m.SelectedProvider)
		m.Cursor = m.ModelIndex
		m.EffortIndex = -1
		// Start async model fetch if not cached yet
		if _, cached := m.ModelsCache[m.SelectedProvider]; !cached {
			m.ModelsLoading = true
			return m, loadModelsCmd(m.SelectedProvider)
		}
		return m, nil
	case "esc", "q":
		if m.PrevScreen == ScreenSettings {
			m.Screen = ScreenSettings
			m.Cursor = 0
			return m, nil
		}
		return m, tea.Quit
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) handleSetupModelKeys(key string) (tea.Model, tea.Cmd) {
	provider := m.selectedProviderKey()
	models := m.modelsFor(provider)
	numModels := len(models)

	switch key {
	case "up", "k":
		if m.ModelIndex > 0 {
			m.ModelIndex--
			m.Cursor = m.ModelIndex
			m.EffortIndex = -1 // reset effort when model changes
		}
	case "down", "j":
		if m.ModelIndex < numModels-1 {
			m.ModelIndex++
			m.Cursor = m.ModelIndex
			m.EffortIndex = -1 // reset effort when model changes
		}
	case "tab":
		// Cycle effort options for the current model
		if m.ModelIndex < len(models) {
			current := models[m.ModelIndex]
			if current.SupportsEffort && len(current.EffortOptions) > 0 {
				m.EffortIndex = (m.EffortIndex + 1) % len(current.EffortOptions)
			}
		}
	case "enter":
		selectedModel := models[m.ModelIndex].ID
		effort := m.selectedEffort(models)
		if m.PrevScreen == ScreenSetupProvider {
			return m, saveProviderCmd(m.Config, m.SelectedProvider, selectedModel, effort, m.ReturnScreen, m.ReturnCursor)
		}
		return m, saveModelCmd(m.Config, selectedModel, effort, provider, m.ReturnScreen, m.ReturnCursor)
	case "esc", "q":
		m.Screen = m.PrevScreen
		m.Cursor = 0
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) handleQueryKeys(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "q":
		m.Screen = ScreenDashboard
		m.Cursor = 0
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) handleSettingsKeys(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		if m.Cursor > 0 {
			m.Cursor--
		}
	case "down", "j":
		if m.Cursor < 4 {
			m.Cursor++
		}
	case "enter":
		switch m.Cursor {
		case 0:
			m.PrevScreen = ScreenSettings
			m.ReturnScreen = ScreenSettings
			m.ReturnCursor = 0
			m.Cursor = 0
			m.Screen = ScreenSetupProvider
			m.DetectedCLIs = llm.DetectCLIs()
			return m, nil
		case 1:
			m.PrevScreen = ScreenSettings
			m.ReturnScreen = ScreenSettings
			m.ReturnCursor = 1
			m.SelectedProvider = m.selectedProviderKey()
			m.Screen = ScreenSetupModel
			m.ModelIndex = currentModelIndex(m.Config.Provider.Model, m.SelectedProvider)
			m.Cursor = m.ModelIndex
			return m, nil
		case 2:
			m.PrevScreen = ScreenSettings
			m.ReturnScreen = ScreenSettings
			m.ReturnCursor = 2
			m.SelectedProvider = m.selectedProviderKey()
			m.Screen = ScreenReasoningConfig
			m.ReasoningIndex = currentReasoningIndex(m.Config, m.SelectedProvider)
			m.Cursor = m.ReasoningIndex
			return m, nil
		case 3:
			m.PrevScreen = ScreenSettings
			m.Screen = ScreenSyncSetup
			m.Cursor = 0
			return m, nil
		case 4:
			m.Screen = ScreenDashboard
			m.Cursor = m.PrevCursor
			return m, nil
		}
	case "esc", "q":
		m.Screen = ScreenDashboard
		m.Cursor = m.PrevCursor
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) handleReasoningConfigKeys(key string) (tea.Model, tea.Cmd) {
	options := reasoningOptionsFor(m.selectedProviderKey(), m.Config.Provider.Model)

	switch key {
	case "up", "k":
		if m.ReasoningIndex > 0 {
			m.ReasoningIndex--
			m.Cursor = m.ReasoningIndex
		}
	case "down", "j":
		if m.ReasoningIndex < len(options)-1 {
			m.ReasoningIndex++
			m.Cursor = m.ReasoningIndex
		}
	case "enter":
		if len(options) == 0 {
			return m, nil
		}
		return m, saveReasoningCmd(m.Config, m.selectedProviderKey(), options[m.ReasoningIndex], m.ReturnScreen, m.ReturnCursor)
	case "esc", "q":
		m.Screen = ScreenSettings
		m.Cursor = 2
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) handleSyncSetupKeys(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc", "q":
		m.Screen = ScreenSettings
		m.Cursor = 1
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) handleLintReportKeys(key string) (tea.Model, tea.Cmd) {
	visibleItems := m.Height - 8
	if visibleItems < 5 {
		visibleItems = 5
	}

	maxScroll := len(m.LintIssues) - visibleItems
	if maxScroll < 0 {
		maxScroll = 0
	}

	switch key {
	case "up", "k":
		if m.LintScroll > 0 {
			m.LintScroll--
		}
	case "down", "j":
		if m.LintScroll < maxScroll {
			m.LintScroll++
		}
	case "esc", "q":
		m.Screen = ScreenDashboard
		m.LintScroll = 0
	case "ctrl+c":
		return m, tea.Quit
	}
	return m, nil
}

// ---- Init ----

// Init fires the initial commands when the TUI starts.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		vaultStatsCmd(m.Config),
		spinnerTickCmd(),
	)
}

// ---- Provider detection helper used by setup wizard ----

// DetectProviders returns a human-readable list of available CLI providers
// for display in the setup wizard.
func DetectProviders() []string {
	clis := llm.DetectCLIs()
	var labels []string
	for _, cli := range clis {
		switch cli {
		case "claude":
			labels = append(labels, "Use Claude Code CLI   (recommended)")
		case "opencode":
			labels = append(labels, "Use OpenCode CLI")
		case "codex":
			labels = append(labels, "Use Codex CLI")
		}
	}
	return labels
}

func modelIndexFor(provider string) int {
	models := llm.AvailableModels(provider)
	defaultModel := llm.DefaultModel(provider)
	for i, model := range models {
		if model == defaultModel {
			return i
		}
	}
	return 0
}

func currentModelIndex(current, provider string) int {
	models := append(llm.AvailableModels(provider), "Custom model...")
	for i, model := range models {
		if model == current {
			return i
		}
	}
	if current != "" {
		return len(models) - 1
	}
	return modelIndexFor(provider)
}

func reasoningOptionsFor(provider, model string) []string {
	switch provider {
	case "codex":
		return []string{"low", "medium", "high"}
	case "claude":
		return llm.EffortOptions("claude", model)
	default:
		return nil
	}
}

func currentReasoningIndex(cfg *config.Config, provider string) int {
	current := "medium"
	switch provider {
	case "codex":
		current = cfg.Reasoning.Codex.Effort
	case "opencode":
		current = cfg.Reasoning.OpenCode.Effort
	case "claude":
		current = cfg.Reasoning.Claude.Effort
	}
	options := reasoningOptionsFor(provider, cfg.Provider.Model)
	if len(options) == 0 {
		return 0
	}
	for i, option := range options {
		if option == current {
			return i
		}
	}
	return 0
}

func (m Model) selectedProviderKey() string {
	if m.SelectedProvider != "" {
		return m.SelectedProvider
	}
	return currentProviderKeyFromConfig(m.Config)
}

func currentProviderKeyFromConfig(cfg *config.Config) string {
	return cfg.Provider.CLI
}

// Ensure vault import is used (SyncResult is referenced in syncFinishedMsg handler).
var _ vault.SyncResult
