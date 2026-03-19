package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

// Client provides bidirectional, interactive conversations with Claude Code.
//
// It supports streaming messages, sending follow-up prompts, interrupts,
// and session management. For simple one-shot queries, use the Query function instead.
type Client struct {
	opts      *ClaudeAgentOptions
	transport Transport

	ctrl          *controlHandler
	rawMsgCh      chan json.RawMessage
	readerErrCh   chan error
	sdkMCPServers map[string]*MCPSdkServerConfig

	mu        sync.Mutex
	connected bool
	closed    bool
}

// NewClient creates a new interactive Client with the given options.
// Call Connect to start the session.
func NewClient(opts *ClaudeAgentOptions) *Client {
	if opts == nil {
		opts = &ClaudeAgentOptions{}
	}
	return &Client{
		opts: opts,
	}
}

// NewClientWithTransport creates a new Client with a custom transport.
func NewClientWithTransport(opts *ClaudeAgentOptions, transport Transport) *Client {
	if opts == nil {
		opts = &ClaudeAgentOptions{}
	}
	return &Client{
		opts:      opts,
		transport: transport,
	}
}

// Connect starts the client session, optionally with an initial prompt.
// Pass an empty string to connect without sending a prompt.
func (c *Client) Connect(ctx context.Context, prompt string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.connected {
		return fmt.Errorf("client is already connected")
	}

	// Create transport if not provided
	if c.transport == nil {
		c.transport = NewSubprocessCLITransport(c.opts)
	}

	// Connect transport
	if err := c.transport.Connect(ctx); err != nil {
		return fmt.Errorf("failed to connect transport: %w", err)
	}

	// Extract SDK MCP servers
	c.sdkMCPServers = make(map[string]*MCPSdkServerConfig)
	for name, config := range c.opts.MCPServers {
		if sdkConfig, ok := config.(*MCPSdkServerConfig); ok {
			c.sdkMCPServers[name] = sdkConfig
		}
	}

	// Create control handler
	c.ctrl = newControlHandler(c.transport, c.opts, c.sdkMCPServers)

	// Start background message reader
	c.rawMsgCh = make(chan json.RawMessage, 100)
	c.readerErrCh = make(chan error, 1)

	go func() {
		if err := c.ctrl.readMessages(ctx, c.rawMsgCh); err != nil {
			c.readerErrCh <- err
		}
		close(c.readerErrCh)
		close(c.rawMsgCh)
	}()

	// Initialize control protocol
	if err := c.ctrl.initialize(ctx); err != nil {
		c.transport.Close()
		return fmt.Errorf("failed to initialize: %w", err)
	}

	c.connected = true

	// Send initial prompt if provided
	if prompt != "" {
		if err := c.sendUserMessage(ctx, prompt); err != nil {
			return fmt.Errorf("failed to send initial prompt: %w", err)
		}
	}

	return nil
}

// Query sends a new prompt/message to the running session.
func (c *Client) Query(ctx context.Context, prompt string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("client is not connected; call Connect first")
	}
	c.mu.Unlock()

	return c.sendUserMessage(ctx, prompt)
}

func (c *Client) sendUserMessage(ctx context.Context, prompt string) error {
	message := map[string]any{
		"type":               "user",
		"message":            map[string]any{"role": "user", "content": prompt},
		"parent_tool_use_id": nil,
		"session_id":         "default",
	}
	data, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}
	return c.transport.Write(ctx, append(data, '\n'))
}

// Messages returns a channel that receives all messages from Claude for
// the lifetime of the connection. The channel is closed when the connection ends.
func (c *Client) Messages(ctx context.Context) <-chan Message {
	msgCh := make(chan Message, 64)

	go func() {
		defer close(msgCh)
		for {
			select {
			case <-ctx.Done():
				return
			case raw, ok := <-c.rawMsgCh:
				if !ok {
					return
				}
				msg, err := ParseMessageFromJSON(raw)
				if err != nil || msg == nil {
					continue
				}
				select {
				case <-ctx.Done():
					return
				case msgCh <- msg:
				}
			}
		}
	}()

	return msgCh
}

