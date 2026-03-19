package claude

import (
	"encoding/json"
	"testing"
)

// TestMessageInterfaceImplementation verifies that all message types
// implement the Message interface.
func TestMessageInterfaceImplementation(t *testing.T) {
	var _ Message = &UserMessage{}
	var _ Message = &AssistantMessage{}
	var _ Message = &SystemMessage{}
	var _ Message = &ResultMessage{}
	var _ Message = &StreamEvent{}
	var _ Message = &RateLimitEvent{}
}

// TestContentBlockInterfaceImplementation verifies that all content block
// types implement the ContentBlock interface (both value and pointer receivers).
func TestContentBlockInterfaceImplementation(t *testing.T) {
	var _ ContentBlock = TextBlock{}
	var _ ContentBlock = &TextBlock{}
	var _ ContentBlock = ThinkingBlock{}
	var _ ContentBlock = &ThinkingBlock{}
	var _ ContentBlock = ToolUseBlock{}
	var _ ContentBlock = &ToolUseBlock{}
	var _ ContentBlock = ToolResultBlock{}
	var _ ContentBlock = &ToolResultBlock{}
}

func TestTextBlockFields(t *testing.T) {
	tb := TextBlock{Text: "hello world"}
	if tb.Text != "hello world" {
		t.Errorf("expected text 'hello world', got %q", tb.Text)
	}
	if tb.blockType() != "text" {
		t.Errorf("expected blockType text, got %s", tb.blockType())
	}
}

func TestThinkingBlockFields(t *testing.T) {
	tb := ThinkingBlock{
		Thinking:  "Let me think...",
		Signature: "sig-abc",
	}
	if tb.Thinking != "Let me think..." {
		t.Errorf("unexpected Thinking: %q", tb.Thinking)
	}
	if tb.Signature != "sig-abc" {
		t.Errorf("unexpected Signature: %q", tb.Signature)
	}
	if tb.blockType() != "thinking" {
		t.Errorf("expected blockType thinking, got %s", tb.blockType())
	}
}

func TestToolUseBlockFields(t *testing.T) {
	tu := ToolUseBlock{
		ID:    "tool-1",
		Name:  "Bash",
		Input: json.RawMessage(`{"command": "ls -la"}`),
	}
	if tu.ID != "tool-1" {
		t.Errorf("unexpected ID: %s", tu.ID)
	}
	if tu.Name != "Bash" {
		t.Errorf("unexpected Name: %s", tu.Name)
	}
	if tu.blockType() != "tool_use" {
		t.Errorf("expected blockType tool_use, got %s", tu.blockType())
	}
}

func TestToolResultBlockFields(t *testing.T) {
	isErr := true
	tr := ToolResultBlock{
		ToolUseID: "tool-1",
		Content:   json.RawMessage(`"output text"`),
		IsError:   &isErr,
	}
	if tr.ToolUseID != "tool-1" {
		t.Errorf("unexpected ToolUseID: %s", tr.ToolUseID)
	}
	if tr.IsError == nil || !*tr.IsError {
		t.Error("expected IsError true")
	}
	if tr.blockType() != "tool_result" {
		t.Errorf("expected blockType tool_result, got %s", tr.blockType())
	}
}

func TestUserMessageType(t *testing.T) {
	um := &UserMessage{}
	if um.messageType() != "user" {
		t.Errorf("expected messageType user, got %s", um.messageType())
	}
}

func TestAssistantMessageFields(t *testing.T) {
	am := &AssistantMessage{
		Content: []ContentBlock{
			TextBlock{Text: "hi"},
		},
		Model: "claude-sonnet-4-5",
	}
	if am.Model != "claude-sonnet-4-5" {
		t.Errorf("unexpected Model: %s", am.Model)
	}
	if len(am.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(am.Content))
	}
	if am.messageType() != "assistant" {
		t.Errorf("expected messageType assistant, got %s", am.messageType())
	}
}

func TestSystemMessageFields(t *testing.T) {
	sm := &SystemMessage{
		Subtype: "task_started",
		Data: map[string]any{
			"info": "starting",
		},
	}
	if sm.Subtype != "task_started" {
		t.Errorf("unexpected Subtype: %s", sm.Subtype)
	}
	if sm.messageType() != "system" {
		t.Errorf("expected messageType system, got %s", sm.messageType())
	}
}

func TestResultMessageFields(t *testing.T) {
	cost := 0.005
	stop := "end_turn"
	result := "done"
	rm := &ResultMessage{
		Subtype:       "success",
		DurationMS:    1500,
		DurationAPIMS: 1200,
		IsError:       false,
		NumTurns:      3,
		SessionID:     "sess-1",
		TotalCostUSD:  &cost,
		StopReason:    &stop,
		Result:        &result,
	}
	if rm.DurationMS != 1500 {
		t.Errorf("unexpected DurationMS: %d", rm.DurationMS)
	}
	if *rm.TotalCostUSD != 0.005 {
		t.Errorf("unexpected TotalCostUSD: %f", *rm.TotalCostUSD)
	}
	if rm.messageType() != "result" {
		t.Errorf("expected messageType result, got %s", rm.messageType())
	}
}

