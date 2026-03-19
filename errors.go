package claude

import (
	"fmt"
)

// SDKError is the base error type for all Claude SDK errors.
type SDKError struct {
	Message string
	Err     error
}

func (e *SDKError) Error() string { return e.Message }
func (e *SDKError) Unwrap() error { return e.Err }

// CLIConnectionError indicates a failure to connect to the Claude Code CLI.
// It embeds SDKError so that errors.As can match *SDKError.
type CLIConnectionError struct {
	SDKError
}

// As allows errors.As to match the embedded *SDKError.
func (e *CLIConnectionError) As(target interface{}) bool {
	if t, ok := target.(**SDKError); ok {
		*t = &e.SDKError
		return true
	}
	return false
}

// NewCLIConnectionError creates a new CLIConnectionError.
func NewCLIConnectionError(message string, cause error) *CLIConnectionError {
	return &CLIConnectionError{
		SDKError: SDKError{Message: message, Err: cause},
	}
}

// CLINotFoundError indicates that the Claude Code CLI binary was not found.
type CLINotFoundError struct {
	SDKError
	CLIPath string
}

// NewCLINotFoundError creates a new CLINotFoundError.
func NewCLINotFoundError(message string, cliPath string) *CLINotFoundError {
	if cliPath != "" {
		message = fmt.Sprintf("%s: %s", message, cliPath)
	}
	return &CLINotFoundError{
		SDKError: SDKError{Message: message},
		CLIPath:  cliPath,
	}
}

// ProcessError indicates the CLI process exited with a non-zero exit code.
type ProcessError struct {
	SDKError
	ExitCode *int
	Stderr   string
}

// NewProcessError creates a new ProcessError.
func NewProcessError(message string, exitCode *int, stderr string) *ProcessError {
	msg := message
	if exitCode != nil {
		msg = fmt.Sprintf("%s (exit code: %d)", msg, *exitCode)
	}
	if stderr != "" {
		msg = fmt.Sprintf("%s\nError output: %s", msg, stderr)
	}
	return &ProcessError{
		SDKError: SDKError{Message: msg},
		ExitCode: exitCode,
		Stderr:   stderr,
	}
}

// CLIJSONDecodeError indicates a failure to decode JSON from CLI output.
type CLIJSONDecodeError struct {
	SDKError
	Line          string
	OriginalError error
}

// NewCLIJSONDecodeError creates a new CLIJSONDecodeError.
func NewCLIJSONDecodeError(line string, original error) *CLIJSONDecodeError {
	truncated := line
	if len(truncated) > 100 {
		truncated = truncated[:100] + "..."
	}
	return &CLIJSONDecodeError{
		SDKError: SDKError{
			Message: fmt.Sprintf("Failed to decode JSON: %s", truncated),
			Err:     original,
		},
		Line:          line,
		OriginalError: original,
	}
}

// MessageParseError indicates a failure to parse a message from CLI output.
type MessageParseError struct {
	SDKError
	Data map[string]any
}

// NewMessageParseError creates a new MessageParseError.
func NewMessageParseError(message string, data map[string]any) *MessageParseError {
	return &MessageParseError{
		SDKError: SDKError{Message: message},
		Data:     data,
	}
}
