package claudeagentsdk

import (
	itransport "github.com/anthropics/claude-agent-sdk-go/internal/transport"
)

// newTransport creates a SubprocessCLITransport from ClaudeAgentOptions.
func newTransport(options *ClaudeAgentOptions) (itransport.Transport, error) {
	cfg := optionsToTransportConfig(options)
	return itransport.NewSubprocessCLITransport(cfg)
}

// optionsToTransportConfig converts ClaudeAgentOptions to an itransport.TransportConfig.
func optionsToTransportConfig(o *ClaudeAgentOptions) *itransport.TransportConfig {
	cfg := &itransport.TransportConfig{
		Tools:                    o.Tools,
		AllowedTools:             o.AllowedTools,
		MCPServers:               o.MCPServers,
		MCPServersPath:           o.MCPServersPath,
		PermissionMode:           string(o.PermissionMode),
		ContinueConversation:     o.ContinueConversation,
		Resume:                   o.Resume,
		MaxTurns:                 o.MaxTurns,
		MaxBudgetUSD:             o.MaxBudgetUSD,
		DisallowedTools:          o.DisallowedTools,
		Model:                    o.Model,
		FallbackModel:            o.FallbackModel,
		Betas:                    o.Betas,
		PermissionPromptToolName: o.PermissionPromptToolName,
		Cwd:                      o.Cwd,
		CLIPath:                  o.CLIPath,
		Settings:                 o.Settings,
		AddDirs:                  o.AddDirs,
		Env:                      o.Env,
		ExtraArgs:                o.ExtraArgs,
		MaxBufferSize:            o.MaxBufferSize,
		Stderr:                   o.Stderr,
		User:                     o.User,
		IncludePartialMessages:   o.IncludePartialMessages,
		ForkSession:              o.ForkSession,
		MaxThinkingTokens:        o.MaxThinkingTokens,
		Effort:                   o.Effort,
		OutputFormat:             o.OutputFormat,
		EnableFileCheckpointing:  o.EnableFileCheckpointing,
	}

	// Convert system prompt
	if o.SystemPrompt != nil {
		cfg.SystemPrompt = o.SystemPrompt
	}
	if o.SystemPromptPreset != nil {
		cfg.SystemPromptPreset = &itransport.SystemPromptPreset{
			Type:   o.SystemPromptPreset.Type,
			Preset: o.SystemPromptPreset.Preset,
			Append: o.SystemPromptPreset.Append,
		}
	}

	// Convert tools preset
	if o.ToolsPreset != nil {
		cfg.ToolsPreset = &itransport.ToolsPreset{
			Type:   o.ToolsPreset.Type,
			Preset: o.ToolsPreset.Preset,
		}
	}

	// Convert thinking
	if o.Thinking != nil {
		cfg.Thinking = &itransport.ThinkingConfig{
			Type:         o.Thinking.Type,
			BudgetTokens: o.Thinking.BudgetTokens,
		}
	}

	// Convert sandbox
	if o.Sandbox != nil {
		s := &itransport.SandboxSettings{
			Enabled:                   o.Sandbox.Enabled,
			AutoAllowBashIfSandboxed:  o.Sandbox.AutoAllowBashIfSandboxed,
			ExcludedCommands:          o.Sandbox.ExcludedCommands,
			AllowUnsandboxedCommands:  o.Sandbox.AllowUnsandboxedCommands,
			EnableWeakerNestedSandbox: o.Sandbox.EnableWeakerNestedSandbox,
		}
		if o.Sandbox.Network != nil {
			s.Network = &itransport.SandboxNetworkConfig{
				AllowUnixSockets:    o.Sandbox.Network.AllowUnixSockets,
				AllowAllUnixSockets: o.Sandbox.Network.AllowAllUnixSockets,
				AllowLocalBinding:   o.Sandbox.Network.AllowLocalBinding,
				HTTPProxyPort:       o.Sandbox.Network.HTTPProxyPort,
				SOCKSProxyPort:      o.Sandbox.Network.SOCKSProxyPort,
			}
		}
		if o.Sandbox.IgnoreViolations != nil {
			s.IgnoreViolations = &itransport.SandboxIgnoreViolations{
				File:    o.Sandbox.IgnoreViolations.File,
				Network: o.Sandbox.IgnoreViolations.Network,
			}
		}
		cfg.Sandbox = s
	}

	// Convert plugins
	if len(o.Plugins) > 0 {
		plugins := make([]itransport.SdkPluginConfig, len(o.Plugins))
		for i, p := range o.Plugins {
			plugins[i] = itransport.SdkPluginConfig{Type: p.Type, Path: p.Path}
		}
		cfg.Plugins = plugins
	}

	// Convert setting sources
	if len(o.SettingSources) > 0 {
		sources := make([]string, len(o.SettingSources))
		for i, s := range o.SettingSources {
			sources[i] = string(s)
		}
		cfg.SettingSources = sources
	}

	return cfg
}
