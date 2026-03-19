package claudeagentsdk_test

import (
	"testing"

	sdk "github.com/anthropics/claude-agent-sdk-go"
)

func TestParseMessage_UnknownType_ReturnsNil(t *testing.T) {
	data := map[string]any{"type": "future_unknown_type"}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("expected no error for unknown type, got: %v", err)
	}
	if msg != nil {
		t.Fatalf("expected nil for unknown type, got: %T", msg)
	}
}

func TestParseMessage_MissingType_ReturnsError(t *testing.T) {
	data := map[string]any{"content": "hello"}
	_, err := sdk.ParseMessage(data)
	if err == nil {
		t.Fatal("expected error for missing type, got nil")
	}
}

func TestParseMessage_NilData_ReturnsError(t *testing.T) {
	_, err := sdk.ParseMessage(nil)
	if err == nil {
		t.Fatal("expected error for nil data, got nil")
	}
}

func TestParseMessage_UserMessage_StringContent(t *testing.T) {
	data := map[string]any{
		"type": "user",
		"uuid": "test-uuid",
		"message": map[string]any{
			"role":    "user",
			"content": "Hello, world!",
		},
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	userMsg, ok := msg.(sdk.UserMessage)
	if !ok {
		t.Fatalf("expected UserMessage, got %T", msg)
	}
	content, ok := userMsg.Content.(string)
	if !ok {
		t.Fatalf("expected string content, got %T", userMsg.Content)
	}
	if content != "Hello, world!" {
		t.Errorf("expected 'Hello, world!', got %q", content)
	}
	if userMsg.UUID != "test-uuid" {
		t.Errorf("expected UUID 'test-uuid', got %q", userMsg.UUID)
	}
}

func TestParseMessage_UserMessage_BlockContent(t *testing.T) {
	data := map[string]any{
		"type": "user",
		"message": map[string]any{
			"role": "user",
			"content": []any{
				map[string]any{"type": "text", "text": "What files are here?"},
				map[string]any{
					"type":        "tool_result",
					"tool_use_id": "toolu_01",
					"content":     "file1.go\nfile2.go",
				},
			},
		},
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	userMsg, ok := msg.(sdk.UserMessage)
	if !ok {
		t.Fatalf("expected UserMessage, got %T", msg)
	}
	blocks, ok := userMsg.Content.([]sdk.ContentBlock)
	if !ok {
		t.Fatalf("expected []ContentBlock, got %T", userMsg.Content)
	}
	if len(blocks) != 2 {
		t.Fatalf("expected 2 blocks, got %d", len(blocks))
	}
	textBlock, ok := blocks[0].(sdk.TextBlock)
	if !ok {
		t.Fatalf("expected TextBlock, got %T", blocks[0])
	}
	if textBlock.Text != "What files are here?" {
		t.Errorf("unexpected text: %q", textBlock.Text)
	}
}

func TestParseMessage_AssistantMessage(t *testing.T) {
	data := map[string]any{
		"type": "assistant",
		"message": map[string]any{
			"role":  "assistant",
			"model": "claude-opus-4-5",
			"content": []any{
				map[string]any{"type": "text", "text": "The answer is 42."},
			},
			"usage": map[string]any{
				"input_tokens":  float64(10),
				"output_tokens": float64(5),
			},
		},
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	aMsg, ok := msg.(sdk.AssistantMessage)
	if !ok {
		t.Fatalf("expected AssistantMessage, got %T", msg)
	}
	if aMsg.Model != "claude-opus-4-5" {
		t.Errorf("expected model 'claude-opus-4-5', got %q", aMsg.Model)
	}
	if len(aMsg.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(aMsg.Content))
	}
	tb, ok := aMsg.Content[0].(sdk.TextBlock)
	if !ok {
		t.Fatalf("expected TextBlock, got %T", aMsg.Content[0])
	}
	if tb.Text != "The answer is 42." {
		t.Errorf("unexpected text: %q", tb.Text)
	}
	if aMsg.Usage == nil {
		t.Error("expected usage to be set")
	}
}

func TestParseMessage_AssistantMessage_ThinkingBlock(t *testing.T) {
	data := map[string]any{
		"type": "assistant",
		"message": map[string]any{
			"role":  "assistant",
			"model": "claude-opus-4-5",
			"content": []any{
				map[string]any{
					"type":      "thinking",
					"thinking":  "Let me think about this...",
					"signature": "sig123",
				},
				map[string]any{"type": "text", "text": "The answer is 42."},
			},
		},
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	aMsg := msg.(sdk.AssistantMessage)
	if len(aMsg.Content) != 2 {
		t.Fatalf("expected 2 blocks, got %d", len(aMsg.Content))
	}
	tb, ok := aMsg.Content[0].(sdk.ThinkingBlock)
	if !ok {
		t.Fatalf("expected ThinkingBlock, got %T", aMsg.Content[0])
	}
	if tb.Thinking != "Let me think about this..." {
		t.Errorf("unexpected thinking: %q", tb.Thinking)
	}
	if tb.Signature != "sig123" {
		t.Errorf("unexpected signature: %q", tb.Signature)
	}
}

func TestParseMessage_AssistantMessage_ToolUseBlock(t *testing.T) {
	data := map[string]any{
		"type": "assistant",
		"message": map[string]any{
			"role":  "assistant",
			"model": "claude-opus-4-5",
			"content": []any{
				map[string]any{
					"type":  "tool_use",
					"id":    "toolu_01",
					"name":  "Read",
					"input": map[string]any{"file_path": "/etc/hosts"},
				},
			},
		},
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	aMsg := msg.(sdk.AssistantMessage)
	tu, ok := aMsg.Content[0].(sdk.ToolUseBlock)
	if !ok {
		t.Fatalf("expected ToolUseBlock, got %T", aMsg.Content[0])
	}
	if tu.ID != "toolu_01" {
		t.Errorf("unexpected ID: %q", tu.ID)
	}
	if tu.Name != "Read" {
		t.Errorf("unexpected Name: %q", tu.Name)
	}
	if tu.Input["file_path"] != "/etc/hosts" {
		t.Errorf("unexpected input: %v", tu.Input)
	}
}

func TestParseMessage_ResultMessage(t *testing.T) {
	cost := 0.0042
	_ = cost
	data := map[string]any{
		"type":            "result",
		"subtype":         "success",
		"duration_ms":     float64(1234),
		"duration_api_ms": float64(1000),
		"is_error":        false,
		"num_turns":       float64(3),
		"session_id":      "sess-001",
		"stop_reason":     "end_turn",
		"total_cost_usd":  0.0042,
		"result":          "Task completed",
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rMsg, ok := msg.(sdk.ResultMessage)
	if !ok {
		t.Fatalf("expected ResultMessage, got %T", msg)
	}
	if rMsg.DurationMs != 1234 {
		t.Errorf("expected DurationMs=1234, got %d", rMsg.DurationMs)
	}
	if rMsg.NumTurns != 3 {
		t.Errorf("expected NumTurns=3, got %d", rMsg.NumTurns)
	}
	if rMsg.SessionID != "sess-001" {
		t.Errorf("expected SessionID='sess-001', got %q", rMsg.SessionID)
	}
	if rMsg.TotalCostUSD == nil || *rMsg.TotalCostUSD != 0.0042 {
		t.Errorf("expected TotalCostUSD=0.0042, got %v", rMsg.TotalCostUSD)
	}
	if rMsg.IsError {
		t.Error("expected IsError=false")
	}
}

func TestParseMessage_SystemMessage_Generic(t *testing.T) {
	data := map[string]any{
		"type":    "system",
		"subtype": "init",
		"data":    "some_value",
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	sMsg, ok := msg.(sdk.SystemMessage)
	if !ok {
		t.Fatalf("expected SystemMessage, got %T", msg)
	}
	if sMsg.Subtype != "init" {
		t.Errorf("expected subtype 'init', got %q", sMsg.Subtype)
	}
}

func TestParseMessage_TaskStartedMessage(t *testing.T) {
	data := map[string]any{
		"type":        "system",
		"subtype":     "task_started",
		"task_id":     "task-123",
		"description": "Analyzing code",
		"uuid":        "uuid-456",
		"session_id":  "sess-789",
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tsMsg, ok := msg.(*sdk.TaskStartedMessage)
	if !ok {
		t.Fatalf("expected *TaskStartedMessage, got %T", msg)
	}
	if tsMsg.TaskID != "task-123" {
		t.Errorf("unexpected TaskID: %q", tsMsg.TaskID)
	}
	if tsMsg.Description != "Analyzing code" {
		t.Errorf("unexpected Description: %q", tsMsg.Description)
	}
	// It must also satisfy SystemMessage interface (subtype set)
	if tsMsg.Subtype != "task_started" {
		t.Errorf("unexpected Subtype: %q", tsMsg.Subtype)
	}
}

func TestParseMessage_TaskNotificationMessage(t *testing.T) {
	data := map[string]any{
		"type":        "system",
		"subtype":     "task_notification",
		"task_id":     "task-123",
		"status":      "completed",
		"output_file": "/tmp/output.txt",
		"summary":     "Done!",
		"uuid":        "uuid-456",
		"session_id":  "sess-789",
		"usage": map[string]any{
			"total_tokens": float64(100),
			"tool_uses":    float64(3),
			"duration_ms":  float64(5000),
		},
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tnMsg, ok := msg.(*sdk.TaskNotificationMessage)
	if !ok {
		t.Fatalf("expected *TaskNotificationMessage, got %T", msg)
	}
	if tnMsg.Status != "completed" {
		t.Errorf("unexpected Status: %q", tnMsg.Status)
	}
	if tnMsg.Usage == nil {
		t.Fatal("expected usage to be set")
	}
	if tnMsg.Usage.TotalTokens != 100 {
		t.Errorf("unexpected TotalTokens: %d", tnMsg.Usage.TotalTokens)
	}
}

func TestParseMessage_RateLimitEvent(t *testing.T) {
	data := map[string]any{
		"type":       "rate_limit_event",
		"uuid":       "uuid-rl",
		"session_id": "sess-rl",
		"rate_limit_info": map[string]any{
			"status":        "allowed_warning",
			"rateLimitType": "seven_day",
			"utilization":   0.85,
			"resetsAt":      float64(1700000000),
		},
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	rlMsg, ok := msg.(sdk.RateLimitEvent)
	if !ok {
		t.Fatalf("expected RateLimitEvent, got %T", msg)
	}
	if rlMsg.RateLimitInfo.Status != "allowed_warning" {
		t.Errorf("unexpected Status: %q", rlMsg.RateLimitInfo.Status)
	}
	if rlMsg.RateLimitInfo.RateLimitType != "seven_day" {
		t.Errorf("unexpected RateLimitType: %q", rlMsg.RateLimitInfo.RateLimitType)
	}
	if rlMsg.RateLimitInfo.Utilization == nil || *rlMsg.RateLimitInfo.Utilization != 0.85 {
		t.Errorf("unexpected Utilization: %v", rlMsg.RateLimitInfo.Utilization)
	}
	if rlMsg.RateLimitInfo.ResetsAt == nil || *rlMsg.RateLimitInfo.ResetsAt != 1700000000 {
		t.Errorf("unexpected ResetsAt: %v", rlMsg.RateLimitInfo.ResetsAt)
	}
}

func TestParseMessage_StreamEvent(t *testing.T) {
	data := map[string]any{
		"type":       "stream_event",
		"uuid":       "uuid-se",
		"session_id": "sess-se",
		"event": map[string]any{
			"type": "content_block_delta",
		},
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	seMsg, ok := msg.(sdk.StreamEvent)
	if !ok {
		t.Fatalf("expected StreamEvent, got %T", msg)
	}
	if seMsg.UUID != "uuid-se" {
		t.Errorf("unexpected UUID: %q", seMsg.UUID)
	}
	if seMsg.Event["type"] != "content_block_delta" {
		t.Errorf("unexpected event: %v", seMsg.Event)
	}
}

func TestParseMessage_ToolResultBlock_IsError(t *testing.T) {
	isErr := true
	_ = isErr
	data := map[string]any{
		"type": "user",
		"message": map[string]any{
			"role": "user",
			"content": []any{
				map[string]any{
					"type":        "tool_result",
					"tool_use_id": "toolu_01",
					"content":     "error: file not found",
					"is_error":    true,
				},
			},
		},
	}
	msg, err := sdk.ParseMessage(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	userMsg := msg.(sdk.UserMessage)
	blocks := userMsg.Content.([]sdk.ContentBlock)
	tr := blocks[0].(sdk.ToolResultBlock)
	if tr.IsError == nil || !*tr.IsError {
		t.Errorf("expected IsError=true, got %v", tr.IsError)
	}
}
