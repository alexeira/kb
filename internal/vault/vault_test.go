package vault

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScaffoldCreatesVaultWithoutGit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "kb")

	if err := Scaffold(root); err != nil {
		t.Fatalf("scaffold returned error: %v", err)
	}

	for _, dir := range []string{"raw", "wiki", "outputs", "assets"} {
		info, err := os.Stat(filepath.Join(root, dir))
		if err != nil {
			t.Fatalf("expected %s to exist: %v", dir, err)
		}
		if !info.IsDir() {
			t.Fatalf("expected %s to be a directory", dir)
		}
	}

	if _, err := os.Stat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		t.Fatalf("expected scaffold not to create .git, got err=%v", err)
	}
}
