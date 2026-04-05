package vault

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Stats holds the computed state of a vault at a point in time.
type Stats struct {
	WikiCount        int
	RawUnprocessed   int // raw/ files + clippings/raw-tagged files not yet processed
	UncommittedCount int
	SyncSetup        SyncSetup
}

// Gather computes vault statistics. All failures return zero values — stats
// are informational and must never block normal operation.
func Gather(vaultPath, remote, branch string) Stats {
	if strings.TrimSpace(vaultPath) == "" {
		return Stats{}
	}

	gitRoot := gitRepoRoot(vaultPath)
	if gitRoot == "" {
		gitRoot = vaultPath
	}
	return Stats{
		WikiCount:        countMD(vaultPath, "wiki"),
		RawUnprocessed:   countUnprocessed(vaultPath),
		UncommittedCount: uncommittedCount(vaultPath, gitRoot),
		SyncSetup:        DetectSyncSetup(vaultPath, remote, branch),
	}
}

// countMD counts .md files in the given subdirectory of root.
// Prefers fd for speed; falls back to find.
func countMD(root, subdir string) int {
	dir := filepath.Join(root, subdir)

	out, err := exec.Command("fd", "--extension", "md", ".", dir, "--count-matches").Output()
	if err == nil {
		n, parseErr := strconv.Atoi(strings.TrimSpace(string(out)))
		if parseErr == nil {
			return n
		}
	}

	out, err = exec.Command("find", dir, "-name", "*.md", "-type", "f").Output()
	if err != nil {
		return 0
	}
	return countLines(string(out))
}

// countUnprocessed counts files that need compilation:
//   - All files in raw/ (any extension)
//   - Markdown files anywhere in the vault tagged "raw" or "clippings"
//     that are NOT already tagged "processed"
func countUnprocessed(vaultPath string) int {
	seen := make(map[string]bool)
	count := 0

	// Directories treated as raw input: raw/ and Clippings/ (Obsidian Web Clipper target)
	for _, dir := range []string{"raw", "Clippings"} {
		target := filepath.Join(vaultPath, dir)
		if _, err := os.Stat(target); os.IsNotExist(err) {
			continue
		}
		out, err := exec.Command("fd", ".", target, "--type", "f").Output()
		if err != nil {
			out, _ = exec.Command("find", target, "-type", "f").Output()
		}
		for _, f := range splitLines(string(out)) {
			if seen[f] || isProcessed(f) {
				continue
			}
			seen[f] = true
			count++
		}
	}

	// Files tagged raw or clippings via frontmatter (handles files outside the above dirs)
	tagged := findTagged(vaultPath, []string{"raw", "clippings"})
	for _, f := range tagged {
		if seen[f] || isProcessed(f) {
			continue
		}
		seen[f] = true
		count++
	}

	return count
}

// findTagged uses rg to find .md files whose tags frontmatter field contains
// any of the given values.
func findTagged(vaultPath string, tags []string) []string {
	pattern := strings.Join(tags, "|")
	// Match both inline (tags: clippings) and YAML list (tags:\n  - "clippings") formats.
	// (?ms) enables multiline + dotall; the lookahead stops at the closing --- of frontmatter.
	out, err := exec.Command(
		"rg", "--files-with-matches", "--ignore-case",
		"--multiline", "--multiline-dotall",
		`(?m)^tags:[\s\S]{0,500}?(- "?(`+pattern+`)"?)`,
		vaultPath,
		"--glob", "*.md",
	).Output()
	if err != nil {
		return nil
	}
	return splitLines(string(out))
}

// isProcessed reports whether a file has "processed" anywhere inside its
// YAML front matter block. Works regardless of tag format:
//
//	tags: processed
//	tags: ["processed"]
//	tags:\n  - processed
func isProcessed(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return hasFrontmatterTag(string(data), "processed")
}

// hasFrontmatterTag reports whether the file content has the given tag in its
// frontmatter. Tolerates leading junk bytes or whitespace before the opening
// "---" (e.g. a stray character from a corrupted save). Searches for the
// first "---" within the first 32 bytes so we don't scan the whole file.
func hasFrontmatterTag(content, tag string) bool {
	// Find the opening "---" within the first 32 bytes.
	const searchWindow = 32
	window := content
	if len(window) > searchWindow {
		window = content[:searchWindow]
	}
	start := strings.Index(window, "---")
	if start < 0 {
		return false
	}
	content = content[start:]

	scan := content
	if idx := strings.Index(content[3:], "\n---"); idx >= 0 {
		scan = content[:3+idx]
	} else if len(scan) > 4000 {
		scan = scan[:4000]
	}
	return strings.Contains(strings.ToLower(scan), tag)
}

// uncommittedCount returns the number of uncommitted changes via git status.
func uncommittedCount(vaultPath, gitRoot string) int {
	paths := managedGitPaths(vaultPath, gitRoot)
	if len(paths) == 0 {
		return 0
	}

	args := append([]string{"-C", gitRoot, "status", "--porcelain", "--"}, paths...)
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return 0
	}
	return countLines(string(out))
}

// splitLines splits newline-separated text and removes empty entries.
func splitLines(s string) []string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// countLines counts non-empty lines in s.
func countLines(s string) int {
	return len(splitLines(s))
}
