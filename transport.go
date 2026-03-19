package claude

import (
	"context"
	"encoding/json"
)

// Transport is the interface for communicating with the Claude Code CLI process
// or a remote service.
type Transport interface {
	// Connect establishes the transport.
	Connect(ctx context.Context) error

	// Write sends raw data to the transport (typically JSON + newline).
	Write(ctx context.Context, data []byte) error

	// ReadMessages returns channels for receiving parsed JSON messages and errors.
	// Both channels are closed when the transport is done.
	ReadMessages(ctx context.Context) (<-chan json.RawMessage, <-chan error)

	// EndInput signals that no more input will be sent.
	EndInput() error

	// Close shuts down the transport and releases all resources.
	Close() error

	// IsReady reports whether the transport is ready for communication.
	IsReady() bool
}
