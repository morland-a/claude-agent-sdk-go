// Package main demonstrates using in-process MCP tools with the Claude Agent SDK.
//
// This example creates a calculator MCP server with add, subtract, multiply,
// and divide tools, then asks Claude to perform calculations using them.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	claude "github.com/anthropics/claude-agent-sdk-go"
)

func strPtr(s string) *string { return &s }

func main() {
	numberSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"a": map[string]any{"type": "number", "description": "First number"},
			"b": map[string]any{"type": "number", "description": "Second number"},
		},
		"required": []string{"a", "b"},
	}

	add := claude.NewMCPTool("add", "Add two numbers", numberSchema,
		func(ctx context.Context, input json.RawMessage) (string, error) {
			var p struct {
				A float64 `json:"a"`
				B float64 `json:"b"`
			}
			if err := json.Unmarshal(input, &p); err != nil {
				return "", fmt.Errorf("invalid input: %w", err)
			}
			return fmt.Sprintf("%g + %g = %g", p.A, p.B, p.A+p.B), nil
		})

	subtract := claude.NewMCPTool("subtract", "Subtract two numbers", numberSchema,
		func(ctx context.Context, input json.RawMessage) (string, error) {
			var p struct {
				A float64 `json:"a"`
				B float64 `json:"b"`
			}
			if err := json.Unmarshal(input, &p); err != nil {
				return "", fmt.Errorf("invalid input: %w", err)
			}
			return fmt.Sprintf("%g - %g = %g", p.A, p.B, p.A-p.B), nil
		})

	multiply := claude.NewMCPTool("multiply", "Multiply two numbers", numberSchema,
		func(ctx context.Context, input json.RawMessage) (string, error) {
			var p struct {
				A float64 `json:"a"`
				B float64 `json:"b"`
			}
			if err := json.Unmarshal(input, &p); err != nil {
				return "", fmt.Errorf("invalid input: %w", err)
			}
			return fmt.Sprintf("%g * %g = %g", p.A, p.B, p.A*p.B), nil
		})

	divide := claude.NewMCPTool("divide", "Divide two numbers", numberSchema,
		func(ctx context.Context, input json.RawMessage) (string, error) {
			var p struct {
				A float64 `json:"a"`
				B float64 `json:"b"`
			}
			if err := json.Unmarshal(input, &p); err != nil {
				return "", fmt.Errorf("invalid input: %w", err)
			}
			if p.B == 0 {
				return "", fmt.Errorf("division by zero")
			}
			return fmt.Sprintf("%g / %g = %g", p.A, p.B, p.A/p.B), nil
		})

	sqrt := claude.NewMCPTool("sqrt", "Calculate the square root of a number", map[string]any{
		"type": "object",
		"properties": map[string]any{
			"n": map[string]any{"type": "number", "description": "Number to take the square root of"},
		},
		"required": []string{"n"},
	}, func(ctx context.Context, input json.RawMessage) (string, error) {
		var p struct {
			N float64 `json:"n"`
		}
		if err := json.Unmarshal(input, &p); err != nil {
			return "", fmt.Errorf("invalid input: %w", err)
		}
		if p.N < 0 {
			return "", fmt.Errorf("cannot take square root of negative number %g", p.N)
		}
		return fmt.Sprintf("sqrt(%g) = %g", p.N, math.Sqrt(p.N)), nil
	})

	server := claude.CreateSDKMCPServer("calculator", "1.0.0", add, subtract, multiply, divide, sqrt)

	client := claude.NewClient(&claude.ClaudeAgentOptions{
		MCPServers: map[string]claude.MCPServerConfig{
			"calc": server,
		},
		AllowedTools: []string{
			"mcp__calc__add",
			"mcp__calc__subtract",
			"mcp__calc__multiply",
			"mcp__calc__divide",
			"mcp__calc__sqrt",
		},
		PermissionMode: strPtr("bypassPermissions"),
	})

	ctx := context.Background()

	prompts := []string{
		"What is 42 + 58?",
		"What is 100 divided by 7?",
		"Calculate the square root of 144",
		"Calculate (12 + 8) * 3 - 10",
	}

	for _, prompt := range prompts {
		fmt.Printf("\n%s\n%s\n", prompt, "----------------------------------------")

		if err := client.Connect(ctx, prompt); err != nil {
			fmt.Printf("Error connecting: %v\n", err)
			continue
		}

		for msg := range client.Response(ctx) {
			switch m := msg.(type) {
			case *claude.AssistantMessage:
				for _, block := range m.Content {
					switch b := block.(type) {
					case *claude.TextBlock:
						fmt.Printf("Claude: %s\n", b.Text)
					case *claude.ToolUseBlock:
						fmt.Printf("Using tool: %s (input: %v)\n", b.Name, b.Input)
					}
				}
			case *claude.ResultMessage:
				if m.TotalCostUSD != nil && *m.TotalCostUSD > 0 {
					fmt.Printf("Cost: $%.6f\n", *m.TotalCostUSD)
				}
			}
		}
	}

	client.Close()
}
