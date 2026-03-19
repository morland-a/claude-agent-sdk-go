// Playground is an interactive CLI app that demonstrates the Claude Agent SDK for Go.
//
// It provides multiple modes:
//
//	playground query    "prompt"          — One-shot query
//	playground chat                       — Interactive multi-turn conversation
//	playground mcp     [subcommand]       — MCP tool demos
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
	"sync"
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

	case "mcp":
		subcmd := "calc"
		if len(os.Args) >= 3 {
			subcmd = os.Args[2]
		}
		switch subcmd {
		case "calc":
			runMCPCalc(ctx)
		case "multi":
			runMCPMultiServer(ctx)
		case "annotations":
			runMCPAnnotations(ctx)
		case "errors":
			runMCPErrors(ctx)
		case "chat":
			runMCPChat(ctx)
		case "-h", "--help", "help":
			printMCPUsage()
		default:
			fmt.Fprintf(os.Stderr, "Unknown mcp subcommand: %s\n\n", subcmd)
			printMCPUsage()
			os.Exit(1)
		}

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
  playground mcp [subcommand]    MCP tool demos (run 'mcp help' for details)
  playground sessions            List recent Claude sessions
  playground session <id>        Show messages from a session

Environment:
  CLAUDE_MODEL                   Override the model (e.g. claude-sonnet-4-5-20250514)
  CLAUDE_MAX_TURNS               Max conversation turns (default: unlimited)
  CLAUDE_PERMISSION_MODE         Permission mode (default, acceptEdits, plan, bypassPermissions)
  CLAUDE_DEBUG                   Show stderr debug output
  CLAUDE_SHOW_THINKING           Show extended thinking blocks`)
}

func printMCPUsage() {
	fmt.Println(`MCP Subcommands:
  playground mcp calc            Calculator tools — basic arithmetic (default)
  playground mcp multi           Multiple MCP servers — calculator + string utilities
  playground mcp annotations     Tools with annotations (readOnly, destructive hints)
  playground mcp errors          Error handling — division by zero, invalid input
  playground mcp chat            Interactive chat with calculator tools attached`)
}

// ---------------------------------------------------------------------------
// query — one-shot
// ---------------------------------------------------------------------------

func runQuery(ctx context.Context, prompt string) {
	opts := baseOptions()
	fmt.Printf("-> Sending query: %s\n\n", prompt)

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
	fmt.Println(strings.Repeat("-", 60))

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
// mcp calc — basic calculator demo
// ---------------------------------------------------------------------------

func runMCPCalc(ctx context.Context) {
	server := claude.CreateSDKMCPServer("calculator", "1.0.0", calcTools()...)

	client := mcpClient(map[string]claude.MCPServerConfig{
		"calculator": server,
	})
	defer client.Close()

	prompt := "Using only the calculator tools, compute: (42 + 58) * 3 - sqrt(144). Show each step."
	fmt.Printf("-> MCP Calculator Demo\n-> Prompt: %s\n\n", prompt)

	if err := client.Connect(ctx, prompt); err != nil {
		fmt.Fprintf(os.Stderr, "Connection error: %v\n", err)
		os.Exit(1)
	}

	printToolMessages(client.Response(ctx))
}

// ---------------------------------------------------------------------------
// mcp multi — multiple MCP servers
// ---------------------------------------------------------------------------

func runMCPMultiServer(ctx context.Context) {
	calcServer := claude.CreateSDKMCPServer("calculator", "1.0.0", calcTools()...)
	stringServer := claude.CreateSDKMCPServer("string-utils", "1.0.0", stringTools()...)

	client := mcpClient(map[string]claude.MCPServerConfig{
		"calculator":   calcServer,
		"string-utils": stringServer,
	})
	defer client.Close()

	prompt := `I need you to do two things using the available tools:
1. Calculate 2^10 using the power tool
2. Reverse the string "Hello, MCP!" using the reverse tool
3. Count the characters in "Claude Agent SDK" using the char_count tool
4. Finally, use the uppercase tool on the reversed string from step 2

