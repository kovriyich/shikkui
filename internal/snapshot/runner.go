package snapshot

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// CommandResult holds the captured output and exit status of a command.
type CommandResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// Runner executes external commands. Tests can substitute a fake.
type Runner interface {
	// LookPath resolves an executable name using PATH.
	LookPath(file string) (string, error)
	// Run executes a command and returns its captured output and exit status.
	Run(name string, args []string, extraEnv []string) (CommandResult, error)
}

// ExecRunner executes commands on the host using os/exec.
type ExecRunner struct{}

// LookPath resolves an executable using PATH.
func (ExecRunner) LookPath(file string) (string, error) {
	return exec.LookPath(file)
}

// Run executes name with args and merges extraEnv over the process environment.
func (ExecRunner) Run(name string, args []string, extraEnv []string) (CommandResult, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), extraEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	res := CommandResult{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if err == nil {
		return res, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		res.ExitCode = exitErr.ExitCode()
		return res, nil
	}
	return res, err
}

// LaunchctlRunner manages launchd agents for rollback and uninstall.
type LaunchctlRunner interface {
	// Unload stops and removes a loaded agent without writing a disabled override.
	Unload(uid int, plistPath string) error
	// Load bootstraps an agent plist for the given uid.
	Load(uid int, plistPath string) error
}

type execLaunchctl struct {
	runner Runner
}

func newExecLaunchctl(runner Runner) *execLaunchctl {
	return &execLaunchctl{runner: runner}
}

func (l *execLaunchctl) Unload(uid int, plistPath string) error {
	if _, err := l.runner.LookPath("launchctl"); err != nil {
		return fmt.Errorf("launchctl not found: %w", err)
	}
	res, err := l.runner.Run("launchctl", []string{"bootout", fmt.Sprintf("gui/%d", uid), plistPath}, nil)
	if err == nil && res.ExitCode == 0 {
		return nil
	}
	if err == nil && isAlreadyUnloaded(res) {
		return nil
	}
	fallback, ferr := l.runner.Run("launchctl", []string{"unload", plistPath}, nil)
	if ferr == nil && fallback.ExitCode == 0 {
		return nil
	}
	if ferr == nil && isAlreadyUnloaded(fallback) {
		return nil
	}
	primary := ""
	if err != nil {
		primary = err.Error()
	} else {
		primary = resultOutput(res)
	}
	if ferr != nil {
		return fmt.Errorf("launchctl unload %q failed (bootout: %s): %w", plistPath, primary, ferr)
	}
	return fmt.Errorf("launchctl unload %q failed: %s (bootout: %s)", plistPath, resultOutput(fallback), primary)
}

func (l *execLaunchctl) Load(uid int, plistPath string) error {
	if _, err := l.runner.LookPath("launchctl"); err != nil {
		return fmt.Errorf("launchctl not found: %w", err)
	}
	res, err := l.runner.Run("launchctl", []string{"bootstrap", fmt.Sprintf("gui/%d", uid), plistPath}, nil)
	if err == nil && res.ExitCode == 0 {
		return nil
	}
	if err == nil && isAlreadyLoaded(res) {
		return nil
	}
	fallback, ferr := l.runner.Run("launchctl", []string{"load", plistPath}, nil)
	if ferr == nil && fallback.ExitCode == 0 {
		return nil
	}
	if ferr == nil && isAlreadyLoaded(fallback) {
		return nil
	}
	primary := ""
	if err != nil {
		primary = err.Error()
	} else {
		primary = resultOutput(res)
	}
	if ferr != nil {
		return fmt.Errorf("launchctl load %q failed (bootstrap: %s): %w", plistPath, primary, ferr)
	}
	return fmt.Errorf("launchctl load %q failed: %s (bootstrap: %s)", plistPath, resultOutput(fallback), primary)
}

func resultOutput(res CommandResult) string {
	return strings.TrimSpace(string(res.Stderr) + "\n" + string(res.Stdout))
}

func resultText(res CommandResult) string {
	return strings.ToLower(string(res.Stderr) + "\n" + string(res.Stdout))
}

func isAlreadyUnloaded(res CommandResult) bool {
	text := resultText(res)
	for _, marker := range []string{
		"no such process",
		"could not find specified service",
		"service not found",
		"not loaded",
		"unknown service",
		"no such file or directory",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func isAlreadyLoaded(res CommandResult) bool {
	text := resultText(res)
	for _, marker := range []string{
		"already loaded",
		"service already loaded",
		"service is already loaded",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}