// Response returns a channel that receives messages until a ResultMessage
// is received (inclusive). This is a convenience method for single-response workflows.
func (c *Client) Response(ctx context.Context) <-chan Message {
	msgCh := make(chan Message, 64)

	go func() {
		defer close(msgCh)
		for {
			select {
			case <-ctx.Done():
				return
			case raw, ok := <-c.rawMsgCh:
				if !ok {
					return
				}
				msg, err := ParseMessageFromJSON(raw)
				if err != nil || msg == nil {
					continue
				}
				select {
				case <-ctx.Done():
					return
				case msgCh <- msg:
				}
				if _, isResult := msg.(*ResultMessage); isResult {
					return
				}
			}
		}
	}()

	return msgCh
}

// Interrupt sends an interrupt signal to the running session.
func (c *Client) Interrupt(ctx context.Context) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("client is not connected")
	}
	c.mu.Unlock()

	_, err := c.ctrl.sendControlRequest(ctx, map[string]any{
		"subtype": "interrupt",
	})
	return err
}

// SetPermissionMode changes the permission mode mid-session.
// Valid modes: "default", "acceptEdits", "plan", "bypassPermissions".
func (c *Client) SetPermissionMode(ctx context.Context, mode string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("client is not connected")
	}
	c.mu.Unlock()

	_, err := c.ctrl.sendControlRequest(ctx, map[string]any{
		"subtype": "set_permission_mode",
		"mode":    mode,
	})
	return err
}

// SetModel changes the model mid-session.
func (c *Client) SetModel(ctx context.Context, model string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("client is not connected")
	}
	c.mu.Unlock()

	_, err := c.ctrl.sendControlRequest(ctx, map[string]any{
		"subtype": "set_model",
		"model":   model,
	})
	return err
}

// RewindFiles rewinds tracked files to their state at a specific user message.
// Requires EnableFileCheckpointing to be true in the options.
func (c *Client) RewindFiles(ctx context.Context, userMessageID string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("client is not connected")
	}
	c.mu.Unlock()

	_, err := c.ctrl.sendControlRequest(ctx, map[string]any{
		"subtype":         "rewind_files",
		"user_message_id": userMessageID,
	})
	return err
}

// GetMCPStatus returns the current MCP server connection status.
func (c *Client) GetMCPStatus(ctx context.Context) (*MCPStatusResponse, error) {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return nil, fmt.Errorf("client is not connected")
	}
	c.mu.Unlock()

	resp, err := c.ctrl.sendControlRequest(ctx, map[string]any{
		"subtype": "mcp_status",
	})
	if err != nil {
		return nil, err
	}

	var status MCPStatusResponse
	if err := json.Unmarshal(resp, &status); err != nil {
		return nil, fmt.Errorf("failed to parse MCP status response: %w", err)
	}
	return &status, nil
}

// ReconnectMCPServer reconnects a disconnected or failed MCP server.
func (c *Client) ReconnectMCPServer(ctx context.Context, serverName string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("client is not connected")
	}
	c.mu.Unlock()

	_, err := c.ctrl.sendControlRequest(ctx, map[string]any{
		"subtype":    "mcp_reconnect",
		"serverName": serverName,
	})
	return err
}

// ToggleMCPServer enables or disables an MCP server.
func (c *Client) ToggleMCPServer(ctx context.Context, serverName string, enabled bool) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("client is not connected")
	}
	c.mu.Unlock()

	_, err := c.ctrl.sendControlRequest(ctx, map[string]any{
		"subtype":    "mcp_toggle",
		"serverName": serverName,
		"enabled":    enabled,
	})
	return err
}

// StopTask stops a running task.
func (c *Client) StopTask(ctx context.Context, taskID string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("client is not connected")
	}
	c.mu.Unlock()

	_, err := c.ctrl.sendControlRequest(ctx, map[string]any{
		"subtype": "stop_task",
		"task_id": taskID,
	})
	return err
}

