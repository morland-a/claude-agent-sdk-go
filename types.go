package claude

import (
	"encoding/json"
)

// ---------------------------------------------------------------------------
// String-type aliases for enums
// ---------------------------------------------------------------------------

type PermissionMode = string

const (
	PermissionModeDefault           PermissionMode = "default"
	PermissionModeAcceptEdits       PermissionMode = "acceptEdits"
	PermissionModePlan              PermissionMode = "plan"
	PermissionModeBypassPermissions PermissionMode = "bypassPermissions"
)

type PermissionBehavior = string

const (
	PermissionBehaviorAllow PermissionBehavior = "allow"
	PermissionBehaviorDeny  PermissionBehavior = "deny"
	PermissionBehaviorAsk   PermissionBehavior = "ask"
)

type PermissionUpdateDestination = string

const (
	PermissionUpdateDestUserSettings    PermissionUpdateDestination = "userSettings"
	PermissionUpdateDestProjectSettings PermissionUpdateDestination = "projectSettings"
	PermissionUpdateDestLocalSettings   PermissionUpdateDestination = "localSettings"
	PermissionUpdateDestSession         PermissionUpdateDestination = "session"
)

type HookEvent = string

const (
	HookEventPreToolUse         HookEvent = "PreToolUse"
	HookEventPostToolUse        HookEvent = "PostToolUse"
	HookEventPostToolUseFailure HookEvent = "PostToolUseFailure"
	HookEventUserPromptSubmit   HookEvent = "UserPromptSubmit"
	HookEventStop               HookEvent = "Stop"
	HookEventSubagentStop       HookEvent = "SubagentStop"
	HookEventPreCompact         HookEvent = "PreCompact"
	HookEventNotification       HookEvent = "Notification"
	HookEventSubagentStart      HookEvent = "SubagentStart"
	HookEventPermissionRequest  HookEvent = "PermissionRequest"
)

type SettingSource = string

const (
	SettingSourceUser    SettingSource = "user"
	SettingSourceProject SettingSource = "project"
	SettingSourceLocal   SettingSource = "local"
)

type RateLimitStatus = string

const (
	RateLimitStatusAllowed        RateLimitStatus = "allowed"
	RateLimitStatusAllowedWarning RateLimitStatus = "allowed_warning"
	RateLimitStatusRejected       RateLimitStatus = "rejected"
)

type RateLimitType = string

const (
	RateLimitTypeFiveHour       RateLimitType = "five_hour"
	RateLimitTypeSevenDay       RateLimitType = "seven_day"
	RateLimitTypeSevenDayOpus   RateLimitType = "seven_day_opus"
	RateLimitTypeSevenDaySonnet RateLimitType = "seven_day_sonnet"
	RateLimitTypeOverage        RateLimitType = "overage"
)

type AssistantMessageError = string

const (
	AssistantMessageErrorAuthFailed     AssistantMessageError = "authentication_failed"
	AssistantMessageErrorBilling        AssistantMessageError = "billing_error"
	AssistantMessageErrorRateLimit      AssistantMessageError = "rate_limit"
	AssistantMessageErrorInvalidRequest AssistantMessageError = "invalid_request"
	AssistantMessageErrorServer         AssistantMessageError = "server_error"
	AssistantMessageErrorUnknown        AssistantMessageError = "unknown"
)

type TaskNotificationStatus = string

const (
	TaskNotificationStatusCompleted TaskNotificationStatus = "completed"
	TaskNotificationStatusFailed    TaskNotificationStatus = "failed"
	TaskNotificationStatusStopped   TaskNotificationStatus = "stopped"
)

type Effort = string

const (
	EffortLow    Effort = "low"
	EffortMedium Effort = "medium"
	EffortHigh   Effort = "high"
	EffortMax    Effort = "max"
)

// ---------------------------------------------------------------------------
// Content blocks
// ---------------------------------------------------------------------------

// ContentBlock is implemented by all content block types.
type ContentBlock interface {
	blockType() string
}

// TextBlock represents a text content block.
type TextBlock struct {
	Text string `json:"text"`
}

func (TextBlock) blockType() string { return "text" }

