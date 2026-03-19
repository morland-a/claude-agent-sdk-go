package claude

import (
	"strings"
	"testing"
)

// buildTestCommand creates a SubprocessCLITransport and extracts its command
// for testing purposes.
func buildTestCommand(t *testing.T, opts ClaudeAgentOptions) []string {
	t.Helper()
	transport := &SubprocessCLITransport{
		cliPath: "/usr/local/bin/claude",
		options: opts,
	}
	return transport.buildCommand()
}

func TestBuildCommandMinimalOptions(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{})

	if len(cmd) == 0 {
		t.Fatal("expected non-empty command")
	}
	if cmd[0] != "/usr/local/bin/claude" {
		t.Errorf("expected first arg to be CLI path, got %s", cmd[0])
	}

	// Should always include output format
	assertContainsFlag(t, cmd, "--output-format", "stream-json")
	// Should always include verbose
	assertContainsArg(t, cmd, "--verbose")
	// Should always include input format
	assertContainsFlag(t, cmd, "--input-format", "stream-json")
	// Default empty system prompt
	assertContainsFlag(t, cmd, "--system-prompt", "")
}

func TestBuildCommandWithSystemPrompt(t *testing.T) {
	sp := "You are helpful."
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		SystemPrompt: &sp,
	})
	assertContainsFlag(t, cmd, "--system-prompt", "You are helpful.")
}

func TestBuildCommandWithModel(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		Model: "claude-sonnet-4-5",
	})
	assertContainsFlag(t, cmd, "--model", "claude-sonnet-4-5")
}

func TestBuildCommandWithFallbackModel(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		FallbackModel: "claude-haiku-3-5",
	})
	assertContainsFlag(t, cmd, "--fallback-model", "claude-haiku-3-5")
}

func TestBuildCommandWithAllowedTools(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		AllowedTools: []string{"Read", "Write", "Bash"},
	})
	assertContainsFlag(t, cmd, "--allowedTools", "Read,Write,Bash")
}

func TestBuildCommandWithDisallowedTools(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		DisallowedTools: []string{"WebFetch"},
	})
	assertContainsFlag(t, cmd, "--disallowedTools", "WebFetch")
}

func TestBuildCommandWithMaxTurns(t *testing.T) {
	maxTurns := 5
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		MaxTurns: &maxTurns,
	})
	assertContainsFlag(t, cmd, "--max-turns", "5")
}

func TestBuildCommandWithMaxBudget(t *testing.T) {
	maxBudget := 2.5
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		MaxBudgetUSD: &maxBudget,
	})
	assertContainsFlag(t, cmd, "--max-budget-usd", "2.5")
}

func TestBuildCommandWithPermissionMode(t *testing.T) {
	mode := PermissionModeBypassPermissions
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		PermissionMode: &mode,
	})
	assertContainsFlag(t, cmd, "--permission-mode", "bypassPermissions")
}

func TestBuildCommandWithContinueConversation(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		ContinueConversation: true,
	})
	assertContainsArg(t, cmd, "--continue")
}

func TestBuildCommandWithResume(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		Resume: "session-123",
	})
	assertContainsFlag(t, cmd, "--resume", "session-123")
}

func TestBuildCommandWithIncludePartialMessages(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		IncludePartialMessages: true,
	})
	assertContainsArg(t, cmd, "--include-partial-messages")
}

func TestBuildCommandWithForkSession(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		ForkSession: true,
	})
	assertContainsArg(t, cmd, "--fork-session")
}

func TestBuildCommandWithAddDirs(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		AddDirs: []string{"/path/one", "/path/two"},
	})

	count := 0
	for _, arg := range cmd {
		if arg == "--add-dir" {
			count++
		}
	}
	if count != 2 {
		t.Errorf("expected 2 --add-dir flags, got %d", count)
	}
}

func TestBuildCommandWithSettingSources(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		SettingSources: []SettingSource{SettingSourceUser, SettingSourceProject},
	})
	assertContainsFlag(t, cmd, "--setting-sources", "user,project")
}

func TestBuildCommandWithBetas(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		Betas: []string{"context-1m-2025-08-07"},
	})
	assertContainsFlag(t, cmd, "--betas", "context-1m-2025-08-07")
}

