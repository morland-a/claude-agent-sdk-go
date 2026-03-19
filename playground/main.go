package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	sdk "github.com/anthropics/claude-agent-sdk-go"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "query":
		runQuery()
	case "chat":
		runChat()
	case "sessions":
		runSessions()
	case "stream":
		runStream()
	case "mcp":
		runMCP()
	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`Claude Agent SDK - Go Playground

Usage:
  go run main.go <command>

Commands:
  query     — Simple one-shot query (asks Claude about Go channels)
  chat      — Multi-turn interactive chat session
  sessions  — List recent Claude Code sessions
  stream    — Query with partial message streaming enabled
  mcp       — MCP server demo using @modelcontextprotocol/server-filesystem
`)
}

// ─────────────────────────────────────────────
// 1. Simple one-shot query
// ─────────────────────────────────────────────

func runQuery() {
	fmt.Println("═══════════════════════════════════════")
	fmt.Println(" One-Shot Query Demo")
	fmt.Println("═══════════════════════════════════════")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	prompt := "Explain what a Go channel is in 2-3 sentences, then show a minimal example."

	systemPrompt := "You are a concise Go programming tutor. Keep responses brief."
	opts := &sdk.ClaudeAgentOptions{
		SystemPrompt: &systemPrompt,
		MaxTurns:     3,
	}

	fmt.Printf("\n📤 Prompt: %s\n\n", prompt)
	fmt.Println("📥 Response:")
	fmt.Println(strings.Repeat("─", 40))

	msgs, errc := sdk.Query(ctx, prompt, opts)

	for msg := range msgs {
		switch m := msg.(type) {
		case sdk.AssistantMessage:
			for _, block := range m.Content {
				switch b := block.(type) {
				case sdk.TextBlock:
					fmt.Print(b.Text)
				case sdk.ToolUseBlock:
					fmt.Printf("\n🔧 [Tool: %s]\n", b.Name)
				case sdk.ToolResultBlock:
					fmt.Printf("✅ [Tool result for %s]\n", b.ToolUseID)
				}
			}
			fmt.Println()

		case sdk.ResultMessage:
			fmt.Println(strings.Repeat("─", 40))
			fmt.Printf("\n📊 Summary:\n")
			fmt.Printf("   Turns:       %d\n", m.NumTurns)
			fmt.Printf("   Duration:    %dms\n", m.DurationMs)
			fmt.Printf("   Session ID:  %s\n", m.SessionID)
			if m.TotalCostUSD != nil {
				fmt.Printf("   Cost:        $%.6f USD\n", *m.TotalCostUSD)
			}
			if m.IsError {
				fmt.Printf("   ⚠️  Error: %s\n", m.StopReason)
			}

		case sdk.SystemMessage:
			fmt.Printf("ℹ️  [System: %s]\n", m.Subtype)

		case *sdk.TaskStartedMessage:
			fmt.Printf("🚀 Task started: %s\n", m.Description)

		case sdk.RateLimitEvent:
			fmt.Printf("⚠️  Rate limit: %s\n", m.RateLimitInfo.Status)
		}
	}

	if err := <-errc; err != nil {
		handleError(err)
	}
}

// ─────────────────────────────────────────────
// 2. Multi-turn chat
// ─────────────────────────────────────────────

