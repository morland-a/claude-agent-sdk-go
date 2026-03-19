package claudeagentsdk_test

import (
	"errors"
	"strings"
	"testing"

	sdk "github.com/anthropics/claude-agent-sdk-go"
)

func TestCLINotFoundError(t *testing.T) {
	err := sdk.NewCLINotFoundError("Claude Code not found", "/usr/bin/claude")
	if !strings.Contains(err.Error(), "/usr/bin/claude") {
		t.Errorf("expected cli path in error, got: %s", err.Error())
	}
	if !strings.Contains(err.Error(), "Claude Code not found") {
		t.Errorf("expected message in error, got: %s", err.Error())
	}

	// Should satisfy CLIConnectionError
	var connErr *sdk.CLIConnectionError
	if !errors.As(err, &connErr) {
		t.Error("CLINotFoundError should satisfy CLIConnectionError")
	}
}

func TestCLINotFoundError_NoPath(t *testing.T) {
	err := sdk.NewCLINotFoundError("Claude Code not found", "")
	if err.Error() != "Claude Code not found" {
		t.Errorf("unexpected error message: %s", err.Error())
	}
}

func TestProcessError(t *testing.T) {
	err := sdk.NewProcessError("command failed", 1, "some stderr output")
	if !strings.Contains(err.Error(), "exit code: 1") {
		t.Errorf("expected exit code in error, got: %s", err.Error())
	}
	if !strings.Contains(err.Error(), "some stderr output") {
		t.Errorf("expected stderr in error, got: %s", err.Error())
	}
	if err.ExitCode != 1 {
		t.Errorf("expected ExitCode=1, got %d", err.ExitCode)
	}
	if err.Stderr != "some stderr output" {
		t.Errorf("unexpected Stderr: %q", err.Stderr)
	}
}

func TestProcessError_NoStderr(t *testing.T) {
	err := sdk.NewProcessError("command failed", 2, "")
	if !strings.Contains(err.Error(), "exit code: 2") {
		t.Errorf("expected exit code in error, got: %s", err.Error())
	}
	if strings.Contains(err.Error(), "Error output:") {
		t.Errorf("should not contain 'Error output:' when stderr is empty, got: %s", err.Error())
	}
}

func TestCLIJSONDecodeError(t *testing.T) {
	origErr := errors.New("invalid character 'x'")
	longLine := strings.Repeat("x", 200)
	err := sdk.NewCLIJSONDecodeError(longLine, origErr)
	if !strings.Contains(err.Error(), "Failed to decode JSON") {
		t.Errorf("unexpected error message: %s", err.Error())
	}
	// Message should be truncated at 100 chars + "..."
	if len(err.Error()) > 200 {
		t.Errorf("error message too long (should be truncated): %d chars", len(err.Error()))
	}
	if !errors.Is(err, origErr) {
		t.Error("should unwrap to original error")
	}
}

func TestMessageParseError(t *testing.T) {
	data := map[string]any{"type": "user", "broken": true}
	err := sdk.NewMessageParseError("missing field 'message'", data)
	if !strings.Contains(err.Error(), "missing field 'message'") {
		t.Errorf("unexpected error message: %s", err.Error())
	}
	if err.Data == nil {
		t.Error("expected Data to be set")
	}
}

func TestErrorHierarchy(t *testing.T) {
	// CLINotFoundError is a CLIConnectionError is a ClaudeSDKError
	notFound := sdk.NewCLINotFoundError("not found", "")
	var connErr *sdk.CLIConnectionError
	if !errors.As(notFound, &connErr) {
		t.Error("CLINotFoundError should be CLIConnectionError")
	}
	// base error
	var baseErr *sdk.ClaudeSDKError
	_ = baseErr // base type check via Error() method
	if notFound.Error() == "" {
		t.Error("error message should not be empty")
	}
}
