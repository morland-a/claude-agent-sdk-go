package claude

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
)

// mockTransport simulates a Transport for testing without an actual CLI process.
type mockTransport struct {
	mu          sync.Mutex
	messages    []json.RawMessage
	written     [][]byte
	ready       bool
	closed      bool
	connected   bool
	pos         int
	inputEnded  bool
}

func newMockTransport(messages ...json.RawMessage) *mockTransport {
	return &mockTransport{
		messages: messages,
	}
}

func (m *mockTransport) Connect(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ready = true
	m.connected = true
	return nil
}

func (m *mockTransport) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ready = false
	m.closed = true
	return nil
}

func (m *mockTransport) Write(ctx context.Context, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.written = append(m.written, append([]byte(nil), data...))
	return nil
}

func (m *mockTransport) EndInput() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.inputEnded = true
	return nil
}

func (m *mockTransport) IsReady() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ready
}

func (m *mockTransport) ReadMessages(ctx context.Context) (<-chan json.RawMessage, <-chan error) {
	msgCh := make(chan json.RawMessage, len(m.messages)+1)
	errCh := make(chan error, 1)

	go func() {
		defer close(msgCh)
		defer close(errCh)

		m.mu.Lock()
		msgs := make([]json.RawMessage, len(m.messages))
		copy(msgs, m.messages)
		m.mu.Unlock()

		for _, msg := range msgs {
			select {
			case <-ctx.Done():
				return
			case msgCh <- msg:
			}
		}
	}()

	return msgCh, errCh
}

func (m *mockTransport) getWritten() [][]byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([][]byte, len(m.written))
	copy(result, m.written)
	return result
}

func (m *mockTransport) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