func runChat() {
	fmt.Println("═══════════════════════════════════════")
	fmt.Println(" Multi-Turn Chat Demo")
	fmt.Println("═══════════════════════════════════════")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	systemPrompt := "You are a helpful Go programming assistant. Be concise."
	client := sdk.NewClaudeSDKClient(&sdk.ClaudeAgentOptions{
		SystemPrompt: &systemPrompt,
		MaxTurns:     5,
	})

	// Turn 1
	turn1 := "What are the three most important Go concurrency primitives?"
	fmt.Printf("\n👤 Turn 1: %s\n", turn1)
	fmt.Println(strings.Repeat("─", 40))

	if err := client.Connect(ctx, turn1); err != nil {
		handleError(err)
		return
	}
	defer client.Disconnect()

	printResponse(ctx, client)

	// Turn 2
	turn2 := "Give me a code example using two of those primitives together."
	fmt.Printf("\n👤 Turn 2: %s\n", turn2)
	fmt.Println(strings.Repeat("─", 40))

	if err := client.Query(ctx, turn2); err != nil {
		handleError(err)
		return
	}
	printResponse(ctx, client)

	// Turn 3
	turn3 := "What's a common mistake beginners make with goroutines?"
	fmt.Printf("\n👤 Turn 3: %s\n", turn3)
	fmt.Println(strings.Repeat("─", 40))

	if err := client.Query(ctx, turn3); err != nil {
		handleError(err)
		return
	}
	printResponse(ctx, client)
}

func printResponse(ctx context.Context, client *sdk.ClaudeSDKClient) {
	for msg := range client.ReceiveResponse(ctx) {
		switch m := msg.(type) {
		case sdk.AssistantMessage:
			for _, block := range m.Content {
				if tb, ok := block.(sdk.TextBlock); ok {
					fmt.Println(tb.Text)
				}
			}
		case sdk.ResultMessage:
			fmt.Printf("\n[Turns: %d | Duration: %dms]\n", m.NumTurns, m.DurationMs)
			if m.TotalCostUSD != nil {
				fmt.Printf("[Cost so far: $%.6f]\n", *m.TotalCostUSD)
			}
		}
	}
}

// ─────────────────────────────────────────────
// 3. Session listing
// ─────────────────────────────────────────────

func runSessions() {
	fmt.Println("═══════════════════════════════════════")
	fmt.Println(" Recent Sessions")
	fmt.Println("═══════════════════════════════════════")

	sessions, err := sdk.ListSessions("", 10, false)
	if err != nil {
		log.Printf("Error listing sessions: %v", err)
		return
	}

	if len(sessions) == 0 {
		fmt.Println("\nNo sessions found. Run 'query' or 'chat' first!")
		return
	}

	fmt.Printf("\nFound %d sessions:\n\n", len(sessions))
	for i, s := range sessions {
		modTime := time.UnixMilli(s.LastModified).Format("2006-01-02 15:04")
		fmt.Printf("%2d. %s\n", i+1, s.Summary)
		fmt.Printf("    ID:       %s\n", s.SessionID)
		fmt.Printf("    Modified: %s\n", modTime)
		fmt.Printf("    Size:     %d bytes\n", s.FileSize)
		if s.Cwd != "" {
			fmt.Printf("    Cwd:      %s\n", s.Cwd)
		}
		if s.GitBranch != "" {
			fmt.Printf("    Branch:   %s\n", s.GitBranch)
		}
		fmt.Println()
	}

	// Show messages from most recent session
	if len(sessions) > 0 {
		fmt.Printf("Messages from most recent session (%s):\n", sessions[0].SessionID[:8]+"...")
		fmt.Println(strings.Repeat("─", 40))

		messages, err := sdk.GetSessionMessages(sessions[0].SessionID, "", 5, 0)
		if err != nil {
			fmt.Printf("Could not load messages: %v\n", err)
			return
		}

		if len(messages) == 0 {
			fmt.Println("(no messages found)")
			return
		}

		for _, m := range messages {
			role := "👤 User"
			if m.Type == "assistant" {
				role = "🤖 Assistant"
			}
			content := extractContent(m.Message)
			if len(content) > 120 {
				content = content[:120] + "..."
			}
			fmt.Printf("%s: %s\n\n", role, content)
		}
	}
}

func extractContent(msg any) string {
	m, ok := msg.(map[string]any)
	if !ok {
		return fmt.Sprintf("%v", msg)
	}
	switch c := m["content"].(type) {
	case string:
		return c
	case []any:
		for _, block := range c {
			if b, ok := block.(map[string]any); ok {
				if b["type"] == "text" {
					if t, ok := b["text"].(string); ok {
						return t
					}
				}
			}
		}
	}
	return "(no text content)"
}

