//go:build integration

package integration_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestShikkuiBinaryScaffold(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	tmpDir := t.TempDir()
	shikkuiBin := filepath.Join(tmpDir, "shikkui")
	syncBin := filepath.Join(tmpDir, "shikkui-sync")

	buildEnv := append(os.Environ(), "GOPROXY=off", "GOSUMDB=off")

	buildBinary := func(outPath, pkg string) {
		t.Helper()
		cmd := exec.Command("go", "build", "-o", outPath, pkg)
		cmd.Dir = repoRoot
		cmd.Env = buildEnv
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build %s failed: %v\n%s", pkg, err, out)
		}
	}

	buildBinary(shikkuiBin, "./cmd/shikkui")
	buildBinary(syncBin, "./cmd/shikkui-sync")

	t.Run("shikkui version", func(t *testing.T) {
		cmd := exec.Command(shikkuiBin, "version")
		cmd.Dir = repoRoot
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("shikkui version failed: %v\n%s", err, out)
		}
		got := strings.TrimSpace(string(out))
		if !strings.HasPrefix(got, "shikkui ") {
			t.Fatalf("shikkui version output = %q, want shikkui prefix", got)
		}
	})

	t.Run("shikkui help", func(t *testing.T) {
		cmd := exec.Command(shikkuiBin, "help")
		cmd.Dir = repoRoot
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("shikkui help failed: %v\n%s", err, out)
		}
		for _, want := range []string{"install", "update", "rollback", "uninstall", "doctor", "theme", "setup", "version"} {
			if !strings.Contains(string(out), want) {
				t.Fatalf("shikkui help missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("shikkui planned command exits 2", func(t *testing.T) {
		cmd := exec.Command(shikkuiBin, "doctor")
		cmd.Dir = repoRoot
		out, err := cmd.CombinedOutput()
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
			t.Fatalf("shikkui doctor err = %v, want exit code 2\n%s", err, out)
		}
	})

	t.Run("shikkui-sync help and version", func(t *testing.T) {
		for _, sub := range []string{"help", "version"} {
			cmd := exec.Command(syncBin, sub)
			cmd.Dir = repoRoot
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("shikkui-sync %s failed: %v\n%s", sub, err, out)
			}
			if !strings.Contains(string(out), "shikkui-sync") {
				t.Fatalf("shikkui-sync %s output = %q, want shikkui-sync", sub, out)
			}
		}
	})
}