func TestStreamEventFields(t *testing.T) {
	parent := "tool-1"
	se := &StreamEvent{
		UUID:            "evt-1",
		SessionID:       "sess-1",
		Event:           map[string]any{"type": "delta"},
		ParentToolUseID: &parent,
	}
	if se.UUID != "evt-1" {
		t.Errorf("unexpected UUID: %s", se.UUID)
	}
	if se.ParentToolUseID == nil || *se.ParentToolUseID != "tool-1" {
		t.Errorf("unexpected ParentToolUseID: %v", se.ParentToolUseID)
	}
	if se.messageType() != "stream_event" {
		t.Errorf("expected messageType stream_event, got %s", se.messageType())
	}
}

func TestRateLimitEventFields(t *testing.T) {
	util := 0.9
	rle := &RateLimitEvent{
		UUID:      "rl-1",
		SessionID: "sess-1",
		RateLimitInfo: RateLimitInfo{
			Status:      RateLimitStatusAllowedWarning,
			Utilization: &util,
		},
	}
	if rle.RateLimitInfo.Status != RateLimitStatusAllowedWarning {
		t.Errorf("unexpected status: %s", rle.RateLimitInfo.Status)
	}
	if *rle.RateLimitInfo.Utilization != 0.9 {
		t.Errorf("unexpected utilization: %f", *rle.RateLimitInfo.Utilization)
	}
	if rle.messageType() != "rate_limit_event" {
		t.Errorf("expected messageType rate_limit_event, got %s", rle.messageType())
	}
}

func TestPermissionResultAllowFields(t *testing.T) {
	inputJSON, _ := json.Marshal(map[string]any{"command": "safe-cmd"})
	p := &PermissionResultAllow{
		Behavior:     "allow",
		UpdatedInput: json.RawMessage(inputJSON),
	}
	if p.Behavior != "allow" {
		t.Errorf("unexpected Behavior: %s", p.Behavior)
	}
	if p.UpdatedInput == nil {
		t.Error("expected UpdatedInput to be set")
	}
}

func TestPermissionResultUnion(t *testing.T) {
	result := &PermissionResult{
		Allow: &PermissionResultAllow{Behavior: "allow"},
	}
	if result.Allow == nil {
		t.Fatal("expected Allow to be set")
	}
	if result.Deny != nil {
		t.Error("expected Deny to be nil")
	}
}

func TestPermissionResultDenyFields(t *testing.T) {
	p := &PermissionResultDeny{
		Message:   "Not allowed",
		Interrupt: true,
	}
	if p.Message != "Not allowed" {
		t.Errorf("unexpected Message: %s", p.Message)
	}
	if !p.Interrupt {
		t.Error("expected Interrupt true")
	}
}

func TestClaudeAgentOptionsJSONRoundTrip(t *testing.T) {
	sysPrompt := "Be helpful"
	maxTurns := 5
	maxBudget := 1.5
	permMode := PermissionModeAcceptEdits
	opts := &ClaudeAgentOptions{
		SystemPrompt:   &sysPrompt,
		Model:          "claude-sonnet-4-5",
		FallbackModel:  "claude-haiku-3-5",
		AllowedTools:   []string{"Read", "Write"},
		PermissionMode: &permMode,
		MaxTurns:       &maxTurns,
		MaxBudgetUSD:   &maxBudget,
		CWD:            "/tmp/test",
	}

	data, err := json.Marshal(opts)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var decoded ClaudeAgentOptions
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if decoded.Model != opts.Model {
		t.Errorf("Model mismatch: %q vs %q", decoded.Model, opts.Model)
	}
	if decoded.CWD != opts.CWD {
		t.Errorf("CWD mismatch: %q vs %q", decoded.CWD, opts.CWD)
	}
}