// ─────────────────────────────────────────────
// 4. Streaming partial messages
// ─────────────────────────────────────────────

func runStream() {
	fmt.Println("═══════════════════════════════════════")
	fmt.Println(" Streaming Mode Demo")
	fmt.Println("═══════════════════════════════════════")
	fmt.Println("(Shows stream events as they arrive)\n")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	systemPrompt := "You are a concise assistant."
	opts := &sdk.ClaudeAgentOptions{
		SystemPrompt:           &systemPrompt,
		MaxTurns:               2,
		IncludePartialMessages: true,
	}

	prompt := "Write a haiku about Go programming."
	fmt.Printf("📤 Prompt: %s\n\n", prompt)

	msgs, errc := sdk.Query(ctx, prompt, opts)

	streamCount := 0
	for msg := range msgs {
		switch m := msg.(type) {
		case sdk.StreamEvent:
			streamCount++
			if streamCount <= 3 {
				fmt.Printf("⚡ Stream event #%d: type=%v\n", streamCount, m.Event["type"])
			} else if streamCount == 4 {
				fmt.Println("   ... (more stream events) ...")
			}
		case sdk.AssistantMessage:
			fmt.Println("\n📥 Final response:")
			fmt.Println(strings.Repeat("─", 40))
			for _, block := range m.Content {
				if tb, ok := block.(sdk.TextBlock); ok {
					fmt.Println(tb.Text)
				}
			}
		case sdk.ResultMessage:
			fmt.Println(strings.Repeat("─", 40))
			fmt.Printf("Stream events received: %d\n", streamCount)
			fmt.Printf("Turns: %d | Duration: %dms\n", m.NumTurns, m.DurationMs)
		}
	}

	if err := <-errc; err != nil {
		handleError(err)
	}
}

// ─────────────────────────────────────────────
// 5. MCP server demo
// ─────────────────────────────────────────────

