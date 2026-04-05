package vault

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUncommittedCountIgnoresUnmanagedFiles(t *testing.T) {
	repoRoot := initGitRepo(t)
	vaultPath := filepath.Join(repoRoot, "kb")

	writeFile(t, filepath.Join(repoRoot, "notes", "Welcome.md"), "personal updated\n")
	writeFile(t, filepath.Join(vaultPath, "wiki", "_index.md"), "# Index updated\n")

	if got := uncommittedCount(vaultPath, repoRoot); got != 1 {
		t.Fatalf("expected 1 managed uncommitted change, got %d", got)
	}
}

func TestSyncStagesOnlyManagedPaths(t *testing.T) {
	repoRoot := initGitRepo(t)
	vaultPath := filepath.Join(repoRoot, "kb")

	writeFile(t, filepath.Join(repoRoot, "notes", "Welcome.md"), "personal updated\n")
	writeFile(t, filepath.Join(vaultPath, "wiki", "_index.md"), "# Index updated\n")

	result, err := Sync(vaultPath, "kb managed sync")
	if err != nil {
		t.Fatalf("sync returned error: %v", err)
	}
	if !result.Committed {
		t.Fatal("expected sync to commit managed changes")
	}

	status := gitOutput(t, repoRoot, "status", "--porcelain")
	if !strings.Contains(status, " notes/Welcome.md") {
		t.Fatalf("expected unmanaged note to remain uncommitted, got %q", status)
	}
	if strings.Contains(status, " kb/wiki/_index.md") || strings.Contains(status, " wiki/_index.md") {
		t.Fatalf("expected managed wiki file to be committed, got %q", status)
	}
}

func TestSyncWithNoManagedChangesDoesNothing(t *testing.T) {
	repoRoot := initGitRepo(t)
	vaultPath := filepath.Join(repoRoot, "kb")

	writeFile(t, filepath.Join(repoRoot, "notes", "Welcome.md"), "personal updated\n")

	result, err := Sync(vaultPath, "kb managed sync")
	if err != nil {
		t.Fatalf("sync returned error: %v", err)
	}
	if result.Committed || result.Pushed || result.Conflicts {
		t.Fatalf("expected no sync activity, got %+v", result)
	}

	status := gitOutput(t, repoRoot, "status", "--porcelain")
	if !strings.Contains(status, " notes/Welcome.md") {
		t.Fatalf("expected unmanaged note to remain the only change, got %q", status)
	}
}

func TestSyncWithoutGitRepoReturnsHelpfulError(t *testing.T) {
	vaultPath := t.TempDir()
	mkdirAll(t, filepath.Join(vaultPath, "wiki"))
	writeFile(t, filepath.Join(vaultPath, "wiki", "_index.md"), "# Index updated\n")

	_, err := Sync(vaultPath, "kb managed sync")
	if err == nil {
		t.Fatal("expected sync to fail without a git repository")
	}
	if !strings.Contains(err.Error(), "no git repository found") {
		t.Fatalf("expected helpful missing git error, got %q", err)
	}
}

func TestDetectSyncSetupWithoutRemote(t *testing.T) {
	repoRoot := initGitRepo(t)
	vaultPath := filepath.Join(repoRoot, "kb")

	setup := DetectSyncSetup(vaultPath, "origin", "main")
	if !setup.RepoDetected {
		t.Fatal("expected repo to be detected")
	}
	if setup.RemoteConfigured {
		t.Fatal("did not expect remote to be configured")
	}
	if setup.UpstreamConfigured {
		t.Fatal("did not expect upstream to be configured")
	}
}

func initGitRepo(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	vaultPath := filepath.Join(root, "kb")

	mkdirAll(t, filepath.Join(vaultPath, "raw"))
	mkdirAll(t, filepath.Join(vaultPath, "wiki"))
	mkdirAll(t, filepath.Join(vaultPath, "outputs"))
	mkdirAll(t, filepath.Join(vaultPath, "assets"))
	mkdirAll(t, filepath.Join(root, "notes"))

	writeFile(t, filepath.Join(vaultPath, "raw", "source.md"), "managed\n")
	writeFile(t, filepath.Join(vaultPath, "wiki", "_index.md"), "# Index\n")
	writeFile(t, filepath.Join(root, "notes", "Welcome.md"), "personal\n")

	runGit(t, root, "init")
	runGit(t, root, "config", "user.name", "kb-test")
	runGit(t, root, "config", "user.email", "kb-test@example.com")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-m", "initial")

	return root
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
	return string(out)
}

func mkdirAll(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