// ThinkingBlock represents a thinking content block.
type ThinkingBlock struct {
	Thinking  string `json:"thinking"`
	Signature string `json:"signature"`
}

func (ThinkingBlock) blockType() string { return "thinking" }

// ToolUseBlock represents a tool use content block.
type ToolUseBlock struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

func (ToolUseBlock) blockType() string { return "tool_use" }

// ToolResultBlock represents a tool result content block.
type ToolResultBlock struct {
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content,omitempty"`
	IsError   *bool           `json:"is_error,omitempty"`
}

func (ToolResultBlock) blockType() string { return "tool_result" }

// ---------------------------------------------------------------------------
// Messages
// ---------------------------------------------------------------------------

// Message is implemented by all message types returned from the CLI stream.
type Message interface {
	messageType() string
}

// UserMessage represents a user message.
type UserMessage struct {
	Content         []ContentBlock `json:"-"`
	RawContent      json.RawMessage `json:"content,omitempty"`
	UUID            *string        `json:"uuid,omitempty"`
	ParentToolUseID *string        `json:"parent_tool_use_id,omitempty"`
	ToolUseResult   map[string]any `json:"tool_use_result,omitempty"`
}

func (*UserMessage) messageType() string { return "user" }

// AssistantMessage represents an assistant message with content blocks.
type AssistantMessage struct {
	Content         []ContentBlock `json:"-"`
	Model           string         `json:"model"`
	ParentToolUseID *string        `json:"parent_tool_use_id,omitempty"`
	Error           *string        `json:"error,omitempty"`
	Usage           map[string]any `json:"usage,omitempty"`
}

func (*AssistantMessage) messageType() string { return "assistant" }

// SystemMessage represents a system message with metadata.
type SystemMessage struct {
	Subtype string         `json:"subtype"`
	Data    map[string]any `json:"data,omitempty"`
}

func (*SystemMessage) messageType() string { return "system" }

// TaskUsage holds usage statistics for task progress/notification messages.
type TaskUsage struct {
	TotalTokens int `json:"total_tokens"`
	ToolUses    int `json:"tool_uses"`
	DurationMS  int `json:"duration_ms"`
}

// TaskStartedMessage is a system message emitted when a task starts.
type TaskStartedMessage struct {
	SystemMessage
	TaskID      string `json:"task_id"`
	Description string `json:"description"`
	UUID        string `json:"uuid"`
	SessionID   string `json:"session_id"`
	ToolUseID   string `json:"tool_use_id,omitempty"`
	TaskType    string `json:"task_type,omitempty"`
}

// TaskProgressMessage is a system message emitted while a task is running.
type TaskProgressMessage struct {
	SystemMessage
	TaskID       string    `json:"task_id"`
	Description  string    `json:"description"`
	Usage        TaskUsage `json:"usage"`
	UUID         string    `json:"uuid"`
	SessionID    string    `json:"session_id"`
	ToolUseID    string    `json:"tool_use_id,omitempty"`
	LastToolName string    `json:"last_tool_name,omitempty"`
}

// TaskNotificationMessage is a system message emitted when a task completes,
// fails, or is stopped.
type TaskNotificationMessage struct {
	SystemMessage
	TaskID     string     `json:"task_id"`
	Status     string     `json:"status"`
	OutputFile string     `json:"output_file"`
	Summary    string     `json:"summary"`
	UUID       string     `json:"uuid"`
	SessionID  string     `json:"session_id"`
	ToolUseID  string     `json:"tool_use_id,omitempty"`
	Usage      *TaskUsage `json:"usage,omitempty"`
}

// ResultMessage contains cost and usage information at the end of a turn.
type ResultMessage struct {
	Subtype          string         `json:"subtype"`
	DurationMS       int            `json:"duration_ms"`
	DurationAPIMS    int            `json:"duration_api_ms"`
	IsError          bool           `json:"is_error"`
	NumTurns         int            `json:"num_turns"`
	SessionID        string         `json:"session_id"`
	StopReason       *string        `json:"stop_reason,omitempty"`
	TotalCostUSD     *float64       `json:"total_cost_usd,omitempty"`
	Usage            map[string]any `json:"usage,omitempty"`
	Result           *string        `json:"result,omitempty"`
	StructuredOutput any            `json:"structured_output,omitempty"`
}