// runMCP demonstrates using an external MCP server.
// It spins up @modelcontextprotocol/server-filesystem via npx,
// giving Claude access to read files in the current working directory.
func runMCP() {
	fmt.Println("═══════════════════════════════════════")
	fmt.Println(" MCP Server Demo")
	fmt.Println(" (using @modelcontextprotocol/server-filesystem)")
	fmt.Println("═══════════════════════════════════════")

	cwd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("\n📁 Exposing directory to Claude via MCP: %s\n", cwd)
	fmt.Println("\nThe filesystem MCP server gives Claude tools to:")
	fmt.Println("  • read_file       — read the contents of a file")
	fmt.Println("  • list_directory  — list files in a directory")
	fmt.Println("  • search_files    — search for files by name/pattern")
	fmt.Println("  • get_file_info   — get metadata about a file")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	// The filesystem MCP server takes directory paths as positional args.
	// We give it the current working directory.
	prompt := "What Go files are in the current directory? " +
		"Use the filesystem MCP tools to list them, then read main.go and give me a one-sentence summary of what it does."

	systemPrompt := "You are a helpful assistant with access to the local filesystem via MCP tools. Be concise."

	opts := &sdk.ClaudeAgentOptions{
		SystemPrompt: &systemPrompt,
		MaxTurns:     5,
		// Wire up the MCP filesystem server via npx
		MCPServers: map[string]sdk.McpServerConfig{
			"filesystem": {
				"type":    "stdio",
				"command": "npx",
				"args": []any{
					"-y",
					"@modelcontextprotocol/server-filesystem",
					cwd, // directories this server can access
				},
			},
		},
		// Allow the MCP tool names (prefixed with "mcp__filesystem__")
		PermissionMode: sdk.PermissionModeBypassPermissions,
		// Log any CLI stderr so we can see the MCP server starting up
		Stderr: func(line string) {
			if strings.Contains(line, "error") || strings.Contains(line, "Error") {
				fmt.Printf("  [stderr] %s\n", line)
			}
		},
	}

	fmt.Printf("\n📤 Prompt: %s\n\n", prompt)
	fmt.Println("📥 Response:")
	fmt.Println(strings.Repeat("─", 40))

	msgs, errc := sdk.Query(ctx, prompt, opts)

	toolsUsed := []string{}
	for msg := range msgs {
		switch m := msg.(type) {
		case sdk.AssistantMessage:
			for _, block := range m.Content {
				switch b := block.(type) {
				case sdk.TextBlock:
					fmt.Print(b.Text)
				case sdk.ToolUseBlock:
					toolsUsed = append(toolsUsed, b.Name)
					fmt.Printf("\n🔧 [Calling MCP tool: %s]\n", b.Name)
					// Show input summary
					for k, v := range b.Input {
						vStr := fmt.Sprintf("%v", v)
						if len(vStr) > 80 {
							vStr = vStr[:80] + "..."
						}
						fmt.Printf("   %s: %s\n", k, vStr)
					}
				case sdk.ToolResultBlock:
					content := fmt.Sprintf("%v", b.Content)
					if len(content) > 200 {
						content = content[:200] + "..."
					}
					isErr := b.IsError != nil && *b.IsError
					if isErr {
						fmt.Printf("❌ [Tool error: %s]\n", content)
					} else {
						fmt.Printf("✅ [Tool result: %d chars]\n", len(fmt.Sprintf("%v", b.Content)))
					}
				}
			}
			fmt.Println()

		case sdk.UserMessage:
			// Tool results come back as user messages in some flows; skip printing
		case sdk.ResultMessage:
			fmt.Println(strings.Repeat("─", 40))
			fmt.Printf("\n📊 Summary:\n")
			fmt.Printf("   Turns:    %d\n", m.NumTurns)
			fmt.Printf("   Duration: %dms\n", m.DurationMs)
			if m.TotalCostUSD != nil {
				fmt.Printf("   Cost:     $%.6f USD\n", *m.TotalCostUSD)
			}
			if len(toolsUsed) > 0 {
				fmt.Printf("   MCP tools used: %s\n", strings.Join(toolsUsed, ", "))
			}
			if m.IsError {
				fmt.Printf("   ⚠️  Error: %s\n", m.StopReason)
			}

		case sdk.SystemMessage:
			// e.g. MCP connection status messages
			if m.Subtype != "" {
				fmt.Printf("ℹ️  [System: %s]\n", m.Subtype)
			}

		case sdk.RateLimitEvent:
			fmt.Printf("⚠️  Rate limit: %s\n", m.RateLimitInfo.Status)
		}
	}

	if err := <-errc; err != nil {
		handleError(err)
	}
}

// ─────────────────────────────────────────────
// Error handler
// ─────────────────────────────────────────────

func handleError(err error) {
	switch e := err.(type) {
	case *sdk.CLINotFoundError:
		fmt.Fprintf(os.Stderr, "\n❌ Claude Code CLI not found!\n%v\n", e)
		fmt.Fprintln(os.Stderr, "\nInstall it with: npm install -g @anthropic-ai/claude-code")
	case *sdk.CLIConnectionError:
		fmt.Fprintf(os.Stderr, "\n❌ Connection error: %v\n", e)
	case *sdk.ProcessError:
		fmt.Fprintf(os.Stderr, "\n❌ Process error (exit %d): %v\n", e.ExitCode, e)
	case *sdk.CLIJSONDecodeError:
		fmt.Fprintf(os.Stderr, "\n❌ JSON decode error: %v\n", e)
	default:
		if err == context.DeadlineExceeded {
			fmt.Fprintln(os.Stderr, "\n⏰ Request timed out")
		} else {
			fmt.Fprintf(os.Stderr, "\n❌ Error: %v\n", err)
		}
	}
	os.Exit(1)
}
