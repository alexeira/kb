package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alexeira/kb/internal/config"
	"github.com/alexeira/kb/internal/wiki"
)

func newTestModel() Model {
	cfg := config.Default()
	return NewModel(cfg)
}

// TestDashboardNavigationAndEnter verifies j/k navigation and enter to compile.
func TestDashboardNavigationAndEnter(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenDashboard
	m.Loading = false
	m.Cursor = 0 // "Compile raw → wiki"

	// Enter on first item → ScreenCompiling
	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("enter")})
	// Note: tea.KeyEnter has type KeyEnter, not rune — use that below.
	// Use the actual enter key type:
	result, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := result.(Model)

	if next.Screen != ScreenCompiling {
		t.Errorf("expected ScreenCompiling, got %d", next.Screen)
	}
	if !next.Loading {
		t.Error("expected Loading=true after enter on compile")
	}
}

// TestDashboardCursorNavigation verifies j/k move the cursor.
func TestDashboardCursorNavigation(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenDashboard
	m.Cursor = 0

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	next := result.(Model)
	if next.Cursor != 1 {
		t.Errorf("expected cursor=1 after j, got %d", next.Cursor)
	}

	result, _ = next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	next = result.(Model)
	if next.Cursor != 0 {
		t.Errorf("expected cursor=0 after k, got %d", next.Cursor)
	}
}

// TestDashboardCursorBounds verifies cursor doesn't go out of bounds.
func TestDashboardCursorBounds(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenDashboard
	m.Cursor = 0

	// Can't go above 0
	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	next := result.(Model)
	if next.Cursor != 0 {
		t.Errorf("expected cursor=0 when pressing k at top, got %d", next.Cursor)
	}

	// Navigate to last item
	m.Cursor = len(dashboardActions) - 1
	result, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	next = result.(Model)
	if next.Cursor != len(dashboardActions)-1 {
		t.Errorf("expected cursor to stay at last item, got %d", next.Cursor)
	}
}

// TestDashboardLintNavigation verifies navigating to lint (index 2) and pressing enter.
func TestDashboardLintNavigation(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenDashboard
	m.Loading = false
	m.Cursor = 2 // "Lint wiki"

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := result.(Model)

	if !next.Loading {
		t.Error("expected Loading=true after selecting lint")
	}
}

func TestDashboardBlockedActionWithoutVaultShowsWarning(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenDashboard
	m.Loading = false
	m.Config.Vault.Path = ""
	m.Cursor = 2 // Lint wiki

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := result.(Model)

	if next.Loading {
		t.Error("did not expect loading when action is blocked")
	}
	if next.WarningMsg == "" {
		t.Error("expected warning when selecting blocked action")
	}
	if next.Screen != ScreenDashboard {
		t.Errorf("expected to remain on dashboard, got %d", next.Screen)
	}
}

// TestCompileFinishedMsg verifies that a compileFinishedMsg stores stats and
// stays on ScreenCompiling (user sees results before returning to dashboard),
// and triggers an auto-sync in the background.
func TestCompileFinishedMsg(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenCompiling
	m.Loading = true

	result, cmd := m.Update(compileFinishedMsg{
		summary:  "3 notes created, 1 updated, 2 sources marked processed",
		duration: "42s",
	})
	next := result.(Model)

	// Loading is false — compile is done (sync may still be running in background).
	if next.Loading {
		t.Error("expected Loading=false after compile finished")
	}
	// Stay on ScreenCompiling so user can see the step list + stats.
	if next.Screen != ScreenCompiling {
		t.Errorf("expected ScreenCompiling after compile (results view), got %d", next.Screen)
	}
	if next.CompileSummary == "" {
		t.Error("expected CompileSummary to be set")
	}
	if next.CompileDuration == "" {
		t.Error("expected CompileDuration to be set")
	}
	// Auto-sync command must be returned.
	if cmd == nil {
		t.Error("expected sync command after compile")
	}
}

// TestLintFinishedMsg verifies transition to ScreenLintReport.
func TestLintFinishedMsg(t *testing.T) {
	m := newTestModel()
	m.Loading = true
	issues := []wiki.LintIssue{
		{File: "test.md", Type: "orphan", Description: "not linked"},
	}

	result, _ := m.Update(lintFinishedMsg{issues: issues})
	next := result.(Model)

	if next.Screen != ScreenLintReport {
		t.Errorf("expected ScreenLintReport, got %d", next.Screen)
	}
	if len(next.LintIssues) != 1 {
		t.Errorf("expected 1 lint issue, got %d", len(next.LintIssues))
	}
	if next.Loading {
		t.Error("expected Loading=false after lint finished")
	}
}

// TestSyncFinishedMsgRefreshesStats verifies sync completion returns to the
// dashboard and refreshes stats before rendering stale git counts.
func TestSyncFinishedMsgRefreshesStats(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenSyncing
	m.Loading = true
	m.UncommittedCount = 1

	result, cmd := m.Update(syncFinishedMsg{})
	next := result.(Model)

	if next.Screen != ScreenDashboard {
		t.Errorf("expected ScreenDashboard after sync, got %d", next.Screen)
	}
	if !next.Loading {
		t.Error("expected Loading=true while stats refresh after sync")
	}
	if next.InfoMsg == "" {
		t.Error("expected InfoMsg after sync")
	}
	if cmd == nil {
		t.Error("expected stats refresh command after sync")
	}
}

