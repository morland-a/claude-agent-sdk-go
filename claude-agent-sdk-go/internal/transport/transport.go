// Package transport provides the Transport interface for Claude Agent SDK.
package transport

import "context"

// Transport defines the interface for communicating with the Claude CLI.
type Transport interface {
	// Connect establishes the connection.
	Connect(ctx context.Context) error
	// Write sends raw data to the transport.
	Write(ctx context.Context, data string) error
	// EndInput closes the input stream (stdin).
	EndInput() error
	// ReadMessages returns a channel that yields raw JSON message maps.
	// The channel is closed when the transport is done.
	ReadMessages(ctx context.Context) (<-chan map[string]any, <-chan error)
	// Close shuts down the transport and cleans up resources.
	Close() error
	// IsReady reports whether the transport is ready for communication.
	IsReady() bool
}