func (*ResultMessage) messageType() string { return "result" }

// StreamEvent represents a partial streaming event from the Anthropic API.
type StreamEvent struct {
	UUID            string         `json:"uuid"`
	SessionID       string         `json:"session_id"`
	Event           map[string]any `json:"event"`
	ParentToolUseID *string        `json:"parent_tool_use_id,omitempty"`
}

func (*StreamEvent) messageType() string { return "stream_event" }

// RateLimitInfo contains details about a rate-limit state change.
type RateLimitInfo struct {
	Status                string         `json:"status"`
	ResetsAt              *int64         `json:"resetsAt,omitempty"`
	RateLimitType         *string        `json:"rateLimitType,omitempty"`
	Utilization           *float64       `json:"utilization,omitempty"`
	OverageStatus         *string        `json:"overageStatus,omitempty"`
	OverageResetsAt       *int64         `json:"overageResetsAt,omitempty"`
	OverageDisabledReason *string        `json:"overageDisabledReason,omitempty"`
	Raw                   map[string]any `json:"raw,omitempty"`
}

// RateLimitEvent is emitted when rate-limit status changes.
type RateLimitEvent struct {
	RateLimitInfo RateLimitInfo `json:"rate_limit_info"`
	UUID          string        `json:"uuid"`
	SessionID     string        `json:"session_id"`
}

func (*RateLimitEvent) messageType() string { return "rate_limit_event" }

// MCPStatusResponse contains the status of MCP servers.
type MCPStatusResponse struct {
	Servers map[string]MCPServerStatus `json:"servers,omitempty"`
}

// MCPServerStatus describes the status of a single MCP server.
type MCPServerStatus struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	ToolCount int    `json:"tool_count,omitempty"`
}

// ---------------------------------------------------------------------------
// Permission types
// ---------------------------------------------------------------------------

// PermissionRuleValue describes a single permission rule.
type PermissionRuleValue struct {
	ToolName    string `json:"toolName"`
	RuleContent string `json:"ruleContent,omitempty"`
}

// PermissionUpdate describes a permission mutation sent to the CLI.
type PermissionUpdate struct {
	Type        string                `json:"type"`
	Rules       []PermissionRuleValue `json:"rules,omitempty"`
	Behavior    string                `json:"behavior,omitempty"`
	Mode        string                `json:"mode,omitempty"`
	Directories []string              `json:"directories,omitempty"`
	Destination string                `json:"destination,omitempty"`
}

// ToolPermissionContext provides context for tool permission callbacks.
type ToolPermissionContext struct {
	Suggestions []json.RawMessage `json:"suggestions,omitempty"`
}

// PermissionResult is a union type: set either Allow or Deny, not both.
type PermissionResult struct {
	Allow *PermissionResultAllow
	Deny  *PermissionResultDeny
}

// PermissionResultAllow indicates a tool use is allowed.
type PermissionResultAllow struct {
	Behavior           string             `json:"behavior"`
	UpdatedInput       json.RawMessage    `json:"updated_input,omitempty"`
	UpdatedPermissions []PermissionUpdate `json:"updated_permissions,omitempty"`
}

// PermissionResultDeny indicates a tool use is denied.
type PermissionResultDeny struct {
	Message   string `json:"message,omitempty"`
	Interrupt bool   `json:"interrupt,omitempty"`
}

// CanUseToolFunc is the callback signature for permission checks.
type CanUseToolFunc func(toolName string, input json.RawMessage, context ToolPermissionContext) (*PermissionResult, error)

// ---------------------------------------------------------------------------
// Hook types
// ---------------------------------------------------------------------------

// HookInput carries the data delivered to a hook callback.
type HookInput = map[string]any

// HookContext provides context for hook callbacks.
type HookContext struct {
	Signal any `json:"signal,omitempty"`
}

// HookCallback is the function signature for hook callbacks.
type HookCallback func(input HookInput, toolUseID string) (map[string]any, error)