func TestNewClientCreation(t *testing.T) {
	// Test with nil options (should use defaults)
	client := NewClient(nil)
	if client == nil {
		t.Fatal("expected non-nil client")
	}

	// Test with explicit options
	opts := &ClaudeAgentOptions{
		Model: "claude-sonnet-4-5",
	}
	client = NewClient(opts)
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestNewClientWithOptions(t *testing.T) {
	sp := "Be helpful"
	maxTurns := 5
	opts := &ClaudeAgentOptions{
		SystemPrompt: &sp,
		MaxTurns:     &maxTurns,
		AllowedTools: []string{"Read", "Write"},
	}

	client := NewClient(opts)
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestNewClientWithTransport(t *testing.T) {
	transport := newMockTransport()
	client := NewClientWithTransport(nil, transport)
	if client == nil {
		t.Fatal("expected non-nil client")
	}
}

func TestClientQueryNotConnected(t *testing.T) {
	client := NewClient(nil)
	err := client.Query(context.Background(), "hello")
	if err == nil {
		t.Fatal("expected error when querying without connecting")
	}
}

func TestClientInterruptNotConnected(t *testing.T) {
	client := NewClient(nil)
	err := client.Interrupt(context.Background())
	if err == nil {
		t.Fatal("expected error when interrupting without connecting")
	}
}

func TestClientDisconnectWhenNotConnected(t *testing.T) {
	client := NewClient(nil)
	err := client.Disconnect()
	if err != nil {
		t.Fatalf("disconnect on unconnected client should not error, got: %v", err)
	}
}

func TestClientCloseImplementsIOCloser(t *testing.T) {
	client := NewClient(nil)
	// Verify it compiles - Close() error satisfies io.Closer
	err := client.Close()
	if err != nil {
		t.Fatalf("close on unconnected client should not error, got: %v", err)
	}
}

func TestMCPToolCreation(t *testing.T) {
	tool := NewMCPTool("test", "A test tool", map[string]any{
		"type":       "object",
		"properties": map[string]any{},
	}, func(ctx context.Context, input json.RawMessage) (string, error) {
		return "result", nil
	})

	if tool.Name != "test" {
		t.Errorf("expected name 'test', got %s", tool.Name)
	}
	if tool.Description != "A test tool" {
		t.Errorf("expected description 'A test tool', got %s", tool.Description)
	}
	if tool.Handler == nil {
		t.Fatal("expected non-nil handler")
	}

	// Test the handler
	result, err := tool.Handler(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("handler error: %v", err)
	}
	if result != "result" {
		t.Errorf("expected 'result', got %s", result)
	}
}

func TestMCPToolNilSchema(t *testing.T) {
	tool := NewMCPTool("test", "desc", nil, func(ctx context.Context, input json.RawMessage) (string, error) {
		return "", nil
	})
	if tool.InputSchema == nil {
		t.Fatal("expected non-nil InputSchema even with nil input")
	}
}

func TestCreateSDKMCPServer(t *testing.T) {
	tool1 := NewMCPTool("add", "Add numbers", nil, func(ctx context.Context, input json.RawMessage) (string, error) {
		return "3", nil
	})
	tool2 := NewMCPTool("sub", "Subtract numbers", nil, func(ctx context.Context, input json.RawMessage) (string, error) {
		return "1", nil
	})

	server := CreateSDKMCPServer("calc", "1.0.0", tool1, tool2)

	if server.Name != "calc" {
		t.Errorf("expected name 'calc', got %s", server.Name)
	}
	if server.Version != "1.0.0" {
		t.Errorf("expected version '1.0.0', got %s", server.Version)
	}
	if server.Type != "sdk" {
		t.Errorf("expected type 'sdk', got %s", server.Type)
	}
	if len(server.Tools) != 2 {
		t.Errorf("expected 2 tools, got %d", len(server.Tools))
	}
	if server.mcpServerType() != "sdk" {
		t.Errorf("expected mcpServerType 'sdk', got %s", server.mcpServerType())
	}
}

func TestCreateSDKMCPServerDefaultVersion(t *testing.T) {
	server := CreateSDKMCPServer("test", "", nil)
	if server.Version != "1.0.0" {
		t.Errorf("expected default version '1.0.0', got %s", server.Version)
	}
}

func TestHandleSDKMCPRequestInitialize(t *testing.T) {
	server := CreateSDKMCPServer("test", "1.0.0")
	resp, err := handleSDKMCPRequest(context.Background(), server, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	result, _ := resp["result"].(map[string]any)
	serverInfo, _ := result["serverInfo"].(map[string]any)
	if serverInfo["name"] != "test" {
		t.Errorf("expected server name 'test', got %v", serverInfo["name"])
	}
}

func TestHandleSDKMCPRequestToolsList(t *testing.T) {
	tool := NewMCPTool("greet", "Greet someone", map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	}, func(ctx context.Context, input json.RawMessage) (string, error) {
		return "Hello!", nil
	})

	server := CreateSDKMCPServer("test", "1.0.0", tool)
	resp, err := handleSDKMCPRequest(context.Background(), server, map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	result, _ := resp["result"].(map[string]any)
	tools, _ := result["tools"].([]map[string]any)
	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}
	if tools[0]["name"] != "greet" {
		t.Errorf("expected tool name 'greet', got %v", tools[0]["name"])
	}
}

func TestHandleSDKMCPRequestToolsCall(t *testing.T) {
	tool := NewMCPTool("add", "Add numbers", map[string]any{
		"type": "object",
		"properties": map[string]any{
			"a": map[string]any{"type": "number"},
			"b": map[string]any{"type": "number"},
		},
	}, func(ctx context.Context, input json.RawMessage) (string, error) {
		var p struct {
			A float64 `json:"a"`
			B float64 `json:"b"`
		}
		json.Unmarshal(input, &p)
		return "5", nil
	})

	server := CreateSDKMCPServer("calc", "1.0.0", tool)
	resp, err := handleSDKMCPRequest(context.Background(), server, map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "add",
			"arguments": map[string]any{"a": 2.0, "b": 3.0},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	result, _ := resp["result"].(map[string]any)
	content, _ := result["content"].([]map[string]any)
	if len(content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(content))
	}
	if content[0]["text"] != "5" {
		t.Errorf("expected text '5', got %v", content[0]["text"])
	}
}

func TestHandleSDKMCPRequestToolNotFound(t *testing.T) {
	server := CreateSDKMCPServer("test", "1.0.0")
	resp, err := handleSDKMCPRequest(context.Background(), server, map[string]any{
		"jsonrpc": "2.0",
		"id":      4,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "nonexistent",
			"arguments": map[string]any{},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	errResp, _ := resp["error"].(map[string]any)
	if errResp == nil {
		t.Fatal("expected error response for unknown tool")
	}
}

func TestHandleSDKMCPRequestUnknownMethod(t *testing.T) {
	server := CreateSDKMCPServer("test", "1.0.0")
	resp, err := handleSDKMCPRequest(context.Background(), server, map[string]any{
		"jsonrpc": "2.0",
		"id":      5,
		"method":  "unknown/method",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	errResp, _ := resp["error"].(map[string]any)
	if errResp == nil {
		t.Fatal("expected error response for unknown method")
	}
}
