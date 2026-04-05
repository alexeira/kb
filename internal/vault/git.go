package vault

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SyncResult reports what happened during a sync operation.
type SyncResult struct {
	Committed bool
	Pushed    bool
	Conflicts bool
}

// SyncSetup reports whether the vault is ready to push to a remote.
type SyncSetup struct {
	RepoDetected       bool
	RemoteConfigured   bool
	UpstreamConfigured bool
	CurrentBranch      string
	UpstreamBranch     string
}

// managedPaths are the vault subdirectories that kb syncs to git.
// raw/ and Clippings/ are intentionally excluded — they are source input that gets
// compiled into wiki/. Syncing the compiled wiki is sufficient.
var managedPaths = []string{"wiki", "outputs", "assets"}

// ManagedPaths returns the vault subdirectories that kb syncs to git.
func ManagedPaths() []string {
	paths := make([]string, len(managedPaths))
	copy(paths, managedPaths)
	return paths
}

// gitInit initialises a git repository at dir if one does not already exist.
func gitInit(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return nil // already a git repo
	}
	return run(dir, "git", "init")
}

// InitGit initialises a git repository at dir if one does not already exist.
func InitGit(dir string) error {
	return gitInit(dir)
}

// Sync stages all changes, commits them with message, rebases against remote,
// and pushes. It returns a SyncResult and a non-nil error only when the
// operation fails in a way that requires user intervention.
func Sync(dir, message string) (SyncResult, error) {
	var res SyncResult

	if message == "" {
		message = "kb sync"
	}

	gitRoot := gitRepoRoot(dir)
	if gitRoot == "" {
		return res, fmt.Errorf(
			"no git repository found for vault %s\n"+
				"`kb` can still manage files locally, but `kb sync` requires a git repository.\n"+
				"Run `git -C %s init` to create one, or place the vault inside an existing repository",
			dir, dir,
		)
	}

	paths := managedGitPaths(dir, gitRoot)
	if len(paths) == 0 {
		return res, nil
	}
	if uncommittedCount(dir, gitRoot) == 0 {
		return res, nil
	}

	addCmd := exec.Command("git", append([]string{"add", "--"}, paths...)...)
	addCmd.Dir = gitRoot
	if out, err := addCmd.CombinedOutput(); err != nil {
		return res, fmt.Errorf("git add failed: %w\n%s", err, strings.TrimSpace(string(out)))
	}

	// Commit: exit 1 when there is nothing to commit is expected, not an error.
	if err := run(gitRoot, "git", "commit", "-m", message); err == nil {
		res.Committed = true
	}

	// Rebase against remote — ignore if no remote is configured.
	pullErr := run(gitRoot, "git", "pull", "--rebase", "--autostash")
	if pullErr != nil {
		if hasConflicts(gitRoot) {
			res.Conflicts = true
			return res, fmt.Errorf(
				"merge conflict detected after pull --rebase\n"+
					"Run `git status` in %s to see conflicting files, resolve them, then run `kb sync` again",
				dir,
			)
		}
	}

	if err := run(gitRoot, "git", "push"); err == nil {
		res.Pushed = true
	}

	return res, nil
}

// hasConflicts reports whether the working tree contains unresolved merge conflicts.
func hasConflicts(dir string) bool {
	out, err := cmdOutput(dir, "git", "status", "--porcelain")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if len(line) >= 2 {
			xy := line[:2]
			if xy == "UU" || xy == "AA" || xy == "DD" || xy == "AU" || xy == "UA" {
				return true
			}
		}
	}
	return false
}

// managedGitPaths returns paths that kb is allowed to sync, as paths relative
// to gitRoot. When vault == gitRoot they are simple names ("raw", "wiki").
// When vault is a subdirectory (e.g. ~/obsidian/kb inside ~/obsidian), they
// are prefixed (e.g. "kb/raw", "kb/wiki").
func managedGitPaths(vault, gitRoot string) []string {
	// Resolve symlinks so filepath.Rel works correctly on macOS where /tmp -> /private/tmp.
	resolvedRoot, err := filepath.EvalSymlinks(gitRoot)
	if err != nil {
		resolvedRoot = gitRoot
	}

	var paths []string
	for _, rel := range managedPaths {
		absPath := filepath.Join(vault, rel)
		if _, err := os.Stat(absPath); err != nil {
			continue // skip non-existent dirs
		}
		resolvedAbs, err := filepath.EvalSymlinks(absPath)
		if err != nil {
			resolvedAbs = absPath
		}
		relFromRoot, err := filepath.Rel(resolvedRoot, resolvedAbs)
		if err != nil {
			continue
		}
		paths = append(paths, relFromRoot)
	}
	return paths
}

// gitRepoRoot returns the root of the git repository containing dir,
// or empty string if dir is not inside a git repo.
func gitRepoRoot(dir string) string {
	root, err := cmdOutput(dir, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return root
}

// DetectGitRoot returns the root of the git repository containing dir,
// or empty string if dir is not inside a git repo.
func DetectGitRoot(dir string) string {
	return gitRepoRoot(dir)
}

// DetectSyncSetup inspects the vault repo and reports whether sync can push
// without extra one-time git setup.
func DetectSyncSetup(dir, remote, branch string) SyncSetup {
	setup := SyncSetup{}

	if _, err := cmdOutput(dir, "git", "rev-parse", "--git-dir"); err != nil {
		return setup
	}
	setup.RepoDetected = true

	currentBranch, err := cmdOutput(dir, "git", "rev-parse", "--abbrev-ref", "HEAD")
	if err == nil {
		setup.CurrentBranch = currentBranch
	}

	if remote != "" {
		if _, err := cmdOutput(dir, "git", "remote", "get-url", remote); err == nil {
			setup.RemoteConfigured = true
		}
	} else {
		// No specific remote in kb config — treat as ready if the repo has any remote.
		// This covers vaults that are subdirectories of an existing repo (e.g. ~/obsidian/kb).
		if out, err := cmdOutput(dir, "git", "remote"); err == nil && strings.TrimSpace(out) != "" {
			setup.RemoteConfigured = true
		}
	}

	upstream, err := cmdOutput(dir, "git", "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}")
	if err == nil {
		setup.UpstreamBranch = upstream
		if branch == "" {
			setup.UpstreamConfigured = true
		} else if upstream == remote+"/"+branch {
			setup.UpstreamConfigured = true
		}
	}

	return setup
}

// run executes a command in dir, returning a non-nil error on non-zero exit.
func run(dir string, args ...string) error {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	return cmd.Run()
}

// cmdOutput executes a command in dir and returns its trimmed stdout.
func cmdOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}
