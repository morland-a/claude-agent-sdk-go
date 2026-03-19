package claudeagentsdk

// PermissionMode represents the permission mode for Claude.
type PermissionMode string

const (
	PermissionModeDefault           PermissionMode = "default"
	PermissionModeAcceptEdits       PermissionMode = "acceptEdits"
	PermissionModePlan              PermissionMode = "plan"
	PermissionModeBypassPermissions PermissionMode = "bypassPermissions"
)

// SettingSource represents the source of a setting.
type SettingSource string

const (
	SettingSourceUser    SettingSource = "user"
	SettingSourceProject SettingSource = "project"
	SettingSourceLocal   SettingSource = "local"
)

// AgentDefinition defines a custom agent configuration.
type AgentDefinition struct {
	Description string   `json:"description"`
	Prompt      string   `json:"prompt"`
	Tools       []string `json:"tools,omitempty"`
	// Model is one of: "sonnet", "opus", "haiku", "inherit"
	Model      string   `json:"model,omitempty"`
	Skills     []string `json:"skills,omitempty"`
	Memory     string   `json:"memory,omitempty"`
	MCPServers []any    `json:"mcpServers,omitempty"`
}

// PermissionBehavior represents the behavior for permission.
type PermissionBehavior string

const (
	PermissionBehaviorAllow PermissionBehavior = "allow"
	PermissionBehaviorDeny  PermissionBehavior = "deny"
	PermissionBehaviorAsk   PermissionBehavior = "ask"
)

// PermissionUpdateDestination is the destination for a permission update.
type PermissionUpdateDestination string

const (
	PermissionUpdateDestinationUserSettings    PermissionUpdateDestination = "userSettings"
	PermissionUpdateDestinationProjectSettings PermissionUpdateDestination = "projectSettings"
	PermissionUpdateDestinationLocalSettings   PermissionUpdateDestination = "localSettings"
	PermissionUpdateDestinationSession         PermissionUpdateDestination = "session"
)

// PermissionRuleValue represents a permission rule.
type PermissionRuleValue struct {
	ToolName    string `json:"toolName"`
	RuleContent string `json:"ruleContent,omitempty"`
}

// PermissionUpdate represents a permission update.
type PermissionUpdate struct {
	Type        string                      `json:"type"`
	Rules       []PermissionRuleValue       `json:"rules,omitempty"`
	Behavior    PermissionBehavior          `json:"behavior,omitempty"`
	Mode        PermissionMode              `json:"mode,omitempty"`
	Directories []string                    `json:"directories,omitempty"`
	Destination PermissionUpdateDestination `json:"destination,omitempty"`
}

// PermissionResultAllow signals that the tool use is allowed.
type PermissionResultAllow struct {
	Behavior           string               `json:"behavior"` // "allow"
	UpdatedInput       map[string]any       `json:"updatedInput,omitempty"`
	UpdatedPermissions []PermissionUpdate   `json:"updatedPermissions,omitempty"`
}

// PermissionResultDeny signals that the tool use is denied.
type PermissionResultDeny struct {
	Behavior  string `json:"behavior"` // "deny"
	Message   string `json:"message"`
	Interrupt bool   `json:"interrupt"`
}

// CanUseToolFunc is the function signature for tool permission callbacks.
// It receives tool name, input, and context and returns a decision.
type CanUseToolFunc func(toolName string, input map[string]any) (any, error)

// ---- Hook types ----

// HookEvent is the type of hook event.
type HookEvent string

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

// HookInput is the generic input for any hook callback.
type HookInput map[string]any

// HookOutput is the generic output from a hook callback.
type HookOutput map[string]any

// HookCallback is the function signature for hook callbacks.
type HookCallback func(input HookInput, toolUseID *string) (HookOutput, error)

// HookMatcher defines a hook configuration with matchers and callbacks.
type HookMatcher struct {
	// Matcher is a tool name or combination (e.g., "Bash" or "Write|Edit").
	Matcher *string
	Hooks   []HookCallback
	// Timeout in seconds for all hooks (default: 60).
	Timeout *float64
}

// ---- MCP Server config types ----

// McpStdioServerConfig is the configuration for a stdio MCP server.
type McpStdioServerConfig struct {
	Type    string            `json:"type,omitempty"` // "stdio" (optional for backwards compat)
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
}

