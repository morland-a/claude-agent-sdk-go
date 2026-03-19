// Playground is an interactive CLI app that demonstrates the Claude Agent SDK for Go.
//
// It provides multiple modes:
//
//	playground query    "prompt"          — One-shot query
//	playground chat                       — Interactive multi-turn conversation
//	playground tools                      — Demo with MCP calculator tools
//	playground sessions                   — List recent sessions
//	playground session  <id>              — Show messages from a session
//
// Run with -h for full usage.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/signal"
	"strings"
	"time"

	claude "github.com/anthropics/claude-agent-sdk-go"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	cmd := os.Args[1]

	switch cmd {
	case "query":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: playground query \"your prompt here\"")
			os.Exit(1)
		}
		prompt := strings.Join(os.Args[2:], " ")
		runQuery(ctx, prompt)

	case "chat":
		runChat(ctx)

	case "tools":
		runTools(ctx)

	case "sessions":
		runListSessions(ctx)

	case "session":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "Usage: playground session <session-id>")
			os.Exit(1)
		}
		runShowSession(ctx, os.Args[2])

	case "-h", "--help", "help":
		printUsage()

	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`Claude Agent SDK — Playground

Usage:
  playground query  "prompt"     Send a one-shot query
  playground chat                Interactive multi-turn conversation
  playground tools               Demo with MCP calculator tools
  playground sessions            List recent Claude sessions
  playground session <id>        Show messages from a session

Environment:
  CLAUDE_MODEL                   Override the model (e.g. claude-sonnet-4-5-20250514)
  CLAUDE_MAX_TURNS               Max conversation turns (default: unlimited)
  CLAUDE_PERMISSION_MODE         Permission mode (default, acceptEdits, plan, bypassPermissions)`)
}

// ---------------------------------------------------------------------------
// query — one-shot
// ---------------------------------------------------------------------------

func runQuery(ctx context.Context, prompt string) {
	opts := baseOptions()
	fmt.Printf("→ Sending query: %s\n\n", prompt)

	msgs, errs := claude.Query(ctx, prompt, opts)
	printMessages(msgs)

	if err := <-errs; err != nil {
		fmt.Fprintf(os.Stderr, "\nError: %v\n", err)
		os.Exit(1)
	}
}

// ---------------------------------------------------------------------------
// chat — interactive multi-turn
// ---------------------------------------------------------------------------

func runChat(ctx context.Context) {
	opts := baseOptions()
	client := claude.NewClient(opts)
	defer client.Close()

	fmt.Println("Claude Chat (type 'exit' to quit, 'interrupt' to cancel)")
	fmt.Println(strings.Repeat("─", 60))

	scanner := bufio.NewScanner(os.Stdin)

	// First turn
	fmt.Print("\nYou: ")
	if !scanner.Scan() {
		return
	}
	firstPrompt := strings.TrimSpace(scanner.Text())
	if firstPrompt == "" || firstPrompt == "exit" {
		return
	}

	if err := client.Connect(ctx, firstPrompt); err != nil {
		fmt.Fprintf(os.Stderr, "Connection error: %v\n", err)
		os.Exit(1)
	}

	// Print first response
	printMessages(client.Response(ctx))

	// Subsequent turns
	for {
		fmt.Print("\nYou: ")
		if !scanner.Scan() {
			break
		}
		input := strings.TrimSpace(scanner.Text())

		switch input {
		case "":
			continue
		case "exit", "quit":
			fmt.Println("Goodbye!")
			return
		case "interrupt":
			if err := client.Interrupt(ctx); err != nil {
				fmt.Fprintf(os.Stderr, "Interrupt error: %v\n", err)
			}
			continue
		}

		if err := client.Query(ctx, input); err != nil {
			fmt.Fprintf(os.Stderr, "Query error: %v\n", err)
			continue
		}

		printMessages(client.Response(ctx))
	}
}

// ---------------------------------------------------------------------------
// tools — MCP calculator demo
// ---------------------------------------------------------------------------