func TestMCPStdioServerConfigJSON(t *testing.T) {
	cfg := MCPStdioServerConfig{
		Command: "my-server",
		Args:    []string{"--port", "8080"},
		Env:     map[string]string{"KEY": "val"},
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var decoded MCPStdioServerConfig
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if decoded.Command != "my-server" {
		t.Errorf("unexpected Command: %s", decoded.Command)
	}
	if len(decoded.Args) != 2 || decoded.Args[0] != "--port" {
		t.Errorf("unexpected Args: %v", decoded.Args)
	}
}

func TestMCPSSEServerConfigJSON(t *testing.T) {
	cfg := MCPSSEServerConfig{
		Type:    "sse",
		URL:     "https://example.com/sse",
		Headers: map[string]string{"Authorization": "Bearer token"},
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var decoded MCPSSEServerConfig
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if decoded.URL != "https://example.com/sse" {
		t.Errorf("unexpected URL: %s", decoded.URL)
	}
}

func TestMCPHTTPServerConfigJSON(t *testing.T) {
	cfg := MCPHTTPServerConfig{
		Type:    "http",
		URL:     "https://example.com/api",
		Headers: map[string]string{"X-Custom": "value"},
	}

	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var decoded MCPHTTPServerConfig
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if decoded.URL != "https://example.com/api" {
		t.Errorf("unexpected URL: %s", decoded.URL)
	}
}

func TestMCPServerConfigInterface(t *testing.T) {
	var _ MCPServerConfig = &MCPStdioServerConfig{}
	var _ MCPServerConfig = &MCPSSEServerConfig{}
	var _ MCPServerConfig = &MCPHTTPServerConfig{}
	var _ MCPServerConfig = &MCPSdkServerConfig{}
}

func TestTaskUsageFields(t *testing.T) {
	tu := TaskUsage{
		TotalTokens: 500,
		ToolUses:    3,
		DurationMS:  2000,
	}
	if tu.TotalTokens != 500 {
		t.Errorf("unexpected TotalTokens: %d", tu.TotalTokens)
	}
}

func TestHookJSONOutputMarshalAsync(t *testing.T) {
	output := HookJSONOutput{
		Async: &AsyncHookJSONOutput{Async: true},
	}
	data, err := output.MarshalJSON()
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	if string(data) == "{}" {
		t.Error("expected non-empty JSON for async output")
	}
}

func TestHookJSONOutputMarshalSync(t *testing.T) {
	cont := true
	output := HookJSONOutput{
		Sync: &SyncHookJSONOutput{Continue: &cont},
	}
	data, err := output.MarshalJSON()
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	if string(data) == "{}" {
		t.Error("expected non-empty JSON for sync output")
	}
}

func TestHookJSONOutputMarshalEmpty(t *testing.T) {
	output := HookJSONOutput{}
	data, err := output.MarshalJSON()
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	if string(data) != "{}" {
		t.Errorf("expected empty JSON, got %s", string(data))
	}
}

func TestPermissionModeConstants(t *testing.T) {
	if PermissionModeDefault != "default" {
		t.Errorf("unexpected PermissionModeDefault: %s", PermissionModeDefault)
	}
	if PermissionModeAcceptEdits != "acceptEdits" {
		t.Errorf("unexpected PermissionModeAcceptEdits: %s", PermissionModeAcceptEdits)
	}
	if PermissionModePlan != "plan" {
		t.Errorf("unexpected PermissionModePlan: %s", PermissionModePlan)
	}
	if PermissionModeBypassPermissions != "bypassPermissions" {
		t.Errorf("unexpected PermissionModeBypassPermissions: %s", PermissionModeBypassPermissions)
	}
}

func TestHookEventConstants(t *testing.T) {
	if HookEventPreToolUse != "PreToolUse" {
		t.Errorf("unexpected HookEventPreToolUse: %s", HookEventPreToolUse)
	}
	if HookEventStop != "Stop" {
		t.Errorf("unexpected HookEventStop: %s", HookEventStop)
	}
}

func TestEffortConstants(t *testing.T) {
	if EffortLow != "low" {
		t.Errorf("unexpected EffortLow: %s", EffortLow)
	}
	if EffortHigh != "high" {
		t.Errorf("unexpected EffortHigh: %s", EffortHigh)
	}
	if EffortMax != "max" {
		t.Errorf("unexpected EffortMax: %s", EffortMax)
	}
}

func TestThinkingConfig(t *testing.T) {
	budget := 10000
	tc := &ThinkingConfig{
		Type:         "enabled",
		BudgetTokens: &budget,
	}
	if tc.Type != "enabled" {
		t.Errorf("unexpected Type: %s", tc.Type)
	}
	if tc.BudgetTokens == nil || *tc.BudgetTokens != 10000 {
		t.Errorf("unexpected BudgetTokens: %v", tc.BudgetTokens)
	}
}

func TestSdkPluginConfig(t *testing.T) {
	p := SdkPluginConfig{Type: "local", Path: "/path/to/plugin"}
	if p.Type != "local" {
		t.Errorf("unexpected Type: %s", p.Type)
	}
	if p.Path != "/path/to/plugin" {
		t.Errorf("unexpected Path: %s", p.Path)
	}
}

func TestSettingSourceConstants(t *testing.T) {
	if SettingSourceUser != "user" {
		t.Errorf("unexpected SettingSourceUser: %s", SettingSourceUser)
	}
	if SettingSourceProject != "project" {
		t.Errorf("unexpected SettingSourceProject: %s", SettingSourceProject)
	}
	if SettingSourceLocal != "local" {
		t.Errorf("unexpected SettingSourceLocal: %s", SettingSourceLocal)
	}
}