// TestErrorMsgResetsState verifies that an errMsg returns to dashboard.
func TestErrorMsgResetsState(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenCompiling
	m.Loading = true

	result, _ := m.Update(errMsg{err: errTestError("something broke")})
	next := result.(Model)

	if next.Loading {
		t.Error("expected Loading=false after error")
	}
	if next.Screen != ScreenDashboard {
		t.Errorf("expected ScreenDashboard after error, got %d", next.Screen)
	}
	if next.ErrorMsg == "" {
		t.Error("expected ErrorMsg to be set")
	}
}

func TestEmptyCompileStateShowsWarning(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenCompiling
	m.Loading = true

	result, _ := m.Update(errMsg{err: errTestError("no unprocessed files found\nAdd files to raw/, or save clippings with tags: raw or clippings")})
	next := result.(Model)

	if next.Screen != ScreenDashboard {
		t.Errorf("expected ScreenDashboard after empty compile state, got %d", next.Screen)
	}
	if next.Loading {
		t.Error("expected Loading=false after empty compile state")
	}
	if next.WarningMsg == "" {
		t.Error("expected WarningMsg to be set")
	}
	if next.ErrorMsg != "" {
		t.Error("expected ErrorMsg to stay empty for empty compile state")
	}
}

// TestSetupProviderNavigation verifies cursor movement in the setup wizard.
func TestSetupProviderNavigation(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenSetupProvider
	m.DetectedCLIs = []string{"claude", "opencode"}
	m.Cursor = 0

	// Navigate down
	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	next := result.(Model)
	if next.Cursor != 1 {
		t.Errorf("expected cursor=1 after j, got %d", next.Cursor)
	}

	// Stay at the bottom once the last provider is reached.
	result, _ = next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	next = result.(Model)
	if next.Cursor != 1 {
		t.Errorf("expected cursor=1 after j at bottom, got %d", next.Cursor)
	}

	// Navigate up
	result, _ = next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	next = result.(Model)
	if next.Cursor != 0 {
		t.Errorf("expected cursor=0 after k, got %d", next.Cursor)
	}
}

func TestSetupProviderEnterCLITransitionsToModelSelection(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenSetupProvider
	m.DetectedCLIs = []string{"claude", "opencode"}
	m.Cursor = 0

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := result.(Model)

	if next.Screen != ScreenSetupModel {
		t.Fatalf("expected ScreenSetupModel, got %d", next.Screen)
	}
	if next.SelectedProvider != "claude" {
		t.Fatalf("expected selected provider claude, got %q", next.SelectedProvider)
	}
}

func TestSetupModelNavigation(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenSetupModel
	m.SelectedProvider = "claude"
	m.ModelIndex = modelIndexFor("claude")
	m.Cursor = m.ModelIndex

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	next := result.(Model)
	if next.ModelIndex != modelIndexFor("claude")+1 {
		t.Fatalf("expected model index to move down, got %d", next.ModelIndex)
	}
}

func TestSetupProviderWithoutDetectedCLIShowsWarning(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenSetupProvider

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := result.(Model)

	if next.WarningMsg == "" {
		t.Fatal("expected warning when no CLI runtime is available")
	}
}

func TestDashboardSettingsNavigation(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenDashboard
	m.Cursor = 5

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := result.(Model)

	if next.Screen != ScreenSettings {
		t.Fatalf("expected ScreenSettings, got %d", next.Screen)
	}
	if next.Cursor != 0 {
		t.Fatalf("expected settings cursor reset to 0, got %d", next.Cursor)
	}
}

func TestSettingsBackRestoresDashboardCursor(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenSettings
	m.PrevScreen = ScreenDashboard
	m.PrevCursor = 5
	m.Cursor = 0

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	next := result.(Model)

	if next.Screen != ScreenDashboard {
		t.Fatalf("expected ScreenDashboard, got %d", next.Screen)
	}
	if next.Cursor != 5 {
		t.Fatalf("expected dashboard cursor restored to 5, got %d", next.Cursor)
	}
}

func TestSettingsGitSyncSetupNavigation(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenSettings
	m.Cursor = 3

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next := result.(Model)

	if next.Screen != ScreenSyncSetup {
		t.Fatalf("expected ScreenSyncSetup, got %d", next.Screen)
	}
}

func TestSettingsCursorCanReachLastAction(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenSettings
	m.Cursor = 0

	for i := 0; i < 4; i++ {
		result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
		m = result.(Model)
	}

	if m.Cursor != 4 {
		t.Fatalf("expected settings cursor to reach last action, got %d", m.Cursor)
	}
}

func TestSaveConfigMsgCanReturnToSettings(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenSetupModel
	m.Cursor = 2

	result, _ := m.Update(saveConfigMsg{screen: ScreenSettings, cursor: 1})
	next := result.(Model)

	if next.Screen != ScreenSettings {
		t.Fatalf("expected ScreenSettings, got %d", next.Screen)
	}
	if next.Cursor != 1 {
		t.Fatalf("expected settings cursor 1, got %d", next.Cursor)
	}
	if !next.Loading {
		t.Fatal("expected Loading=true while stats refresh after saving config")
	}
}

// TestLintScrollBounds verifies scroll stays within valid bounds.
func TestLintScrollBounds(t *testing.T) {
	m := newTestModel()
	m.Screen = ScreenLintReport
	m.Height = 20
	m.LintScroll = 0
	for i := 0; i < 5; i++ {
		m.LintIssues = append(m.LintIssues, wiki.LintIssue{File: "a.md", Type: "orphan"})
	}

	// Scroll up at top — should stay at 0.
	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	next := result.(Model)
	if next.LintScroll != 0 {
		t.Errorf("expected LintScroll=0 when scrolling up at top, got %d", next.LintScroll)
	}
}

// errTestError is a minimal error type for tests.
type errTestError string

func (e errTestError) Error() string { return string(e) }