// McpSSEServerConfig is the configuration for an SSE MCP server.
type McpSSEServerConfig struct {
	Type    string            `json:"type"` // "sse"
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

// McpHttpServerConfig is the configuration for an HTTP MCP server.
type McpHttpServerConfig struct {
	Type    string            `json:"type"` // "http"
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

// McpServerConfig is the interface for any MCP server configuration.
// Use McpStdioServerConfig, McpSSEServerConfig, McpHttpServerConfig,
// or any map[string]any for custom/SDK server configs.
type McpServerConfig = map[string]any

// SandboxNetworkConfig configures network access for the sandbox.
type SandboxNetworkConfig struct {
	AllowUnixSockets    []string `json:"allowUnixSockets,omitempty"`
	AllowAllUnixSockets bool     `json:"allowAllUnixSockets,omitempty"`
	AllowLocalBinding   bool     `json:"allowLocalBinding,omitempty"`
	HTTPProxyPort       int      `json:"httpProxyPort,omitempty"`
	SOCKSProxyPort      int      `json:"socksProxyPort,omitempty"`
}

// SandboxIgnoreViolations defines violations to ignore in the sandbox.
type SandboxIgnoreViolations struct {
	File    []string `json:"file,omitempty"`
	Network []string `json:"network,omitempty"`
}

// SandboxSettings configures bash command sandboxing.
type SandboxSettings struct {
	Enabled                 bool                    `json:"enabled,omitempty"`
	AutoAllowBashIfSandboxed bool                   `json:"autoAllowBashIfSandboxed,omitempty"`
	ExcludedCommands        []string                `json:"excludedCommands,omitempty"`
	AllowUnsandboxedCommands bool                   `json:"allowUnsandboxedCommands,omitempty"`
	Network                 *SandboxNetworkConfig   `json:"network,omitempty"`
	IgnoreViolations        *SandboxIgnoreViolations `json:"ignoreViolations,omitempty"`
	EnableWeakerNestedSandbox bool                  `json:"enableWeakerNestedSandbox,omitempty"`
}

// SdkPluginConfig configures an SDK plugin.
type SdkPluginConfig struct {
	Type string `json:"type"` // "local"
	Path string `json:"path"`
}

// ThinkingConfig controls extended thinking behavior.
type ThinkingConfig struct {
	// Type is one of: "adaptive", "enabled", "disabled"
	Type         string `json:"type"`
	BudgetTokens int    `json:"budget_tokens,omitempty"` // only for "enabled"
}

// SystemPromptPreset configures a system prompt preset.
type SystemPromptPreset struct {
	Type   string `json:"type"`   // "preset"
	Preset string `json:"preset"` // "claude_code"
	Append string `json:"append,omitempty"`
}

// ToolsPreset configures a tools preset.
type ToolsPreset struct {
	Type   string `json:"type"`   // "preset"
	Preset string `json:"preset"` // "claude_code"
}

// ClaudeAgentOptions configures a query or client session.
type ClaudeAgentOptions struct {
	// Tools is the list of allowed tools, or a ToolsPreset.
	// If nil, the default tools are used.
	Tools []string
	// ToolsPreset sets tools to a preset (use instead of Tools for preset).
	ToolsPreset *ToolsPreset
	// AllowedTools is additional tools to permit.
	AllowedTools []string
	// SystemPrompt overrides the system prompt (string or SystemPromptPreset).
	SystemPrompt *string
	// SystemPromptPreset configures a preset system prompt.
	SystemPromptPreset *SystemPromptPreset
	// MCPServers maps server names to their configurations.
	MCPServers map[string]McpServerConfig
	// MCPServersPath is a file path or JSON string for MCP server config.
	MCPServersPath string
	// PermissionMode controls permission behavior.
	PermissionMode PermissionMode
	// ContinueConversation resumes the most recent conversation.
	ContinueConversation bool
	// Resume resumes a specific session by ID.
	Resume string
	// MaxTurns limits the number of turns.
	MaxTurns int
	// MaxBudgetUSD limits spending.
	MaxBudgetUSD *float64
	// DisallowedTools is a list of tools to block.
	DisallowedTools []string
	// Model selects the Claude model.
	Model string
	// FallbackModel is used if Model is unavailable.
	FallbackModel string
	// Betas enables SDK beta features.
	Betas []string
	// PermissionPromptToolName sets the tool for permission prompts.
	PermissionPromptToolName string
	// Cwd sets the working directory.
	Cwd string
	// CLIPath overrides the path to the Claude CLI binary.
	CLIPath string
	// Settings is a JSON string or file path for settings.
	Settings string
	// AddDirs adds extra directories to the session.
	AddDirs []string
	// Env sets environment variables for the CLI process.
	Env map[string]string
	// ExtraArgs passes arbitrary CLI flags (key=flag name, value=flag value or "" for bool flags).
	ExtraArgs map[string]string
	// MaxBufferSize sets the maximum buffer size in bytes for CLI stdout.
	MaxBufferSize int
	// Stderr is a callback for stderr output from the CLI.
	Stderr func(line string)
	// CanUseTool is a callback for tool permission decisions.
	CanUseTool CanUseToolFunc
	// Hooks configures hook callbacks keyed by HookEvent.
	Hooks map[HookEvent][]HookMatcher
	// User runs the CLI as a different user.
	User string
	// IncludePartialMessages enables streaming of partial messages.
	IncludePartialMessages bool
	// ForkSession forks the session on resume.
	ForkSession bool
	// Agents defines custom agents.
	Agents map[string]AgentDefinition
	// SettingSources sets which config sources to load.
	SettingSources []SettingSource
	// Sandbox configures bash command sandboxing.
	Sandbox *SandboxSettings
	// Plugins configures SDK plugins.
	Plugins []SdkPluginConfig
	// MaxThinkingTokens sets the budget for thinking blocks (deprecated, use Thinking).
	MaxThinkingTokens int
	// Thinking controls extended thinking behavior.
	Thinking *ThinkingConfig
	// Effort controls thinking depth ("low", "medium", "high", "max").
	Effort string
	// OutputFormat is for structured JSON output.
	OutputFormat map[string]any
	// EnableFileCheckpointing enables file checkpointing.
	EnableFileCheckpointing bool
}

// ---- Content block types ----

// TextBlock is a text content block.
type TextBlock struct {
	Text string
}

// ThinkingBlock is a thinking content block.
type ThinkingBlock struct {
	Thinking  string
	Signature string
}

// ToolUseBlock is a tool use content block.
type ToolUseBlock struct {
	ID    string
	Name  string
	Input map[string]any
}

// ToolResultBlock is a tool result content block.
type ToolResultBlock struct {
	ToolUseID string
	Content   any  // string or []map[string]any
	IsError   *bool
}

// ContentBlock is any of the content block types.
type ContentBlock interface {
	isContentBlock()
}

func (TextBlock) isContentBlock()       {}
func (ThinkingBlock) isContentBlock()   {}
func (ToolUseBlock) isContentBlock()    {}
func (ToolResultBlock) isContentBlock() {}

// ---- Message types ----

// UserMessage is a message from the user.
type UserMessage struct {
	Content          any    // string or []ContentBlock
	UUID             string
	ParentToolUseID  string
	ToolUseResult    map[string]any
}

// AssistantMessage is a message from the assistant.
type AssistantMessage struct {
	Content         []ContentBlock
	Model           string
	ParentToolUseID string
	Error           string
	Usage           map[string]any
}

// SystemMessage is a system message with metadata.
type SystemMessage struct {
	Subtype string
	Data    map[string]any
}

// TaskUsage contains usage statistics for a task.
type TaskUsage struct {
	TotalTokens int `json:"total_tokens"`
	ToolUses    int `json:"tool_uses"`
	DurationMs  int `json:"duration_ms"`
}

// TaskStartedMessage is emitted when a task starts.
type TaskStartedMessage struct {
	SystemMessage
	TaskID      string
	Description string
	UUID        string
	SessionID   string
	ToolUseID   string
	TaskType    string
}

// TaskProgressMessage is emitted while a task is in progress.
type TaskProgressMessage struct {
	SystemMessage
	TaskID       string
	Description  string
	Usage        TaskUsage
	UUID         string
	SessionID    string
	ToolUseID    string
	LastToolName string
}

// TaskNotificationMessage is emitted when a task completes, fails, or is stopped.
type TaskNotificationMessage struct {
	SystemMessage
	TaskID     string
	Status     string // "completed", "failed", "stopped"
	OutputFile string
	Summary    string
	UUID       string
	SessionID  string
	ToolUseID  string
	Usage      *TaskUsage
}

// ResultMessage is the final result of a session.
type ResultMessage struct {
	Subtype         string
	DurationMs      int
	DurationAPIMs   int
	IsError         bool
	NumTurns        int
	SessionID       string
	StopReason      string
	TotalCostUSD    *float64
	Usage           map[string]any
	Result          string
	StructuredOutput any
}

// StreamEvent is a partial message update during streaming.
type StreamEvent struct {
	UUID            string
	SessionID       string
	Event           map[string]any
	ParentToolUseID string
}

// RateLimitInfo contains rate limit status details.
type RateLimitInfo struct {
	Status               string
	ResetsAt             *int64
	RateLimitType        string
	Utilization          *float64
	OverageStatus        string
	OverageResetsAt      *int64
	OverageDisabledReason string
	Raw                  map[string]any
}

// RateLimitEvent is emitted when rate limit state changes.
type RateLimitEvent struct {
	RateLimitInfo RateLimitInfo
	UUID          string
	SessionID     string
}

// Message is a union type for all message types returned from queries.
type Message interface {
	isMessage()
}

func (UserMessage) isMessage()            {}
func (AssistantMessage) isMessage()       {}
func (SystemMessage) isMessage()          {}
func (*TaskStartedMessage) isMessage()    {}
func (*TaskProgressMessage) isMessage()   {}
func (*TaskNotificationMessage) isMessage() {}
func (ResultMessage) isMessage()          {}
func (StreamEvent) isMessage()            {}
func (RateLimitEvent) isMessage()         {}

// ---- Session types ----

// SDKSessionInfo contains metadata for a session returned by ListSessions.
type SDKSessionInfo struct {
	SessionID    string
	Summary      string
	LastModified int64
	FileSize     int64
	CustomTitle  string
	FirstPrompt  string
	GitBranch    string
	Cwd          string
}

// SessionMessage represents a user or assistant message from a session transcript.
type SessionMessage struct {
	Type            string // "user" or "assistant"
	UUID            string
	SessionID       string
	Message         any
	ParentToolUseID *string
}