// GetServerInfo returns server initialization info including available commands
// and output styles.
func (c *Client) GetServerInfo(_ context.Context) (json.RawMessage, error) {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return nil, fmt.Errorf("client is not connected")
	}
	c.mu.Unlock()

	return c.ctrl.getInitializationResult(), nil
}

// Disconnect cleanly shuts down the client connection.
func (c *Client) Disconnect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.connected {
		return nil
	}

	c.connected = false
	c.closed = true

	if c.transport != nil {
		return c.transport.Close()
	}
	return nil
}

// Close implements io.Closer.
func (c *Client) Close() error {
	return c.Disconnect()
}

// Ensure Client implements io.Closer.
var _ io.Closer = (*Client)(nil)

// --- Control protocol handler ---

// controlHandler manages the bidirectional control protocol between the SDK and the CLI.
type controlHandler struct {
	transport     Transport
	opts          *ClaudeAgentOptions
	sdkMCPServers map[string]*MCPSdkServerConfig

	requestCounter atomic.Int64
	pendingMu      sync.Mutex
	pending        map[string]chan controlResult

	hookCallbacks  map[string]HookCallback
	nextCallbackID atomic.Int64

	initResultMu sync.RWMutex
	initResult   json.RawMessage

	firstResultOnce sync.Once
	firstResultCh   chan struct{}
}

type controlResult struct {
	response json.RawMessage
	err      error
}

func newControlHandler(transport Transport, opts *ClaudeAgentOptions, sdkMCPServers map[string]*MCPSdkServerConfig) *controlHandler {
	return &controlHandler{
		transport:     transport,
		opts:          opts,
		sdkMCPServers: sdkMCPServers,
		pending:       make(map[string]chan controlResult),
		hookCallbacks: make(map[string]HookCallback),
		firstResultCh: make(chan struct{}),
	}
}

func (h *controlHandler) initialize(ctx context.Context) error {
	// Build hooks configuration
	var hooksConfig map[string]any
	if len(h.opts.Hooks) > 0 {
		hooksConfig = make(map[string]any)
		for event, matchers := range h.opts.Hooks {
			var matcherConfigs []map[string]any
			for _, matcher := range matchers {
				var callbackIDs []string
				for _, cb := range matcher.Callbacks {
					callbackID := fmt.Sprintf("hook_%d", h.nextCallbackID.Add(1)-1)
					h.hookCallbacks[callbackID] = cb
					callbackIDs = append(callbackIDs, callbackID)
				}
				matcherConfig := map[string]any{
					"hookCallbackIds": callbackIDs,
				}
				if matcher.Matcher != nil {
					matcherConfig["matcher"] = *matcher.Matcher
				}
				if matcher.Timeout > 0 {
					matcherConfig["timeout"] = matcher.Timeout
				}
				matcherConfigs = append(matcherConfigs, matcherConfig)
			}
			hooksConfig[string(event)] = matcherConfigs
		}
	}

	request := map[string]any{
		"subtype": "initialize",
		"hooks":   hooksConfig,
	}

	if len(h.opts.Agents) > 0 {
		agentsMap := make(map[string]any)
		for name, def := range h.opts.Agents {
			agentData := map[string]any{
				"description": def.Description,
				"prompt":      def.Prompt,
			}
			if len(def.Tools) > 0 {
				agentData["tools"] = def.Tools
			}
			if def.Model != "" {
				agentData["model"] = def.Model
			}
			if len(def.Skills) > 0 {
				agentData["skills"] = def.Skills
			}
			if def.Memory != "" {
				agentData["memory"] = def.Memory
			}
			if len(def.MCPServers) > 0 {
				agentData["mcpServers"] = def.MCPServers
			}
			agentsMap[name] = agentData
		}
		request["agents"] = agentsMap
	}

	resp, err := h.sendControlRequest(ctx, request)
	if err != nil {
		return fmt.Errorf("initialize failed: %w", err)
	}

	h.initResultMu.Lock()
	h.initResult = resp
	h.initResultMu.Unlock()

	return nil
}

