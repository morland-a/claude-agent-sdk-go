// Package main demonstrates a simple one-shot query using the Claude Agent SDK.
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