// HookSpecificOutput carries event-specific output from a hook callback.
type HookSpecificOutput struct {
	HookEventName            string         `json:"hookEventName"`
	PermissionDecision       *string        `json:"permissionDecision,omitempty"`
	PermissionDecisionReason *string        `json:"permissionDecisionReason,omitempty"`
	UpdatedInput             map[string]any `json:"updatedInput,omitempty"`
	AdditionalContext        *string        `json:"additionalContext,omitempty"`
	UpdatedMCPToolOutput     any            `json:"updatedMCPToolOutput,omitempty"`
	Decision                 map[string]any `json:"decision,omitempty"`
}

// AsyncHookJSONOutput defers hook execution.
type AsyncHookJSONOutput struct {
	Async        bool `json:"async"`
	AsyncTimeout *int `json:"asyncTimeout,omitempty"`
}

// SyncHookJSONOutput contains synchronous hook result fields.
type SyncHookJSONOutput struct {
	Continue           *bool               `json:"continue,omitempty"`
	SuppressOutput     *bool               `json:"suppressOutput,omitempty"`
	StopReason         *string             `json:"stopReason,omitempty"`
	Decision           *string             `json:"decision,omitempty"`
	SystemMessage      *string             `json:"systemMessage,omitempty"`
	Reason             *string             `json:"reason,omitempty"`
	HookSpecificOutput *HookSpecificOutput `json:"hookSpecificOutput,omitempty"`
}

// HookJSONOutput is a union of async and sync hook results.
type HookJSONOutput struct {
	Async *AsyncHookJSONOutput
	Sync  *SyncHookJSONOutput
}

// MarshalJSON implements json.Marshaler for HookJSONOutput.
func (h HookJSONOutput) MarshalJSON() ([]byte, error) {
	if h.Async != nil {
		return json.Marshal(h.Async)
	}
	if h.Sync != nil {
		return json.Marshal(h.Sync)
	}
	return []byte("{}"), nil
}

// HookMatcher configures which tools trigger a set of hooks.
type HookMatcher struct {
	Matcher   *string        `json:"matcher,omitempty"`
	Callbacks []HookCallback `json:"-"`
	Timeout   float64        `json:"timeout,omitempty"`
}

// ---------------------------------------------------------------------------
// MCP server configs
// ---------------------------------------------------------------------------

// MCPServerConfig is implemented by all MCP server configurations.
type MCPServerConfig interface {
	mcpServerType() string
}

