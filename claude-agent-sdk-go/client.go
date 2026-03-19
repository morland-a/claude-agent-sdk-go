package claudeagentsdk

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/anthropics/claude-agent-sdk-go/internal/transport"
)

// ClaudeSDKClient is a bidirectional, interactive client for conversations with Claude.
// Use it for multi-turn conversations, streaming, and interactive sessions.
// For simple one-shot queries, use the Query function instead.
//
// Example:
//
//	client := claudeagentsdk.NewClaudeSDKClient(nil)
//	ctx := context.Background()
//	if err := client.Connect(ctx, "Hello, Claude!"); err != nil {
//	    log.Fatal(err)
//	}
//	defer client.Disconnect()
//
//	for msg := range client.ReceiveResponse(ctx) {
//	    // handle messages until ResultMessage
//	}
type ClaudeSDKClient struct {
	options   *ClaudeAgentOptions
	transport transport.Transport
	msgCh     <-chan map[string]any
	errCh     <-chan error
	cancelFn  context.CancelFunc
	ctx       context.Context

	mu          sync.Mutex
	connected   bool
	requestIDCt atomic.Int64
}

// NewClaudeSDKClient creates a new client with optional options.
func NewClaudeSDKClient(options *ClaudeAgentOptions) *ClaudeSDKClient {
	if options == nil {
		options = &ClaudeAgentOptions{}
	}
	return &ClaudeSDKClient{
		options: options,
	}
}

// Connect establishes a connection and optionally sends an initial prompt.
// If prompt is empty, the connection is established but no prompt is sent yet.
func (c *ClaudeSDKClient) Connect(ctx context.Context, prompt string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.connected {
		return fmt.Errorf("already connected")
	}

	t, err := newTransport(c.options)
	if err != nil {
		return err
	}

	innerCtx, cancel := context.WithCancel(ctx)
	if err := t.Connect(innerCtx); err != nil {
		cancel()
		return err
	}

	c.transport = t
	c.cancelFn = cancel
	c.ctx = innerCtx

	msgCh, errCh := t.ReadMessages(innerCtx)
	c.msgCh = msgCh
	c.errCh = errCh
	c.connected = true

	// Send initialize control request
	if err := c.sendInitialize(); err != nil {
		cancel()
		_ = t.Close()
		c.connected = false
		return err
	}

	// Send prompt if provided
	if prompt != "" {
		if err := c.sendPrompt(prompt); err != nil {
			cancel()
			_ = t.Close()
			c.connected = false
			return err
		}
		// Close stdin if no MCP servers or hooks (simple mode)
		if !c.needsOpenStdin() {
			_ = t.EndInput()
		}
	}

	return nil
}

func (c *ClaudeSDKClient) needsOpenStdin() bool {
	// Stdin needs to remain open for multi-turn conversations, MCP servers, hooks, etc.
	return true // For ClaudeSDKClient we always keep stdin open for multi-turn use
}

func (c *ClaudeSDKClient) nextRequestID() string {
	id := c.requestIDCt.Add(1)
	return fmt.Sprintf("req-%d", id)
}

func (c *ClaudeSDKClient) sendInitialize() error {
	req := map[string]any{
		"type":       "control_request",
		"request_id": c.nextRequestID(),
		"request": map[string]any{
			"subtype": "initialize",
			"hooks":   nil,
		},
	}
	if c.options.Agents != nil {
		agents := buildAgentsDict(c.options.Agents)
		req["request"].(map[string]any)["agents"] = agents
	}
	b, _ := json.Marshal(req)
	return c.transport.Write(c.ctx, string(b)+"\n")
}

func (c *ClaudeSDKClient) sendPrompt(prompt string) error {
	msg := map[string]any{
		"type": "user",
		"message": map[string]any{
			"role":    "user",
			"content": prompt,
		},
	}
	b, _ := json.Marshal(msg)
	return c.transport.Write(c.ctx, string(b)+"\n")
}

// Query sends a new prompt in the current session.
func (c *ClaudeSDKClient) Query(ctx context.Context, prompt string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.connected {
		return fmt.Errorf("not connected; call Connect first")
	}
	return c.sendPrompt(prompt)
}

// ReceiveMessages returns a channel yielding all messages from Claude until the transport is closed.
func (c *ClaudeSDKClient) ReceiveMessages(ctx context.Context) <-chan Message {
	out := make(chan Message, 64)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case rawMsg, ok := <-c.msgCh:
				if !ok {
					return
				}
				if rawMsg["type"] == "control_response" {
					continue
				}
				msg, err := ParseMessage(rawMsg)
				if err != nil || msg == nil {
					continue
				}
				select {
				case out <- msg:
				case <-ctx.Done():
					return
				}
			case err := <-c.errCh:
				if err != nil {
					// Error from transport; close channel
					_ = err
				}
				return
			}
		}
	}()
	return out
}