func runTools(ctx context.Context) {
	// Define calculator tools
	add := claude.NewMCPTool("add", "Add two numbers", numberPairSchema(), numHandler(func(a, b float64) float64 { return a + b }))
	subtract := claude.NewMCPTool("subtract", "Subtract b from a", numberPairSchema(), numHandler(func(a, b float64) float64 { return a - b }))
	multiply := claude.NewMCPTool("multiply", "Multiply two numbers", numberPairSchema(), numHandler(func(a, b float64) float64 { return a * b }))
	divide := claude.NewMCPTool("divide", "Divide a by b", numberPairSchema(), divideHandler)
	power := claude.NewMCPTool("power", "Raise a to the power of b", numberPairSchema(), numHandler(func(a, b float64) float64 { return math.Pow(a, b) }))
	sqrt := claude.NewMCPTool("sqrt", "Square root of a number", singleNumberSchema(), sqrtHandler)

	server := claude.CreateSDKMCPServer("calculator", "1.0.0", add, subtract, multiply, divide, power, sqrt)

	permMode := claude.PermissionModeBypassPermissions
	opts := baseOptions()
	opts.PermissionMode = &permMode
	opts.MCPServers = map[string]claude.MCPServerConfig{
		"calculator": server,
	}

	client := claude.NewClient(opts)
	defer client.Close()

	prompt := "Using only the calculator tools, compute: (42 + 58) * 3 - sqrt(144) and show your work step by step."
	fmt.Printf("→ Calculator demo\n→ Prompt: %s\n\n", prompt)

	if err := client.Connect(ctx, prompt); err != nil {
		fmt.Fprintf(os.Stderr, "Connection error: %v\n", err)
		os.Exit(1)
	}

	for msg := range client.Response(ctx) {
		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				switch b := block.(type) {
				case *claude.TextBlock:
					fmt.Println(b.Text)
				case *claude.ToolUseBlock:
					fmt.Printf("  🔧 %s(%s)\n", b.Name, string(b.Input))
				}
			}
		case *claude.ResultMessage:
			printResult(m)
		}
	}
}

// ---------------------------------------------------------------------------
// sessions — list & show
// ---------------------------------------------------------------------------