Show results for each step.`

	fmt.Printf("-> MCP Multi-Server Demo (calculator + string-utils)\n-> Prompt: %s\n\n", prompt)

	if err := client.Connect(ctx, prompt); err != nil {
		fmt.Fprintf(os.Stderr, "Connection error: %v\n", err)
		os.Exit(1)
	}

	printToolMessages(client.Response(ctx))
}

// ---------------------------------------------------------------------------
// mcp annotations — tools with annotations
// ---------------------------------------------------------------------------

func runMCPAnnotations(ctx context.Context) {
	readOnly := true
	destructive := true
	notDestructive := false
	idempotent := true

	lookup := claude.NewMCPTool(
		"lookup_value", "Look up a value by key from a read-only store",
		map[string]any{
			"type": "object",
			"properties": map[string]any{
				"key": map[string]any{"type": "string", "description": "The key to look up"},
			},
			"required": []string{"key"},
		},
		func(_ context.Context, input json.RawMessage) (string, error) {
			var p struct{ Key string `json:"key"` }
			if err := json.Unmarshal(input, &p); err != nil {
				return "", err
			}
			store := map[string]string{
				"pi":    "3.14159265358979",
				"e":     "2.71828182845904",
				"phi":   "1.61803398874989",
				"sqrt2": "1.41421356237309",
			}
			if v, ok := store[p.Key]; ok {
				return v, nil
			}
			return "", fmt.Errorf("key %q not found (available: pi, e, phi, sqrt2)", p.Key)
		},
	)
	lookup.Annotations = &claude.ToolAnnotations{
		Title:           "Constant Lookup",
		ReadOnlyHint:    &readOnly,
		DestructiveHint: &notDestructive,
		IdempotentHint:  &idempotent,
	}

	deleteKey := claude.NewMCPTool(
		"delete_key", "Delete a key from the store (destructive, for demo only)",
		map[string]any{
			"type": "object",
			"properties": map[string]any{
				"key": map[string]any{"type": "string", "description": "The key to delete"},
			},
			"required": []string{"key"},
		},
		func(_ context.Context, input json.RawMessage) (string, error) {
			var p struct{ Key string `json:"key"` }
			if err := json.Unmarshal(input, &p); err != nil {
				return "", err
			}
			return fmt.Sprintf("(simulated) deleted key %q", p.Key), nil
		},
	)
	deleteKey.Annotations = &claude.ToolAnnotations{
		Title:           "Delete Key",
		ReadOnlyHint:    &readOnly, // false would be more accurate, but testing annotation presence
		DestructiveHint: &destructive,
	}

	server := claude.CreateSDKMCPServer("annotated-store", "1.0.0", lookup, deleteKey)

	client := mcpClient(map[string]claude.MCPServerConfig{
		"annotated-store": server,
	})
	defer client.Close()

	prompt := "Look up the values of pi and phi using the lookup_value tool."
	fmt.Printf("-> MCP Annotations Demo\n")
	fmt.Printf("-> Tools have annotations: readOnly, destructive, idempotent hints\n")
	fmt.Printf("-> Prompt: %s\n\n", prompt)

	if err := client.Connect(ctx, prompt); err != nil {
		fmt.Fprintf(os.Stderr, "Connection error: %v\n", err)
		os.Exit(1)
	}

	printToolMessages(client.Response(ctx))
}

// ---------------------------------------------------------------------------
// mcp errors — error handling demo
// ---------------------------------------------------------------------------

func runMCPErrors(ctx context.Context) {
	callCount := struct {
		mu    sync.Mutex
		count int
	}{}

	// Tool that tracks invocation count
	fragile := claude.NewMCPTool(
		"fragile_tool", "A tool that fails on even-numbered calls to test error recovery",
		map[string]any{
			"type": "object",
			"properties": map[string]any{
				"value": map[string]any{"type": "string", "description": "Any value to process"},
			},
			"required": []string{"value"},
		},
		func(_ context.Context, input json.RawMessage) (string, error) {
			var p struct{ Value string `json:"value"` }
			if err := json.Unmarshal(input, &p); err != nil {
				return "", fmt.Errorf("invalid input: %w", err)
			}
			callCount.mu.Lock()
			callCount.count++
			n := callCount.count
			callCount.mu.Unlock()

			if n%2 == 0 {
				return "", fmt.Errorf("simulated failure on call #%d (even calls always fail)", n)
			}
			return fmt.Sprintf("processed %q (call #%d)", p.Value, n), nil
		},
	)

	server := claude.CreateSDKMCPServer("error-demo", "1.0.0",
		append(calcTools(), fragile)...,
	)

	client := mcpClient(map[string]claude.MCPServerConfig{
		"error-demo": server,
	})
	defer client.Close()

	prompt := `Please do these tasks using the tools:
