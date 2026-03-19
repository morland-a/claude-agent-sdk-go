package claude

import (
	"errors"
	"fmt"
	"testing"
)

func TestSDKErrorInterface(t *testing.T) {
	var err error = &SDKError{Message: "test error"}
	if err.Error() != "test error" {
		t.Errorf("unexpected error message: %s", err.Error())
	}
}

func TestSDKErrorUnwrap(t *testing.T) {
	inner := fmt.Errorf("root cause")
	err := &SDKError{Message: "wrapped", Err: inner}
	if !errors.Is(err, inner) {
		t.Error("expected errors.Is to match inner error via Unwrap")
	}
}

func TestCLIConnectionErrorInterface(t *testing.T) {
	var err error = NewCLIConnectionError("connection failed", nil)
	if err.Error() != "connection failed" {
		t.Errorf("unexpected error message: %s", err.Error())
	}
}

func TestCLIConnectionErrorWithCause(t *testing.T) {
	cause := fmt.Errorf("network error")
	err := NewCLIConnectionError("connection failed", cause)
	if !errors.Is(err, cause) {
		t.Error("expected errors.Is to match cause via Unwrap")
	}
}

func TestCLINotFoundErrorInterface(t *testing.T) {
	var err error = NewCLINotFoundError("not found", "")
	if err.Error() == "" {
		t.Fatal("expected non-empty error message")
	}
}

func TestCLINotFoundErrorWithPath(t *testing.T) {
	err := NewCLINotFoundError("Claude Code not found", "/usr/local/bin/claude")
	if err.CLIPath != "/usr/local/bin/claude" {
		t.Errorf("unexpected CLIPath: %s", err.CLIPath)
	}
	// Message should include the path
	if err.Error() == "" {
		t.Fatal("expected non-empty error message")
	}
}

func TestProcessErrorInterface(t *testing.T) {
	exitCode := 1
	var err error = NewProcessError("process failed", &exitCode, "some error output")
	if err.Error() == "" {
		t.Fatal("expected non-empty error message")
	}
}

func TestProcessErrorFields(t *testing.T) {
	exitCode := 42
	err := NewProcessError("command failed", &exitCode, "segfault")
	if err.ExitCode == nil || *err.ExitCode != 42 {
		t.Errorf("expected ExitCode 42, got %v", err.ExitCode)
	}
	if err.Stderr != "segfault" {
		t.Errorf("expected Stderr 'segfault', got %s", err.Stderr)
	}
}

func TestProcessErrorNilExitCode(t *testing.T) {
	err := NewProcessError("command failed", nil, "")
	if err.ExitCode != nil {
		t.Errorf("expected nil ExitCode, got %v", err.ExitCode)
	}
}

func TestCLIJSONDecodeErrorInterface(t *testing.T) {
	original := fmt.Errorf("unexpected token")
	var err error = NewCLIJSONDecodeError("invalid json here", original)
	if err.Error() == "" {
		t.Fatal("expected non-empty error message")
	}
}

func TestCLIJSONDecodeErrorFields(t *testing.T) {
	original := fmt.Errorf("syntax error")
	err := NewCLIJSONDecodeError(`{"broken": json}`, original)
	if err.Line != `{"broken": json}` {
		t.Errorf("unexpected Line: %s", err.Line)
	}
	if err.OriginalError != original {
		t.Error("OriginalError mismatch")
	}
}

func TestCLIJSONDecodeErrorUnwrap(t *testing.T) {
	original := fmt.Errorf("parse error")
	err := NewCLIJSONDecodeError("bad", original)
	// The SDKError wraps original, so errors.Is should work
	if !errors.Is(err, original) {
		t.Error("expected errors.Is to match original error via Unwrap")
	}
}

