package transport

// PermissionMode represents the permission mode for Claude.
type PermissionMode = string

// SettingSource represents the source of a setting.
type SettingSource = string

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
	Enabled                   bool                     `json:"enabled,omitempty"`
	AutoAllowBashIfSandboxed  bool                     `json:"autoAllowBashIfSandboxed,omitempty"`
	ExcludedCommands          []string                 `json:"excludedCommands,omitempty"`
	AllowUnsandboxedCommands  bool                     `json:"allowUnsandboxedCommands,omitempty"`
	Network                   *SandboxNetworkConfig    `json:"network,omitempty"`
	IgnoreViolations          *SandboxIgnoreViolations `json:"ignoreViolations,omitempty"`
	EnableWeakerNestedSandbox bool                     `json:"enableWeakerNestedSandbox,omitempty"`
}

// SdkPluginConfig configures an SDK plugin.
type SdkPluginConfig struct {
	Type string `json:"type"`
	Path string `json:"path"`
}

// ThinkingConfig controls extended thinking behavior.
type ThinkingConfig struct {
	Type         string `json:"type"`
	BudgetTokens int    `json:"budget_tokens,omitempty"`
}

// SystemPromptPreset configures a system prompt preset.
type SystemPromptPreset struct {
	Type   string `json:"type"`
	Preset string `json:"preset"`
	Append string `json:"append,omitempty"`
}

// ToolsPreset configures a tools preset.
type ToolsPreset struct {
	Type   string `json:"type"`
	Preset string `json:"preset"`
}

// McpServerConfig is the type for any MCP server configuration.
type McpServerConfig = map[string]any

// TransportConfig holds all configuration needed to build a CLI command.
// It mirrors ClaudeAgentOptions but lives in the transport package to avoid cycles.
type TransportConfig struct {
	Tools                    []string
	ToolsPreset              *ToolsPreset
	AllowedTools             []string
	SystemPrompt             *string
	SystemPromptPreset       *SystemPromptPreset
	MCPServers               map[string]McpServerConfig
	MCPServersPath           string
	PermissionMode           PermissionMode
	ContinueConversation     bool
	Resume                   string
	MaxTurns                 int
	MaxBudgetUSD             *float64
	DisallowedTools          []string
	Model                    string
	FallbackModel            string
	Betas                    []string
	PermissionPromptToolName string
	Cwd                      string
	CLIPath                  string
	Settings                 string
	AddDirs                  []string
	Env                      map[string]string
	ExtraArgs                map[string]string
	MaxBufferSize            int
	Stderr                   func(line string)
	User                     string
	IncludePartialMessages   bool
	ForkSession              bool
	SettingSources           []SettingSource
	Sandbox                  *SandboxSettings
	Plugins                  []SdkPluginConfig
	MaxThinkingTokens        int
	Thinking                 *ThinkingConfig
	Effort                   string
	OutputFormat             map[string]any
	EnableFileCheckpointing  bool
}