1. Divide 10 by 0 using the divide tool (this will error — report the error)
2. Take the square root of -4 using the sqrt tool (this will also error — report it)
3. Call fragile_tool with value "hello" — it should succeed
4. Call fragile_tool with value "world" — this one will fail, report the error
5. Call fragile_tool with value "again" — should succeed again
6. Finally, add 100 + 200 to confirm normal tools still work

Report what happened at each step.`

	fmt.Printf("-> MCP Error Handling Demo\n")
	fmt.Printf("-> Tests: division by zero, sqrt of negative, intermittent tool failures\n")
	fmt.Printf("-> Prompt: %s\n\n", prompt)

	if err := client.Connect(ctx, prompt); err != nil {
		fmt.Fprintf(os.Stderr, "Connection error: %v\n", err)
		os.Exit(1)
	}

	printToolMessages(client.Response(ctx))
}

// ---------------------------------------------------------------------------
// mcp chat — interactive chat with tools
// ---------------------------------------------------------------------------

func runMCPChat(ctx context.Context) {
	calcServer := claude.CreateSDKMCPServer("calculator", "1.0.0", calcTools()...)
	stringServer := claude.CreateSDKMCPServer("string-utils", "1.0.0", stringTools()...)

	client := mcpClient(map[string]claude.MCPServerConfig{
		"calculator":   calcServer,
		"string-utils": stringServer,
	})
	defer client.Close()

	fmt.Println("MCP Interactive Chat")
	fmt.Println("Tools available: add, subtract, multiply, divide, power, sqrt,")
	fmt.Println("                 reverse, uppercase, lowercase, char_count")
	fmt.Println("Type 'exit' to quit, 'interrupt' to cancel")
	fmt.Println(strings.Repeat("-", 60))

	scanner := bufio.NewScanner(os.Stdin)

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

	printToolMessages(client.Response(ctx))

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

		printToolMessages(client.Response(ctx))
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

	fmt.Printf("Session %s -- %d messages:\n\n", sessionID[:8], len(messages))

	for _, msg := range messages {
		role := "User"
		if msg.Type == "assistant" {
			role = "Assistant"
		}

		text := extractMessageText(msg.Message)
		if text == "" {
			text = "(non-text content)"
		}

		fmt.Printf("[%s]\n%s\n\n", role, text)
	}
}

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

func baseOptions() *claude.ClaudeAgentOptions {
	opts := &claude.ClaudeAgentOptions{}

	if model := os.Getenv("CLAUDE_MODEL"); model != "" {
		opts.Model = model
	}
	if mode := os.Getenv("CLAUDE_PERMISSION_MODE"); mode != "" {
		opts.PermissionMode = &mode
	}

	opts.Stderr = func(line string) {
		if os.Getenv("CLAUDE_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "[stderr] %s\n", line)
		}
	}

	return opts
}

func mcpClient(servers map[string]claude.MCPServerConfig) *claude.Client {
	permMode := claude.PermissionModeBypassPermissions
	opts := baseOptions()
	opts.PermissionMode = &permMode
	opts.MCPServers = servers
	return claude.NewClient(opts)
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
					fmt.Printf("\n[Tool] %s\n  Input: %s\n", b.Name, string(b.Input))
				case *claude.ToolResultBlock:
					content := string(b.Content)
					if len(content) > 200 {
						content = content[:200] + "..."
					}
					isErr := b.IsError != nil && *b.IsError
					if isErr {
						fmt.Printf("  Error: %s\n", content)
					} else {
						fmt.Printf("  Result: %s\n", content)
					}
				}
			}
		case *claude.ResultMessage:
			fmt.Println()
			printResult(m)
		case *claude.SystemMessage:
			if m.Subtype == "task_started" {
				fmt.Println("\nTask started...")
			}
		}
	}
}

func printToolMessages(msgs <-chan claude.Message) {
	toolCalls := 0
	toolErrors := 0

	for msg := range msgs {
		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				switch b := block.(type) {
				case *claude.TextBlock:
					fmt.Println(b.Text)
				case *claude.ThinkingBlock:
					if os.Getenv("CLAUDE_SHOW_THINKING") != "" {
						fmt.Printf("<thinking>\n%s\n</thinking>\n", b.Thinking)
					}
				case *claude.ToolUseBlock:
					toolCalls++
					fmt.Printf("  [call #%d] %s(%s)\n", toolCalls, b.Name, string(b.Input))
				case *claude.ToolResultBlock:
					content := string(b.Content)
					if len(content) > 300 {
						content = content[:300] + "..."
					}
					isErr := b.IsError != nil && *b.IsError
					if isErr {
						toolErrors++
						fmt.Printf("  [error]  %s\n", content)
					} else {
						fmt.Printf("  [result] %s\n", content)
					}
				}
			}
		case *claude.ResultMessage:
			fmt.Println()
			fmt.Println(strings.Repeat("-", 40))
			fmt.Printf("Session:     %s\n", m.SessionID)
			fmt.Printf("Turns:       %d\n", m.NumTurns)
			fmt.Printf("Tool calls:  %d\n", toolCalls)
			if toolErrors > 0 {
				fmt.Printf("Tool errors: %d\n", toolErrors)
			}
			fmt.Printf("Time:        %dms\n", m.DurationMS)
			if m.TotalCostUSD != nil {
				fmt.Printf("Cost:        $%.4f\n", *m.TotalCostUSD)
			}
			if m.IsError {
				fmt.Println("Status:      ERROR")
			}
		case *claude.SystemMessage:
			if m.Subtype == "task_started" {
				fmt.Println("Task started...")
			}
		}
	}
}

func printResult(m *claude.ResultMessage) {
	fmt.Println(strings.Repeat("-", 40))
	fmt.Printf("Session: %s\n", m.SessionID)
	fmt.Printf("Turns:   %d\n", m.NumTurns)
	fmt.Printf("Time:    %dms\n", m.DurationMS)
	if m.TotalCostUSD != nil {
		fmt.Printf("Cost:    $%.4f\n", *m.TotalCostUSD)
	}
	if m.IsError {
		fmt.Println("Status:  ERROR")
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
	return string(runes[:maxLen-1]) + "..."
}

// ---------------------------------------------------------------------------
// MCP Tool definitions
// ---------------------------------------------------------------------------

func calcTools() []*claude.SdkMcpTool {
	return []*claude.SdkMcpTool{
		claude.NewMCPTool("add", "Add two numbers", numberPairSchema(),
			numHandler(func(a, b float64) float64 { return a + b })),
		claude.NewMCPTool("subtract", "Subtract b from a", numberPairSchema(),
			numHandler(func(a, b float64) float64 { return a - b })),
		claude.NewMCPTool("multiply", "Multiply two numbers", numberPairSchema(),
			numHandler(func(a, b float64) float64 { return a * b })),
		claude.NewMCPTool("divide", "Divide a by b", numberPairSchema(), divideHandler),
		claude.NewMCPTool("power", "Raise a to the power of b", numberPairSchema(),
			numHandler(func(a, b float64) float64 { return math.Pow(a, b) })),
		claude.NewMCPTool("sqrt", "Square root of a number", singleNumberSchema(), sqrtHandler),
	}
}

func stringTools() []*claude.SdkMcpTool {
	return []*claude.SdkMcpTool{
		claude.NewMCPTool("reverse", "Reverse a string", singleStringSchema(),
			strHandler(func(s string) string {
				runes := []rune(s)
				for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
					runes[i], runes[j] = runes[j], runes[i]
				}
				return string(runes)
			})),
		claude.NewMCPTool("uppercase", "Convert string to uppercase", singleStringSchema(),
			strHandler(strings.ToUpper)),
		claude.NewMCPTool("lowercase", "Convert string to lowercase", singleStringSchema(),
			strHandler(strings.ToLower)),
		claude.NewMCPTool("char_count", "Count characters in a string", singleStringSchema(),
			func(_ context.Context, input json.RawMessage) (string, error) {
				var p struct{ Text string `json:"text"` }
				if err := json.Unmarshal(input, &p); err != nil {
					return "", fmt.Errorf("invalid input: %w", err)
				}
				return fmt.Sprintf("%d", len([]rune(p.Text))), nil
			}),
	}
}

// --- Schema helpers ---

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

func singleStringSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"text": map[string]any{"type": "string", "description": "The input string"},
		},
		"required": []string{"text"},
	}
}

// --- Tool handler helpers ---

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
		return fmt.Sprintf("%g", op(p.A, p.B)), nil
	}
}

func strHandler(op func(string) string) func(ctx context.Context, input json.RawMessage) (string, error) {
	return func(_ context.Context, input json.RawMessage) (string, error) {
		var p struct{ Text string `json:"text"` }
		if err := json.Unmarshal(input, &p); err != nil {
			return "", fmt.Errorf("invalid input: %w", err)
		}
		return op(p.Text), nil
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