func (h *controlHandler) getInitializationResult() json.RawMessage {
	h.initResultMu.RLock()
	defer h.initResultMu.RUnlock()
	return h.initResult
}

func (h *controlHandler) sendControlRequest(ctx context.Context, request map[string]any) (json.RawMessage, error) {
	counter := h.requestCounter.Add(1)
	requestID := fmt.Sprintf("req_%d", counter)

	resultCh := make(chan controlResult, 1)
	h.pendingMu.Lock()
	h.pending[requestID] = resultCh
	h.pendingMu.Unlock()

	defer func() {
		h.pendingMu.Lock()
		delete(h.pending, requestID)
		h.pendingMu.Unlock()
	}()

	controlRequest := map[string]any{
		"type":       "control_request",
		"request_id": requestID,
		"request":    request,
	}
	data, err := json.Marshal(controlRequest)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal control request: %w", err)
	}
	if err := h.transport.Write(ctx, append(data, '\n')); err != nil {
		return nil, fmt.Errorf("failed to write control request: %w", err)
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-resultCh:
		if result.err != nil {
			return nil, result.err
		}
		return result.response, nil
	}
}

func (h *controlHandler) readMessages(ctx context.Context, msgCh chan<- json.RawMessage) error {
	rawCh, readErrCh := h.transport.ReadMessages(ctx)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case raw, ok := <-rawCh:
			if !ok {
				select {
				case err := <-readErrCh:
					return err
				default:
					return nil
				}
			}

			// Parse the raw JSON to inspect the type field
			var envelope map[string]any
			if err := json.Unmarshal(raw, &envelope); err != nil {
				continue
			}

			msgType, _ := envelope["type"].(string)

			switch msgType {
			case "control_response":
				h.handleControlResponse(envelope)
				continue
			case "control_request":
				go h.handleIncomingControlRequest(ctx, envelope)
				continue
			case "control_cancel_request":
				continue
			case "result":
				h.firstResultOnce.Do(func() {
					close(h.firstResultCh)
				})
			}

			select {
			case <-ctx.Done():
				return ctx.Err()
			case msgCh <- raw:
			}
		}
	}
}

func (h *controlHandler) handleControlResponse(msg map[string]any) {
	response, _ := msg["response"].(map[string]any)
	if response == nil {
		return
	}
	requestID, _ := response["request_id"].(string)
	if requestID == "" {
		return
	}

	h.pendingMu.Lock()
	ch, ok := h.pending[requestID]
	h.pendingMu.Unlock()
	if !ok {
		return
	}

	subtype, _ := response["subtype"].(string)
	if subtype == "error" {
		errMsg, _ := response["error"].(string)
		ch <- controlResult{err: fmt.Errorf("control request error: %s", errMsg)}
		return
	}

	// Marshal the response data to json.RawMessage
	respData := response["response"]
	data, err := json.Marshal(respData)
	if err != nil {
		ch <- controlResult{err: fmt.Errorf("failed to marshal response: %w", err)}
		return
	}
	ch <- controlResult{response: json.RawMessage(data)}
}

