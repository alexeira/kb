package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/alexeira/kb/internal/config"
	"github.com/alexeira/kb/internal/llm"
)

// View renders the current screen. It is a pure function of Model state —
// no side effects, no I/O.
func (m Model) View() string {
	var sb strings.Builder

	// Title bar — koala mascot left, title + optional stats right
	var headerExtra string
	if m.Screen == ScreenDashboard {
		headerExtra = m.dashboardStatsBlock()
	}
	sb.WriteString(renderHeader(m.GetScreenTitle(), headerExtra))
	sb.WriteString("\n")

	// Error / info banners — skipped for dashboard (it renders them at the bottom).
	if m.Screen != ScreenDashboard {
		if m.ErrorMsg != "" {
			sb.WriteString(errorStyle.Render("  Error: "+m.ErrorMsg) + "\n\n")
		}
		if m.WarningMsg != "" {
			sb.WriteString(warningStyle.Render("  "+m.WarningMsg) + "\n\n")
		}
		if m.InfoMsg != "" {
			sb.WriteString(infoStyle.Render("  "+m.InfoMsg) + "\n\n")
		}
	}

	switch m.Screen {
	case ScreenDashboard:
		sb.WriteString(m.viewDashboard())
	case ScreenSetupProvider:
		sb.WriteString(m.viewSetupProvider())
	case ScreenSetupModel:
		sb.WriteString(m.viewSetupModel())
	case ScreenReasoningConfig:
		sb.WriteString(m.viewReasoningConfig())
	case ScreenSettings:
		sb.WriteString(m.viewSettings())
	case ScreenSyncSetup:
		sb.WriteString(m.viewSyncSetup())
	case ScreenQuery:
		sb.WriteString(m.viewQuery())
	case ScreenCompiling:
		sb.WriteString(m.viewCompiling())
	case ScreenSyncing:
		sb.WriteString(m.viewSpinner("Syncing with remote..."))
	case ScreenLintReport:
		sb.WriteString(m.viewLintReport())
	}

	return sb.String()
}

// ---- Screen renderers ----

// dashboardStatsBlock returns the Vault/LLM/Wiki/Git stat lines for the header.
func (m Model) dashboardStatsBlock() string {
	vaultPath := m.Config.Vault.Path
	if strings.TrimSpace(vaultPath) == "" {
		vaultPath = "Not configured"
	}

	var sb strings.Builder
	sb.WriteString(statLabelStyle.Render("Vault: ") + statValueStyle.Render(vaultPath) + "\n")
	sb.WriteString(statLabelStyle.Render("LLM:   ") + statValueStyle.Render(m.llmLine()) + "\n")
	if m.Loading {
		sb.WriteString(mutedStyle.Render("Loading stats...") + "\n")
		sb.WriteString("\n")
	} else if !m.vaultConfigured() {
		sb.WriteString(statLabelStyle.Render("Wiki:") + "  " + mutedStyle.Render("—") + "\n")
		sb.WriteString(statLabelStyle.Render("Git: ") + "  " + mutedStyle.Render("—"))
	} else {
		sb.WriteString(fmt.Sprintf("%s  %s  |  %s pending\n",
			statLabelStyle.Render("Wiki:"),
			statValueStyle.Render(fmt.Sprintf("%d notes", m.WikiCount)),
			statValueStyle.Render(fmt.Sprintf("%d", m.RawUnprocessed)),
		))
		sb.WriteString(fmt.Sprintf("%s  %s",
			statLabelStyle.Render("Git:"),
			statValueStyle.Render(fmt.Sprintf("%d uncommitted", m.UncommittedCount)),
		))
	}
	return sb.String()
}