// MCPStdioServerConfig configures an MCP server using stdio transport.
type MCPStdioServerConfig struct {
	Type    string            `json:"type,omitempty"`
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

func (MCPStdioServerConfig) mcpServerType() string { return "stdio" }

// MCPSSEServerConfig configures an MCP server using SSE transport.
type MCPSSEServerConfig struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

func (MCPSSEServerConfig) mcpServerType() string { return "sse" }

// MCPHTTPServerConfig configures an MCP server using HTTP transport.
type MCPHTTPServerConfig struct {
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

func (MCPHTTPServerConfig) mcpServerType() string { return "http" }

// ---------------------------------------------------------------------------
// Agent config
// ---------------------------------------------------------------------------

// AgentDefinition configures a sub-agent.
type AgentDefinition struct {
	Description string   `json:"description"`
	Prompt      string   `json:"prompt"`
	Tools       []string `json:"tools,omitempty"`
	Model       string   `json:"model,omitempty"`
	Skills      []string `json:"skills,omitempty"`
	Memory      string   `json:"memory,omitempty"`
	MCPServers  []any    `json:"mcpServers,omitempty"`
}

// ---------------------------------------------------------------------------
// Sandbox settings
// ---------------------------------------------------------------------------

// SandboxNetworkConfig contains network settings for the sandbox.
type SandboxNetworkConfig struct {
	AllowUnixSockets    []string `json:"allowUnixSockets,omitempty"`
	AllowAllUnixSockets bool     `json:"allowAllUnixSockets,omitempty"`
	AllowLocalBinding   bool     `json:"allowLocalBinding,omitempty"`
	HTTPProxyPort       int      `json:"httpProxyPort,omitempty"`
	SOCKSProxyPort      int      `json:"socksProxyPort,omitempty"`
}

// SandboxIgnoreViolations lists violations to ignore.
type SandboxIgnoreViolations struct {
	File    []string `json:"file,omitempty"`
	Network []string `json:"network,omitempty"`
}

// SandboxSettings controls bash command sandboxing.
type SandboxSettings struct {
	Enabled                   bool                     `json:"enabled,omitempty"`
	AutoAllowBashIfSandboxed  bool                     `json:"autoAllowBashIfSandboxed,omitempty"`
	ExcludedCommands          []string                 `json:"excludedCommands,omitempty"`
	AllowUnsandboxedCommands  bool                     `json:"allowUnsandboxedCommands,omitempty"`
	Network                   *SandboxNetworkConfig    `json:"network,omitempty"`
	IgnoreViolations          *SandboxIgnoreViolations `json:"ignoreViolations,omitempty"`
	EnableWeakerNestedSandbox bool                     `json:"enableWeakerNestedSandbox,omitempty"`
}

// SdkPluginConfig describes an SDK plugin.
type SdkPluginConfig struct {
	Type string `json:"type"`
	Path string `json:"path"`
}

// ---------------------------------------------------------------------------
// Thinking config
// ---------------------------------------------------------------------------

// ThinkingConfig controls extended thinking.
type ThinkingConfig struct {
	Type         string `json:"type"`
	BudgetTokens *int   `json:"budget_tokens,omitempty"`
}

// ---------------------------------------------------------------------------
// Output format
// ---------------------------------------------------------------------------

// OutputFormat describes a structured output format (e.g. JSON schema).
type OutputFormat struct {
	Type   string          `json:"type"`
	Schema json.RawMessage `json:"schema,omitempty"`
}

// ---------------------------------------------------------------------------
// ClaudeAgentOptions
// ---------------------------------------------------------------------------

// ClaudeAgentOptions contains all configuration for a Claude agent session.
type ClaudeAgentOptions struct {
	SystemPrompt       *string `json:"system_prompt,omitempty"`
	AppendSystemPrompt string  `json:"append_system_prompt,omitempty"`
	MaxTurns           *int    `json:"max_turns,omitempty"`
	MaxBudgetUSD       *float64 `json:"max_budget_usd,omitempty"`

	Model         string `json:"model,omitempty"`
	FallbackModel string `json:"fallback_model,omitempty"`

	Tools           []string `json:"tools,omitempty"`
	AllowedTools    []string `json:"allowed_tools,omitempty"`
	DisallowedTools []string `json:"disallowed_tools,omitempty"`

	PermissionMode           *string        `json:"permission_mode,omitempty"`
	PermissionPromptToolName string         `json:"permission_prompt_tool_name,omitempty"`
	CanUseTool               CanUseToolFunc `json:"-"`

	MCPServers     map[string]MCPServerConfig `json:"-"`
	MCPServersJSON string                     `json:"-"`

	Hooks map[HookEvent][]HookMatcher `json:"-"`

	CWD     string   `json:"cwd,omitempty"`
	AddDirs []string `json:"add_dirs,omitempty"`

	Resume               string `json:"resume,omitempty"`
	ForkSession          bool   `json:"fork_session,omitempty"`
	ContinueConversation bool   `json:"continue_conversation,omitempty"`

	Thinking          *ThinkingConfig `json:"thinking,omitempty"`
	MaxThinkingTokens int             `json:"max_thinking_tokens,omitempty"`
	Effort            *string         `json:"effort,omitempty"`

	OutputFormat           *OutputFormat `json:"output_format,omitempty"`
	IncludePartialMessages bool         `json:"include_partial_messages,omitempty"`

	Sandbox *SandboxSettings `json:"sandbox,omitempty"`

	Plugins []SdkPluginConfig `json:"plugins,omitempty"`

	Agents map[string]AgentDefinition `json:"agents,omitempty"`

	Settings       string          `json:"settings,omitempty"`
	SettingSources []SettingSource `json:"setting_sources,omitempty"`

	CLIPath   string             `json:"-"`
	ExtraArgs map[string]*string `json:"-"`
	Env       map[string]string  `json:"-"`
	Stderr    func(string)       `json:"-"`
	User      string             `json:"-"`

	Betas []string `json:"betas,omitempty"`

	EnableFileCheckpointing bool `json:"enable_file_checkpointing,omitempty"`

	MaxBufferSize int `json:"-"`
}