func (h *controlHandler) handleIncomingControlRequest(ctx context.Context, msg map[string]any) {
	requestID, _ := msg["request_id"].(string)
	requestData, _ := msg["request"].(map[string]any)
	if requestData == nil {
		return
	}

	subtype, _ := requestData["subtype"].(string)

	var responseData map[string]any
	var handleErr error

	switch subtype {
	case "can_use_tool":
		responseData, handleErr = h.handleToolPermission(ctx, requestData)
	case "hook_callback":
		responseData, handleErr = h.handleHookCallback(requestData)
	case "mcp_message":
		responseData, handleErr = h.handleMCPMessage(ctx, requestData)
	default:
		handleErr = fmt.Errorf("unsupported control request subtype: %s", subtype)
	}

	var response map[string]any
	if handleErr != nil {
		response = map[string]any{
			"type": "control_response",
			"response": map[string]any{
				"subtype":    "error",
				"request_id": requestID,
				"error":      handleErr.Error(),
			},
		}
	} else {
		response = map[string]any{
			"type": "control_response",
			"response": map[string]any{
				"subtype":    "success",
				"request_id": requestID,
				"response":   responseData,
			},
		}
	}

	data, err := json.Marshal(response)
	if err != nil {
		return
	}
	_ = h.transport.Write(ctx, append(data, '\n'))
}

func (h *controlHandler) handleToolPermission(_ context.Context, request map[string]any) (map[string]any, error) {
	if h.opts.CanUseTool == nil {
		return nil, fmt.Errorf("canUseTool callback is not provided")
	}

	toolName, _ := request["tool_name"].(string)
	toolInput, _ := request["input"].(map[string]any)

	inputJSON, _ := json.Marshal(toolInput)

	permCtx := ToolPermissionContext{}
	if suggestions, ok := request["permission_suggestions"].([]any); ok {
		for _, s := range suggestions {
			data, err := json.Marshal(s)
			if err == nil {
				permCtx.Suggestions = append(permCtx.Suggestions, json.RawMessage(data))
			}
		}
	}

	result, err := h.opts.CanUseTool(toolName, json.RawMessage(inputJSON), permCtx)
	if err != nil {
		return nil, fmt.Errorf("tool permission callback error: %w", err)
	}

	if result == nil {
		return nil, fmt.Errorf("tool permission callback returned nil result")
	}

	if result.Allow != nil {
		resp := map[string]any{
			"behavior": "allow",
		}
		if result.Allow.UpdatedInput != nil {
			resp["updatedInput"] = json.RawMessage(result.Allow.UpdatedInput)
		} else {
			resp["updatedInput"] = toolInput
		}
		if result.Allow.UpdatedPermissions != nil {
			resp["updatedPermissions"] = result.Allow.UpdatedPermissions
		}
		return resp, nil
	}

	if result.Deny != nil {
		resp := map[string]any{
			"behavior": "deny",
			"message":  result.Deny.Message,
		}
		if result.Deny.Interrupt {
			resp["interrupt"] = true
		}
		return resp, nil
	}

	return nil, fmt.Errorf("permission result has neither Allow nor Deny set")
}

func (h *controlHandler) handleHookCallback(request map[string]any) (map[string]any, error) {
	callbackID, _ := request["callback_id"].(string)
	callback, ok := h.hookCallbacks[callbackID]
	if !ok {
		return nil, fmt.Errorf("no hook callback found for ID: %s", callbackID)
	}

	inputData, _ := request["input"].(map[string]any)
	toolUseID, _ := request["tool_use_id"].(string)

	output, err := callback(inputData, toolUseID)
	if err != nil {
		return nil, fmt.Errorf("hook callback error: %w", err)
	}

	return output, nil
}

func (h *controlHandler) handleMCPMessage(ctx context.Context, request map[string]any) (map[string]any, error) {
	serverName, _ := request["server_name"].(string)
	mcpMessage, _ := request["message"].(map[string]any)

	if serverName == "" || mcpMessage == nil {
		return nil, fmt.Errorf("missing server_name or message for MCP request")
	}

	server, ok := h.sdkMCPServers[serverName]
	if !ok {
		return map[string]any{
			"mcp_response": map[string]any{
				"jsonrpc": "2.0",
				"id":      mcpMessage["id"],
				"error": map[string]any{
					"code":    -32601,
					"message": fmt.Sprintf("Server '%s' not found", serverName),
				},
			},
		}, nil
	}

	mcpResponse, err := handleSDKMCPRequest(ctx, server, mcpMessage)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"mcp_response": mcpResponse,
	}, nil
}