func TestBuildCommandFullOptions(t *testing.T) {
	sp := "Be concise."
	maxTurns := 10
	maxBudget := 5.0
	mode := PermissionModeAcceptEdits
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		SystemPrompt:           &sp,
		Model:                  "claude-sonnet-4-5",
		FallbackModel:          "claude-haiku-3-5",
		AllowedTools:           []string{"Read", "Bash"},
		DisallowedTools:        []string{"WebFetch"},
		PermissionMode:         &mode,
		MaxTurns:               &maxTurns,
		MaxBudgetUSD:           &maxBudget,
		ContinueConversation:   true,
		IncludePartialMessages: true,
	})

	assertContainsFlag(t, cmd, "--system-prompt", "Be concise.")
	assertContainsFlag(t, cmd, "--model", "claude-sonnet-4-5")
	assertContainsFlag(t, cmd, "--fallback-model", "claude-haiku-3-5")
	assertContainsFlag(t, cmd, "--allowedTools", "Read,Bash")
	assertContainsFlag(t, cmd, "--disallowedTools", "WebFetch")
	assertContainsFlag(t, cmd, "--permission-mode", "acceptEdits")
	assertContainsFlag(t, cmd, "--max-turns", "10")
	assertContainsFlag(t, cmd, "--max-budget-usd", "5")
	assertContainsArg(t, cmd, "--continue")
	assertContainsArg(t, cmd, "--include-partial-messages")
}

func TestBuildCommandWithMCPServersStdio(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		MCPServers: map[string]MCPServerConfig{
			"myserver": MCPStdioServerConfig{
				Command: "my-mcp-server",
				Args:    []string{"--verbose"},
			},
		},
	})

	idx := indexOf(cmd, "--mcp-config")
	if idx < 0 {
		t.Fatal("expected --mcp-config flag")
	}
	if idx+1 >= len(cmd) {
		t.Fatal("--mcp-config flag missing value")
	}
	configJSON := cmd[idx+1]
	if !strings.Contains(configJSON, "mcpServers") {
		t.Errorf("expected mcpServers in config JSON, got: %s", configJSON)
	}
	if !strings.Contains(configJSON, "my-mcp-server") {
		t.Errorf("expected server command in config JSON, got: %s", configJSON)
	}
}

func TestBuildCommandWithExtraArgsBoolFlag(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		ExtraArgs: map[string]*string{
			"debug-to-stderr": nil,
		},
	})
	assertContainsArg(t, cmd, "--debug-to-stderr")
}

func TestBuildCommandWithExtraArgsValue(t *testing.T) {
	val := "custom-value"
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		ExtraArgs: map[string]*string{
			"custom-flag": &val,
		},
	})
	assertContainsFlag(t, cmd, "--custom-flag", "custom-value")
}

func TestBuildCommandWithThinkingAdaptive(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		Thinking: &ThinkingConfig{Type: "adaptive"},
	})
	assertContainsFlag(t, cmd, "--max-thinking-tokens", "32000")
}

func TestBuildCommandWithThinkingEnabled(t *testing.T) {
	budget := 10000
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		Thinking: &ThinkingConfig{Type: "enabled", BudgetTokens: &budget},
	})
	assertContainsFlag(t, cmd, "--max-thinking-tokens", "10000")
}

func TestBuildCommandWithThinkingDisabled(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		Thinking: &ThinkingConfig{Type: "disabled"},
	})
	assertContainsFlag(t, cmd, "--max-thinking-tokens", "0")
}

func TestBuildCommandWithEffort(t *testing.T) {
	effort := EffortHigh
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		Effort: &effort,
	})
	assertContainsFlag(t, cmd, "--effort", "high")
}

func TestBuildCommandWithPlugins(t *testing.T) {
	cmd := buildTestCommand(t, ClaudeAgentOptions{
		Plugins: []SdkPluginConfig{
			{Type: "local", Path: "/path/to/plugin"},
		},
	})
	assertContainsFlag(t, cmd, "--plugin-dir", "/path/to/plugin")
}

// Helper functions

func assertContainsFlag(t *testing.T, cmd []string, flag, value string) {
	t.Helper()
	idx := indexOf(cmd, flag)
	if idx < 0 {
		t.Errorf("command missing flag %s (cmd: %v)", flag, cmd)
		return
	}
	if idx+1 >= len(cmd) {
		t.Errorf("flag %s has no value", flag)
		return
	}
	if cmd[idx+1] != value {
		t.Errorf("flag %s: expected value %q, got %q", flag, value, cmd[idx+1])
	}
}

func assertContainsArg(t *testing.T, cmd []string, arg string) {
	t.Helper()
	if indexOf(cmd, arg) < 0 {
		t.Errorf("command missing arg %s (cmd: %v)", arg, cmd)
	}
}

func indexOf(slice []string, item string) int {
	for i, s := range slice {
		if s == item {
			return i
		}
	}
	return -1
}
