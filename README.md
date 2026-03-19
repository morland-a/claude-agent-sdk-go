# Claude Agent SDK for Go

[![Go Reference](https://pkg.go.dev/badge/github.com/anthropics/claude-agent-sdk-go.svg)](https://pkg.go.dev/github.com/anthropics/claude-agent-sdk-go)

Official Go SDK for building AI agents with Claude Code. This SDK provides a programmatic interface to Claude Code, enabling you to build applications that leverage Claude's capabilities including tool use, multi-turn conversations, and MCP (Model Context Protocol) servers.

## Installation

```bash
go get github.com/anthropics/claude-agent-sdk-go
```

**Prerequisites:**

- Go 1.22+
- Claude Code CLI installed: `npm install -g @anthropic-ai/claude-code`

If you have Claude Code installed in a non-standard location, you can specify the path via `ClaudeAgentOptions`:

```go
opts := &claude.ClaudeAgentOptions{
    CLIPath: "/path/to/claude",
}
```

## Quick Start

### One-Shot Query

The simplest way to use the SDK is with the `Query` function, which sends a single prompt and streams back messages:

```go
package main

import (
	"context"
	"fmt"

	claude "github.com/anthropics/claude-agent-sdk-go"
)

func main() {
	msgs, errs := claude.Query(context.Background(), "What is 2+2?", nil)

	for msg := range msgs {
		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				if tb, ok := block.(*claude.TextBlock); ok {
					fmt.Println(tb.Text)
				}
			}
		case *claude.ResultMessage:
			if m.TotalCostUSD != nil {
				fmt.Printf("Cost: $%.4f\n", *m.TotalCostUSD)
			}
		}
	}

	if err := <-errs; err != nil {
		fmt.Printf("Error: %v\n", err)
	}
}
```

### Interactive Client

For multi-turn conversations, use the `Client` which maintains session state:

```go
package main

import (
	"context"
	"fmt"

	claude "github.com/anthropics/claude-agent-sdk-go"
)

func main() {
	sp := "You are a helpful assistant."
	client := claude.NewClient(&claude.ClaudeAgentOptions{
		SystemPrompt: &sp,
	})
	ctx := context.Background()

	// Start a conversation
	client.Connect(ctx, "What is the capital of France?")

	for msg := range client.Response(ctx) {
		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				if tb, ok := block.(*claude.TextBlock); ok {
					fmt.Println("Claude:", tb.Text)
				}
			}
		case *claude.ResultMessage:
			if m.TotalCostUSD != nil {
				fmt.Printf("Cost: $%.4f\n", *m.TotalCostUSD)
			}
		}
	}

	// Follow-up question in the same session
	client.Query(ctx, "What is the population of that city?")

	for msg := range client.Response(ctx) {
		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				if tb, ok := block.(*claude.TextBlock); ok {
					fmt.Println("Claude:", tb.Text)
				}
			}
		}
	}

	client.Close()
}
```

### MCP Tools

Create in-process MCP tools that Claude can invoke directly:

```go
package main

import (
	"context"
	"encoding/json"
	"fmt"

	claude "github.com/anthropics/claude-agent-sdk-go"
)

func main() {
	add := claude.NewMCPTool("add", "Add two numbers", map[string]any{
		"type": "object",
		"properties": map[string]any{
			"a": map[string]any{"type": "number"},
			"b": map[string]any{"type": "number"},
		},
		"required": []string{"a", "b"},
	}, func(ctx context.Context, input json.RawMessage) (string, error) {
		var params struct{ A, B float64 }
		json.Unmarshal(input, &params)
		return fmt.Sprintf("%g", params.A+params.B), nil
	})

	server := claude.CreateSDKMCPServer("calculator", "1.0.0", add)

	mode := claude.PermissionModeBypassPermissions
	client := claude.NewClient(&claude.ClaudeAgentOptions{
		MCPServers: map[string]claude.MCPServerConfig{
			"calculator": server,
		},
		PermissionMode: &mode,
	})

	ctx := context.Background()
	client.Connect(ctx, "What is 42 + 58?")

	for msg := range client.Response(ctx) {
		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				if tb, ok := block.(*claude.TextBlock); ok {
					fmt.Println(tb.Text)
				}
			}
		case *claude.ResultMessage:
			if m.TotalCostUSD != nil {
				fmt.Printf("Cost: $%.4f\n", *m.TotalCostUSD)
			}
		}
	}

	client.Close()
}
```

## API Reference

### Query Functions

#### `Query`

```go
func Query(ctx context.Context, prompt string, opts *ClaudeAgentOptions) (<-chan Message, <-chan error)
```

Sends a one-shot query to Claude Code and returns channels for streaming messages and errors. If `opts` is nil, default options are used.

#### `QueryWithTransport`

```go
func QueryWithTransport(ctx context.Context, prompt string, opts *ClaudeAgentOptions, transport Transport) (<-chan Message, <-chan error)
```

Like `Query`, but uses a custom transport implementation. Useful for testing or non-standard CLI configurations.

### Client

#### `NewClient`

```go
func NewClient(opts *ClaudeAgentOptions) *Client
```

Creates a new interactive client. If `opts` is nil, default options are used.

#### `Client.Connect`

```go
func (c *Client) Connect(ctx context.Context, prompt string) error
```

Starts a new conversation session with the given prompt. Must be called before `Query` or `Response`.

#### `Client.Query`

```go
func (c *Client) Query(ctx context.Context, prompt string) error
```

Sends a follow-up message in the current session.

#### `Client.Messages`

```go
func (c *Client) Messages(ctx context.Context) <-chan Message
```

Returns a channel that streams all messages from the session, including messages from all turns. The channel remains open for the lifetime of the client.

#### `Client.Response`

```go
func (c *Client) Response(ctx context.Context) <-chan Message
```

Returns a channel that streams messages for the current turn only. The channel closes when a `ResultMessage` is received.

#### `Client.Interrupt`

```go
func (c *Client) Interrupt(ctx context.Context) error
```

Interrupts the current Claude response. Claude will stop generating and you can send a new query.

#### `Client.SetPermissionMode`

```go
func (c *Client) SetPermissionMode(ctx context.Context, mode string) error
```

Changes the permission mode for the current session. Valid modes: `"default"`, `"acceptEdits"`, `"plan"`, `"bypassPermissions"`.

#### `Client.SetModel`

```go
func (c *Client) SetModel(ctx context.Context, model string) error
```

Changes the model used for the current session.

#### `Client.Disconnect`

```go
func (c *Client) Disconnect() error
```

Disconnects from the CLI process without fully closing the client.

#### `Client.Close`

```go
func (c *Client) Close() error
```

Disconnects and releases all resources.

### MCP Tools

#### `NewMCPTool`

```go
func NewMCPTool(name, description string, schema any, handler func(ctx context.Context, input json.RawMessage) (string, error)) *SdkMcpTool
```

Creates an in-process MCP tool. The handler receives the raw JSON input from Claude and returns a string result. The schema parameter can be a `json.RawMessage`, a `map[string]any`, or `nil` (defaults to an empty object schema).

#### `CreateSDKMCPServer`

```go
func CreateSDKMCPServer(name, version string, tools ...*SdkMcpTool) *MCPSdkServerConfig
```

Creates an MCP server configuration from one or more SDK tools. The returned config can be passed in `ClaudeAgentOptions.MCPServers`.

### Session Management

#### `ListSessions`

```go
func ListSessions(ctx context.Context, opts *ListSessionsOptions) ([]SDKSessionInfo, error)
```

Lists all available sessions. Returns session metadata including ID, summary, and timestamps.

#### `GetSessionMessages`

```go
func GetSessionMessages(ctx context.Context, sessionID string, opts *GetSessionMessagesOptions) ([]SessionMessage, error)
```

Retrieves messages from a specific session.

#### `RenameSession`

```go
func RenameSession(ctx context.Context, sessionID, title, directory string) error
```

Renames a session with a custom title.

#### `TagSession`

```go
func TagSession(ctx context.Context, sessionID string, tag *string, directory string) error
```

Tags a session for organization. Pass `nil` to clear the tag.

### Message Types

All message types implement the `Message` interface:

| Type | Description |
|------|-------------|
| `*UserMessage` | User input messages |
| `*AssistantMessage` | Claude's responses, containing `ContentBlock` slices |
| `*SystemMessage` | System events (init, etc.) |
| `*TaskStartedMessage` | Task started (embeds `SystemMessage`) |
| `*TaskProgressMessage` | Task progress with usage stats |
| `*TaskNotificationMessage` | Task completed/failed/stopped |
| `*ResultMessage` | Final result with cost and usage statistics |
| `*StreamEvent` | Partial message updates during streaming |
| `*RateLimitEvent` | Rate limit status changes |

### Content Block Types

All content block types implement the `ContentBlock` interface (using value receivers, so both `TextBlock` and `*TextBlock` satisfy the interface):

| Type | Description |
|------|-------------|
| `TextBlock` / `*TextBlock` | Text content (`Text` field) |
| `ThinkingBlock` / `*ThinkingBlock` | Claude's reasoning (`Thinking`, `Signature` fields) |
| `ToolUseBlock` / `*ToolUseBlock` | Tool invocation (`ID`, `Name`, `Input` fields) |
| `ToolResultBlock` / `*ToolResultBlock` | Tool execution result (`ToolUseID`, `Content` fields) |

Note: `ParseMessage` returns content blocks as pointers (`*TextBlock`, etc.), so use pointer type assertions when processing parsed messages.

## Configuration

`ClaudeAgentOptions` controls all aspects of SDK behavior. Pointer fields are used for optional values where the zero value is meaningful:

```go
sp := "You are a helpful assistant."
maxTurns := 10
maxBudget := 1.0
mode := claude.PermissionModeAcceptEdits

opts := &claude.ClaudeAgentOptions{
    // Prompt and model
    SystemPrompt:   &sp,
    Model:          "claude-sonnet-4-5",
    FallbackModel:  "claude-haiku-3-5",

    // Tool permissions
    AllowedTools:    []string{"Read", "Write", "Bash"},
    DisallowedTools: []string{"WebFetch"},
    PermissionMode:  &mode,

    // Limits
    MaxTurns:     &maxTurns,
    MaxBudgetUSD: &maxBudget,

    // Working directory
    CWD: "/path/to/project",

    // MCP servers
    MCPServers: map[string]claude.MCPServerConfig{
        "myserver": claude.MCPStdioServerConfig{
            Command: "my-mcp-server",
            Args:    []string{"--port", "8080"},
        },
    },

    // Environment variables passed to CLI
    Env: map[string]string{
        "API_KEY": "sk-...",
    },
}
```

### Key Configuration Fields

| Field | Type | Description |
|-------|------|-------------|
| `SystemPrompt` | `*string` | System prompt for Claude |
| `Model` | `string` | Model to use (e.g., `"claude-sonnet-4-5"`) |
| `FallbackModel` | `string` | Fallback model if primary is unavailable |
| `AllowedTools` | `[]string` | Tools to auto-approve |
| `DisallowedTools` | `[]string` | Tools to block |
| `PermissionMode` | `*string` | Permission handling mode |
| `MaxTurns` | `*int` | Maximum conversation turns |
| `MaxBudgetUSD` | `*float64` | Maximum cost budget in USD |
| `CWD` | `string` | Working directory for Claude |
| `CLIPath` | `string` | Custom path to Claude Code CLI |
| `MCPServers` | `map[string]MCPServerConfig` | MCP server configurations |
| `Env` | `map[string]string` | Environment variables |
| `IncludePartialMessages` | `bool` | Enable streaming partial messages |
| `ContinueConversation` | `bool` | Continue the most recent conversation |
| `Resume` | `string` | Resume a specific session by ID |
| `Effort` | `*string` | Thinking effort level (use `EffortLow`, `EffortHigh`, etc.) |
| `Thinking` | `*ThinkingConfig` | Extended thinking configuration |

## Error Handling

The SDK defines typed errors for different failure modes:

```go
msgs, errs := claude.Query(ctx, "Hello", nil)

for msg := range msgs {
    // process messages
}

if err := <-errs; err != nil {
    var notFound *claude.CLINotFoundError
    var connErr *claude.CLIConnectionError
    var procErr *claude.ProcessError
    var jsonErr *claude.CLIJSONDecodeError
    var parseErr *claude.MessageParseError

    switch {
    case errors.As(err, &notFound):
        fmt.Println("Claude Code CLI not found. Install it with: npm install -g @anthropic-ai/claude-code")
    case errors.As(err, &connErr):
        fmt.Printf("Connection failed: %v\n", connErr)
    case errors.As(err, &procErr):
        if procErr.ExitCode != nil {
            fmt.Printf("Process failed (exit code %d): %v\n", *procErr.ExitCode, procErr)
        }
    case errors.As(err, &jsonErr):
        fmt.Printf("Failed to parse JSON: %v\n", jsonErr)
    case errors.As(err, &parseErr):
        fmt.Printf("Message parse error: %v\n", parseErr)
    default:
        fmt.Printf("Unexpected error: %v\n", err)
    }
}
```

### Error Types

| Type | Description |
|------|-------------|
| `SDKError` | Base error type for all SDK errors |
| `CLIConnectionError` | Failed to connect to Claude Code |
| `CLINotFoundError` | Claude Code CLI not installed or not found |
| `ProcessError` | CLI process exited with an error (includes `ExitCode *int`) |
| `CLIJSONDecodeError` | Failed to decode JSON from CLI output |
| `MessageParseError` | Failed to parse a message from CLI output |

## MCP Servers

The SDK supports multiple MCP server types:

### Stdio Server (External Process)

```go
opts := &claude.ClaudeAgentOptions{
    MCPServers: map[string]claude.MCPServerConfig{
        "myserver": claude.MCPStdioServerConfig{
            Command: "my-mcp-server",
            Args:    []string{"--verbose"},
            Env:     map[string]string{"API_KEY": "..."},
        },
    },
}
```

### SSE Server (Server-Sent Events)

```go
opts := &claude.ClaudeAgentOptions{
    MCPServers: map[string]claude.MCPServerConfig{
        "remote": claude.MCPSSEServerConfig{
            Type:    "sse",
            URL:     "https://mcp.example.com/sse",
            Headers: map[string]string{"Authorization": "Bearer token"},
        },
    },
}
```

### HTTP Server

```go
opts := &claude.ClaudeAgentOptions{
    MCPServers: map[string]claude.MCPServerConfig{
        "api": claude.MCPHTTPServerConfig{
            Type:    "http",
            URL:     "https://mcp.example.com/api",
            Headers: map[string]string{"Authorization": "Bearer token"},
        },
    },
}
```

### SDK Server (In-Process)

```go
tool := claude.NewMCPTool("greet", "Greet a user", schema, handler)
server := claude.CreateSDKMCPServer("greeter", "1.0.0", tool)

opts := &claude.ClaudeAgentOptions{
    MCPServers: map[string]claude.MCPServerConfig{
        "greeter": server,
    },
}
```

## Session Management

List and inspect previous conversations:

```go
// List all sessions
sessions, err := claude.ListSessions(ctx, nil)
if err != nil {
    log.Fatal(err)
}

for _, s := range sessions {
    fmt.Printf("Session %s: %s (modified: %d)\n", s.SessionID, s.Summary, s.LastModified)
}

// Get messages from a session
messages, err := claude.GetSessionMessages(ctx, sessions[0].SessionID, nil)
if err != nil {
    log.Fatal(err)
}

for _, m := range messages {
    fmt.Printf("[%s] %s\n", m.Type, m.UUID)
}

// Rename and tag sessions
claude.RenameSession(ctx, "session-id", "My Important Chat", "/project/dir")
tag := "important"
claude.TagSession(ctx, "session-id", &tag, "/project/dir")
```

## Hook System

Hooks allow you to intercept and control agent behavior at specific points in the agent loop:

```go
matcher := "Bash"
opts := &claude.ClaudeAgentOptions{
    Hooks: map[claude.HookEvent][]claude.HookMatcher{
        claude.HookEventPreToolUse: {
            {
                Matcher: &matcher,
                Hooks: []claude.HookCallback{
                    func(input claude.HookInput, toolUseID string, ctx claude.HookContext) (*claude.HookJSONOutput, error) {
                        command, _ := input.ToolInput["command"].(string)
                        if strings.Contains(command, "rm -rf") {
                            deny := "deny"
                            reason := "Dangerous command blocked"
                            return &claude.HookJSONOutput{
                                Sync: &claude.SyncHookJSONOutput{
                                    HookSpecificOutput: &claude.HookSpecificOutput{
                                        HookEventName:            "PreToolUse",
                                        PermissionDecision:       &deny,
                                        PermissionDecisionReason: &reason,
                                    },
                                },
                            }, nil
                        }
                        return &claude.HookJSONOutput{}, nil
                    },
                },
            },
        },
    },
}
```

### Hook Events

| Event | Description |
|-------|-------------|
| `PreToolUse` | Before a tool is executed |
| `PostToolUse` | After a tool executes successfully |
| `PostToolUseFailure` | After a tool execution fails |
| `UserPromptSubmit` | When a user prompt is submitted |
| `Stop` | When Claude stops generating |
| `SubagentStop` | When a sub-agent stops |
| `PreCompact` | Before context compaction |
| `Notification` | On notification events |
| `SubagentStart` | When a sub-agent starts |

## Examples

See the [examples](examples/) directory for complete working examples:

- [examples/quickstart](examples/quickstart/) - Simple one-shot query
- [examples/calculator](examples/calculator/) - MCP calculator tool
- [examples/interactive](examples/interactive/) - Multi-turn conversation

## License

MIT