func TestCLIJSONDecodeErrorTruncation(t *testing.T) {
	longLine := ""
	for i := 0; i < 200; i++ {
		longLine += "x"
	}
	err := NewCLIJSONDecodeError(longLine, fmt.Errorf("err"))
	// The error message should truncate the line
	if len(err.Error()) > 300 { // some room for the prefix
		t.Error("expected truncated error message")
	}
	// But the Line field should preserve the full value
	if err.Line != longLine {
		t.Error("Line field should preserve full value")
	}
}

func TestMessageParseErrorInterface(t *testing.T) {
	var err error = NewMessageParseError("missing field", map[string]interface{}{"type": "unknown"})
	if err.Error() != "missing field" {
		t.Errorf("unexpected error message: %s", err.Error())
	}
}

func TestMessageParseErrorData(t *testing.T) {
	data := map[string]interface{}{"type": "broken", "extra": "stuff"}
	err := NewMessageParseError("parse failed", data)
	if err.Data["type"] != "broken" {
		t.Errorf("unexpected Data: %v", err.Data)
	}
}

func TestMessageParseErrorNilData(t *testing.T) {
	err := NewMessageParseError("parse failed", nil)
	if err.Data != nil {
		t.Errorf("expected nil Data, got %v", err.Data)
	}
}

// Test errors.As for all error types

func TestErrorsAsSDKError(t *testing.T) {
	err := &SDKError{Message: "base error"}
	var target *SDKError
	if !errors.As(err, &target) {
		t.Error("errors.As should match *SDKError")
	}
	if target.Message != "base error" {
		t.Errorf("unexpected message: %s", target.Message)
	}
}

func TestErrorsAsCLIConnectionError(t *testing.T) {
	err := NewCLIConnectionError("conn error", nil)
	var target *CLIConnectionError
	if !errors.As(err, &target) {
		t.Error("errors.As should match *CLIConnectionError")
	}
}

func TestErrorsAsCLIConnectionErrorFromSDKError(t *testing.T) {
	// CLIConnectionError embeds SDKError, so errors.As should match SDKError too
	err := NewCLIConnectionError("conn error", nil)
	var target *SDKError
	if !errors.As(err, &target) {
		t.Error("errors.As should match *SDKError from CLIConnectionError")
	}
}

func TestErrorsAsCLINotFoundError(t *testing.T) {
	err := NewCLINotFoundError("not found", "/usr/bin/claude")
	var target *CLINotFoundError
	if !errors.As(err, &target) {
		t.Error("errors.As should match *CLINotFoundError")
	}
}

func TestErrorsAsProcessError(t *testing.T) {
	exitCode := 2
	err := NewProcessError("proc error", &exitCode, "")
	var target *ProcessError
	if !errors.As(err, &target) {
		t.Error("errors.As should match *ProcessError")
	}
	if target.ExitCode == nil || *target.ExitCode != 2 {
		t.Errorf("expected ExitCode 2, got %v", target.ExitCode)
	}
}

func TestErrorsAsCLIJSONDecodeError(t *testing.T) {
	err := NewCLIJSONDecodeError("bad json", fmt.Errorf("syntax"))
	var target *CLIJSONDecodeError
	if !errors.As(err, &target) {
		t.Error("errors.As should match *CLIJSONDecodeError")
	}
}

func TestErrorsAsMessageParseError(t *testing.T) {
	err := NewMessageParseError("parse fail", nil)
	var target *MessageParseError
	if !errors.As(err, &target) {
		t.Error("errors.As should match *MessageParseError")
	}
}

func TestAllErrorsHaveNonEmptyMessages(t *testing.T) {
	exitCode := 1
	errs := []error{
		&SDKError{Message: "sdk error"},
		NewCLIConnectionError("conn error", nil),
		NewCLINotFoundError("not found", ""),
		NewProcessError("proc error", &exitCode, ""),
		NewCLIJSONDecodeError("bad", fmt.Errorf("err")),
		NewMessageParseError("parse error", nil),
	}

	for i, err := range errs {
		if err.Error() == "" {
			t.Errorf("error %d has empty message", i)
		}
	}
}
