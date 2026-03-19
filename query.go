package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// Query sends a one-shot prompt to Claude and returns channels for messages and errors.
// It creates a SubprocessCLITransport from the options, connects, sends the prompt,
// and streams back parsed messages.
//
// The returned message channel is closed when the conversation is complete or the
// context is cancelled. The error channel receives at most one error and is then closed.
func Query(ctx context.Context, prompt string, opts *ClaudeAgentOptions) (<-chan Message, <-chan error) {
	if opts == nil {
		opts = &ClaudeAgentOptions{}
	}

	transport := NewSubprocessCLITransport(opts)
	return QueryWithTransport(ctx, prompt, opts, transport)
}

// QueryWithTransport sends a one-shot prompt to Claude using a custom transport.
// This allows providing custom Transport implementations for testing or
// alternative connection methods.
func QueryWithTransport(ctx context.Context, prompt string, opts *ClaudeAgentOptions, transport Transport) (<-chan Message, <-chan error) {
	if opts == nil {
		opts = &ClaudeAgentOptions{}
	}

	msgCh := make(chan Message, 64)
	errCh := make(chan error, 1)

	go func() {
		defer close(msgCh)
		defer close(errCh)

		if err := runQuery(ctx, prompt, opts, transport, msgCh); err != nil {
			errCh <- err
		}
	}()

	return msgCh, errCh
}

// runQuery executes the full query lifecycle: connect, initialize, send prompt,
// read messages, and close.
func runQuery(ctx context.Context, prompt string, opts *ClaudeAgentOptions, transport Transport, msgCh chan<- Message) error {
	// Connect transport
	if err := transport.Connect(ctx); err != nil {
		return fmt.Errorf("failed to connect transport: %w", err)
	}
	defer transport.Close()

	// Extract SDK MCP servers from options
	sdkMCPServers := make(map[string]*MCPSdkServerConfig)
	for name, config := range opts.MCPServers {
		if sdkConfig, ok := config.(*MCPSdkServerConfig); ok {
			sdkMCPServers[name] = sdkConfig
		}
	}

	// Create the control protocol handler
	ctrl := newControlHandler(transport, opts, sdkMCPServers)

	// Start the background message reader
	rawMsgCh := make(chan json.RawMessage, 64)
	readerErrCh := make(chan error, 1)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(rawMsgCh)
		if err := ctrl.readMessages(ctx, rawMsgCh); err != nil {
			readerErrCh <- err
		}
		close(readerErrCh)
	}()

	// Initialize control protocol
	if err := ctrl.initialize(ctx); err != nil {
		return fmt.Errorf("failed to initialize: %w", err)
	}

	// Send user message
	userMessage := map[string]any{
		"type":               "user",
		"session_id":         "",
		"message":            map[string]any{"role": "user", "content": prompt},
		"parent_tool_use_id": nil,
	}
	data, err := json.Marshal(userMessage)
	if err != nil {
		return fmt.Errorf("failed to marshal user message: %w", err)
	}
	if err := transport.Write(ctx, append(data, '\n')); err != nil {
		return fmt.Errorf("failed to write user message: %w", err)
	}

	// If no SDK MCP servers or hooks, close stdin immediately
	hasCallbacks := len(sdkMCPServers) > 0 || len(opts.Hooks) > 0
	if !hasCallbacks {
		_ = transport.EndInput()
	}

	// Read and parse messages
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case raw, ok := <-rawMsgCh:
			if !ok {
				// Channel closed, check for reader error
				select {
				case err := <-readerErrCh:
					return err
				default:
					return nil
				}
			}

			msg, parseErr := ParseMessageFromJSON(raw)
			if parseErr != nil || msg == nil {
				continue
			}

			select {
			case <-ctx.Done():
				return ctx.Err()
			case msgCh <- msg:
			}

			// Close stdin after first result if we kept it open for callbacks
			if _, isResult := msg.(*ResultMessage); isResult && hasCallbacks {
				_ = transport.EndInput()
			}
		}
	}
}
