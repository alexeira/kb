package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexeira/kb/internal/wiki"
)

// Detect walks up the directory tree from dir until it finds a vault root
// (a directory containing both raw/ and wiki/ subdirectories).
// Returns an actionable error if no vault is found.
func Detect(dir string) (string, error) {
	for {
		if isVaultRoot(dir) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("no kb vault found in this directory tree\nRun `kb init [path]` to create one")
}

// isVaultRoot reports whether dir contains both raw/ and wiki/ subdirectories.
func isVaultRoot(dir string) bool {
	for _, sub := range []string{"raw", "wiki"} {
		info, err := os.Stat(filepath.Join(dir, sub))
		if err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

// Resolve expands a leading ~/ to the user's home directory.
func Resolve(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[2:])
	}
	return path
}

// Scaffold creates the standard kb vault structure at root.
// It is idempotent: existing directories and files are not overwritten.
func Scaffold(root string) error {
	root = Resolve(root)

	for _, dir := range []string{"raw", "wiki", "outputs", "assets"} {
		target := filepath.Join(root, dir)
		if err := os.MkdirAll(target, 0755); err != nil {
			return fmt.Errorf("creating %s/: %w", dir, err)
		}
	}

	index := filepath.Join(root, "wiki", "_index.md")
	if _, err := os.Stat(index); os.IsNotExist(err) {
		content := "# KB Taxonomy\n\n" +
			"> Managed automatically by the compile agent. Do not edit manually.\n\n" +
			"## Folder Structure\n\n" +
			"| Folder | Description | Notes |\n" +
			"|--------|-------------|-------|\n" +
			"| _(no folders yet — run `kb compile` to populate)_ | | |\n\n" +
			"## Available Tags\n\n" +
			"| Tag | Folder | Description |\n" +
			"|-----|--------|-------------|\n\n" +
			"## Subdivision Rules\n\n" +
			"- Tags always mirror the folder the note lives in.\n" +
			"- When a folder reaches ~8 notes and clear sub-topics emerge, create subdirectories.\n" +
			"- `processed` is reserved exclusively for raw files — never use it in wiki notes.\n"
		if err := os.WriteFile(index, []byte(content), 0644); err != nil {
			return fmt.Errorf("creating wiki/_index.md: %w", err)
		}
	}

	if err := wiki.WriteDefaultWorkflows(root); err != nil {
		return fmt.Errorf("creating workflow files: %w", err)
	}

	return nil
}
