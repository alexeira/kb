package tui

import (
	"github.com/alexeira/kb/internal/config"
	"github.com/alexeira/kb/internal/llm"
	"github.com/alexeira/kb/internal/wiki"
)

// Screen identifies the currently visible TUI screen.
// All screens MUST be defined here as constants — never as ad-hoc strings.
type Screen int

const (
	ScreenDashboard       Screen = iota // Main kb dashboard (no-args entry point)
	ScreenSetupProvider                 // First-run: choose CLI provider
	ScreenSetupModel                    // Model selection for configured provider
	ScreenReasoningConfig               // Provider-specific reasoning config
	ScreenSettings                      // Settings and setup entry points
	ScreenSyncSetup                     // Help screen for first git push setup
	ScreenQuery                         // Interactive query input
	ScreenCompiling                     // Spinner shown during kb compile
	ScreenLintReport                    // Results of kb lint
	ScreenSyncing                       // Spinner shown during kb sync
)

// Model holds all TUI application state.
// There is exactly one Model instance; all mutations happen via Update().
type Model struct {
	// Navigation
	Screen       Screen
	PrevScreen   Screen
	PrevCursor   int
	ReturnScreen Screen
	ReturnCursor int
	Width        int
	Height       int
	Cursor       int

	// Configuration
	Config *config.Config

	// Dashboard stats
	WikiCount        int
	RawUnprocessed   int
	UncommittedCount int
	GitRepoDetected  bool
	GitRemoteReady   bool
	GitUpstreamReady bool
	GitCurrentBranch string
	GitUpstreamRef   string

	// First-run setup wizard
	DetectedCLIs     []string
	SelectedProvider string
	ModelIndex       int // index within provider's model list
	ReasoningIndex   int
	EffortIndex      int // index within selected model's EffortOptions (-1 = not set)

	// Model list cache (loaded async to avoid blocking TUI)
	ModelsCache   map[string][]llm.ModelInfo
	ModelsLoading bool

	// Lint results
	LintIssues []wiki.LintIssue
	LintScroll int

	// Compile progress (channel-based streaming from wiki.Compile stages)
	CompileSteps []string    // growing list of completed + current stage labels
	ProgressCh   chan string // nil when not compiling

	// Compile result stats (populated when compile finishes)
	CompileSummary      string
	CompileDuration     string // e.g. "42s"
	CompileInputTokens  int
	CompileOutputTokens int
	CompileCostUSD      float64

	// Async state
	Loading      bool
	SpinnerFrame int
	ErrorMsg     string
	WarningMsg   string
	InfoMsg      string
}

// NewModel constructs the initial Model for the TUI.
// Stats are loaded asynchronously via vaultStatsCmd after the program starts.
func NewModel(cfg *config.Config) Model {
	return Model{
		Screen:      ScreenDashboard,
		Config:      cfg,
		Loading:     true, // stats load on startup
		ModelsCache: make(map[string][]llm.ModelInfo),
		EffortIndex: -1,
	}
}

// modelsFor returns the model list for a provider, using cache when available.
// If cache is empty (still loading), returns the static fallback immediately.
func (m Model) modelsFor(provider string) []llm.ModelInfo {
	if models, ok := m.ModelsCache[provider]; ok && len(models) > 0 {
		return models
	}
	return llm.ListAvailableModelsFallback(provider)
}

// selectedEffort returns the effort string for the current model selection,
// or empty string if the model doesn't support effort or none is selected.
func (m Model) selectedEffort(models []llm.ModelInfo) string {
	if m.ModelIndex >= len(models) {
		return ""
	}
	model := models[m.ModelIndex]
	if !model.SupportsEffort || len(model.EffortOptions) == 0 {
		return ""
	}
	if m.EffortIndex < 0 || m.EffortIndex >= len(model.EffortOptions) {
		return ""
	}
	return model.EffortOptions[m.EffortIndex]
}

func (m Model) vaultConfigured() bool {
	return m.Config != nil && m.Config.Vault.Path != ""
}

func (m Model) providerConfigured() bool {
	return m.Config != nil && m.Config.Provider.CLI != ""
}

func (m Model) dashboardWarning() string {
	switch {
	case !m.vaultConfigured() && !m.providerConfigured():
		return "No vault or LLM provider configured yet. Open Settings to finish setup."
	case !m.vaultConfigured():
		return "No vault configured yet. Open Settings or run `kb init <path>`."
	case !m.providerConfigured():
		return "No LLM provider configured yet. Open Settings to choose a CLI."
	default:
		return ""
	}
}

func (m Model) dashboardActionBlockedReason(idx int) string {
	switch idx {
	case 0: // Compile
		if !m.vaultConfigured() {
			return "Configure a vault first."
		}
		if !m.providerConfigured() {
			return "Configure an LLM provider first."
		}
	case 1: // Sync (git push)
		if !m.vaultConfigured() {
			return "Configure a vault first."
		}
		if !m.gitSyncReady() {
			return "Set up git remote first."
		}
	case 2: // Open in Obsidian
		if !m.vaultConfigured() {
			return "Configure a vault first."
		}
	}
	return ""
}

// GetScreenTitle returns the title bar text for a given screen.
func (m Model) GetScreenTitle() string {
	switch m.Screen {
	case ScreenDashboard:
		return "kb — Personal Knowledge Base"
	case ScreenSetupProvider:
		return "kb — first time setup"
	case ScreenSetupModel:
		return "kb — Model Setup"
	case ScreenReasoningConfig:
		return "kb — Reasoning Setup"
	case ScreenSettings:
		return "kb — Settings"
	case ScreenSyncSetup:
		return "kb — Git Sync Setup"
	case ScreenQuery:
		return "kb — Query"
	case ScreenCompiling:
		return "kb — Compiling"
	case ScreenLintReport:
		return "kb — Lint Report"
	case ScreenSyncing:
		return "kb — Syncing"
	default:
		return "kb"
	}
}
