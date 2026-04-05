package tui

import (
	"strings"
	"testing"

	"github.com/alexeira/kb/internal/config"
	"github.com/alexeira/kb/internal/wiki"
)

func newTestModelWithSize() Model {
	cfg := config.Default()
	m := NewModel(cfg)
	m.Width = 80
	m.Height = 24
	m.Loading = false
	return m
}

// TestViewDashboardContainsActions verifies the dashboard renders the action menu.
func TestViewDashboardContainsActions(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenDashboard

	view := m.View()
	for _, label := range []string{"Compile", "Query", "Lint", "Sync", "Obsidian"} {
		if !strings.Contains(view, label) {
			t.Errorf("expected dashboard view to contain %q", label)
		}
	}
}

// TestViewDashboardStatsVisible verifies vault stats appear when not loading.
func TestViewDashboardStatsVisible(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenDashboard
	m.WikiCount = 42
	m.RawUnprocessed = 7

	view := m.View()
	if !strings.Contains(view, "42 notes") {
		t.Error("expected wiki count in dashboard view")
	}
	if !strings.Contains(view, "7 pending") {
		t.Error("expected raw count in dashboard view")
	}
}

// TestViewDashboardLoadingState verifies loading state message shown on startup.
func TestViewDashboardLoadingState(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenDashboard
	m.Loading = true

	view := m.View()
	if !strings.Contains(view, "Loading") {
		t.Error("expected loading message when m.Loading=true")
	}
}

// TestViewEmptyWikiState verifies the dashboard renders even with zero notes.
func TestViewEmptyWikiState(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenDashboard
	m.WikiCount = 0
	m.RawUnprocessed = 0

	view := m.View()
	if !strings.Contains(view, "0 notes") {
		t.Error("empty wiki should show '0 notes'")
	}
}

// TestViewSpinnerRendered verifies the spinner screen shows a spinner frame.
func TestViewSpinnerRendered(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenCompiling
	m.Loading = true
	m.SpinnerFrame = 0

	view := m.View()
	// The spinner frame (⠋ etc.) should be present along with the message.
	if !strings.Contains(view, "Compiling") {
		t.Error("expected 'Compiling' text in spinner view")
	}
}

// TestViewSyncSpinnerHasGuidance verifies sync spinner text stays visible and actionable.
func TestViewSyncSpinnerHasGuidance(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenSyncing
	m.Loading = true

	view := m.View()
	if !strings.Contains(view, "Syncing with remote") {
		t.Error("expected sync spinner message")
	}
	if !strings.Contains(view, "This may take a moment") {
		t.Error("expected supporting sync text")
	}
	if !strings.Contains(view, "[ctrl+c] quit") {
		t.Error("expected quit hint on sync screen")
	}
}

// TestViewLintReportEmpty verifies the empty lint report is actionable.
func TestViewLintReportEmpty(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenLintReport
	m.LintIssues = nil

	view := m.View()
	if !strings.Contains(view, "No issues") {
		t.Error("expected 'No issues' in empty lint report")
	}
}

// TestViewLintReportWithIssues verifies issues are rendered in the lint report.
func TestViewLintReportWithIssues(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenLintReport
	m.LintIssues = []wiki.LintIssue{
		{File: "golang.md", Type: "orphan", Description: "not linked from anywhere"},
		{File: "docker.md", Type: "broken-link", Description: "[[kubernetes]] not found"},
	}

	view := m.View()
	if !strings.Contains(view, "golang.md") {
		t.Error("expected 'golang.md' in lint report view")
	}
	if !strings.Contains(view, "broken-link") {
		t.Error("expected 'broken-link' in lint report view")
	}
}

// TestViewErrorBanner verifies error messages render at the top of the dashboard.
func TestViewErrorBanner(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenDashboard
	m.ErrorMsg = "something went wrong"

	view := m.View()
	if !strings.Contains(view, "something went wrong") {
		t.Error("expected error message in view")
	}
}

func TestViewWarningBanner(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenDashboard
	m.WarningMsg = "No files are ready to compile yet."

	view := m.View()
	if !strings.Contains(view, "No files are ready to compile yet.") {
		t.Error("expected warning message in view")
	}
	if strings.Contains(view, "Error:") {
		t.Error("did not expect warning to render as an error")
	}
}

