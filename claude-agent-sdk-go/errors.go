// Package claudeagentsdk provides a Go SDK for the Claude Code CLI.
package claudeagentsdk

import "fmt"

// ClaudeSDKError is the base error type for all SDK errors.
type ClaudeSDKError struct {
	Message string
}

func (e *ClaudeSDKError) Error() string {
	return e.Message
}

// CLIConnectionError is returned when unable to connect to Claude Code.
type CLIConnectionError struct {
	ClaudeSDKError
}

// CLINotFoundError is returned when Claude Code is not found or not installed.
type CLINotFoundError struct {
	ClaudeSDKError
	CLIPath string
}

func (e *CLINotFoundError) Unwrap() error {
	return &CLIConnectionError{ClaudeSDKError: e.ClaudeSDKError}
}

func NewCLINotFoundError(message string, cliPath string) *CLINotFoundError {
	if cliPath != "" {
		message = fmt.Sprintf("%s: %s", message, cliPath)
	}
	return &CLINotFoundError{
		ClaudeSDKError: ClaudeSDKError{Message: message},
		CLIPath:        cliPath,
	}
}

// ProcessError is returned when the CLI process fails.
type ProcessError struct {
	ClaudeSDKError
	ExitCode int
	Stderr   string
}

func NewProcessError(message string, exitCode int, stderr string) *ProcessError {
	msg := message
	if exitCode != 0 {
		msg = fmt.Sprintf("%s (exit code: %d)", msg, exitCode)
	}
	if stderr != "" {
		msg = fmt.Sprintf("%s\nError output: %s", msg, stderr)
	}
	return &ProcessError{
		ClaudeSDKError: ClaudeSDKError{Message: msg},
		ExitCode:       exitCode,
		Stderr:         stderr,
	}
}

// CLIJSONDecodeError is returned when unable to decode JSON from CLI output.
type CLIJSONDecodeError struct {
	ClaudeSDKError
	Line          string
	OriginalError error
}

func NewCLIJSONDecodeError(line string, originalError error) *CLIJSONDecodeError {
	preview := line
	if len(preview) > 100 {
		preview = preview[:100] + "..."
	}
	return &CLIJSONDecodeError{
		ClaudeSDKError: ClaudeSDKError{Message: fmt.Sprintf("Failed to decode JSON: %s", preview)},
		Line:           line,
		OriginalError:  originalError,
	}
}

func (e *CLIJSONDecodeError) Unwrap() error {
	return e.OriginalError
}

// MessageParseError is returned when unable to parse a message from CLI output.
type MessageParseError struct {
	ClaudeSDKError
	Data map[string]any
}

func NewMessageParseError(message string, data map[string]any) *MessageParseError {
	return &MessageParseError{
		ClaudeSDKError: ClaudeSDKError{Message: message},
		Data:           data,
	}
}