func (m Model) viewDashboard() string {
	var sb strings.Builder

	// Action menu — blocked items are muted, no inline reason text
	sb.WriteString("\n")
	sb.WriteString("  " + subtitleStyle.Render("Actions:") + "\n")
	for i, a := range dashboardActions {
		blocked := m.dashboardActionBlockedReason(i) != ""
		if i == m.Cursor {
			style := selectedItemStyle
			if blocked {
				style = mutedStyle.Copy().Bold(true)
			}
			sb.WriteString("  " + cursorStyle.Render("> ") + style.Render(a.label) + "\n")
		} else {
			style := normalItemStyle
			if blocked {
				style = mutedStyle
			}
			sb.WriteString("    " + style.Render(a.label) + "\n")
		}
	}

	sb.WriteString("\n")
	sb.WriteString(keyHintStyle.Render("  [↑↓/jk] navigate   [enter] select   [q] quit") + "\n")

	// Status/warnings below navigation — never shift the menu above
	if warning := m.dashboardWarning(); warning != "" {
		sb.WriteString("\n  " + warningStyle.Render(warning) + "\n")
	} else if m.WarningMsg != "" {
		sb.WriteString("\n  " + warningStyle.Render(m.WarningMsg) + "\n")
	} else if m.ErrorMsg != "" {
		sb.WriteString("\n  " + errorStyle.Render("Error: "+m.ErrorMsg) + "\n")
	} else if m.InfoMsg != "" {
		sb.WriteString("\n  " + infoStyle.Render(m.InfoMsg) + "\n")
	} else if !m.Loading && m.gitSyncWarningNeeded() {
		sb.WriteString("\n  " + warningStyle.Render("Sync setup incomplete.") + " " +
			mutedStyle.Render("Open Settings to configure remote/upstream.") + "\n")
	}

	return sb.String()
}

func (m Model) viewSetupProvider() string {
	var sb strings.Builder

	sb.WriteString("  " + mutedStyle.Render("No LLM provider configured.") + "\n\n")

	if len(m.DetectedCLIs) > 0 {
		sb.WriteString("  " + subtitleStyle.Render("Detected on your system:") + "\n")
		for _, cli := range m.DetectedCLIs {
			sb.WriteString("    " + detectedCLIStyle.Render(displayCLIName(cli)) + "\n")
		}
		sb.WriteString("\n")
	} else {
		sb.WriteString("  " + warningStyle.Render("No supported CLI tool was detected.") + "\n")
		sb.WriteString("  " + mutedStyle.Render("Install Claude Code, OpenCode, or Codex, then reopen kb.") + "\n\n")
	}

	sb.WriteString("  " + subtitleStyle.Render("How should kb run LLM tasks?") + "\n\n")

	options := displayCLIOptions(m.DetectedCLIs)
	for i, opt := range options {
		if i == m.Cursor {
			sb.WriteString("  " + cursorStyle.Render("> ") + selectedItemStyle.Render(opt) + "\n")
		} else {
			sb.WriteString("    " + normalItemStyle.Render(opt) + "\n")
		}
	}
	if len(options) == 0 {
		sb.WriteString("  " + mutedStyle.Render("No runtime available yet.") + "\n")
	}

	sb.WriteString("\n")
	sb.WriteString(keyHintStyle.Render("  [↑↓/jk] navigate   [enter] select   [q] quit") + "\n")

	return sb.String()
}

func (m Model) viewSetupModel() string {
	provider := m.selectedProviderKey()
	models := m.modelsFor(provider)

	var sb strings.Builder
	sb.WriteString("  " + subtitleStyle.Render("Choose a default model") + "\n\n")
	sb.WriteString("  " + mutedStyle.Render("Provider: "+displayCLIName(m.SelectedProvider)) + "\n\n")

	if m.ModelsLoading {
		sb.WriteString("  " + mutedStyle.Render("Fetching available models...") + "\n\n")
	}

	// Description style: left padding handles indent on ALL wrapped lines
	const descPad = 6
	descWidth := m.Width - descPad
	if descWidth < 20 {
		descWidth = 20
	}
	descStyle := mutedStyle.Copy().PaddingLeft(descPad).Width(m.Width)

	for i, model := range models {
		selected := i == m.ModelIndex
		prefix := "    "
		nameStyle := normalItemStyle
		if selected {
			prefix = "  " + cursorStyle.Render("> ")
			nameStyle = selectedItemStyle
		}

		line := prefix + nameStyle.Render(model.Name)

		// Effort badge for selected model
		if selected && model.SupportsEffort && len(model.EffortOptions) > 0 {
			effort := m.selectedEffort(models)
			if effort != "" {
				line += "  " + effortBadgeStyle.Render("["+effort+"]")
			} else {
				line += "  " + mutedStyle.Render("[tab: set effort]")
			}
		}

		sb.WriteString(line + "\n")

		// Description on its own line — PaddingLeft keeps indent on wrapped lines
		if model.Description != "" {
			sb.WriteString(descStyle.Render(model.Description) + "\n")
		}
	}

	sb.WriteString("\n")
	hint := "  [↑↓/jk] navigate   [enter] save   [esc] back"
	if m.ModelIndex < len(models) && models[m.ModelIndex].SupportsEffort {
		hint += "   [tab] cycle effort"
	}
	sb.WriteString(keyHintStyle.Render(hint) + "\n")

	return sb.String()
}

