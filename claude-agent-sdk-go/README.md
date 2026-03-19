# Claude Agent SDK for Go

A Go SDK for interacting with [Claude Code](https://claude.ai/code) via its CLI subprocess. This is a Go port of the official [Python SDK](https://github.com/anthropics/claude-agent-sdk-python).

## Requirements

- Go 1.21+
- [Claude Code CLI](https://docs.anthropic.com/en/docs/claude-code) installed (`npm install -g @anthropic-ai/claude-code`)

## Installation

```bash
go get github.com/anthropics/claude-agent-sdk-go
```

## Quick Start

```go
package main

import (
    "context"
    "fmt"
    "log"

    sdk "github.com/anthropics/claude-agent-sdk-go"
)

func main() {
    ctx := context.Background()

    msgs, errc := sdk.Query(ctx, "What is 2 + 2?", nil)
    for msg := range msgs {
        switch m := msg.(type) {
        case sdk.AssistantMessage:
            for _, block := range m.Content {
                if tb, ok := block.(sdk.TextBlock); ok {
                    fmt.Println(tb.Text)
                }
            }
        case sdk.ResultMessage:
            if m.TotalCostUSD != nil {
                fmt.Printf("Cost: $%.6f USD\n", *m.TotalCostUSD)
            }
        }
    }
    if err := <-errc; err != nil {
        log.Fatal(err)
    }
}
```

## Usage

### One-Shot Query (`Query`)

Use `Query` for simple, stateless requests:

```go
opts := &sdk.ClaudeAgentOptions{
    MaxTurns:     5,
    SystemPrompt: strPtr("You are a helpful assistant."),
    Model:        "claude-opus-4-5",
    AllowedTools: []string{"Read", "Write"},
}

msgs, errc := sdk.Query(ctx, "List all Go files in the current directory", opts)
for msg := range msgs {
    switch m := msg.(type) {
    case sdk.AssistantMessage:
        for _, block := range m.Content {
            switch b := block.(type) {
            case sdk.TextBlock:
                fmt.Println(b.Text)
            case sdk.ToolUseBlock:
                fmt.Printf("[Tool: %s]\n", b.Name)
            }
        }
    case sdk.ResultMessage:
        fmt.Printf("Turns: %d, Error: %v\n", m.NumTurns, m.IsError)
    }
}
if err := <-errc; err != nil {
    log.Fatal(err)
}

func strPtr(s string) *string { return &s }
```

### Interactive Client (`ClaudeSDKClient`)

Use `ClaudeSDKClient` for multi-turn conversations:

```go
client := sdk.NewClaudeSDKClient(&sdk.ClaudeAgentOptions{
    MaxTurns: 10,
})

ctx := context.Background()
if err := client.Connect(ctx, "Hello! Let's work on some code."); err != nil {
    log.Fatal(err)
}
defer client.Disconnect()

// Receive the first response
for msg := range client.ReceiveResponse(ctx) {
    switch m := msg.(type) {
    case sdk.AssistantMessage:
        for _, block := range m.Content {
            if tb, ok := block.(sdk.TextBlock); ok {
                fmt.Println(tb.Text)
            }
        }
    case sdk.ResultMessage:
        fmt.Printf("Done. Turns: %d\n", m.NumTurns)
    }
}

// Send a follow-up
if err := client.Query(ctx, "Now refactor it for better performance."); err != nil {
    log.Fatal(err)
}
for msg := range client.ReceiveResponse(ctx) {
    // handle second response
    _ = msg
}
```

### Configuration Options

```go
budget := 1.00
opts := &sdk.ClaudeAgentOptions{
    // Tools
    Tools:           []string{"Read", "Write", "Edit", "Bash"},
    AllowedTools:    []string{"Read"},         // Extra tools to allow
    DisallowedTools: []string{"WebSearch"},    // Block specific tools

    // System prompt
    SystemPrompt: strPtr("You are an expert Go developer."),

    // Model
    Model:         "claude-opus-4-5",
    FallbackModel: "claude-sonnet-4-5",

    // Session control
    MaxTurns:             10,
    MaxBudgetUSD:         &budget,
    ContinueConversation: false,           // Resume most recent session
    Resume:               "session-uuid",  // Resume specific session

    // Working directory
    Cwd: "/path/to/project",

    // Permission mode: "default", "acceptEdits", "plan", "bypassPermissions"
    PermissionMode: sdk.PermissionModeAcceptEdits,

    // Environment variables for the CLI process
    Env: map[string]string{"MY_VAR": "value"},

    // Stderr callback
    Stderr: func(line string) { log.Println("stderr:", line) },

    // Partial message streaming
    IncludePartialMessages: true,

    // Extended thinking
    Thinking: &sdk.ThinkingConfig{Type: "enabled", BudgetTokens: 10000},

    // Effort level
    Effort: "high",
}
```

### Message Types

All messages implement the `Message` interface. Use type switches to handle them:

```go
for msg := range msgs {
    switch m := msg.(type) {
    case sdk.UserMessage:
        // Message from the user (may be string or []ContentBlock)
        fmt.Printf("User: %v\n", m.Content)

    case sdk.AssistantMessage:
        // Response from Claude
        for _, block := range m.Content {
            switch b := block.(type) {
            case sdk.TextBlock:
                fmt.Println(b.Text)
            case sdk.ThinkingBlock:
                fmt.Println("[thinking]", b.Thinking)
            case sdk.ToolUseBlock:
                fmt.Printf("[tool %s(%v)]\n", b.Name, b.Input)
            case sdk.ToolResultBlock:
                fmt.Printf("[result for %s]\n", b.ToolUseID)
            }
        }

    case sdk.SystemMessage:
        fmt.Printf("System[%s]: %v\n", m.Subtype, m.Data)

    case *sdk.TaskStartedMessage:
        fmt.Printf("Task started: %s\n", m.Description)

    case *sdk.TaskProgressMessage:
        fmt.Printf("Task progress: %s (tokens: %d)\n", m.Description, m.Usage.TotalTokens)

    case *sdk.TaskNotificationMessage:
        fmt.Printf("Task %s: %s\n", m.Status, m.Summary)

    case sdk.ResultMessage:
        fmt.Printf("Result: turns=%d, error=%v\n", m.NumTurns, m.IsError)
        if m.TotalCostUSD != nil {
            fmt.Printf("Cost: $%.6f\n", *m.TotalCostUSD)
        }

    case sdk.StreamEvent:
        // Partial message delta (when IncludePartialMessages=true)
        fmt.Printf("Stream event: %v\n", m.Event)

    case sdk.RateLimitEvent:
        fmt.Printf("Rate limit: %s\n", m.RateLimitInfo.Status)
    }
}
```

### Session Management

```go
// List recent sessions
sessions, err := sdk.ListSessions("", 10, false)
if err != nil {
    log.Fatal(err)
}
for _, s := range sessions {
    fmt.Printf("%s: %s (modified: %d)\n", s.SessionID, s.Summary, s.LastModified)
}

// List sessions for a specific project directory
sessions, err = sdk.ListSessions("/path/to/project", 0, true)

// Get messages from a session
messages, err := sdk.GetSessionMessages("session-uuid", "", 50, 0)
for _, m := range messages {
    fmt.Printf("[%s] %v\n", m.Type, m.Message)
}

// Rename a session
err = sdk.RenameSession("session-uuid", "My Project Session", "")

// Tag a session
err = sdk.TagSession("session-uuid", "important", "")
```

### Error Handling

```go
msgs, errc := sdk.Query(ctx, "Hello", nil)
for msg := range msgs {
    _ = msg
}
if err := <-errc; err != nil {
    switch e := err.(type) {
    case *sdk.CLINotFoundError:
        log.Fatalf("Claude Code CLI not found: %v", e)
    case *sdk.CLIConnectionError:
        log.Fatalf("Connection error: %v", e)
    case *sdk.ProcessError:
        log.Fatalf("Process failed (exit %d): %v", e.ExitCode, e)
    case *sdk.CLIJSONDecodeError:
        log.Fatalf("JSON parse error: %v", e)
    case *sdk.MessageParseError:
        log.Fatalf("Message parse error: %v", e)
    default:
        log.Fatalf("Unknown error: %v", err)
    }
}
```

### MCP Servers

```go
opts := &sdk.ClaudeAgentOptions{
    MCPServers: map[string]sdk.McpServerConfig{
        "my-server": {
            "type":    "stdio",
            "command": "my-mcp-server",
            "args":    []any{"--port", "8080"},
        },
        "remote-server": {
            "type": "sse",
            "url":  "https://mcp.example.com/sse",
        },
    },
}
```

### Agents

```go
opts := &sdk.ClaudeAgentOptions{
    Agents: map[string]sdk.AgentDefinition{
        "code-reviewer": {
            Description: "Reviews Go code for best practices",
            Prompt:      "You are an expert Go code reviewer.",
            Tools:       []string{"Read", "Grep"},
            Model:       "sonnet",
        },
        "tester": {
            Description: "Writes tests for Go code",
            Prompt:      "You write comprehensive Go tests.",
            Tools:       []string{"Read", "Write", "Bash"},
        },
    },
}
```

### Client Control Methods

```go
client := sdk.NewClaudeSDKClient(nil)
_ = client.Connect(ctx, "Start working")

// Interrupt the current task
_ = client.Interrupt(ctx)

// Change permission mode
_ = client.SetPermissionMode(ctx, sdk.PermissionModeAcceptEdits)

// Change model mid-session
_ = client.SetModel(ctx, "claude-sonnet-4-5")

// Reconnect a failed MCP server
_ = client.ReconnectMCPServer(ctx, "my-server")

// Enable/disable an MCP server
_ = client.ToggleMCPServer(ctx, "my-server", false)

// Stop a running task
_ = client.StopTask(ctx, "task-id-123")

// Rewind files to state at a specific message
_ = client.RewindFiles(ctx, "user-message-uuid")
```

## Architecture

```
claude-agent-sdk-go/
├── types.go           — All public types (messages, options, content blocks)
├── errors.go          — Error types (CLINotFoundError, ProcessError, etc.)
├── message_parser.go  — Parses raw CLI JSON into typed Message values
├── query.go           — Query() and QueryStream() one-shot functions
├── client.go          — ClaudeSDKClient for interactive multi-turn sessions
├── sessions.go        — Session listing and message retrieval
├── transport_factory.go — Converts options to transport config
└── internal/
    └── transport/
        ├── transport.go       — Transport interface
        ├── config.go          — TransportConfig (avoids import cycles)
        └── subprocess_cli.go  — CLI subprocess implementation
```

## Development

```bash
# Build
go build ./...

# Run tests
go test ./...

# Run tests with verbose output
go test -v ./...

# Vet
go vet ./...
```

## License

Apache 2.0 — see [LICENSE](LICENSE).
