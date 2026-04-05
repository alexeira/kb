package wiki

import (
	"fmt"
	"os"
	"path/filepath"
)

// IndexPath returns the canonical path of the LLM-maintained index file.
func IndexPath(vaultPath string) string {
	return filepath.Join(vaultPath, "wiki", "_index.md")
}

// ReadIndex reads wiki/_index.md and returns its contents.
// Returns an actionable error if the file does not exist.
func ReadIndex(vaultPath string) (string, error) {
	p := IndexPath(vaultPath)
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("wiki/_index.md not found\nRun `kb init` to initialise the vault or `kb compile` to generate it")
		}
		return "", fmt.Errorf("reading wiki/_index.md: %w", err)
	}
	return string(data), nil
}

// WriteIndex writes content to wiki/_index.md, creating the directory if needed.
func WriteIndex(vaultPath, content string) error {
	p := IndexPath(vaultPath)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return fmt.Errorf("creating wiki/: %w", err)
	}
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		return fmt.Errorf("writing wiki/_index.md: %w", err)
	}
	return nil
}