func runListSessions(ctx context.Context) {
	cwd, _ := os.Getwd()
	limit := 20
	sessions, err := claude.ListSessions(ctx, &claude.ListSessionsOptions{
		Directory:        cwd,
		Limit:            limit,
		IncludeWorktrees: true,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(sessions) == 0 {
		fmt.Println("No sessions found.")
		return
	}

	fmt.Printf("Recent sessions (showing up to %d):\n\n", limit)
	for _, s := range sessions {
		t := time.UnixMilli(s.LastModified)
		age := time.Since(t).Round(time.Minute)
		fmt.Printf("  %s  %-40s  %s ago\n", s.SessionID[:8], truncate(s.Summary, 40), age)
	}
	fmt.Printf("\nUse: playground session <full-id> to view messages\n")
}

func runShowSession(ctx context.Context, sessionID string) {
	cwd, _ := os.Getwd()
	messages, err := claude.GetSessionMessages(ctx, sessionID, &claude.GetSessionMessagesOptions{
		Directory: cwd,
		Limit:     50,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if len(messages) == 0 {
		fmt.Println("No messages found for this session.")
		return
	}

	fmt.Printf("Session %s — %d messages:\n\n", sessionID[:8], len(messages))

	for _, msg := range messages {
		role := "👤 User"
		if msg.Type == "assistant" {
			role = "🤖 Assistant"
		}

		// Extract text content from the message
		text := extractMessageText(msg.Message)
		if text == "" {
			text = "(non-text content)"
		}

		fmt.Printf("%s:\n%s\n\n", role, text)
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func baseOptions() *claude.ClaudeAgentOptions {
	opts := &claude.ClaudeAgentOptions{}

	if model := os.Getenv("CLAUDE_MODEL"); model != "" {
		opts.Model = model
	}
	if mode := os.Getenv("CLAUDE_PERMISSION_MODE"); mode != "" {
		opts.PermissionMode = &mode
	}

	// Show stderr debug output
	opts.Stderr = func(line string) {
		if os.Getenv("CLAUDE_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "[stderr] %s\n", line)
		}
	}

	return opts
}

func printMessages(msgs <-chan claude.Message) {
	for msg := range msgs {
		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				switch b := block.(type) {
				case *claude.TextBlock:
					fmt.Print(b.Text)
				case *claude.ThinkingBlock:
					if os.Getenv("CLAUDE_SHOW_THINKING") != "" {
						fmt.Printf("\n<thinking>\n%s\n</thinking>\n", b.Thinking)
					}
				case *claude.ToolUseBlock:
					fmt.Printf("\n🔧 Tool: %s\n   Input: %s\n", b.Name, string(b.Input))
				case *claude.ToolResultBlock:
					content := string(b.Content)
					if len(content) > 200 {
						content = content[:200] + "..."
					}
					isErr := b.IsError != nil && *b.IsError
					if isErr {
						fmt.Printf("   ❌ Error: %s\n", content)
					} else {
						fmt.Printf("   ✅ Result: %s\n", content)
					}
				}
			}
		case *claude.ResultMessage:
			fmt.Println()
			printResult(m)
		case *claude.SystemMessage:
			if m.Subtype == "task_started" {
				fmt.Println("\n⏳ Task started...")
			}
		}
	}
}

func printResult(m *claude.ResultMessage) {
	fmt.Println(strings.Repeat("─", 40))
	fmt.Printf("Session: %s\n", m.SessionID)
	fmt.Printf("Turns:   %d\n", m.NumTurns)
	fmt.Printf("Time:    %dms\n", m.DurationMS)
	if m.TotalCostUSD != nil {
		fmt.Printf("Cost:    $%.4f\n", *m.TotalCostUSD)
	}
	if m.IsError {
		fmt.Println("Status:  ❌ Error")
	}
}

func extractMessageText(msg any) string {
	msgMap, ok := msg.(map[string]any)
	if !ok {
		return ""
	}
	content := msgMap["content"]
	switch c := content.(type) {
	case string:
		return c
	case []any:
		var parts []string
		for _, block := range c {
			blockMap, ok := block.(map[string]any)
			if !ok {
				continue
			}
			if blockMap["type"] == "text" {
				if text, ok := blockMap["text"].(string); ok {
					parts = append(parts, text)
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func truncate(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}

// --- MCP tool helpers ---

func numberPairSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"a": map[string]any{"type": "number", "description": "First number"},
			"b": map[string]any{"type": "number", "description": "Second number"},
		},
		"required": []string{"a", "b"},
	}
}

func singleNumberSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"a": map[string]any{"type": "number", "description": "The number"},
		},
		"required": []string{"a"},
	}
}

type numPairInput struct {
	A float64 `json:"a"`
	B float64 `json:"b"`
}

type singleNumInput struct {
	A float64 `json:"a"`
}

func numHandler(op func(a, b float64) float64) func(ctx context.Context, input json.RawMessage) (string, error) {
	return func(_ context.Context, input json.RawMessage) (string, error) {
		var p numPairInput
		if err := json.Unmarshal(input, &p); err != nil {
			return "", fmt.Errorf("invalid input: %w", err)
		}
		result := op(p.A, p.B)
		return fmt.Sprintf("%g", result), nil
	}
}

func divideHandler(_ context.Context, input json.RawMessage) (string, error) {
	var p numPairInput
	if err := json.Unmarshal(input, &p); err != nil {
		return "", fmt.Errorf("invalid input: %w", err)
	}
	if p.B == 0 {
		return "", fmt.Errorf("division by zero")
	}
	return fmt.Sprintf("%g", p.A/p.B), nil
}

func sqrtHandler(_ context.Context, input json.RawMessage) (string, error) {
	var p singleNumInput
	if err := json.Unmarshal(input, &p); err != nil {
		return "", fmt.Errorf("invalid input: %w", err)
	}
	if p.A < 0 {
		return "", fmt.Errorf("cannot take square root of negative number")
	}
	return fmt.Sprintf("%g", math.Sqrt(p.A)), nil
}