// ReceiveResponse returns a channel that yields messages until (and including) a ResultMessage.
func (c *ClaudeSDKClient) ReceiveResponse(ctx context.Context) <-chan Message {
	out := make(chan Message, 64)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case rawMsg, ok := <-c.msgCh:
				if !ok {
					return
				}
				if rawMsg["type"] == "control_response" {
					continue
				}
				msg, err := ParseMessage(rawMsg)
				if err != nil || msg == nil {
					continue
				}
				select {
				case out <- msg:
				case <-ctx.Done():
					return
				}
				// Stop after result
				if _, isResult := msg.(ResultMessage); isResult {
					return
				}
			case err := <-c.errCh:
				if err != nil {
					_ = err
				}
				return
			}
		}
	}()
	return out
}

// Interrupt sends an interrupt signal to Claude.
func (c *ClaudeSDKClient) Interrupt(ctx context.Context) error {
	req := map[string]any{
		"type":       "control_request",
		"request_id": c.nextRequestID(),
		"request": map[string]any{
			"subtype": "interrupt",
		},
	}
	b, _ := json.Marshal(req)
	return c.transport.Write(ctx, string(b)+"\n")
}

// SetPermissionMode changes the permission mode.
func (c *ClaudeSDKClient) SetPermissionMode(ctx context.Context, mode PermissionMode) error {
	req := map[string]any{
		"type":       "control_request",
		"request_id": c.nextRequestID(),
		"request": map[string]any{
			"subtype": "set_permission_mode",
			"mode":    string(mode),
		},
	}
	b, _ := json.Marshal(req)
	return c.transport.Write(ctx, string(b)+"\n")
}

// SetModel changes the AI model during conversation.
func (c *ClaudeSDKClient) SetModel(ctx context.Context, model string) error {
	req := map[string]any{
		"type":       "control_request",
		"request_id": c.nextRequestID(),
		"request": map[string]any{
			"subtype": "set_model",
			"model":   model,
		},
	}
	b, _ := json.Marshal(req)
	return c.transport.Write(ctx, string(b)+"\n")
}

// RewindFiles rewinds tracked files to the state at a specific user message.
func (c *ClaudeSDKClient) RewindFiles(ctx context.Context, userMessageID string) error {
	req := map[string]any{
		"type":       "control_request",
		"request_id": c.nextRequestID(),
		"request": map[string]any{
			"subtype":         "rewind_files",
			"user_message_id": userMessageID,
		},
	}
	b, _ := json.Marshal(req)
	return c.transport.Write(ctx, string(b)+"\n")
}

// ReconnectMCPServer reconnects a failed or disconnected MCP server.
func (c *ClaudeSDKClient) ReconnectMCPServer(ctx context.Context, serverName string) error {
	req := map[string]any{
		"type":       "control_request",
		"request_id": c.nextRequestID(),
		"request": map[string]any{
			"subtype":    "mcp_reconnect",
			"serverName": serverName,
		},
	}
	b, _ := json.Marshal(req)
	return c.transport.Write(ctx, string(b)+"\n")
}

// ToggleMCPServer enables or disables an MCP server.
func (c *ClaudeSDKClient) ToggleMCPServer(ctx context.Context, serverName string, enabled bool) error {
	req := map[string]any{
		"type":       "control_request",
		"request_id": c.nextRequestID(),
		"request": map[string]any{
			"subtype":    "mcp_toggle",
			"serverName": serverName,
			"enabled":    enabled,
		},
	}
	b, _ := json.Marshal(req)
	return c.transport.Write(ctx, string(b)+"\n")
}

// StopTask stops a running task by ID.
func (c *ClaudeSDKClient) StopTask(ctx context.Context, taskID string) error {
	req := map[string]any{
		"type":       "control_request",
		"request_id": c.nextRequestID(),
		"request": map[string]any{
			"subtype": "stop_task",
			"task_id": taskID,
		},
	}
	b, _ := json.Marshal(req)
	return c.transport.Write(ctx, string(b)+"\n")
}

// Disconnect closes the connection.
func (c *ClaudeSDKClient) Disconnect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.connected {
		return nil
	}
	c.connected = false
	if c.cancelFn != nil {
		c.cancelFn()
	}
	if c.transport != nil {
		return c.transport.Close()
	}
	return nil
}

// buildAgentsDict converts agents map to wire format.
func buildAgentsDict(agents map[string]AgentDefinition) map[string]map[string]any {
	result := map[string]map[string]any{}
	for name, def := range agents {
		b, _ := json.Marshal(def)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		// Remove nil/zero values
		for k, v := range m {
			if v == nil {
				delete(m, k)
			}
		}
		result[name] = m
	}
	return result
}