func (m Model) viewReasoningConfig() string {
	provider := m.selectedProviderKey()
	model := m.Config.Provider.Model
	options := reasoningOptionsFor(provider, model)

	var sb strings.Builder
	sb.WriteString("  " + subtitleStyle.Render(reasoningTitleFor(provider)) + "\n\n")
	sb.WriteString("  " + mutedStyle.Render("Provider: "+displayProviderName(provider)) + "\n\n")
	if provider == "claude" {
		sb.WriteString("  " + mutedStyle.Render("Model: "+currentModelSummary(m.Config)) + "\n\n")
	}
	if len(options) == 0 {
		sb.WriteString("  " + warningStyle.Render(reasoningUnavailableMessage(provider, model)) + "\n\n")
		sb.WriteString(keyHintStyle.Render("  [esc] back") + "\n")
		return sb.String()
	}
	for i, option := range options {
		if i == m.ReasoningIndex {
			sb.WriteString("  " + cursorStyle.Render("> ") + selectedItemStyle.Render(option) + "\n")
		} else {
			sb.WriteString("    " + normalItemStyle.Render(option) + "\n")
		}
	}
	if provider == "claude" && llm.SupportsEffort(provider, model) && !strings.Contains(model, "opus") {
		sb.WriteString("\n  " + mutedStyle.Render("Max effort is only available on Opus 4.6 models in Claude Code.") + "\n")
	}
	sb.WriteString("\n")
	sb.WriteString(keyHintStyle.Render("  [↑↓/jk] navigate   [enter] save   [esc] back") + "\n")
	return sb.String()
}

func (m Model) viewSettings() string {
	var sb strings.Builder

	providerSummary := "Not configured"
	if m.Config.Provider.CLI != "" {
		providerSummary = fmt.Sprintf("CLI (%s)", displayCLIName(m.Config.Provider.CLI))
	}

	gitSummary := "Push target not configured"
	if m.Config.Git.Remote != "" && m.Config.Git.Branch != "" {
		gitSummary = fmt.Sprintf("%s/%s", m.Config.Git.Remote, m.Config.Git.Branch)
	}
	gitStatus := warningStyle.Render("Needs setup")
	if m.gitSyncReady() {
		gitStatus = infoStyle.Render("Ready")
	}

	sb.WriteString("  " + subtitleStyle.Render("Vault") + "\n")
	sb.WriteString("  " + statLabelStyle.Render("Path: ") + statValueStyle.Render(m.Config.Vault.Path) + "\n")
	sb.WriteString("\n")

	sb.WriteString("  " + subtitleStyle.Render("LLM setup") + "\n")
	sb.WriteString("  " + statLabelStyle.Render("Provider: ") + statValueStyle.Render(providerSummary) + "\n")
	sb.WriteString("  " + statLabelStyle.Render("Model: ") + statValueStyle.Render(currentModelSummary(m.Config)) + "\n")
	sb.WriteString("  " + statLabelStyle.Render(currentReasoningLabel(m.Config)+": ") + statValueStyle.Render(currentReasoningSummary(m.Config)) + "\n")
	sb.WriteString("\n")

	sb.WriteString("  " + subtitleStyle.Render("Git sync") + "\n")
	sb.WriteString("  " + statLabelStyle.Render("Target: ") + statValueStyle.Render(gitSummary) + "  " + gitStatus + "\n")
	sb.WriteString("\n")
	sb.WriteString("  " + mutedStyle.Render("Use `kb init [path]` to choose or move the active vault.") + "\n")
	sb.WriteString("  " + mutedStyle.Render("Git push requires a repo remote and upstream branch set once in your vault.") + "\n")
	sb.WriteString("  " + mutedStyle.Render("Open Git sync setup for the exact commands.") + "\n")
	sb.WriteString("\n")
	sb.WriteString("  " + subtitleStyle.Render("Actions") + "\n")

	settingsActions := []string{"Configure provider", "Configure model", "Configure reasoning", "Git sync setup", "Back to dashboard"}
	for i, label := range settingsActions {
		if i == m.Cursor {
			sb.WriteString("  " + cursorStyle.Render("> ") + selectedItemStyle.Render(label) + "\n")
		} else {
			sb.WriteString("    " + normalItemStyle.Render(label) + "\n")
		}
	}

	sb.WriteString("\n")
	sb.WriteString(keyHintStyle.Render("  [↑↓/jk] navigate   [enter] select   [esc/q] back") + "\n")

	return sb.String()
}