// TestViewSetupProviderScreen verifies the setup wizard renders provider options.
func TestViewSetupProviderScreen(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenSetupProvider
	m.DetectedCLIs = []string{"claude", "opencode"}
	m.Cursor = 0

	view := m.View()
	if !strings.Contains(view, "Claude Code") {
		t.Error("expected 'Claude Code' in setup provider view")
	}
	if strings.Contains(view, "Direct API") {
		t.Error("did not expect direct API option in setup provider view")
	}
}

func TestViewSetupModelScreen(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenSetupModel
	m.SelectedProvider = "claude"
	m.ModelIndex = 1

	view := m.View()
	for _, want := range []string{"Choose a default model", "Provider: Claude Code", "Haiku", "Opus", "1M context"} {
		if !strings.Contains(view, want) {
			t.Errorf("expected model setup view to contain %q", want)
		}
	}
}

func TestViewSettingsScreen(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenSettings
	m.Config.Vault.Path = "~/kb"
	m.Config.Provider.CLI = "claude"
	m.Config.Git.Remote = "origin"
	m.Config.Git.Branch = "main"
	m.GitRepoDetected = true
	m.GitRemoteReady = true
	m.GitUpstreamReady = true

	view := m.View()
	for _, want := range []string{"Vault", "LLM setup", "Git sync", "~/kb", "CLI (Claude Code)", "origin/main", "Configure provider", "Git sync setup", "Ready", "Effort"} {
		if !strings.Contains(view, want) {
			t.Errorf("expected settings view to contain %q", want)
		}
	}
}

func TestViewSetupProviderEmptyState(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenSetupProvider

	view := m.View()
	if !strings.Contains(view, "No supported CLI tool was detected") {
		t.Error("expected CLI empty state in setup provider view")
	}
}

func TestViewSettingsScreenShowsClaudeEffortUnavailableForHaiku(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenSettings
	m.Config.Provider.CLI = "claude"
	m.Config.Provider.Model = "haiku"

	view := m.View()
	if !strings.Contains(view, "Not available for current model") {
		t.Error("expected claude haiku effort to be unavailable")
	}
}

func TestViewReasoningConfigShowsClaudeCapabilityGuidance(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenReasoningConfig
	m.SelectedProvider = "claude"
	m.Config.Provider.Model = "haiku"

	view := m.View()
	if !strings.Contains(view, "does not expose configurable effort") {
		t.Error("expected claude capability guidance")
	}
}

func TestViewSettingsScreenShowsCustomModelWarning(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenSettings
	m.Config.Provider.CLI = "claude"
	m.Config.Provider.Model = "claude-sonnet-4-6-preview"

	view := m.View()
	if !strings.Contains(view, "Custom, unverified") {
		t.Error("expected custom model warning in settings view")
	}
}

func TestViewDashboardShowsSyncSetupWarning(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenDashboard
	m.WikiCount = 16
	m.RawUnprocessed = 0
	m.UncommittedCount = 0
	m.GitRepoDetected = true

	view := m.View()
	if !strings.Contains(view, "Sync setup incomplete") {
		t.Error("expected sync setup warning on dashboard")
	}
}

func TestViewDashboardShowsSetupWarningAndDisabledActionHints(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenDashboard
	m.Config.Vault.Path = ""
	m.Config.Provider.CLI = ""
	m.Loading = false

	view := m.View()
	for _, want := range []string{
		"No vault or LLM provider configured yet",
		"Compile raw → wiki",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("expected dashboard view to contain %q", want)
		}
	}
	// Blocked reason text must NOT appear inline next to each action —
	// the global warning below the menu is the single source of that info.
	if strings.Contains(view, "Configure a vault first.") {
		t.Error("per-item blocked reason should not appear in dashboard view")
	}
}

func TestViewSyncSetupScreen(t *testing.T) {
	m := newTestModelWithSize()
	m.Screen = ScreenSyncSetup
	m.Config.Vault.Path = "~/kb"
	m.Config.Git.Remote = "origin"
	m.Config.Git.Branch = "main"

	view := m.View()
	for _, want := range []string{"Git sync readiness", "git -C ~/kb remote add origin <your-repo-url>", "git -C ~/kb push -u origin main"} {
		if !strings.Contains(view, want) {
			t.Errorf("expected sync setup view to contain %q", want)
		}
	}
}
