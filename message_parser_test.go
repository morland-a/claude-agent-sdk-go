package claude

import (
	"testing"
)

// These tests verify the ParseMessage function and its helper functions.
// They test against the types defined in types.go.

func TestParseMessageNil(t *testing.T) {
	_, err := ParseMessage(nil)
	if err == nil {
		t.Fatal("expected error for nil input")
	}
}

func TestParseMessageMissingType(t *testing.T) {
	_, err := ParseMessage(map[string]any{"foo": "bar"})
	if err == nil {
		t.Fatal("expected error for missing type")
	}
}

func TestParseMessageUnknownType(t *testing.T) {
	msg, err := ParseMessage(map[string]any{"type": "unknown_future_type"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if msg != nil {
		t.Errorf("expected nil for unknown type, got %T", msg)
	}
}

func TestParseContentBlocksFromSlice(t *testing.T) {
	raw := []any{
		map[string]any{"type": "text", "text": "Hello"},
		map[string]any{"type": "thinking", "thinking": "Hmm...", "signature": "sig-1"},
		map[string]any{
			"type":  "tool_use",
			"id":    "tu-1",
			"name":  "Bash",
			"input": map[string]any{"command": "ls"},
		},
		map[string]any{
			"type":        "tool_result",
			"tool_use_id": "tu-1",
			"content":     "output",
			"is_error":    true,
		},
	}

	blocks, err := parseContentBlocksFromSlice(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(blocks) != 4 {
		t.Fatalf("expected 4 blocks, got %d", len(blocks))
	}

	// TextBlock - value receiver, stored as pointer from parser
	tb, ok := blocks[0].(*TextBlock)
	if !ok {
		t.Fatalf("block 0: expected *TextBlock, got %T", blocks[0])
	}
	if tb.Text != "Hello" {
		t.Errorf("unexpected text: %q", tb.Text)
	}

	// ThinkingBlock
	thk, ok := blocks[1].(*ThinkingBlock)
	if !ok {
		t.Fatalf("block 1: expected *ThinkingBlock, got %T", blocks[1])
	}
	if thk.Thinking != "Hmm..." {
		t.Errorf("unexpected thinking: %q", thk.Thinking)
	}
	if thk.Signature != "sig-1" {
		t.Errorf("unexpected signature: %q", thk.Signature)
	}

	// ToolUseBlock
	tu, ok := blocks[2].(*ToolUseBlock)
	if !ok {
		t.Fatalf("block 2: expected *ToolUseBlock, got %T", blocks[2])
	}
	if tu.ID != "tu-1" {
		t.Errorf("unexpected ID: %q", tu.ID)
	}
	if tu.Name != "Bash" {
		t.Errorf("unexpected Name: %q", tu.Name)
	}

	// ToolResultBlock
	tr, ok := blocks[3].(*ToolResultBlock)
	if !ok {
		t.Fatalf("block 3: expected *ToolResultBlock, got %T", blocks[3])
	}
	if tr.ToolUseID != "tu-1" {
		t.Errorf("unexpected ToolUseID: %q", tr.ToolUseID)
	}
}

func TestParseContentBlocksSkipsUnknown(t *testing.T) {
	raw := []any{
		map[string]any{"type": "text", "text": "Hello"},
		map[string]any{"type": "future_block_type", "data": "stuff"},
		map[string]any{"type": "text", "text": "World"},
	}

	blocks, err := parseContentBlocksFromSlice(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("expected 2 blocks (unknown skipped), got %d", len(blocks))
	}
}

func TestParseContentBlocksSkipsNonMapItems(t *testing.T) {
	raw := []any{
		"not a map",
		42,
		map[string]any{"type": "text", "text": "Valid"},
	}

	blocks, err := parseContentBlocksFromSlice(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(blocks) != 1 {
		t.Fatalf("expected 1 block, got %d", len(blocks))
	}
}

func TestGetString(t *testing.T) {
	m := map[string]any{"key": "value", "num": 42}
	if got := getString(m, "key"); got != "value" {
		t.Errorf("expected 'value', got %q", got)
	}
	if got := getString(m, "num"); got != "" {
		t.Errorf("expected empty string for non-string value, got %q", got)
	}
	if got := getString(m, "missing"); got != "" {
		t.Errorf("expected empty string for missing key, got %q", got)
	}
}

func TestIntFromFloat(t *testing.T) {
	if got := intFromFloat(float64(42)); got != 42 {
		t.Errorf("expected 42, got %d", got)
	}
	if got := intFromFloat("not a float"); got != 0 {
		t.Errorf("expected 0 for non-float, got %d", got)
	}
	if got := intFromFloat(nil); got != 0 {
		t.Errorf("expected 0 for nil, got %d", got)
	}
}

// TestTextBlockImplementsContentBlock verifies both value and pointer satisfy the interface.
func TestTextBlockImplementsContentBlock(t *testing.T) {
	var _ ContentBlock = TextBlock{}
	var _ ContentBlock = &TextBlock{}
}

func TestThinkingBlockImplementsContentBlock(t *testing.T) {
	var _ ContentBlock = ThinkingBlock{}
	var _ ContentBlock = &ThinkingBlock{}
}

func TestToolUseBlockImplementsContentBlock(t *testing.T) {
	var _ ContentBlock = ToolUseBlock{}
	var _ ContentBlock = &ToolUseBlock{}
}

func TestToolResultBlockImplementsContentBlock(t *testing.T) {
	var _ ContentBlock = ToolResultBlock{}
	var _ ContentBlock = &ToolResultBlock{}
}
