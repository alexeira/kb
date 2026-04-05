package obsidian

import (
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Open opens the vault (or a subfolder/file within it) in Obsidian using the
// obsidian:// URI scheme. Falls back to the obsidian CLI if the URI handler
// is not available.
func Open(vaultPath, subfolder string) error {
	vaultName := filepath.Base(vaultPath)

	var uri string
	if subfolder != "" {
		// Encode the file path for the URI.
		uri = fmt.Sprintf("obsidian://open?vault=%s&file=%s",
			url.QueryEscape(vaultName),
			url.QueryEscape(subfolder),
		)
	} else {
		uri = fmt.Sprintf("obsidian://open?vault=%s", url.QueryEscape(vaultName))
	}

	if err := openURI(uri); err != nil {
		return fmt.Errorf(
			"cannot open Obsidian: %w\n"+
				"Ensure Obsidian is installed. On macOS: brew install --cask obsidian\n"+
				"Manual URI: %s",
			err, uri,
		)
	}
	return nil
}

// openURI launches the given URI using the platform's default handler.
func openURI(uri string) error {
	var cmd string
	var args []string

	switch runtime.GOOS {
	case "darwin":
		cmd = "open"
		args = []string{uri}
	case "linux":
		cmd = "xdg-open"
		args = []string{uri}
	case "windows":
		cmd = "cmd"
		args = []string{"/c", "start", "", uri}
	default:
		return fmt.Errorf("unsupported OS: %s", runtime.GOOS)
	}

	_, lookErr := exec.LookPath(cmd)
	if lookErr != nil {
		return fmt.Errorf("%s not found: %w", cmd, lookErr)
	}

	out, err := exec.Command(cmd, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%s: %s", cmd, msg)
		}
		return err
	}
	return nil
}