func (m Model) viewSyncSetup() string {
	var sb strings.Builder

	vaultPath := m.Config.Vault.Path
	remote := m.Config.Git.Remote
	if remote == "" {
		remote = "origin"
	}
	branch := m.Config.Git.Branch
	if branch == "" {
		branch = "main"
	}

	status := warningStyle.Render("Missing remote or upstream")
	if m.gitSyncReady() {
		status = infoStyle.Render("Ready for sync")
	}

	sb.WriteString("  " + subtitleStyle.Render("Git sync readiness") + "\n")
	sb.WriteString("  " + statLabelStyle.Render("Status: ") + status + "\n")
	if m.GitCurrentBranch != "" {
		sb.WriteString("  " + statLabelStyle.Render("Current branch: ") + statValueStyle.Render(m.GitCurrentBranch) + "\n")
	}
	if m.GitUpstreamRef != "" {
		sb.WriteString("  " + statLabelStyle.Render("Upstream: ") + statValueStyle.Render(m.GitUpstreamRef) + "\n")
	}
	sb.WriteString("\n")
	sb.WriteString("  " + subtitleStyle.Render("Run this once inside your vault repo") + "\n")
	sb.WriteString("  " + normalItemStyle.Render(fmt.Sprintf("git -C %s remote add %s <your-repo-url>", vaultPath, remote)) + "\n")
	sb.WriteString("  " + normalItemStyle.Render(fmt.Sprintf("git -C %s push -u %s %s", vaultPath, remote, branch)) + "\n")
	sb.WriteString("\n")
	sb.WriteString("  " + mutedStyle.Render("If the remote already exists, skip the first command.") + "\n")
	sb.WriteString("  " + mutedStyle.Render("After this, `kb sync` can commit, rebase and push normally.") + "\n")
	sb.WriteString("\n")
	sb.WriteString(keyHintStyle.Render("  [esc/q] back") + "\n")

	return sb.String()
}

func (m Model) viewQuery() string {
	var sb strings.Builder

	sb.WriteString("  " + mutedStyle.Render("Interactive query mode not yet implemented.") + "\n")
	sb.WriteString("  " + mutedStyle.Render("Use: kb query \"<your question>\" from the terminal.") + "\n\n")
	sb.WriteString(keyHintStyle.Render("  [esc/q] back") + "\n")

	return sb.String()
}

func (m Model) viewSpinner(message string) string {
	frame := spinnerFrames[m.SpinnerFrame%len(spinnerFrames)]
	return lipgloss.JoinVertical(lipgloss.Left,
		"",
		"  "+spinnerStyle.Render(frame)+"  "+message,
		"",
		"  "+normalItemStyle.Render("This may take a moment depending on your provider."),
		"",
		"  "+statLabelStyle.Render("[ctrl+c] quit"),
	)
}

func (m Model) gitSyncReady() bool {
	return m.GitRepoDetected && m.GitRemoteReady && m.GitUpstreamReady
}

// gitSyncWarningNeeded returns true only when the vault has a git repo but
// remote/upstream aren't configured yet — i.e. the user started the git path
// but hasn't finished. A vault with no git repo at all is a valid opt-out state,
// not a warning condition.
func (m Model) gitSyncWarningNeeded() bool {
	return m.vaultConfigured() && m.GitRepoDetected && !m.gitSyncReady()
}

