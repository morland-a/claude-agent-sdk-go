// Package main demonstrates multi-turn interactive conversations using the Claude Agent SDK.
//
// This example shows how to use Client.Connect for the initial prompt and
// Client.Query for follow-up messages, receiving responses with Client.Response.
package main

import (
	"context"
	"fmt"
	"os"

	claude "github.com/anthropics/claude-agent-sdk-go"
)

func printResponse(ctx context.Context, client *claude.Client) {
	for msg := range client.Response(ctx) {
		switch m := msg.(type) {
		case *claude.AssistantMessage:
			for _, block := range m.Content {
				switch b := block.(type) {
				case *claude.TextBlock:
					fmt.Printf("Claude: %s\n", b.Text)
				case *claude.ToolUseBlock:
					fmt.Printf("[Tool: %s]\n", b.Name)
				}
			}
		case *claude.ResultMessage:
			if m.TotalCostUSD != nil && *m.TotalCostUSD > 0 {
				fmt.Printf("(Cost: $%.4f, Turns: %d)\n", *m.TotalCostUSD, m.NumTurns)
			}
		}
	}
}

func main() {
	systemPrompt := "You are a helpful assistant. Keep responses concise."
	maxTurns := 3
	client := claude.NewClient(&claude.ClaudeAgentOptions{
		SystemPrompt: &systemPrompt,
		MaxTurns:     &maxTurns,
	})

	ctx := context.Background()

	// First turn: start the conversation
	fmt.Println("User: What are the three largest planets in our solar system?")
	if err := client.Connect(ctx, "What are the three largest planets in our solar system?"); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to connect: %v\n", err)
		os.Exit(1)
	}
	printResponse(ctx, client)

	// Second turn: follow-up question
	fmt.Println("\nUser: What are their approximate diameters in kilometers?")
	if err := client.Query(ctx, "What are their approximate diameters in kilometers?"); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to send query: %v\n", err)
		os.Exit(1)
	}
	printResponse(ctx, client)

	// Third turn: another follow-up
	fmt.Println("\nUser: Which one has the most moons?")
	if err := client.Query(ctx, "Which one has the most moons?"); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to send query: %v\n", err)
		os.Exit(1)
	}
	printResponse(ctx, client)

	// Clean up
	if err := client.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "Error closing client: %v\n", err)
	}
}