func displayCLIName(name string) string {
	switch name {
	case "claude":
		return "Claude Code"
	case "opencode":
		return "OpenCode"
	case "codex":
		return "Codex"
	default:
		return name
	}
}

func displayProviderName(name string) string {
	return displayCLIName(name)
}

func displayCLIOptions(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, displayCLIName(name))
	}
	return out
}

func currentModelSummary(cfg *config.Config) string {
	if currentProviderKeyFromConfig(cfg) == "" {
		return "Not configured"
	}
	if cfg.Provider.Model == "" {
		return "Default"
	}
	if isCustomModel(cfg.Provider.Model, currentProviderKeyFromConfig(cfg)) {
		return cfg.Provider.Model + " (Custom, unverified)"
	}
	return cfg.Provider.Model
}

func currentReasoningSummary(cfg *config.Config) string {
	if currentProviderKeyFromConfig(cfg) == "" {
		return "Not configured"
	}
	switch currentProviderKeyFromConfig(cfg) {
	case "claude":
		if !llm.SupportsEffort("claude", cfg.Provider.Model) {
			return "Not available for current model"
		}
		return cfg.Reasoning.Claude.Effort
	case "codex":
		return cfg.Reasoning.Codex.Effort
	case "opencode":
		return "Managed by OpenCode"
	default:
		return "Default"
	}
}

func currentReasoningLabel(cfg *config.Config) string {
	if currentProviderKeyFromConfig(cfg) == "" {
		return "Reasoning"
	}
	switch currentProviderKeyFromConfig(cfg) {
	case "claude", "codex":
		return "Effort"
	default:
		return "Reasoning"
	}
}

func reasoningTitleFor(provider string) string {
	switch provider {
	case "claude", "codex":
		return "Choose an effort level"
	case "opencode":
		return "Reasoning is managed by OpenCode"
	default:
		return "Choose a reasoning effort"
	}
}

func reasoningUnavailableMessage(provider, model string) string {
	switch provider {
	case "claude":
		return "This Claude Code model does not expose configurable effort. Use Sonnet 4.6 or Opus 4.6."
	case "opencode":
		return "OpenCode maps reasoning internally from its provider/model selection."
	default:
		return "No configurable reasoning controls are available for this provider."
	}
}

// viewCompiling renders the compile progress screen — a growing list of completed
// stages, plus stats and sync result once compile finishes.
func (m Model) viewCompiling() string {
	var sb strings.Builder
	sb.WriteString("\n")

	spinnerFrames := spinnerFrames
	frame := spinnerFrames[m.SpinnerFrame%len(spinnerFrames)]

	done := m.CompileSummary != ""

	for i, step := range m.CompileSteps {
		isLast := i == len(m.CompileSteps)-1
		if done || !isLast {
			sb.WriteString("  " + infoStyle.Render("✓") + "  " + normalItemStyle.Render(step) + "\n")
		} else {
			sb.WriteString("  " + spinnerStyle.Render(frame) + "  " + normalItemStyle.Render(step) + "\n")
		}
	}

	if len(m.CompileSteps) == 0 && !done {
		sb.WriteString("  " + spinnerStyle.Render(frame) + "  " + normalItemStyle.Render("Starting compile...") + "\n")
	}

	if !done {
		sb.WriteString("\n" + keyHintStyle.Render("  [q/esc] back to dashboard") + "\n")
	}

	if done {
		sb.WriteString("\n")
		// Summary line
		sb.WriteString("  " + statLabelStyle.Render("Result:   ") + statValueStyle.Render(m.CompileSummary) + "\n")
		sb.WriteString("  " + statLabelStyle.Render("Duration: ") + statValueStyle.Render(m.CompileDuration) + "\n")
		if m.CompileInputTokens > 0 || m.CompileOutputTokens > 0 {
			tokenStr := fmt.Sprintf("%s in / %s out",
				formatTokens(m.CompileInputTokens), formatTokens(m.CompileOutputTokens))
			if m.CompileCostUSD > 0 {
				tokenStr += fmt.Sprintf("  ·  $%.4f", m.CompileCostUSD)
			}
			sb.WriteString("  " + statLabelStyle.Render("Tokens:   ") +
				statValueStyle.Render(tokenStr) + "\n")
		}
		sb.WriteString("\n")

		if m.Loading {
			// Sync in progress
			sb.WriteString("  " + spinnerStyle.Render(frame) + "  " + mutedStyle.Render("Syncing...") + "\n")
		} else if m.InfoMsg != "" {
			sb.WriteString("  " + infoStyle.Render("✓") + "  " + mutedStyle.Render(m.InfoMsg) + "\n")
			sb.WriteString("\n")
			sb.WriteString(keyHintStyle.Render("  [enter/q] back to dashboard") + "\n")
		} else if m.ErrorMsg != "" {
			sb.WriteString("  " + errorStyle.Render("  "+m.ErrorMsg) + "\n")
			sb.WriteString("\n")
			sb.WriteString(keyHintStyle.Render("  [enter/q] back to dashboard") + "\n")
		}
	}

	return sb.String()
}

// llmLine returns a compact "Provider · Model · Effort" string for the dashboard.
func (m Model) llmLine() string {
	cfg := m.Config
	provider := currentProviderKeyFromConfig(cfg)
	if provider == "" {
		return "Not configured"
	}

	var parts []string

	parts = append(parts, displayProviderName(provider))

	// Model display name
	models := llm.ListAvailableModelsFallback(provider)
	modelID := cfg.Provider.Model
	modelName := modelID
	for _, mi := range models {
		if mi.ID == modelID {
			modelName = mi.Name
			break
		}
	}
	if modelName == "" {
		modelName = "Default"
	}
	parts = append(parts, modelName)

	// Effort (only if set and meaningful)
	effort := ""
	switch provider {
	case "claude":
		effort = cfg.Reasoning.Claude.Effort
	case "codex":
		effort = cfg.Reasoning.Codex.Effort
	case "opencode":
		effort = cfg.Reasoning.OpenCode.Effort
	}
	if effort != "" && llm.SupportsEffort(provider, cfg.Provider.Model) {
		parts = append(parts, strings.Title(effort)+" Effort") //nolint:staticcheck
	}

	return strings.Join(parts, " · ")
}

// formatTokens formats a token count with thousands separator.
func formatTokens(n int) string {
	if n == 0 {
		return "0"
	}
	s := fmt.Sprintf("%d", n)
	// Insert commas
	result := make([]byte, 0, len(s)+len(s)/3)
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, byte(c))
	}
	return string(result)
}

func isCustomModel(model, provider string) bool {
	for _, candidate := range llm.AvailableModels(provider) {
		if candidate == model {
			return false
		}
	}
	return model != ""
}

func (m Model) viewLintReport() string {
	if len(m.LintIssues) == 0 {
		return lipgloss.JoinVertical(lipgloss.Left,
			"",
			"  "+infoStyle.Render("No issues found. Your wiki looks healthy."),
			"",
			keyHintStyle.Render("  [esc/q] back"),
		)
	}

	// Each issue takes 3 lines (header + description + blank).
	visibleItems := (m.Height - 8) / 3
	if visibleItems < 3 {
		visibleItems = 3
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("  %s\n\n",
		subtitleStyle.Render(fmt.Sprintf("%d issue(s) found", len(m.LintIssues))),
	))

	end := m.LintScroll + visibleItems
	if end > len(m.LintIssues) {
		end = len(m.LintIssues)
	}

	descWidth := m.Width - 6
	if descWidth < 40 {
		descWidth = 40
	}
	descStyle := mutedStyle.Width(descWidth)
	for _, issue := range m.LintIssues[m.LintScroll:end] {
		sb.WriteString(fmt.Sprintf("  %s  %s\n  %s\n\n",
			errorStyle.Render("["+issue.Type+"]"),
			statValueStyle.Render(issue.File),
			descStyle.Render(issue.Description),
		))
	}

	if len(m.LintIssues) > visibleItems {
		sb.WriteString("\n  " + mutedStyle.Render(fmt.Sprintf(
			"(%d-%d of %d)  ↑↓ to scroll",
			m.LintScroll+1, end, len(m.LintIssues),
		)) + "\n")
	}

	sb.WriteString("\n" + keyHintStyle.Render("  [↑↓/jk] scroll   [esc/q] back") + "\n")

	return sb.String()
}
